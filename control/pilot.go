package control

import (
	"auto-bgi/auth"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"github.com/webview/webview_go"
)

var (
	setWindowPos     = user32.NewProc("SetWindowPos")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	postMessage      = user32.NewProc("PostMessageW")
	monitorFromRect  = user32.NewProc("MonitorFromRect")
	getMonitorInfo   = user32.NewProc("GetMonitorInfoW")

	pilotLifecycleMutex    sync.Mutex
	pilotDone              chan struct{}
	pilotRestore           chan struct{}
	pilotWindow            uintptr
	pilotStopRequested     bool
	activePilotSizeTracker *pilotWindowSizeTracker
	pilotStateFileMutex    sync.Mutex
)

const (
	// 窗口定位参数。
	HWND_TOPMOST = ^uintptr(0)

	SWP_NOSIZE     = 0x0001
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040

	SM_CXSCREEN        = 0
	SM_CYSCREEN        = 1
	SM_XVIRTUALSCREEN  = 76
	SM_YVIRTUALSCREEN  = 77
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79

	// 键盘虚拟键值。
	VK_OEM_3     = 0xC0
	VK_0         = 0x30
	VK_1         = 0x31
	VK_SHIFT     = 0x10
	VK_5         = 0x35
	VK_6         = 0x36
	VK_7         = 0x37
	VK_8         = 0x38
	VK_B         = 0x42
	VK_OEM_4     = 0xDB
	VK_OEM_5     = 0xDD
	VK_OEM_MINUS = 0xBD
	VK_OEM_PLUS  = 0xBB

	WM_CLOSE = 0x0010

	pilotHelpMenuCommandID     = 0x1F00
	pilotSettingsMenuCommandID = 0x1F10
	pilotSystemCommandMask     = 0xFFF0

	defaultPilotURL             = "https://www.bilibili.com/"
	pilotStateFileName          = "pilot.json"
	pilotStateVersion           = 2
	defaultPilotOpacity         = 255
	defaultPilotWindowWidth     = 600
	defaultPilotWindowHeight    = 400
	maximumPilotWindowSize      = 16384
	pilotWindowDefaultDPI       = 96
	minimumPilotOpacity         = 25
	pilotOpacityStep            = 26
	maxPilotURLLength           = 8192
	keyboardPollInterval        = 5 * time.Millisecond
	pilotWindowSizePollInterval = 50 * time.Millisecond
	pilotStopTimeout            = 5 * time.Second
	pilotHelpDialogTitle        = "领航快捷键"

	pilotURLTrackingScript = `
(() => {
  const isTopWindow = window.top === window;

  const findPilotVideo = () => {
    const videos = Array.from(document.querySelectorAll("video"));
    return videos.find((video) => !video.paused && !video.ended) ||
      videos.find((video) => video.readyState > 0) ||
      videos[0] ||
      null;
  };

  if (isTopWindow) {
    // 只有顶层页面轮询媒体队列，避免多个 iframe 抢同一个快捷键操作。
    window.__abgiControlPilotMedia = (action) => {
      const video = findPilotVideo();
      if (!video) {
        return false;
      }

      if (action === "toggle") {
        if (video.paused) {
          const playResult = video.play();
          if (playResult && typeof playResult.catch === "function") {
            playResult.catch(() => {});
          }
        } else {
          video.pause();
        }
        return true;
      }

      const offset = action === "backward" ? -5 :
		(action === "forwardLarge" ? 30 : action === "forward" ? 5 : 0);
      if (offset === 0) {
        return false;
      }
      const currentTime = Number.isFinite(video.currentTime) ? video.currentTime : 0;
      const duration = Number.isFinite(video.duration) ? video.duration : Number.MAX_SAFE_INTEGER;
      video.currentTime = Math.min(duration, Math.max(0, currentTime + offset));
      return true;
    };

  }

  const normalizeNavigationURL = (rawURL) => {
    if (!rawURL) {
      return "";
    }

    try {
      const nextURL = new URL(String(rawURL), window.location.href);
      if (nextURL.protocol !== "http:" && nextURL.protocol !== "https:") {
        return "";
      }
      return nextURL.href;
    } catch (_) {
      return "";
    }
  };

  const navigateInCurrentWindow = (rawURL) => {
    const nextURL = normalizeNavigationURL(rawURL);
    if (nextURL) {
      window.location.assign(nextURL);
    }
    return window;
  };

  window.open = (rawURL) => navigateInCurrentWindow(rawURL);

  const getBaseTarget = () => {
    const baseElement = document.querySelector("base[target]");
    return baseElement
      ? (baseElement.getAttribute("target") || "").toLowerCase()
      : "";
  };

  document.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0 ||
        !(event.target instanceof Element)) {
      return;
    }

    const anchor = event.target.closest("a[href]");
    if (!anchor) {
      return;
    }

    const linkTarget = (anchor.getAttribute("target") || "").toLowerCase();
    const baseTarget = getBaseTarget();
    if (linkTarget !== "_blank" && !(linkTarget === "" && baseTarget === "_blank")) {
      return;
    }

    const nextURL = normalizeNavigationURL(anchor.href);
    if (!nextURL) {
      return;
    }

    event.preventDefault();
    window.location.assign(nextURL);
  }, true);

  document.addEventListener("submit", (event) => {
    if (!(event.target instanceof HTMLFormElement)) {
      return;
    }

    const formTarget = (event.target.getAttribute("target") || "").toLowerCase();
    if (formTarget === "_blank" || (formTarget === "" && getBaseTarget() === "_blank")) {
      event.target.setAttribute("target", "_self");
    }
  }, true);

  if (!isTopWindow) {
    return;
  }

  let lastReportedURL = "";

  const reportCurrentURL = () => {
    const currentURL = window.location.href;
    if (!currentURL || currentURL === lastReportedURL ||
        typeof window.__abgiReportPilotURL !== "function") {
      return;
    }

    lastReportedURL = currentURL;
    window.__abgiReportPilotURL(currentURL).catch(() => {});
  };

  window.addEventListener("pageshow", reportCurrentURL);
  window.addEventListener("popstate", reportCurrentURL);
  window.addEventListener("hashchange", reportCurrentURL);
  window.addEventListener("load", reportCurrentURL);
  window.setInterval(reportCurrentURL, 500);
  reportCurrentURL();
  if (typeof window.__abgiPilotReady === "function") {
    window.__abgiPilotReady().catch(() => {});
  }
})();`
)

// pilotRouteNode 是路线中的一个可跟跑节点，坐标使用路线作者定义的二维地图坐标。
type pilotRouteNode struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Category   string  `json:"category,omitempty"`
	Note       string  `json:"note,omitempty"`
	VideoTime  float64 `json:"videoTime,omitempty"`
	Screenshot string  `json:"screenshot,omitempty"`
	Level      int     `json:"level,omitempty"`
	MapX       float64 `json:"mapX,omitempty"`
	MapY       float64 `json:"mapY,omitempty"`
}

// pilotRoute 是版本化的本地路线文件格式，后续字段可以在不破坏旧路线的情况下扩展。
type pilotRoute struct {
	SchemaVersion int              `json:"schemaVersion"`
	ID            string           `json:"id,omitempty"`
	Name          string           `json:"name"`
	Game          string           `json:"game"`
	Map           string           `json:"map"`
	Nodes         []pilotRouteNode `json:"nodes"`
}

// pilotRouteBookmark 保存用户在当前视频中的临时书签。
type pilotRouteBookmark struct {
	ID        string  `json:"id"`
	Name      string  `json:"name,omitempty"`
	VideoTime float64 `json:"videoTime"`
	CreatedAt string  `json:"createdAt,omitempty"`
}

const pilotRouteSchemaVersion = 1

// pilotPersistentState 保存路线面板的当前选择；新增字段缺省时仍兼容旧版 pilot.json。
type pilotPersistentState struct {
	// StateVersion 用于区分旧版只保存地址、透明度和尺寸的状态文件。
	StateVersion int    `json:"stateVersion"`
	LastURL      string `json:"lastUrl"`
	Opacity      int    `json:"opacity"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	// PositionValid 解决旧 pilot.json 中 X/Y 缺省时无法区分真实坐标零点的问题。
	PositionValid bool `json:"positionValid"`
	X             int  `json:"x"`
	Y             int  `json:"y"`
	// RoutePath、CurrentNodeID 和 Bookmarks 是路线面板的持久化进度。
	RoutePath     string               `json:"routePath,omitempty"`
	CurrentNodeID string               `json:"currentNodeId,omitempty"`
	NodeStatus    map[string]string    `json:"nodeStatus,omitempty"`
	Bookmarks     []pilotRouteBookmark `json:"bookmarks,omitempty"`
	Shortcuts     json.RawMessage      `json:"shortcuts,omitempty"`
}

// pilotRoutePanelScript 在页面右上角注入轻量路线面板，并只操作页面已有的 HTML5 video。
const pilotRoutePanelScript = `
(() => {
  if (window.top !== window || window.__abgiRoutePanelInstalled) return;
  window.__abgiRoutePanelInstalled = true;
  let route = null;
  let state = { currentNodeId: "", nodeStatus: {}, bookmarks: [] };
  const panel = document.createElement("aside");
  panel.id = "abgi-route-panel";
  panel.style.cssText = "position:fixed;right:12px;top:12px;width:280px;max-height:calc(100vh - 24px);overflow:auto;z-index:2147483647;padding:10px;background:rgba(20,24,32,.94);color:#f3f4f6;font:13px sans-serif;border:1px solid #596579;border-radius:8px;box-shadow:0 4px 18px #0008;display:none";
  panel.innerHTML = "<b>ABGI 路线跟跑</b><div id=\"abgi-route-info\" style=\"margin:8px 0;color:#cbd5e1\">未加载路线</div><input id=\"abgi-route-path\" placeholder=\"路线文件名，如采集.json\" style=\"width:100%;box-sizing:border-box;margin-bottom:6px\"><div style=\"display:flex;gap:4px\"><button id=\"abgi-route-load\">加载</button><button id=\"abgi-route-export\">导出</button></div><hr style=\"border-color:#475569\"><div id=\"abgi-route-node\">当前节点：-</div><div style=\"display:flex;gap:4px;margin-top:6px\"><button id=\"abgi-route-prev\">上一节点</button><button id=\"abgi-route-next\">下一节点</button></div><div style=\"display:flex;gap:4px;margin-top:6px\"><button id=\"abgi-route-done\">完成</button><button id=\"abgi-route-skip\">跳过</button><button id=\"abgi-route-bookmark\">书签</button></div><div id=\"abgi-route-message\" style=\"margin-top:8px;color:#fbbf24;white-space:pre-wrap\"></div>";
  document.documentElement.appendChild(panel);
  const info = panel.querySelector("#abgi-route-info"), nodeText = panel.querySelector("#abgi-route-node"), message = panel.querySelector("#abgi-route-message");
  const result = async (name, ...args) => {
    try { return JSON.parse(await window[name](...args)); } catch (error) { return { ok:false, error:String(error) }; }
  };
  const nodes = () => route && Array.isArray(route.nodes) ? route.nodes : [];
  const currentIndex = () => Math.max(0, nodes().findIndex(node => node.id === state.currentNodeId));
  const video = () => Array.from(document.querySelectorAll("video")).find(item => !item.paused && !item.ended) || document.querySelector("video");
  const show = text => { message.textContent = text || ""; };
  const persist = async (node, status) => {
    state.currentNodeId = node ? node.id : "";
    if (node && status) state.nodeStatus[node.id] = status;
    const response = await result("__abgiRouteProgress", state.currentNodeId, status || "", video() && Number.isFinite(video().currentTime) ? video().currentTime : 0);
    if (!response.ok) show(response.error || "保存路线进度失败");
    render();
  };
  const select = async (index, seek) => {
    const list = nodes(); if (!list.length) return;
    const node = list[(index + list.length) % list.length];
    state.currentNodeId = node.id;
    if (seek && Number.isFinite(Number(node.videoTime))) { const currentVideo = video(); if (currentVideo) currentVideo.currentTime = Math.max(0, Number(node.videoTime)); }
    await persist(node, "");
  };
  const render = () => {
    const list = nodes(), index = currentIndex(), node = list[index];
    panel.style.display = route ? "block" : "none";
    if (!route) return;
    const finished = list.filter(item => state.nodeStatus[item.id] === "done" || state.nodeStatus[item.id] === "skip").length;
    info.textContent = (route.name || "未命名路线") + " · " + (route.game || "") + " / " + (route.map || "") + "\n进度 " + finished + "/" + list.length;
    nodeText.textContent = node ? ("当前节点 " + (index + 1) + "/" + list.length + "：" + (node.name || node.id) + " [" + (state.nodeStatus[node.id] || "待处理") + "]\n" + (node.note || "")) : "当前节点：-";
  };
  panel.querySelector("#abgi-route-load").onclick = async () => { const response = await result("__abgiRouteLoad", panel.querySelector("#abgi-route-path").value); if (!response.ok) { show(response.error || "加载路线失败"); return; } route = response.route; state = response.state || state; if (!state.nodeStatus) state.nodeStatus = {}; show("已加载 " + route.nodes.length + " 个节点"); render(); };
  panel.querySelector("#abgi-route-export").onclick = async () => { if (!route) { show("请先加载路线"); return; } const response = await result("__abgiRouteExport", panel.querySelector("#abgi-route-path").value, JSON.stringify(route)); show(response.ok ? "路线已导出" : (response.error || "导出路线失败")); };
  panel.querySelector("#abgi-route-prev").onclick = () => select(currentIndex() - 1, true);
  panel.querySelector("#abgi-route-next").onclick = () => select(currentIndex() + 1, true);
  panel.querySelector("#abgi-route-done").onclick = () => { const node = nodes()[currentIndex()]; if (node) persist(node, "done"); };
  // 快捷键通过页面事件转发到按钮，避免后台线程直接操作 B 站页面。
  window.__abgiRouteAction = action => {
    const ids = { prev: "#abgi-route-prev", next: "#abgi-route-next", done: "#abgi-route-done", skip: "#abgi-route-skip", bookmark: "#abgi-route-bookmark" };
    const button = panel.querySelector(ids[action] || "");
    if (button) button.click();
  };
  panel.querySelector("#abgi-route-skip").onclick = () => { const node = nodes()[currentIndex()]; if (node) persist(node, "skip"); };
  panel.querySelector("#abgi-route-bookmark").onclick = async () => { const currentVideo = video(); const time = currentVideo && Number.isFinite(currentVideo.currentTime) ? currentVideo.currentTime : 0; const response = await result("__abgiRouteBookmark", route && nodes()[currentIndex()] ? nodes()[currentIndex()].id : "", time); show(response.ok ? ("书签已保存：" + time.toFixed(1) + " 秒") : (response.error || "保存书签失败")); };
  setInterval(() => {
    const currentVideo = video(), list = nodes(); if (!route || !currentVideo || !list.length || !Number.isFinite(currentVideo.currentTime)) return;
    let nearest = null, distance = 1.5;
    list.forEach(node => { const d = Math.abs(Number(node.videoTime || 0) - currentVideo.currentTime); if (d <= distance) { distance = d; nearest = node; } });
    if (nearest && nearest.id !== state.currentNodeId) persist(nearest, "");
  }, 500);
  result("__abgiRouteStored").then(response => { if (response.ok && response.route) { route = response.route; state = response.state || state; if (!state.nodeStatus) state.nodeStatus = {}; if (!state.bookmarks) state.bookmarks = []; render(); } });
})();`

// pilotWindowSizeTracker 缓存窗口关闭前最后一次有效的客户区尺寸。
type pilotWindowSizeTracker struct {
	mu       sync.RWMutex
	sampleMu sync.Mutex
	width    int
	height   int
}

// update 更新缓存的窗口逻辑尺寸。
func (t *pilotWindowSizeTracker) update(width, height int) {
	width, height = normalizePilotWindowSize(width, height)
	t.mu.Lock()
	t.width = width
	t.height = height
	t.mu.Unlock()
}

// snapshot 返回缓存的窗口逻辑尺寸。
func (t *pilotWindowSizeTracker) snapshot() (int, int) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.width, t.height
}

// capture 从窗口读取一次尺寸并更新缓存，串行化读取以避免关闭时旧采样覆盖新采样。
func (t *pilotWindowSizeTracker) capture(hwnd uintptr) (int, int, bool) {
	t.sampleMu.Lock()
	defer t.sampleMu.Unlock()

	width, height, ok := getPilotWindowClientSize(hwnd)
	if !ok {
		return 0, 0, false
	}
	t.update(width, height)
	return width, height, true
}

// pilotMediaActionQueue 保存快捷键产生的媒体操作，避免从后台线程直接调用 WebView。
type pilotMediaActionQueue struct {
	mu      sync.Mutex
	actions []string
	closed  bool
}

// push 添加一个媒体操作；队列已满时丢弃最旧操作，保证快捷键线程不会阻塞。
func (q *pilotMediaActionQueue) push(action pilotAction) {
	name := ""
	switch action {
	case pilotPlayPause:
		name = "toggle"
	case pilotSeekBack:
		name = "backward"
	case pilotSeekForward:
		name = "forward"
	case pilotSeekForwardLarge:
		name = "forwardLarge"
	default:
		return
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	if len(q.actions) >= 16 {
		q.actions = q.actions[1:]
	}
	q.actions = append(q.actions, name)
}

// pop 取出一个媒体操作，供 WebView UI 线程的定时回调调用。
func (q *pilotMediaActionQueue) pop() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.actions) == 0 {
		return ""
	}
	action := q.actions[0]
	q.actions = q.actions[1:]
	return action
}

// close 停止接受新的媒体操作。
func (q *pilotMediaActionQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.actions = nil
	q.mu.Unlock()
}

// pilotRouteActionQueue 保存路线快捷键，统一在 WebView UI 线程执行。
type pilotRouteActionQueue struct {
	mu      sync.Mutex
	actions []string
	closed  bool
}

// push 添加路线动作，队列满时丢弃最旧动作。
func (q *pilotRouteActionQueue) push(action string) {
	if action != "prev" && action != "next" && action != "done" && action != "skip" && action != "bookmark" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	if len(q.actions) >= 16 {
		q.actions = q.actions[1:]
	}
	q.actions = append(q.actions, action)
}

// pop 取出一个路线动作。
func (q *pilotRouteActionQueue) pop() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.actions) == 0 {
		return ""
	}
	action := q.actions[0]
	q.actions = q.actions[1:]
	return action
}

// close 停止接受路线动作。
func (q *pilotRouteActionQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.actions = nil
	q.mu.Unlock()
}

// pilotRouteActionScript 生成固定路线动作脚本，避免把按键输入拼入 Eval。
func pilotRouteActionScript(action string) string {
	switch action {
	case "prev", "next", "done", "skip", "bookmark":
		return "if (window.__abgiRouteAction) window.__abgiRouteAction(" + strconv.Quote(action) + ");"
	default:
		return ""
	}
}

// pilotMediaActionScript 生成固定动作对应的页面脚本，避免把外部字符串拼进 Eval。
func pilotMediaActionScript(action string) string {
	switch action {
	case "toggle", "backward", "forward", "forwardLarge":
		return "window.__abgiControlPilotMedia(" + strconv.Quote(action) + ");"
	default:
		return ""
	}
}

// setPosition 将窗口移动到指定位置并保持置顶。
func setPosition(hwnd uintptr, x, y int) {
	ret, _, err := setWindowPos.Call(
		hwnd,
		HWND_TOPMOST,
		uintptr(x),
		uintptr(y),
		0,
		0,
		SWP_NOSIZE|SWP_SHOWWINDOW|SWP_NOACTIVATE,
	)
	if ret == 0 {
		log.Println("设置领航窗口位置失败:", err)
	}
}

// isKeyDown 检查指定虚拟键当前是否处于按下状态。
func isKeyDown(vk uintptr) bool {
	ret, _, _ := getAsyncKeyState.Call(vk)
	return ret&0x8000 != 0
}

// normalizePilotOpacity 将透明度限制在可用范围内。
func normalizePilotOpacity(value int) int {
	if value <= 0 {
		return defaultPilotOpacity
	}
	if value < minimumPilotOpacity {
		return minimumPilotOpacity
	}
	if value > 255 {
		return 255
	}
	return value
}

// adjustPilotOpacity 根据快捷键调整透明度。
func adjustPilotOpacity(current, delta int) int {
	adjusted := normalizePilotOpacity(current) + delta
	if adjusted < minimumPilotOpacity {
		return minimumPilotOpacity
	}
	if adjusted > 255 {
		return 255
	}
	return adjusted
}

// pilotEffectiveOpacity 返回窗口当前应用的透明度。
// 穿透开启且鼠标位于窗口内时保持最低可见，其余时候使用用户设置的基础透明度。
func pilotEffectiveOpacity(baseOpacity int, clickThrough, cursorOver bool) int {
	if clickThrough && cursorOver {
		return minimumPilotOpacity
	}
	return normalizePilotOpacity(baseOpacity)
}

// pilotWindowExStyle 在保留其他扩展样式的前提下计算穿透样式。
func pilotWindowExStyle(current uintptr, clickThrough bool) uintptr {
	transparentStyle := uintptr(win.WS_EX_TRANSPARENT)
	if clickThrough {
		return current | transparentStyle
	}
	return current &^ transparentStyle
}

// setPilotWindowClickThrough 切换领航窗口的鼠标穿透样式。
func setPilotWindowClickThrough(hwnd uintptr, enabled bool) {
	if hwnd == 0 {
		return
	}

	nativeWindow := win.HWND(hwnd)
	exStyle := win.GetWindowLongPtr(nativeWindow, win.GWL_EXSTYLE)
	nextStyle := pilotWindowExStyle(exStyle, enabled)
	if nextStyle == exStyle {
		return
	}
	win.SetWindowLongPtr(nativeWindow, win.GWL_EXSTYLE, nextStyle)
}

// isCursorOverPilotWindow 检查鼠标是否位于领航窗口的完整屏幕矩形内。
func isCursorOverPilotWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}

	var cursor win.POINT
	if !win.GetCursorPos(&cursor) {
		return false
	}

	var windowRect win.RECT
	if !win.GetWindowRect(win.HWND(hwnd), &windowRect) {
		return false
	}

	return cursor.X >= windowRect.Left && cursor.X < windowRect.Right &&
		cursor.Y >= windowRect.Top && cursor.Y < windowRect.Bottom
}

// setPilotWindowOpacity 为 WebView 窗口启用分层样式并设置 alpha 值。
func setPilotWindowOpacity(hwnd uintptr, opacity int) {
	if hwnd == 0 {
		return
	}

	nativeWindow := win.HWND(hwnd)
	exStyle := win.GetWindowLongPtr(nativeWindow, win.GWL_EXSTYLE)
	layeredStyle := uintptr(win.WS_EX_LAYERED)
	if exStyle&layeredStyle == 0 {
		win.SetWindowLongPtr(nativeWindow, win.GWL_EXSTYLE, exStyle|layeredStyle)
	}

	ret, _, err := setLayeredWindowAttributes.Call(
		hwnd,
		0,
		uintptr(normalizePilotOpacity(opacity)),
		lwaAlpha,
	)
	if ret == 0 {
		log.Printf("设置领航窗口透明度失败: %v", err)
	}
}

// getScreenSize 获取主屏幕尺寸。
func getScreenSize() (int, int) {
	width, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	height, _, _ := getSystemMetrics.Call(SM_CYSCREEN)
	return int(width), int(height)
}

// normalizePilotWindowDimension 校验窗口尺寸，避免状态文件中的异常值破坏启动窗口。
func normalizePilotWindowDimension(value, defaultValue int) int {
	if value <= 0 {
		return defaultValue
	}
	if value > maximumPilotWindowSize {
		return maximumPilotWindowSize
	}
	return value
}

// normalizePilotWindowSize 统一校验领航窗口的逻辑宽高。
func normalizePilotWindowSize(width, height int) (int, int) {
	return normalizePilotWindowDimension(width, defaultPilotWindowWidth),
		normalizePilotWindowDimension(height, defaultPilotWindowHeight)
}

// getPilotWindowClientPixels 读取窗口客户区的实际像素尺寸。
func getPilotWindowClientPixels(hwnd uintptr) (int, int, bool) {
	if hwnd == 0 {
		return 0, 0, false
	}

	var rect win.RECT
	if !win.GetClientRect(win.HWND(hwnd), &rect) {
		return 0, 0, false
	}
	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)
	if width <= 0 || height <= 0 {
		return 0, 0, false
	}
	return width, height, true
}

// pilotPixelsToLogical 将当前 DPI 下的实际像素换算为 SetSize 使用的 96 DPI 逻辑像素。
func pilotPixelsToLogical(value int, dpi uint32) int {
	if value <= 0 || dpi == 0 || dpi == pilotWindowDefaultDPI {
		return value
	}
	// WebView 设置尺寸时使用向下取整，反向换算取上界可避免重启后尺寸逐次变小。
	return (value*pilotWindowDefaultDPI + int(dpi) - 1) / int(dpi)
}

// getPilotWindowClientSize 读取与 WebView SetSize 参数一致的逻辑客户区尺寸。
func getPilotWindowClientSize(hwnd uintptr) (int, int, bool) {
	width, height, ok := getPilotWindowClientPixels(hwnd)
	if !ok {
		return 0, 0, false
	}

	dpi := win.GetDpiForWindow(win.HWND(hwnd))
	width = pilotPixelsToLogical(width, dpi)
	height = pilotPixelsToLogical(height, dpi)
	width, height = normalizePilotWindowSize(width, height)
	return width, height, true
}

// pilotLogicalToPixels 将逻辑尺寸换算为当前 DPI 下的实际像素，用于计算屏幕坐标。
func pilotLogicalToPixels(value int, dpi uint32) int {
	if value <= 0 || dpi == 0 || dpi == pilotWindowDefaultDPI {
		return value
	}
	return (value * int(dpi)) / pilotWindowDefaultDPI
}

// getPilotWorkArea 根据窗口矩形查找对应显示器的工作区，支持负坐标的多显示器布局。
func getPilotWorkArea(rect win.RECT) win.RECT {
	fallback := win.RECT{
		Left:   int32(getSystemMetricInt(SM_XVIRTUALSCREEN)),
		Top:    int32(getSystemMetricInt(SM_YVIRTUALSCREEN)),
		Right:  int32(getSystemMetricInt(SM_XVIRTUALSCREEN) + getSystemMetricInt(SM_CXVIRTUALSCREEN)),
		Bottom: int32(getSystemMetricInt(SM_YVIRTUALSCREEN) + getSystemMetricInt(SM_CYVIRTUALSCREEN)),
	}
	monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&rect)), win.MONITOR_DEFAULTTONEAREST)
	if monitor == 0 {
		return fallback
	}
	info := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return fallback
	}
	return info.RcWork
}

// getSystemMetricInt 读取可用于虚拟桌面坐标计算的系统指标。
func getSystemMetricInt(index int) int {
	value, _, _ := getSystemMetrics.Call(uintptr(index))
	return int(int32(value))
}

// normalizePilotWindowPosition 将窗口至少保留在对应工作区内，避免启动到屏幕外。
func normalizePilotWindowPosition(x, y, width, height int, dpi uint32) (int, int) {
	pixelWidth := pilotLogicalToPixels(width, dpi)
	pixelHeight := pilotLogicalToPixels(height, dpi)
	rect := win.RECT{Left: int32(x), Top: int32(y), Right: int32(x + pixelWidth), Bottom: int32(y + pixelHeight)}
	work := getPilotWorkArea(rect)
	if pixelWidth >= int(work.Right-work.Left) {
		x = int(work.Left)
	} else {
		if x < int(work.Left) {
			x = int(work.Left)
		}
		if x+pixelWidth > int(work.Right) {
			x = int(work.Right) - pixelWidth
		}
	}
	if pixelHeight >= int(work.Bottom-work.Top) {
		y = int(work.Top)
	} else {
		if y < int(work.Top) {
			y = int(work.Top)
		}
		if y+pixelHeight > int(work.Bottom) {
			y = int(work.Bottom) - pixelHeight
		}
	}
	return x, y
}

// getPilotWindowPosition 读取窗口屏幕坐标，供隐藏前和退出前持久化。
func getPilotWindowPosition(hwnd uintptr) (int, int, bool) {
	if hwnd == 0 {
		return 0, 0, false
	}
	var rect win.RECT
	if !win.GetWindowRect(win.HWND(hwnd), &rect) {
		return 0, 0, false
	}
	return int(rect.Left), int(rect.Top), true
}

// normalizePilotURL 只保留可安全恢复的 HTTP 或 HTTPS 页面地址。
func normalizePilotURL(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	if value == "" || len(value) > maxPilotURLLength {
		return ""
	}

	parsedURL, err := url.Parse(value)
	if err != nil || parsedURL.Host == "" {
		return ""
	}

	parsedURL.Scheme = strings.ToLower(parsedURL.Scheme)
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return ""
	}

	return parsedURL.String()
}

// pilotStatePath 返回领航状态文件路径。
func pilotStatePath() string {
	return filepath.Join(".", pilotStateFileName)
}

// pilotRouteResult 统一返回给 WebView，错误信息会直接显示在路线面板中。
func pilotRouteResult(ok bool, message string, route *pilotRoute, state pilotPersistentState) string {
	result := map[string]interface{}{"ok": ok}
	if message != "" {
		if ok {
			result["message"] = message
		} else {
			result["error"] = message
		}
	}
	if route != nil {
		result["route"] = route
	}
	result["state"] = map[string]interface{}{
		"currentNodeId": state.CurrentNodeID,
		"nodeStatus":    state.NodeStatus,
		"bookmarks":     state.Bookmarks,
	}
	data, err := json.Marshal(result)
	if err != nil {
		return `{"ok":false,"error":"路线响应编码失败"}`
	}
	return string(data)
}

// pilotRouteRootPath 返回路线文件的固定根目录，导入导出只能在该目录内进行。
func pilotRouteRootPath() (string, error) {
	root, err := filepath.Abs("pilot-routes")
	if err != nil {
		return "", fmt.Errorf("无法确定路线目录: %w", err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("无法创建路线目录: %w", err)
	}
	return filepath.Clean(root), nil
}

// pilotSafeRoutePath 校验路线文件扩展名、目录边界和符号链接，防止任意路径读写。
func pilotSafeRoutePath(rawPath string, forWrite bool) (string, string, error) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" || strings.ContainsRune(rawPath, 0) {
		return "", "", errors.New("请填写路线 JSON 文件名")
	}
	if strings.ToLower(filepath.Ext(rawPath)) != ".json" {
		return "", "", errors.New("路线文件必须使用 .json 扩展名")
	}
	root, err := pilotRouteRootPath()
	if err != nil {
		return "", "", err
	}
	candidate := rawPath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, candidate)
	}
	candidate, err = filepath.Abs(filepath.Clean(candidate))
	if err != nil {
		return "", "", errors.New("路线文件路径无效")
	}
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", "", errors.New("路线文件必须位于 pilot-routes 目录内")
	}
	if forWrite {
		if err := os.MkdirAll(filepath.Dir(candidate), 0o755); err != nil {
			return "", "", fmt.Errorf("无法准备路线目录: %w", err)
		}
	}
	checkPath := candidate
	if _, err := os.Stat(candidate); err != nil {
		if !forWrite || !errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("路线文件不可用: %w", err)
		}
		checkPath = filepath.Dir(candidate)
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", fmt.Errorf("路线目录校验失败: %w", err)
	}
	resolvedPath, err := filepath.EvalSymlinks(checkPath)
	if err != nil {
		return "", "", fmt.Errorf("路线路径校验失败: %w", err)
	}
	resolvedRel, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil || resolvedRel == ".." || strings.HasPrefix(resolvedRel, ".."+string(os.PathSeparator)) || filepath.IsAbs(resolvedRel) {
		return "", "", errors.New("路线路径不能指向 pilot-routes 目录外")
	}
	return candidate, filepath.ToSlash(rel), nil
}

// validatePilotRoute 校验路线字段和节点数量，避免面板处理异常数据。
func validatePilotRoute(route *pilotRoute) error {
	if route == nil {
		return errors.New("路线内容为空")
	}
	if route.SchemaVersion == 0 {
		route.SchemaVersion = pilotRouteSchemaVersion
	}
	if route.SchemaVersion > pilotRouteSchemaVersion {
		return fmt.Errorf("路线版本 %d 高于当前支持版本 %d", route.SchemaVersion, pilotRouteSchemaVersion)
	}
	if strings.TrimSpace(route.Name) == "" {
		return errors.New("路线名称不能为空")
	}
	if len(route.Name) > 200 || len(route.Game) > 100 || len(route.Map) > 200 || len(route.Nodes) > 10000 {
		return errors.New("路线文本或节点数量超过限制")
	}
	seen := make(map[string]struct{}, len(route.Nodes))
	for index := range route.Nodes {
		node := &route.Nodes[index]
		if strings.TrimSpace(node.ID) == "" || strings.TrimSpace(node.Name) == "" {
			return fmt.Errorf("第 %d 个节点缺少 id 或名称", index+1)
		}
		if _, exists := seen[node.ID]; exists {
			return fmt.Errorf("节点 id 重复: %s", node.ID)
		}
		seen[node.ID] = struct{}{}
		if math.IsNaN(node.VideoTime) || math.IsInf(node.VideoTime, 0) || node.VideoTime < 0 {
			return fmt.Errorf("节点 %s 的视频时间无效", node.ID)
		}
		if node.Screenshot != "" && (filepath.IsAbs(node.Screenshot) || filepath.Clean(node.Screenshot) == ".." || strings.HasPrefix(filepath.Clean(node.Screenshot), ".."+string(os.PathSeparator))) {
			return fmt.Errorf("节点 %s 的截图路径必须是相对路径", node.ID)
		}
	}
	return nil
}

// readPilotRoute 从受限目录读取并校验路线 JSON。
func readPilotRoute(rawPath string) (*pilotRoute, string, error) {
	path, rel, err := pilotSafeRoutePath(rawPath, false)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("读取路线失败: %w", err)
	}
	if len(data) > 8*1024*1024 {
		return nil, "", errors.New("路线文件不能超过 8 MB")
	}
	var route pilotRoute
	if err := json.Unmarshal(data, &route); err != nil {
		return nil, "", fmt.Errorf("路线 JSON 格式错误: %w", err)
	}
	if err := validatePilotRoute(&route); err != nil {
		return nil, "", err
	}
	return &route, rel, nil
}

// writePilotRoute 使用临时文件和原子替换保存路线，避免导出过程中留下半个 JSON。
func writePilotRoute(rawPath string, route *pilotRoute) error {
	if err := validatePilotRoute(route); err != nil {
		return err
	}
	path, _, err := pilotSafeRoutePath(rawPath, true)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return fmt.Errorf("编码路线失败: %w", err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".pilot-route-*.tmp")
	if err != nil {
		return fmt.Errorf("创建路线临时文件失败: %w", err)
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := temp.Write(data); err != nil {
		return fmt.Errorf("写入路线失败: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("刷新路线文件失败: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭路线文件失败: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("替换路线文件失败: %w", err)
	}
	committed = true
	return nil
}

// pilotRouteStored 返回上次加载的路线和进度，旧版状态没有路线字段时返回空状态。
func pilotRouteStored() string {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if state.RoutePath == "" {
		return pilotRouteResult(true, "", nil, state)
	}
	route, _, err := readPilotRoute(state.RoutePath)
	if err != nil {
		return pilotRouteResult(false, "上次路线无法加载: "+err.Error(), nil, state)
	}
	return pilotRouteResult(true, "", route, state)
}

// pilotRouteLoad 为面板加载固定路线目录中的本地 JSON，并记录当前路线。
func pilotRouteLoad(rawPath string) string {
	route, rel, err := readPilotRoute(rawPath)
	if err != nil {
		return pilotRouteResult(false, err.Error(), nil, pilotPersistentState{})
	}
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	state.RoutePath = rel
	state.CurrentNodeID = ""
	state.NodeStatus = nil
	if err := writePilotStateLocked(state); err != nil {
		return pilotRouteResult(false, "路线已读取但进度保存失败: "+err.Error(), route, state)
	}
	return pilotRouteResult(true, "", route, state)
}

// pilotRouteExport 接收面板内的已校验路线，仅允许写入固定路线目录。
func pilotRouteExport(rawPath, rawJSON string) string {
	var route pilotRoute
	if err := json.Unmarshal([]byte(rawJSON), &route); err != nil {
		return pilotRouteResult(false, "导出内容不是有效路线 JSON", nil, pilotPersistentState{})
	}
	if err := writePilotRoute(rawPath, &route); err != nil {
		return pilotRouteResult(false, err.Error(), nil, pilotPersistentState{})
	}
	return pilotRouteResult(true, "路线已导出", &route, pilotPersistentState{})
}

// pilotRouteProgress 保存当前节点及完成、跳过状态。
func pilotRouteProgress(nodeID, status string, videoTime float64) string {
	if math.IsNaN(videoTime) || math.IsInf(videoTime, 0) || videoTime < 0 {
		return pilotRouteResult(false, "视频时间无效", nil, pilotPersistentState{})
	}
	if status != "" && status != "done" && status != "skip" {
		return pilotRouteResult(false, "节点状态只能是完成或跳过", nil, pilotPersistentState{})
	}
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if state.NodeStatus == nil {
		state.NodeStatus = make(map[string]string)
	}
	state.CurrentNodeID = strings.TrimSpace(nodeID)
	if state.CurrentNodeID != "" && status != "" {
		state.NodeStatus[state.CurrentNodeID] = status
	}
	if err := writePilotStateLocked(state); err != nil {
		return pilotRouteResult(false, "保存路线进度失败: "+err.Error(), nil, state)
	}
	return pilotRouteResult(true, "", nil, state)
}

// savePilotRouteBookmark 保存当前节点的视频时间书签，并复用 pilot.json 的原子写入。
func savePilotRouteBookmark(nodeID string, videoTime float64) string {
	if math.IsNaN(videoTime) || math.IsInf(videoTime, 0) || videoTime < 0 {
		return pilotRouteResult(false, "视频时间无效", nil, pilotPersistentState{})
	}
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	state.Bookmarks = append(state.Bookmarks, pilotRouteBookmark{ID: strings.TrimSpace(nodeID), VideoTime: videoTime, CreatedAt: time.Now().Format(time.RFC3339)})
	if len(state.Bookmarks) > 200 {
		state.Bookmarks = state.Bookmarks[len(state.Bookmarks)-200:]
	}
	if err := writePilotStateLocked(state); err != nil {
		return pilotRouteResult(false, "保存书签失败: "+err.Error(), nil, state)
	}
	return pilotRouteResult(true, "书签已保存", nil, state)
}

func readPilotStateFileLocked() (pilotPersistentState, error) {
	defaults := pilotPersistentState{
		StateVersion: pilotStateVersion,
		Opacity:      defaultPilotOpacity,
		Width:        defaultPilotWindowWidth,
		Height:       defaultPilotWindowHeight,
	}
	data, err := os.ReadFile(pilotStatePath())
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	state := defaults
	if err := json.Unmarshal(data, &state); err != nil {
		return defaults, err
	}
	state.StateVersion = pilotStateVersion
	state.LastURL = normalizePilotURL(state.LastURL)
	state.Opacity = normalizePilotOpacity(state.Opacity)
	state.Width, state.Height = normalizePilotWindowSize(state.Width, state.Height)
	return state, nil
}

// readPilotStateLocked 读取领航状态，调用方必须持有状态文件锁。
func readPilotStateLocked() pilotPersistentState {
	state, err := readPilotStateFileLocked()
	if err != nil {
		log.Printf("读取领航状态失败: %v", err)
	}
	return state
}

// pilotStartURL 返回已保存地址；首次打开或状态无效时使用哔哩哔哩首页。
func pilotStartURL() string {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()

	if savedState := readPilotStateLocked(); savedState.LastURL != "" {
		return savedState.LastURL
	}
	return defaultPilotURL
}

// pilotStartOpacity 返回启动时应使用的窗口透明度。
func pilotStartOpacity() int {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	return readPilotStateLocked().Opacity
}

// pilotStartWindowSize 返回启动时应使用的窗口逻辑宽高。
func pilotStartWindowSize() (int, int) {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	return state.Width, state.Height
}

// pilotStartWindowPosition 返回旧状态中有效的位置；旧版状态使用默认定位。
func pilotStartWindowPosition() (int, int, bool) {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	return state.X, state.Y, state.PositionValid
}

// writePilotStateLocked 原子替换领航状态文件，调用方必须持有状态文件锁。
func writePilotStateLocked(state pilotPersistentState) error {
	state.StateVersion = pilotStateVersion
	state.LastURL = normalizePilotURL(state.LastURL)
	state.Opacity = normalizePilotOpacity(state.Opacity)
	state.Width, state.Height = normalizePilotWindowSize(state.Width, state.Height)
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	targetPath := pilotStatePath()
	tempFile, err := os.CreateTemp(filepath.Dir(targetPath), ".pilot-*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	committed := false
	defer func() {
		_ = tempFile.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := tempFile.Write(data); err != nil {
		return err
	}
	if err := tempFile.Sync(); err != nil {
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, targetPath); err != nil {
		return err
	}
	committed = true
	return nil
}

// savePilotLastURL 将本次最后浏览的地址保存到独立状态文件。
func savePilotLastURL(rawURL string) {
	currentURL := normalizePilotURL(rawURL)
	if currentURL == "" {
		return
	}

	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if currentURL == state.LastURL {
		return
	}
	state.LastURL = currentURL
	if err := writePilotStateLocked(state); err != nil {
		log.Printf("保存领航网页地址失败: %v", err)
		return
	}
	log.Println("领航网页地址已保存")
}

// savePilotOpacity 将透明度保存到领航状态文件。
func savePilotOpacity(opacity int) {
	opacity = normalizePilotOpacity(opacity)

	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if opacity == state.Opacity {
		return
	}
	state.Opacity = opacity
	if err := writePilotStateLocked(state); err != nil {
		log.Printf("保存领航窗口透明度失败: %v", err)
	}
}

// savePilotWindowSize 将领航窗口逻辑尺寸保存到状态文件。
func savePilotWindowSize(width, height int) {
	width, height = normalizePilotWindowSize(width, height)

	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if width == state.Width && height == state.Height {
		return
	}
	state.Width = width
	state.Height = height
	if err := writePilotStateLocked(state); err != nil {
		log.Printf("保存领航窗口大小失败: %v", err)
		return
	}
	log.Printf("领航窗口大小已保存: %dx%d", width, height)
}

// savePilotWindowPosition 保存窗口左上角屏幕坐标，允许负坐标表示副显示器。
func savePilotWindowPosition(x, y int) {
	pilotStateFileMutex.Lock()
	defer pilotStateFileMutex.Unlock()
	state := readPilotStateLocked()
	if state.PositionValid && state.X == x && state.Y == y {
		return
	}
	state.PositionValid = true
	state.X = x
	state.Y = y
	if err := writePilotStateLocked(state); err != nil {
		log.Printf("保存领航窗口位置失败: %v", err)
	}
}

func beginPilotRun() (chan struct{}, <-chan struct{}, bool) {
	pilotLifecycleMutex.Lock()
	defer pilotLifecycleMutex.Unlock()

	if pilotDone != nil {
		if !pilotStopRequested {
			select {
			case pilotRestore <- struct{}{}:
			default:
			}
		}
		return nil, nil, false
	}
	done := make(chan struct{})
	pilotDone = done
	pilotRestore = make(chan struct{}, 1)
	pilotWindow = 0
	pilotStopRequested = false
	activePilotSizeTracker = nil
	return done, pilotRestore, true
}

// finishPilotRun 清理领航窗口状态并唤醒退出等待方。
func finishPilotRun(done chan struct{}) {
	pilotLifecycleMutex.Lock()
	if pilotDone == done {
		pilotDone = nil
		pilotRestore = nil
		pilotWindow = 0
		pilotStopRequested = false
		activePilotSizeTracker = nil
	}
	pilotLifecycleMutex.Unlock()
	close(done)
}

// setPilotWindow 保存窗口句柄，并返回程序是否已请求退出。
func setPilotWindow(hwnd uintptr) bool {
	pilotLifecycleMutex.Lock()
	defer pilotLifecycleMutex.Unlock()
	pilotWindow = hwnd
	return pilotStopRequested
}

// pilotShouldStop 返回程序是否已请求停止领航窗口。
func pilotShouldStop() bool {
	pilotLifecycleMutex.Lock()
	defer pilotLifecycleMutex.Unlock()
	return pilotStopRequested
}

// PilotStopAndWait 请求关闭领航窗口，并等待状态保存和窗口销毁完成。
func PilotStopAndWait() {
	pilotLifecycleMutex.Lock()
	done := pilotDone
	if done == nil {
		pilotLifecycleMutex.Unlock()
		return
	}
	pilotStopRequested = true
	hwnd := pilotWindow
	sizeTracker := activePilotSizeTracker
	pilotLifecycleMutex.Unlock()

	if hwnd != 0 {
		// 窗口销毁后无法再读取尺寸，先在发送关闭消息前记录一次最新值。
		var width, height int
		var ok bool
		if sizeTracker != nil {
			width, height, ok = sizeTracker.capture(hwnd)
		} else {
			width, height, ok = getPilotWindowClientSize(hwnd)
		}
		if ok {
			savePilotWindowSize(width, height)
		}
		ret, _, err := postMessage.Call(hwnd, WM_CLOSE, 0, 0)
		if ret == 0 {
			log.Printf("请求关闭领航窗口失败: %v", err)
		}
	}

	timer := time.NewTimer(pilotStopTimeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		log.Println("等待领航窗口退出超时")
	}
}

// pilotVisibilityController 管理隐藏与恢复，保证窗口句柄和 WebView 生命周期持续有效。
type pilotVisibilityController struct {
	hidden bool
	hwnd   uintptr
	x      int
	y      int
}

// toggle 在同一窗口句柄上切换可见性，并恢复到隐藏前的屏幕坐标。
func (c *pilotVisibilityController) toggle() {
	if c.hwnd == 0 {
		return
	}
	if c.hidden {
		setPosition(c.hwnd, c.x, c.y)
		win.ShowWindow(win.HWND(c.hwnd), win.SW_SHOWNOACTIVATE)
		c.hidden = false
		return
	}
	if x, y, ok := getPilotWindowPosition(c.hwnd); ok {
		c.x, c.y = x, y
		savePilotWindowPosition(x, y)
	}
	win.ShowWindow(win.HWND(c.hwnd), win.SW_HIDE)
	c.hidden = true
}

func (c *pilotVisibilityController) recover() {
	hwnd := win.HWND(c.hwnd)
	if c.hidden {
		c.toggle()
	}
	if win.IsIconic(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
	}
	if !win.IsWindowEnabled(hwnd) {
		if popup := win.GetWindow(hwnd, win.GW_ENABLEDPOPUP); popup != 0 && win.IsWindowVisible(popup) {
			hwnd = popup
		}
	}
	win.SetForegroundWindow(hwnd)
}

// PilotStart 打开领航窗口，并管理窗口对应的快捷键和地址状态。
func PilotStart() {
	done, restore, started := beginPilotRun()
	if !started {
		return
	}
	defer finishPilotRun(done)
	if pilotShouldStop() {
		return
	}

	// WebView 的窗口操作和消息循环必须固定在同一个系统线程。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	w := webview.New(true)
	defer w.Destroy()
	mediaQueue := &pilotMediaActionQueue{}
	defer mediaQueue.close()
	routeQueue := &pilotRouteActionQueue{}
	defer routeQueue.close()

	hwnd := uintptr(w.Window())
	if setPilotWindow(hwnd) {
		return
	}

	title := auth.User.SysConfig.SystemName + "-ABGI"
	w.SetTitle(title)
	// 将尺寸读取、缓存注册和初始设置放在同一把生命周期锁下，避免关闭请求插入其间。
	pilotLifecycleMutex.Lock()
	if pilotDone != done || pilotStopRequested {
		pilotLifecycleMutex.Unlock()
		return
	}
	windowWidth, windowHeight := pilotStartWindowSize()
	startX, startY, startPositionValid := pilotStartWindowPosition()
	windowSizeTracker := &pilotWindowSizeTracker{}
	windowSizeTracker.update(windowWidth, windowHeight)
	activePilotSizeTracker = windowSizeTracker
	w.SetSize(windowWidth, windowHeight, webview.HintNone)
	pilotLifecycleMutex.Unlock()

	// WebView 关闭时原生窗口会先销毁再返回 Run，因此运行期间持续缓存尺寸。
	windowSizeContext, stopWindowSize := context.WithCancel(context.Background())
	var windowSizeWaitGroup sync.WaitGroup
	if hwnd != 0 {
		windowSizeWaitGroup.Add(1)
		go func() {
			defer windowSizeWaitGroup.Done()
			ticker := time.NewTicker(pilotWindowSizePollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-windowSizeContext.Done():
					return
				case <-ticker.C:
					windowSizeTracker.capture(hwnd)
				}
			}
		}()
	}

	startURL := pilotStartURL()
	startOpacity := pilotStartOpacity()
	setPilotWindowOpacity(hwnd, startOpacity)
	lastURL := startURL
	var lastURLMutex sync.RWMutex
	pilotReady := make(chan struct{})
	var pilotReadyOnce sync.Once
	markPilotReady := func() {
		pilotReadyOnce.Do(func() {
			close(pilotReady)
		})
	}
	if err := w.Bind("__abgiPilotReady", func() {
		markPilotReady()
	}); err != nil {
		log.Printf("注册领航就绪回调失败: %v", err)
		markPilotReady()
	}
	if err := w.Bind("__abgiReportPilotURL", func(rawURL string) {
		currentURL := normalizePilotURL(rawURL)
		if currentURL == "" {
			return
		}
		changed := false
		lastURLMutex.Lock()
		changed = lastURL != currentURL
		lastURL = currentURL
		lastURLMutex.Unlock()
		if changed {
			// 导航回调到达时立即落盘，避免用户快速关闭窗口时丢失最新地址。
			savePilotLastURL(currentURL)
		}
	}); err != nil {
		log.Printf("注册领航地址回调失败: %v", err)
	}
	// 路线绑定只处理本地文件和状态，返回 JSON 供面板显示中文错误。
	if err := w.Bind("__abgiRouteStored", pilotRouteStored); err != nil {
		log.Printf("注册路线恢复回调失败: %v", err)
	}
	if err := w.Bind("__abgiRouteLoad", pilotRouteLoad); err != nil {
		log.Printf("注册路线加载回调失败: %v", err)
	}
	if err := w.Bind("__abgiRouteExport", pilotRouteExport); err != nil {
		log.Printf("注册路线导出回调失败: %v", err)
	}
	if err := w.Bind("__abgiRouteProgress", pilotRouteProgress); err != nil {
		log.Printf("注册路线进度回调失败: %v", err)
	}
	if err := w.Bind("__abgiRouteBookmark", savePilotRouteBookmark); err != nil {
		log.Printf("注册路线书签回调失败: %v", err)
	}
	w.Init(pilotURLTrackingScript + "\n" + pilotRoutePanelScript)
	w.Navigate(startURL)

	// 媒体动作由 WebView 的 UI 线程定时取出并执行，快捷键线程不直接触碰 WebView。
	var mediaDispatchMutex sync.Mutex
	mediaDispatchAlive := true
	var mediaDispatchTimer *time.Timer
	var dispatchMediaAction func()
	scheduleMediaDispatch := func() {
		mediaDispatchMutex.Lock()
		defer mediaDispatchMutex.Unlock()
		if !mediaDispatchAlive {
			return
		}
		w.Dispatch(dispatchMediaAction)
	}
	dispatchMediaAction = func() {
		mediaDispatchMutex.Lock()
		if !mediaDispatchAlive {
			mediaDispatchMutex.Unlock()
			return
		}
		action := mediaQueue.pop()
		routeAction := routeQueue.pop()
		mediaDispatchMutex.Unlock()

		if script := pilotMediaActionScript(action); script != "" {
			w.Eval(script)
		}
		if script := pilotRouteActionScript(routeAction); script != "" {
			w.Eval(script)
		}

		mediaDispatchMutex.Lock()
		if mediaDispatchAlive {
			mediaDispatchTimer = time.AfterFunc(50*time.Millisecond, scheduleMediaDispatch)
		}
		mediaDispatchMutex.Unlock()
	}
	if hwnd != 0 {
		scheduleMediaDispatch()
	}

	if hwnd == 0 {
		log.Println("找不到 WebView 窗口")
	} else {
		log.Printf("WebView HWND: 0x%X\n", hwnd)

		dpi := win.GetDpiForWindow(win.HWND(hwnd))
		windowPixelHeight := pilotLogicalToPixels(windowHeight, dpi)
		if _, actualHeight, ok := getPilotWindowClientPixels(hwnd); ok {
			windowPixelHeight = actualHeight
		} else {
			windowPixelHeight = pilotLogicalToPixels(windowHeight, win.GetDpiForWindow(win.HWND(hwnd)))
		}
		work := getPilotWorkArea(win.RECT{Left: 0, Top: 0, Right: 1, Bottom: 1})
		x, y := startX, startY
		if !startPositionValid {
			x = int(work.Left)
			y = int(work.Bottom) - windowPixelHeight - 40
		}
		x, y = normalizePilotWindowPosition(x, y, windowWidth, windowHeight, dpi)
		savePilotWindowPosition(x, y)
		setPosition(hwnd, x, y)
		log.Printf("窗口位置: X=%d Y=%d Size=%dx%d\n", x, y, windowWidth, windowHeight)
	}

	positionX, positionY := startX, startY
	if x, y, ok := getPilotWindowPosition(hwnd); ok {
		positionX, positionY = x, y
	}
	keyboard := &pilotKeyboard{
		window:     pilotVisibilityController{hwnd: hwnd, x: positionX, y: positionY},
		opacity:    startOpacity,
		mediaReady: pilotReady,
		media:      mediaQueue,
		route:      routeQueue,
	}
	keyboard.active.Store(loadPilotBindings().profile(isKeyDown))
	keyboardContext, stopKeyboard := context.WithCancel(context.Background())
	var keyboardWaitGroup sync.WaitGroup
	if hwnd != 0 {
		keyboardWaitGroup.Add(1)
		go func() {
			defer keyboardWaitGroup.Done()
			keyboard.listen(keyboardContext, restore)
		}()
	}

	removeMenu := installPilotSystemMenu(win.HWND(hwnd), &keyboard.active)
	w.Run()
	removeMenu()
	stopWindowSize()
	windowSizeWaitGroup.Wait()

	mediaDispatchMutex.Lock()
	mediaDispatchAlive = false
	if mediaDispatchTimer != nil {
		mediaDispatchTimer.Stop()
		mediaDispatchTimer = nil
	}
	mediaDispatchMutex.Unlock()

	stopKeyboard()
	keyboardWaitGroup.Wait()

	finalWindowWidth, finalWindowHeight := windowSizeTracker.snapshot()
	savePilotWindowSize(finalWindowWidth, finalWindowHeight)
	// 在窗口销毁前保存最后坐标，确保用户手动移动后重启仍回到原位置。
	if finalX, finalY, ok := getPilotWindowPosition(hwnd); ok {
		savePilotWindowPosition(finalX, finalY)
	}

	lastURLMutex.RLock()
	finalURL := lastURL
	lastURLMutex.RUnlock()
	savePilotLastURL(finalURL)
	savePilotOpacity(keyboard.opacity)
}
