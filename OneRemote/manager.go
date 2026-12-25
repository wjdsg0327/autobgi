package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"github.com/nakagami/grdp"
	"github.com/nakagami/grdp/protocol/pdu"
	"github.com/nakagami/grdp/protocol/t125"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	SessionStarting     = "starting"
	SessionConnected    = "connected"
	SessionReconnecting = "reconnecting"
	SessionFailed       = "failed"
	SessionStopped      = "stopped"
)

var (
	ErrRDPConnect                       = errors.New("RDP 连接失败")
	ErrRDPUnavailable                   = errors.New("本机 RDP 服务不可用")
	ErrRDPFeatureDisabled               = errors.New("内置 RDP 功能未启用")
	ErrRDPConcurrentSessionsUnavailable = errors.New("Windows 不支持后台 RDP 并发会话")
	ErrRDPStartTimeout                  = errors.New("RDP 登录超时")
	ErrRDPStartCanceled                 = errors.New("RDP 启动已取消")
	ErrRDPExternalSessionActive         = errors.New("RDP 用户会话正由其他远程客户端使用")
	ErrRDPMaxConnections                = errors.New("RDP 已达到允许的最大连接数")
)

type ManagedSessionStatus struct {
	ProfileID             string     `json:"profileId"`
	State                 string     `json:"state"`
	Desired               bool       `json:"desired"`
	LastError             string     `json:"lastError,omitempty"`
	StartedAt             *time.Time `json:"startedAt,omitempty"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	ReconnectAttempts     int        `json:"reconnectAttempts"`
	CircuitOpen           bool       `json:"circuitOpen"`
	ReservedBytes         uint64     `json:"reservedBytes"`
	SessionActionError    string     `json:"sessionActionError,omitempty"`
	DesktopBackend        string     `json:"desktopBackend,omitempty"`
	WindowFallback        string     `json:"windowFallback,omitempty"`
	FailureClass          string     `json:"failureClass,omitempty"`
	Retryable             bool       `json:"retryable"`
	ActionRequired        string     `json:"actionRequired,omitempty"`
	DisconnectedSessionID uint32     `json:"disconnectedSessionId,omitempty"`
}

type managedSession struct {
	ManagedSessionStatus
	client        sessionClient
	generation    uint64
	start         *sessionStart
	desktop       *DesktopHub
	window        *windowSession
	cancel        chan struct{}
	actionContext context.Context
	actionCancel  context.CancelFunc
	stopping      *sessionStart
	// cleanupAttempted 限制同一段不稳定连接期间最多自动清理一次。
	cleanupAttempted bool
}

type sessionStart struct {
	done chan struct{}
	err  error
}

type sessionClient interface {
	SetDisconnectHandler(func(error))
	Login(domain, username, password string) error
	Close()
}

type sessionClientFactory func(profile Profile, port int) (sessionClient, error)

type desktopSessionClient interface {
	AttachDesktop(*DesktopHub)
	SendDesktopInput(DesktopInput) error
}

type SessionManager struct {
	mu                          sync.Mutex
	store                       *ProfileStore
	profileRequests             sync.RWMutex
	port                        func() int
	factory                     sessionClientFactory
	nativeFactory               func(Profile, int, *windowSession) (nativeSessionClient, error)
	preferences                 *windowPreferences
	loginTimeout                time.Duration
	reconnectDelay              func(attempt int) time.Duration
	sessionArbitrationDelay     time.Duration
	externalSessionConfirmDelay time.Duration
	externalSessionPollDelay    time.Duration
	externalSessionWaitTimeout  time.Duration
	stableConnectionWindow      time.Duration
	disconnectedSessionFinder   func(Profile) ([]uint32, error)
	disconnectedSessionCleanup  func(Profile, time.Duration) error
	ensureFirewall              func() error
	ensureRDPReady              func() error
	ensureFeatureEnabled        func() error
	ensureConcurrentSessions    func() error
	isUserSessionActive         func(Profile) (bool, error)
	credentialValidator         credentialValidator
	maxActiveSessions           func() int
	maxDesktopBytes             func() uint64
	maxReconnectAttempts        func() int
	enqueueBoundAction          SessionActionEnqueuer
	sessions                    map[string]*managedSession
}

func NewSessionManager(store *ProfileStore, port func() int, factory sessionClientFactory) *SessionManager {
	return &SessionManager{
		store: store, port: port, factory: factory,
		preferences:                 &windowPreferences{path: filepath.Join(filepath.Dir(store.path), "one_remote_window_prefs.json")},
		nativeFactory:               newNativeSessionClient,
		loginTimeout:                30 * time.Second,
		reconnectDelay:              defaultReconnectDelay,
		sessionArbitrationDelay:     2 * time.Second,
		externalSessionConfirmDelay: 250 * time.Millisecond,
		externalSessionPollDelay:    5 * time.Second,
		externalSessionWaitTimeout:  3 * time.Minute,
		stableConnectionWindow:      60 * time.Second,
		disconnectedSessionFinder:   findUserDisconnectedSessions,
		disconnectedSessionCleanup:  logoffDisconnectedSessionsForProfile,
		ensureFirewall:              func() error { return nil },
		ensureRDPReady:              func() error { return nil },
		ensureFeatureEnabled:        func() error { return nil },
		ensureConcurrentSessions:    func() error { return nil },
		isUserSessionActive:         func(Profile) (bool, error) { return false, nil },
		credentialValidator:         func(Profile, string) error { return nil },
		maxActiveSessions:           func() int { return 8 },
		maxDesktopBytes:             func() uint64 { return 512 * 1024 * 1024 },
		maxReconnectAttempts:        func() int { return 3 },
		sessions:                    make(map[string]*managedSession),
	}
}

func defaultReconnectDelay(attempt int) time.Duration {
	// 给 Windows 一小段时间完成旧传输状态切换，再尽快恢复远端交互桌面。
	// 只有失败后的后续尝试才指数退避，避免持续故障时形成高频重连循环。
	if attempt <= 1 {
		return 250 * time.Millisecond
	}
	delay := time.Second
	for retry := 2; retry < attempt; retry++ {
		if delay >= 30*time.Second {
			return 60 * time.Second
		}
		delay *= 2
	}
	return delay
}

func (m *SessionManager) StartReference(reference string) error {
	profile, err := m.store.Resolve(reference)
	if err != nil {
		return err
	}
	return m.StartProfile(profile.ID)
}

func (m *SessionManager) UpdateProfile(id string, input ProfileInput, applyVisibility func(Profile, Profile) error) (ProfileView, error) {
	m.profileRequests.Lock()
	defer m.profileRequests.Unlock()

	m.mu.Lock()
	previous, err := m.store.Get(id)
	if err != nil {
		m.mu.Unlock()
		return ProfileView{}, err
	}
	normalized, err := normalizeProfileInput(input)
	if err != nil {
		m.mu.Unlock()
		return ProfileView{}, err
	}
	current := m.sessions[id]
	active := current != nil && (current.Desired || current.stopping != nil)
	var window *windowSession
	if current != nil {
		window = current.window
	}
	runtimeChanged := !sameProfileAccount(previous, normalized) ||
		previous.Width != normalized.Width ||
		previous.Height != normalized.Height ||
		strings.TrimSpace(input.Password) != ""
	m.mu.Unlock()

	if active && runtimeChanged {
		return ProfileView{}, ErrProfileBusy
	}
	profile, err := m.store.update(id, input, applyVisibility)
	if err == nil && window != nil {
		saved := window.updateProfile(profile)
		if client := window.client.Load(); client != nil {
			go client.refreshProfileActions(saved)
		}
	}
	return profile, err
}

func (m *SessionManager) StartProfile(profileID string) error {
	return m.requestProfile(profileID, false)
}

func (m *SessionManager) requestProfile(profileID string, showWindow bool) error {
	return m.connectProfile(profileID, showWindow, true)
}

func (m *SessionManager) connectProfile(profileID string, showWindow, runOnConnect bool) error {
	if err := m.ensureFeatureEnabled(); err != nil {
		m.recordRejectedStart(profileID, err)
		return err
	}
	m.profileRequests.RLock()
	releaseRequest := sync.OnceFunc(m.profileRequests.RUnlock)
	defer releaseRequest()
	m.mu.Lock()
	for previous := m.sessions[profileID]; previous != nil && previous.stopping != nil; previous = m.sessions[profileID] {
		done := previous.stopping.done
		m.mu.Unlock()
		<-done
		m.mu.Lock()
	}
	profile, err := m.store.Get(profileID)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	current := m.sessions[profileID]
	if pending, viewer, handled, err := m.joinWindowLocked(current, showWindow); handled {
		m.mu.Unlock()
		releaseRequest()
		return finishWindowRequest(pending, viewer, err)
	}
	reservation, err := desktopReservationBytes(profile.Width, profile.Height)
	if err != nil {
		m.mu.Unlock()
		m.recordRejectedStart(profileID, err)
		return err
	}
	preferences, preferenceErr := m.preferences.snapshot()
	_, useWindow := preferences[profileID]
	if showWindow && !useWindow {
		m.mu.Unlock()
		if preferenceErr != nil {
			return preferenceErr
		}
		return errWindowMode
	}
	if err := m.reserveLocked(profileID, reservation); err != nil {
		if current == nil {
			current = &managedSession{ManagedSessionStatus: ManagedSessionStatus{ProfileID: profileID}}
			m.sessions[profileID] = current
		}
		current.State = SessionFailed
		current.Desired = false
		current.LastError = err.Error()
		current.UpdatedAt = time.Now()
		m.mu.Unlock()
		notifyWindowProfiles()
		return err
	}
	if current == nil {
		current = &managedSession{ManagedSessionStatus: ManagedSessionStatus{ProfileID: profileID}}
		m.sessions[profileID] = current
	}
	m.cancelGenerationLocked(current)
	m.cancelSessionActionContextLocked(current)
	current.generation++
	generation := current.generation
	current.cancel = make(chan struct{})
	current.Desired = true
	current.State = SessionStarting
	current.LastError = ""
	clearRDPFailure(&current.ManagedSessionStatus)
	current.Retryable = true
	current.cleanupAttempted = false
	current.SessionActionError = ""
	current.StartedAt = nil
	current.ReconnectAttempts = 0
	current.CircuitOpen = false
	current.ReservedBytes = reservation
	current.UpdatedAt = time.Now()
	current.start = &sessionStart{done: make(chan struct{})}
	current.DesktopBackend = webDesktop
	current.WindowFallback = ""
	var window *windowSession
	if useWindow {
		window = &windowSession{prefs: m.preferences, manager: m}
		window.updateProfile(profile.View())
		if showWindow {
			window.requestShow()
		}
		current.DesktopBackend = nativeDesktop
	} else if preferenceErr != nil {
		current.WindowFallback = preferenceErr.Error()
	}
	current.window = window
	m.mu.Unlock()
	notifyWindowProfiles()
	releaseRequest()

	active, activeErr := m.isUserSessionActive(profile)
	if activeErr != nil {
		autoLog.Sugar.Warnf("[OneRemote] 检查用户活动会话失败，继续尝试 RDP: profile=%s err=%v", profileID, activeErr)
	} else if active {
		err := fmt.Errorf("%w: %s", ErrRDPExternalSessionActive, profile.Username)
		m.failInitial(profileID, generation, err)
		return err
	}
	if err := m.ensureConcurrentSessions(); err != nil {
		setInitialFailureClass(m, profileID, generation, err)
		m.failInitial(profileID, generation, err)
		return err
	}
	password, err := m.store.Password(profile)
	if err != nil {
		m.failInitial(profileID, generation, err)
		return err
	}
	if err := m.ensureFirewall(); err != nil {
		m.failInitial(profileID, generation, err)
		return err
	}
	if err := m.ensureRDPReady(); err != nil {
		m.failInitial(profileID, generation, err)
		return err
	}
	if err := m.ensureConcurrentSessions(); err != nil {
		setInitialFailureClass(m, profileID, generation, err)
		m.failInitial(profileID, generation, err)
		return err
	}
	if err := m.credentialValidator(profile, password); err != nil {
		if errors.Is(err, ErrRDPCredentialsRejected) {
			m.failInitial(profileID, generation, err)
			return err
		}
		autoLog.Sugar.Warnf("[OneRemote] Windows 凭据预检无法确定，继续尝试 RDP: profile=%s err=%v", profileID, err)
	}

	client, events, err := m.initialClient(profile, generation, window)
	if err != nil {
		if !m.isDesiredGeneration(profileID, generation) {
			return ErrRDPStartCanceled
		}
		err = fmt.Errorf("%w: %w", ErrRDPConnect, err)
		m.failInitial(profileID, generation, err)
		return err
	}

	m.mu.Lock()
	current = m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		client.Close()
		return ErrRDPStartCanceled
	}
	current.client = client
	m.mu.Unlock()
	notifyWindowProfiles()

	if err := m.login(client, profile, password); err != nil {
		client.Close()
		if !m.isDesiredGeneration(profileID, generation) {
			return ErrRDPStartCanceled
		}
		m.failInitial(profileID, generation, err)
		return err
	}

	m.mu.Lock()
	current = m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		client.Close()
		return ErrRDPStartCanceled
	}
	now := time.Now()
	current.client = client
	current.State = SessionConnected
	current.LastError = ""
	current.Retryable = true
	current.StartedAt = &now
	current.UpdatedAt = now
	m.resetSessionActionContextLocked(current)
	m.completeStartLocked(current, nil)
	cancel := current.cancel
	m.mu.Unlock()
	notifyWindowProfiles()

	autoLog.Sugar.Infof("[OneRemote] 内置 RDP 已连接: profile=%s user=%s", profile.Name, profile.Username)
	if profile.DisableMachineStartup {
		go m.ensureProfileMachineStartupPolicy(profile)
	}
	if runOnConnect {
		go m.runAutoOnConnect(profileID, generation, profile)
	}
	go m.waitForDisconnect(profileID, generation, cancel, events)
	return nil
}

// ensureProfileMachineStartupPolicy 在用户配置单元生成后尽力补写机器级启动策略。
func (m *SessionManager) ensureProfileMachineStartupPolicy(profile Profile) {
	if !profile.DisableMachineStartup {
		return
	}
	if err := setWindowsUserMachineStartupFunc(profile.Domain, profile.Username, true); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 写入档案机器级开机自启策略失败，继续保持 RDP 连接: profile=%s user=%s err=%v", profile.ID, profile.Username, err)
	}
}

// setInitialFailureClass 在初次启动返回错误前保存分类及下一步操作。
func setInitialFailureClass(m *SessionManager, profileID string, generation uint64, err error) {
	class, retryable, action := classifyRDPError(err)
	m.mu.Lock()
	if current := m.sessions[profileID]; current != nil && current.generation == generation {
		current.FailureClass, current.Retryable, current.ActionRequired = class, retryable, action
	}
	m.mu.Unlock()
}

func (m *SessionManager) joinActiveStartLocked(current *managedSession) (*sessionStart, bool) {
	if current == nil || !current.Desired ||
		(current.State != SessionStarting && current.State != SessionConnected && current.State != SessionReconnecting) {
		return nil, false
	}
	return current.start, true
}

func (start *sessionStart) result() error {
	if start == nil {
		return nil
	}
	<-start.done
	return start.err
}

func (m *SessionManager) reserveLocked(profileID string, requested uint64) error {
	active := 0
	var reserved uint64
	for id, session := range m.sessions {
		if id == profileID {
			continue
		}
		if session.ReservedBytes > 0 {
			active++
			if ^uint64(0)-reserved < session.ReservedBytes {
				return fmt.Errorf("%w: 桌面内存统计溢出", ErrRDPResourceLimit)
			}
			reserved += session.ReservedBytes
		}
	}
	if active >= m.maxActiveSessions() {
		return fmt.Errorf("%w: 活动会话已达到 %d 个", ErrRDPResourceLimit, m.maxActiveSessions())
	}
	if ^uint64(0)-reserved < requested || reserved+requested > m.maxDesktopBytes() {
		return fmt.Errorf("%w: 桌面预留内存将超过 %d MiB", ErrRDPResourceLimit, m.maxDesktopBytes()/1024/1024)
	}
	return nil
}

func (m *SessionManager) recordRejectedStart(profileID string, err error) {
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil {
		current = &managedSession{ManagedSessionStatus: ManagedSessionStatus{ProfileID: profileID}}
		m.sessions[profileID] = current
	}
	if current.Desired {
		m.mu.Unlock()
		return
	}
	current.State = SessionFailed
	current.LastError = err.Error()
	current.UpdatedAt = time.Now()
	m.mu.Unlock()
	notifyWindowProfiles()
}

func (m *SessionManager) isDesiredGeneration(profileID string, generation uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.sessions[profileID]
	return current != nil && current.generation == generation && current.Desired
}

func (m *SessionManager) StopProfile(profileID string) error {
	release, err := m.stopProfile(profileID, nil)
	if release != nil {
		release()
	}
	return err
}

func (m *SessionManager) stopProfile(profileID string, expected context.Context) (func(), error) {
	m.mu.Lock()
	current := m.sessions[profileID]
	if expected != nil && (expected.Err() != nil || current == nil || current.actionContext != expected) {
		m.mu.Unlock()
		return nil, ErrDesktopUnavailable
	}
	if current == nil {
		m.mu.Unlock()
		return nil, nil
	}
	if pending := current.stopping; pending != nil {
		m.mu.Unlock()
		return nil, pending.result()
	}
	m.cancelGenerationLocked(current)
	current.Desired = false
	current.generation++
	current.State = SessionStopped
	current.LastError = ""
	current.ReconnectAttempts = 0
	current.CircuitOpen = false
	current.UpdatedAt = time.Now()
	m.completeStartLocked(current, ErrRDPStartCanceled)
	finish := m.beginSessionStopLocked(current)
	m.mu.Unlock()
	notifyWindowProfiles()
	return finish(), nil
}

// Close the transport outside the session lock. New starts wait for release
// so that a concurrent logoff can finish verifying the original account.
func (m *SessionManager) beginSessionStopLocked(s *managedSession) func() func() {
	pending := &sessionStart{done: make(chan struct{})}
	s.stopping = pending
	client, desktop := m.releaseSessionLocked(s)
	return func() func() {
		if client != nil {
			client.Close()
		}
		if desktop != nil {
			desktop.Close()
		}
		return func() {
			m.mu.Lock()
			s.stopping = nil
			close(pending.done)
			m.mu.Unlock()
		}
	}
}

func (m *SessionManager) StopReference(reference string) error {
	profile, err := m.store.Resolve(reference)
	if err != nil {
		if errors.Is(err, ErrProfileNotFound) {
			return nil
		}
		return err
	}
	return m.StopProfile(profile.ID)
}

func (m *SessionManager) RemoveProfile(profileID string) error {
	if err := m.StopProfile(profileID); err != nil && !errors.Is(err, ErrProfileNotFound) {
		return err
	}
	m.mu.Lock()
	delete(m.sessions, profileID)
	m.mu.Unlock()
	return nil
}

func (m *SessionManager) deleteStoredProfile(profileID string) error {
	m.profileRequests.Lock()
	defer m.profileRequests.Unlock()
	if err := m.StopProfile(profileID); err != nil {
		return err // keep the profile and the exact run records for a cleanup retry
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.Delete(profileID); err != nil {
		return err
	}
	if prefErr := m.preferences.update(profileID, false, nil); prefErr != nil {
		autoLog.Sugar.Warnf("清理 RDP 小窗偏好失败: %v", prefErr)
	}
	delete(m.sessions, profileID)
	return nil
}

func (m *SessionManager) Desktop(profileID string) (*DesktopHub, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.sessions[profileID]
	if current != nil && current.Desired && current.window != nil {
		return nil, errNativeDesktop
	}
	if current == nil || current.desktop == nil || !current.Desired {
		return nil, ErrDesktopUnavailable
	}
	return current.desktop, nil
}

func (m *SessionManager) SendDesktopInput(profileID string, input DesktopInput) error {
	switch input.Type {
	case "mouseDown", "mouseUp":
		if input.Button < 0 || input.Button > 2 {
			return errors.New("不支持的鼠标按键")
		}
	case "shortcut":
		if _, err := desktopShortcutKeyActions(input.Shortcut); err != nil {
			return err
		}
	case "text":
		if err := validateDesktopTextInput(input.Text); err != nil {
			return err
		}
	}
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.State != SessionConnected || current.client == nil {
		m.mu.Unlock()
		return ErrDesktopUnavailable
	}
	client, ok := current.client.(desktopSessionClient)
	m.mu.Unlock()
	if !ok {
		return ErrDesktopUnavailable
	}
	return client.SendDesktopInput(input)
}

const (
	desktopShortcutAltTab       = "altTab"
	desktopShortcutAltShiftTab  = "altShiftTab"
	desktopShortcutAltF4        = "altF4"
	desktopShortcutTaskManager  = "taskManager"
	desktopShortcutShowDesktop  = "showDesktop"
	desktopShortcutTaskView     = "taskView"
	desktopShortcutStartMenu    = "startMenu"
	desktopShortcutRunDialog    = "runDialog"
	desktopShortcutFileExplorer = "fileExplorer"
	maxDesktopTextUTF16Units    = 512

	scanCodeEscape      = 0x01
	scanCodeLeftCtrl    = 0x1D
	scanCodeLeftShift   = 0x2A
	scanCodeLeftAlt     = 0x38
	scanCodeF4          = 0x3E
	scanCodeR           = 0x13
	scanCodeE           = 0x12
	scanCodeD           = 0x20
	scanCodeTab         = 0x0F
	scanCodeLeftWindows = 0xE05B
)

func validateDesktopTextInput(text string) error {
	if text == "" {
		return errors.New("远程桌面文本输入不能为空")
	}
	if len(utf16.Encode([]rune(text))) > maxDesktopTextUTF16Units {
		return fmt.Errorf("远程桌面单次文本输入不能超过 %d 个 UTF-16 单元", maxDesktopTextUTF16Units)
	}
	return nil
}

type desktopKeyAction struct {
	scanCode int
	keyDown  bool
}

func desktopShortcutKeyActions(shortcut string) ([]desktopKeyAction, error) {
	switch shortcut {
	case desktopShortcutAltTab:
		return buildShortcutKeyActions(scanCodeLeftAlt, scanCodeTab), nil
	case desktopShortcutAltShiftTab:
		return buildShortcutKeyActions(scanCodeLeftAlt, scanCodeLeftShift, scanCodeTab), nil
	case desktopShortcutAltF4:
		return buildShortcutKeyActions(scanCodeLeftAlt, scanCodeF4), nil
	case desktopShortcutTaskManager:
		return buildShortcutKeyActions(scanCodeLeftCtrl, scanCodeLeftShift, scanCodeEscape), nil
	case desktopShortcutShowDesktop:
		return buildShortcutKeyActions(scanCodeLeftWindows, scanCodeD), nil
	case desktopShortcutTaskView:
		return buildShortcutKeyActions(scanCodeLeftWindows, scanCodeTab), nil
	case desktopShortcutStartMenu:
		return buildShortcutKeyActions(scanCodeLeftWindows), nil
	case desktopShortcutRunDialog:
		return buildShortcutKeyActions(scanCodeLeftWindows, scanCodeR), nil
	case desktopShortcutFileExplorer:
		return buildShortcutKeyActions(scanCodeLeftWindows, scanCodeE), nil
	default:
		return nil, errors.New("不支持的远程桌面快捷命令")
	}
}

// buildShortcutKeyActions 按给定顺序按下按键，并严格逆序松开所有按键。
func buildShortcutKeyActions(scanCodes ...int) []desktopKeyAction {
	actions := make([]desktopKeyAction, 0, len(scanCodes)*2)
	for _, scanCode := range scanCodes {
		actions = append(actions, desktopKeyAction{scanCode: scanCode, keyDown: true})
	}
	for i := len(scanCodes) - 1; i >= 0; i-- {
		actions = append(actions, desktopKeyAction{scanCode: scanCodes[i], keyDown: false})
	}
	return actions
}

func (m *SessionManager) Statuses() []ManagedSessionStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	statuses := make([]ManagedSessionStatus, 0, len(m.sessions))
	for _, session := range m.sessions {
		statuses = append(statuses, session.ManagedSessionStatus)
	}
	sort.Slice(statuses, func(i, j int) bool { return statuses[i].ProfileID < statuses[j].ProfileID })
	return statuses
}

func (m *SessionManager) Status(profileID string) (ManagedSessionStatus, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.sessions[profileID]
	if current == nil {
		return ManagedSessionStatus{}, false
	}
	return current.ManagedSessionStatus, true
}

// statusSnapshot 在锁内复制各档案的状态，供托盘等只读调用方快速读取。
func (m *SessionManager) statusSnapshot() map[string]ManagedSessionStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	statuses := make(map[string]ManagedSessionStatus, len(m.sessions))
	for profileID, session := range m.sessions {
		statuses[profileID] = session.ManagedSessionStatus
	}
	return statuses
}

func (m *SessionManager) ResourceStatus() RDPResourceStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	status := RDPResourceStatus{
		MaxActiveSessions: m.maxActiveSessions(), MaxReservedBytes: m.maxDesktopBytes(),
		MaxDesktopWidth: maxDesktopWidth, MaxDesktopHeight: maxDesktopHeight,
		MaxReconnectAttempts: m.maxReconnectAttempts(),
	}
	for _, session := range m.sessions {
		if session.ReservedBytes == 0 {
			continue
		}
		status.ActiveSessions++
		status.ReservedBytes += session.ReservedBytes
	}
	return status
}

func (m *SessionManager) StartAutoProfiles() {
	profiles, err := m.store.List()
	if err != nil {
		autoLog.Sugar.Errorf("[OneRemote] 读取自动启动档案失败: %v", err)
		return
	}
	for _, profile := range profiles {
		if !profile.AutoStart {
			continue
		}
		profileID := profile.ID
		go func() {
			if err := m.StartProfile(profileID); err != nil {
				autoLog.Sugar.Errorf("[OneRemote] 自动启动档案失败: profile=%s err=%v", profileID, err)
			}
		}()
	}
}

// Shutdown cancels outstanding session actions before closing the transports.
func (m *SessionManager) Shutdown() {
	m.profileRequests.Lock()
	m.mu.Lock()
	clients := make([]sessionClient, 0, len(m.sessions))
	desktops := make([]*DesktopHub, 0, len(m.sessions))
	for _, session := range m.sessions {
		m.cancelGenerationLocked(session)
		session.Desired = false
		session.generation++
		session.State = SessionStopped
		session.UpdatedAt = time.Now()
		m.completeStartLocked(session, ErrRDPStartCanceled)
		client, desktop := m.releaseSessionLocked(session)
		if client != nil {
			clients = append(clients, client)
		}
		if desktop != nil {
			desktops = append(desktops, desktop)
		}
	}
	m.mu.Unlock()
	m.profileRequests.Unlock()
	notifyWindowProfiles()
	for _, client := range clients {
		client.Close()
	}
	for _, desktop := range desktops {
		desktop.Close()
	}
}

func (m *SessionManager) initialClient(profile Profile, generation uint64, window *windowSession) (sessionClient, <-chan error, error) {
	if window != nil {
		client, events, err := m.newClient(profile, nil, window)
		if !errors.Is(err, errWindowUnavailable) {
			return client, events, err
		}
		m.mu.Lock()
		current := m.sessions[profile.ID]
		if current == nil || current.generation != generation || !current.Desired {
			m.mu.Unlock()
			return nil, nil, ErrRDPStartCanceled
		}
		if window.display.Load() != windowHidden {
			m.mu.Unlock()
			return nil, nil, err
		}
		current.window = nil
		current.DesktopBackend = webDesktop
		current.WindowFallback = err.Error()
		m.mu.Unlock()
	}
	m.mu.Lock()
	current := m.sessions[profile.ID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		return nil, nil, ErrRDPStartCanceled
	}
	desktop := NewDesktopHub(profile.Width, profile.Height)
	current.desktop = desktop
	m.mu.Unlock()
	return m.newClient(profile, desktop, nil)
}

func (m *SessionManager) newClient(profile Profile, desktop *DesktopHub, window *windowSession) (sessionClient, <-chan error, error) {
	var client sessionClient
	var err error
	if window != nil {
		client, err = m.nativeFactory(profile, m.port(), window)
	} else {
		client, err = m.factory(profile, m.port())
	}
	if err != nil {
		return nil, nil, err
	}
	events := make(chan error, 1)
	client.SetDisconnectHandler(func(err error) {
		if err == nil {
			err = errors.New("RDP 连接已关闭")
		}
		select {
		case events <- err:
		default:
		}
	})
	if desktopClient, ok := client.(desktopSessionClient); ok {
		desktopClient.AttachDesktop(desktop)
	}
	return client, events, nil
}

func (m *SessionManager) login(client sessionClient, profile Profile, password string) error {
	result := make(chan error, 1)
	finished := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), m.loginTimeout)
	defer cancel()
	go func() {
		defer close(finished)
		var err error
		// 支持上下文的客户端可及时取消；兼容客户端由 Close 解除底层传输等待。
		if contextual, ok := client.(interface {
			LoginContext(context.Context, string, string, string) error
		}); ok {
			err = contextual.LoginContext(ctx, profile.Domain, profile.Username, password)
		} else {
			err = client.Login(profile.Domain, profile.Username, password)
		}
		select {
		case result <- err:
		case <-ctx.Done():
		}
	}()
	select {
	case err := <-result:
		if err != nil {
			return fmt.Errorf("%w: %w", ErrRDPConnect, normalizeRDPError(err))
		}
		return nil
	case <-finished:
		select {
		case err := <-result:
			if err != nil {
				return fmt.Errorf("%w: %w", ErrRDPConnect, normalizeRDPError(err))
			}
			return nil
		case <-ctx.Done():
			client.Close()
			return fmt.Errorf("%w（最长等待 %s）", ErrRDPStartTimeout, m.loginTimeout)
		}
	case <-ctx.Done():
		client.Close()
		// 有界等待登录任务退出，避免超时后立刻开启下一次登录。
		join := time.NewTimer(250 * time.Millisecond)
		defer join.Stop()
		select {
		case <-finished:
		case <-join.C:
		}
		return fmt.Errorf("%w（最长等待 %s）", ErrRDPStartTimeout, m.loginTimeout)
	}
}

func (m *SessionManager) failInitial(profileID string, generation uint64, err error) {
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation {
		m.mu.Unlock()
		return
	}
	m.cancelGenerationLocked(current)
	current.Desired = false
	current.State = SessionFailed
	current.LastError = err.Error()
	current.UpdatedAt = time.Now()
	m.completeStartLocked(current, err)
	setRDPFailure(&current.ManagedSessionStatus, err)
	current.CircuitOpen = !current.Retryable
	client, desktop := m.releaseSessionLocked(current)
	m.mu.Unlock()
	notifyWindowProfiles()
	if client != nil {
		client.Close()
	}
	if desktop != nil {
		desktop.Close()
	}
}

func (m *SessionManager) completeStartLocked(session *managedSession, err error) {
	if session.start == nil {
		return
	}
	session.start.err = err
	close(session.start.done)
	session.start = nil
}

func (m *SessionManager) resetSessionActionContextLocked(session *managedSession) {
	m.cancelSessionActionContextLocked(session)
	if client, ok := session.client.(*nativeRDPClient); ok {
		session.actionContext, session.actionCancel = client.connection, client.cancelConnection
		go client.markConnected()
		return
	}
	session.actionContext, session.actionCancel = context.WithCancel(context.Background())
}

func (m *SessionManager) cancelSessionActionContextLocked(session *managedSession) {
	if session == nil {
		return
	}
	if session.actionCancel != nil {
		session.actionCancel()
		session.actionCancel = nil
	}
	session.actionContext = nil
}

func (m *SessionManager) releaseSessionLocked(session *managedSession) (sessionClient, *DesktopHub) {
	m.cancelSessionActionContextLocked(session)
	client := session.client
	desktop := session.desktop
	session.client = nil
	session.desktop = nil
	session.window = nil
	session.DesktopBackend = ""
	session.ReservedBytes = 0
	return client, desktop
}

func (m *SessionManager) cancelGenerationLocked(session *managedSession) {
	if session.cancel == nil {
		return
	}
	close(session.cancel)
	session.cancel = nil
}

func (m *SessionManager) waitForDisconnect(profileID string, generation uint64, cancel <-chan struct{}, events <-chan error) {
	var err error
	select {
	case <-cancel:
		return
	case err = <-events:
	}
	if err == nil {
		err = errors.New("RDP 连接已关闭")
	}
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		return
	}
	if pdu.IsSessionLogoff(err) {
		m.cancelGenerationLocked(current)
		current.Desired = false
		current.generation++
		current.State = SessionStopped
		current.LastError = ""
		current.ReconnectAttempts = 0
		current.CircuitOpen = false
		current.UpdatedAt = time.Now()
		finish := m.beginSessionStopLocked(current)
		m.mu.Unlock()
		release := finish()
		release()
		autoLog.Sugar.Infof("[OneRemote] RDP 用户会话已注销，停止后台托管: profile=%s err=%v", profileID, err)
		return
	}
	disconnectedClient := current.client
	current.client = nil
	m.cancelGenerationLocked(current)
	m.cancelSessionActionContextLocked(current)
	current.generation++
	reconnectGeneration := current.generation
	current.cancel = make(chan struct{})
	current.State = SessionReconnecting
	current.LastError = err.Error()
	setRDPFailure(&current.ManagedSessionStatus, err)
	current.UpdatedAt = time.Now()
	m.mu.Unlock()
	notifyWindowProfiles()
	// 先释放旧传输，再等待被取消的启动操作回滚；旧代清理不能和新代启动交错。
	if disconnectedClient != nil {
		disconnectedClient.Close()
	}
	autoLog.Sugar.Warnf("[OneRemote] RDP 连接中断，准备重连: profile=%s err=%v", profileID, err)
	go m.reconnectLoop(profileID, reconnectGeneration, err)
}

func (m *SessionManager) reconnectLoop(profileID string, generation uint64, disconnectErr error) {
	if err := m.ensureFeatureEnabled(); err != nil {
		m.failReconnect(profileID, generation, err, true)
		return
	}
	profile, err := m.store.Get(profileID)
	if err != nil {
		m.failReconnect(profileID, generation, err, true)
		return
	}
	if err := m.ensureConcurrentSessions(); err != nil {
		m.failReconnect(profileID, generation, err, true)
		return
	}
	password, err := m.store.Password(profile)
	if err != nil {
		m.failReconnect(profileID, generation, err, true)
		return
	}
	if err := m.credentialValidator(profile, password); err != nil {
		if errors.Is(err, ErrRDPCredentialsRejected) {
			m.failReconnect(profileID, generation, err, true)
			return
		}
		autoLog.Sugar.Warnf("[OneRemote] 重连凭据预检无法确定，继续尝试 RDP: profile=%s err=%v", profileID, err)
	}

	maxAttempts := m.maxReconnectAttempts()
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	requireSessionArbitration := requiresSessionArbitration(disconnectErr)
	lastErr := disconnectErr
	cleanupRetry := false
	if _, retryable, _ := classifyRDPError(disconnectErr); !retryable {
		var cleanupErr error
		cleanupRetry, cleanupErr = m.tryCleanupOnLimit(profileID, generation, profile, disconnectErr)
		if !cleanupRetry {
			m.failReconnect(profileID, generation, errors.Join(disconnectErr, cleanupErr), true)
			return
		}
	}
	for {
		m.mu.Lock()
		current := m.sessions[profileID]
		if current == nil || current.generation != generation || !current.Desired {
			m.mu.Unlock()
			return
		}
		attempt := current.ReconnectAttempts + 1
		m.mu.Unlock()
		if attempt > maxAttempts && !cleanupRetry {
			break
		}
		if !m.waitReconnectDelay(profileID, generation, m.reconnectDelayForCause(disconnectErr, attempt)) {
			return
		}
		if !m.waitForExternalSessionRelease(profileID, generation, profile, requireSessionArbitration) {
			return
		}
		if err := m.ensureFirewall(); err != nil {
			m.failReconnect(profileID, generation, err, true)
			return
		}
		if err := m.ensureRDPReady(); err != nil {
			m.failReconnect(profileID, generation, err, true)
			return
		}
		if err := m.ensureConcurrentSessions(); err != nil {
			m.failReconnect(profileID, generation, err, true)
			return
		}

		m.mu.Lock()
		current = m.sessions[profileID]
		if current == nil || current.generation != generation || !current.Desired {
			m.mu.Unlock()
			return
		}
		desktop := current.desktop
		window := current.window
		if !cleanupRetry {
			current.ReconnectAttempts = attempt
		}
		current.UpdatedAt = time.Now()
		m.mu.Unlock()

		client, events, connectErr := m.newClient(profile, desktop, window)
		if connectErr == nil {
			m.mu.Lock()
			current = m.sessions[profileID]
			if current == nil || current.generation != generation || !current.Desired {
				m.mu.Unlock()
				client.Close()
				return
			}
			current.client = client
			m.mu.Unlock()
			connectErr = m.login(client, profile, password)
		}
		if connectErr == nil {
			m.markReconnectConnected(profileID, generation, client, events, profile)
			return
		}
		if client != nil {
			client.Close()
		}
		lastErr = connectErr
		if lastErr == nil {
			lastErr = ErrRDPConnect
		}
		cleanedRetry := cleanupRetry
		cleanupRetry = false
		if cleanedRetry {
			m.failReconnect(profileID, generation, lastErr, true)
			return
		}
		if _, retryable, _ := classifyRDPError(lastErr); !retryable {
			var cleanupErr error
			cleanupRetry, cleanupErr = m.tryCleanupOnLimit(profileID, generation, profile, lastErr)
			if !cleanupRetry {
				m.failReconnect(profileID, generation, errors.Join(lastErr, cleanupErr), true)
				return
			}
			// 清理成功后进入一次额外登录尝试。
			cleanupRetry = true
			continue
		}

		m.mu.Lock()
		current = m.sessions[profileID]
		if current == nil || current.generation != generation || !current.Desired {
			m.mu.Unlock()
			return
		}
		current.State = SessionReconnecting
		current.LastError = lastErr.Error()
		current.Retryable = true
		current.client = nil
		current.ReconnectAttempts = attempt
		current.UpdatedAt = time.Now()
		m.mu.Unlock()
		notifyWindowProfiles()
	}
	if lastErr == nil {
		lastErr = ErrRDPConnect
	}
	m.failReconnect(profileID, generation, fmt.Errorf("重连 %d 次后熔断: %w", maxAttempts, lastErr), true)
}

// tryCleanupOnLimit 只有连接上限错误且显式启用时才允许一次安全清理。
func (m *SessionManager) tryCleanupOnLimit(profileID string, generation uint64, profile Profile, cause error) (bool, error) {
	class, _, _ := classifyRDPError(cause)
	if class != "max_connections" {
		return false, nil
	}
	// 清理期间阻止新连接和档案身份更新，停止操作仍可取消当前代。
	m.profileRequests.RLock()
	defer m.profileRequests.RUnlock()
	if !m.isDesiredGeneration(profileID, generation) {
		return false, ErrRDPStartCanceled
	}
	ids, err := m.disconnectedSessionFinder(profile)
	if err != nil {
		return false, err
	}
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		return false, ErrRDPStartCanceled
	}
	if len(ids) > 0 {
		current.DisconnectedSessionID = ids[0]
	}
	if !profile.AutoLogoffDisconnectedOnLimit || len(ids) == 0 || current.cleanupAttempted {
		m.mu.Unlock()
		return false, nil
	}
	current.cleanupAttempted = true
	m.mu.Unlock()
	if err := m.disconnectedSessionCleanup(profile, 30*time.Second); err != nil {
		return false, err
	}
	return m.isDesiredGeneration(profileID, generation), nil
}

func (m *SessionManager) reconnectDelayForCause(disconnectErr error, attempt int) time.Duration {
	delay := m.reconnectDelay(attempt)
	if attempt != 1 || !requiresSessionArbitration(disconnectErr) {
		return delay
	}
	settleDelay := m.sessionArbitrationDelay
	if settleDelay <= 0 {
		settleDelay = 2 * time.Second
	}
	if delay < settleDelay {
		return settleDelay
	}
	return delay
}

func requiresSessionArbitration(disconnectErr error) bool {
	if t125.IsUserRequestedDisconnect(disconnectErr) {
		return true
	}
	var infoErr *pdu.ErrorInfoError
	return errors.As(disconnectErr, &infoErr) && infoErr != nil &&
		infoErr.Code == pdu.ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION
}

func (m *SessionManager) waitForExternalSessionRelease(profileID string, generation uint64, profile Profile, confirmInactive bool) bool {
	waitTimeout := m.externalSessionWaitTimeout
	if waitTimeout <= 0 {
		waitTimeout = 3 * time.Minute
	}
	deadline := time.Now().Add(waitTimeout)
	// 每次等待均受同一截止时间约束，轮询间隔不能延长仲裁上限。
	wait := func(delay time.Duration) bool {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return true
		}
		return m.waitReconnectDelay(profileID, generation, min(delay, remaining))
	}
	detected := false
	activeConfirmed := false
	inactiveConfirmed := !confirmInactive
	for {
		if !time.Now().Before(deadline) {
			m.mu.Lock()
			if current := m.sessions[profileID]; current != nil && current.generation == generation {
				current.FailureClass, current.Retryable, current.ActionRequired = "timeout", false, "manual_restart"
			}
			m.mu.Unlock()
			m.failReconnect(profileID, generation, fmt.Errorf("等待外部 RDP 会话释放超过 %s", waitTimeout), true)
			return false
		}
		active, err := m.isUserSessionActive(profile)
		if err != nil {
			if !confirmInactive {
				autoLog.Sugar.Warnf("[OneRemote] 重连时检查用户活动会话失败，按普通断线继续: profile=%s err=%v", profileID, err)
				return true
			}
			autoLog.Sugar.Warnf("[OneRemote] 会话仲裁期间检查 WTS 状态失败，保守等待后重试: profile=%s err=%v", profileID, err)
			delay := m.externalSessionConfirmDelay
			if delay <= 0 {
				delay = 250 * time.Millisecond
			}
			if !wait(delay) {
				return false
			}
			continue
		}
		if !active {
			activeConfirmed = false
			if !inactiveConfirmed {
				inactiveConfirmed = true
				delay := m.externalSessionConfirmDelay
				if delay <= 0 {
					delay = 250 * time.Millisecond
				}
				// 会话仲裁期间 WTS 可能短暂查不到新客户端，必须连续两次未占用才允许抢回。
				if !wait(delay) {
					return false
				}
				continue
			}
			if detected {
				autoLog.Sugar.Infof("[OneRemote] 外部 RDP 客户端已释放用户会话，恢复后台托管: profile=%s user=%s", profileID, profile.Username)
			}
			return true
		}
		if confirmInactive {
			inactiveConfirmed = false
		}
		if !activeConfirmed {
			activeConfirmed = true
			delay := m.externalSessionConfirmDelay
			if delay <= 0 {
				delay = 250 * time.Millisecond
			}
			// 断线瞬间 WTS 可能仍短暂保留 Active，复查后再判定为外部客户端接管。
			if !wait(delay) {
				return false
			}
			continue
		}

		m.mu.Lock()
		current := m.sessions[profileID]
		if current == nil || current.generation != generation || !current.Desired {
			m.mu.Unlock()
			return false
		}
		current.State = SessionReconnecting
		current.LastError = fmt.Sprintf("%s: %s", ErrRDPExternalSessionActive, profile.Username)
		setRDPFailure(&current.ManagedSessionStatus, ErrRDPExternalSessionActive)
		current.UpdatedAt = time.Now()
		m.mu.Unlock()
		notifyWindowProfiles()

		if !detected {
			autoLog.Sugar.Infof("[OneRemote] 检测到外部 RDP 客户端接管，暂停抢占并等待其退出: profile=%s user=%s", profileID, profile.Username)
			detected = true
		}
		delay := m.externalSessionPollDelay
		if delay <= 0 {
			delay = 5 * time.Second
		}
		if !wait(delay) {
			return false
		}
	}
}

func (m *SessionManager) waitReconnectDelay(profileID string, generation uint64, delay time.Duration) bool {
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired || current.cancel == nil {
		m.mu.Unlock()
		return false
	}
	canceled := current.cancel
	m.mu.Unlock()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-canceled:
		return false
	}
}

func (m *SessionManager) failReconnect(profileID string, generation uint64, err error, circuitOpen bool) {
	class, _, action := classifyRDPError(err)
	if action == "" {
		action = "manual_restart"
	}
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		return
	}
	m.cancelGenerationLocked(current)
	current.Desired = false
	current.State = SessionFailed
	current.LastError = err.Error()
	current.CircuitOpen = circuitOpen
	current.FailureClass = class
	current.Retryable = false
	current.ActionRequired = action
	current.UpdatedAt = time.Now()
	finish := m.beginSessionStopLocked(current)
	m.mu.Unlock()
	notifyWindowProfiles()
	release := finish()
	release()
}

// classifyRDPError 把协议、凭据和本机能力错误归类为可重试状态。
func classifyRDPError(err error) (string, bool, string) {
	if err == nil {
		return "unknown", true, ""
	}
	if errors.Is(err, ErrRDPMaxConnections) {
		return "max_connections", false, "cleanup_disconnected"
	}
	if errors.Is(err, windows.ERROR_CONNECTION_COUNT_LIMIT) {
		return "max_connections", false, "cleanup_disconnected"
	}
	if errors.Is(err, ErrRDPExternalSessionActive) {
		return "external_session", true, ""
	}
	if errors.Is(err, ErrRDPCredentialsRejected) {
		return "credentials", false, "reauth"
	}
	if errors.Is(err, ErrRDPConcurrentSessionsUnavailable) {
		return "concurrent_unsupported", false, "manual_restart"
	}
	var infoErr *pdu.ErrorInfoError
	if errors.As(err, &infoErr) && infoErr != nil {
		// 服务端拒绝连接或缺少远程连接许可时停止自动重试，避免误判后自动注销。
		if infoErr.Code == 0x00000007 || infoErr.Code == 0x0000010A {
			return "max_connections", false, "cleanup_disconnected"
		}
		if infoErr.Code == 0x0000000A {
			return "credentials", false, "reauth"
		}
		if infoErr.Code == 0x00000009 {
			return "concurrent_unsupported", false, "manual_restart"
		}
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "等待外部 rdp 会话释放超过") {
		return "timeout", false, "manual_restart"
	}
	for _, marker := range []string{"exceeded the maximum number of connections", "maximum number of allowed connections", "maximum number of connections", "maximum number of sessions", "超过最大连接数", "达到会话上限", "errinfo_max_", "max_connections"} {
		if strings.Contains(message, marker) {
			return "max_connections", false, "cleanup_disconnected"
		}
	}
	for _, marker := range []string{"credentials rejected", "credentials were rejected", "logon failure", "wrong password", "authentication rejected", "status_logon_failure", "status_wrong_password", "凭据被拒绝", "密码错误"} {
		if strings.Contains(message, marker) {
			return "credentials", false, "reauth"
		}
	}
	if errors.Is(err, ErrRDPStartTimeout) {
		return "timeout", true, ""
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) {
		if networkErr.Timeout() {
			return "timeout", true, ""
		}
		return "network", true, ""
	}
	if strings.Contains(message, "network") || strings.Contains(message, "connection reset") || strings.Contains(message, "connection refused") {
		return "network", true, ""
	}
	if errors.Is(err, ErrRDPConnect) || errors.Is(err, ErrRDPUnavailable) {
		return "network", true, ""
	}
	return "unknown", true, ""
}

// normalizeRDPError 补充可供 errors.Is 识别的业务错误，同时保留协议原始错误。
func normalizeRDPError(err error) error {
	class, _, _ := classifyRDPError(err)
	switch class {
	case "max_connections":
		return errors.Join(ErrRDPMaxConnections, err)
	case "credentials":
		return errors.Join(ErrRDPCredentialsRejected, err)
	default:
		return err
	}
}

// setRDPFailure 在持有管理器锁时同步结构化错误状态。
func setRDPFailure(status *ManagedSessionStatus, err error) {
	status.FailureClass, status.Retryable, status.ActionRequired = classifyRDPError(err)
}

// clearRDPFailure 清除上一次连接的错误提示。
func clearRDPFailure(status *ManagedSessionStatus) {
	status.FailureClass, status.ActionRequired = "", ""
	status.Retryable = true
	status.DisconnectedSessionID = 0
}

// markReconnectConnected 更新连接状态并启动稳定窗口后的重试计数清零。
func (m *SessionManager) markReconnectConnected(profileID string, generation uint64, client sessionClient, events <-chan error, profile Profile) {
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired {
		m.mu.Unlock()
		client.Close()
		return
	}
	now := time.Now()
	current.client, current.State, current.LastError, current.StartedAt = client, SessionConnected, "", &now
	clearRDPFailure(&current.ManagedSessionStatus)
	current.UpdatedAt = now
	m.resetSessionActionContextLocked(current)
	cancel := current.cancel
	m.mu.Unlock()
	window := m.stableConnectionWindow
	if window <= 0 {
		window = 60 * time.Second
	}
	go func() {
		timer := time.NewTimer(window)
		defer timer.Stop()
		select {
		case <-timer.C:
			m.mu.Lock()
			if s := m.sessions[profileID]; s != nil && s.generation == generation && s.Desired && s.State == SessionConnected {
				s.ReconnectAttempts = 0
				s.cleanupAttempted = false
				s.UpdatedAt = time.Now()
			}
			m.mu.Unlock()
		case <-cancel:
		}
	}()
	notifyWindowProfiles()
	if profile.DisableMachineStartup {
		go m.ensureProfileMachineStartupPolicy(profile)
	}
	go m.runAutoOnConnect(profileID, generation, profile)
	go m.waitForDisconnect(profileID, generation, cancel, events)
}

type grdpSessionClient struct {
	inputMu             sync.Mutex
	viewerMu            sync.Mutex
	viewerStateMu       sync.Mutex
	closeOnce           sync.Once
	client              *grdp.RdpClient
	desktop             *DesktopHub
	idleDelay           time.Duration
	idleTimer           *time.Timer
	viewerActive        bool
	viewerOutputPaused  bool
	viewerRefreshActive bool
	viewerInitialized   bool
	viewerRevision      uint64
	viewerTrackingEnded bool
	removeViewerHandler func()
	setDisplayUpdates   func(bool)
	setGraphicsDecode   func(bool)
	setViewerOutput     func(bool)
	requestRefresh      func()
}

const desktopIdleOutputDelay = 3 * time.Second

func newGRDPSessionClient(profile Profile, port int) (sessionClient, error) {
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("本机 RDP 端口无效: %d", port)
	}
	hostPort := net.JoinHostPort(embeddedRDPHost, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	client := grdp.NewRdpClient(hostPort, profile.Width, profile.Height, func(address string) (net.Conn, error) {
		return dialer.Dial("tcp", address)
	})
	// Keep the default RDP performance flag that disables wallpaper. The game
	// and BetterGI need the interactive desktop and input path, but they do not
	// need a rendered desktop background; requesting wallpaper adds server-side
	// composition and extra pixels to every managed session.
	client.DisableAVC444()
	// OneRemote 会话承载 BetterGI 等会话内自动化，画面恢复不得切换远端显示输出状态。
	client.EnableAutomationSafeMode()
	if rdpH264BackendCompiled() {
		autoLog.Sugar.Infof("[OneRemote] grdp H.264 后端已编译，将按 FFmpeg 能力协商硬件解码")
	} else {
		autoLog.Sugar.Infof("[OneRemote] grdp 使用纯 Go 图形路径；如需 H.264 硬件解码，请使用 h264 构建并提供 FFmpeg DLL")
	}
	return &grdpSessionClient{
		client:            client,
		idleDelay:         desktopIdleOutputDelay,
		setDisplayUpdates: client.SetDisplayUpdates,
		setGraphicsDecode: client.SetGraphicsDecodeEnabled,
		setViewerOutput:   client.SetViewerOutputEnabled,
		requestRefresh:    client.RequestRefresh,
	}, nil
}

func (c *grdpSessionClient) SetDisconnectHandler(handler func(error)) {
	originalHandler := handler
	handler = func(err error) {
		c.detachViewerTracking()
		originalHandler(err)
	}
	c.client.OnError(handler)
	c.client.OnClose(func() { handler(errors.New("RDP 连接已关闭")) })
}

func (c *grdpSessionClient) AttachDesktop(desktop *DesktopHub) {
	c.viewerMu.Lock()
	c.desktop = desktop
	c.viewerMu.Unlock()
	removeHandler := desktop.SetSubscriberChangeHandler(c.syncViewerState)
	c.viewerMu.Lock()
	trackingEnded := c.viewerTrackingEnded
	if !trackingEnded {
		c.removeViewerHandler = removeHandler
	}
	c.viewerMu.Unlock()
	if trackingEnded {
		removeHandler()
		return
	}
	if c.client != nil {
		c.client.OnBitmap(c.paintBitmaps)
	}
	// 即使没有网页查看者，也必须保持远端图形桌面活动，避免会话内自动化失去交互桌面。
	if c.setDisplayUpdates != nil {
		c.setDisplayUpdates(true)
	}
	c.syncViewerState()
}

func (c *grdpSessionClient) paintBitmaps(bitmaps []grdp.Bitmap) {
	c.viewerMu.Lock()
	desktop := c.desktop
	trackingEnded := c.viewerTrackingEnded
	c.viewerMu.Unlock()
	if desktop == nil || trackingEnded || !desktop.HasSubscribers() {
		return
	}
	for i := range bitmaps {
		if !desktop.HasSubscribers() {
			return
		}
		bitmap := &bitmaps[i]
		bytesPerPixel := bitmap.BitsPerPixel
		width := min(bitmap.Width, bitmap.DestRight-bitmap.DestLeft+1)
		height := min(bitmap.Height, bitmap.DestBottom-bitmap.DestTop+1)
		if width <= 0 || height <= 0 || bytesPerPixel < 2 || bytesPerPixel > 4 ||
			bitmap.Height > len(bitmap.Data)/bytesPerPixel/bitmap.Width {
			continue
		}
		pixels := bitmap.RGBA()
		if width != bitmap.Width || height != bitmap.Height {
			pixels = pixels.SubImage(image.Rect(0, 0, width, height)).(*image.RGBA)
		}
		desktop.Update(bitmap.DestLeft, bitmap.DestTop, pixels)
	}
}

func (c *grdpSessionClient) syncViewerState() {
	c.viewerMu.Lock()
	if c.viewerTrackingEnded || c.desktop == nil {
		c.viewerMu.Unlock()
		return
	}
	active := c.desktop.HasSubscribers()
	if !c.viewerInitialized {
		c.viewerInitialized = true
		c.viewerActive = active
		c.viewerRevision++
		revision := c.viewerRevision
		c.cancelIdleTimerLocked()
		if !active {
			c.scheduleIdleOutputLocked(revision)
		}
		c.viewerMu.Unlock()
		if active {
			c.activateViewer(revision)
		}
		return
	}
	if active {
		wasActive := c.viewerActive
		c.viewerActive = true
		c.cancelIdleTimerLocked()
		if !wasActive {
			c.viewerRevision++
		}
		revision := c.viewerRevision
		c.viewerMu.Unlock()
		if !wasActive {
			c.activateViewer(revision)
		}
		return
	}
	if !c.viewerActive {
		c.viewerMu.Unlock()
		return
	}
	c.viewerActive = false
	c.viewerRevision++
	revision := c.viewerRevision
	c.cancelIdleTimerLocked()
	c.scheduleIdleOutputLocked(revision)
	c.viewerMu.Unlock()
}

func (c *grdpSessionClient) scheduleIdleOutputLocked(revision uint64) {
	delay := c.idleDelay
	if delay <= 0 {
		delay = desktopIdleOutputDelay
	}
	c.idleTimer = time.AfterFunc(delay, func() {
		c.pauseViewerOutputIfIdle(revision)
	})
}

func (c *grdpSessionClient) pauseViewerOutputIfIdle(revision uint64) {
	c.viewerMu.Lock()
	c.idleTimer = nil
	if c.viewerTrackingEnded || c.desktop == nil || c.viewerRevision != revision ||
		c.viewerActive || c.desktop.HasSubscribers() {
		c.viewerMu.Unlock()
		return
	}
	c.viewerMu.Unlock()
	c.applyIdleOutputPause(revision)
}

func (c *grdpSessionClient) applyIdleOutputPause(revision uint64) {
	c.viewerStateMu.Lock()
	defer c.viewerStateMu.Unlock()

	c.viewerMu.Lock()
	if c.viewerTrackingEnded || c.viewerRevision != revision || c.viewerActive || c.desktop == nil {
		c.viewerMu.Unlock()
		return
	}
	if c.desktop.HasSubscribers() {
		c.viewerMu.Unlock()
		return
	}
	c.viewerOutputPaused = true
	setGraphicsDecode := c.setGraphicsDecode
	setViewerOutput := c.setViewerOutput
	c.viewerMu.Unlock()

	// Keep the RDP session's remote desktop active for BetterGI, but stop
	// decoding pixels locally while no browser is watching. This avoids the
	// expensive H.264/bitmap work without sending SuppressOutput to Windows.
	if setGraphicsDecode != nil {
		setGraphicsDecode(false)
	}
	if setViewerOutput != nil {
		setViewerOutput(false)
	}
}

func (c *grdpSessionClient) activateViewer(revision uint64) {
	c.viewerStateMu.Lock()

	c.viewerMu.Lock()
	if c.viewerTrackingEnded || c.viewerRevision != revision || !c.viewerActive {
		c.viewerMu.Unlock()
		c.viewerStateMu.Unlock()
		return
	}
	wasPaused := c.viewerOutputPaused
	if wasPaused {
		c.viewerOutputPaused = false
	}
	setGraphicsDecode := c.setGraphicsDecode
	setViewerOutput := c.setViewerOutput
	c.viewerMu.Unlock()

	if wasPaused {
		if setGraphicsDecode != nil {
			setGraphicsDecode(true)
		}
		if setViewerOutput != nil {
			setViewerOutput(true)
		}
	}
	c.viewerStateMu.Unlock()
	c.queueViewerRefresh(revision)
}

func (c *grdpSessionClient) queueViewerRefresh(revision uint64) {
	c.viewerMu.Lock()
	if c.viewerTrackingEnded || c.viewerRevision != revision || !c.viewerActive ||
		c.viewerRefreshActive || c.requestRefresh == nil {
		c.viewerMu.Unlock()
		return
	}
	c.viewerRefreshActive = true
	requestRefresh := c.requestRefresh
	c.viewerMu.Unlock()

	go func() {
		// 普通刷新可能遇到阻塞网络，异步执行避免卡住网页订阅和会话关闭。
		requestRefresh()
		c.viewerMu.Lock()
		c.viewerRefreshActive = false
		nextRevision := c.viewerRevision
		retry := !c.viewerTrackingEnded && c.viewerActive && nextRevision != revision
		c.viewerMu.Unlock()
		if retry {
			// 刷新期间发生关闭再重开时，为最新查看者边沿补一次刷新。
			c.queueViewerRefresh(nextRevision)
		}
	}()
}

func (c *grdpSessionClient) cancelIdleTimerLocked() {
	if c.idleTimer != nil {
		c.idleTimer.Stop()
		c.idleTimer = nil
	}
}

func (c *grdpSessionClient) detachViewerTracking() {
	c.viewerMu.Lock()
	if c.viewerTrackingEnded {
		c.viewerMu.Unlock()
		return
	}
	c.viewerTrackingEnded = true
	c.viewerRevision++
	c.cancelIdleTimerLocked()
	removeHandler := c.removeViewerHandler
	c.removeViewerHandler = nil
	c.viewerMu.Unlock()
	if removeHandler != nil {
		removeHandler()
	}
}

func (c *grdpSessionClient) SendDesktopInput(input DesktopInput) error {
	c.inputMu.Lock()
	defer c.inputMu.Unlock()
	width, height := 0, 0
	if c.desktop != nil {
		width, height = c.desktop.Dimensions()
	}
	clampPoint := func() (int, int) {
		x, y := input.X, input.Y
		if width > 0 {
			x = max(0, min(x, width-1))
		}
		if height > 0 {
			y = max(0, min(y, height-1))
		}
		return x, y
	}
	switch input.Type {
	case "mouseMove":
		x, y := clampPoint()
		c.client.MouseMove(x, y)
	case "mouseDown":
		x, y := clampPoint()
		c.client.MouseDown(input.Button, x, y)
	case "mouseUp":
		x, y := clampPoint()
		c.client.MouseUp(input.Button, x, y)
	case "wheel":
		c.client.MouseWheel(max(-10, min(input.Delta, 10)))
	case "keyDown":
		if input.ScanCode <= 0 || input.ScanCode > 0xE0FF {
			return errors.New("无效的键盘扫描码")
		}
		c.client.KeyDown(input.ScanCode)
	case "keyUp":
		if input.ScanCode <= 0 || input.ScanCode > 0xE0FF {
			return errors.New("无效的键盘扫描码")
		}
		c.client.KeyUp(input.ScanCode)
	case "text":
		if err := validateDesktopTextInput(input.Text); err != nil {
			return err
		}
		if err := c.client.SendUnicodeText(input.Text); err != nil {
			return err
		}
	case "shortcut":
		actions, err := desktopShortcutKeyActions(input.Shortcut)
		if err != nil {
			return err
		}
		for _, action := range actions {
			if action.keyDown {
				c.client.KeyDown(action.scanCode)
			} else {
				c.client.KeyUp(action.scanCode)
			}
		}
	default:
		return errors.New("不支持的桌面输入事件")
	}
	return nil
}

func (c *grdpSessionClient) Login(domain, username, password string) error {
	// TLS 内部错误由远端返回，附上排查入口并保留原始错误供日志分析。
	err := c.client.Login(domain, username, password)
	if err != nil && strings.Contains(err.Error(), "tls: internal error") {
		return fmt.Errorf("RDP CredSSP/NLA 协商被远端中止：请先使用系统远程桌面 mstsc 连接同一地址和同一账户；若同样失败，请检查账户密码、远程桌面 NLA 设置、证书及事件查看器中的 Schannel/TerminalServices 日志；若仅 ABGI 失败，请反馈 Windows 版本和相关日志。原始错误：%w", err)
	}
	if err == nil {
		return nil
	}
	return normalizeRDPError(err)
}

func (c *grdpSessionClient) Close() {
	c.closeOnce.Do(func() {
		c.detachViewerTracking()
		// 先关闭传输以解除可能阻塞的输入写入，再等待当前输入处理退出。
		if c.client != nil {
			c.client.Close()
		}
		c.inputMu.Lock()
		c.inputMu.Unlock()
	})
}

var (
	defaultProfileStore = NewProfileStore("one_remote_profiles.json")
	defaultManager      = newDefaultSessionManager()
)

func (target nativeCommandTarget) runBoundAction(actionID string) error {
	if actionID == "" {
		return errors.New("请先选择预定程序")
	}
	if target.manager == nil || target.connection == nil {
		return ErrDesktopUnavailable
	}
	current, enqueue, err := target.manager.boundActionTarget(target.profile.ID)
	if err != nil {
		return err
	}
	if current != target.connection {
		return ErrDesktopUnavailable
	}
	saved, err := target.manager.store.Get(target.profile.ID)
	if err != nil {
		return err
	}
	if !slices.Contains(saved.SessionActionIDs, actionID) {
		return fmt.Errorf("预定程序未绑定到该 RDP 档案: %s", actionID)
	}
	return runBoundActionWithEnqueuer(target.connection, target.profile, actionID, enqueue)
}

func (target nativeCommandTarget) logoff() error {
	m := target.manager
	if m == nil || target.connection == nil {
		return ErrDesktopUnavailable
	}
	if err := target.connection.Err(); err != nil {
		return err
	}
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	return logoffManagedRDPProfile(target.profile, sessionLogoffDependencies{
		findSessionID:   logoutFindSessionID,
		sessionIdentity: validatedSessionIdentity,
		listProfiles: func() ([]ProfileView, error) {
			return []ProfileView{target.profile.View()}, nil
		},
		stopProfile: func(id string) error {
			var err error
			release, err = m.stopProfile(id, target.connection)
			return err
		},
		forceLogoff: func(id string) error {
			if release == nil {
				return ErrDesktopUnavailable
			}
			return logoutForce(id)
		},
	})
}

func newDefaultSessionManager() *SessionManager {
	manager := NewSessionManager(defaultProfileStore, configuredLocalPort, newGRDPSessionClient)
	manager.ensureRDPReady = func() error { return ensureLocalRDPReady(configuredLocalPort()) }
	manager.ensureFeatureEnabled = ensureRDPFeatureEnabled
	manager.isUserSessionActive = isWindowsUserSessionActive
	manager.credentialValidator = validateWindowsCredentials
	manager.maxActiveSessions = configuredMaxActiveSessions
	manager.maxDesktopBytes = configuredMaxDesktopBytes
	manager.maxReconnectAttempts = configuredMaxReconnectAttempts
	return manager
}

func ensureLocalRDPReady(port int) error {
	if localRDPListenerAvailable(port) {
		return nil
	}

	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("%w: 无法连接 Windows 服务管理器: %v", ErrRDPUnavailable, err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService("TermService")
	if err != nil {
		return fmt.Errorf("%w: 无法打开 TermService: %v", ErrRDPUnavailable, err)
	}
	defer service.Close()

	status, err := service.Query()
	if err != nil {
		return fmt.Errorf("%w: 无法查询 TermService: %v", ErrRDPUnavailable, err)
	}
	if status.State != svc.Running && status.State != svc.StartPending {
		if err := service.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			if errors.Is(err, windows.ERROR_VIRUS_INFECTED) || errors.Is(err, windows.ERROR_VIRUS_DELETED) {
				return fmt.Errorf("%w: TermService 被 Windows 安全机制阻止（错误 %v）", ErrRDPUnavailable, err)
			}
			return fmt.Errorf("%w: 无法启动 TermService: %v", ErrRDPUnavailable, err)
		}
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		status, err = service.Query()
		if err != nil {
			return fmt.Errorf("%w: 无法确认 TermService 状态: %v", ErrRDPUnavailable, err)
		}
		if status.State == svc.Running && localRDPListenerAvailable(port) {
			return nil
		}
		if status.State == svc.Stopped && status.Win32ExitCode != 0 {
			if status.Win32ExitCode == uint32(windows.ERROR_VIRUS_INFECTED) || status.Win32ExitCode == uint32(windows.ERROR_VIRUS_DELETED) {
				return fmt.Errorf("%w: TermService 被 Windows 安全机制阻止（Windows 错误 %d）", ErrRDPUnavailable, status.Win32ExitCode)
			}
			return fmt.Errorf("%w: TermService 启动后退出（Windows 错误 %d）", ErrRDPUnavailable, status.Win32ExitCode)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%w: TermService 未在 10 秒内监听 %s:%d", ErrRDPUnavailable, embeddedRDPHost, port)
}

func localRDPListenerAvailable(port int) bool {
	address := net.JoinHostPort(embeddedRDPHost, fmt.Sprintf("%d", port))
	connection, err := net.DialTimeout("tcp", address, 300*time.Millisecond)
	if err != nil {
		return false
	}
	connection.Close()
	return true
}

func configuredLocalPort() int {
	return embeddedRDPPort
}

func EffectiveMode() string {
	mode := strings.ToLower(strings.TrimSpace(config.Cfg.OneRemote.Mode))
	if mode == "external" || mode == "embedded" {
		return mode
	}
	if strings.TrimSpace(config.Cfg.OneRemote.LogFilePath) != "" {
		return "external"
	}
	return "embedded"
}

func StartAutoProfiles() {
	if err := ensureRDPFeatureEnabled(); err != nil {
		autoLog.Sugar.Infof("[OneRemote] RDP 功能未启用，跳过自动启动")
		return
	}
	if EffectiveMode() != "embedded" {
		return
	}
	defaultManager.StartAutoProfiles()
}

func ApplyConfig() error {
	defer notifyWindowProfiles()
	if err := ensureRDPFeatureEnabled(); err != nil {
		Shutdown()
		return nil
	}
	if EffectiveMode() == "embedded" {
		defaultManager.StartAutoProfiles()
		return nil
	}
	Shutdown()
	return nil
}

func Shutdown() {
	defaultManager.Shutdown()
	if err := CloseNativeDesktopWall(); err != nil {
		autoLog.Sugar.Warnf("[OneRemote] 关闭本机桌面墙失败: %v", err)
	}
}

// ShutdownWithContext 为主进程退出提供有界的 OneRemote 清理入口。
func ShutdownWithContext(ctx context.Context) error {
	defaultManager.Shutdown()
	return CloseNativeDesktopWallWithContext(ctx)
}

func ensureRDPFeatureEnabled() error {
	if auth.IsRDPEnabled() {
		return nil
	}
	return fmt.Errorf("%w，请在 abgiUser.yaml 中设置 sys_config.rdp_enabled: true", ErrRDPFeatureDisabled)
}

func LocalRDPReachability() (bool, string) {
	address := net.JoinHostPort(embeddedRDPHost, fmt.Sprintf("%d", configuredLocalPort()))
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return false, err.Error()
	}
	conn.Close()
	return true, ""
}

// runAutoOnConnect 在 RDP 会话首次连接或重连成功后，按当前档案配置运行本次连接的任务。
func (m *SessionManager) runAutoOnConnect(profileID string, generation uint64, profile Profile) {
	m.mu.Lock()
	current := m.sessions[profileID]
	if current == nil || current.generation != generation || !current.Desired || current.State != SessionConnected || current.actionContext == nil {
		m.mu.Unlock()
		return
	}
	ctx, enqueue := current.actionContext, m.enqueueBoundAction
	m.mu.Unlock()

	saved, err := m.store.Get(profileID)
	if err == nil && saved.AutoRunSessionActions {
		err = runBoundActions(ctx, saved, enqueue)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.sessions[profileID]; current != nil && current.generation == generation && ctx.Err() == nil {
		current.SessionActionError = ""
		if err != nil {
			current.SessionActionError = err.Error()
			autoLog.Sugar.Warnf("[OneRemote] 连接后运行预定程序失败: profile=%s err=%v", profile.Name, err)
		}
	}
}
