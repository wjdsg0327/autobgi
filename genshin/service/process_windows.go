//go:build windows

package genshinservice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WindowsProcesses stops only named processes in ABGI's interactive session.
// Enumeration/permission failures abort the update rather than risking live game files.
type WindowsProcesses struct{}

type updateProcess struct {
	pid  uint32
	name string
}

func (WindowsProcesses) Stop(ctx context.Context, _ string) error {
	var session uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &session); err != nil {
		return fmt.Errorf("读取当前会话: %w", err)
	}
	// Re-enumerate after shutdown to catch a launcher or BetterGI relaunching the game.
	for pass := 0; pass < 4; pass++ {
		processes, err := sessionUpdateProcesses(ctx, session)
		if err != nil {
			return err
		}
		if len(processes) == 0 {
			return nil
		}
		if pass == 3 {
			return fmt.Errorf("游戏或 BetterGI 在关闭后重新启动，请先停止自动启动任务")
		}
		sort.SliceStable(processes, func(i, j int) bool {
			return updateProcessPriority(processes[i].name) < updateProcessPriority(processes[j].name)
		})
		for _, process := range processes {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := stopPID(ctx, process.pid, process.name); err != nil {
				return err
			}
		}
	}
	return nil
}

func sessionUpdateProcesses(ctx context.Context, session uint32) ([]updateProcess, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("枚举游戏进程: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	var processes []updateProcess
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := windows.UTF16ToString(entry.ExeFile[:])
		if isUpdateProcess(name) {
			var candidateSession uint32
			queryErr := windows.ProcessIdToSessionId(entry.ProcessID, &candidateSession)
			if queryErr != nil && queryErr != windows.ERROR_INVALID_PARAMETER {
				return nil, fmt.Errorf("读取 %s 会话: %w", name, queryErr)
			}
			if queryErr == nil && candidateSession == session {
				processes = append(processes, updateProcess{entry.ProcessID, name})
			}
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, fmt.Errorf("枚举游戏进程: %w", err)
	}
	return processes, nil
}

func updateProcessPriority(name string) int {
	switch strings.ToLower(name) {
	case "bettergi.exe":
		return 0
	case "hyp.exe":
		return 1
	default:
		return 2
	}
}

func isUpdateProcess(name string) bool {
	for _, target := range []string{"BetterGI.exe", "YuanShen.exe", "GenshinImpact.exe", "HYP.exe"} {
		if strings.EqualFold(name, target) {
			return true
		}
	}
	return false
}

func stopPID(ctx context.Context, pid uint32, name string) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err == windows.ERROR_INVALID_PARAMETER {
		return nil
	} // Process already exited.
	if err != nil {
		return fmt.Errorf("关闭 %s (PID %d)，请检查权限: %w", name, pid, err)
	}
	defer windows.CloseHandle(handle)
	// A process may exit after enumeration and its PID may be reused. Check the live handle.
	var image [32768]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(handle, 0, &image[0], &size); err != nil {
		if state, _ := windows.WaitForSingleObject(handle, 0); state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return fmt.Errorf("核对 %s 进程身份: %w", name, err)
	}
	if !strings.EqualFold(filepath.Base(windows.UTF16ToString(image[:size])), name) {
		return nil
	}
	if err := windows.TerminateProcess(handle, 0); err != nil {
		if state, _ := windows.WaitForSingleObject(handle, 0); state != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("关闭 %s: %w", name, err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		state, err := windows.WaitForSingleObject(handle, 100)
		if err != nil {
			return err
		}
		if state == windows.WAIT_OBJECT_0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return fmt.Errorf("等待 %s 退出超时", name)
}
