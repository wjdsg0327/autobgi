package Notice

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

// noticeTemplateUploadLimit 限制通知背景图的上传大小，避免占用过多内存。
const noticeTemplateUploadLimit int64 = 10 << 20

// RegisterNoticeTemplateRoutes 注册通知模板编辑器使用的鉴权接口。
func RegisterNoticeTemplateRoutes(api *gin.RouterGroup) {
	group := api.Group("/notice/template")
	group.GET("/context", getNoticeTemplateContext)
	group.POST("/background", uploadNoticeTemplateBackground)
	group.POST("/preview", previewNoticeTemplate)
	go cleanupNoticeTemplateBackgrounds()
}

// getNoticeTemplateContext 返回编辑器预览使用的当前运行信息和变量清单。
func getNoticeTemplateContext(c *gin.Context) {
	context := noticeTemplatePreviewContext("")
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"data":      context,
		"variables": noticeTemplateVariables(),
	})
}

// uploadNoticeTemplateBackground 接收图片并统一转换为 PNG 保存到 img/notice-template。
func uploadNoticeTemplateBackground(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, noticeTemplateUploadLimit+1)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "请选择背景图片", "error": err.Error()})
		return
	}
	if fileHeader.Size > noticeTemplateUploadLimit {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "背景图片不能超过 10MB"})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "打开背景图片失败", "error": err.Error()})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, noticeTemplateUploadLimit+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "读取背景图片失败", "error": err.Error()})
		return
	}
	if int64(len(data)) > noticeTemplateUploadLimit {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "背景图片不能超过 10MB"})
		return
	}
	imageConfig, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		c.JSON(http.StatusBadRequest, gin.H{"message": "背景图片只支持 PNG、JPEG 或 WebP"})
		return
	}
	configPixels := int64(imageConfig.Width) * int64(imageConfig.Height)
	if imageConfig.Width < 240 || imageConfig.Height < 120 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "背景图片尺寸至少需要 240×120"})
		return
	}
	if imageConfig.Width > maxNoticeImageWidth || imageConfig.Height > maxNoticeImageHeight || configPixels > maxNoticeImagePixels {
		c.JSON(http.StatusBadRequest, gin.H{"message": "背景图片尺寸或像素数超过限制"})
		return
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "解析背景图片失败", "error": err.Error()})
		return
	}

	if err := os.MkdirAll(filepath.Join("img", "notice-template"), 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "创建背景图片目录失败", "error": err.Error()})
		return
	}
	filename := fmt.Sprintf("notice_background_%s.png", uuid.NewString())
	relativePath := filepath.ToSlash(filepath.Join("img", "notice-template", filename))
	absolutePath := filepath.FromSlash(relativePath)
	output, err := os.Create(absolutePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "保存背景图片失败", "error": err.Error()})
		return
	}
	if err := png.Encode(output, decoded); err != nil {
		_ = output.Close()
		_ = os.Remove(absolutePath)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "转换背景图片失败", "error": err.Error()})
		return
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(absolutePath)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "关闭背景图片失败", "error": err.Error()})
		return
	}
	go cleanupNoticeTemplateBackgrounds()
	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"path":   "/" + relativePath,
			"width":  decoded.Bounds().Dx(),
			"height": decoded.Bounds().Dy(),
		},
	})
}

// previewNoticeTemplate 根据未保存的配置生成 PNG，保证预览和实际发送走同一渲染器。
func previewNoticeTemplate(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxNoticePreviewBody+1)
	var request struct {
		Template config.NoticeTemplate `json:"template"`
		Log      string                `json:"log"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		status := http.StatusBadRequest
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, gin.H{"message": "模板预览参数格式错误", "error": err.Error()})
		return
	}
	if request.Template.Type == "" {
		request.Template.Type = "image"
	}
	if err := ValidateNoticeTemplate(request.Template); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	if strings.TrimSpace(request.Template.BackgroundImage) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "图片模板需要先上传背景图"})
		return
	}
	_, imagePath, err := noticeTemplateImagePreview(request.Template, request.Log)
	if err != nil {
		if errors.Is(err, ErrNoticeTemplateBusy) {
			c.JSON(http.StatusTooManyRequests, gin.H{"message": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"message": "生成通知预览失败", "error": err.Error()})
		return
	}
	defer os.Remove(imagePath)
	c.Header("Cache-Control", "no-store")
	c.File(imagePath)
}

// CleanupNoticeTemplateBackgrounds 清理超过保留期且未被当前配置引用的背景图。
func CleanupNoticeTemplateBackgrounds() {
	cleanupNoticeTemplateBackgrounds()
}

// cleanupNoticeTemplateBackgrounds 执行受限目录内的背景图清理。
func cleanupNoticeTemplateBackgrounds() {
	root := filepath.Join("img", "notice-template")
	entries, err := os.ReadDir(root)
	if err != nil {
		if !os.IsNotExist(err) {
			autoLog.Sugar.Warnf("通知模板背景图目录读取失败: %v", err)
		}
		return
	}
	currentPath, _ := resolveNoticeBackgroundPath(config.Cfg.Notice.Template.BackgroundImage)
	retention := 24 * time.Hour
	now := time.Now()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "notice_background_") || filepath.Ext(entry.Name()) != ".png" {
			continue
		}
		path := filepath.Join(root, entry.Name())
		absolutePath, absErr := filepath.Abs(path)
		if absErr != nil || (currentPath != "" && filepath.Clean(absolutePath) == filepath.Clean(currentPath)) {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil || now.Sub(info.ModTime()) < retention {
			continue
		}
		if removeErr := os.Remove(path); removeErr != nil {
			autoLog.Sugar.Warnf("通知模板背景图清理失败 %s: %v", path, removeErr)
		}
	}
}
