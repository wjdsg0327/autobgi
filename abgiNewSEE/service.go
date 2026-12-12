package abgiNewSEE

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/autoLog"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type AbgiClient struct {
	Conn    *websocket.Conn
	URL     string
	Headers http.Header
	mu      sync.Mutex
}

var Client *AbgiClient

func Connect(url string) (err error) {
	//捕获异常
	defer func() {
		if err := recover(); err != nil {
			err = fmt.Errorf("捕获异常:%v", err)
			fmt.Println(err)
			return
		}
	}()

	//如果已经在线，就不能请求
	if Client != nil {
		autoLog.Sugar.Error("已经在线，请勿重复上线")
		return fmt.Errorf("已经在线，请勿重复上线")
	}
	dialer := websocket.DefaultDialer
	conn, _, err := dialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("连接失败")
	}

	Client = &AbgiClient{
		Conn:    conn,
		URL:     url,
		Headers: nil,
	}

	//// 启动接收消息
	go Client.listen()
	return nil
}

type ReceiveMessage struct {
	Event       string                 `json:"event"`
	ReceiveData map[string]interface{} `json:"data"`
}

func (c *AbgiClient) listen() {
	for {
		_, msg, err := c.Conn.ReadMessage()
		if err != nil {
			autoLog.Sugar.Error("接收消息失败:%v", err)
			// 关闭连接
			c.Conn.Close()
			Client = nil
			return
		}
		var receive ReceiveMessage
		err = json.Unmarshal(msg, &receive)
		if err != nil {
			autoLog.Sugar.Error("解析消息失败:%v", err)
			continue
		}
		if receive.Event == "abgi/message" {
			response := AbgiBot.BotCommand(receive.ReceiveData["content"].(string))

			autoLog.Sugar.Info("收到消息:%v", string(msg))
			autoLog.Sugar.Infof("回复消息:%v", response)
			c.Send(response)

		}

	}
}

type SendMessage struct {
	Event string `json:"event"`
	Data  Data   `json:"data"`
}
type Data struct {
	Content string `json:"content"`
}

// 发送消息
func (c *AbgiClient) Send(msg string) error {
	if Client == nil {
		return fmt.Errorf("WebSocket 未连接")
	}
	Client.mu.Lock()
	defer Client.mu.Unlock()
	var send SendMessage
	send.Event = "abgi/send"
	send.Data.Content = msg

	//转换为json字符串
	sendJson, err := json.Marshal(send)
	if err != nil {
		return fmt.Errorf("转换为json字符串失败:%v", err)
	}

	return Client.Conn.WriteMessage(websocket.TextMessage, sendJson)
}

// StoredReport 历史周报
type StoredReport struct {
	ID           string `json:"id"`
	RepositoryID string `json:"repository_id"`
	TriggerType  string `json:"trigger_type"`
	CommitCount  int    `json:"commit_count"`
	Language     string `json:"language"`
	// 如果不使用 datatypes.JSON，可以改为 string
	ReportJSON map[string]interface{} `json:"report_json"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}
