package TaskCron

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/genshin/childsession"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/sessiontask"
)

// errBgiDesktopAvatarDLLMissing 用于区分需要用户手动下载的 DLL 缺失情况。
var errBgiDesktopAvatarDLLMissing = errors.New("BgiDesktopAvatar.dll 不存在")

// bgiDesktopAvatarTaskOptions 保存「启动BGI桌面分身」任务的可选参数。
type bgiDesktopAvatarTaskOptions struct {
	CloseGenshin bool `json:"closeGenshin"`
}

// bgiDesktopAvatarOneDragonTaskOptions 保存「启动BGI桌面分身并一条龙」任务参数。
type bgiDesktopAvatarOneDragonTaskOptions struct {
	Name         string `json:"name"`
	CloseGenshin bool   `json:"closeGenshin"`
}

// parseBgiDesktopAvatarTaskOptions 兼容空参数（默认不关闭原神）与严格 JSON 参数。
func parseBgiDesktopAvatarTaskOptions(raw string) (bgiDesktopAvatarTaskOptions, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return bgiDesktopAvatarTaskOptions{}, nil
	}
	if !strings.HasPrefix(trimmed, "{") {
		return bgiDesktopAvatarTaskOptions{}, errors.New("启动BGI桌面分身参数必须是留空或 JSON 对象（如 {\"closeGenshin\":false}）")
	}
	var options bgiDesktopAvatarTaskOptions
	if err := decodeStrictJSONObject(trimmed, &options); err != nil {
		return bgiDesktopAvatarTaskOptions{}, fmt.Errorf("解析启动BGI桌面分身参数失败: %w", err)
	}
	return options, nil
}

// parseBgiDesktopAvatarOneDragonTaskOptions 兼容旧版纯文本名称（默认不关闭原神）与新 JSON 参数。
func parseBgiDesktopAvatarOneDragonTaskOptions(raw string) (bgiDesktopAvatarOneDragonTaskOptions, error) {
	trimmed := strings.TrimSpace(raw)
	var options bgiDesktopAvatarOneDragonTaskOptions
	if strings.HasPrefix(trimmed, "{") {
		if err := decodeStrictJSONObject(trimmed, &options); err != nil {
			return bgiDesktopAvatarOneDragonTaskOptions{}, fmt.Errorf("解析启动BGI桌面分身并一条龙参数失败: %w", err)
		}
	} else {
		options.Name = trimmed
	}
	name, _, err := sessiontask.NormalizeTargets(sessiontask.OneDragon, options.Name, nil)
	if err != nil {
		return bgiDesktopAvatarOneDragonTaskOptions{}, err
	}
	options.Name = name
	return options, nil
}

// decodeStrictJSONObject 拒绝未知字段与尾随内容，避免参数拼写错误被静默忽略。
func decodeStrictJSONObject(raw string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("JSON 参数包含多余内容")
	}
	return nil
}

// 保留可替换入口，便于验证重启顺序和互斥逻辑而不触发真实注销、杀进程或 UIA。
var (
	logoffChildSessionFunc       = childsession.Logoff
	closeMainBetterGIFunc        = control.CloseBetterGIOnly
	closeMainGenshinFunc         = control.CloseGenshinClientsOnly
	startBgiDesktopAvatarDLLFunc = control.StartBGIAndConnect
	logoffBgiDesktopAvatarFunc   = logoffBgiDesktopAvatar
	bgiRestartSettleDelay        = 500 * time.Millisecond
)

// runBgiDesktopAvatar 作为定时任务入口，与一条龙、注销及原神更新互斥。
func runBgiDesktopAvatar(data string) error {
	options, err := parseBgiDesktopAvatarTaskOptions(data)
	if err != nil {
		return err
	}
	select {
	case bgiDesktopAvatarOneDragonGate <- struct{}{}:
		defer func() { <-bgiDesktopAvatarOneDragonGate }()
	default:
		return errors.New("桌面分身启动、一条龙或注销正在执行，请勿重复触发")
	}
	// 重启并连接分身会拉起 BetterGI，因此需持有维护锁避免与原神更新并发。
	release, err := maintenance.Acquire()
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return startBgiDesktopAvatar(ctx, options.CloseGenshin)
}

// startBgiDesktopAvatar 依次执行前置校验、注销旧分身、关闭主桌面 BetterGI（可选关闭原神）、重启并连接桌面分身。
// 调用方须在外层持有 bgiDesktopAvatarOneDragonGate 与 maintenance 锁，避免与一条龙入口互锁。
func startBgiDesktopAvatar(ctx context.Context, closeGenshin bool) error {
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

	// 始终以当前 ABGI 可执行文件目录为准，避免服务工作目录影响 bin 文件定位。
	executablePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取 ABGI 程序路径失败: %w", err)
	}
	programRoot := filepath.Dir(executablePath)

	// 在注销旧分身和关闭主 BetterGI 之前先确认 DLL 存在，避免缺少文件时白关软件。
	dllPath := filepath.Join(programRoot, "bin", "BgiDesktopAvatar.dll")
	dllInfo, err := os.Stat(dllPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && dllInfo.IsDir() {
		return fmt.Errorf("%w，请去群里下载该文件并放到 bin 目录：%s", errBgiDesktopAvatarDLLMissing, dllPath)
	}
	if err != nil {
		return fmt.Errorf("检查 BgiDesktopAvatar.dll 失败 [%s]: %w", dllPath, err)
	}

	// 步骤 1：先注销已有桌面分身子会话；直接调用 childsession.Logoff 避免重复申请外层闸门。
	logoffCtx, logoffCancel := context.WithTimeout(ctx, 45*time.Second)
	logoffResult, logoffErr := logoffChildSessionFunc(logoffCtx)
	logoffCancel()
	if logoffErr != nil {
		return fmt.Errorf("启动前注销桌面分身失败: %w", logoffErr)
	}
	if logoffResult.AlreadyAbsent {
		autoLog.Sugar.Info("启动前未检测到BGI桌面分身子会话，无需注销")
	} else {
		autoLog.Sugar.Infof("启动前已注销旧的BGI桌面分身子会话: SessionID=%d", logoffResult.SessionID)
	}

	// 步骤 2a：仅关闭当前交互会话的主桌面 BetterGI.exe，不连带结束原神。
	if err := closeMainBetterGIFunc(ctx); err != nil {
		return fmt.Errorf("启动前关闭 BetterGI 失败: %w", err)
	}

	// 步骤 2b：仅当用户明确开启时尝试关闭主桌面原神与启动器，失败仅记录警告并继续。
	if closeGenshin {
		if err := closeMainGenshinFunc(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			autoLog.Sugar.Warnf("启动前关闭主桌面原神或启动器失败，继续重启 BetterGI 并启动分身: %v", err)
		}
	}

	if bgiRestartSettleDelay > 0 {
		timer := time.NewTimer(bgiRestartSettleDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}

	// 步骤 3 & 4：交由 DLL 全新启动 BetterGI 并连接桌面分身，避免双启动引发单实例竞态。
	if err := startBgiDesktopAvatarDLLFunc(dllPath, betterGIPath); err != nil {
		return fmt.Errorf("调用桌面分身启动入口失败: %w", err)
	}
	return nil
}

// logoffBgiDesktopAvatar 使用与分身一条龙相同的闸门，避免启动连接期间注销目标会话。
func logoffBgiDesktopAvatar() (childsession.LogoffResult, error) {
	select {
	case bgiDesktopAvatarOneDragonGate <- struct{}{}:
		defer func() { <-bgiDesktopAvatarOneDragonGate }()
	default:
		return childsession.LogoffResult{}, errors.New("桌面分身一条龙启动或注销正在执行，请勿重复触发")
	}

	// Windows 注销及会话消失确认统一限制在 45 秒内完成。
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return childsession.Logoff(ctx)
}
