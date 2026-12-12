package combatstrategy

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Register 将 TXT 编辑功能挂在已有鉴权组内，沿用 status/data 响应协议。
func (s *Service) Register(group *gin.RouterGroup) {
	txt := group.Group("/txt")
	txt.GET("/catalog", func(c *gin.Context) { reply(c, s.GetCatalog(), nil) })
	txt.GET("/files", func(c *gin.Context) { value, err := s.List(); reply(c, value, err) })
	txt.GET("/file", func(c *gin.Context) { value, err := s.Read(c.Query("path")); reply(c, value, err) })
	txt.POST("/validate", func(c *gin.Context) {
		var req struct {
			Content string `json:"content"`
		}
		if !bind(c, &req) {
			return
		}
		reply(c, Validate(req.Content, s.GetCatalog().Characters), nil)
	})
	txt.POST("/save", func(c *gin.Context) {
		var req SaveRequest
		if !bind(c, &req) {
			return
		}
		value, err := s.Save(req)
		reply(c, value, err)
	})
	txt.GET("/snippets", func(c *gin.Context) { value, err := s.Snippets(); reply(c, value, err) })
	txt.POST("/snippets", func(c *gin.Context) {
		var req Snippet
		if !bind(c, &req) {
			return
		}
		value, err := s.ChangeSnippet("", "", req, false)
		reply(c, value, err)
	})
	txt.PUT("/snippets/:id", func(c *gin.Context) {
		var req Snippet
		if !bind(c, &req) {
			return
		}
		value, err := s.ChangeSnippet(c.Param("id"), req.Version, req, false)
		reply(c, value, err)
	})
	txt.DELETE("/snippets/:id", func(c *gin.Context) {
		var req Snippet
		if !bind(c, &req) {
			return
		}
		value, err := s.ChangeSnippet(c.Param("id"), req.Version, req, true)
		reply(c, value, err)
	})
}

// bind 在 JSON 解码之前限制请求体，给正文转义及元数据预留空间。
func bind(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxBytes*6+8192)
	if err := c.ShouldBindJSON(target); err != nil {
		reply(c, nil, errors.New("请求格式错误或内容过大"))
		return false
	}
	return true
}
func reply(c *gin.Context, value any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": value})
		return
	}
	status := http.StatusBadRequest
	var failure *Failure
	if errors.As(err, &failure) {
		if failure.Code == "conflict" {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"status": "error", "message": failure.Message, "code": failure.Code, "diagnostics": failure.Diagnostics})
		return
	}
	c.JSON(status, gin.H{"status": "error", "message": err.Error()})
}
