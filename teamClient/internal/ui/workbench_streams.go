package ui

import (
	"context"
	"image"
	"math"
	"strings"
	"sync"

	"auto-bgi/teamClient/internal/gateway"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// submitThumbnail 以覆盖旧图的单槽缓冲合并高频回调，最多保留一个待执行界面投递。
func (w *Workbench) submitThumbnail(thumb *thumbnail, picture image.Image) {
	if picture == nil || picture.Bounds().Empty() || w.closed.Load() {
		return
	}
	thumb.mu.Lock()
	thumb.latest = picture
	if thumb.scheduled {
		thumb.mu.Unlock()
		return
	}
	thumb.scheduled = true
	thumb.mu.Unlock()
	w.post(func() {
		thumb.mu.Lock()
		latest := thumb.latest
		thumb.latest = nil
		thumb.scheduled = false
		thumb.mu.Unlock()
		if latest == nil || latest.Bounds().Empty() {
			return
		}
		thumb.bitmap.Update(latest)
		thumb.available.Set(true)
	})
}

// screenshot 通过服务直连获取单帧，后台解码结果只交给界面画布更新。
func (w *Workbench) screenshot(id string) {
	thumb := w.thumb(id)
	w.job(func(ctx context.Context) {
		_, picture, err := w.service.Screenshot(ctx, id)
		if err != nil {
			w.post(func() { w.notice.Set(err.Error()) })
			return
		}
		w.submitThumbnail(thumb, picture)
	})
}

// startPreview 为显式开启且可见的卡片创建订阅，订阅关闭由外部工作者完成。
func (w *Workbench) startPreview(id string) {
	if _, exists := w.previews[id]; exists || !w.node(id).Enabled {
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	owner := &previewSubscription{cancel: cancel}
	w.previews[id] = owner
	thumb := w.thumb(id)
	thumb.active.Set(true)
	w.job(func(context.Context) {
		defer cancel()
		subscription, err := w.service.StartMJPEG(ctx, id, "balanced", 5, func(frame gateway.MJPEGFrame) {
			if ctx.Err() == nil {
				w.submitThumbnail(thumb, frame.Image)
			}
		})
		if err == nil {
			select {
			case <-ctx.Done():
			case <-subscription.Done():
			}
			// 当前协程不是帧回调，因此可以安全等待订阅读者完成。
			err = subscription.Close()
		}
		if ctx.Err() == nil {
			w.post(func() {
				w.finishPreview(id, owner, err)
			})
		}
	})
}

// previewSubscription 用稳定身份区分同一节点前后两次订阅，取消函数本身不可比较。
type previewSubscription struct{ cancel context.CancelFunc }

// finishPreview 仅结束仍属于自己的订阅，迟到的结束投递不能取消新建订阅。
func (w *Workbench) finishPreview(id string, owner *previewSubscription, err error) {
	if w.previews[id] != owner {
		return
	}
	w.stopPreview(id)
	if err != nil {
		w.notice.Set("预览结束：" + err.Error())
	}
}

// stopPreview 仅取消不等待，虚拟卡片卸载和视图切换不会卡住界面。
func (w *Workbench) stopPreview(id string) {
	if owner, exists := w.previews[id]; exists {
		owner.cancel()
		delete(w.previews, id)
	}
	if thumb := w.thumbs[id]; thumb != nil {
		thumb.active.Set(false)
	}
}

// stopPreviews 在切换视图、关闭总开关或离开节点页时停止所有缩略流。
func (w *Workbench) stopPreviews() {
	for id := range w.previews {
		w.stopPreview(id)
	}
}

// logBuffer 对后台日志做容量和单行限长约束，并合并刷新请求。
type logBuffer struct {
	mu        sync.Mutex
	lines     []string
	file      string
	scheduled bool
}

// renderLogs 在独立分页中铺满剩余高度，订阅与缓冲仍沿用原生命周期。
func (w *Workbench) renderLogs() {
	mygoui.Badge(w.logFile).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(5, 8), s.Background(workbenchCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.TextMuted)).Tooltip(w.logFile)
	mygoui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		mygoui.Switch(w.logEnabled, "实时订阅").Style(s.FontSize(11)).Label("实时订阅")
		mygoui.Switch(w.logAuto, "自动滚动").Style(s.FontSize(11)).Label("自动滚动")
		mygoui.Spacer()
		mygoui.Button("清空").Style(compactButtonStyle()).Label("清空日志").OnClick(func() {
			if buffer := w.logBuffer; buffer != nil {
				buffer.mu.Lock()
				buffer.lines = nil
				buffer.mu.Unlock()
			}
			w.logText.Set("")
		})
	})
	mygoui.ScrollView().TrackScroll(w.logScroll).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(workbenchPreview), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(10), s.Radius(8), s.Font("Consolas"), s.TextColor(s.Hex("#d6e4ff"))).Label("实时日志内容").Children(func() {
		mygoui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			mygoui.Show(func() bool { return w.logText.Get() == "" }, func() {
				mygoui.Text("等待日志订阅…").Style(s.FontSize(11), s.TextColor(s.Hex("#94a3b8")))
			})
			mygoui.Text(w.logText).Style(s.Width(s.Fill), s.FontSize(11))
		})
	})
}

// restartLogs 先取消旧节点日志，再让新订阅独立完成关闭链路。
func (w *Workbench) restartLogs() {
	if w.logCancel != nil {
		w.logCancel()
		w.logCancel = nil
	}
	w.logGeneration++
	generation, id := w.logGeneration, w.focused.Peek()
	w.logText.Set("")
	w.logFile.Set("尚未订阅")
	w.logBuffer = nil
	if !w.logEnabled.Peek() || id == "" {
		return
	}
	ctx, cancel := context.WithCancel(w.ctx)
	w.logCancel = cancel
	buffer := &logBuffer{}
	w.logBuffer = buffer
	w.logFile.Set("正在连接日志…")
	w.job(func(context.Context) {
		defer cancel()
		subscription, err := w.service.SubscribeLogs(ctx, id, 500, func(line gateway.LogLine) {
			if ctx.Err() != nil {
				return
			}
			w.submitLog(buffer, generation, line)
		})
		if err == nil {
			select {
			case <-ctx.Done():
			case <-subscription.Done():
			}
			// 等待关闭位于订阅所有者协程，日志回调只负责写入有界缓冲。
			err = subscription.Close()
		}
		if ctx.Err() == nil {
			w.post(func() {
				if generation != w.logGeneration {
					return
				}
				w.logEnabled.Set(false)
				if err != nil {
					w.notice.Set("日志结束：" + err.Error())
				}
			})
		}
	})
}

// submitLog 在后台累积有界文本，在单个界面投递中刷新当前节点。
func (w *Workbench) submitLog(buffer *logBuffer, generation int, line gateway.LogLine) {
	text := line.Text
	if len(text) > 4096 {
		text = string([]rune(text)[:min(1024, len([]rune(text)))]) + "…"
	}
	buffer.mu.Lock()
	buffer.file = line.FileName
	if len(buffer.lines) == 500 {
		copy(buffer.lines, buffer.lines[1:])
		buffer.lines[499] = text
	} else {
		buffer.lines = append(buffer.lines, text)
	}
	if buffer.scheduled {
		buffer.mu.Unlock()
		return
	}
	buffer.scheduled = true
	buffer.mu.Unlock()
	w.post(func() {
		buffer.mu.Lock()
		value, file := strings.Join(buffer.lines, "\n"), buffer.file
		buffer.scheduled = false
		buffer.mu.Unlock()
		if generation != w.logGeneration {
			return
		}
		w.logText.Set(value)
		w.logFile.Set("当前文件：" + file)
		if w.logAuto.Peek() {
			w.logScroll.ScrollTo(0, math.MaxFloat32)
		}
	})
}
