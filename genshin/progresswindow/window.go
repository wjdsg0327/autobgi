// Package progresswindow 仅展示更新进度，不拥有更新任务的取消和关机权限。
package progresswindow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	genshinupdate "auto-bgi/genshin/update"
)

// Window 保存线程安全的显示快照；界面关闭不改变后台工作状态。
type Window struct {
	mu           sync.Mutex
	progress     genshinupdate.Progress
	terminal     string
	finished     bool
	succeeded    bool
	lastPosition int
	done         chan struct{}
}

// Report 只更新内存，不等待界面消息循环，避免阻塞下载和文件提交。
func (w *Window) Report(p genshinupdate.Progress) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.finished {
		w.progress = p
	}
}

// Finish 短暂显示真实终态后自动结束；最长只等待三秒，不等待用户确认。
func (w *Window) Finish(result genshinupdate.Result, err error) {
	w.mu.Lock()
	if !w.finished {
		w.finished = true
		switch {
		case result.Status == "cancelled" || errors.Is(err, context.Canceled):
			w.terminal = "更新已取消"
		case err != nil:
			w.terminal = "更新失败：" + err.Error()
		case result.Status == "completed" && !result.RecoveryRequired:
			w.terminal = "更新完成"
			w.succeeded = true
		default:
			w.terminal = "更新未完成"
			if result.Error != "" {
				w.terminal += "：" + result.Error
			}
		}
	}
	w.mu.Unlock()
	select {
	case <-w.done:
	case <-time.After(3 * time.Second):
		// 即使窗口线程异常，更新结果与原有关机流程也必须继续。
	}
}

type view struct {
	stage, detail, counts string
	position              int
	determinate, finished bool
}

// snapshot 按真实阶段和已下载数据计算预估进度，本地复用不会被算作网络下载。
func (w *Window) snapshot() view {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.progress
	stage := map[string]string{"checking": "检查版本", "planning": "分析本地资源", "downloading": "下载资源", "verifying": "校验资源", "committing": "提交更新", "completed": "更新收尾"}[p.Stage]
	if stage == "" {
		stage = "准备更新"
	}
	v := view{stage: stage, detail: strings.ReplaceAll(p.Message+"\r\n"+p.CurrentFile, "\x00", "�"), finished: w.finished}
	if p.DownloadBytes > 0 {
		// 清单提供的是包含本地复用的资源上限，不能声称它是实际网络下载总量。
		v.counts = fmt.Sprintf("已下载 %.2f MiB；资源预估上限 %.2f MiB", float64(p.DownloadedBytes)/(1<<20), float64(p.DownloadBytes)/(1<<20))
	}
	if p.TotalFiles > 0 {
		v.counts += fmt.Sprintf("    文件 %d / %d", p.CompletedFiles, p.TotalFiles)
	}
	position, known := map[string]int{"checking": 10, "planning": 30, "downloading": 50, "verifying": 870, "committing": 900, "completed": 990}[p.Stage]
	if p.Stage == "downloading" && p.DownloadBytes > 0 {
		position += int(800 * max(0, min(1, float64(p.DownloadedBytes)/float64(p.DownloadBytes))))
	}
	if p.Stage == "committing" && p.TotalFiles > 0 {
		position += int(90 * max(0, min(1, float64(p.CompletedFiles)/float64(p.TotalFiles))))
	}
	// 阶段切换不回退进度；只有明确成功的最终结果才能显示 100%。
	position = max(w.lastPosition, min(990, position))
	w.lastPosition = position
	v.position, v.determinate = position, known
	if known {
		v.stage += fmt.Sprintf(" · %.1f%%（预估）", float64(position)/10)
	}
	if w.finished {
		v.stage = strings.ReplaceAll(w.terminal, "\x00", "�")
		v.determinate = true
		if w.succeeded {
			v.position = 1000
			v.stage += " · 100.0%"
		}
	}
	return v
}
