// Package artifactscore 在本地执行喵喵圣遗物评分，并维护可离线使用的规则快照。
package artifactscore

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// builtinSnapshot 保留随程序发布的完整规则，首次断网也可直接评分。
//
//go:embed builtin.json.gz
var builtinSnapshot []byte

// Metadata 标识本次实际执行的规则，方便面板辨认缓存、同步版本和兼容回退。
type Metadata struct {
	Version   string    `json:"version"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Options 由应用启动层提供缓存位置和日志适配，不包含账户或网络凭据。
type Options struct {
	CachePath string
	Logf      func(string, ...any)
}

// Scorer 持有一份不可变规则；一次面板解析捕获后，所有角色均使用同一版本。
type Scorer struct {
	runtime  *scoreRuntime
	snapshot *ruleSnapshot
	metadata Metadata
	err      error
}

// scoreService 延迟加载规则，只在查看评分时启动后台检查，不阻塞米游社请求。
type scoreService struct {
	options   Options
	once      sync.Once
	current   atomic.Pointer[Scorer]
	updateMu  sync.Mutex
	updating  bool
	nextCheck time.Time
}

// defaultService 的配置和创建共用锁，避免多个账号同时首次查询时重复初始化。
var defaultService struct {
	sync.Mutex
	options Options
	service *scoreService
}

// Configure 通常在启动阶段调用；缓存位置变更时，新请求从新位置重新加载。
func Configure(options Options) {
	defaultService.Lock()
	defer defaultService.Unlock()
	defaultService.options = options
	defaultService.service = nil
}

// Capture 先返回内置或上次成功缓存，再异步检查上游；调用方可固定一批角色的版本。
func Capture() *Scorer {
	defaultService.Lock()
	service := defaultService.service
	if service == nil {
		options := defaultService.options
		if options.CachePath == "" {
			options.CachePath = filepath.Join("cache", "miao-artifact-score.json.gz")
		}
		service = &scoreService{options: options}
		defaultService.service = service
	}
	defaultService.Unlock()
	service.once.Do(service.initialize)
	service.checkInBackground()
	return service.current.Load()
}

// Score 是单次评分的便利入口；批量评分应先 Capture，避免中途切换快照。
func Score(input map[string]any) ([]byte, Metadata, error) {
	return Capture().Score(input)
}

// Score 只运行快照中的纯计算代码，不向上游发送角色、账号或面板信息。
func (scorer *Scorer) Score(input map[string]any) ([]byte, Metadata, error) {
	if scorer == nil {
		return nil, Metadata{}, fmt.Errorf("喵喵评分尚未初始化")
	}
	if scorer.err != nil {
		return nil, scorer.metadata, scorer.err
	}
	data, err := scorer.runtime.Score(input)
	return data, scorer.metadata, err
}

// initialize 优先恢复完整有效的磁盘快照，损坏时回到随程序发布的规则。
func (service *scoreService) initialize() {
	snapshot, err := readSnapshotFile(service.options.CachePath)
	if err == nil {
		if scorer, compileErr := prepareScorer(snapshot, "cache"); compileErr == nil {
			service.current.Store(scorer)
			if age := time.Since(snapshot.CheckedAt); age >= 0 && age < 24*time.Hour {
				service.nextCheck = snapshot.CheckedAt.Add(24 * time.Hour)
			}
			return
		} else {
			service.logf("本地规则缓存不兼容，使用内置规则：%v", compileErr)
		}
	}
	snapshot, err = decodeSnapshot(builtinSnapshot)
	if err == nil {
		var scorer *Scorer
		scorer, err = prepareScorer(snapshot, "builtin")
		if err == nil {
			service.current.Store(scorer)
			return
		}
	}
	// 极端情况下仍返回明确错误，让调用方继续使用现有 Go 评分兜底。
	service.current.Store(&Scorer{err: fmt.Errorf("内置喵喵规则加载失败：%w", err)})
	service.logf("内置规则不可用，将尝试同步：%v", err)
}

// prepareScorer 要求全部模块可编译、基础角色可评分后，才允许成为活动快照。
func prepareScorer(snapshot *ruleSnapshot, source string) (*Scorer, error) {
	runtime, err := newRuntime(snapshot.Files)
	if err != nil {
		return nil, err
	}
	return &Scorer{
		runtime: runtime, snapshot: snapshot,
		metadata: Metadata{Version: snapshot.Commit, Source: source, UpdatedAt: snapshot.UpdatedAt},
	}, nil
}

// checkInBackground 将成功检查间隔限制为一天，失败半小时后允许下一次查看时重试。
func (service *scoreService) checkInBackground() {
	service.updateMu.Lock()
	if service.updating || time.Now().Before(service.nextCheck) {
		service.updateMu.Unlock()
		return
	}
	service.updating = true
	service.updateMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		err := service.synchronize(ctx)
		service.updateMu.Lock()
		service.updating = false
		interval := 24 * time.Hour
		if err != nil {
			interval = 30 * time.Minute
		}
		service.nextCheck = time.Now().Add(interval)
		service.updateMu.Unlock()
		if err != nil {
			service.logf("自动同步失败，继续使用当前规则，30 分钟后可重试：%v", err)
		}
	}()
}

// synchronize 将下载、完整性校验、试运行和落盘全部完成后，再一次性切换规则。
func (service *scoreService) synchronize(ctx context.Context) error {
	current := service.current.Load()
	var previous *ruleSnapshot
	if current != nil {
		previous = current.snapshot
	}
	snapshot, err := downloadSnapshot(ctx, previous)
	if err != nil {
		return err
	}
	var next *Scorer
	if previous != nil && snapshot.Commit == previous.Commit {
		// 上游未变化时复用已验证的运行时，只更新成功检查时间。
		next = &Scorer{runtime: current.runtime, snapshot: snapshot, metadata: current.metadata}
		next.metadata.Source = "github"
	} else {
		next, err = prepareScorer(snapshot, "github")
		if err != nil {
			return fmt.Errorf("上游规则兼容性校验失败：%w", err)
		}
	}
	if err = writeSnapshotFile(service.options.CachePath, snapshot); err != nil {
		return fmt.Errorf("保存规则快照失败：%w", err)
	}
	service.current.Store(next)
	if previous == nil || previous.Commit != snapshot.Commit {
		service.logf("已同步喵喵规则 %s，共 %d 个文件", snapshot.Commit[:12], len(snapshot.Files))
	}
	return nil
}

// logf 使用应用日志适配；独立使用该包时保留标准日志能力。
func (service *scoreService) logf(format string, args ...any) {
	if service.options.Logf != nil {
		service.options.Logf("[圣遗物评分] "+format, args...)
		return
	}
	log.Printf("[圣遗物评分] "+format, args...)
}
