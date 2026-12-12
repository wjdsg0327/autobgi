package abgiObs

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"auto-bgi/autoLog"

	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/record"
	"github.com/andreykaipov/goobs/api/requests/stream"
)

// EnsureConnected 保留原包级入口，并委托 DefaultManager 确保连接可用。
func EnsureConnected() error { return DefaultManager.EnsureConnected() }

// StartRecording 启动 OBS 录制。
func StartRecording() error { return DefaultManager.StartRecording() }

// StopRecording 停止录制并按给定名称整理输出文件。
func StopRecording(videoName string) (string, error) {
	return DefaultManager.StopRecording(videoName)
}

// GetRecordingStatus 返回兼容旧调用方的录制状态。
func GetRecordingStatus() (*record.GetRecordStatusResponse, error) {
	return DefaultManager.GetRecordingStatus()
}

// PauseRecording 暂停当前录制。
func PauseRecording() error { return DefaultManager.PauseRecording() }

// ResumeRecording 恢复当前录制。
func ResumeRecording() error { return DefaultManager.ResumeRecording() }

// SplitRecording 将当前录制切换到新的输出文件。
func SplitRecording() error { return DefaultManager.SplitRecording() }

// CreateRecordChapter 添加录制章节标记。
func CreateRecordChapter(name string) error { return DefaultManager.CreateRecordChapter(name) }

// Disconnect 断开 OBS WebSocket，并记录关闭错误。
func Disconnect() {
	if err := DefaultManager.Disconnect(); err != nil {
		autoLog.Sugar.Errorf("断开 OBS WebSocket 失败: %v", err)
	}
}

// SaveReplayBuffer 保留旧返回类型；新接口通过 SaveReplayBufferFile 返回实际文件结果。
func SaveReplayBuffer(fileName string) (*outputs.SaveReplayBufferResponse, error) {
	_, err := DefaultManager.SaveReplayBuffer(fileName)
	if err != nil {
		return nil, err
	}
	return &outputs.SaveReplayBufferResponse{}, nil
}

// SaveReplayBufferFile 保存回放并返回实际文件路径和重命名警告。
func SaveReplayBufferFile(fileName string) (MediaSaveResult, error) {
	return DefaultManager.SaveReplayBufferResult(fileName)
}

// StartReplayBuffer 启动 OBS 回放缓冲。
func StartReplayBuffer() error { return DefaultManager.StartReplayBuffer() }

// StopReplayBuffer 停止 OBS 回放缓冲。
func StopReplayBuffer() error { return DefaultManager.StopReplayBuffer() }

// GetReplayBufferStatus 返回兼容旧调用方的回放缓冲状态。
func GetReplayBufferStatus() (*outputs.GetReplayBufferStatusResponse, error) {
	return DefaultManager.GetReplayBufferStatus()
}

// StartStream 使用 OBS 已保存的推流配置开始推流。
func StartStream() error { return DefaultManager.StartStream() }

// StopStream 停止当前推流。
func StopStream() error { return DefaultManager.StopStream() }

// GetStreamStatus 返回兼容旧调用方的推流状态。
func GetStreamStatus() (*stream.GetStreamStatusResponse, error) {
	return DefaultManager.GetStreamStatus()
}

// GetStatus 返回控制台使用的聚合状态。
func GetStatus() (OBSStatus, error) { return DefaultManager.Status() }

// GetInventory 返回可选择的场景、场景项和音频输入。
func GetInventory() (OBSInventory, error) { return DefaultManager.Inventory() }

// SetProgramScene 切换主节目场景。
func SetProgramScene(name string) error { return DefaultManager.SetProgramScene(name) }

// SetSceneItemEnabled 修改场景项显示状态。
func SetSceneItemEnabled(req SceneItemEnabledRequest) error {
	return DefaultManager.SetSceneItemEnabled(req)
}

// SetInputMute 修改音频输入静音状态。
func SetInputMute(req InputMuteRequest) error { return DefaultManager.SetInputMute(req) }

// SetInputVolume 修改音频输入音量。
func SetInputVolume(req InputVolumeRequest) error { return DefaultManager.SetInputVolume(req) }

// SaveSourceScreenshot 保存指定 OBS 来源截图。
func SaveSourceScreenshot(req SourceScreenshotRequest) (string, error) {
	return DefaultManager.SaveSourceScreenshot(req)
}

// TestConnection 使用临时连接验证地址和密码。
func TestConnection(address, password string) (ConnectionTestResult, error) {
	return DefaultManager.TestConnection(address, password)
}

// Reconfigure 在配置保存后刷新默认管理器连接。
func Reconfigure() error { return DefaultManager.Reconfigure() }

// Shutdown 停止活动输出、断开 WebSocket，再结束 OBS 进程。
func Shutdown() {
	autoLog.Sugar.Infof("开始执行 OBS 关闭流程")
	snapshot := DefaultManager.statusSnapshot()
	if snapshot.Connected {
		if snapshot.Recording.Active {
			if _, err := DefaultManager.StopRecording("OBS关闭"); err != nil && !isOutputNotRunningError(err) {
				autoLog.Sugar.Errorf("停止 OBS 录制失败: %v", err)
			}
		}
		if err := DefaultManager.StopStream(); err != nil && !isOutputNotRunningError(err) {
			autoLog.Sugar.Errorf("停止 OBS 推流失败: %v", err)
		}
		if err := DefaultManager.StopReplayBuffer(); err != nil && !isOutputNotRunningError(err) {
			autoLog.Sugar.Errorf("停止 OBS 回放缓冲失败: %v", err)
		}
		if err := DefaultManager.Disconnect(); err != nil {
			autoLog.Sugar.Errorf("断开 OBS WebSocket 失败: %v", err)
		}
	}

	closeProcessWithRetry("obs64.exe")
	closeProcessWithRetry("obs32.exe")
	autoLog.Sugar.Infof("OBS 关闭流程结束")
}

func closeProcessWithRetry(processName string) {
	cmd := exec.Command("taskkill", "/IM", processName)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()

	for index := 0; index < 15; index++ {
		if !isProcessRunning(processName) {
			return
		}
		time.Sleep(time.Second)
	}

	autoLog.Sugar.Warnf("进程 %s 未响应，尝试强制关闭", processName)
	force := exec.Command("taskkill", "/F", "/IM", processName)
	force.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = force.Run()
}

func isProcessRunning(processName string) bool {
	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("IMAGENAME eq %s", processName))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var output bytes.Buffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return false
	}
	return strings.Contains(output.String(), processName)
}
