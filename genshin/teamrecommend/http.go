package teamrecommend

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes 注册鉴权组下的流式和非流式队伍推荐接口。
func RegisterRoutes(authenticated *gin.RouterGroup, deps Dependencies) {
	handler := &httpHandler{service: NewService(deps)}
	authenticated.POST("/team-recommend/stream", handler.stream)
	authenticated.POST("/team-recommend", handler.normal)
	authenticated.GET("/team-recommend/moongazer-roster", handler.moongazerRoster)
}

// httpHandler 保存推荐服务，确保两个入口共用同一套校验和适配器。
type httpHandler struct {
	service *Service
}

// moongazerRosterResponse 是前端 UID 和角色筛选下拉使用的轻量响应。
type moongazerRosterResponse struct {
	UID        string                 `json:"uid"`
	SnapshotID int64                  `json:"snapshotId"`
	Characters []moongazerRosterEntry `json:"characters"`
}

// moongazerRosterEntry 只暴露角色筛选所需的稳定字段。
type moongazerRosterEntry struct {
	Name          string `json:"name"`
	Element       string `json:"element"`
	Constellation int    `json:"constellation"`
	Level         int    `json:"level"`
}

// moongazerRoster 读取指定 UID 的最新或指定望月快照，不跨 UID 和数据源回退。
func (handler *httpHandler) moongazerRoster(c *gin.Context) {
	uid := strings.TrimSpace(c.Query("uid"))
	if uid == "" {
		c.JSON(http.StatusBadRequest, ErrorEvent{Code: "INVALID_REQUEST", Message: "uid 不能为空"})
		return
	}

	var snapshotID *int64
	if rawSnapshotID := strings.TrimSpace(c.Query("snapshotId")); rawSnapshotID != "" {
		parsed, err := strconv.ParseInt(rawSnapshotID, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, ErrorEvent{Code: "INVALID_REQUEST", Message: "snapshotId 必须是整数"})
			return
		}
		snapshotID = &parsed
	}

	snapshot, err := handler.service.ReadMoongazerRoster(c.Request.Context(), uid, snapshotID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorEvent{Code: "SOURCE_ERROR", Message: err.Error()})
		return
	}
	if strings.TrimSpace(snapshot.UID) != uid {
		c.JSON(http.StatusInternalServerError, ErrorEvent{Code: "SOURCE_ERROR", Message: "望月快照 UID 与请求 UID 不一致"})
		return
	}
	// 对同等级角色按名称排序，SliceStable 保留完全相同键的原始顺序。
	sort.SliceStable(snapshot.Characters, func(i, j int) bool {
		if snapshot.Characters[i].Level != snapshot.Characters[j].Level {
			return snapshot.Characters[i].Level > snapshot.Characters[j].Level
		}
		return snapshot.Characters[i].Name < snapshot.Characters[j].Name
	})
	characters := make([]moongazerRosterEntry, 0, len(snapshot.Characters))
	for _, character := range snapshot.Characters {
		characters = append(characters, moongazerRosterEntry{
			Name: character.Name, Element: displayElement(character.Element), Constellation: character.Constellation, Level: character.Level,
		})
	}
	c.JSON(http.StatusOK, moongazerRosterResponse{UID: snapshot.UID, SnapshotID: snapshot.SnapshotID, Characters: characters})
}

// stream 以严格的单行 JSON SSE 事件输出进度、结果、错误和结束标记。
func (handler *httpHandler) stream(c *gin.Context) {
	var request Request
	if err := c.ShouldBindJSON(&request); err != nil {
		handler.writeStreamError(c, &ErrorEvent{Code: "INVALID_REQUEST", Message: "请求体 JSON 无效：" + err.Error()})
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)
	progress := func(item Progress) {
		handler.writeSSE(c, "progress", item)
		if flusher != nil {
			flusher.Flush()
		}
	}
	result, event := handler.service.Run(c.Request.Context(), request, progress)
	if event != nil {
		handler.writeSSE(c, "error", event)
	} else {
		handler.writeSSE(c, "result", result)
	}
	handler.writeSSE(c, "done", struct{}{})
	if flusher != nil {
		flusher.Flush()
	}
}

// normal 提供一次性 JSON 结果，错误结构与 SSE error 事件保持一致。
func (handler *httpHandler) normal(c *gin.Context) {
	var request Request
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, ErrorEvent{Code: "INVALID_REQUEST", Message: "请求体 JSON 无效：" + err.Error()})
		return
	}
	result, event := handler.service.Run(c.Request.Context(), request, func(Progress) {})
	if event != nil {
		status := http.StatusInternalServerError
		if event.Code == "INVALID_REQUEST" {
			status = http.StatusBadRequest
		}
		c.JSON(status, event)
		return
	}
	c.JSON(http.StatusOK, result)
}

// writeStreamError 让请求体解析失败也遵循统一 SSE 契约。
func (handler *httpHandler) writeStreamError(c *gin.Context, event *ErrorEvent) {
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)
	handler.writeSSE(c, "error", event)
	handler.writeSSE(c, "done", struct{}{})
	if flusher, ok := c.Writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

// writeSSE 保证 data 是单行 JSON，并严格使用两个换行结束事件。
func (handler *httpHandler) writeSSE(c *gin.Context, name string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		data = []byte(`{"code":"AI_ERROR","message":"序列化响应失败"}`)
	}
	_, _ = c.Writer.Write([]byte("event: " + name + "\n"))
	_, _ = c.Writer.Write([]byte("data: "))
	_, _ = c.Writer.Write(data)
	_, _ = c.Writer.Write([]byte("\n\n"))
}
