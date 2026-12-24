package OneRemote

import (
	"encoding/binary"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var desktopUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 256 * 1024,
	CheckOrigin: func(request *http.Request) bool {
		origin := request.Header.Get("Origin")
		if origin == "" {
			return true
		}
		parsed, err := url.Parse(origin)
		if err != nil {
			return false
		}
		if strings.EqualFold(parsed.Host, request.Host) {
			return true
		}
		forwardedHost := strings.TrimSpace(strings.Split(request.Header.Get("X-Forwarded-Host"), ",")[0])
		return forwardedHost != "" && strings.EqualFold(parsed.Host, forwardedHost)
	},
}

func ServeDesktop(context *gin.Context) {
	profileID := strings.TrimSpace(context.Param("id"))
	desktop, err := defaultManager.Desktop(profileID)
	if err != nil {
		writeProfileError(context, err)
		return
	}

	connection, err := desktopUpgrader.Upgrade(context.Writer, context.Request, nil)
	if err != nil {
		return
	}
	defer connection.Close()

	frames, unsubscribe := desktop.Subscribe()
	defer unsubscribe()
	pressedKeys := make(map[int]struct{})
	pressedButtons := make(map[int]struct{})
	lastX, lastY := 0, 0
	defer func() {
		for scanCode := range pressedKeys {
			_ = defaultManager.SendDesktopInput(profileID, DesktopInput{Type: "keyUp", ScanCode: scanCode})
		}
		for button := range pressedButtons {
			_ = defaultManager.SendDesktopInput(profileID, DesktopInput{Type: "mouseUp", Button: button, X: lastX, Y: lastY})
		}
	}()
	done := make(chan struct{})
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer connection.Close()
		width, height := desktop.Dimensions()
		status, _ := defaultManager.Status(profileID)
		connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := connection.WriteJSON(gin.H{
			"type": "ready", "width": width, "height": height, "state": status.State,
		}); err != nil {
			return
		}
		ping := time.NewTicker(20 * time.Second)
		defer ping.Stop()
		statusUpdates := time.NewTicker(time.Second)
		defer statusUpdates.Stop()
		for {
			select {
			case frame, ok := <-frames:
				if !ok {
					// 桌面随熔断释放时，尽力发送最终状态后再关闭 WebSocket。
					if status, exists := defaultManager.Status(profileID); exists {
						connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
						_ = connection.WriteJSON(desktopStatusMessage(status))
					}
					return
				}
				connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := connection.WriteMessage(websocket.BinaryMessage, encodeDesktopFrame(frame)); err != nil {
					return
				}
			case <-ping.C:
				connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					return
				}
			case <-statusUpdates.C:
				status, ok := defaultManager.Status(profileID)
				if !ok {
					return
				}
				connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := connection.WriteJSON(desktopStatusMessage(status)); err != nil {
					return
				}
				if !status.Desired {
					return
				}
			case <-done:
				return
			}
		}
	}()

	connection.SetReadLimit(4096)
	connection.SetReadDeadline(time.Now().Add(60 * time.Second))
	connection.SetPongHandler(func(string) error {
		connection.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	for {
		var input DesktopInput
		if err := connection.ReadJSON(&input); err != nil {
			break
		}
		if err := defaultManager.SendDesktopInput(profileID, input); err != nil {
			continue
		}
		switch input.Type {
		case "keyDown":
			pressedKeys[input.ScanCode] = struct{}{}
		case "keyUp":
			delete(pressedKeys, input.ScanCode)
		case "mouseDown":
			lastX, lastY = input.X, input.Y
			pressedButtons[input.Button] = struct{}{}
		case "mouseUp":
			lastX, lastY = input.X, input.Y
			delete(pressedButtons, input.Button)
		case "mouseMove":
			lastX, lastY = input.X, input.Y
		}
	}
	close(done)
	<-writerDone
}

// desktopStatusMessage 统一透传普通更新及终止连接时的结构化会话状态。
func desktopStatusMessage(status ManagedSessionStatus) gin.H {
	retryable := status.Retryable
	if (status.State == SessionStarting || status.State == SessionConnected || status.State == SessionReconnecting) && !status.CircuitOpen {
		retryable = true
	}
	message := gin.H{
		"type": "status", "state": status.State, "error": status.LastError,
		"failureClass": status.FailureClass, "retryable": retryable,
		"actionRequired": status.ActionRequired,
		"circuitOpen":    status.CircuitOpen, "reconnectAttempts": status.ReconnectAttempts,
	}
	if status.DisconnectedSessionID > 0 {
		message["disconnectedSessionId"] = status.DisconnectedSessionID
	}
	return message
}

func encodeDesktopFrame(frame DesktopFrame) []byte {
	payload := make([]byte, 16+len(frame.JPEG))
	copy(payload[:4], "ARF1")
	binary.LittleEndian.PutUint16(payload[4:6], uint16(frame.X))
	binary.LittleEndian.PutUint16(payload[6:8], uint16(frame.Y))
	binary.LittleEndian.PutUint16(payload[8:10], uint16(frame.Width))
	binary.LittleEndian.PutUint16(payload[10:12], uint16(frame.Height))
	binary.LittleEndian.PutUint32(payload[12:16], frame.Sequence)
	copy(payload[16:], frame.JPEG)
	return payload
}
