package abgiObs

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/config"

	"github.com/andreykaipov/goobs"
	"github.com/andreykaipov/goobs/api/events"
	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/record"
	"github.com/andreykaipov/goobs/api/requests/stream"
)

const (
	replaySaveTimeout = 8 * time.Second
	obsSourceAudioCap = 1 << 1
)

// Manager 统一管理 OBS 连接、请求串行化、事件快照和重连生命周期。
// connectMu 防止并发重复建连；requestMu 避免响应交叉；replayMu 保证一次只保存一个回放；
// mu 仅保护客户端指针、连接代次和状态快照。
type Manager struct {
	configProvider func() ConnectionConfig
	factory        clientFactory

	connectMu sync.Mutex
	requestMu sync.Mutex
	replayMu  sync.Mutex
	mu        sync.RWMutex

	client            obsClient
	generation        uint64
	connectedAddress  string
	connectedPassword string
	availableRequests map[string]struct{}
	status            OBSStatus
	replaySaved       chan string
}

// currentConnectionConfig 每次读取最新全局配置，确保保存配置后无需重启程序。
func currentConnectionConfig() ConnectionConfig {
	return ConnectionConfig{
		Enabled:  config.Cfg.ScreenRecord.IsRecord,
		Address:  strings.TrimSpace(config.Cfg.ScreenRecord.StartScreen),
		Password: config.Cfg.ScreenRecord.EndScreen,
		SavePath: strings.TrimSpace(config.Cfg.ScreenRecord.ObsSavePath),
	}
}

// NewManager 创建 OBS 管理器；configProvider 会在每次连接或保存媒体时重新读取。
func NewManager(configProvider func() ConnectionConfig) *Manager {
	return newManager(configProvider, newGoobsClient)
}

// newManager 保留工厂注入入口，生产环境和假 OBS 客户端共用同一套生命周期逻辑。
func newManager(configProvider func() ConnectionConfig, factory clientFactory) *Manager {
	if configProvider == nil {
		configProvider = currentConnectionConfig
	}
	return &Manager{
		configProvider:    configProvider,
		factory:           factory,
		availableRequests: make(map[string]struct{}),
		replaySaved:       make(chan string, 1),
		status: OBSStatus{
			ProtocolVersion: goobs.ProtocolVersion,
			UpdatedAt:       time.Now(),
		},
	}
}

// DefaultManager 是兼容现有包级函数的默认管理器。
var DefaultManager = NewManager(currentConnectionConfig)

// EnsureConnected 复用有效连接；配置变化或连接失效时只允许一个调用者执行重连。
func (m *Manager) EnsureConnected() error {
	cfg := m.configProvider()
	if !cfg.Enabled {
		return fmt.Errorf("%w: 录屏功能未启用", ErrOBSUnavailable)
	}
	if cfg.Address == "" {
		return fmt.Errorf("%w: 未配置 OBS WebSocket 地址", ErrOBSUnavailable)
	}

	m.mu.RLock()
	connected := m.client != nil && m.connectedAddress == cfg.Address && m.connectedPassword == cfg.Password
	m.mu.RUnlock()
	if connected {
		return nil
	}

	m.connectMu.Lock()
	defer m.connectMu.Unlock()

	m.mu.RLock()
	connected = m.client != nil && m.connectedAddress == cfg.Address && m.connectedPassword == cfg.Password
	m.mu.RUnlock()
	if connected {
		return nil
	}

	client, err := m.factory(cfg.Address, cfg.Password)
	if err != nil {
		connectionErr := friendlyOBSConnectionError(err)
		m.setError(connectionErr)
		return connectionErr
	}

	version, err := client.GetVersion()
	if err != nil {
		_ = client.Disconnect()
		m.setError(fmt.Errorf("%w: 读取 OBS 版本失败: %v", ErrOBSUnavailable, err))
		return fmt.Errorf("%w: 读取 OBS 版本失败: %v", ErrOBSUnavailable, err)
	}
	recordDirectory, _ := client.GetRecordDirectory()

	requests := make(map[string]struct{}, len(version.AvailableRequests))
	for _, name := range version.AvailableRequests {
		requests[name] = struct{}{}
	}

	m.mu.Lock()
	previous := m.client
	m.generation++
	generation := m.generation
	m.client = client
	m.connectedAddress = cfg.Address
	m.connectedPassword = cfg.Password
	m.availableRequests = requests
	m.status.Connected = true
	m.status.LastError = ""
	m.status.LastErrorAt = nil
	m.status.OBSVersion = version.ObsVersion
	m.status.WebSocketVersion = version.ObsWebSocketVersion
	m.status.ProtocolVersion = goobs.ProtocolVersion
	m.status.RPCVersion = version.RpcVersion
	m.status.Platform = version.Platform
	m.status.PlatformDescription = version.PlatformDescription
	m.status.ConfiguredSavePath = cfg.SavePath
	if recordDirectory != nil {
		m.status.RecordDirectory = recordDirectory.RecordDirectory
	}
	m.status.DirectoryMismatch = directoriesDiffer(m.status.RecordDirectory, cfg.SavePath)
	m.status.Capabilities = capabilitiesFromRequests(requests)
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()

	if previous != nil && previous != client {
		_ = previous.Disconnect()
	}
	go m.listen(client, generation)
	autoLog.Sugar.Infof("已连接到 OBS WebSocket (%s)，OBS %s，obs-websocket %s", cfg.Address, version.ObsVersion, version.ObsWebSocketVersion)
	return nil
}

// listen 消费 OBS 事件。generation 用于忽略旧连接关闭前迟到的事件。
func (m *Manager) listen(client obsClient, generation uint64) {
	client.Listen(func(event any) {
		m.mu.RLock()
		current := m.client == client && m.generation == generation
		m.mu.RUnlock()
		if current {
			m.handleEvent(event)
		}
	})

	m.mu.Lock()
	if m.client == client && m.generation == generation {
		now := time.Now()
		m.client = nil
		m.status.Connected = false
		m.status.LastError = "OBS WebSocket 连接已断开"
		m.status.LastErrorAt = &now
		m.status.UpdatedAt = now
	}
	m.mu.Unlock()
}

// handleEvent 只更新轻量快照；回放保存路径通过独立通道交给等待中的保存请求。
func (m *Manager) handleEvent(event any) {
	now := time.Now()
	m.mu.Lock()
	switch value := event.(type) {
	case *events.RecordStateChanged:
		m.status.Recording.Active = value.OutputActive
		if !value.OutputActive {
			m.status.Recording.Paused = false
		}
	case *events.ReplayBufferStateChanged:
		m.status.ReplayBuffer.Active = value.OutputActive
	case *events.StreamStateChanged:
		m.status.Stream.Active = value.OutputActive
	case *events.CurrentProgramSceneChanged:
		m.status.CurrentScene = value.SceneName
	}
	m.status.UpdatedAt = now
	m.mu.Unlock()

	if value, ok := event.(*events.ReplayBufferSaved); ok && value.SavedReplayPath != "" {
		select {
		case m.replaySaved <- value.SavedReplayPath:
		default:
			select {
			case <-m.replaySaved:
			default:
			}
			select {
			case m.replaySaved <- value.SavedReplayPath:
			default:
			}
		}
	}
}

// execute 串行调用 goobs。读取请求在连接错误后可重连一次，写操作不自动重试，
// 避免响应丢失时重复执行录制、保存回放等非幂等操作。
func (m *Manager) execute(readOnly bool, action func(obsClient) error) error {
	attempts := 1
	if readOnly {
		attempts = 2
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if err := m.EnsureConnected(); err != nil {
			return err
		}
		m.mu.RLock()
		client := m.client
		m.mu.RUnlock()
		if client == nil {
			lastErr = fmt.Errorf("%w: OBS 客户端未连接", ErrOBSUnavailable)
			continue
		}

		m.requestMu.Lock()
		err := action(client)
		m.requestMu.Unlock()
		if err == nil {
			m.clearError()
			return nil
		}

		lastErr = err
		m.setError(err)
		if !isConnectionError(err) {
			return err
		}
		m.invalidate(client)
	}
	if lastErr == nil {
		lastErr = ErrOBSUnavailable
	}
	return fmt.Errorf("%w: %v", ErrOBSUnavailable, lastErr)
}

// clearError 在任一请求成功后清除最近错误，避免状态轨长期展示已经恢复的故障。
func (m *Manager) clearError() {
	m.mu.Lock()
	m.status.LastError = ""
	m.status.LastErrorAt = nil
	m.mu.Unlock()
}

// invalidate 只失效当前代次的客户端，旧连接迟到的失败不会关闭新连接。
func (m *Manager) invalidate(client obsClient) {
	m.mu.Lock()
	if m.client == client {
		m.client = nil
		m.generation++
		m.status.Connected = false
		m.status.UpdatedAt = time.Now()
	}
	m.mu.Unlock()
	_ = client.Disconnect()
}

// setError 保存最后一次请求错误，供两秒轮询接口返回给控制台。
func (m *Manager) setError(err error) {
	if err == nil {
		return
	}
	now := time.Now()
	m.mu.Lock()
	m.status.LastError = err.Error()
	m.status.LastErrorAt = &now
	m.status.UpdatedAt = now
	m.mu.Unlock()
}

// supports 查询单个协议请求是否出现在 OBS 握手返回的 AvailableRequests 中。
func (m *Manager) supports(requestName string) bool {
	m.mu.RLock()
	_, ok := m.availableRequests[requestName]
	m.mu.RUnlock()
	return ok
}

// supportsAll 用于需要多条协议请求共同组成的完整功能能力。
func (m *Manager) supportsAll(requestNames ...string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, requestName := range requestNames {
		if _, ok := m.availableRequests[requestName]; !ok {
			return false
		}
	}
	return true
}

// require 根据 OBS 握手返回的 AvailableRequests 判断功能是否可用。
func (m *Manager) require(requestName string) error {
	if err := m.EnsureConnected(); err != nil {
		return err
	}
	if !m.supports(requestName) {
		return fmt.Errorf("%w: %s", ErrUnsupported, requestName)
	}
	return nil
}

// Status 刷新输出和健康指标并返回线程安全的状态副本。
func (m *Manager) Status() (OBSStatus, error) {
	if err := m.refreshStatus(); err != nil {
		return m.statusSnapshot(), err
	}
	return m.statusSnapshot(), nil
}

// statusSnapshot 在短读锁内复制聚合状态，调用方无法修改 Manager 内部快照。
func (m *Manager) statusSnapshot() OBSStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// refreshStatus 在一次串行请求区间内获取录制、回放、推流、性能和当前场景状态。
func (m *Manager) refreshStatus() error {
	var recordStatus *record.GetRecordStatusResponse
	var replayStatus *outputs.GetReplayBufferStatusResponse
	var streamStatus *stream.GetStreamStatusResponse
	replayRequestSupported := false
	replayUnavailable := false
	err := m.execute(true, func(client obsClient) error {
		var err error
		if recordStatus, err = client.GetRecordStatus(); err != nil {
			return err
		}
		// 回放缓存是否可用同时取决于协议请求和 OBS 输出设置；604 只降级回放能力。
		replayRequestSupported = m.supportsAll("GetReplayBufferStatus", "StartReplayBuffer", "StopReplayBuffer", "SaveReplayBuffer")
		if replayRequestSupported {
			if replayStatus, err = client.GetReplayBufferStatus(); err != nil {
				if !isReplayBufferUnavailableError(err) {
					return err
				}
				replayUnavailable = true
			}
		}
		if streamStatus, err = client.GetStreamStatus(); err != nil {
			return err
		}
		stats, statsErr := client.GetStats()
		if statsErr == nil && stats != nil {
			m.mu.Lock()
			m.status.Health = HealthStats{
				FPS:                    stats.ActiveFps,
				CPUPercent:             stats.CpuUsage,
				MemoryMB:               stats.MemoryUsage,
				AvailableDiskSpaceMB:   stats.AvailableDiskSpace,
				AverageFrameRenderTime: stats.AverageFrameRenderTime,
				OutputSkippedFrames:    stats.OutputSkippedFrames,
				OutputTotalFrames:      stats.OutputTotalFrames,
				RenderSkippedFrames:    stats.RenderSkippedFrames,
				RenderTotalFrames:      stats.RenderTotalFrames,
			}
			m.mu.Unlock()
		}
		scenesResponse, sceneErr := client.GetSceneList()
		if sceneErr == nil && scenesResponse != nil {
			m.mu.Lock()
			m.status.CurrentScene = scenesResponse.CurrentProgramSceneName
			m.mu.Unlock()
		}
		return nil
	})
	if err != nil {
		return err
	}

	m.mu.Lock()
	if recordStatus != nil {
		m.status.Recording = RecordingState{
			Active:     recordStatus.OutputActive,
			Paused:     recordStatus.OutputPaused,
			Bytes:      recordStatus.OutputBytes,
			DurationMS: recordStatus.OutputDuration,
			Timecode:   recordStatus.OutputTimecode,
		}
	}
	m.status.Capabilities.ReplayBufferControl = replayRequestSupported && !replayUnavailable
	if replayUnavailable || !replayRequestSupported {
		m.status.ReplayBuffer.Active = false
	} else if replayStatus != nil {
		m.status.ReplayBuffer.Active = replayStatus.OutputActive
	}
	if streamStatus != nil {
		m.status.Stream = StreamState{
			Active:        streamStatus.OutputActive,
			Reconnecting:  streamStatus.OutputReconnecting,
			Congestion:    streamStatus.OutputCongestion,
			Bytes:         streamStatus.OutputBytes,
			DurationMS:    streamStatus.OutputDuration,
			SkippedFrames: streamStatus.OutputSkippedFrames,
			TotalFrames:   streamStatus.OutputTotalFrames,
			Timecode:      streamStatus.OutputTimecode,
		}
	}
	m.status.Connected = true
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
	return nil
}

// Inventory 获取主 Canvas 的场景、场景项和可控制的音频输入。
func (m *Manager) Inventory() (OBSInventory, error) {
	var inventory OBSInventory
	err := m.execute(true, func(client obsClient) error {
		sceneList, err := client.GetSceneList()
		if err != nil {
			return err
		}
		for _, scene := range sceneList.Scenes {
			info := SceneInfo{
				Name:    scene.SceneName,
				UUID:    scene.SceneUuid,
				Index:   scene.SceneIndex,
				Current: scene.SceneName == sceneList.CurrentProgramSceneName,
				Items:   make([]SceneItemInfo, 0),
			}
			items, itemErr := client.GetSceneItemList(scene.SceneName)
			if itemErr == nil {
				for _, item := range items.SceneItems {
					info.Items = append(info.Items, SceneItemInfo{
						ID:         item.SceneItemID,
						SourceName: item.SourceName,
						SourceUUID: item.SourceUuid,
						SourceType: item.SourceType,
						InputKind:  item.InputKind,
						Enabled:    item.SceneItemEnabled,
						Locked:     item.SceneItemLocked,
						IsGroup:    item.IsGroup,
					})
				}
			}
			inventory.Scenes = append(inventory.Scenes, info)
		}
		sort.SliceStable(inventory.Scenes, func(i, j int) bool {
			return inventory.Scenes[i].Index < inventory.Scenes[j].Index
		})

		inputList, err := client.GetInputList()
		if err != nil {
			return err
		}
		for _, input := range inputList.Inputs {
			if input.InputKindCaps != 0 && int(input.InputKindCaps)&obsSourceAudioCap == 0 {
				continue
			}
			mute, muteErr := client.GetInputMute(input.InputName)
			volume, volumeErr := client.GetInputVolume(input.InputName)
			if muteErr != nil || volumeErr != nil {
				continue
			}
			inventory.Inputs = append(inventory.Inputs, InputInfo{
				Name:          input.InputName,
				UUID:          input.InputUuid,
				Kind:          input.InputKind,
				Muted:         mute.InputMuted,
				VolumePercent: math.Round(volume.InputVolumeMul * 100),
			})
		}
		sort.SliceStable(inventory.Inputs, func(i, j int) bool {
			return inventory.Inputs[i].Name < inventory.Inputs[j].Name
		})
		return nil
	})
	return inventory, err
}

// StartRecording 启动录制；已经录制时按幂等成功处理。
func (m *Manager) StartRecording() error {
	err := m.execute(false, func(client obsClient) error {
		err := client.StartRecord()
		if isOutputRunningError(err) {
			return nil
		}
		return err
	})
	if err == nil {
		m.setRecordingState(true, false)
	}
	return err
}

// StopRecording 停止录制并返回最终可访问的文件路径。
func (m *Manager) StopRecording(videoName string) (string, error) {
	result, err := m.StopRecordingResult(videoName)
	return result.Path, err
}

// StopRecordingResult 同时返回文件路径和可能的重命名警告。
func (m *Manager) StopRecordingResult(videoName string) (MediaSaveResult, error) {
	var response *record.StopRecordResponse
	alreadyStopped := false
	err := m.execute(false, func(client obsClient) error {
		var err error
		response, err = client.StopRecord()
		if isOutputNotRunningError(err) {
			alreadyStopped = true
			return nil
		}
		return err
	})
	if err != nil {
		return MediaSaveResult{}, err
	}
	m.setRecordingState(false, false)
	if alreadyStopped {
		return MediaSaveResult{}, nil
	}
	if response == nil || response.OutputPath == "" {
		return MediaSaveResult{Warning: "录制已停止，但 OBS 未返回输出文件路径"}, nil
	}
	return renameRecordedFile(response.OutputPath, videoName, m.configProvider().SavePath), nil
}

// GetRecordingStatus 保留旧调用方所需的 goobs 原始响应类型。
func (m *Manager) GetRecordingStatus() (*record.GetRecordStatusResponse, error) {
	var response *record.GetRecordStatusResponse
	err := m.execute(true, func(client obsClient) error {
		var err error
		response, err = client.GetRecordStatus()
		return err
	})
	return response, err
}

// PauseRecording 暂停当前录制。
func (m *Manager) PauseRecording() error {
	if err := m.require("PauseRecord"); err != nil {
		return err
	}
	err := m.execute(false, func(client obsClient) error { return client.PauseRecord() })
	if err == nil {
		m.setRecordingState(true, true)
	}
	return err
}

// ResumeRecording 恢复已暂停的录制。
func (m *Manager) ResumeRecording() error {
	if err := m.require("ResumeRecord"); err != nil {
		return err
	}
	err := m.execute(false, func(client obsClient) error { return client.ResumeRecord() })
	if err == nil {
		m.setRecordingState(true, false)
	}
	return err
}

// SplitRecording 不中断录制并切换到新的输出文件。
func (m *Manager) SplitRecording() error {
	if err := m.require("SplitRecordFile"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error {
		return friendlySplitRecordingError(client.SplitRecordFile())
	})
}

// CreateRecordChapter 为支持章节的录制格式添加章节标记。
func (m *Manager) CreateRecordChapter(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: 章节名称不能为空", ErrInvalidArgument)
	}
	if err := m.require("CreateRecordChapter"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error { return client.CreateRecordChapter(name) })
}

// StartReplayBuffer 启动回放缓冲；已经启动时按幂等成功处理。
func (m *Manager) StartReplayBuffer() error {
	if err := m.require("StartReplayBuffer"); err != nil {
		return err
	}
	unavailable := false
	err := m.execute(false, func(client obsClient) error {
		err := client.StartReplayBuffer()
		if isOutputRunningError(err) {
			return nil
		}
		if isReplayBufferUnavailableError(err) {
			unavailable = true
		}
		return friendlyReplayBufferError(err)
	})
	if err == nil {
		m.setReplayBufferAvailable(true)
		m.setReplayBufferActive(true)
	} else if unavailable {
		m.setReplayBufferAvailable(false)
	}
	return err
}

// StopReplayBuffer 停止回放缓冲；未运行时按幂等成功处理。
func (m *Manager) StopReplayBuffer() error {
	if err := m.require("StopReplayBuffer"); err != nil {
		return err
	}
	unavailable := false
	err := m.execute(false, func(client obsClient) error {
		err := client.StopReplayBuffer()
		if isOutputNotRunningError(err) || isReplayBufferUnavailableError(err) {
			unavailable = isReplayBufferUnavailableError(err)
			return nil
		}
		return err
	})
	if err == nil {
		if unavailable {
			m.setReplayBufferAvailable(false)
		}
		m.setReplayBufferActive(false)
	}
	return err
}

// GetReplayBufferStatus 保留旧调用方所需的 goobs 原始响应类型。
func (m *Manager) GetReplayBufferStatus() (*outputs.GetReplayBufferStatusResponse, error) {
	if err := m.require("GetReplayBufferStatus"); err != nil {
		return nil, err
	}
	var response *outputs.GetReplayBufferStatusResponse
	unavailable := false
	err := m.execute(true, func(client obsClient) error {
		var err error
		response, err = client.GetReplayBufferStatus()
		if isReplayBufferUnavailableError(err) {
			unavailable = true
			response = &outputs.GetReplayBufferStatusResponse{OutputActive: false}
			m.setReplayBufferAvailable(false)
			return nil
		}
		return err
	})
	if err == nil && response != nil && !unavailable {
		m.setReplayBufferAvailable(true)
	}
	return response, err
}

// SaveReplayBuffer 保存回放并返回最终文件路径。
func (m *Manager) SaveReplayBuffer(fileName string) (string, error) {
	result, err := m.SaveReplayBufferResult(fileName)
	return result.Path, err
}

// SaveReplayBufferResult 等待 ReplayBufferSaved 事件取得真实路径；事件超时后查询最后一次保存路径。
// replayMu 防止并发请求互相消费对方的保存事件。
func (m *Manager) SaveReplayBufferResult(fileName string) (MediaSaveResult, error) {
	if err := m.require("SaveReplayBuffer"); err != nil {
		return MediaSaveResult{}, err
	}
	m.replayMu.Lock()
	defer m.replayMu.Unlock()

	for {
		select {
		case <-m.replaySaved:
		default:
			goto drained
		}
	}

drained:
	var clientForFallback obsClient
	unavailable := false
	err := m.execute(false, func(client obsClient) error {
		clientForFallback = client
		_, err := client.SaveReplayBuffer()
		if isReplayBufferUnavailableError(err) {
			unavailable = true
		}
		return friendlyReplayBufferError(err)
	})
	if err != nil {
		if unavailable {
			m.setReplayBufferAvailable(false)
		}
		return MediaSaveResult{}, err
	}

	var savedPath string
	select {
	case savedPath = <-m.replaySaved:
	case <-time.After(replaySaveTimeout):
		m.requestMu.Lock()
		last, fallbackErr := clientForFallback.GetLastReplayBufferReplay()
		m.requestMu.Unlock()
		if fallbackErr != nil {
			return MediaSaveResult{}, fmt.Errorf("回放已请求保存，但无法确认文件路径: %w", fallbackErr)
		}
		savedPath = last.SavedReplayPath
	}
	if savedPath == "" {
		return MediaSaveResult{}, fmt.Errorf("回放已请求保存，但 OBS 未返回文件路径")
	}
	return renameRecordedFile(savedPath, fileName, m.configProvider().SavePath), nil
}

// StartStream 使用 OBS 已配置的服务开始推流。
func (m *Manager) StartStream() error {
	err := m.execute(false, func(client obsClient) error {
		err := client.StartStream()
		if isOutputRunningError(err) {
			return nil
		}
		return friendlyStartStreamError(err)
	})
	if err == nil {
		m.setStreamActive(true)
	}
	return err
}

// StopStream 停止推流；未运行时按幂等成功处理。
func (m *Manager) StopStream() error {
	err := m.execute(false, func(client obsClient) error {
		err := client.StopStream()
		if isOutputNotRunningError(err) {
			return nil
		}
		return err
	})
	if err == nil {
		m.setStreamActive(false)
	}
	return err
}

// GetStreamStatus 返回推流原始状态，供旧调用方兼容使用。
func (m *Manager) GetStreamStatus() (*stream.GetStreamStatusResponse, error) {
	var response *stream.GetStreamStatusResponse
	err := m.execute(true, func(client obsClient) error {
		var err error
		response, err = client.GetStreamStatus()
		return err
	})
	return response, err
}

// SetProgramScene 切换主 Canvas 的节目场景。
func (m *Manager) SetProgramScene(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: 场景名称不能为空", ErrInvalidArgument)
	}
	if err := m.require("SetCurrentProgramScene"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error { return client.SetCurrentProgramScene(name) })
}

// SetSceneItemEnabled 显示或隐藏指定场景项。
func (m *Manager) SetSceneItemEnabled(req SceneItemEnabledRequest) error {
	req.SceneName = strings.TrimSpace(req.SceneName)
	if req.SceneName == "" || req.SceneItemID <= 0 {
		return fmt.Errorf("%w: sceneName 和 sceneItemId 必填", ErrInvalidArgument)
	}
	if err := m.require("SetSceneItemEnabled"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error { return client.SetSceneItemEnabled(req) })
}

// SetInputMute 修改指定音频输入的静音状态。
func (m *Manager) SetInputMute(req InputMuteRequest) error {
	req.InputName = strings.TrimSpace(req.InputName)
	if req.InputName == "" {
		return fmt.Errorf("%w: inputName 必填", ErrInvalidArgument)
	}
	if err := m.require("SetInputMute"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error { return client.SetInputMute(req) })
}

// SetInputVolume 使用 0-100 的界面值修改音频输入音量。
func (m *Manager) SetInputVolume(req InputVolumeRequest) error {
	req.InputName = strings.TrimSpace(req.InputName)
	if req.InputName == "" || req.VolumePercent < 0 || req.VolumePercent > 100 {
		return fmt.Errorf("%w: inputName 必填，volumePercent 必须在 0-100 之间", ErrInvalidArgument)
	}
	if err := m.require("SetInputVolume"); err != nil {
		return err
	}
	return m.execute(false, func(client obsClient) error { return client.SetInputVolume(req) })
}

// SaveSourceScreenshot 将来源截图保存到录制目录下的 screenshots 子目录。
func (m *Manager) SaveSourceScreenshot(req SourceScreenshotRequest) (string, error) {
	req.SourceName = strings.TrimSpace(req.SourceName)
	if req.SourceName == "" {
		return "", fmt.Errorf("%w: sourceName 必填", ErrInvalidArgument)
	}
	if err := m.require("SaveSourceScreenshot"); err != nil {
		return "", err
	}
	root := m.configProvider().SavePath
	if root == "" {
		return "", fmt.Errorf("%w: 未配置 OBS 保存目录", ErrInvalidArgument)
	}
	directory := filepath.Join(root, "screenshots")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", fmt.Errorf("创建截图目录失败: %w", err)
	}
	name := SanitizeFileName(req.FileName)
	if name == "untitled" {
		name = SanitizeFileName(req.SourceName)
	}
	name = strings.TrimSuffix(name, filepath.Ext(name)) + "-" + time.Now().Format("2006-01-02-15-04-05") + ".png"
	absolute, err := filepath.Abs(filepath.Join(directory, name))
	if err != nil {
		return "", err
	}
	err = m.execute(false, func(client obsClient) error {
		return client.SaveSourceScreenshot(req.SourceName, absolute)
	})
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("screenshots", name)), nil
}

// TestConnection 使用临时客户端验证配置，不替换当前连接，也不回显密码。
func (m *Manager) TestConnection(address, password string) (ConnectionTestResult, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		address = m.configProvider().Address
	}
	if password == "" {
		password = m.configProvider().Password
	}
	if address == "" {
		return ConnectionTestResult{}, fmt.Errorf("%w: OBS WebSocket 地址不能为空", ErrInvalidArgument)
	}
	client, err := m.factory(address, password)
	if err != nil {
		return ConnectionTestResult{}, friendlyOBSConnectionError(err)
	}
	defer client.Disconnect()
	version, err := client.GetVersion()
	if err != nil {
		return ConnectionTestResult{}, fmt.Errorf("%w: 读取 OBS 版本失败: %v", ErrOBSUnavailable, err)
	}
	directory, _ := client.GetRecordDirectory()
	result := ConnectionTestResult{
		OBSVersion:       version.ObsVersion,
		WebSocketVersion: version.ObsWebSocketVersion,
		ProtocolVersion:  goobs.ProtocolVersion,
		RPCVersion:       version.RpcVersion,
	}
	if directory != nil {
		result.RecordDirectory = directory.RecordDirectory
	}
	return result, nil
}

// Reconfigure 在配置保存后刷新目录状态，并在地址、密码或启用状态变化时重建连接。
func (m *Manager) Reconfigure() error {
	cfg := m.configProvider()
	m.mu.Lock()
	client := m.client
	changed := client != nil && (m.connectedAddress != cfg.Address || m.connectedPassword != cfg.Password || !cfg.Enabled)
	m.status.ConfiguredSavePath = cfg.SavePath
	m.status.DirectoryMismatch = directoriesDiffer(m.status.RecordDirectory, cfg.SavePath)
	if changed {
		m.client = nil
		m.generation++
		m.status.Connected = false
		m.status.UpdatedAt = time.Now()
	}
	m.mu.Unlock()
	if changed {
		_ = client.Disconnect()
	}
	if !cfg.Enabled {
		return nil
	}
	return m.EnsureConnected()
}

// Disconnect 原子移除当前客户端后再关闭连接，防止关闭事件覆盖后续新连接。
func (m *Manager) Disconnect() error {
	m.mu.Lock()
	client := m.client
	m.client = nil
	m.generation++
	m.status.Connected = false
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
	if client == nil {
		return nil
	}
	return client.Disconnect()
}

// capabilitiesFromRequests 把协议请求名转换为前端使用的稳定能力字段。
func capabilitiesFromRequests(requests map[string]struct{}) Capabilities {
	has := func(name string) bool {
		_, ok := requests[name]
		return ok
	}
	return Capabilities{
		PauseRecording:      has("PauseRecord"),
		ResumeRecording:     has("ResumeRecord"),
		SplitRecording:      has("SplitRecordFile"),
		RecordChapter:       has("CreateRecordChapter"),
		ReplayBufferControl: has("GetReplayBufferStatus") && has("StartReplayBuffer") && has("StopReplayBuffer") && has("SaveReplayBuffer"),
		StreamControl:       has("StartStream") && has("StopStream"),
		SceneControl:        has("GetSceneList") && has("SetCurrentProgramScene"),
		SceneItemControl:    has("GetSceneItemList") && has("SetSceneItemEnabled"),
		InputMuteControl:    has("GetInputMute") && has("SetInputMute"),
		InputVolumeControl:  has("GetInputVolume") && has("SetInputVolume"),
		SourceScreenshot:    has("SaveSourceScreenshot"),
		ReplayBufferPath:    has("GetLastReplayBufferReplay"),
	}
}

// directoriesDiffer 使用绝对规范路径比较目录，同时兼容 Windows 路径大小写差异。
func directoriesDiffer(left, right string) bool {
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return false
	}
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	if leftErr != nil || rightErr != nil {
		return !strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return !strings.EqualFold(filepath.Clean(leftAbs), filepath.Clean(rightAbs))
}

// 命令成功后先更新本地快照，避免等待下一次轮询期间按钮仍显示旧状态。
// OBS 事件或后续状态查询仍会用服务端真实值覆盖这些即时状态。
func (m *Manager) setRecordingState(active, paused bool) {
	m.mu.Lock()
	m.status.Recording.Active = active
	m.status.Recording.Paused = active && paused
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
}

// setReplayBufferActive 只更新运行状态，不改变 OBS 是否启用回放缓存的能力判断。
func (m *Manager) setReplayBufferActive(active bool) {
	m.mu.Lock()
	m.status.ReplayBuffer.Active = active
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
}

// setReplayBufferAvailable 记录运行时可用性；不可用时同步清除可能滞后的活动状态。
func (m *Manager) setReplayBufferAvailable(available bool) {
	m.mu.Lock()
	m.status.Capabilities.ReplayBufferControl = available
	if !available {
		m.status.ReplayBuffer.Active = false
	}
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
}

// setStreamActive 在停止后同时清除重连标记，避免状态轨继续显示“重连中”。
func (m *Manager) setStreamActive(active bool) {
	m.mu.Lock()
	m.status.Stream.Active = active
	if !active {
		m.status.Stream.Reconnecting = false
	}
	m.status.UpdatedAt = time.Now()
	m.mu.Unlock()
}

// isConnectionError 识别可以通过重新建连恢复的底层网络错误。
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"disconnected", "closed network", "connection reset", "broken pipe", "close sent", "websocket: close"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// friendlyOBSConnectionError 区分网络连接失败和握手后的密码认证失败。
// OBS 可能短暂显示客户端已连接，但 4009 表示 Identify 阶段未通过认证。
func friendlyOBSConnectionError(err error) error {
	if err == nil {
		return nil
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "authentication failed") || strings.Contains(message, "close 4009") {
		return fmt.Errorf("%w: OBS WebSocket 连接已建立，但密码校验失败。请在 OBS“工具 -> WebSocket 服务器设置”中确认密码，并在 ABGI 配置页填写相同密码", ErrOBSUnavailable)
	}
	return fmt.Errorf("%w: 连接 OBS WebSocket 失败: %v", ErrOBSUnavailable, err)
}

// 输出已运行和未运行用于把开始、停止命令转换为幂等操作。
func isOutputRunningError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "outputrunning")
}

func isOutputNotRunningError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "outputnotrunning")
}

// isReplayBufferUnavailableError 专门识别 OBS 未在输出设置中启用回放缓存的 604。
func isReplayBufferUnavailableError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return (strings.Contains(message, "invalidresourcestate") && strings.Contains(message, "replay buffer")) ||
		strings.Contains(message, "replay buffer is not available")
}

// friendlyReplayBufferError 将 OBS 未启用回放缓存与协议缺失统一为可操作提示。
func friendlyReplayBufferError(err error) error {
	if err == nil {
		return nil
	}
	if isReplayBufferUnavailableError(err) {
		return fmt.Errorf("%w: OBS 未启用回放缓存，请在 OBS“设置 -> 输出”中启用“回放缓存（Replay Buffer）”后重试", ErrUnsupported)
	}
	return err
}

// friendlySplitRecordingError 说明分段命令除了协议支持外还依赖 OBS 输出设置。
func friendlySplitRecordingError(err error) error {
	if err == nil {
		return nil
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "file splitting is enabled") ||
		(strings.Contains(message, "split") && strings.Contains(message, "output settings")) {
		return fmt.Errorf("%w: OBS 未启用自动文件分割，请在 OBS“设置 -> 输出 -> 录制”中启用“自动分割文件”后重试", ErrConflict)
	}
	return err
}

// friendlyStartStreamError 将 obs-websocket 的状态码和英文说明转换为可操作的中文提示。
// 推流服务和密钥仍由 OBS 自己管理，ABGI 不读取也不修改这些敏感配置。
func friendlyStartStreamError(err error) error {
	if err == nil {
		return nil
	}

	message := strings.ToLower(err.Error())
	serviceMarkers := []string{
		"outputdisabled", "(504)", "no service", "missing service", "service not configured",
		"service is not configured", "invalid service", "invalid stream settings",
	}
	for _, marker := range serviceMarkers {
		if strings.Contains(message, marker) {
			return fmt.Errorf("%w: OBS 未配置可用的直播服务，请先在 OBS 的“设置 -> 直播”中选择服务，并填写服务器和推流密钥", ErrConflict)
		}
	}

	encoderMarkers := []string{"encoder", "initialize", "initialization", "initialise"}
	for _, marker := range encoderMarkers {
		if strings.Contains(message, marker) {
			return fmt.Errorf("%w: OBS 推流编码器初始化失败，请检查 OBS“设置 -> 输出”中的推流编码器", ErrConflict)
		}
	}

	// 701-703 是 OBS 执行输出动作时的通用失败，通常与直播服务、编码器或网络有关。
	for _, marker := range []string{"resourceactionfailed", "requestprocessingfailed", "cannotact", "(701)", "(702)", "(703)", "failed to start"} {
		if strings.Contains(message, marker) {
			return fmt.Errorf("%w: OBS 无法启动推流，请检查“设置 -> 直播”的服务和推流密钥、“设置 -> 输出”的编码器，以及网络连接", ErrConflict)
		}
	}

	return fmt.Errorf("%w: OBS 拒绝启动推流: %v", ErrConflict, err)
}
