package abgiSSE

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/tools"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type AbgiClient struct {
	Conn    *websocket.Conn
	URL     string
	Headers http.Header
	// 写锁只保护 WebSocket 写入；读取始终由 listen 协程独占。
	mu        sync.Mutex
	closeOnce sync.Once
	done      chan struct{}
	// 兜底状态统一由 abgiClientMu 保护，避免计时到期和发车消息同时启动任务。
	fallbackTimer      *time.Timer
	fallbackGeneration uint64
	fallbackCancel     context.CancelFunc
	fallbackChecking   bool
	dispatched         bool
}

type Information struct {
	Status string
	Msg    string
	AA     []aa
	Img    Img
}

type Img struct {
	Base64Str string `json:"base64Str"`
	Path      string `json:"path"` //保存路径
}

type aa struct {
	ID       int64
	UID      string
	Name     string
	AbgiType string `json:"abgiType"`
}

var abgiClient *AbgiClient
var abgiClientMu sync.RWMutex
var connectionEpoch uint64

// 是否是调试模式
var RunDebug bool

var RunCount = 0

var ABgiSeeStatus = "未知"
var statusMu sync.RWMutex

// GetRunDebug 返回当前联机调试标志的并发安全快照。
func GetRunDebug() bool {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return RunDebug
}

// setRunDebug 更新联机调试标志，与连接状态使用同一生命周期锁保护。
func setRunDebug(value bool) {
	statusMu.Lock()
	RunDebug = value
	statusMu.Unlock()
}

// setStatus 统一保护联机状态，避免 HTTP 请求和监听协程同时改写字符串。
func setStatus(status string) {
	statusMu.Lock()
	ABgiSeeStatus = status
	statusMu.Unlock()
}

// SetStatus 提供给日志和 HTTP 层写入联机状态的并发安全入口。
func SetStatus(status string) {
	setStatus(status)
}

// GetStatus 返回当前联机状态的并发安全快照。
func GetStatus() string {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return ABgiSeeStatus
}

// GetRunCount 返回当前联机次数的并发安全快照。
func GetRunCount() int {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return RunCount
}

// ResetRunCount 在定时任务或 HTTP 操作中原子清零联机次数。
func ResetRunCount() {
	statusMu.Lock()
	RunCount = 0
	statusMu.Unlock()
}

// currentClient 读取当前连接，连接生命周期由 abgiClientMu 管理。
func currentClient() *AbgiClient {
	abgiClientMu.RLock()
	defer abgiClientMu.RUnlock()
	return abgiClient
}

// detachClient 只允许当前连接摘除自身，避免旧监听协程清空新连接。
func detachClient(client *AbgiClient, status string) bool {
	abgiClientMu.Lock()
	if abgiClient != client {
		abgiClientMu.Unlock()
		return false
	}
	abgiClient = nil
	// 连接断开立即取消定时和请求，旧会话不会在重连后触发脚本。
	cancelOnlineFallbackLocked(client)
	if status != "" {
		setStatus(status)
	}
	abgiClientMu.Unlock()
	return true
}

// close 使关闭操作幂等，并确保关闭后监听协程不会再次启动重连。
func (c *AbgiClient) close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		if c.done != nil {
			close(c.done)
		}
		if c.Conn != nil {
			// 关闭帧设置截止时间，避免发送阻塞导致空房脚本一直无法启动。
			_ = c.Conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "bye"), time.Now().Add(time.Second))
			_ = c.Conn.Close()
		}
	})
}

// Connect 连接 WebSocket 服务器
func Connect(url string, runDebug bool, headers http.Header) (err error) {

	//捕获异常
	defer func() {
		// 使用命名返回值传出 panic，避免 defer 内的短变量声明吞掉连接错误。
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("捕获异常:%v", recovered)
		}
	}()

	go func() {
		IsNewestVersion()
	}()

	// 先读取当前代数；拨号过程允许在锁外执行，但安装前必须再次校验代数。
	abgiClientMu.RLock()
	if abgiClient != nil {
		abgiClientMu.RUnlock()
		autoLog.Sugar.Error("已经在线，请勿重复上线")
		return fmt.Errorf("已经在线，请勿重复上线")
	}
	epoch := connectionEpoch
	abgiClientMu.RUnlock()

	dialer := websocket.DefaultDialer
	conn, response, err := dialer.Dial(url, headers)
	if err != nil {
		// 读取握手失败响应中的中文原因，方便前端显示服务器拒绝原因。
		reason := "连接失败"
		if response != nil && response.Body != nil {
			body, readErr := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if readErr == nil {
				reason = extractRemoteErrorMessage(body, reason)
			}
		}
		// 保存最近一次拒绝原因，状态接口会把它展示给前端。
		setStatus("拒绝：" + reason)
		return fmt.Errorf("%s", reason)
	}

	client := &AbgiClient{
		Conn:    conn,
		URL:     url,
		Headers: headers,
		done:    make(chan struct{}),
	}
	// 拨号在锁外执行，安装连接时再次检查，防止并发上线产生两个监听协程。
	fallbackConfigSaveMu.Lock()
	abgiClientMu.Lock()
	if abgiClient != nil {
		abgiClientMu.Unlock()
		fallbackConfigSaveMu.Unlock()
		client.close()
		return fmt.Errorf("已经在线，请勿重复上线")
	}
	if epoch != connectionEpoch {
		abgiClientMu.Unlock()
		fallbackConfigSaveMu.Unlock()
		client.close()
		return fmt.Errorf("连接已取消")
	}
	abgiClient = client
	connectionEpoch++
	// 所有上线入口复用同一检测周期，读取配置和安装连接与配置保存互斥。
	scheduleOnlineFallbackLocked(client, config.Cfg.OnlineFallback)
	// 先标记连接已建立，再启动监听，避免服务器立即拒绝时状态被旧逻辑覆盖。
	setStatus("在线")
	setRunDebug(runDebug)
	abgiClientMu.Unlock()
	fallbackConfigSaveMu.Unlock()

	//// 启动接收消息
	go client.listen()
	return nil
}

func CheckNetwork() bool {
	_, err := net.LookupHost("www.baidu.com")
	return err == nil
}

func (c *AbgiClient) listen() {
	for {
		_, msg, err := c.Conn.ReadMessage()
		if err != nil {
			// 主动关闭时 done 已关闭，保留调用方设置的“手动下线”状态。
			select {
			case <-c.done:
				return
			default:
			}
			// Gorilla 会把关闭帧转换成 CloseError，其中 Text 是服务器给出的拒绝或下线原因。
			reason := "连接断开"
			var closeErr *websocket.CloseError
			if errors.As(err, &closeErr) && strings.TrimSpace(closeErr.Text) != "" {
				reason = strings.TrimSpace(closeErr.Text)
			}
			autoLog.Sugar.Errorf("连接断开：%s", reason)
			// 更新本地状态，让在线页面能够看到服务器返回的明确原因。
			detached := detachClient(c, "离线："+reason)
			// 只关闭底层连接；done 要留给重连循环使用，主动 Close 才会关闭 done。
			_ = c.Conn.Close()
			if !detached {
				return
			}
			//判断是否是因为断网导致重连
			if !CheckNetwork() {
				decrypt, err := tools.Decrypt(config.Cfg.Account.SecretKey)
				if err != nil {
					autoLog.Sugar.Infof("密钥错误")
					return
				}
				runDebug := false
				abgiType := "noDebug"
				//查询今天狗粮批发是什么线路
				dogFoodLine := dogFood.DogFoodIsAOrB()
				//读取联机文件
				num := ReadFile("dogFoodNum.txt")

				if dogFoodLine == "" {
					autoLog.Sugar.Errorf("查询今天狗粮批发线路失败")
					runDebug = true
					abgiType = "debug"
				} else if dogFoodLine == "B" {
					runDebug = true
					abgiType = "debug"
				} else if num >= 100 {
					autoLog.Sugar.Infof("今天狗粮已经跑完，无需再跑")
					runDebug = true
					abgiType = "debug"
				}

				for i := range 5 {
					// 主动下线会关闭 done，重连循环必须立即退出。
					select {
					case <-c.done:
						return
					default:
					}
					autoLog.Sugar.Errorf("网络断开，导致下线，开始重连,第%d次", i)
					Notice.SentText(fmt.Sprintf("网络断开，导致下线，开始重连,第%d次", i), config.Cfg.Notice.Type)
					// 用可取消定时器代替 Sleep，确保关闭请求不会被阻塞一分钟。
					timer := time.NewTimer(time.Minute)
					select {
					case <-timer.C:
					case <-c.done:
						if !timer.Stop() {
							select {
							case <-timer.C:
							default:
							}
						}
						return
					}
					// 连接前再次确认旧会话没有被主动关闭。
					select {
					case <-c.done:
						return
					default:
					}
					//重新连接
					err := Connect(fmt.Sprintf("ws://%s/api/abgiWs/%s/%s/%s", decrypt, abgiType, config.Cfg.Account.Uid, config.Cfg.Account.Name), runDebug, nil)
					if err != nil {
						if err.Error() == "已经在线，请勿重复上线" {
							autoLog.Sugar.Infof("已经在线，请勿重复上线")
							break
						} else {
							autoLog.Sugar.Errorf("重连失败:%v", err)
						}

					} else {
						autoLog.Sugar.Infof("重新连接成功")
						c.close()
						break
					}
				}

			} else {
				autoLog.Sugar.Infof("当前网络正常，自然下线")
			}
			// 无论是否重连，旧连接生命周期都在此结束。
			c.close()
			return
		}
		var info Information
		err = json.Unmarshal(msg, &info)
		if err != nil {
			log.Println()
			autoLog.Sugar.Infof("未知消息:%s", msg)
			continue
		}

		// 一收到有效发车指令便原子取消计时，处理图片和启动配置组的耗时不计入等待。
		if info.Status == "1" || info.Status == "4" {
			if !markOnlineDispatched(c) {
				return
			}
		}
		if info.Status == "1" {
			//联机狗粮
			autoLog.Sugar.Infof("联机启动")
			artifactsGroupPurchasing(info, true)
			setStatus("联机中")
			//启动配置组
			err2 := startGroups([]string{config.Cfg.Account.GouLangGroupName})
			if err2 != nil {
				// 传播启动配置组的真实错误，不能记录已经成功读取消息时的旧 err。
				autoLog.Sugar.Errorf("启动配置组失败: %v", err2)
				return
			}

		} else if info.Status == "3" {

			//autoLog.Sugar.Infof("联机准备")
			//artifactsGroupPurchasing(info, true)
			//ABgiSeeStatus = "联机中"
			////启动配置组
			//err2 := startGroups([]string{config.Cfg.Account.GouLangGroupName})
			//if err2 != nil {
			//	autoLog.Sugar.Errorf("启动配置组失败: %v", err)
			//	return
			//}
			////处理图片消息
			//HandleImg(info)

		} else if info.Status == "4" {
			//联机启动-全部调试调试
			autoLog.Sugar.Infof("联机启动-非备用组4个调试")
			artifactsGroupPurchasing(info, false)
			setStatus("联机中")
			//启动配置组
			err2 := startGroups([]string{config.Cfg.Account.GouLangGroupName})
			if err2 != nil {
				// 传播启动配置组的真实错误，不能记录已经成功读取消息时的旧 err。
				autoLog.Sugar.Errorf("启动配置组失败: %v", err2)
				return
			}

		} else {
			autoLog.Sugar.Infof("收到消息:%s", info.Msg)
		}

	}
}

// StartGroups 启动配置组
func startGroups(names []string) error {
	release, permitErr := maintenance.Acquire()
	if permitErr != nil {
		return permitErr
	}
	defer release()

	control.CloseSoftware()
	if config.Cfg.Control.IsCloseYuanShen {
		control.CloseYuanShen()
	}
	//暂停500毫秒
	time.Sleep(500 * time.Millisecond)

	betterGIPath := filepath.Join(config.Cfg.BetterGIAddress, "BetterGI.exe")

	// 检查文件是否存在
	if _, err := os.Stat(betterGIPath); err != nil {
		autoLog.Sugar.Errorf("BetterGI.exe 不存在: %v", err)
		return err
	}

	args := append([]string{"--startGroups"}, names...) // 每个组名单独参数

	maxRetries := 3
	var err error

	for i := 0; i < maxRetries; i++ {
		cmd := exec.Command(betterGIPath, args...)
		cmd.Dir = config.Cfg.BetterGIAddress // 设置工作目录，确保能读取到配置文件
		cmd.Stdout = nil
		cmd.Stderr = nil

		err = cmd.Start()
		if err != nil {
			autoLog.Sugar.Errorf("启动命令执行失败 (第 %d 次尝试): %v", i+1, err)
		} else {
			autoLog.Sugar.Infof("启动命令已下发，等待 20 秒检查进程状态 (第 %d 次尝试)...", i+1)
		}

		// 等待20秒检查进程
		time.Sleep(20 * time.Second)

		if control.CheckProcessRunning("BetterGI.exe") {
			autoLog.Sugar.Infof("检测到 BetterGI 进程运行正常，启动成功: %v", names)
			return nil
		}

		autoLog.Sugar.Warnf("未检测到 BetterGI 进程 (第 %d 次尝试)，将重试...", i+1)
	}

	return fmt.Errorf("启动配置组失败，已重试 %d 次: %w", maxRetries, err)
}

// Send 发送消息
func Send(message string) error {
	client := currentClient()
	if client == nil {
		return fmt.Errorf("WebSocket 未连接")
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	select {
	case <-client.done:
		return fmt.Errorf("WebSocket 已关闭")
	default:
	}
	return client.Conn.WriteMessage(websocket.TextMessage, []byte(message))
}

// Status 返回当前连接状态
func Status() {
	if currentClient() == nil {
		setStatus("离线")
	} else {
		setStatus("在线")
	}
}

type OnlineUser struct {
	GroupName   string    `json:"group_name"`
	GroupID     uint      `json:"group_id"`
	Count       int64     `json:"count"`
	Description string    `json:"description"`
	IsHomeowner bool      `json:"is_homeowner"`
	Members     []Members `json:"members"`
}

// RoomLogProxyRequest 是用户查询日志时发送给联机服务器的请求结构。
type RoomLogProxyRequest struct {
	Uid       string `json:"uid"`
	GroupName string `json:"group_name"`
}

// extractRemoteErrorMessage 从联机服务器响应中提取可读错误原因。
func extractRemoteErrorMessage(body []byte, fallback string) string {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err == nil {
		for _, key := range []string{"message", "error", "msg"} {
			if value, ok := payload[key].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	if text := strings.TrimSpace(string(body)); text != "" {
		return text
	}
	return fallback
}

// HomeownerRoomLogs 代理用户查询当日房间日志请求，并隐藏远端密钥和地址。
func HomeownerRoomLogs(c *gin.Context) {
	groupName := strings.TrimSpace(c.Query("group_name"))
	if groupName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "房间名不能为空"})
		return
	}

	// 使用本地配置的真实 UID 加密后再发送，浏览器不会接触 UID 加密密钥。
	encryptedUID, err := tools.Encrypt(config.Cfg.Account.Uid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加密用户信息失败"})
		return
	}
	// 解密联机服务器地址，和现有上线、房间管理代理保持一致。
	remoteAddress, err := tools.Decrypt(config.Cfg.Account.SecretKey)
	if err != nil || strings.TrimSpace(remoteAddress) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密钥错误"})
		return
	}

	// 序列化请求体并直接保留远端 HTTP 状态，确保权限错误不会被包装成成功响应。
	body, err := json.Marshal(RoomLogProxyRequest{Uid: encryptedUID, GroupName: groupName})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成日志请求失败"})
		return
	}
	requestURL := fmt.Sprintf("http://%s/api/HomeownerRoomLogs", remoteAddress)
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, requestURL, bytes.NewReader(body))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "创建日志请求失败"})
		return
	}
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		autoLog.Sugar.Errorf("查询房间日志失败: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "联机服务器不可用"})
		return
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "读取房间日志失败"})
		return
	}

	// 优先返回联机服务器的 JSON；非 JSON 响应则保留为统一错误结构。
	var payload interface{}
	if err := json.Unmarshal(responseBody, &payload); err != nil {
		if response.StatusCode >= http.StatusBadRequest {
			c.JSON(response.StatusCode, gin.H{"error": extractRemoteErrorMessage(responseBody, "查询房间日志失败")})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "房间日志响应格式错误"})
		return
	}
	c.JSON(response.StatusCode, payload)
}

type Members struct {
	Name        string `json:"name"`
	IsSimulated bool   `json:"is_simulated"`
	AbgiType    string `json:"abgi_type"`
}

// 获取在线人数
func GroupsStatusHandler() interface{} {
	decrypt, err2 := tools.Decrypt(config.Cfg.Account.SecretKey)
	if err2 != nil {
		return 0
	}
	resp, err := http.Get(fmt.Sprintf("http://%s/api/GroupsStatusHandler?uid="+config.Cfg.Account.Uid, decrypt))
	if err != nil {
		autoLog.Sugar.Error("获取在线用户失败:")
		return 0
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		autoLog.Sugar.Error("读取响应失败:", err)
		return 0
	}
	var mapData []OnlineUser
	err = json.Unmarshal(body, &mapData)
	if err != nil {
		autoLog.Sugar.Error("解析JSON失败:", err)
		return 0
	}
	return mapData
}

// 房主修改房间信息
func HomeownerUpdateGroup(context *gin.Context) {
	type UpdateGroup struct {
		Uid         string `json:"uid"`
		GroupName   string `json:"group_name"`
		Description string `json:"description"`
		IsActive    bool   `gorm:"default:true" json:"is_active"`
		IsOpen      bool   `gorm:"default:false" json:"is_open"`
	}

	var updateGroup UpdateGroup
	if err := context.ShouldBindJSON(&updateGroup); err != nil {
		autoLog.Sugar.Errorf("绑定JSON失败: %v", err)
		context.JSON(http.StatusOK, gin.H{"error": "数据错误"})
		return
	}
	fmt.Println(updateGroup)
	decrypt, _ := tools.Decrypt(config.Cfg.Account.SecretKey)

	encrypt, _ := tools.Encrypt(config.Cfg.Account.Uid)
	updateGroup.Uid = encrypt

	res := make(map[string]interface{})
	_, _, err := tools.PostHttp(fmt.Sprintf("http://%s/api/HomeownerUpdateGroup", decrypt), updateGroup, &res)
	if err != nil {
		autoLog.Sugar.Errorf("更新房间失败: %v", err)
		context.JSON(http.StatusOK, gin.H{"message": "更新配房间失败"})
		return
	}

	if res["code"] != "500" {
		autoLog.Sugar.Errorf("更新房间失败: %v", res["message"].(string))
		context.JSON(http.StatusOK, gin.H{"message": res["message"].(string)})
		return
	}

	autoLog.Sugar.Infof("更新配房间成功: %v", res["message"].(string))
	context.JSON(http.StatusOK, gin.H{"message": res["message"].(string)})

}

// 房主查询房间信息
func HomeownerQueryGroup(context *gin.Context) {
	type QueryGroup struct {
		Uid       string `json:"uid"`
		GroupName string `json:"group_name"`
	}
	var queryGroup QueryGroup
	if err := context.ShouldBindJSON(&queryGroup); err != nil {
		autoLog.Sugar.Errorf("绑定查询参数失败: %v", err)
		context.JSON(http.StatusOK, gin.H{"error": "数据错误"})
		return
	}

	uid, err := tools.Encrypt(config.Cfg.Account.Uid)
	if err != nil {
		autoLog.Sugar.Errorf("解密失败: %v", err)
		context.JSON(http.StatusOK, gin.H{"error": "数据错误"})
		return
	}
	queryGroup.Uid = uid
	res := make(map[string]interface{})
	decrypt, _ := tools.Decrypt(config.Cfg.Account.SecretKey)
	_, _, err = tools.PostHttp(fmt.Sprintf("http://%s/api/HomeownerQueryGroup", decrypt), queryGroup, &res)
	if err != nil {
		autoLog.Sugar.Errorf("查询房间失败: %v", err)
		context.JSON(http.StatusOK, gin.H{"message": "查询配房间失败"})
		return
	}
	if res["code"] != "200" {
		autoLog.Sugar.Errorf("查询房间失败: %v", res["error"].(string))
		context.JSON(http.StatusOK, gin.H{"message": res["error"].(string)})
		return
	}

	info := make(map[string]interface{})
	// 直接使用，不需要再 Unmarshal
	if data, ok := res["message"].(map[string]interface{}); ok {
		info["description"] = data["description"]
		info["group_name"] = data["group_name"]
		info["is_active"] = data["is_active"]
		info["is_open"] = data["is_open"]

	}

	autoLog.Sugar.Infof("查询配房间成功: %v", info)
	context.JSON(http.StatusOK, gin.H{"message": info})
}

// 新建房间
func HomeownerCreateGroup(c *gin.Context) {
	type CreateGroupRequest struct {
		Uid         string `json:"uid"`
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	var req CreateGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uid, err := tools.Encrypt(config.Cfg.Account.Uid)
	if err != nil {
		autoLog.Sugar.Errorf("解密失败: %v", err)
		c.JSON(http.StatusOK, gin.H{"error": "数据错误"})
		return
	}
	req.Uid = uid
	decrypt, _ := tools.Decrypt(config.Cfg.Account.SecretKey)
	res := make(map[string]interface{})
	_, _, err = tools.PostHttp(fmt.Sprintf("http://%s/api/HomeownerCreateGroup", decrypt), req, &res)
	if err != nil {
		autoLog.Sugar.Errorf("创建房间失败: %v", err)
		c.JSON(http.StatusOK, gin.H{"message": "创建配房间失败"})
		return
	}
	if res["code"] != "200" {
		autoLog.Sugar.Errorf("创建房间失败: %v", res["error"].(string))
		c.JSON(http.StatusOK, gin.H{"message": res["error"].(string)})
		return
	}
	autoLog.Sugar.Infof("创建配房间成功: %v", res["message"].(string))
	c.JSON(http.StatusOK, gin.H{"message": res["message"].(string)})
}

// Close 关闭连接
func Close() {
	// 递增连接代数，使拨号中的 Connect 在安装新连接前失效。
	abgiClientMu.Lock()
	client := abgiClient
	abgiClient = nil
	// 手动下线同步取消定时与查询，包括正在等待应用的过期结果。
	cancelOnlineFallbackLocked(client)
	connectionEpoch++
	if client != nil {
		setStatus("手动下线")
	}
	abgiClientMu.Unlock()
	if client == nil {
		return
	}
	// 先摘除全局引用，再关闭底层连接，阻止新的发送者继续获取该连接。
	client.close()
}
