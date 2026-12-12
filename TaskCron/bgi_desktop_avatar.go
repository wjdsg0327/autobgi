package TaskCron

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/config"
	"auto-bgi/control"
)

// errBgiDesktopAvatarDLLMissing 用于区分需要用户手动下载的 DLL 缺失情况。
var errBgiDesktopAvatarDLLMissing = errors.New("BgiDesktopAvatar.dll 不存在")

// startBgiDesktopAvatar 定位程序目录中的 DLL，并使用当前 BetterGI 安装路径启动桌面分身。
func startBgiDesktopAvatar() error {
	// 始终以当前 ABGI 可执行文件目录为准，避免服务工作目录影响 bin 文件定位。
	executablePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取 ABGI 程序路径失败: %w", err)
	}
	programRoot := filepath.Dir(executablePath)

	// 桌面分身 DLL 按约定安装在 ABGI 程序目录下的 bin 文件夹。
	dllPath := filepath.Join(programRoot, "bin", "BgiDesktopAvatar.dll")
	dllInfo, err := os.Stat(dllPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && dllInfo.IsDir() {
		return fmt.Errorf("%w，请去群里下载该文件并放到 bin 目录：%s", errBgiDesktopAvatarDLLMissing, dllPath)
	}
	if err != nil {
		return fmt.Errorf("检查 BgiDesktopAvatar.dll 失败 [%s]: %w", dllPath, err)
	}

	// BetterGIAddress 是设置中保存的安装目录，桌面分身入口直接调用其中的 BetterGI.exe。
	betterGIRoot := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIRoot == "" {
		return errors.New("BetterGI 安装目录未配置")
	}
	betterGIPath := filepath.Join(betterGIRoot, "BetterGI.exe")
	if executableInfo, statErr := os.Stat(betterGIPath); statErr != nil {
		return fmt.Errorf("检查 BetterGI.exe 失败 [%s]: %w", betterGIPath, statErr)
	} else if executableInfo.IsDir() {
		return fmt.Errorf("BetterGI.exe 路径指向文件夹: %s", betterGIPath)
	}

	// 复用 control 层封装执行 DLL 导出函数，避免在任务层直接处理 Windows ABI。
	if err := control.StartBGIAndConnect(dllPath, betterGIPath); err != nil {
		return fmt.Errorf("调用桌面分身启动入口失败: %w", err)
	}
	return nil
}
