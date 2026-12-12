package menu

import (
	"auto-bgi/Notice"
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE"
	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"bufio"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/go-toast/toast"
	"github.com/gorilla/websocket"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 公开测试、Webhook、WebSocket 和静态资源路由。
func registerPublicRoutes(ginServer *gin.Engine, needAuth *gin.RouterGroup, distFS fs.FS) {
	//测试
	ginServer.GET("/api/test", func(context *gin.Context) {

		oneLongProgress := bgiStatus.OneLongProgress

		context.JSON(http.StatusOK, gin.H{"status": "success", "msg": oneLongProgress})

	})

	ginServer.GET("/api/appws", abgiSSE.ServeHeartbeatWebSocket)

	//////妙妙屋
	ABGIHoui()

	ginServer.GET("/api/abgiObs/PlayVideoStream", func(c *gin.Context) {
		token := c.Query("tk")
		_, err2 := auth.ParseToken(token)
		if err2 != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"status": "error", "msg": err2.Error()})
			return
		}

		video, err := abgiObs.ResolveVideoPath(config.Cfg.ScreenRecord.ObsSavePath, c.Query("path"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": err.Error()})
			return
		}

		// 检查文件是否存在
		if _, err := os.Stat(video); err != nil {
			c.JSON(404, gin.H{"status": "error", "msg": "视频不存在"})
			return
		}

		c.Header("Content-Type", abgiObs.VideoContentType(video))
		c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(video)))
		c.File(video)
	})

	//桌面图片
	needAuth.GET("/aBgiJt", func(c *gin.Context) {
		imageData, err := control.CaptureScreenJPEG()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "code": "SCREENSHOT_FAILED", "error": "截图失败"})
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(http.StatusOK, "image/jpeg", imageData)
	})

	// WebSocket 处理器
	ginServer.GET("/ws/:name", func(c *gin.Context) {
		logName := c.Param("name")
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		if logName == "" {
			date := time.Now().Format("20060102")
			logName = fmt.Sprintf("better-genshin-impact%s.log", date)
		}

		filePath := filepath.Join(config.Cfg.BetterGIAddress, "log", logName)
		file, err := os.Open(filePath)
		if err != nil {
			conn.WriteMessage(websocket.TextMessage, []byte("无法打开日志文件"))
			return
		}
		defer file.Close()

		// 定位到文件末尾
		file.Seek(0, io.SeekEnd)

		reader := bufio.NewReader(file)

		for {
			// 尝试读取一行
			line, err := reader.ReadString('\n')
			if err != nil {
				if err == io.EOF {
					// 没新数据就稍等
					time.Sleep(500 * time.Millisecond)
					continue
				}
				autoLog.Sugar.Errorf("读取日志出错: %v\n", err)
				break
			}

			// 检查连接是否还活着
			err = conn.WriteMessage(websocket.TextMessage, []byte(line))
			if err != nil {
				log.Println("WebSocket 写入失败:", err)
				break
			}
		}
	})

	type bgiWebhook struct {
		Event      string `json:"event" comment:"事件"`
		Result     int    `json:"result" comment:"结果"`
		Timestamp  string `json:"timestamp" comment:"时间"`
		Screenshot string `json:"screenshot" comment:"图片"`
		Message    string `json:"message" comment:"内容"`
		SendTo     string `json:"send_to" comment:"人员"`
	}

	//webhook
	ginServer.POST("/bgiWebhook", func(c *gin.Context) {
		var payload bgiWebhook

		if err := c.ShouldBindJSON(&payload); err != nil {
			fmt.Println(err.Error())
			c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
			return
		}

		//fmt.Println(payload.Event)
		//fmt.Println(payload.Result)
		//fmt.Println(payload.Timestamp)
		//fmt.Println(payload.Screenshot)
		fmt.Println(payload.Message)
		fmt.Println(payload.SendTo)

		iconPath, _ := filepath.Abs("./img/ff.png") // 转为绝对路径

		notification := toast.Notification{
			AppID:   "autoBgi",
			Title:   payload.Event,
			Message: payload.Message,
			Icon:    iconPath, // 可选
		}
		err := notification.Push()
		if err != nil {
			autoLog.Sugar.Errorf("推送失败: %v", err)
		}

		//if payload.SendTo == "" {
		//	payload.SendTo = "老王"
		//}
		//
		//speech := htgotts.Speech{Folder: "audio", Language: voices.Chinese, Handler: &handlers.Native{}}
		//speech.Speak(payload.SendTo + "," + payload.Message)
		//
		//c.JSON(http.StatusOK, gin.H{"status": "success", "msg": payload})

	})

	ginServer.POST("/bot/bgiWebhook", func(c *gin.Context) {
		var data map[string]interface{}

		if err := c.ShouldBindJSON(&data); err != nil {
			fmt.Println(err.Error())
			c.JSON(http.StatusBadRequest, gin.H{"message": "参数格式错误", "error": err.Error()})
			return
		}

		fmt.Println(data)
		c.JSON(http.StatusOK, gin.H{"status": "success", "msg": data})

	})

	// OneBot 消息上报接口（NapCat 等）
	ginServer.POST("/api/onebot", Notice.HandleOneBotEvent)

	// 钉钉使用短时随机链接取回本轮监控截图，入口本身不能启动截图。
	ginServer.Match([]string{http.MethodGet, http.MethodHead}, Notice.DingTalkScreenshotPath+":name", gin.WrapF(Notice.ServeDingTalkScreenshot))

	// 1. 静态资源挂载（直接让前端可以访问图片）
	ginServer.Static("/img", "./img")

	imageListOnce.Do(loadImages) // 只加载一次

	// 2. API：返回所有图片的 URL
	ginServer.GET("/api/images", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Header("Expires", time.Now().AddDate(0, 0, 3).Format(http.TimeFormat))
		c.JSON(200, gin.H{"images": imageList})

	})

	// 静态文件服务（放在所有API路由之后）
	ginServer.StaticFS("/assets", http.FS(distFS))

	// Vue Router history 支持和静态文件服务
	ginServer.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api") {
			c.JSON(http.StatusNotFound, gin.H{"error": "API not found"})
			return
		}

		// 尝试从嵌入文件系统中获取请求的文件
		requestPath := strings.TrimPrefix(c.Request.URL.Path, "/")
		if requestPath == "" {
			requestPath = "index.html"
		}

		file, err := distFS.Open(requestPath)
		if err != nil {
			// 如果文件不存在，返回index.html（SPA支持）
			indexFile, err := distFS.Open("index.html")
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "无法读取index.html"})
				return
			}
			defer indexFile.Close()

			indexContent, err := io.ReadAll(indexFile)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "无法读取index.html内容"})
				return
			}

			c.Data(http.StatusOK, "text/html; charset=utf-8", indexContent)
			return
		}
		defer file.Close()

		// 读取并返回请求的文件
		content, err := io.ReadAll(file)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "无法读取文件内容"})
			return
		}

		// 根据文件扩展名设置Content-Type
		contentType := "application/octet-stream"
		if strings.HasSuffix(requestPath, ".html") {
			contentType = "text/html; charset=utf-8"
		} else if strings.HasSuffix(requestPath, ".css") {
			contentType = "text/css; charset=utf-8"
		} else if strings.HasSuffix(requestPath, ".js") {
			contentType = "application/javascript; charset=utf-8"
		} else if strings.HasSuffix(requestPath, ".json") {
			contentType = "application/json; charset=utf-8"
		} else if strings.HasSuffix(requestPath, ".png") {
			contentType = "image/png"
		} else if strings.HasSuffix(requestPath, ".woff2") {
			// 内嵌页面随程序分发字体，浏览器可按正确的媒体类型加载。
			contentType = "font/woff2"
		} else if strings.HasSuffix(requestPath, ".jpg") || strings.HasSuffix(requestPath, ".jpeg") {
			contentType = "image/jpeg"
		} else if strings.HasSuffix(requestPath, ".ico") {
			contentType = "image/x-icon"
			c.Data(http.StatusOK, contentType, iconData)
			return
		}

		c.Data(http.StatusOK, contentType, content)
	})

}
