package gateway

import (
	"context"
	"errors"
	"image"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// MJPEGFrame 的数据归本次回调所有，宿主可以安全延迟上传或保存。
type MJPEGFrame struct {
	JPEG       []byte
	Image      image.Image
	CapturedAt time.Time
}

// MJPEGSubscription 控制单个缩略流，读取失败时通过 Err 查询终止原因。
type MJPEGSubscription struct {
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
	mu     sync.RWMutex
	err    error
}

// Stop 可从画面回调中调用，只负责取消，不等待当前回调退出。
func (s *MJPEGSubscription) Stop() {
	if s != nil {
		s.once.Do(s.cancel)
	}
}

// Close 停止订阅并等待读者退出；回调内部请使用 Stop 避免等待自身。
func (s *MJPEGSubscription) Close() error {
	if s == nil {
		return nil
	}
	s.Stop()
	<-s.done
	return s.Err()
}

// Done 在回调与读取协程均结束后关闭。
func (s *MJPEGSubscription) Done() <-chan struct{} { return s.done }

// Err 返回读取错误，主动取消和正常流结束均视为成功。
func (s *MJPEGSubscription) Err() error { s.mu.RLock(); defer s.mu.RUnlock(); return s.err }

// setError 将后台终止原因安全交给 UI。
func (s *MJPEGSubscription) setError(err error) { s.mu.Lock(); s.err = err; s.mu.Unlock() }

// StartMJPEG 解析远端 multipart JPEG 并限制回调频率；maxFPS=0 使用每秒五帧。
func (s *ClientService) StartMJPEG(parent context.Context, id, profile string, maxFPS int, callback func(MJPEGFrame)) (*MJPEGSubscription, error) {
	if callback == nil {
		return nil, errors.New("缩略图回调不能为空")
	}
	if maxFPS == 0 {
		maxFPS = 5
	}
	if maxFPS < 1 || maxFPS > 60 {
		return nil, errors.New("缩略图帧率必须位于 [1, 60]")
	}
	if profile == "" {
		profile = "balanced"
	}
	switch profile {
	case "smooth", "balanced", "clear", "hd":
	default:
		return nil, errors.New("缩略图画质档位无效")
	}
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return nil, err
	}
	remote, err := s.store.Remote(id)
	if err != nil {
		finish()
		return nil, err
	}
	stream, contentType, err := s.remote.OpenScreenStream(ctx, remoteConnection{Address: remote.Address, APIKey: remote.APIKey}, profile)
	if err != nil {
		finish()
		return nil, err
	}
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		stream.Close()
		finish()
		return nil, badRemoteResponse("远端屏幕共享格式无效", err)
	}
	child, cancel := context.WithCancel(ctx)
	subscription := &MJPEGSubscription{cancel: cancel, done: make(chan struct{})}
	// 取消时关闭读取体，解除 NextPart 阻塞；该钩子在读者退出前释放。
	stop := context.AfterFunc(child, func() { _ = stream.Close() })
	go func() {
		defer finish()
		defer close(subscription.done)
		defer cancel()
		defer stream.Close()
		defer stop()
		reader := multipart.NewReader(stream, params["boundary"])
		interval := time.Second / time.Duration(maxFPS)
		var previous time.Time
		for child.Err() == nil {
			part, readErr := reader.NextPart()
			if readErr != nil {
				if child.Err() == nil && !errors.Is(readErr, io.EOF) {
					subscription.setError(mapNetworkError(readErr))
				}
				return
			}
			data, readErr := readMJPEGPart(part)
			if readErr != nil {
				subscription.setError(readErr)
				return
			}
			_ = part.Close()
			if data == nil {
				continue
			}
			now := time.Now()
			if !previous.IsZero() && now.Sub(previous) < interval {
				continue
			}
			picture, decodeErr := decodeNativeJPEG(data)
			if decodeErr != nil {
				subscription.setError(decodeErr)
				return
			}
			previous = now
			// 回调串行执行并形成背压，服务本身不会无限积压图像；UI 应将更新投递到自己的 UI 线程。
			if child.Err() != nil {
				return
			}
			callback(MJPEGFrame{JPEG: data, Image: picture, CapturedAt: now})
		}
	}()
	return subscription, nil
}

// readMJPEGPart 对每部分严格限长，非 JPEG 部分也不能通过持续上传占满内存。
func readMJPEGPart(part *multipart.Part) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(part, maxScreenshotBytes+1))
	if err != nil {
		return nil, mapNetworkError(err)
	}
	if len(data) > maxScreenshotBytes {
		return nil, badRemoteResponse("远端缩略图超过大小限制", nil)
	}
	media, _, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(media, "image/jpeg") {
		return nil, nil
	}
	return data, nil
}

// LogLine 保存有界增量行及当前文件名，轮转时不需要重建 UI 订阅。
type LogLine struct {
	FileName   string
	Text       string
	CapturedAt time.Time
}

// LogSubscription 使用固定容量环形缓冲，旧日志不会被底层切片继续持有。
type LogSubscription struct {
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
	mu     sync.RWMutex
	lines  []LogLine
	next   int
	count  int
	err    error
}

// Stop 允许日志回调取消订阅而不等待自身。
func (s *LogSubscription) Stop() {
	if s != nil {
		s.once.Do(s.cancel)
	}
}

// Close 取消当前 WebSocket 与轮转检查并等待读者退出。
func (s *LogSubscription) Close() error {
	if s == nil {
		return nil
	}
	s.Stop()
	<-s.done
	return s.Err()
}

// Done 在当前读取与轮转工作全部结束后关闭。
func (s *LogSubscription) Done() <-chan struct{} { return s.done }

// Err 返回日志订阅的终止原因，主动取消返回 nil。
func (s *LogSubscription) Err() error { s.mu.RLock(); defer s.mu.RUnlock(); return s.err }

// RecentLines 返回由旧到新的独立快照。
func (s *LogSubscription) RecentLines() []LogLine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]LogLine, 0, s.count)
	start := (s.next - s.count + len(s.lines)) % len(s.lines)
	for i := 0; i < s.count; i++ {
		result = append(result, s.lines[(start+i)%len(s.lines)])
	}
	return result
}

// appendLine 替换最旧记录，不保留达到上限前的历史字符串引用。
func (s *LogSubscription) appendLine(line LogLine) {
	s.mu.Lock()
	s.lines[s.next] = line
	s.next = (s.next + 1) % len(s.lines)
	s.count = min(s.count+1, len(s.lines))
	s.mu.Unlock()
}

// setError 保存受控错误供 UI 后续读取。
func (s *LogSubscription) setError(err error) { s.mu.Lock(); s.err = err; s.mu.Unlock() }

// SubscribeLogs 先建立真实远端日志连接，再跟随轮转；每行和文件名均过滤密钥。
func (s *ClientService) SubscribeLogs(parent context.Context, id string, maxLines int, callback func(LogLine)) (*LogSubscription, error) {
	if callback == nil {
		return nil, errors.New("日志回调不能为空")
	}
	if maxLines < 1 || maxLines > 10000 {
		return nil, errors.New("日志缓冲行数必须位于 [1, 10000]")
	}
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return nil, err
	}
	remote, err := s.store.Remote(id)
	if err != nil {
		finish()
		return nil, err
	}
	connection := remoteConnection{Address: remote.Address, APIKey: remote.APIKey}
	name, err := s.remote.LatestLogName(ctx, connection)
	if err != nil {
		finish()
		return nil, err
	}
	stream, err := s.remote.OpenLogStream(ctx, connection, name)
	if err != nil {
		finish()
		return nil, err
	}
	child, cancel := context.WithCancel(ctx)
	subscription := &LogSubscription{cancel: cancel, done: make(chan struct{}), lines: make([]LogLine, maxLines)}
	go func() {
		defer finish()
		defer close(subscription.done)
		defer cancel()
		for {
			next, runErr := s.readNativeLogs(child, connection, name, stream, subscription, callback)
			if runErr != nil {
				if child.Err() == nil {
					subscription.setError(runErr)
				}
				return
			}
			if next == "" || child.Err() != nil {
				return
			}
			name = next
			stream, runErr = s.remote.OpenLogStream(child, connection, name)
			if runErr != nil {
				if child.Err() == nil {
					subscription.setError(runErr)
				}
				return
			}
		}
	}()
	return subscription, nil
}

// nativeLogRead 让一轮 WebSocket 读者在停止或轮转时及时退出。
type nativeLogRead struct {
	kind int
	data []byte
	err  error
}

// readNativeLogs 每轮只保留一个读者，关闭当前流并等待后才允许启动下一轮。
func (s *ClientService) readNativeLogs(ctx context.Context, connection remoteConnection, name string, stream RemoteLogStream, subscription *LogSubscription, callback func(LogLine)) (string, error) {
	local, cancel := context.WithCancel(ctx)
	reads := make(chan nativeLogRead, 1)
	readDone := make(chan struct{})
	stop := context.AfterFunc(local, func() { _ = stream.Close() })
	go func() {
		defer close(readDone)
		for {
			kind, data, err := stream.ReadMessage()
			select {
			case reads <- nativeLogRead{kind, data, err}:
			case <-local.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() { cancel(); _ = stream.Close(); stop(); <-readDone }()
	ticker := time.NewTicker(s.options.LogRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", nil
		case item := <-reads:
			if item.err != nil {
				return "", mapNetworkError(item.err)
			}
			if item.kind != websocket.TextMessage {
				continue
			}
			text := redactText(strings.ReplaceAll(string(item.data), "\r\n", "\n"), connection.APIKey)
			// 宿主 /ws/:name 用 ReadString('\n') 逐行发出完整文本消息；这里同时兼容一条消息携带多行。
			for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
				if ctx.Err() != nil {
					return "", nil
				}
				value := LogLine{FileName: redactText(name, connection.APIKey), Text: line, CapturedAt: time.Now()}
				subscription.appendLine(value)
				callback(value)
			}
		case <-ticker.C:
			latest, err := s.remote.LatestLogName(local, connection)
			if err == nil && latest != name {
				return latest, nil
			}
		}
	}
}
