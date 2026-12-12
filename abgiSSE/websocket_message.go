package abgiSSE

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type appWebSocketClient struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

var HeartbeatTickerFactory = func() *time.Ticker {
	return time.NewTicker(5 * time.Second)
}

var websocketUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

var (
	appWebSocketClients   = make(map[*websocket.Conn]*appWebSocketClient)
	appWebSocketClientsMu sync.RWMutex
	heartbeatStartOnce    sync.Once
)

func UpgradeWebSocket(c *gin.Context) (*websocket.Conn, error) {
	return websocketUpgrader.Upgrade(c.Writer, c.Request, nil)
}

func registerAppWebSocketClient(conn *websocket.Conn) {
	appWebSocketClientsMu.Lock()
	appWebSocketClients[conn] = &appWebSocketClient{conn: conn}
	appWebSocketClientsMu.Unlock()
}

func unregisterAppWebSocketClient(conn *websocket.Conn) {
	appWebSocketClientsMu.Lock()
	delete(appWebSocketClients, conn)
	appWebSocketClientsMu.Unlock()
}

func snapshotAppWebSocketClients() []*appWebSocketClient {
	appWebSocketClientsMu.RLock()
	defer appWebSocketClientsMu.RUnlock()

	clients := make([]*appWebSocketClient, 0, len(appWebSocketClients))
	for _, client := range appWebSocketClients {
		clients = append(clients, client)
	}
	return clients
}

func writeTextMessage(client *appWebSocketClient, message string) error {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.conn.WriteMessage(websocket.TextMessage, []byte(message))
}

func SendAppWebSocketMessage(message string) error {
	clients := snapshotAppWebSocketClients()
	if len(clients) == 0 {
		return fmt.Errorf("app websocket 未连接")
	}

	var lastErr error
	for _, client := range clients {
		if err := writeTextMessage(client, message); err != nil {
			lastErr = err
			unregisterAppWebSocketClient(client.conn)
			_ = client.conn.Close()
		}
	}

	if lastErr != nil {
		return lastErr
	}
	return nil
}

func SendHeartbeatMessage() error {
	return SendAppWebSocketMessage("heartbeat")
}

func startHeartbeatBroadcaster() {
	heartbeatStartOnce.Do(func() {
		go func() {
			ticker := HeartbeatTickerFactory()
			defer ticker.Stop()

			for range ticker.C {
				_ = SendHeartbeatMessage()
			}
		}()
	})
}

func ServeHeartbeatWebSocket(c *gin.Context) {
	conn, err := UpgradeWebSocket(c)
	if err != nil {
		return
	}

	registerAppWebSocketClient(conn)
	startHeartbeatBroadcaster()

	defer func() {
		unregisterAppWebSocketClient(conn)
		_ = conn.Close()
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}
