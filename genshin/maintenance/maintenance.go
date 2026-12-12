// Package maintenance coordinates intentional process shutdown with background monitors.
package maintenance

import (
	"errors"
	"sync"
)

var ErrBusy = errors.New("原神更新、相关程序启动或关机操作正在进行，请稍后重试")
var ErrRecoveryRequired = errors.New("原神更新提交未完成，需要重新运行更新恢复后才能启动")

var state struct {
	sync.Mutex
	active   bool
	users    int
	epoch    uint64
	recovery map[string]func() bool
}

// Begin reserves maintenance before any process is stopped. The returned release is idempotent.
func Begin() (func(), error) {
	state.Lock()
	defer state.Unlock()
	if state.active || state.users != 0 {
		return nil, ErrBusy
	}
	state.active = true
	state.epoch++
	var once sync.Once
	return func() { once.Do(func() { state.Lock(); state.active = false; state.Unlock() }) }, nil
}

// Acquire 仅保护会启动原神或 BGI 的操作，普通任务不经过此入口。
func Acquire() (func(), error) {
	return acquire(true)
}

// AcquirePowerAction 记录关闭或电源操作，防止新更新同时进入；已有更新和恢复标记不阻止用户操作。
func AcquirePowerAction() (func(), error) {
	return acquire(false)
}

func acquire(checkLaunch bool) (func(), error) {
	state.Lock()
	defer state.Unlock()
	if checkLaunch {
		if state.active {
			return nil, ErrBusy
		}
		for _, probe := range state.recovery {
			if probe() {
				return nil, ErrRecoveryRequired
			}
		}
	}
	state.users++
	var once sync.Once
	return func() { once.Do(func() { state.Lock(); state.users--; state.Unlock() }) }, nil
}

// Snapshot lets monitors discard a transition even when maintenance finished between polls.
func Snapshot() (active bool, epoch uint64) {
	state.Lock()
	active, epoch = state.active, state.epoch
	probes := make([]func() bool, 0, len(state.recovery))
	for _, probe := range state.recovery {
		probes = append(probes, probe)
	}
	state.Unlock()
	for _, probe := range probes {
		active = probe() || active
	}
	return active, epoch
}

// TrackRecovery keeps launch guards active independently of task lifetime and
// process restarts. Probes must only inspect durable local state.
func TrackRecovery(key string, probe func() bool) {
	state.Lock()
	defer state.Unlock()
	if state.recovery == nil {
		state.recovery = make(map[string]func() bool)
	}
	if probe == nil {
		delete(state.recovery, key)
	} else {
		state.recovery[key] = probe
	}
}
