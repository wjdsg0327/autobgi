package gateway

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"auto-bgi/teamClient/internal/store"
	"github.com/go-resty/resty/v2"
	"github.com/gorilla/websocket"
)

// 查询与操作分别设置超时，避免较慢的一条龙启动阻塞普通监控请求。
const (
	normalRequestTimeout     = 10 * time.Second
	screenshotRequestTimeout = 30 * time.Second
	actionRequestTimeout     = 5 * time.Minute
)

// remoteConnection 只在后端传递解密凭据，不参与任何界面结果序列化。
type remoteConnection struct {
	Address string
	APIKey  string
}

// RemoteLogStream 将日志读取与具体拨号实现解耦，关闭语义也用于取消轮转读者。
type RemoteLogStream interface {
	ReadMessage() (messageType int, data []byte, err error)
	Close() error
}

// RestyGateway 为短查询、长动作、截图和持续屏幕流分别维护合适的超时。
type RestyGateway struct {
	queryClient      *resty.Client
	screenshotClient *resty.Client
	actionClient     *resty.Client
	streamClient     *http.Client // 为远端屏幕共享提供不设置总超时的长连接客户端。
	logDialer        *websocket.Dialer
}

// NewRestyGateway 为进程内服务建立直连客户端，各能力拥有独立的超时策略。
func NewRestyGateway(queryClient, actionClient *resty.Client) *RestyGateway {
	transport := newRestyTransport()
	useDefaultQueryClient := queryClient == nil
	if queryClient == nil {
		queryClient = newRestyClient(transport, normalRequestTimeout)
	}
	screenshotClient := queryClient
	if useDefaultQueryClient {
		screenshotClient = newRestyClient(transport, screenshotRequestTimeout)
	}
	if actionClient == nil {
		actionClient = newRestyClient(transport, actionRequestTimeout)
	}
	for _, client := range []*resty.Client{queryClient, screenshotClient, actionClient} {
		// 外部传入的客户端也必须直连；克隆标准传输层以保留拨号配置且不修改共享实例。
		directTransport := transport
		if existing, ok := client.GetClient().Transport.(*http.Transport); ok && existing != nil && existing != transport {
			directTransport = existing.Clone()
			directTransport.Proxy = nil
		}
		// 不透明的自定义传输层无法确认代理行为，统一替换为已禁用代理的传输层。
		client.SetTransport(directTransport).RemoveProxy().SetRedirectPolicy(resty.NoRedirectPolicy()).SetRetryCount(0)
	}
	return &RestyGateway{
		queryClient: queryClient, screenshotClient: screenshotClient,
		actionClient: actionClient,
		streamClient: &http.Client{
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		logDialer: &websocket.Dialer{
			Proxy:            nil, // 信令和日志连接始终直连，不读取任何环境代理。
			HandshakeTimeout: normalRequestTimeout,
			NetDialContext:   (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSClientConfig:  &tls.Config{InsecureSkipVerify: true}, // 与普通请求一致，兼容用户自签名的 ABGI 代理。
		},
	}
}

// OpenScreenStream 打开远端 ABGI 的原生 MJPEG 屏幕共享流，不在团酱中重新编码画面。
func (g *RestyGateway) OpenScreenStream(ctx context.Context, connection remoteConnection, profile string) (io.ReadCloser, string, error) {
	requestURL, err := remoteEndpoint(connection.Address, "/api/abgiScreen/stream") // 复用统一地址校验，避免拼接未校验的远端路径。
	if err != nil {
		return nil, "", badRemoteResponse("远端屏幕共享地址无效", err) // 地址无效时不建立网络连接。
	}
	parsedURL, err := url.Parse(requestURL) // 将用户选择的画质档位写入远端共享接口。
	if err != nil {
		return nil, "", badRemoteResponse("远端屏幕共享地址无效", err) // 解析异常时返回统一错误。
	}
	query := parsedURL.Query()                                                               // 保留统一地址处理后的查询参数容器。
	query.Set("profile", profile)                                                            // 使用远端共享接口支持的画质档位。
	parsedURL.RawQuery = query.Encode()                                                      // 完成远端屏幕共享请求地址。
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil) // 将订阅取消绑定到远端长连接。
	if err != nil {
		return nil, "", badRemoteResponse("创建远端屏幕共享请求失败", err) // 请求构造失败时停止转发。
	}
	request.Header.Set("apiKey", connection.APIKey)           // 远端节点密钥只在团酱后端携带。
	request.Header.Set("Accept", "multipart/x-mixed-replace") // 明确要求远端返回 MJPEG 屏幕共享。
	client := g.streamClient                                  // 使用专用长连接客户端，避免截图请求超时限制影响共享。
	if client == nil {                                        // 兼容手工构造 RestyGateway 的测试或旧调用方。
		client = &http.Client{ // 保留 HTTPS 自签名和局域网连接兼容性。
			Transport: newRestyTransport(),
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse // 不允许远端把屏幕流重定向到未知地址。
			},
		}
	}
	response, err := client.Do(request) // 建立后端到远端 ABGI 的屏幕共享连接。
	if err != nil {
		return nil, "", mapNetworkError(err) // 网络错误交给团酱统一错误映射。
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 { // 非成功响应不能当作图片流转发。
		defer response.Body.Close()                                       // 读取错误正文后释放远端连接。
		body, readErr := readBounded(response.Body, maxJSONResponseBytes) // 限制错误响应大小，避免异常节点占用内存。
		if readErr != nil {
			return nil, "", readErr // 错误正文读取失败时保留具体网络错误。
		}
		return nil, "", mapRemoteStatus(response.StatusCode, body, connection.APIKey) // 转换远端鉴权或节点状态错误。
	}
	mediaType, params, err := mime.ParseMediaType(response.Header.Get("Content-Type")) // 校验返回的确实是带边界的 MJPEG。
	if err != nil || !strings.EqualFold(mediaType, "multipart/x-mixed-replace") || strings.TrimSpace(params["boundary"]) == "" {
		response.Body.Close()                                // 协议不符合预期时不把错误页面或单张图片当作媒体流。
		return nil, "", badRemoteResponse("远端屏幕共享格式无效", err) // 返回统一的上游协议错误。
	}
	return response.Body, response.Header.Get("Content-Type"), nil // 将原始共享流交给进程内订阅读取。
}

// newRestyTransport 复用连接池并限制拨号时间，兼容局域网自签名 HTTPS 节点。
func newRestyTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // 默认传输层带有环境代理函数，克隆后必须显式清除以保证直连。
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // 兼容局域网内使用自签名证书的 ABGI 代理。
	return transport
}

// newRestyClient 只配置当前能力的总超时，所有实例都禁用不安全的重定向和重试。
func newRestyClient(transport http.RoundTripper, timeout time.Duration) *resty.Client {
	client := resty.New().
		SetTransport(transport)
	if timeout > 0 {
		client.SetTimeout(timeout)
	}
	return client
}

// NormalizeAddress 只接受节点根地址，避免用户凭据、路径或查询参数混入代理目标。
func NormalizeAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: 地址不能为空", ErrConnectionInvalid)
	}
	if len(raw) > maxAddressLength || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: 地址格式错误", ErrConnectionInvalid)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil {
		return "", fmt.Errorf("%w: 请输入完整的 HTTP 或 HTTPS 地址", ErrConnectionInvalid)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("%w: 地址仅支持 HTTP 或 HTTPS", ErrConnectionInvalid)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%w: 地址不能包含查询参数或锚点", ErrConnectionInvalid)
	}
	if parsed.ForceQuery || (parsed.Path != "" && parsed.Path != "/") || parsed.RawPath != "" {
		return "", fmt.Errorf("%w: 地址只能填写协议、主机和端口", ErrConnectionInvalid)
	}
	parsed.Path = ""
	parsed.RawPath = ""
	parsed.Host = strings.ToLower(parsed.Host)
	return parsed.String(), nil
}

// remoteEndpoint 将业务白名单路径覆盖到已验证的节点地址，调用方不能选择任意目标路径。
func remoteEndpoint(address, endpoint string) (string, error) {
	base, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("invalid normalized address: %w", err)
	}
	base.Path = endpoint
	base.RawPath = ""
	base.RawQuery = ""
	base.Fragment = ""
	return base.String(), nil
}

// Test 先检测状态接口再读取系统名称，鉴权失败时不会把节点误标为在线。
func (g *RestyGateway) Test(ctx context.Context, connection remoteConnection) (NodeTestResult, error) {
	status, err := g.nodeStatus(ctx, connection)
	if err != nil {
		return NodeTestResult{}, err
	}
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/auth/getSystemConfig", nil, maxJSONResponseBytes)
	if err != nil {
		return NodeTestResult{}, err
	}
	var systemConfig struct {
		SystemName string `json:"systemName"`
	}
	if err := json.Unmarshal(body, &systemConfig); err != nil {
		return NodeTestResult{}, badRemoteResponse("远端 ABGI 系统信息响应无效", err)
	}
	systemName := strings.TrimSpace(systemConfig.SystemName)
	return NodeTestResult{Online: true, SystemName: systemName, Status: status}, nil
}

// RuntimeStatus 使用明确字段承接远端状态，监控轮询不会携带额外配置或凭据。
func (g *RestyGateway) RuntimeStatus(ctx context.Context, connection remoteConnection) (RuntimeStatus, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/index", nil, maxJSONResponseBytes)
	if err != nil {
		return RuntimeStatus{}, err
	}
	var upstream *struct {
		Group         string `json:"group"`
		ExpectedToEnd string `json:"ExpectedToEnd"`
		Line          string `json:"line"`
		ScriptName    string `json:"scriptName"`
		Progress      string `json:"progress"`
		Running       bool   `json:"running"`
		JSProgress    string `json:"jsProgress"`
		Title         string `json:"title"`
		IsAdmin       *bool  `json:"isAdmin"`
	}
	if err := json.Unmarshal(body, &upstream); err != nil || upstream == nil {
		return RuntimeStatus{}, badRemoteResponse("远端 ABGI 状态响应无效", err)
	}
	return RuntimeStatus{
		Group: upstream.Group, ExpectedToEnd: upstream.ExpectedToEnd, Line: upstream.Line,
		ScriptName: upstream.ScriptName, Progress: upstream.Progress, Running: upstream.Running,
		JSProgress: upstream.JSProgress, Title: upstream.Title, IsAdmin: upstream.IsAdmin,
		SampledAt: time.Now(),
	}, nil
}

// Catalog 汇总既有团酱动作所需的三个接口，使前端保持相同的选择体验。
func (g *RestyGateway) Catalog(ctx context.Context, connection remoteConnection, view store.View) (Catalog, error) {
	status, err := g.nodeStatus(ctx, connection)
	if err != nil {
		return Catalog{}, err
	}
	oneLongs, err := g.oneLongs(ctx, connection)
	if err != nil {
		return Catalog{}, err
	}
	groups, err := g.scriptGroups(ctx, connection)
	if err != nil {
		return Catalog{}, err
	}
	if oneLongs == nil {
		oneLongs = []string{}
	}
	if groups == nil {
		groups = []string{}
	}
	return Catalog{Connection: view, NodeStatus: status, OneLongs: oneLongs, ScriptGroups: groups}, nil
}

// nodeStatus 保留目录需要的动态状态，交给原生界面前由统一脱敏器再次过滤。
func (g *RestyGateway) nodeStatus(ctx context.Context, connection remoteConnection) (map[string]any, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/index", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	var status map[string]any
	if err := json.Unmarshal(body, &status); err != nil || status == nil {
		return nil, badRemoteResponse("远端 ABGI 状态响应无效", err)
	}
	return status, nil
}

// oneLongs 按真实远端包装结构读取名称，HTTP 成功不能掩盖业务失败。
func (g *RestyGateway) oneLongs(ctx context.Context, connection remoteConnection) ([]string, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/oneLong/oneLongAllName", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	var response struct {
		Status string   `json:"status"`
		Data   []string `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, badRemoteResponse("远端一条龙列表响应无效", err)
	}
	if !strings.EqualFold(response.Status, "success") {
		return nil, remoteBusinessError(body, connection.APIKey)
	}
	return response.Data, nil
}

// scriptGroups 沿用直接字符串数组格式，不要求远端修改原接口。
func (g *RestyGateway) scriptGroups(ctx context.Context, connection remoteConnection) ([]string, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/scriptGroup/listGroups", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	var groups []string
	if err := json.Unmarshal(body, &groups); err != nil {
		return nil, badRemoteResponse("远端配置组列表响应无效", err)
	}
	return groups, nil
}

// 常用快捷键顺序与现有团酱一致，其余节点自定义项目再按名称排序。
var systemHotKeyOrder = []string{
	"启动停止BetterGI",
	"启动停止一条龙",
	"日志与状态窗口展示开关",
	"暂停当前脚本/ 独立任务",
	"停止当前脚本/ 独立任务",
	"游戏截图",
}

// HotKeys 并行读取系统和用户快捷键，等待两路结束后再统一返回或报错。
func (g *RestyGateway) HotKeys(ctx context.Context, connection remoteConnection) (HotKeyCatalog, error) {
	var system []HotKeyItem
	var custom []UserHotKeyItem
	var systemErr error
	var customErr error
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		system, systemErr = g.systemHotKeys(ctx, connection)
	}()
	go func() {
		defer wait.Done()
		custom, customErr = g.userHotKeys(ctx, connection)
	}()
	wait.Wait()
	if systemErr != nil {
		return HotKeyCatalog{}, systemErr
	}
	if customErr != nil {
		return HotKeyCatalog{}, customErr
	}
	return HotKeyCatalog{System: system, Custom: custom}, nil
}

// systemHotKeys 丢弃空键位和异常格式，防止菜单出现不可执行项目。
func (g *RestyGateway) systemHotKeys(ctx context.Context, connection remoteConnection) ([]HotKeyItem, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/HotKeyConfig/HotKeyQuery", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	var response struct {
		Status string            `json:"status"`
		Data   map[string]string `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Data == nil {
		return nil, badRemoteResponse("远端快捷键配置响应无效", err)
	}
	if !strings.EqualFold(response.Status, "success") {
		return nil, remoteBusinessError(body, connection.APIKey)
	}
	return orderedSystemHotKeys(response.Data), nil
}

// orderedSystemHotKeys 避免 Go 映射随机顺序导致菜单每次刷新跳动。
func orderedSystemHotKeys(values map[string]string) []HotKeyItem {
	items := make([]HotKeyItem, 0, len(values))
	seen := make(map[string]struct{}, len(systemHotKeyOrder))
	appendItem := func(name string) {
		seen[name] = struct{}{}
		key, err := normalizeHotKey(values[name])
		if err == nil {
			items = append(items, HotKeyItem{Name: name, Key: key})
		}
	}
	for _, name := range systemHotKeyOrder {
		appendItem(name)
	}
	extraNames := make([]string, 0, len(values))
	for name := range values {
		if _, ok := seen[name]; !ok && strings.TrimSpace(name) != "" {
			extraNames = append(extraNames, name)
		}
	}
	sort.Strings(extraNames)
	for _, name := range extraNames {
		key, err := normalizeHotKey(values[name])
		if err == nil {
			items = append(items, HotKeyItem{Name: strings.TrimSpace(name), Key: key})
		}
	}
	return items
}

// userHotKeys 只接受有效编号、名称与按键，工坊编号不会被误当作快捷键。
func (g *RestyGateway) userHotKeys(ctx context.Context, connection remoteConnection) ([]UserHotKeyItem, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/HotKeyConfig/UserHotKeys", nil, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	var response struct {
		Code int `json:"code"`
		Data []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, badRemoteResponse("远端自定义快捷键响应无效", err)
	}
	if response.Code != http.StatusOK {
		return nil, remoteBusinessError(body, connection.APIKey)
	}
	items := make([]UserHotKeyItem, 0, len(response.Data))
	for _, item := range response.Data {
		name := strings.TrimSpace(item.Name)
		key, keyErr := normalizeHotKey(item.Key)
		if item.ID != 0 && name != "" && keyErr == nil {
			items = append(items, UserHotKeyItem{ID: item.ID, Name: name, Key: key})
		}
	}
	return items, nil
}

// PressKey 使用远端原接口要求的查询参数，密钥仍只在请求头内注入。
func (g *RestyGateway) PressKey(ctx context.Context, connection remoteConnection, key string) error {
	_, err := g.requestWithQuery(ctx, g.actionClient, connection, http.MethodPost, "/api/HotKeyConfig/PressKey", url.Values{"key": {key}}, nil, maxJSONResponseBytes)
	return err
}

// StartOneLong 发送 JSON 字符串而非对象，与现有节点的真实解码方式一致。
func (g *RestyGateway) StartOneLong(ctx context.Context, connection remoteConnection, name string) error {
	body, err := json.Marshal(name)
	if err != nil {
		return err
	}
	response, err := g.request(ctx, g.actionClient, connection, http.MethodPost, "/api/oneLong/startOneLong", body, maxJSONResponseBytes)
	if err != nil {
		return err
	}
	return ensureRemoteBusinessSuccess(response, connection.APIKey)
}

// StartScriptGroups 保持字符串数组载荷，每个节点只提交一次防止重复执行。
func (g *RestyGateway) StartScriptGroups(ctx context.Context, connection remoteConnection, names []string) error {
	response, err := g.request(ctx, g.actionClient, connection, http.MethodPost, "/api/startGroups", names, maxJSONResponseBytes)
	if err != nil {
		return err
	}
	return ensureRemoteBusinessSuccess(response, connection.APIKey)
}

// Screenshot 同时核对媒体类型与 JPEG 文件头，拒绝把错误页面当作截图返回。
func (g *RestyGateway) Screenshot(ctx context.Context, connection remoteConnection) ([]byte, error) {
	body, contentType, err := g.requestWithContentType(ctx, g.screenshotClient, connection, http.MethodGet, "/api/aBgiJt", nil, maxScreenshotBytes)
	if err != nil {
		return nil, err
	}
	mediaType, _, parseErr := mime.ParseMediaType(contentType)
	if parseErr != nil || !strings.EqualFold(mediaType, "image/jpeg") || len(body) < 3 || body[0] != 0xff || body[1] != 0xd8 || body[2] != 0xff {
		return nil, badRemoteResponse("远端截图响应不是图片", nil)
	}
	return body, nil
}

// LatestLogName 采用节点返回的最新首项，并在建立日志连接前排除路径穿越。
func (g *RestyGateway) LatestLogName(ctx context.Context, connection remoteConnection) (string, error) {
	body, err := g.request(ctx, g.queryClient, connection, http.MethodGet, "/api/logFiles", nil, maxJSONResponseBytes)
	if err != nil {
		return "", err
	}
	var upstream *struct {
		Files []string `json:"files"`
	}
	if err := json.Unmarshal(body, &upstream); err != nil || upstream == nil {
		return "", badRemoteResponse("远端 ABGI 日志列表响应无效", err)
	}
	if len(upstream.Files) == 0 {
		return "", &RemoteError{Code: "REMOTE_LOG_NOT_FOUND", Message: "远端 ABGI 暂无可用日志"}
	}
	name, err := normalizeRemoteLogName(upstream.Files[0])
	if err != nil {
		return "", badRemoteResponse("远端 ABGI 日志文件名无效", err)
	}
	return name, nil
}

// normalizeRemoteLogName 只允许单个日志文件名，禁止目录和控制字符进入 WS 地址。
func normalizeRemoteLogName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || len([]rune(name)) > maxRemoteLogNameLength || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("invalid log file name")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\\`) || !strings.EqualFold(filepath.Ext(name), ".log") {
		return "", errors.New("invalid log file path")
	}
	return name, nil
}

// remoteLogEndpoint 按节点 HTTP 协议选择 WS 或 WSS，只连接已登记的节点地址。
func remoteLogEndpoint(address, logName string) (string, error) {
	name, err := normalizeRemoteLogName(logName)
	if err != nil {
		return "", err
	}
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.Host == "" {
		return "", errors.New("invalid remote address")
	}
	switch strings.ToLower(endpoint.Scheme) {
	case "http":
		endpoint.Scheme = "ws"
	case "https":
		endpoint.Scheme = "wss"
	default:
		return "", errors.New("invalid remote scheme")
	}
	endpoint.Path = "/ws/" + name
	endpoint.RawPath = ""
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	return endpoint.String(), nil
}

// OpenLogStream 对握手失败同样执行受控错误映射，不向界面回显底层拨号信息。
func (g *RestyGateway) OpenLogStream(ctx context.Context, connection remoteConnection, logName string) (RemoteLogStream, error) {
	requestURL, err := remoteLogEndpoint(connection.Address, logName)
	if err != nil {
		return nil, badRemoteResponse("远端 ABGI 日志地址无效", err)
	}
	stream, response, dialErr := g.logDialer.DialContext(ctx, requestURL, http.Header{"apiKey": []string{connection.APIKey}})
	if dialErr != nil {
		if response != nil {
			var body []byte
			if response.Body != nil {
				defer response.Body.Close()
				var readErr error
				body, readErr = readBounded(response.Body, 64<<10)
				if readErr != nil {
					return nil, readErr
				}
			}
			return nil, mapRemoteStatus(response.StatusCode, body, connection.APIKey)
		}
		return nil, mapNetworkError(dialErr)
	}
	stream.SetReadLimit(maxRemoteLogMessageSize)
	return stream, nil
}

// request 为无查询参数的固定接口复用统一请求安全边界。
func (g *RestyGateway) request(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, body any, limit int64) ([]byte, error) {
	return g.requestWithQuery(ctx, client, connection, method, endpoint, nil, body, limit)
}

// requestWithQuery 只向已登记节点提交调用方允许的参数，返回体大小仍受限制。
func (g *RestyGateway) requestWithQuery(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, query url.Values, body any, limit int64) ([]byte, error) {
	data, _, err := g.requestWithContentTypeAndQuery(ctx, client, connection, method, endpoint, query, body, limit)
	return data, err
}

// requestWithContentType 让截图能力在读取正文之外核对真实媒体类型。
func (g *RestyGateway) requestWithContentType(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, body any, limit int64) ([]byte, string, error) {
	return g.requestWithContentTypeAndQuery(ctx, client, connection, method, endpoint, nil, body, limit)
}

// requestWithContentTypeAndQuery 集中注入密钥、绑定取消、禁止重定向并限制上游响应。
func (g *RestyGateway) requestWithContentTypeAndQuery(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, query url.Values, body any, limit int64) ([]byte, string, error) {
	requestURL, err := remoteEndpoint(connection.Address, endpoint)
	if err != nil {
		return nil, "", badRemoteResponse("远端地址无效", err)
	}
	if len(query) > 0 {
		parsedURL, parseErr := url.Parse(requestURL)
		if parseErr != nil {
			return nil, "", badRemoteResponse("远端地址无效", parseErr)
		}
		parsedURL.RawQuery = query.Encode()
		requestURL = parsedURL.String()
	}
	request := client.R().
		SetContext(ctx).
		SetHeader("apiKey", connection.APIKey).
		SetHeader("Accept", "application/json").
		SetDoNotParseResponse(true)
	if body != nil {
		request.SetHeader("Content-Type", "application/json").SetBody(body)
	}
	response, requestErr := request.Execute(method, requestURL)
	if errors.Is(requestErr, resty.ErrAutoRedirectDisabled) {
		if response != nil && response.RawResponse != nil && response.RawResponse.Body != nil {
			response.RawResponse.Body.Close()
		}
		return nil, "", redirectRejectedError()
	}
	if response == nil || response.RawResponse == nil {
		return nil, "", mapNetworkError(requestErr)
	}
	raw := response.RawResponse
	defer raw.Body.Close()
	data, readErr := readBounded(raw.Body, limit)
	if readErr != nil {
		return nil, "", readErr
	}
	if raw.StatusCode < 200 || raw.StatusCode >= 300 {
		return nil, "", mapRemoteStatus(raw.StatusCode, data, connection.APIKey)
	}
	if requestErr != nil {
		return nil, "", mapNetworkError(requestErr)
	}
	return data, raw.Header.Get("Content-Type"), nil
}

// readBounded 多读一个字节区分恰好达限与超过上限，避免异常节点耗尽内存。
func readBounded(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, mapNetworkError(err)
	}
	if int64(len(data)) > limit {
		return nil, &RemoteError{Code: "REMOTE_RESPONSE_TOO_LARGE", Message: "远端 ABGI 响应过大"}
	}
	return data, nil
}

// ensureRemoteBusinessSuccess 显式核对业务状态，避免 HTTP 200 掩盖远端拒绝执行。
func ensureRemoteBusinessSuccess(body []byte, apiKey string) error {
	var response struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return badRemoteResponse("远端启动响应无效", err)
	}
	if !strings.EqualFold(response.Status, "success") {
		return remoteBusinessError(body, apiKey)
	}
	return nil
}

// remoteBusinessError 只保留短中文业务提示，节点密钥会在提取过程中被替换。
func remoteBusinessError(body []byte, apiKey string) error {
	return &RemoteError{Code: "REMOTE_ACTION_FAILED", Message: remoteMessage(body, "远端 ABGI 执行失败", apiKey)}
}

// mapRemoteStatus 将远端鉴权与网络类失败转换为稳定本地错误码，便于监控卡显示。
func mapRemoteStatus(status int, body []byte, apiKey string) error {
	message := remoteMessage(body, "远端 ABGI 请求失败", apiKey)
	code := "REMOTE_REQUEST_FAILED"
	switch {
	case status == http.StatusUnauthorized:
		code, message = "REMOTE_AUTH_FAILED", "远端 ABGI 密钥无效"
	case status == http.StatusForbidden:
		code, message = "REMOTE_FORBIDDEN", "远端 ABGI 拒绝访问"
	case status == http.StatusNotFound:
		code = "REMOTE_API_NOT_FOUND"
	case status >= 300 && status < 400:
		code, message = "REMOTE_REDIRECT_REJECTED", "远端 ABGI 返回了不安全的重定向"
	}
	return &RemoteError{Code: code, Message: message, UpstreamStatus: status}
}

// redirectRejectedError 统一表达禁止跟随重定向，防止 apiKey 流向另一个主机。
func redirectRejectedError() error {
	return &RemoteError{
		Code: "REMOTE_REDIRECT_REJECTED", Message: "远端 ABGI 返回了不安全的重定向",
	}
}

// mapNetworkError 区分主动取消、超时和无法连接，不向界面回显敏感系统异常。
func mapNetworkError(err error) error {
	if err == nil {
		return &RemoteError{Code: "REMOTE_UNREACHABLE", Message: "无法连接远端 ABGI"}
	}
	if errors.Is(err, context.Canceled) {
		return &RemoteError{Code: "REMOTE_REQUEST_CANCELLED", Message: "远端 ABGI 请求已取消", Cause: err}
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return &RemoteError{Code: "REMOTE_TIMEOUT", Message: "连接远端 ABGI 超时", Cause: err}
	}
	return &RemoteError{Code: "REMOTE_UNREACHABLE", Message: "无法连接远端 ABGI", Cause: err}
}

// badRemoteResponse 为格式错误保留内部原因，公开层只返回固定可读提示。
func badRemoteResponse(message string, cause error) error {
	return &RemoteError{Code: "REMOTE_BAD_RESPONSE", Message: message, Cause: cause}
}

// remoteMessage 拒绝 HTML、控制字符和过长报错，并过滤可能被上游回显的凭据。
func remoteMessage(body []byte, fallback string, secrets ...string) string {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return fallback
	}
	for _, key := range []string{"error", "message", "msg"} {
		if value, ok := payload[key].(string); ok {
			value = strings.TrimSpace(value)
			if value != "" && strings.IndexFunc(value, unicode.IsControl) < 0 {
				for _, secret := range secrets {
					if secret != "" {
						value = strings.ReplaceAll(value, secret, "[REDACTED]")
					}
				}
				runes := []rune(value)
				if len(runes) > 300 {
					value = string(runes[:300])
				}
				return value
			}
		}
	}
	return fallback
}
