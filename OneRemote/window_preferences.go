package OneRemote

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
)

const (
	webDesktop    = "web"
	nativeDesktop = "native"
)

var (
	errWindowMode        = errors.New("请先在档案停止时选择「本机小窗」")
	errWindowBusy        = errors.New("请在任务空档停止此档案后再切换查看方式")
	errWindowUnavailable = errors.New("本机 RDP 小窗不可用")
	errNativeDesktop     = errors.New("此档案的桌面在 ABGI 主机上的小窗中显示")
)

type windowBounds struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`
}

type windowPreferences struct {
	mu      sync.Mutex
	path    string
	entries map[string]windowBounds
}

func (p *windowPreferences) loadLocked() error {
	if p.entries != nil {
		return nil
	}
	data, err := os.ReadFile(p.path)
	entries := make(map[string]windowBounds)
	if !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return fmt.Errorf("读取小窗偏好失败: %w", err)
		}
		if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
			return errors.New("小窗偏好文件格式无效，原文件已保留")
		}
	}
	p.entries = entries
	return nil
}

func (p *windowPreferences) snapshot() (map[string]windowBounds, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.loadLocked(); err != nil {
		return nil, err
	}
	return maps.Clone(p.entries), nil
}

func (p *windowPreferences) update(id string, enabled bool, position *windowBounds) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.loadLocked(); err != nil {
		return err
	}
	previous, exists := p.entries[id]
	if position != nil && !exists {
		return nil
	}
	if exists == enabled && (position == nil || *position == previous) {
		return nil
	}
	next := maps.Clone(p.entries)
	if enabled {
		if position != nil {
			previous = *position
		}
		next[id] = previous
	} else {
		delete(next, id)
	}
	file, err := os.CreateTemp(filepath.Dir(p.path), ".one_remote_window-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(next)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), p.path); err != nil {
		return err
	}
	p.entries = next
	return nil
}

type windowSession struct {
	display        atomic.Uint32
	focusRequested atomic.Bool
	wallMember     atomic.Bool
	wallVisible    atomic.Bool
	wallOrder      atomic.Uint64
	prefs          *windowPreferences
	manager        *SessionManager
	client         atomic.Pointer[nativeRDPClient]
	actionsMu      sync.Mutex
	profile        *ProfileView
	selectedAction string
}

func (w *windowSession) updateProfile(profile ProfileView) *ProfileView {
	w.actionsMu.Lock()
	defer w.actionsMu.Unlock()
	profile.SessionActionIDs = slices.Clone(profile.SessionActionIDs)
	w.profile = &profile
	if !slices.Contains(profile.SessionActionIDs, w.selectedAction) {
		w.selectedAction = ""
	}
	return w.profile
}

func (w *windowSession) profileSnapshot() *ProfileView {
	w.actionsMu.Lock()
	defer w.actionsMu.Unlock()
	return w.profile
}

func (w *windowSession) requestShow() {
	w.focusRequested.Store(true)
	w.display.Store(windowShown)
}

const (
	windowHidden uint32 = iota
	windowShown
	windowMinimized
)

type nativeSessionClient interface {
	sessionClient
	Show() error
}
