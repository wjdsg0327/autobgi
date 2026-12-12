package abgiTeam

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"auto-bgi/models"
	"auto-bgi/teamAgent"

	"github.com/gin-gonic/gin"
	"github.com/go-resty/resty/v2"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
)

type Options struct {
	DB                 *gorm.DB
	Store              ConnectionStore
	Protector          CredentialProtector
	Gateway            RemoteGateway
	QueryClient        *resty.Client
	ActionClient       *resty.Client
	LogRefreshInterval time.Duration
	Agent              *teamAgent.Manager // 可注入受控端管理器，便于宿主配置 ICE 和业务桥接。
	DisableWebRTC      bool               // 显式关闭直连入口时不创建桌面管理器。
}

type Service struct {
	store              ConnectionStore
	protector          CredentialProtector
	gateway            RemoteGateway
	actionLocks        sync.Map
	screenshotMu       sync.Mutex
	screenshotCache    map[string]screenshotCacheEntry
	screenshotInflight map[string]*screenshotCall
	screenshotVersion  map[string]uint64
	logRefreshInterval time.Duration
	screenSessions     sync.Map           // 每个观看页面拥有独立会话，页面离开时主动取消其所有远端屏幕流。
	agent              *teamAgent.Manager // 与截图及 MJPEG 生命周期独立，退出时统一关闭。
}

const (
	screenshotCacheTTL        = 4500 * time.Millisecond
	maxScreenshotCacheBytes   = 4 << 20
	defaultLogRefreshInterval = time.Minute
	logSocketWriteTimeout     = 10 * time.Second
)

var teamLogUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin: func(request *http.Request) bool {
		origin := strings.TrimSpace(request.Header.Get("Origin"))
		if origin == "" {
			return true
		}
		parsed, err := url.Parse(origin)
		return err == nil && strings.EqualFold(parsed.Host, request.Host)
	},
}

type screenshotCacheEntry struct {
	response   screenshotResponse
	capturedAt time.Time
}

type screenshotCall struct {
	done     chan struct{}
	response screenshotResponse
	err      error
}

func NewService(options Options) *Service {
	store := options.Store
	if store == nil {
		db := options.DB
		if db == nil {
			db = models.DB
		}
		store = NewGormStore(db)
	}
	protector := options.Protector
	if protector == nil {
		protector = WindowsCredentialProtector{}
	}
	gateway := options.Gateway
	if gateway == nil {
		gateway = NewRestyGateway(options.QueryClient, options.ActionClient)
	}
	logRefreshInterval := options.LogRefreshInterval
	if logRefreshInterval <= 0 {
		logRefreshInterval = defaultLogRefreshInterval
	}
	// 管理器延迟到首个连接才创建系统资源，不影响原有截图和快捷操作。
	agent := options.Agent
	if agent == nil && !options.DisableWebRTC {
		agent = teamAgent.NewManager(teamAgent.Options{})
	}
	return &Service{
		store:              store,
		protector:          protector,
		gateway:            gateway,
		screenshotCache:    make(map[string]screenshotCacheEntry),
		screenshotInflight: make(map[string]*screenshotCall),
		screenshotVersion:  make(map[string]uint64),
		logRefreshInterval: logRefreshInterval,
		agent:              agent,
	}
}

// RegisterRoutes mounts the authenticated browser-facing API. Production passes
// the existing /api group; focused tests may inject a Service.
func RegisterRoutes(group *gin.RouterGroup, services ...*Service) {
	if group == nil {
		return
	}
	var service *Service
	if len(services) > 0 {
		service = services[0]
	}
	if service == nil {
		service = NewService(Options{})
	}

	team := group.Group("/abgiTeam")
	team.GET("/connections", service.listConnections)
	team.POST("/connections", service.createConnection)
	team.PUT("/connections/:id", service.updateConnection)
	team.PATCH("/connections/:id/enabled", service.setConnectionEnabled)
	team.DELETE("/connections/:id", service.deleteConnection)
	team.POST("/connections/:id/test", service.testConnection)
	team.GET("/connections/:id/status", service.runtimeStatus)
	team.GET("/connections/:id/catalog", service.getCatalog)
	team.GET("/connections/:id/hotkeys", service.getHotKeys)
	team.POST("/connections/:id/hotkeys/press", service.pressHotKey)
	team.POST("/actions/one-long/start", service.startOneLong)
	// 快捷操作及工坊列表统一由已鉴权的团酱代理访问目标节点。
	team.GET("/connections/:id/managed-scripts", service.getManagedScripts)
	team.POST("/actions/quick", service.runQuickAction)
	team.POST("/actions/script-groups/start", service.startScriptGroups)
	team.GET("/connections/:id/screenshot", service.screenshot)
	team.GET("/connections/:id/screen/stream", service.streamScreen)
	team.GET("/screen/session", service.screenSession) // 控制连接只管理生命周期，画面仍使用原生 MJPEG 直通。
	team.GET("/connections/:id/logs/ws", service.streamLogs)
	team.GET("/webrtc/ws", service.webrtcSocket) // 沿用调用方 needAuth 中间件与同源策略。
}

type logStreamRead struct {
	messageType int
	data        []byte
	err         error
}

type latestLogCheck struct {
	name string
	err  error
}

func (s *Service) streamLogs(c *gin.Context) {
	browser, err := teamLogUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer browser.Close()

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	browser.SetReadLimit(1024)
	go func() {
		defer cancel()
		for {
			if _, _, readErr := browser.ReadMessage(); readErr != nil {
				return
			}
		}
	}()

	_, remote, err := s.resolveRemote(ctx, c.Param("id"))
	if err != nil {
		s.writeLogSocketError(browser, err)
		return
	}

	currentName := ""
	for {
		if ctx.Err() != nil {
			return
		}
		name, latestErr := s.gateway.LatestLogName(ctx, remote)
		if latestErr != nil {
			s.writeLogSocketError(browser, latestErr)
			return
		}
		upstream, openErr := s.gateway.OpenLogStream(ctx, remote, name)
		if openErr != nil {
			s.writeLogSocketError(browser, openErr)
			return
		}
		if upstream == nil {
			s.writeLogSocketError(browser, badRemoteResponse("远端实时日志连接无效", nil))
			return
		}
		currentName = name
		if !writeLogSocketMessage(browser, LogSocketMessage{Type: "ready", FileName: currentName}) {
			upstream.Close()
			return
		}

		rotated, relayErr := s.relayLogStream(ctx, browser, upstream, remote, currentName)
		upstream.Close()
		if relayErr != nil {
			s.writeLogSocketError(browser, relayErr)
			return
		}
		if !rotated {
			return
		}
	}
}

func (s *Service) relayLogStream(ctx context.Context, browser *websocket.Conn, upstream RemoteLogStream, remote remoteConnection, currentName string) (bool, error) {
	readCtx, cancelRead := context.WithCancel(ctx)
	defer cancelRead()
	reads := make(chan logStreamRead, 1)
	latestChecks := make(chan latestLogCheck, 1)
	checkingLatest := false
	go func() {
		for {
			messageType, data, err := upstream.ReadMessage()
			select {
			case reads <- logStreamRead{messageType: messageType, data: data, err: err}:
			case <-readCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(s.logRefreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false, nil
		case read := <-reads:
			if read.err != nil {
				return false, &RemoteError{Code: "REMOTE_LOG_STREAM_CLOSED", Message: "远端实时日志连接已断开", HTTPStatus: http.StatusBadGateway, Cause: read.err}
			}
			if read.messageType != websocket.TextMessage {
				continue
			}
			if len(read.data) > maxRemoteLogMessageSize {
				return false, &RemoteError{Code: "REMOTE_LOG_MESSAGE_TOO_LARGE", Message: "远端实时日志消息过大", HTTPStatus: http.StatusBadGateway}
			}
			if !writeLogSocketMessage(browser, LogSocketMessage{Type: "line", Text: string(read.data)}) {
				return false, nil
			}
		case check := <-latestChecks:
			checkingLatest = false
			if check.err == nil && check.name != currentName {
				return true, nil
			}
		case <-ticker.C:
			if checkingLatest {
				continue
			}
			checkingLatest = true
			go func() {
				name, err := s.gateway.LatestLogName(readCtx, remote)
				select {
				case latestChecks <- latestLogCheck{name: name, err: err}:
				case <-readCtx.Done():
				}
			}()
		}
	}
}

func writeLogSocketMessage(connection *websocket.Conn, message LogSocketMessage) bool {
	connection.SetWriteDeadline(time.Now().Add(logSocketWriteTimeout))
	return connection.WriteJSON(message) == nil
}

func (s *Service) writeLogSocketError(connection *websocket.Conn, err error) {
	message := LogSocketMessage{Type: "error", Code: "INTERNAL_ERROR", Message: "读取实时日志失败"}
	var remoteErr *RemoteError
	switch {
	case errors.As(err, &remoteErr):
		message.Code = remoteErr.Code
		message.Message = remoteErr.Message
	case errors.Is(err, ErrConnectionNotFound):
		message.Code = "CONNECTION_NOT_FOUND"
		message.Message = ErrConnectionNotFound.Error()
	case errors.Is(err, ErrConnectionDisabled):
		message.Code = "CONNECTION_DISABLED"
		message.Message = ErrConnectionDisabled.Error()
	}
	writeLogSocketMessage(connection, message)
}

func (s *Service) listConnections(c *gin.Context) {
	connections, err := s.store.List(c.Request.Context())
	if err != nil {
		writeServiceError(c, err)
		return
	}
	views := make([]ConnectionView, 0, len(connections))
	for _, connection := range connections {
		views = append(views, connectionView(connection))
	}
	writeSuccess(c, http.StatusOK, views)
}

func (s *Service) createConnection(c *gin.Context) {
	var input ConnectionInput
	if !bindJSON(c, &input) {
		return
	}
	name, address, apiKey, err := normalizeConnectionInput(input, true)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	ciphertext, err := s.protector.Protect(apiKey)
	if err != nil {
		writeInternalError(c, "保存团酱密钥失败")
		return
	}
	connection, err := s.store.Create(c.Request.Context(), models.AbgiTeamConnection{
		DisplayName: name, Address: address, APIKeyCiphertext: ciphertext, Enabled: true, ConnectionStatus: ConnectionStatusUnknown,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	connection, _, _, persistErr := s.refreshConnection(c.Request.Context(), connection)
	if persistErr != nil {
		writeServiceError(c, persistErr)
		return
	}
	writeSuccess(c, http.StatusCreated, connectionView(connection))
}

func (s *Service) updateConnection(c *gin.Context) {
	connection, err := s.store.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	var input ConnectionInput
	if !bindJSON(c, &input) {
		return
	}
	name, address, apiKey, err := normalizeConnectionInput(input, false)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	connection.DisplayName = name
	connection.Address = address
	if apiKey != "" {
		connection.APIKeyCiphertext, err = s.protector.Protect(apiKey)
		if err != nil {
			writeInternalError(c, "保存团酱密钥失败")
			return
		}
	}
	connection, err = s.store.Update(c.Request.Context(), connection)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	s.invalidateScreenshotCache(connection.ID)
	connection, _, _, persistErr := s.refreshConnection(c.Request.Context(), connection)
	if persistErr != nil {
		writeServiceError(c, persistErr)
		return
	}
	writeSuccess(c, http.StatusOK, connectionView(connection))
}

func (s *Service) deleteConnection(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if err := s.store.Delete(c.Request.Context(), id); err != nil {
		writeServiceError(c, err)
		return
	}
	s.invalidateScreenshotCache(id)
	s.actionLocks.Delete(id)
	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

func (s *Service) setConnectionEnabled(c *gin.Context) {
	connection, err := s.store.Get(c.Request.Context(), strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	var input ConnectionEnabledInput
	if !bindJSON(c, &input) {
		return
	}
	if input.Enabled == nil {
		writeAPIError(c, http.StatusBadRequest, "INVALID_REQUEST", "enabled 必须为布尔值")
		return
	}
	connection.Enabled = *input.Enabled
	updated, err := s.store.Update(c.Request.Context(), connection)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if !updated.Enabled {
		s.invalidateScreenshotCache(updated.ID)
	}
	writeSuccess(c, http.StatusOK, connectionView(updated))
}

func (s *Service) testConnection(c *gin.Context) {
	connection, _, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	connection, _, checkErr, persistErr := s.refreshConnection(c.Request.Context(), connection)
	if persistErr != nil {
		writeServiceError(c, persistErr)
		return
	}
	if checkErr != nil {
		writeConnectionCheckError(c, checkErr, connectionView(connection))
		return
	}
	writeSuccess(c, http.StatusOK, connectionView(connection))
}

func (s *Service) getCatalog(c *gin.Context) {
	connection, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	catalog, err := s.gateway.Catalog(c.Request.Context(), remote, connectionView(connection))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeSuccess(c, http.StatusOK, catalog)
}

func (s *Service) runtimeStatus(c *gin.Context) {
	_, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	status, err := s.gateway.RuntimeStatus(c.Request.Context(), remote)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeSuccess(c, http.StatusOK, status)
}

func (s *Service) getHotKeys(c *gin.Context) {
	_, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	catalog, err := s.gateway.HotKeys(c.Request.Context(), remote)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	writeSuccess(c, http.StatusOK, catalog)
}

func (s *Service) pressHotKey(c *gin.Context) {
	var request PressHotKeyRequest
	if !bindJSON(c, &request) {
		return
	}
	key, err := normalizeHotKey(request.Key)
	if err != nil {
		writeAPIError(c, http.StatusBadRequest, "INVALID_HOTKEY", err.Error())
		return
	}
	connection, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if err := s.gateway.PressKey(c.Request.Context(), remote, key); err != nil {
		writeServiceError(c, err)
		return
	}
	writeSuccess(c, http.StatusOK, gin.H{"connectionId": connection.ID, "key": key})
}

func (s *Service) startOneLong(c *gin.Context) {
	var request OneLongActionRequest
	if !bindJSON(c, &request) {
		return
	}
	ids, err := normalizeConnectionIDs(request.ConnectionIDs)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	name, err := normalizeActionName(request.Name, "一条龙名称")
	if err != nil {
		writeServiceError(c, err)
		return
	}
	results := s.runBatch(c.Request.Context(), ids, func(ctx context.Context, remote remoteConnection) error {
		return s.gateway.StartOneLong(ctx, remote, name)
	})
	writeBatchResults(c, results)
}

func (s *Service) startScriptGroups(c *gin.Context) {
	var request ScriptGroupsActionRequest
	if !bindJSON(c, &request) {
		return
	}
	ids, err := normalizeConnectionIDs(request.ConnectionIDs)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	names, err := normalizeActionNames(request.Names)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	results := s.runBatch(c.Request.Context(), ids, func(ctx context.Context, remote remoteConnection) error {
		return s.gateway.StartScriptGroups(ctx, remote, names)
	})
	writeBatchResults(c, results)
}

func (s *Service) screenshot(c *gin.Context) {
	connection, remote, err := s.resolveRemote(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	screenshot, err := s.cachedScreenshot(c.Request.Context(), connection.ID, remote)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Data(http.StatusOK, screenshot.ContentType, screenshot.Body)
}

// cachedScreenshot coalesces simultaneous requests and reuses a very recent
// JPEG for the same connection, so repeated viewers do not trigger a full
// desktop capture on the remote machine for every browser request.
func (s *Service) cachedScreenshot(ctx context.Context, connectionID string, remote remoteConnection) (screenshotResponse, error) {
	now := time.Now()
	s.screenshotMu.Lock()
	if entry, ok := s.screenshotCache[connectionID]; ok && now.Sub(entry.capturedAt) < screenshotCacheTTL {
		response := entry.response
		s.screenshotMu.Unlock()
		return response, nil
	}
	if call, ok := s.screenshotInflight[connectionID]; ok {
		s.screenshotMu.Unlock()
		select {
		case <-call.done:
			return call.response, call.err
		case <-ctx.Done():
			return screenshotResponse{}, mapNetworkError(ctx.Err())
		}
	}
	version := s.screenshotVersion[connectionID]
	call := &screenshotCall{done: make(chan struct{})}
	s.screenshotInflight[connectionID] = call
	s.screenshotMu.Unlock()

	response, err := s.gateway.Screenshot(ctx, remote)
	s.screenshotMu.Lock()
	call.response = response
	call.err = err
	delete(s.screenshotInflight, connectionID)
	if err == nil && len(response.Body) <= maxScreenshotCacheBytes && s.screenshotVersion[connectionID] == version {
		s.screenshotCache[connectionID] = screenshotCacheEntry{response: response, capturedAt: time.Now()}
	}
	close(call.done)
	s.screenshotMu.Unlock()
	return response, err
}

func (s *Service) invalidateScreenshotCache(connectionID string) {
	s.screenshotMu.Lock()
	connectionID = strings.TrimSpace(connectionID)
	delete(s.screenshotCache, connectionID)
	s.screenshotVersion[connectionID]++
	s.screenshotMu.Unlock()
}

func (s *Service) resolveRemote(ctx context.Context, id string) (models.AbgiTeamConnection, remoteConnection, error) {
	connection, err := s.store.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return models.AbgiTeamConnection{}, remoteConnection{}, err
	}
	if !connection.Enabled {
		return models.AbgiTeamConnection{}, remoteConnection{}, ErrConnectionDisabled
	}
	apiKey, err := s.protector.Unprotect(connection.APIKeyCiphertext)
	if err != nil || apiKey == "" {
		return models.AbgiTeamConnection{}, remoteConnection{}, fmt.Errorf("读取团酱密钥失败")
	}
	return connection, remoteConnection{Address: connection.Address, APIKey: apiKey}, nil
}

func (s *Service) refreshConnection(ctx context.Context, connection models.AbgiTeamConnection) (models.AbgiTeamConnection, NodeTestResult, error, error) {
	apiKey, err := s.protector.Unprotect(connection.APIKeyCiphertext)
	if err != nil || apiKey == "" {
		return connection, NodeTestResult{}, fmt.Errorf("读取团酱密钥失败"), nil
	}
	result, checkErr := s.gateway.Test(ctx, remoteConnection{Address: connection.Address, APIKey: apiKey})
	now := time.Now()
	connection.LastCheckedAt = &now
	connection.SystemName = ""
	if checkErr == nil {
		connection.ConnectionStatus = ConnectionStatusOnline
		connection.SystemName = normalizeRemoteSystemName(result.SystemName)
	} else {
		connection.ConnectionStatus = connectionStatusForError(checkErr)
	}
	updated, persistErr := s.store.UpdateCheck(ctx, connection) // 检测仅更新远端状态，避免覆盖同时保存的自定义名称。
	return updated, result, checkErr, persistErr
}

func connectionStatusForError(err error) string {
	var remoteErr *RemoteError
	if errors.As(err, &remoteErr) {
		switch remoteErr.Code {
		case "REMOTE_AUTH_FAILED", "REMOTE_FORBIDDEN":
			return ConnectionStatusAuthFailed
		}
	}
	return ConnectionStatusOffline
}

func (s *Service) runBatch(ctx context.Context, ids []string, action func(context.Context, remoteConnection) error) []ActionResult {
	results := make([]ActionResult, len(ids))
	var wait sync.WaitGroup
	for index, id := range ids {
		index, id := index, id
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[index] = s.runNodeAction(ctx, id, action)
		}()
	}
	wait.Wait()
	return results
}

func (s *Service) runNodeAction(ctx context.Context, id string, action func(context.Context, remoteConnection) error) ActionResult {
	result := ActionResult{ConnectionID: id, Status: ActionStatusFailed, Message: "启动失败"}
	connection, remote, err := s.resolveRemote(ctx, id)
	if err != nil {
		applyActionError(&result, err)
		return result
	}
	result.DisplayName = connection.DisplayName
	lockValue, _ := s.actionLocks.LoadOrStore(id, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	if !lock.TryLock() {
		result.Status = ActionStatusBusy
		result.Code = "ACTION_IN_PROGRESS"
		result.Message = "该节点已有启动操作正在执行"
		result.StatusCode = http.StatusConflict
		return result
	}
	defer lock.Unlock()

	if err := action(ctx, remote); err != nil {
		applyActionError(&result, err)
		return result
	}
	result.Status = ActionStatusSuccess
	result.Message = "启动成功"
	result.StatusCode = http.StatusOK
	return result
}

func applyActionError(result *ActionResult, err error) {
	var remoteErr *RemoteError
	if errors.As(err, &remoteErr) {
		if remoteErr.Code == "REMOTE_TIMEOUT" || remoteErr.Code == "REMOTE_UNREACHABLE" || remoteErr.Code == "REMOTE_REQUEST_CANCELLED" {
			result.Status = ActionStatusUnknown
		}
		result.Code = remoteErr.Code
		result.Message = remoteErr.Message
		result.StatusCode = remoteErr.HTTPStatus
		return
	}
	switch {
	case errors.Is(err, ErrConnectionNotFound):
		result.Code, result.Message, result.StatusCode = "CONNECTION_NOT_FOUND", ErrConnectionNotFound.Error(), http.StatusNotFound
	default:
		result.Code, result.Message, result.StatusCode = "INTERNAL_ERROR", "执行团酱操作失败", http.StatusInternalServerError
	}
}

func normalizeConnectionInput(input ConnectionInput, requireKey bool) (string, string, string, error) {
	name := strings.TrimSpace(input.DisplayName) // 去除用户名称首尾的 Unicode 空白。
	if name == "" {                              // 创建与编辑都要求填写有效名称。
		return "", "", "", fmt.Errorf("%w: 节点名称不能为空", ErrConnectionInvalid) // 返回现有格式的名称校验错误。
	} // 结束名称必填校验。
	if len([]rune(name)) > maxConnectionNameLength { // 按 Unicode 码点限制名称，正确支持中文与表情。
		return "", "", "", fmt.Errorf("%w: 节点名称不能超过 %d 个字符", ErrConnectionInvalid, maxConnectionNameLength) // 提示名称长度上限。
	} // 结束名称长度校验。
	if strings.IndexFunc(name, unicode.IsControl) >= 0 { // 禁止名称包含控制字符。
		return "", "", "", fmt.Errorf("%w: 节点名称不能包含控制字符", ErrConnectionInvalid) // 返回名称控制字符错误。
	} // 结束名称字符校验。
	address, err := NormalizeAddress(input.Address)
	if err != nil {
		return "", "", "", err
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if requireKey && apiKey == "" {
		return "", "", "", fmt.Errorf("%w: 密钥不能为空", ErrConnectionInvalid)
	}
	if apiKey != "" && !validAPIKey(apiKey) {
		return "", "", "", fmt.Errorf("%w: 密钥格式错误", ErrConnectionInvalid)
	}
	return name, address, apiKey, nil
}

func validAPIKey(apiKey string) bool {
	length := len([]rune(apiKey))
	if length < minAPIKeyLength || length > maxAPIKeyLength {
		return false
	}
	hasLetter := false
	hasDigit := false
	for _, character := range apiKey {
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			return false
		}
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z':
			hasLetter = true
		case character >= '0' && character <= '9':
			hasDigit = true
		}
	}
	return hasLetter && hasDigit
}

func normalizeRemoteSystemName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > maxConnectionNameLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	return value
}

func normalizeConnectionIDs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%w: connectionIds 不能为空", ErrConnectionInvalid)
	}
	if len(values) > maxBatchConnections {
		return nil, fmt.Errorf("%w: 单次最多操作 %d 个节点", ErrConnectionInvalid, maxBatchConnections)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("%w: connectionIds 包含空值", ErrConnectionInvalid)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func normalizeActionNames(values []string) ([]string, error) {
	if len(values) == 0 || len(values) > 100 {
		return nil, fmt.Errorf("%w: names 必须包含 1 到 100 个配置组", ErrConnectionInvalid)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		name, err := normalizeActionName(value, "配置组名称")
		if err != nil {
			return nil, err
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result, nil
}

func normalizeActionName(value, field string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > 512 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: %s格式错误", ErrConnectionInvalid, field)
	}
	return value, nil
}

func normalizeHotKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("按键不能为空")
	}
	if len([]rune(value)) > 64 {
		return "", errors.New("按键长度不能超过 64 个字符")
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", errors.New("按键不能包含控制字符")
	}
	return value, nil
}

func connectionView(connection models.AbgiTeamConnection) ConnectionView {
	return ConnectionView{
		ID: connection.ID, DisplayName: connection.DisplayName, SystemName: connection.SystemName, Address: connection.Address,
		HasAPIKey: connection.APIKeyCiphertext != "", Enabled: connection.Enabled, ConnectionStatus: connection.ConnectionStatus,
		LastCheckedAt: connection.LastCheckedAt, CreatedAt: connection.CreatedAt, UpdatedAt: connection.UpdatedAt,
	}
}

func bindJSON(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if err := c.ShouldBindJSON(target); err != nil {
		writeAPIError(c, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return false
	}
	return true
}

func writeBatchResults(c *gin.Context, results []ActionResult) {
	counts := map[string]int{
		ActionStatusSuccess: 0, ActionStatusFailed: 0,
		ActionStatusUnknown: 0, ActionStatusBusy: 0,
	}
	for _, result := range results {
		counts[result.Status]++
	}
	summaryStatus := "partial"
	if counts[ActionStatusSuccess] == len(results) {
		summaryStatus = "success"
	} else if counts[ActionStatusFailed] == len(results) {
		summaryStatus = "failed"
	}
	writeSuccess(c, http.StatusOK, gin.H{
		"total": len(results), "successCount": counts[ActionStatusSuccess],
		"failureCount": counts[ActionStatusFailed], "unknownCount": counts[ActionStatusUnknown],
		"busyCount": counts[ActionStatusBusy], "summaryStatus": summaryStatus, "results": results,
	})
}

func writeSuccess(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"status": "success", "data": data})
}

func writeServiceError(c *gin.Context, err error) {
	var remoteErr *RemoteError
	if errors.As(err, &remoteErr) {
		status := remoteErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		writeAPIError(c, status, remoteErr.Code, remoteErr.Message)
		return
	}
	switch {
	case errors.Is(err, ErrConnectionDisabled):
		writeAPIError(c, http.StatusConflict, "CONNECTION_DISABLED", ErrConnectionDisabled.Error())
	case errors.Is(err, ErrConnectionInvalid):
		writeAPIError(c, http.StatusBadRequest, "INVALID_CONNECTION", err.Error())
	case errors.Is(err, ErrConnectionNotFound):
		writeAPIError(c, http.StatusNotFound, "CONNECTION_NOT_FOUND", ErrConnectionNotFound.Error())
	case errors.Is(err, ErrConnectionConflict):
		writeAPIError(c, http.StatusConflict, "CONNECTION_CONFLICT", ErrConnectionConflict.Error())
	default:
		writeInternalError(c, "团酱服务处理失败")
	}
}

func writeConnectionCheckError(c *gin.Context, err error, connection ConnectionView) {
	var remoteErr *RemoteError
	if errors.As(err, &remoteErr) {
		status := remoteErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		c.JSON(status, gin.H{
			"status": "error", "code": remoteErr.Code, "error": remoteErr.Message,
			"data": gin.H{"connection": connection},
		})
		return
	}
	writeServiceError(c, err)
}

func writeInternalError(c *gin.Context, message string) {
	writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", message)
}

func writeAPIError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"status": "error", "code": code, "error": message})
}
