// Package gateway 为原生桌面提供受保护节点的进程内业务服务，不监听本地端口。
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"strings"
	"sync"
	"time"

	"auto-bgi/teamClient/internal/store"
)

// ErrServiceClosed 供宿主识别服务已经退出的情况。
var ErrServiceClosed = errors.New("团酱业务服务已关闭")

// ClientServiceOptions 控制后台轮转检查和批量并发，不包含网络代理配置。
type ClientServiceOptions struct {
	LogRefreshInterval time.Duration
	MaxConcurrency     int
}

// ClientService 为 Native UI 提供进程内直连能力，统一回收请求与订阅。
type ClientService struct {
	store   *store.Store
	remote  *RestyGateway
	options ClientServiceOptions
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	closed  bool
	done    chan struct{}
	wg      sync.WaitGroup
	busy    map[string]struct{}
}

// NewClientService 复用禁用代理的远端客户端，创建时无需开启本地端口。
func NewClientService(nodes *store.Store, settings ...ClientServiceOptions) (*ClientService, error) {
	if nodes == nil {
		return nil, ErrStoreUnavailable
	}
	options := ClientServiceOptions{LogRefreshInterval: time.Minute, MaxConcurrency: 8}
	if len(settings) > 0 {
		if settings[0].LogRefreshInterval > 0 {
			options.LogRefreshInterval = settings[0].LogRefreshInterval
		}
		if settings[0].MaxConcurrency > 0 {
			options.MaxConcurrency = min(settings[0].MaxConcurrency, maxBatchConnections)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &ClientService{store: nodes, remote: NewRestyGateway(nil, nil), options: options, ctx: ctx, cancel: cancel, done: make(chan struct{}), busy: make(map[string]struct{})}, nil
}

// Close 先取消请求和订阅，再等待全部工作退出；并发调用会等待同一次关闭完成。
func (s *ClientService) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.done
		return nil
	}
	s.closed = true
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
	s.remote.queryClient.GetClient().CloseIdleConnections()
	s.remote.screenshotClient.GetClient().CloseIdleConnections()
	s.remote.actionClient.GetClient().CloseIdleConnections()
	s.remote.streamClient.CloseIdleConnections()
	close(s.done)
	return nil
}

// begin 在关闭门禁内登记工作，并把宿主取消与服务退出合并到同一上下文。
func (s *ClientService) begin(parent context.Context) (context.Context, context.CancelFunc, error) {
	if s == nil {
		return nil, nil, ErrServiceClosed
	}
	if parent == nil {
		parent = context.Background()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, ErrServiceClosed
	}
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(s.ctx, cancel)
	s.wg.Add(1)
	var once sync.Once
	finish := func() { once.Do(func() { stop(); cancel(); s.wg.Done() }) }
	return ctx, finish, nil
}

// serviceStore 为存储操作登记生命周期，关闭时也会等待原子文件写入结束。
func serviceStore[T any](s *ClientService, operation func() (T, error)) (T, error) {
	var zero T
	_, finish, err := s.begin(context.Background())
	if err != nil {
		return zero, err
	}
	defer finish()
	return operation()
}

// serviceQuery 统一获取凭据、合并取消和脱敏，明文密钥不会进入公开结果。
func serviceQuery[T any](s *ClientService, parent context.Context, id string, operation func(context.Context, remoteConnection) (T, error)) (T, error) {
	var zero T
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return zero, err
	}
	defer finish()
	remote, err := s.store.Remote(id)
	if err != nil {
		return zero, err
	}
	result, err := operation(ctx, remoteConnection{Address: remote.Address, APIKey: remote.APIKey})
	if err != nil {
		return zero, err
	}
	return redactNative(result, remote.APIKey)
}

// redactNative 保留公开结果类型，同时过滤远端可能回显的凭据。
func redactNative[T any](value T, key string) (T, error) {
	var clean T
	data, err := json.Marshal(safeValue(value, key))
	if err != nil {
		return clean, badRemoteResponse("远端响应无法脱敏", err)
	}
	if err = json.Unmarshal(data, &clean); err != nil {
		return clean, badRemoteResponse("远端响应格式无效", err)
	}
	return clean, nil
}

// safeValue 递归过滤远端结果中的密钥字段和值，原生界面只接收清理后的快照。
func safeValue(value any, key string) any {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var decoded any
	if json.Unmarshal(data, &decoded) != nil {
		return nil
	}
	var clean func(any) any
	clean = func(value any) any {
		switch current := value.(type) {
		case string:
			if key != "" {
				return strings.ReplaceAll(current, key, "[REDACTED]")
			}
		case map[string]any:
			for name, item := range current {
				if strings.EqualFold(name, "apikey") || strings.EqualFold(name, "token") || (key != "" && strings.Contains(name, key)) {
					delete(current, name)
				} else {
					current[name] = clean(item)
				}
			}
		case []any:
			for index, item := range current {
				current[index] = clean(item)
			}
		}
		return value
	}
	return clean(decoded)
}

// ListNodes 返回没有任何凭据的节点快照。
func (s *ClientService) ListNodes() ([]store.View, error) {
	return serviceStore(s, func() ([]store.View, error) { return s.store.List(), nil })
}

// GetNode 读取一个脱敏节点。
func (s *ClientService) GetNode(id string) (store.View, error) {
	return serviceStore(s, func() (store.View, error) { return s.store.Get(id) })
}

// CreateNode 由 Store 使用当前用户保护节点密钥。
func (s *ClientService) CreateNode(input store.Input) (store.View, error) {
	return serviceStore(s, func() (store.View, error) { return s.store.Create(input) })
}

// UpdateNode 保留空密钥时的已有凭据。
func (s *ClientService) UpdateNode(id string, input store.Input) (store.View, error) {
	return serviceStore(s, func() (store.View, error) { return s.store.Update(id, input) })
}

// DeleteNode 删除节点持久化记录。
func (s *ClientService) DeleteNode(id string) error {
	_, err := serviceStore(s, func() (struct{}, error) { return struct{}{}, s.store.Delete(id) })
	return err
}

// SetNodeEnabled 立即影响后续远端调用是否可以获取凭据。
func (s *ClientService) SetNodeEnabled(id string, enabled bool) (store.View, error) {
	return serviceStore(s, func() (store.View, error) { return s.store.SetEnabled(id, enabled) })
}

// TestNode 检测节点并保留在线、离线或鉴权失败标记，失败时仍返回最新节点视图。
func (s *ClientService) TestNode(parent context.Context, id string) (NodeTestResult, store.View, error) {
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return NodeTestResult{}, store.View{}, err
	}
	defer finish()
	remote, err := s.store.Remote(id)
	if err != nil {
		return NodeTestResult{}, store.View{}, err
	}
	result, callErr := s.remote.Test(ctx, remoteConnection{Address: remote.Address, APIKey: remote.APIKey})
	clean, cleanErr := redactNative(result, remote.APIKey)
	if cleanErr != nil {
		return NodeTestResult{}, store.View{}, cleanErr
	}
	view, saveErr := s.store.SetStatus(id, statusForError(callErr), clean.SystemName)
	if saveErr != nil {
		return clean, view, saveErr
	}
	return clean, view, callErr
}

// statusForError 将统一错误映射为可保存的节点连接状态。
func statusForError(err error) string {
	if err == nil {
		return ConnectionStatusOnline
	}
	var remote *RemoteError
	if errors.As(err, &remote) && (remote.Code == "REMOTE_AUTH_FAILED" || remote.Code == "REMOTE_FORBIDDEN") {
		return ConnectionStatusAuthFailed
	}
	return ConnectionStatusOffline
}

// RuntimeStatus 返回当前节点运行状态。
func (s *ClientService) RuntimeStatus(ctx context.Context, id string) (RuntimeStatus, error) {
	return serviceQuery(s, ctx, id, s.remote.RuntimeStatus)
}

// Catalog 读取一条龙、配置组和节点状态。
func (s *ClientService) Catalog(ctx context.Context, id string) (Catalog, error) {
	return serviceQuery(s, ctx, id, func(local context.Context, remote remoteConnection) (Catalog, error) {
		view, err := s.store.Get(id)
		if err != nil {
			return Catalog{}, err
		}
		return s.remote.Catalog(local, remote, view)
	})
}

// HotKeys 读取系统和自定义快捷键。
func (s *ClientService) HotKeys(ctx context.Context, id string) (HotKeyCatalog, error) {
	return serviceQuery(s, ctx, id, s.remote.HotKeys)
}

// PressHotKey 先校验组合键，再直接触发远端按键。
func (s *ClientService) PressHotKey(ctx context.Context, id, key string) error {
	key, err := normalizeHotKey(key)
	if err != nil {
		return err
	}
	_, err = serviceQuery(s, ctx, id, func(local context.Context, remote remoteConnection) (struct{}, error) {
		return struct{}{}, s.remote.PressKey(local, remote, key)
	})
	return err
}

// ManagedScripts 读取凯瑟琳工坊脚本编号与昵称。
func (s *ClientService) ManagedScripts(ctx context.Context, id string) ([]ManagedScript, error) {
	return serviceQuery(s, ctx, id, s.remote.ManagedScripts)
}

// QuickAction 通过同一批量校验入口执行单节点快捷动作。
func (s *ClientService) QuickAction(ctx context.Context, id, action, nickname string) (ActionResult, error) {
	return s.singleAction(ctx, BatchActionRequest{ConnectionIDs: []string{id}, Kind: "quick", Action: action, Nickname: nickname})
}

// StartOneLong 通过同一互斥入口启动单节点一条龙。
func (s *ClientService) StartOneLong(ctx context.Context, id, name string) (ActionResult, error) {
	return s.singleAction(ctx, BatchActionRequest{ConnectionIDs: []string{id}, Kind: "one-long/start", Name: name})
}

// StartScriptGroups 通过同一互斥入口启动单节点配置组。
func (s *ClientService) StartScriptGroups(ctx context.Context, id string, names []string) (ActionResult, error) {
	return s.singleAction(ctx, BatchActionRequest{ConnectionIDs: []string{id}, Kind: "script-groups/start", Names: names})
}

// Screenshot 返回独占 JPEG 字节与独立图像，后续截图不会覆盖该画面。
func (s *ClientService) Screenshot(parent context.Context, id string) ([]byte, image.Image, error) {
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return nil, nil, err
	}
	defer finish()
	remote, err := s.store.Remote(id)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.remote.Screenshot(ctx, remoteConnection{Address: remote.Address, APIKey: remote.APIKey})
	if err != nil {
		return nil, nil, err
	}
	picture, err := decodeNativeJPEG(data)
	if err != nil {
		return nil, nil, err
	}
	return data, picture, nil
}

// decodeNativeJPEG 在解码前限制像素数，避免很小的恶意 JPEG 触发大额图像分配。
func decodeNativeJPEG(data []byte) (image.Image, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, badRemoteResponse("远端 JPEG 格式无效", err)
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 32<<20 {
		return nil, badRemoteResponse("远端 JPEG 尺寸超出限制", nil)
	}
	picture, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, badRemoteResponse("远端 JPEG 解码失败", err)
	}
	return picture, nil
}

// ICESettings 返回配置及生效列表的独立快照。
func (s *ClientService) ICESettings() (store.ICEView, error) {
	return serviceStore(s, func() (store.ICEView, error) { return s.store.ICESettings(), nil })
}

// SaveICESettings 复用 Store 的 TURN 密码保护与原子写入。
func (s *ClientService) SaveICESettings(config store.ICEConfig) (store.ICEView, error) {
	return serviceStore(s, func() (store.ICEView, error) { return s.store.SaveICESettings(config) })
}

// redactText 同时用于日志文本与轮转文件名，防止远端把 API 密钥回显到界面。
func redactText(text, key string) string {
	if key != "" {
		return strings.ReplaceAll(text, key, "[REDACTED]")
	}
	return text
}
