package webrtc

import (
	"errors"

	pion "github.com/pion/webrtc/v4"
)

// CheckCapabilities 验证正式编解码协商和五条控制通道可构建，并完整关闭资源。
// 不创建 offer、不收集 ICE，也不需要连接远端节点或打开本地网关。
func CheckCapabilities() error {
	api, err := nativeAPI()
	if err != nil {
		return err
	}
	peer, err := api.NewPeerConnection(pion.Configuration{})
	if err != nil {
		return err
	}
	for _, label := range channelLabels {
		if _, err = peer.CreateDataChannel(label, nil); err != nil {
			return errors.Join(err, peer.Close(), peer.GracefulClose())
		}
	}
	_, err = peer.AddTransceiverFromKind(pion.RTPCodecTypeVideo, pion.RTPTransceiverInit{Direction: pion.RTPTransceiverDirectionRecvonly})
	return errors.Join(err, peer.Close(), peer.GracefulClose())
}
