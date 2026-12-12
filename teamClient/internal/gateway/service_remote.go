package gateway

import (
	"context"

	"auto-bgi/teamClient/internal/webrtc"
)

// ConnectRemote 在服务生命周期内创建远控，节点凭据和 ICE 快照只在 Go 进程中取用。
func (s *ClientService) ConnectRemote(parent context.Context, nodeID string, options webrtc.Options) (*webrtc.Session, error) {
	ctx, finish, err := s.begin(parent)
	if err != nil {
		return nil, err
	}
	session, err := webrtc.Connect(ctx, s.store, nodeID, options)
	if err != nil {
		finish()
		return nil, err
	}
	// 会话的取消由外部拥有者或服务退出触发；等待放在独立协程，避免回调等待自身。
	go func() {
		<-session.Done()
		finish()
	}()
	return session, nil
}
