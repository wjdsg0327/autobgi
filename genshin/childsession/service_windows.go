//go:build windows

package childsession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"auto-bgi/genshin/internal/userpath"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/sessiontask"
)

// 同一宿主同时只允许一次分身重启，避免不同排班相互结束刚启动的实例。
var childOperation = make(chan struct{}, 1)

// StartOneDragon 只替换已连接分身中的 BetterGI，主会话和原神进程均不参与关闭。
func StartOneDragon(ctx context.Context, bgiPath, name string, launch Launcher) error {
	if launch == nil {
		return errors.New("桌面分身启动调度器未配置")
	}
	select {
	case childOperation <- struct{}{}:
		defer func() { <-childOperation }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// 与原神更新互斥，确保已检查的 BetterGI 文件不会被本项目同时覆盖。
	release, err := maintenance.Acquire()
	if err != nil {
		return err
	}
	defer release()
	executable, arguments, err := prepareOneDragon(bgiPath, name)
	if err != nil {
		return err
	}
	identity, err := resolveChildSession(ctx)
	if err != nil {
		return err
	}
	// DLL 已负责连接分身；这里继续等待并固定其唯一的 BetterGI 进程对象。
	previous, err := waitForInitialProcess(ctx, executable, identity)
	if err != nil {
		return err
	}
	defer previous.close()
	if err := stopChildProcess(ctx, previous, identity); err != nil {
		return err
	}
	if err := ensureChildEmpty(ctx, executable, identity); err != nil {
		return err
	}
	// 宿主只处理原生启动；启动前的业务核验仍由本服务拥有。
	var beforeRunCalled atomic.Bool
	request := LaunchRequest{
		SessionID: identity.childID, UserSID: identity.userSID, ExecutablePath: executable,
		WorkingDirectory: filepath.Dir(executable), Arguments: append([]string(nil), arguments...),
		BeforeRun: func() error {
			if err := ensureChildEmpty(ctx, executable, identity); err != nil {
				return err
			}
			if _, _, err := prepareOneDragon(executable, name); err != nil {
				return err
			}
			beforeRunCalled.Store(true)
			return nil
		},
	}
	launchedAt := time.Now()
	if err := launch(ctx, request); err != nil {
		return fmt.Errorf("原分身 BetterGI 已退出，但带参数重新启动失败: %w", err)
	}
	if !beforeRunCalled.Load() {
		return errors.New("桌面分身调度器没有执行启动前核验，不能确认启动安全性")
	}
	// 任务计划返回成功不代表 BetterGI 进程正确，必须重新读取新进程的实际身份和参数。
	if err := confirmFreshProcess(ctx, executable, identity, arguments, launchedAt); err != nil {
		return fmt.Errorf("桌面分身启动请求已提交，但新 BetterGI 未通过核验: %w", err)
	}
	return nil
}

// prepareOneDragon 在结束旧实例前验证程序、配置名称、配置文件和独立 argv。
func prepareOneDragon(bgiPath, name string) (string, []string, error) {
	executable, err := canonicalExecutable(bgiPath)
	if err != nil {
		return "", nil, err
	}
	name, _, err = sessiontask.NormalizeTargets(sessiontask.OneDragon, name, nil)
	if err != nil {
		return "", nil, err
	}
	configPath, err := userpath.Path(filepath.Dir(executable), "OneDragon", name+".json")
	if err != nil {
		return "", nil, fmt.Errorf("定位分身一条龙配置失败: %w", err)
	}
	configInfo, err := os.Stat(configPath)
	if err != nil || !configInfo.Mode().IsRegular() {
		if err == nil {
			err = errors.New("配置不是普通文件")
		}
		return "", nil, fmt.Errorf("一条龙配置不可用 [%s]: %w", configPath, err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil || !json.Valid(data) {
		if err == nil {
			err = errors.New("配置不是有效 JSON")
		}
		return "", nil, fmt.Errorf("读取一条龙配置失败 [%s]: %w", configPath, err)
	}
	arguments, err := sessiontask.Arguments(sessiontask.OneDragon, filepath.Dir(executable), name, nil, nil)
	if err != nil {
		return "", nil, err
	}
	// 使用 BetterGI 原生实例标记拼写，避免与原生分身启动参数产生差异。
	return executable, append([]string{"--instance", "childSession"}, arguments...), nil
}

// waitForInitialProcess 等待分身自身初始化，未出现或出现多个目标都不会执行关闭。
func waitForInitialProcess(ctx context.Context, executable string, identity sessionIdentity) (childProcess, error) {
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := validateChildSession(ctx, identity); err != nil {
			return childProcess{}, err
		}
		processes, err := findChildProcesses(ctx, executable, identity)
		if err != nil {
			return childProcess{}, err
		}
		if len(processes) == 1 {
			return processes[0], nil
		}
		closeProcesses(processes)
		if len(processes) > 1 {
			return childProcess{}, errors.New("桌面分身中发现多个同路径 BetterGI 进程，已拒绝自动重启")
		}
		select {
		case <-ctx.Done():
			return childProcess{}, ctx.Err()
		case <-deadline.C:
			return childProcess{}, errors.New("已连接分身，但未发现可安全重启的 BetterGI 分身进程")
		case <-ticker.C:
		}
	}
}

// ensureChildEmpty 在启动前拒绝已经复活的 BetterGI，防止参数被旧单实例吞掉。
func ensureChildEmpty(ctx context.Context, executable string, identity sessionIdentity) error {
	if err := validateChildSession(ctx, identity); err != nil {
		return err
	}
	processes, err := findChildProcesses(ctx, executable, identity)
	if err != nil {
		return err
	}
	defer closeProcesses(processes)
	if len(processes) != 0 {
		return errors.New("桌面分身中的 BetterGI 已被其他操作重新启动，本次任务不再继续")
	}
	return nil
}

// confirmFreshProcess 观察新进程持续存活，且要求会话、账号、路径和完整参数都匹配。
func confirmFreshProcess(ctx context.Context, executable string, identity sessionIdentity, arguments []string, launchedAt time.Time) error {
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var candidatePID uint32
	var candidateCreated, observedAt time.Time
	for {
		if err := validateChildSession(ctx, identity); err != nil {
			return err
		}
		processes, err := findChildProcesses(ctx, executable, identity)
		if err != nil {
			return err
		}
		matched := len(processes) == 1 && launchedArgumentsMatch(processes[0], arguments, launchedAt)
		if matched {
			process := processes[0]
			if candidatePID != process.pid || !candidateCreated.Equal(process.createdAt) {
				candidatePID, candidateCreated, observedAt = process.pid, process.createdAt, time.Now()
			}
		} else {
			candidatePID, candidateCreated, observedAt = 0, time.Time{}, time.Time{}
		}
		closeProcesses(processes)
		if len(processes) > 1 {
			return errors.New("启动后出现多个 BetterGI 分身进程，不能确认目标")
		}
		if len(processes) == 1 && !matched {
			return errors.New("启动后的 BetterGI 分身不是本次指定的一条龙进程")
		}
		if matched && time.Since(observedAt) >= time.Second {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("等待带一条龙参数的 BetterGI 分身进程超时")
		case <-ticker.C:
		}
	}
}
