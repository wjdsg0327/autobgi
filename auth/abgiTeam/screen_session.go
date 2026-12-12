package abgiTeam

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 屏幕会话只保存取消函数和代次，不抓屏、不缓存、不汇聚图像。
type teamScreenSession struct {
	mu      sync.Mutex
	closed  bool
	streams map[string]*teamScreenRequest
}

// 每个节点只保留最新代次；已结束代次也保留编号，拒绝迟到的图片请求重新连接。
type teamScreenRequest struct {
	sequence uint64
	cancel   context.CancelFunc
}

const teamScreenSessionTimeout = 25 * time.Second // 页面失去响应时，即使浏览器未断图流也自动释放远端。

// screenSession 使用独立 WebSocket 确认页面仍在观看，断开后立即取消页面全部图流。
func (s *Service) screenSession(c *gin.Context) {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		writeInternalError(c, "创建屏幕会话失败")
		return
	}
	socket, err := teamLogUpgrader.Upgrade(c.Writer, c.Request, nil) // 复用鉴权路由下已有的同源检查。
	if err != nil {
		return
	}
	defer socket.Close()
	id := hex.EncodeToString(randomID[:])
	session := &teamScreenSession{streams: make(map[string]*teamScreenRequest)}
	s.screenSessions.Store(id, session)
	defer func() { // 先移除会话，之后到达的旧图片请求不能再创建上游。
		s.screenSessions.Delete(id)
		session.close()
	}()
	socket.SetReadLimit(2048)
	_ = socket.SetWriteDeadline(time.Now().Add(teamScreenStreamWriteTimeout))
	if err := socket.WriteJSON(gin.H{"type": "ready", "sessionId": id}); err != nil {
		return
	}
	for { // 心跳和停止命令来自当前页面，无心跳超过期限就释放所有上游。
		_ = socket.SetReadDeadline(time.Now().Add(teamScreenSessionTimeout))
		var command struct {
			Type         string `json:"type"`
			ConnectionID string `json:"connectionId"`
			Sequence     uint64 `json:"sequence"`
		}
		if err := socket.ReadJSON(&command); err != nil {
			return
		}
		switch command.Type {
		case "ping":
			// 应用层心跳只维持页面租期，不触发截图和新的图流。
		case "stop":
			if command.ConnectionID == "" || len(command.ConnectionID) > 128 || command.Sequence == 0 {
				return
			}
			session.stop(command.ConnectionID, command.Sequence)
		default:
			return
		}
	}
}

// claim 为一个节点绑定新请求，并取消该页面该节点尚未结束的旧请求。
func (s *teamScreenSession) claim(parent context.Context, id string, sequence uint64) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.streams[id]
	if s.closed || sequence == 0 || (previous != nil && previous.sequence >= sequence) {
		return nil, nil, errors.New("屏幕会话或请求已失效")
	}
	if previous != nil && previous.cancel != nil {
		previous.cancel()
	}
	ctx, cancel := context.WithCancel(parent)
	request := &teamScreenRequest{sequence: sequence, cancel: cancel}
	s.streams[id] = request
	return ctx, func() { // 保留代次但释放取消函数；旧请求退出不能清除新请求状态。
		cancel()
		s.mu.Lock()
		if s.streams[id] == request {
			request.cancel = nil
		}
		s.mu.Unlock()
	}, nil
}

// stop 也记录尚未到达的图片请求，处理停止命令比 HTTP 图片请求更早到达的情况。
func (s *teamScreenSession) stop(id string, sequence uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.streams[id]
	if s.closed || (previous != nil && previous.sequence > sequence) {
		return
	}
	if previous != nil && previous.cancel != nil {
		previous.cancel()
	}
	s.streams[id] = &teamScreenRequest{sequence: sequence}
}

// close 与图片请求并发安全，重复关闭不会影响其他浏览器或页面的会话。
func (s *teamScreenSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for _, request := range s.streams {
		if request.cancel != nil {
			request.cancel()
		}
	}
	clear(s.streams)
}

// resolveScreenSession 只接受由已鉴权控制连接创建且仍存活的页面会话。
func (s *Service) resolveScreenSession(c *gin.Context) *teamScreenSession {
	value, ok := s.screenSessions.Load(c.Query("session"))
	if !ok {
		writeAPIError(c, http.StatusConflict, "SCREEN_SESSION_CLOSED", "屏幕会话已断开，请重新进入团酱")
		return nil
	}
	return value.(*teamScreenSession)
}
