package MCP

import (
	"auto-bgi/control"
	"encoding/base64"
	"fmt"
	"os"
)

type DesktopScreenshotResult struct {
	MIMEType string `json:"mimeType"`
	Base64   string `json:"base64"`
	DataURL  string `json:"dataUrl"`
}

var (
	captureScreen            = control.ScreenShot
	captureDesktopScreenshot = CaptureDesktopScreenshot
)

func CaptureDesktopScreenshot() (DesktopScreenshotResult, error) {
	tempFile, err := os.CreateTemp("", "abgi-desktop-*.jpg")
	if err != nil {
		return DesktopScreenshotResult{}, fmt.Errorf("创建截图临时文件失败: %w", err)
	}
	tempPath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return DesktopScreenshotResult{}, fmt.Errorf("关闭截图临时文件失败: %w", err)
	}
	defer os.Remove(tempPath)

	if err := captureScreen(tempPath); err != nil {
		return DesktopScreenshotResult{}, fmt.Errorf("桌面截图失败: %w", err)
	}

	imageData, err := os.ReadFile(tempPath)
	if err != nil {
		return DesktopScreenshotResult{}, fmt.Errorf("读取桌面截图失败: %w", err)
	}

	encoded := base64.StdEncoding.EncodeToString(imageData)
	return DesktopScreenshotResult{
		MIMEType: "image/jpeg",
		Base64:   encoded,
		DataURL:  "data:image/jpeg;base64," + encoded,
	}, nil
}
