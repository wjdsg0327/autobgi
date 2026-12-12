package main

import (
	"bytes"
	_ "embed"
	"image/png"
	"os"
	"path/filepath"
)

// embeddedAppIcon 为未提供自定义资源的便携程序保留默认透明 PNG。
//
//go:embed assets/app_icon.png
var embeddedAppIcon []byte

// appIcon 优先使用可执行文件旁或工作目录中的图标，支持打包和 go run 两种入口。
func appIcon() []byte {
	executable, _ := os.Executable()
	workingDirectory, _ := os.Getwd()
	return loadAppIcon(filepath.Dir(executable), workingDirectory)
}

// loadAppIcon 只接受可完整解码的 PNG；损坏或缺失的文件继续尝试后续位置。
func loadAppIcon(executableDirectory, workingDirectory string) []byte {
	for _, directory := range []string{executableDirectory, workingDirectory} {
		if directory == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, "assets", "app_icon.png"))
		if err != nil {
			continue
		}
		if _, err := png.Decode(bytes.NewReader(data)); err == nil {
			return data
		}
	}
	return bytes.Clone(embeddedAppIcon)
}
