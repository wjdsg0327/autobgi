package flowresource

import (
	"errors"
	"io/fs"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// Register 在编排页鉴权路由下绑定资源接口，安装路径在每次操作时重新读取。
func Register(routes *gin.RouterGroup, install func() string, onPathingChange func()) {
	group := routes.Group("/bgiFlow/resources")
	group.GET("/settings", func(c *gin.Context) {
		serve(c, install, func(root *os.Root) (any, error) {
			return Settings(root, c.Query("key"))
		})
	})
	group.GET("", func(c *gin.Context) {
		serve(c, install, func(root *os.Root) (any, error) {
			kind, key := c.Query("kind"), c.Query("key")
			location, err := resourcePath(kind, key)
			if err != nil {
				return nil, err
			}
			return readDocument(root, kind, key, location)
		})
	})
	// 只有成功的路线变更才失效既有缩略图；编辑正文不会触发脚本执行。
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		group.Handle(method, "", func(c *gin.Context) {
			var req Mutation
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "无法解析资源参数"})
				return
			}
			serve(c, install, func(root *os.Root) (any, error) {
				doc, err := mutate(root, req, method)
				if err == nil && req.Kind == "pathing" && onPathingChange != nil {
					onPathingChange()
				}
				return doc, err
			})
		})
	}
}

// serve 统一释放目录句柄，并把版本冲突和参数错误传回正在编辑的页面。
func serve(c *gin.Context, install func() string, run func(*os.Root) (any, error)) {
	root, err := openUser(install())
	var data any
	if err == nil {
		defer root.Close()
		data, err = run(root)
	}
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": data})
		return
	}
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, errConflict), errors.Is(err, fs.ErrExist):
		status = http.StatusConflict
	case errors.Is(err, fs.ErrNotExist):
		status = http.StatusNotFound
	}
	c.JSON(status, gin.H{"status": "error", "msg": err.Error()})
}
