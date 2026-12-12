package ui

import (
	"context"
	"fmt"
	"image"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"auto-bgi/teamClient/internal/gateway"
	"auto-bgi/teamClient/internal/store"
	s "github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
)

// Workbench 将主工作台状态与后台任务所有权集中管理，所有信号仅由界面线程修改。
type Workbench struct {
	service                               *gateway.ClientService
	remote                                func(string, string) error
	ctx                                   context.Context
	cancel                                context.CancelFunc
	ui                                    *mygoui.Context
	icon                                  *mygoui.Bitmap
	mu                                    sync.Mutex
	wg                                    sync.WaitGroup
	closed                                atomic.Bool
	done                                  chan struct{}
	refreshBusy                           atomic.Bool
	nodes                                 *mygoui.Signal[[]store.View]
	runtime                               *mygoui.Signal[map[string]gateway.RuntimeStatus]
	search, filter, page, focused, notice *mygoui.Signal[string]
	list, dark, live, batch               *mygoui.Signal[bool]
	inspectorTab                          *mygoui.Signal[int]
	selected                              *mygoui.Set[string]
	edit, deleting                        *mygoui.Signal[*store.View]
	thumbs                                map[string]*thumbnail
	previews                              map[string]*previewSubscription
	catalog                               *mygoui.Signal[gateway.Catalog]
	hotkeys                               *mygoui.Signal[gateway.HotKeyCatalog]
	scripts                               *mygoui.Signal[[]gateway.ManagedScript]
	compatibility                         *mygoui.Signal[gateway.BatchCompatibility]
	results                               *mygoui.Signal[*gateway.BatchActionResponse]
	batchGeneration                       int
	logEnabled, logAuto                   *mygoui.Signal[bool]
	logText, logFile                      *mygoui.Signal[string]
	logScroll                             *mygoui.ScrollState
	logCancel                             context.CancelFunc
	logGeneration                         int
	logBuffer                             *logBuffer
	iceDefault                            *mygoui.Signal[bool]
	iceRows                               *mygoui.Signal[[]*iceEditor]
	themeGeneration                       int
}

// NewWorkbench 只读取本地快照；远端检测与订阅在原生视图挂载后才开始。
func NewWorkbench(service *gateway.ClientService, remote func(string, string) error) *Workbench {
	ctx, cancel := context.WithCancel(context.Background())
	nodes, err := service.ListNodes()
	w := &Workbench{service: service, remote: remote, ctx: ctx, cancel: cancel, done: make(chan struct{}),
		nodes: mygoui.NewSignalFunc(nodes, nil), runtime: mygoui.NewSignalFunc(map[string]gateway.RuntimeStatus{}, nil),
		search: mygoui.NewSignal(""), filter: mygoui.NewSignal("全部"), page: mygoui.NewSignal("nodes"), focused: mygoui.NewSignal(""), notice: mygoui.NewSignal(""),
		list: mygoui.NewSignal(false), dark: mygoui.NewSignal(true), live: mygoui.NewSignal(false), batch: mygoui.NewSignal(false), selected: mygoui.NewSet[string](), inspectorTab: mygoui.NewSignal(0),
		edit: mygoui.NewSignal[*store.View](nil), deleting: mygoui.NewSignal[*store.View](nil), thumbs: map[string]*thumbnail{}, previews: map[string]*previewSubscription{},
		catalog: mygoui.NewSignalFunc(gateway.Catalog{}, nil), hotkeys: mygoui.NewSignalFunc(gateway.HotKeyCatalog{}, nil), scripts: mygoui.NewSignalFunc([]gateway.ManagedScript{}, nil),
		compatibility: mygoui.NewSignalFunc(gateway.BatchCompatibility{}, nil), results: mygoui.NewSignal[*gateway.BatchActionResponse](nil),
		logEnabled: mygoui.NewSignal(false), logAuto: mygoui.NewSignal(true), logText: mygoui.NewSignal(""), logFile: mygoui.NewSignal("尚未订阅"), logScroll: mygoui.NewScrollState(),
		iceDefault: mygoui.NewSignal(true), iceRows: mygoui.NewSignalFunc([]*iceEditor{}, nil)}
	if err != nil {
		w.notice.Set(err.Error())
	}
	if len(nodes) > 0 {
		w.focused.Set(nodes[0].ID)
	}
	w.loadICE()
	return w
}

// View 返回纯 Go 原生内容，可直接挂入 mygo.WindowOptions.Content。
func (w *Workbench) View() *mygoui.Content { return mygoui.View(w.render) }

// Close 在关闭门禁内取消所有任务，再等待任务退出；后台任务从不等待界面投递执行。
func (w *Workbench) Close() {
	w.mu.Lock()
	if w.closed.Swap(true) {
		w.mu.Unlock()
		<-w.done
		return
	}
	w.cancel()
	w.mu.Unlock()
	w.wg.Wait()
	close(w.done)
}

// job 与 Close 共用登记门禁，避免 Wait 与 Add 竞争。
func (w *Workbench) job(run func(context.Context)) {
	w.mu.Lock()
	if w.closed.Load() {
		w.mu.Unlock()
		return
	}
	w.wg.Add(1)
	w.mu.Unlock()
	go func() { defer w.wg.Done(); run(w.ctx) }()
}

// post 是后台回到界面线程的唯一入口，退出后的排队更新被安全丢弃。
func (w *Workbench) post(update func()) {
	if w.closed.Load() || w.ui == nil {
		return
	}
	w.ui.Post(func() {
		if !w.closed.Load() {
			update()
		}
	})
}

// render 构建固定导航、弹性节点视口和独立滚动的上下文检查器。
func (w *Workbench) render() {
	w.ui = mygoui.Current()
	w.ui.SetTheme(workbenchTheme(w.dark.Peek()))
	mygoui.OnCleanup(w.cancel)
	mygoui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Gap(0)).Label("团酱三栏工作台").Children(func() {
		w.renderRail()
		mygoui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(240), s.Height(s.Fill), s.Padding(16), s.Gap(10)).Label("节点视口").Children(func() {
			mygoui.Show(func() bool { return w.page.Get() == "nodes" }, w.renderNodes, w.renderICE)
			mygoui.Show(func() bool { return w.notice.Get() != "" }, func() { mygoui.Text(w.notice).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)) })
		})
		mygoui.Column().Style(s.Width(func() float32 {
			if w.ui.Size().Get().Width < 1250 {
				return 340
			}
			return 350
		}), s.NoShrink(true), s.Height(s.Fill), s.Background(workbenchPanel), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border), s.Padding(12), s.Gap(10)).Label("上下文检查器").Children(w.renderInspector)
	})
	w.renderDialogs()
	mygoui.Watch(w.focused.Get, func(id, _ string) { w.loadInspector(id); w.restartLogs() })
	mygoui.Watch(w.logEnabled.Get, func(bool, bool) { w.restartLogs() })
	mygoui.Watch(w.selectionSignature, func(string, string) { w.loadCompatibility() })
	mygoui.Watch(w.list.Get, func(bool, bool) { w.stopPreviews() })
	mygoui.Watch(w.live.Get, func(on, _ bool) {
		if !on {
			w.stopPreviews()
		}
	})
	w.loadInspector(w.focused.Peek())
	w.refresh()
	w.scheduleRefresh()
}

// renderRail 用固定品牌导航轨和微卡片概览保留稳定的视觉锚点。
func (w *Workbench) renderRail() {
	mygoui.Column().Style(s.Width(216), s.NoShrink(true), s.Height(s.Fill), s.Padding(16, 14), s.Gap(12), s.Background(workbenchPanel), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Label("集群导航").Children(func() {
		mygoui.Row().Style(s.Gap(9), s.Align(s.Center), s.Padding(8, 0, 18)).Children(func() {
			if w.icon != nil {
				mygoui.Image(w.icon).Fit(mygoui.Contain).Style(s.Width(32), s.Height(32), s.Radius(8), s.Overflow(s.Clip))
			}
			mygoui.Column().Style(s.Gap(4)).Children(func() {
				mygoui.Text("ABGI 团酱").Style(s.FontSize(17), s.FontWeight(s.Bold))
				mygoui.Text("多节点集群工作台").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
		w.railNavigation("nodes", "节点工作台")
		w.railNavigation("ice", "ICE / P2P 设置")
		mygoui.Text("集群概览").Style(s.Padding(14, 2, 0), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		for _, pair := range [][]string{{"总节点", "在线"}, {"离线", "鉴权失败"}} {
			mygoui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, status := range pair {
					w.railStatistic(status)
				}
			})
		}
		mygoui.Spacer()
		mygoui.PrimaryButton("+ 添加节点").Style(s.Width(s.Fill), s.Height(36)).OnClick(func() { w.edit.Set(&store.View{Enabled: true}) })
		mygoui.Button("全部检测").Style(s.Width(s.Fill), s.Height(34)).OnClick(w.refresh)
		mygoui.Button(func() string {
			if w.dark.Get() {
				return "切换浅色"
			}
			return "切换深色"
		}).Style(s.Width(s.Fill), compactButtonStyle(), s.Background(s.Transparent)).Label("主题切换").OnClick(w.toggleTheme)
		mygoui.Text("每 5 秒自动刷新 · 预览按需开启").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// railNavigation 使用左侧指示条和选中边界区分页面入口与普通操作。
func (w *Workbench) railNavigation(page, label string) {
	mygoui.Button("").Label(label).Style(s.Width(s.Fill), s.Height(42), s.Padding(0), s.Justify(s.Start), s.Dynamic(func() s.Attr {
		if w.page.Get() == page {
			return s.Of(s.Background(s.Palette.Accent.Alpha(0.13)), s.BorderColor(s.Palette.Accent.Alpha(0.45)))
		}
		return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent))
	})).OnClick(func() {
		if page != "nodes" {
			w.stopPreviews()
		}
		w.page.Set(page)
	}).Children(func() {
		mygoui.Box().Style(s.Width(3), s.Height(20), s.Radius(2), s.Background(func() s.Color {
			if w.page.Get() == page {
				return s.Palette.Accent
			}
			return s.Transparent
		}))
		mygoui.Text(label).Style(s.Padding(0, 10), s.FontWeight(s.Semibold))
	})
}

// railStatistic 每格保留状态圆点、短标签和突出数字。
func (w *Workbench) railStatistic(status string) {
	color := s.Palette.Accent
	if status == "在线" {
		color = s.Palette.Success
	}
	if status == "离线" {
		color = s.Palette.TextMuted
	}
	if status == "鉴权失败" {
		color = s.Palette.Danger
	}
	mygoui.Column().Style(cardStyle(), s.Radius(8), s.Width(0), s.Grow(1), s.Padding(9), s.Gap(7)).Children(func() {
		mygoui.Text("● "+status).Style(s.FontSize(10), s.TextColor(color), s.SingleLine(true))
		mygoui.Text(func() string {
			count := 0
			for _, node := range w.nodes.Get() {
				if status == "总节点" || statusName(node.ConnectionStatus) == status {
					count++
				}
			}
			return fmt.Sprint(count)
		}).Style(s.FontSize(24), s.FontWeight(s.Bold))
	})
}

// scheduleRefresh 使用界面计时器，关闭后的回调不再登记后台任务。
func (w *Workbench) scheduleRefresh() {
	w.ui.After(5*time.Second, func() {
		if !w.closed.Load() && w.ctx.Err() == nil {
			w.refresh()
			w.scheduleRefresh()
		}
	})
}

// refresh 限制同时检测数量并合并重复刷新，网络等待不会阻塞界面。
func (w *Workbench) refresh() {
	if !w.refreshBusy.CompareAndSwap(false, true) {
		return
	}
	nodes := append([]store.View(nil), w.nodes.Peek()...)
	w.job(func(ctx context.Context) {
		defer w.refreshBusy.Store(false)
		limit := make(chan struct{}, 6)
		var waits sync.WaitGroup
		for _, node := range nodes {
			if !node.Enabled {
				continue
			}
			select {
			case limit <- struct{}{}:
			case <-ctx.Done():
				waits.Wait()
				return
			}
			waits.Add(1)
			go func() { defer waits.Done(); defer func() { <-limit }(); w.checkNode(ctx, node.ID) }()
		}
		waits.Wait()
	})
}

// checkNode 先刷新连通状态，仅对在线节点读取运行详情。
func (w *Workbench) checkNode(ctx context.Context, id string) {
	_, view, err := w.service.TestNode(ctx, id)
	if view.ID != "" {
		w.post(func() { w.replaceNode(view) })
	}
	if err != nil {
		return
	}
	value, err := w.service.RuntimeStatus(ctx, id)
	if err == nil {
		w.post(func() {
			// 删除后的迟到检测结果不能重新建立该节点的运行状态。
			if w.node(id).ID == "" {
				return
			}
			values := make(map[string]gateway.RuntimeStatus, len(w.runtime.Peek())+1)
			for key, item := range w.runtime.Peek() {
				values[key] = item
			}
			values[id] = value
			w.runtime.Set(values)
		})
	}
}

// replaceNode 只更新仍存在的公开快照；新节点仅由保存成功后的本地重载加入。
func (w *Workbench) replaceNode(view store.View) {
	nodes := append([]store.View(nil), w.nodes.Peek()...)
	for i := range nodes {
		if nodes[i].ID == view.ID {
			nodes[i] = view
			w.nodes.Set(nodes)
			return
		}
	}
}

// reloadNodes 在本地写入结束后刷新列表，并清理已删除节点的选择。
func (w *Workbench) reloadNodes() {
	nodes, err := w.service.ListNodes()
	if err != nil {
		w.notice.Set(err.Error())
		return
	}
	w.nodes.Set(nodes)
	for _, id := range w.selected.PeekKeys() {
		found := false
		for _, node := range nodes {
			found = found || node.ID == id
		}
		if !found {
			w.selected.Delete(id)
		}
	}
	if w.focused.Peek() == "" && len(nodes) > 0 {
		w.focused.Set(nodes[0].ID)
	}
}

// visibleIDs 将搜索和状态过滤映射成稳定键，使画面更新不重建所有卡片。
func (w *Workbench) visibleIDs() []string {
	query, filter := strings.ToLower(strings.TrimSpace(w.search.Get())), w.filter.Get()
	ids := []string{}
	for _, node := range w.nodes.Get() {
		if query != "" && !strings.Contains(strings.ToLower(node.DisplayName+" "+node.Address+" "+node.SystemName), query) {
			continue
		}
		if filter == "已选" && !w.selected.Has(node.ID) {
			continue
		}
		if filter == "在线" && node.ConnectionStatus != gateway.ConnectionStatusOnline {
			continue
		}
		if filter == "离线" && node.ConnectionStatus != gateway.ConnectionStatusOffline {
			continue
		}
		ids = append(ids, node.ID)
	}
	return ids
}

// node 根据稳定键取得最新公开记录，卡片文字绑定可跟随刷新。
func (w *Workbench) node(id string) store.View {
	for _, node := range w.nodes.Get() {
		if node.ID == id {
			return node
		}
	}
	return store.View{}
}

// selectionSignature 为共同能力查询生成确定顺序，避免相同集合重复请求。
func (w *Workbench) selectionSignature() string {
	ids := w.selected.Keys()
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// statusName 将服务状态转成统一中文徽标。
func statusName(status string) string {
	switch status {
	case gateway.ConnectionStatusOnline:
		return "在线"
	case gateway.ConnectionStatusOffline:
		return "离线"
	case gateway.ConnectionStatusAuthFailed:
		return "鉴权失败"
	default:
		return "待检测"
	}
}

// runtimeText 组合脚本和进度，空闲节点也保留明确说明。
func runtimeText(value gateway.RuntimeStatus) string {
	name := value.ScriptName
	if name == "" {
		name = value.Line
	}
	if name == "" {
		name = value.Group
	}
	if name == "" {
		return "暂无运行任务"
	}
	return strings.TrimSpace(name + " " + value.Progress + " " + value.JSProgress)
}

// thumbnail 保存持久画布与最新帧槽位；后台写图像，界面线程更新 Bitmap。
type thumbnail struct {
	bitmap    *mygoui.Bitmap
	available *mygoui.Signal[bool]
	active    *mygoui.Signal[bool]
	mu        sync.Mutex
	latest    image.Image
	scheduled bool
}

// thumb 为每个节点只创建一次 Bitmap，视图切换继续复用最近画面。
func (w *Workbench) thumb(id string) *thumbnail {
	if value := w.thumbs[id]; value != nil {
		return value
	}
	value := &thumbnail{bitmap: mygoui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 9))), available: mygoui.NewSignal(false), active: mygoui.NewSignal(false)}
	w.thumbs[id] = value
	return value
}
