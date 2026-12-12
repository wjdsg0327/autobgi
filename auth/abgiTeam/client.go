package abgiTeam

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

	"github.com/go-resty/resty/v2"
	"github.com/gorilla/websocket"
)

const (
	normalRequestTimeout     = 10 * time.Second
	screenshotRequestTimeout = 30 * time.Second
	actionRequestTimeout     = 5 * time.Minute
)

type remoteConnection struct {
	Address string
	APIKey  string
}

type screenshotResponse struct {
	ContentType string
	Body        []byte
}

type RemoteLogStream interface {
	ReadMessage() (messageType int, data []byte, err error)
	Close() error
}

type RemoteGateway interface {
	Test(context.Context, remoteConnection) (NodeTestResult, error)
	RuntimeStatus(context.Context, remoteConnection) (RuntimeStatus, error)
	Catalog(context.Context, remoteConnection, ConnectionView) (Catalog, error)
	HotKeys(context.Context, remoteConnection) (HotKeyCatalog, error)
	PressKey(context.Context, remoteConnection, string) error
	LatestLogName(context.Context, remoteConnection) (string, error)
	OpenLogStream(context.Context, remoteConnection, string) (RemoteLogStream, error)
	StartOneLong(context.Context, remoteConnection, string) error
	StartScriptGroups(context.Context, remoteConnection, []string) error
	Screenshot(context.Context, remoteConnection) (screenshotResponse, error)
}

type RestyGateway struct {
	queryClient      *resty.Client
	screenshotClient *resty.Client
	actionClient     *resty.Client
	streamClient     *http.Client // 为远端屏幕共享提供不设置总超时的长连接客户端。
	logDialer        *websocket.Dialer
}

// NewRestyGateway 保留可选的第三个参数，兼容旧调用方传入独立屏幕客户端的构造方式。
// 当前屏幕共享使用内部长连接客户端，第三个参数继续忽略。
func NewRestyGateway(queryClient, actionClient *resty.Client, _ ...*resty.Client) *RestyGateway {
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
		client.SetRedirectPolicy(resty.NoRedirectPolicy()).SetRetryCount(0)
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
			Proxy:            http.ProxyFromEnvironment,
			HandshakeTimeout: normalRequestTimeout,
			NetDialContext:   (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSClientConfig:  &tls.Config{InsecureSkipVerify: true}, // Match the HTTP client for self-signed ABGI proxies.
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
	query.Set("profile", profile)                                                            // 使用与 screen.vue 相同的共享画质档位。
	parsedURL.RawQuery = query.Encode()                                                      // 完成远端屏幕共享请求地址。
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil) // 将浏览器断开绑定到远端长连接。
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
		response.Body.Close()                                // 协议不符合预期时不把 HTML 或单张图片交给浏览器。
		return nil, "", badRemoteResponse("远端屏幕共享格式无效", err) // 返回统一的上游协议错误。
	}
	return response.Body, response.Header.Get("Content-Type"), nil // 将原始共享流交给团酱代理逐块转发。
}

func newRestyTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // ABGI commonly runs behind a self-signed HTTPS proxy.
	return transport
}

func newRestyClient(transport http.RoundTripper, timeout time.Duration) *resty.Client {
	client := resty.New().
		SetTransport(transport)
	if timeout > 0 {
		client.SetTimeout(timeout)
	}
	return client
}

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

func (g *RestyGateway) Catalog(ctx context.Context, connection remoteConnection, view ConnectionView) (Catalog, error) {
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

var systemHotKeyOrder = []string{
	"启动停止BetterGI",
	"启动停止一条龙",
	"日志与状态窗口展示开关",
	"暂停当前脚本/ 独立任务",
	"停止当前脚本/ 独立任务",
	"游戏截图",
}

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

func (g *RestyGateway) PressKey(ctx context.Context, connection remoteConnection, key string) error {
	_, err := g.requestWithQuery(ctx, g.actionClient, connection, http.MethodPost, "/api/HotKeyConfig/PressKey", url.Values{"key": {key}}, nil, maxJSONResponseBytes)
	return err
}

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

func (g *RestyGateway) StartScriptGroups(ctx context.Context, connection remoteConnection, names []string) error {
	response, err := g.request(ctx, g.actionClient, connection, http.MethodPost, "/api/startGroups", names, maxJSONResponseBytes)
	if err != nil {
		return err
	}
	return ensureRemoteBusinessSuccess(response, connection.APIKey)
}

func (g *RestyGateway) Screenshot(ctx context.Context, connection remoteConnection) (screenshotResponse, error) {
	body, contentType, err := g.requestWithContentType(ctx, g.screenshotClient, connection, http.MethodGet, "/api/aBgiJt", nil, maxScreenshotBytes)
	if err != nil {
		return screenshotResponse{}, err
	}
	mediaType, _, parseErr := mime.ParseMediaType(contentType)
	if parseErr != nil || !strings.EqualFold(mediaType, "image/jpeg") || len(body) < 3 || body[0] != 0xff || body[1] != 0xd8 || body[2] != 0xff {
		return screenshotResponse{}, badRemoteResponse("远端截图响应不是图片", nil)
	}
	return screenshotResponse{ContentType: "image/jpeg", Body: body}, nil
}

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
		return "", &RemoteError{Code: "REMOTE_LOG_NOT_FOUND", Message: "远端 ABGI 暂无可用日志", HTTPStatus: http.StatusBadGateway}
	}
	name, err := normalizeRemoteLogName(upstream.Files[0])
	if err != nil {
		return "", badRemoteResponse("远端 ABGI 日志文件名无效", err)
	}
	return name, nil
}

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

func (g *RestyGateway) request(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, body any, limit int64) ([]byte, error) {
	return g.requestWithQuery(ctx, client, connection, method, endpoint, nil, body, limit)
}

func (g *RestyGateway) requestWithQuery(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, query url.Values, body any, limit int64) ([]byte, error) {
	data, _, err := g.requestWithContentTypeAndQuery(ctx, client, connection, method, endpoint, query, body, limit)
	return data, err
}

func (g *RestyGateway) requestWithContentType(ctx context.Context, client *resty.Client, connection remoteConnection, method, endpoint string, body any, limit int64) ([]byte, string, error) {
	return g.requestWithContentTypeAndQuery(ctx, client, connection, method, endpoint, nil, body, limit)
}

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

func readBounded(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, mapNetworkError(err)
	}
	if int64(len(data)) > limit {
		return nil, &RemoteError{Code: "REMOTE_RESPONSE_TOO_LARGE", Message: "远端 ABGI 响应过大", HTTPStatus: http.StatusBadGateway}
	}
	return data, nil
}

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

func remoteBusinessError(body []byte, apiKey string) error {
	return &RemoteError{Code: "REMOTE_ACTION_FAILED", Message: remoteMessage(body, "远端 ABGI 执行失败", apiKey), HTTPStatus: http.StatusFailedDependency}
}

func mapRemoteStatus(status int, body []byte, apiKey string) error {
	message := remoteMessage(body, "远端 ABGI 请求失败", apiKey)
	code := "REMOTE_REQUEST_FAILED"
	localStatus := http.StatusBadGateway
	switch {
	case status == http.StatusUnauthorized:
		code, message, localStatus = "REMOTE_AUTH_FAILED", "远端 ABGI 密钥无效", http.StatusFailedDependency
	case status == http.StatusForbidden:
		code, message, localStatus = "REMOTE_FORBIDDEN", "远端 ABGI 拒绝访问", http.StatusFailedDependency
	case status == http.StatusNotFound:
		code = "REMOTE_API_NOT_FOUND"
	case status >= 300 && status < 400:
		code, message = "REMOTE_REDIRECT_REJECTED", "远端 ABGI 返回了不安全的重定向"
	}
	return &RemoteError{Code: code, Message: message, HTTPStatus: localStatus, UpstreamStatus: status}
}

func redirectRejectedError() error {
	return &RemoteError{
		Code: "REMOTE_REDIRECT_REJECTED", Message: "远端 ABGI 返回了不安全的重定向",
		HTTPStatus: http.StatusBadGateway,
	}
}

func mapNetworkError(err error) error {
	if err == nil {
		return &RemoteError{Code: "REMOTE_UNREACHABLE", Message: "无法连接远端 ABGI", HTTPStatus: http.StatusBadGateway}
	}
	if errors.Is(err, context.Canceled) {
		return &RemoteError{Code: "REMOTE_REQUEST_CANCELLED", Message: "远端 ABGI 请求已取消", HTTPStatus: 499, Cause: err}
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return &RemoteError{Code: "REMOTE_TIMEOUT", Message: "连接远端 ABGI 超时", HTTPStatus: http.StatusGatewayTimeout, Cause: err}
	}
	return &RemoteError{Code: "REMOTE_UNREACHABLE", Message: "无法连接远端 ABGI", HTTPStatus: http.StatusBadGateway, Cause: err}
}

func badRemoteResponse(message string, cause error) error {
	return &RemoteError{Code: "REMOTE_BAD_RESPONSE", Message: message, HTTPStatus: http.StatusBadGateway, Cause: cause}
}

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
