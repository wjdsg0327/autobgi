package genshinservice

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"auto-bgi/genshin/update"
)

// HelperEngine runs the embedded updater. Cancellation is cooperative: never kill
// a process that may be committing files, and never return before Wait completes.
type HelperEngine struct {
	// EnsureHelper is supplied by the host that embeds the updater executable.
	EnsureHelper func(executable string) (string, error)
	// Logf 是可选的宿主日志回调。
	Logf func(format string, args ...any)
}

func (HelperEngine) RecoveryRequired(req Request) bool {
	return (GoEngine{}).RecoveryRequired(req)
}

func (HelperEngine) Validate(req Request) (Request, error) {
	return (GoEngine{}).Validate(req)
}

func (e HelperEngine) Run(ctx context.Context, req Request, report func(Progress)) error {
	if e.EnsureHelper == nil {
		return errors.New("未配置更新助手释放函数")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	helper, err := e.EnsureHelper(executable)
	if err != nil {
		return err
	}
	return runHelper(ctx, helper, nil, req, report, e.Logf)
}

// prefix is used by subprocess tests; production always invokes the embedded PE.
func runHelper(ctx context.Context, helper string, prefix []string, req Request, report func(Progress), logs ...func(string, ...any)) error {
	var logf func(string, ...any)
	if len(logs) > 0 {
		logf = logs[0]
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	directory, err := os.MkdirTemp("", "abgi-genshin-cancel-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	cancelFile := filepath.Join(directory, "cancel")
	// 按实际启动来源显式传入开关，手动网页更新不会额外创建桌面窗口。
	args := append(append([]string{}, prefix...), "genshin-update", "--game-dir", req.GameDir, "--game-exe", req.GameExe, "--region", req.Region, "--cancel-file", cancelFile, fmt.Sprintf("--progress-window=%t", req.nativeProgress))
	if logf != nil {
		logf("原神更新助手启动参数: gameDir=%q gameExe=%q region=%q action=%q progressWindow=%t", req.GameDir, req.GameExe, req.Region, req.Action, req.nativeProgress)
	}
	// 正式更新继续使用原参数，预下载显式选择缓存模式。
	message := "原神更新完成"
	if req.Action == ActionPreload {
		args = append(args, "--action=preload")
		message = "原神预下载完成"
	}
	cmd := exec.Command(helper, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	cancellation := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			// A unique, private directory prevents another task's stale signal cancelling us.
			cancellation <- os.WriteFile(cancelFile, []byte("cancel\n"), 0600)
		case <-exited:
			cancellation <- nil
		}
	}()
	waited := false
	defer func() {
		if !waited {
			// A reporting panic still has to stop and reap the writer before the
			// service's recovery handler can release maintenance.
			_ = os.WriteFile(cancelFile, []byte("cancel\n"), 0600)
			_, _ = io.Copy(io.Discard, stdout)
			_ = cmd.Wait()
			close(exited)
			<-cancellation
		}
	}()
	var protocolErr error
	var result *genshinupdate.Result
	resultSeen := false
	lastStage := ""
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		var event struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			protocolErr = fmt.Errorf("更新助手返回无效 NDJSON: %w", err)
			continue
		}
		switch event.Type {
		case "progress":
			var p genshinupdate.Progress
			if err := json.Unmarshal(event.Data, &p); err != nil {
				protocolErr = err
				continue
			}
			percent := map[string]float64{"checking": 1, "planning": 3, "downloading": 5, "verifying": 87, "committing": 90, "completed": 99}[p.Stage]
			if p.Stage == "downloading" && p.DownloadBytes > 0 {
				percent += 80 * float64(p.DownloadedBytes) / float64(p.DownloadBytes)
			}
			if p.Stage == "committing" && p.TotalFiles > 0 {
				percent += 9 * float64(p.CompletedFiles) / float64(p.TotalFiles)
			}
			if logf != nil && p.Stage != lastStage {
				logf("原神更新助手进度: stage=%q message=%q", p.Stage, p.Message)
				lastStage = p.Stage
			}
			report(Progress{Stage: p.Stage, Message: p.Message, Progress: percent, CurrentFile: p.CurrentFile, DownloadedBytes: p.DownloadedBytes, DownloadBytes: p.DownloadBytes, CompletedFiles: p.CompletedFiles, TotalFiles: p.TotalFiles})
		case "result":
			if resultSeen {
				protocolErr = errors.New("更新助手返回重复终态")
				continue
			}
			resultSeen = true
			var value genshinupdate.Result
			if err := json.Unmarshal(event.Data, &value); err != nil {
				protocolErr = err
			} else {
				if logf != nil {
					logf("原神更新助手结果: status=%q currentVersion=%q latestVersion=%q updateAvailable=%t updatedFiles=%d preDownloadCompleted=%t recoveryRequired=%t error=%q", value.Status, value.CurrentVersion, value.LatestVersion, value.UpdateAvailable, value.UpdatedFiles, value.PreDownloadCompleted, value.RecoveryRequired, value.Error)
				}
				if value.Status != "completed" && value.Status != "cancelled" && value.Status != "failed" {
					protocolErr = errors.New("更新助手返回无效终态")
				} else if value.Status == "completed" && (value.LatestVersion == "" || value.RecoveryRequired) {
					protocolErr = errors.New("更新助手完成结果缺少目标版本或仍需恢复")
				} else {
					result = &value
				}
			}
		case "error":
			var message string
			if err := json.Unmarshal(event.Data, &message); err != nil {
				protocolErr = err
			} else {
				protocolErr = errors.New(message)
			}
		default:
			protocolErr = fmt.Errorf("更新助手返回未知事件: %s", event.Type)
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		_ = os.WriteFile(cancelFile, []byte("cancel\n"), 0600)
		// Drain after a scanner limit/error so a full stdout pipe cannot stall Wait.
		_, _ = io.Copy(io.Discard, stdout)
	}
	// Even malformed output or cancellation must not release maintenance early.
	waitErr := cmd.Wait()
	close(exited)
	cancelErr := <-cancellation
	waited = true
	if cancelErr != nil {
		return fmt.Errorf("发送安全取消信号失败（助手已退出）: %w", cancelErr)
	}
	if scanErr != nil {
		return fmt.Errorf("读取更新助手输出失败: %w", scanErr)
	}
	if result != nil && result.Status == "cancelled" {
		return context.Canceled
	}
	if result != nil && result.Status == "failed" {
		// 预下载助手已在终态中给出操作和失败原因。
		if req.Action == ActionPreload {
			return errors.New(result.Error)
		}
		return fmt.Errorf("更新助手执行失败: %s", result.Error)
	}
	if ctx.Err() != nil && result == nil {
		return ctx.Err()
	}
	if protocolErr != nil {
		return protocolErr
	}
	if waitErr != nil {
		return fmt.Errorf("更新助手退出失败: %w: %s", waitErr, stderr.String())
	}
	if result == nil {
		return errors.New("更新助手未返回完成结果")
	}
	report(Progress{Stage: "completed", Message: message, Progress: 100, TargetVersion: result.LatestVersion, DownloadedBytes: result.DownloadedBytes, DownloadBytes: result.DownloadBytes, CompletedFiles: result.UpdatedFiles})
	return nil
}
