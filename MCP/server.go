package MCP

import (
	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"math/rand"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// MCP JSON-RPC structures
type JsonRpcRequest struct {
	Jsonrpc string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	ID      interface{}     `json:"id,omitempty"`
}

type JsonRpcResponse struct {
	Jsonrpc string        `json:"jsonrpc"`
	Result  interface{}   `json:"result,omitempty"`
	Error   *JsonRpcError `json:"error,omitempty"`
	ID      interface{}   `json:"id,omitempty"`
}

type JsonRpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type McpTool struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	InputSchema interface{} `json:"inputSchema,omitempty"`
}

type ListToolsResult struct {
	Tools []McpTool `json:"tools"`
}

type CallToolParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

type CallToolResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Session management
type Session struct {
	ID       string
	SendChan chan []byte
	// requestMu 让同一会话内的工具调用串行执行；不同会话仍可并行。
	requestMu sync.Mutex
	// requestSlots 限制等待串行执行的请求数量，避免客户端无限制造阻塞 goroutine。
	requestSlots chan struct{}
	// sendMu 保护发送队列和 done 状态，关闭后不会再向已结束会话写入。
	sendMu    sync.Mutex
	closeOnce sync.Once
	done      chan struct{}
}

var sessions = make(map[string]*Session)
var sessionsMutex sync.RWMutex
var errSessionClosed = errors.New("MCP session is closed")

// Close 以幂等方式结束会话，发送通道不再被关闭，避免并发发送触发 panic。
func (s *Session) Close() {
	if s == nil || s.done == nil {
		return
	}
	s.closeOnce.Do(func() {
		// 与发送共用同一把锁，关闭完成后不会再有发送者通过状态检查。
		s.sendMu.Lock()
		close(s.done)
		s.sendMu.Unlock()
	})
}

// IsClosed 返回会话是否已经结束。
func (s *Session) IsClosed() bool {
	if s == nil {
		return true
	}
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// runRequest 串行化单个会话的请求，避免多个工具同时操作 BetterGI 状态。
func (s *Session) runRequest(fn func()) {
	s.requestMu.Lock()
	defer s.requestMu.Unlock()
	if s.IsClosed() {
		return
	}
	fn()
}

func StartMCPServer(router *gin.Engine) {
	InitTaskCron()
	mcpGroup := router.Group("/mcp")
	{
		mcpGroup.GET("/sse", handleSSE)

		mcpGroup.POST("/sse", handleSSE)

		// 支持路径参数 :sessionId
		mcpGroup.POST("/messages", handleMessages)
	}
}

func generateID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "fallback-id"
	}
	return hex.EncodeToString(bytes)
}

func handleSSE(c *gin.Context) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("Access-Control-Allow-Origin", "*")

	sessionID := generateID()
	session := &Session{
		ID:           sessionID,
		SendChan:     make(chan []byte, 10),
		done:         make(chan struct{}),
		requestSlots: make(chan struct{}, 8),
	}

	sessionsMutex.Lock()
	sessions[sessionID] = session
	sessionsMutex.Unlock()

	defer func() {
		sessionsMutex.Lock()
		delete(sessions, sessionID)
		sessionsMutex.Unlock()
		// 只关闭 done，不关闭 SendChan，避免发送协程与清理协程竞态 panic。
		session.Close()
	}()

	// Send endpoint event
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	absoluteURL := fmt.Sprintf("%s://%s/mcp/messages?sessionId=%s", scheme, host, sessionID)

	endpointEvent := fmt.Sprintf("event: endpoint\ndata: %s\n\n", absoluteURL)
	c.Writer.Write([]byte(endpointEvent))
	c.Writer.Flush()

	c.Stream(func(w io.Writer) bool {
		select {
		case msg, ok := <-session.SendChan:
			if !ok {
				return false
			}
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", msg)
			return true
		case <-session.done:
			return false
		case <-c.Request.Context().Done():
			return false
		}
	})
}

func handleMessages(c *gin.Context) {

	if !isAuthorizedMCPRequest(c) {
		c.JSON(401, gin.H{"code": 401, "error": "未授权"})
		return
	}

	sessionID := c.Query("sessionId")
	if sessionID == "" {
		c.JSON(400, gin.H{"error": "Missing sessionId"})
		return
	}

	sessionsMutex.Lock()
	session, exists := sessions[sessionID]
	sessionsMutex.Unlock()

	if !exists {
		c.JSON(404, gin.H{"error": "Session not found"})
		return
	}
	if session.IsClosed() {
		c.JSON(http.StatusGone, gin.H{"error": "Session closed"})
		return
	}

	var req JsonRpcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "Invalid JSON-RPC request"})
		return
	}

	// 每个 session 最多保留 8 个串行请求，队列满时立即返回，避免无限堆积 goroutine。
	select {
	case session.requestSlots <- struct{}{}:
	case <-session.done:
		c.JSON(http.StatusGone, gin.H{"error": "Session closed"})
		return
	default:
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests for session"})
		return
	}

	// 同一会话串行处理工具请求；不同会话仍由各自 goroutine 并发执行。
	go session.runRequest(func() {
		defer func() { <-session.requestSlots }()
		processRequest(session, req)
	})

	c.Status(http.StatusAccepted)
}

func isAuthorizedMCPRequest(c *gin.Context) bool {
	configuredAPIKey := strings.TrimSpace(auth.User.Auth.APIKey)
	if configuredAPIKey == "" {
		return false
	}

	for _, headerName := range []string{"apiKey", "x-api-key", "X-Api-Key"} {
		if strings.TrimSpace(c.GetHeader(headerName)) == configuredAPIKey {
			return true
		}
	}

	authorization := strings.TrimSpace(c.GetHeader("Authorization"))
	if authorization == configuredAPIKey {
		return true
	}
	if strings.HasPrefix(strings.ToLower(authorization), "bearer ") && strings.TrimSpace(authorization[len("bearer "):]) == configuredAPIKey {
		return true
	}

	return false
}

func invalidParams(message string) *JsonRpcError {
	return &JsonRpcError{Code: -32602, Message: message}
}

func getStringArg(args map[string]interface{}, name string, required bool) (string, *JsonRpcError) {
	value, ok := args[name]
	if !ok {
		if required {
			return "", invalidParams("Missing required argument: " + name)
		}
		return "", nil
	}
	text, ok := value.(string)
	if !ok {
		return "", invalidParams("Argument must be a string: " + name)
	}
	text = strings.TrimSpace(text)
	if required && text == "" {
		return "", invalidParams("Missing required argument: " + name)
	}
	return text, nil
}

func getNonNegativeIntArg(args map[string]interface{}, name string) (int, *JsonRpcError) {
	value, ok := args[name]
	if !ok {
		return 0, nil
	}
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) {
		return 0, invalidParams("Argument must be an integer: " + name)
	}
	if number < 0 {
		return 0, invalidParams("Argument must be non-negative: " + name)
	}
	return int(number), nil
}

func processRequest(session *Session, req JsonRpcRequest) {
	var response JsonRpcResponse
	response.Jsonrpc = "2.0"
	response.ID = req.ID

	switch req.Method {
	case "initialize":
		response.Result = map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]interface{}{
				"tools": map[string]interface{}{},
			},
			"serverInfo": map[string]string{
				"name":    "abgi-info-mcp",
				"version": "1.0.0",
			},
		}
	case "notifications/initialized":
		return
	case "tools/list":
		response.Result = ListToolsResult{
			Tools: []McpTool{
				{
					Name:        "findBgiIndex",
					Description: "查询bgi当前进度",
					InputSchema: map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{},
					},
				},
				{
					Name:        "RunCronTask",
					Description: "立即执行或安排一次性定时任务。支持任务：" + strings.Join(TaskMcpKeys(), "、") + "。若需立即执行，请将 delayInSeconds 设为 0。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"taskName": map[string]interface{}{
								"type":        "string",
								"enum":        TaskMcpKeys(),
								"description": "任务名称",
							},
							"params": map[string]interface{}{
								"type":        "string",
								"description": "任务附加参数（可选）",
							},
							"delayInSeconds": map[string]interface{}{
								"type":        "integer",
								"description": "延迟执行的秒数。0表示立即执行。",
							},
						},
						"required": []string{"taskName"},
					},
				},
				{
					Name:        "continueOneDragon",
					Description: "从 BetterGI 原生 NextTaskId 书签继续一条龙；配置名留空时使用 BetterGI 当前选中的一条龙。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"configName": map[string]interface{}{
								"type":        "string",
								"description": "一条龙配置名（可选）",
							},
						},
					},
				},
				{
					Name:        "startObsRecording",
					Description: "开始 OBS 录屏。",
					InputSchema: map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{},
					},
				},
				{
					Name:        "stopObsRecording",
					Description: "结束 OBS 录屏，可传入视频名称用于停止后重命名录屏文件。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"videoName": map[string]interface{}{
								"type":        "string",
								"description": "录屏文件名称，可选。",
							},
						},
					},
				},
				{
					Name:        "captureDesktopScreenshot",
					Description: "截取当前桌面并返回 JPEG 图片的 Base64 和 data URL。",
					InputSchema: map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{},
					},
				},
				{
					Name:        "queryCharacterBuild",
					Description: "当用户询问某个原神角色练度、面板、圣遗物评分时使用。会更新米游社角色面板并返回 Markdown 格式的角色练度信息。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"characterName": map[string]interface{}{
								"type":        "string",
								"description": "角色名称，例如：胡桃、雷电将军、芙宁娜。",
							},
							"uid": map[string]interface{}{
								"type":        "string",
								"description": "原神 UID，可选；不传时使用默认账号。",
							},
							"region": map[string]interface{}{
								"type":        "string",
								"description": "服务器区域，可选；不传时使用默认账号。",
							},
							"cookie": map[string]interface{}{
								"type":        "string",
								"description": "米游社 Cookie，可选；不传时使用本地配置。",
							},
						},
						"required": []string{"characterName"},
					},
				},
				{
					Name:        "queryBackpack",
					Description: "查询原神背包某一个材料的数量",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"materialName": map[string]interface{}{
								"type":        "string",
								"description": "材料名称",
							},
						},
						"required": []string{"materialName"},
					},
				},
				{
					Name:        "collectMaterialRoutes",
					Description: "按材料名称和目标数量，从远程脚本屋选择采集路线并加入采集管理。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"materialName": map[string]interface{}{
								"type":        "string",
								"description": "材料名称，例如：清水玉",
							},
							"quantity": map[string]interface{}{
								"type":        "integer",
								"minimum":     1,
								"description": "需要采集的数量，例如：10",
							},
						},
						"required": []string{"materialName", "quantity"},
					},
				},
				{
					Name:        "collectCookingRoutes",
					Description: "当用户说“我要做菜”“我要做某个料理”或要准备若干份料理时使用。根据料理名称和份数计算全部食材，并把可采集材料的路线加入采集管理；商店和加工食材会自动跳过。",
					InputSchema: map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"recipeName": map[string]interface{}{
								"type":        "string",
								"description": "原神料理名称，例如：甜甜花酿鸡",
							},
							"servings": map[string]interface{}{
								"type":        "integer",
								"minimum":     1,
								"maximum":     999,
								"default":     1,
								"description": "要制作的料理份数。用户未说明份数时传1。",
							},
						},
						"required": []string{"recipeName"},
					},
				},
			},
		}
	case "tools/call":
		var params CallToolParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			response.Error = &JsonRpcError{Code: -32602, Message: "Invalid params"}
			break
		}

		var result interface{}
		var err error

		switch params.Name {
		case "findBgiIndex":
			result, err = GetBgiIndex()
		case "continueOneDragon":
			configName, rpcErr := getStringArg(params.Arguments, "configName", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			result, err = ContinueOneDragonFromMarker(configName)
		case "startObsRecording":
			err = startObsRecording()
			result = "OBS 录屏已开始"
		case "stopObsRecording":
			videoName, rpcErr := getStringArg(params.Arguments, "videoName", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			videoPath, stopErr := stopObsRecording(videoName)
			err = stopErr
			result = map[string]string{
				"message":   "OBS 录屏已结束",
				"videoPath": videoPath,
			}
		case "captureDesktopScreenshot":
			result, err = captureDesktopScreenshot()
		case "queryCharacterBuild":
			characterName, rpcErr := getStringArg(params.Arguments, "characterName", true)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			uid, rpcErr := getStringArg(params.Arguments, "uid", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			region, rpcErr := getStringArg(params.Arguments, "region", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			cookie, rpcErr := getStringArg(params.Arguments, "cookie", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			autoLog.Sugar.Infof("MCP工具调用: name=queryCharacterBuild session=%s character=%s uid=%s region=%s", session.ID, characterName, uid, region)
			buildResult, buildErr := QueryCharacterBuild(characterName, uid, region, cookie)
			err = buildErr
			result = buildResult.Markdown
		case "RunCronTask":
			taskName, rpcErr := getStringArg(params.Arguments, "taskName", true)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			allTasks := TaskMcpKeys()
			if !slices.Contains(allTasks, taskName) {
				response.Error = &JsonRpcError{Code: -32602, Message: "没有这个任务，你的任务有：" + strings.Join(allTasks, "、")}
				break
			}
			param, rpcErr := getStringArg(params.Arguments, "params", false)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			delay, rpcErr := getNonNegativeIntArg(params.Arguments, "delayInSeconds")
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}

			mcp, err := AddTaskMcp(taskName, delay, param)
			if err != nil {
				response.Error = &JsonRpcError{Code: -32602, Message: err.Error()}
				break
			} else {
				result = mcp.Msg

			}
		case "queryBackpack":
			materialName, rpcErr := getStringArg(params.Arguments, "materialName", true)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			num, err := GetBackpackMaterialCount(materialName)
			if err != nil {
				response.Error = &JsonRpcError{Code: -32602, Message: err.Error()}
				break
			} else {
				result = num
			}
		case "collectMaterialRoutes":
			materialName, rpcErr := getStringArg(params.Arguments, "materialName", true)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			quantity, rpcErr := getNonNegativeIntArg(params.Arguments, "quantity")
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			if quantity <= 0 {
				response.Error = invalidParams("Argument must be greater than zero: quantity")
				break
			}
			autoLog.Sugar.Infof("MCP工具调用: name=collectMaterialRoutes session=%s material=%s quantity=%d", session.ID, materialName, quantity)
			result, err = CollectMaterialRoutes(materialName, quantity)
		case "collectCookingRoutes":
			recipeName, rpcErr := getStringArg(params.Arguments, "recipeName", true)
			if rpcErr != nil {
				response.Error = rpcErr
				break
			}
			servings := 1
			if _, supplied := params.Arguments["servings"]; supplied {
				servings, rpcErr = getNonNegativeIntArg(params.Arguments, "servings")
				if rpcErr != nil {
					response.Error = rpcErr
					break
				}
				if servings <= 0 || servings > 999 {
					response.Error = invalidParams("Argument must be between 1 and 999: servings")
					break
				}
			}
			autoLog.Sugar.Infof("MCP工具调用: name=collectCookingRoutes session=%s recipe=%s servings=%d", session.ID, recipeName, servings)
			result, err = CollectCookingRoutes(recipeName, servings)
		default:
			response.Error = &JsonRpcError{Code: -32601, Message: "Tool not found"}
			if err := sendResponse(session, response); err != nil {
				autoLog.Sugar.Errorf("MCP 会话响应发送失败 session=%s: %v", session.ID, err)
			}
			return
		}

		if response.Error != nil {
			break
		}
		if err != nil {
			response.Result = CallToolResult{
				Content: []ContentItem{{Type: "text", Text: "Error: " + err.Error()}},
				IsError: true,
			}
		} else {
			if text, ok := result.(string); ok {
				response.Result = CallToolResult{
					Content: []ContentItem{{Type: "text", Text: text}},
					IsError: false,
				}
				break
			}
			jsonBytes, _ := json.MarshalIndent(result, "", "  ")
			response.Result = CallToolResult{
				Content: []ContentItem{{Type: "text", Text: string(jsonBytes)}},
				IsError: false,
			}
		}

	default:
		if req.ID == nil {
			return
		}
		response.Error = &JsonRpcError{Code: -32601, Message: "Method not found"}
	}

	if err := sendResponse(session, response); err != nil {
		// 异步请求无法再修改 HTTP 状态，因此记录明确的会话错误，避免静默丢失。
		autoLog.Sugar.Errorf("MCP 会话响应发送失败 session=%s: %v", session.ID, err)
	}
}

func sendResponse(session *Session, response JsonRpcResponse) error {
	respBytes, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("marshal MCP response: %w", err)
	}
	if session == nil {
		return errSessionClosed
	}
	session.sendMu.Lock()
	defer session.sendMu.Unlock()
	// 关闭检查放在发送前，避免 done 和 SendChan 同时就绪时随机选中已结束队列。
	select {
	case <-session.done:
		return errSessionClosed
	default:
	}
	select {
	case session.SendChan <- respBytes:
		return nil
	case <-session.done:
		return errSessionClosed
	default:
		return fmt.Errorf("MCP session response queue is full")
	}
}
