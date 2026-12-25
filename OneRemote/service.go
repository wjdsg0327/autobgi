package OneRemote

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var (
	logoutFindSessionID = FindSessionIDByUsername
	logoutForce         = ForceLogoff
)

// 获取所有多用户
func GetMultiUsers(context *gin.Context) {

	sessions, err := GetDetailedSessions()
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"status": "success", "data": sessions})
}

// 启动1Remote用户
func StartMultiUser(context *gin.Context) {
	var request struct {
		ProfileID string `json:"profileId"`
	}
	if context.Request.ContentLength != 0 {
		if err := context.ShouldBindJSON(&request); err != nil {
			context.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
	}
	if strings.TrimSpace(request.ProfileID) != "" {
		if err := StartRDPProfile(strings.TrimSpace(request.ProfileID)); err != nil {
			writeProfileError(context, err)
			return
		}
		context.JSON(http.StatusOK, gin.H{"message": "success"})
		return
	}
	value := context.Query("launcher")
	if value == "" {
		value = context.Query("username")
	}
	if value == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "launcher is empty"})
		return
	}

	if EffectiveMode() == "embedded" {
		if profile, resolveErr := defaultProfileStore.Resolve(value); resolveErr == nil {
			if err := StartRDPProfile(profile.ID); err != nil {
				writeProfileError(context, err)
				return
			}
			context.JSON(http.StatusOK, gin.H{"message": "success"})
			return
		} else if !errors.Is(resolveErr, ErrProfileNotFound) {
			writeProfileError(context, resolveErr)
			return
		}
	}

	if err := StartOneRemoteUser(value); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

// 注销1Remote用户
func LogoutMultiUser(context *gin.Context) {
	var request struct {
		ProfileID string `json:"profileId"`
	}
	if context.Request.ContentLength != 0 {
		if err := context.ShouldBindJSON(&request); err != nil {
			context.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
	}
	sessionID := context.Query("id")
	if sessionID == "" {
		sessionID = context.Query("sessionID")
	}
	username := strings.TrimSpace(context.Query("username"))
	if strings.TrimSpace(request.ProfileID) != "" {
		if err := LogoffRDPProfile(strings.TrimSpace(request.ProfileID)); err != nil {
			writeProfileError(context, err)
			return
		}
		context.JSON(http.StatusOK, gin.H{"message": "success"})
		return
	}
	if sessionID == "" && username == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "id/sessionID/username/profileId is empty"})
		return
	}
	if err := logoffSessionAndStopManagedProfile(sessionID, username, currentSessionLogoffDependencies()); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func StopMultiUser(context *gin.Context) {
	if EffectiveMode() != "embedded" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "外部模式不支持由 ABGI 停止连接"})
		return
	}
	var request struct {
		ProfileID string `json:"profileId"`
	}
	if err := context.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ProfileID) == "" {
		context.JSON(http.StatusBadRequest, gin.H{"error": "profileId 不能为空"})
		return
	}
	profileID := strings.TrimSpace(request.ProfileID)
	if _, err := defaultProfileStore.Get(profileID); err != nil {
		writeProfileError(context, err)
		return
	}
	if err := defaultManager.StopProfile(profileID); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func ListProfiles(context *gin.Context) {
	profiles, err := defaultProfileStore.List()
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"status": "success", "data": profiles})
}

func CreateProfile(context *gin.Context) {
	saveUnboundProfile(context, "")
}

func UpdateProfile(context *gin.Context) {
	saveUnboundProfile(context, context.Param("id"))
}

func saveUnboundProfile(context *gin.Context, id string) {
	var input ProfileInput
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
		return
	}
	if len(input.SessionActionIDs) > 0 {
		writeProfileError(context, errSessionActionBindingRequired)
		return
	}
	WriteRDPProfile(context, id, input)
}

func WriteRDPProfile(context *gin.Context, id string, input ProfileInput) {
	var profile ProfileView
	var err error
	status := http.StatusOK
	if id == "" {
		profile, err = defaultProfileStore.create(input, applyCreatedProfileSystemSettings)
		status = http.StatusCreated
	} else {
		profile, err = defaultManager.UpdateProfile(id, input, applyUpdatedProfileSystemSettings)
	}
	if err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(status, gin.H{"status": "success", "data": profile})
	notifyWindowProfiles()
}

func DeleteProfile(context *gin.Context) {
	id := context.Param("id")
	profile, err := defaultProfileStore.Get(id)
	if err != nil {
		writeProfileError(context, err)
		return
	}
	hiddenRestored := false
	startupRestored := false
	if profile.HideFromLogin {
		if err := setWindowsUserHiddenFunc(profile.Domain, profile.Username, false); err != nil {
			writeProfileError(context, err)
			return
		}
		hiddenRestored = true
	}
	if profile.DisableMachineStartup {
		if err := setWindowsUserMachineStartupFunc(profile.Domain, profile.Username, false); err != nil {
			if hiddenRestored {
				_ = setWindowsUserHiddenFunc(profile.Domain, profile.Username, true)
			}
			writeProfileError(context, err)
			return
		}
		startupRestored = true
	}
	if err := defaultManager.deleteStoredProfile(id); err != nil {
		if startupRestored {
			_ = setWindowsUserMachineStartupFunc(profile.Domain, profile.Username, true)
		}
		if hiddenRestored {
			_ = setWindowsUserHiddenFunc(profile.Domain, profile.Username, true)
		}
		writeProfileError(context, err)
		return
	}
	notifyWindowProfiles()
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func GetRDPStatus(context *gin.Context) {
	reachable, reachabilityError := LocalRDPReachability()
	protectedAccounts, protectionError := protectedAccountStatus()
	preferences, preferenceErr := defaultManager.preferences.snapshot()
	nativeProfiles := make(map[string]bool, len(preferences))
	for id := range preferences {
		nativeProfiles[id] = true
	}
	var preferenceError string
	if preferenceErr != nil {
		preferenceError = preferenceErr.Error()
	}
	context.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"mode":                  EffectiveMode(),
			"localWindowActions":    localWindowRequest(context.Request),
			"nativeProfiles":        nativeProfiles,
			"windowPreferenceError": preferenceError,
			"localHost":             embeddedRDPHost,
			"localPort":             configuredLocalPort(),
			"reachable":             reachable,
			"reachabilityError":     reachabilityError,
			"concurrentSessions":    currentConcurrentRDPStatus(),
			"managedSessions":       defaultManager.Statuses(),
			"firewall":              configuredFirewallStatus(),
			"protected": gin.H{
				"accounts": protectedAccounts,
				"error":    protectionError,
			},
			"resources":     defaultManager.ResourceStatus(),
			"commonStartup": inspectCommonStartupFolder(),
		},
	})
}

func writeProfileError(context *gin.Context, err error) {
	// 统一补充协议错误的业务标记，保证直接返回的底层错误也可映射。
	err = normalizeRDPError(err)
	switch {
	case errors.Is(err, ErrRDPMaxConnections):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, errNativeDesktop), errors.Is(err, errWindowBusy), errors.Is(err, errWindowMode):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, errWindowUnavailable):
		context.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, ErrProfileNotFound):
		context.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrProfileConflict), errors.Is(err, ErrProfileSessionMismatch), errors.Is(err, ErrProfileBusy):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrProfileInvalid):
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrProtectedAccount), errors.Is(err, errSessionActionBindingRequired):
		context.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPFeatureDisabled):
		context.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrFirewallUnsafe):
		context.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPResourceLimit):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPExternalSessionActive):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPConcurrentSessionsUnavailable):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPCredentialsRejected):
		context.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPStartTimeout):
		context.JSON(http.StatusGatewayTimeout, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRDPConnect):
		context.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	case errors.Is(err, ErrDesktopUnavailable):
		context.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// CleanupDisconnectedProfile 安全清理档案的断开会话，并按请求重新启动。
func CleanupDisconnectedProfile(context *gin.Context) {
	var request struct {
		Reconnect bool `json:"reconnect"`
	}
	if err := context.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		context.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
		return
	}
	id := strings.TrimSpace(context.Param("id"))
	if err := defaultManager.cleanupDisconnectedProfile(id); err != nil {
		writeProfileError(context, err)
		return
	}
	if request.Reconnect {
		if err := defaultManager.connectProfile(id, false, true); err != nil {
			writeProfileError(context, err)
			return
		}
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

// cleanupDisconnectedProfile 串行化档案修改与清理，取消后台重连以避免清理期间抢回会话。
func (m *SessionManager) cleanupDisconnectedProfile(id string) error {
	m.profileRequests.RLock()
	defer m.profileRequests.RUnlock()
	profile, err := m.store.Get(id)
	if err != nil {
		return err
	}
	m.mu.Lock()
	current := m.sessions[id]
	busy := current != nil && current.Desired && (current.State == SessionStarting || current.State == SessionConnected)
	m.mu.Unlock()
	if busy {
		return ErrProfileBusy
	}
	if release, err := m.stopProfile(id, nil); err != nil {
		return err
	} else if release != nil {
		release()
	}
	if err := m.disconnectedSessionCleanup(profile, 30*time.Second); err != nil {
		return err
	}
	m.mu.Lock()
	if current := m.sessions[id]; current != nil {
		clearRDPFailure(&current.ManagedSessionStatus)
		current.CircuitOpen = false
		current.LastError = ""
		current.UpdatedAt = time.Now()
	}
	m.mu.Unlock()
	notifyWindowProfiles()
	return nil
}

// 电脑性能查询
func GetPerformance(context *gin.Context) {
	performance, err := GetSystemPerformance()
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	context.JSON(http.StatusOK, gin.H{"status": "success", "data": performance})
}

// GetProfilePasswordPolicy 查询 RDP 档案关联 Windows 账户的密码过期策略。
func GetProfilePasswordPolicy(context *gin.Context) {
	profile, err := defaultProfileStore.Get(strings.TrimSpace(context.Param("id")))
	if err != nil {
		writeProfileError(context, err)
		return
	}
	neverExpires, err := GetWindowsUserPasswordNeverExpires(profile.Domain, profile.Username)
	if err != nil {
		context.JSON(http.StatusOK, gin.H{
			"status": "success",
			"data":   gin.H{"supported": false, "error": err.Error()},
		})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   gin.H{"supported": true, "neverExpires": neverExpires},
	})
}

// SetProfilePasswordNeverExpires 设置档案关联账户的密码是否永不过期。
func SetProfilePasswordNeverExpires(context *gin.Context) {
	var request struct {
		NeverExpires *bool `json:"neverExpires" binding:"required"`
	}
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
		return
	}
	profile, err := defaultProfileStore.Get(strings.TrimSpace(context.Param("id")))
	if err != nil {
		writeProfileError(context, err)
		return
	}
	if err := SetWindowsUserPasswordNeverExpires(profile.Domain, profile.Username, *request.NeverExpires); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}
