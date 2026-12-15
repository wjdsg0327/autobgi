package genshinupdate

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func newRequest(ctx context.Context, address string) (*http.Request, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if e == nil {
		req.Header.Set("User-Agent", "ABGI-GenshinUpdater/1.0")
		req.Header.Set("Accept-Encoding", "identity")
	}
	return req, e
}

type localChunk struct {
	Path         string
	Offset, Size int64
}
type plannedFile struct {
	File           gameFile
	Target, Staged string
	Complete       bool
}
type reporter struct {
	mu       sync.Mutex
	p        Progress
	callback func(Progress)
}

func (r *reporter) send(stage, message, file string, completed int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.p.Stage = stage
	r.p.Message = message
	r.p.CurrentFile = file
	if completed >= 0 {
		r.p.CompletedFiles = completed
	}
	if r.callback != nil {
		r.callback(r.p)
	}
}
func (r *reporter) downloaded(n int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.p.DownloadedBytes += n
	if r.callback != nil {
		r.callback(r.p)
	}
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func fileMatches(ctx context.Context, path string, size int64, hash string) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != size {
		return false
	}
	h := md5.New()
	_, e = io.Copy(h, contextReader{ctx, f})
	return e == nil && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), hash)
}
func localBytes(ctx context.Context, loc localChunk, hash string) ([]byte, bool) {
	if e := ctx.Err(); e != nil {
		return nil, false
	}
	f, e := os.Open(loc.Path)
	if e != nil {
		return nil, false
	}
	defer f.Close()
	b := make([]byte, loc.Size)
	n, e := f.ReadAt(b, loc.Offset)
	return b, e == nil && int64(n) == loc.Size && matches(b, hash)
}
func stageName(f gameFile) string {
	sum := sha256.Sum256([]byte(strings.ToLower(f.Name) + "\x00" + strings.ToLower(f.MD5)))
	return hex.EncodeToString(sum[:]) + ".stage"
}

// 检查和下载共用缓存路径规则，仅允许游戏目录内的独立子目录。
func cacheDir(root, configured string) (string, string, error) {
	if configured == "" {
		configured = filepath.Join(root, ".abgi-update")
	}
	cache, err := filepath.Abs(configured)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(root, cache)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", errors.New("CacheDir 必须是游戏目录内的独立子目录")
	}
	if _, err = safePath(root, rel); err != nil {
		return "", "", err
	}
	return cache, rel, nil
}

// run 共用目录锁、下载和校验流程，预下载在写入事务之前结束。
func run(ctx context.Context, opts Options, callback func(Progress), preload bool) (result Result, err error) {
	defer func() {
		result.RecoveryRequired = RecoveryRequired(opts)
		result.Status = "completed"
		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			if errors.Is(err, context.Canceled) {
				result.Status = "cancelled"
			}
		}
	}()
	report := &reporter{callback: callback}
	// 每次任务只查询对应的目标构建。
	prepareTarget, message := prepare, "查询原神正式版本"
	if preload {
		prepareTarget, message = preparePreload, "查询原神预下载版本"
	}
	report.send("checking", message, "", 0)
	check, a, bs, target, err := prepareTarget(ctx, opts)
	result.CheckResult = check
	if err != nil {
		return result, err
	}
	if !preload && !check.UpdateAvailable {
		report.send("completed", "当前已是最新版本", "", 0)
		return result, nil
	}
	root := check.GameDir
	// 缓存和暂存文件与游戏同卷，确保可以原子替换。
	cache, rel, err := cacheDir(root, opts.CacheDir)
	if err != nil {
		return result, err
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return result, err
	}
	if _, err = safePath(root, ".abgi-update.lock"); err != nil {
		return result, err
	}
	unlock, err := lockInstallation(root)
	if err != nil {
		return result, err
	}
	defer unlock()
	// Re-detect under the lock: another updater may have just completed.
	inst, err := detect(opts)
	if err != nil {
		return result, err
	}
	txn, err := readTransaction(root)
	if err != nil {
		return result, err
	}
	// 获取排他锁后再次检查，即使事务版本与预下载相同也必须拒绝。
	if preload && (txn != nil || inst.RecoveryRequired) {
		return result, errPreloadRecovery
	}
	if txn != nil && txn.TargetVersion != target.Tag {
		return result, errors.New("更新事务已变更，请重新运行恢复")
	}
	if inst.CurrentVersion != check.CurrentVersion {
		return result, errors.New("游戏版本已变更，请重新检查")
	}
	report.send("planning", "读取 Sophon 清单并校验本地文件", "", 0)
	selected, err := selectManifests(target, check.VoiceLanguages)
	if err != nil {
		return result, err
	}
	var files []gameFile
	for _, m := range selected {
		fs, e := a.manifest(ctx, m)
		if e != nil {
			return result, e
		}
		files = append(files, fs...)
	}
	var plan []plannedFile
	var folders []string
	names := map[string]bool{}
	reserved := strings.ToLower(filepath.ToSlash(rel))
	var needSpace int64
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		name := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
		if names[name] {
			return result, fmt.Errorf("Sophon 重复路径: %s", f.Name)
		}
		names[name] = true
		if name == transactionName || name == "config.ini" || name == ".abgi-update.lock" || name == reserved || strings.HasPrefix(name, reserved+"/") {
			return result, fmt.Errorf("Sophon 清单覆盖保留路径: %s", f.Name)
		}
		path, e := safePath(root, f.Name)
		if e != nil {
			return result, e
		}
		if f.Folder {
			folders = append(folders, f.Name)
			continue
		}
		staged, e := safePath(cache, stageName(f))
		if e != nil {
			return result, e
		}
		p := plannedFile{File: f, Target: path, Staged: staged}
		report.send("planning", "校验本地文件", f.Name, 0)
		p.Complete = fileMatches(ctx, path, f.Size, f.MD5)
		if !p.Complete {
			needSpace += additionalSpace(ctx, p, filepath.Join(cache, "chunks"))
			for _, c := range f.Chunks {
				report.p.DownloadBytes += c.Compressed
			}
		}
		plan = append(plan, p)
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	var deprecated []string
	// 预下载只准备缓存，不查询废弃资源，也不生成删除计划。
	if txn != nil {
		deprecated = txn.Deletions
	} else if !preload {
		deprecated, err = a.deprecated(ctx)
		if err != nil {
			return result, err
		}
	}
	var deletions []string
	for _, name := range deprecated {
		normalized := strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
		if normalized == transactionName || normalized == "config.ini" || normalized == ".abgi-update.lock" || normalized == reserved || strings.HasPrefix(normalized, reserved+"/") {
			return result, fmt.Errorf("废弃文件配置包含保留路径: %s", name)
		}
		if names[normalized] {
			continue
		}
		path, e := safePath(root, name)
		if e != nil {
			return result, e
		}
		if st, e := os.Lstat(path); e == nil {
			if !st.Mode().IsRegular() {
				return result, fmt.Errorf("废弃路径不是普通文件: %s", name)
			}
			deletions = append(deletions, name)
		} else if !os.IsNotExist(e) {
			return result, e
		}
	}
	report.p.TotalFiles = len(plan)
	result.RequiredBytes = needSpace
	if err = ensureFreeSpace(root, needSpace); err != nil {
		return result, err
	}
	// Historical manifests are an optimization only. Never trust local data without MD5.
	oldIndex := map[string][]localChunk{}
	// 两种任务均从正式分支读取已安装版本的历史清单。
	if old, e := a.build(ctx, bs.Main, check.CurrentVersion); e == nil {
		if ms, e := selectManifests(old, check.VoiceLanguages); e == nil {
			for _, m := range ms {
				fs, e := a.manifest(ctx, m)
				if e != nil {
					continue
				}
				for _, f := range fs {
					path, e := safePath(root, f.Name)
					if e != nil {
						continue
					}
					for _, c := range f.Chunks {
						// A handful of candidates suffices and bounds duplicate-chunk metadata.
						if len(oldIndex[c.MD5]) < 4 {
							oldIndex[c.MD5] = append(oldIndex[c.MD5], localChunk{path, c.Offset, c.Size})
						}
					}
				}
			}
		}
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	// 提高默认下载并发，同时限制并行解压和磁盘写入的资源占用。
	workers := opts.Workers
	if workers <= 0 {
		workers = 12
	}
	if workers > 24 {
		workers = 24
	}
	chunksDir, err := safePath(cache, "chunks")
	if err != nil {
		return result, err
	}
	if err = os.MkdirAll(chunksDir, 0700); err != nil {
		return result, err
	}
	var reused int64
	for i, p := range plan {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		if p.Complete {
			reused += p.File.Size
			continue
		}
		if fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
			reused += p.File.Size
			continue
		}
		report.send("downloading", "复用本地块并下载缺失资源", p.File.Name, i)
		n, e := stageFile(ctx, a, p, chunksDir, oldIndex, workers, report)
		reused += n
		if e != nil {
			return result, fmt.Errorf("更新 %s: %w", p.File.Name, e)
		}
	}
	report.send("verifying", "校验所有目标文件", "", 0)
	for _, p := range plan {
		path := p.Staged
		if p.Complete {
			path = p.Target
		}
		if !fileMatches(ctx, path, p.File.Size, p.File.MD5) {
			if e := ctx.Err(); e != nil {
				return result, e
			}
			return result, fmt.Errorf("最终文件校验失败: %s", p.File.Name)
		}
	}
	// This is the cancellation boundary. Persist intent before touching game files.
	if err = ctx.Err(); err != nil {
		return result, err
	}
	// 预下载保留已验证的 stage 和块缓存，禁止进入下方事务及提交阶段。
	if preload {
		// 最终校验通过并成功写入标记后才上报完成。
		if err = check.writePreloadMarker(cache); err != nil {
			return result, fmt.Errorf("写入预下载完成标记失败: %w", err)
		}
		result.PreDownloadCompleted = true
		result.DownloadedBytes = report.p.DownloadedBytes
		result.ReusedBytes = reused
		report.send("completed", "原神预下载完成", "", len(plan))
		return result, nil
	}
	if err = writeTransaction(root, transaction{TargetVersion: target.Tag, Region: check.Region, VoiceLanguages: check.VoiceLanguages, Deletions: deletions}); err != nil {
		return result, err
	}
	// Commit deliberately ignores cancellation. Failures leave the transaction for Run.
	report.send("committing", "提交已验证的游戏文件", "", 0)
	for _, name := range folders {
		path, e := safePath(root, name)
		if e != nil {
			return result, e
		}
		if e = os.MkdirAll(path, 0755); e != nil {
			return result, e
		}
	}
	for i, p := range plan {
		if _, err = safePath(root, p.File.Name); err != nil {
			return result, err
		}
		if !p.Complete {
			if err = os.MkdirAll(filepath.Dir(p.Target), 0755); err != nil {
				return result, err
			}
			if err = replaceFile(p.Staged, p.Target); err != nil {
				return result, fmt.Errorf("替换 %s: %w", p.File.Name, err)
			}
			result.UpdatedFiles++
		}
		report.send("committing", "提交已验证的游戏文件", p.File.Name, i+1)
	}
	for _, name := range deletions {
		path, e := safePath(root, name)
		if e != nil {
			return result, e
		}
		if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
			return result, fmt.Errorf("删除官方废弃资源 %s: %w", name, e)
		}
	}
	if err = writeVersion(root, target.Tag); err != nil {
		return result, err
	}
	if err = os.Remove(filepath.Join(root, transactionName)); err != nil {
		return result, fmt.Errorf("清除更新事务标记: %w", err)
	}
	// The installation is consistent; downloaded cache is no longer needed.
	for _, p := range plan {
		_ = os.Remove(p.Staged)
		for _, c := range p.File.Chunks {
			if path, e := safePath(chunksDir, strings.ToLower(c.MD5)); e == nil {
				_ = os.Remove(path)
			}
		}
	}
	result.DownloadedBytes = report.p.DownloadedBytes
	result.ReusedBytes = reused
	report.send("completed", "原神客户端更新完成", "", len(plan))
	return result, nil
}

// additionalSpace reserves only data still needed on this volume. A verified
// complete stage is renamed, so requires no second full-file allocation.
func additionalSpace(ctx context.Context, p plannedFile, cache string) int64 {
	if fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
		return 0
	}
	stageBytes := p.File.Size
	var cacheBytes int64
	for _, c := range p.File.Chunks {
		if _, ok := localBytes(ctx, localChunk{p.Staged, c.Offset, c.Size}, c.MD5); ok {
			stageBytes -= c.Size
			continue
		}
		if _, ok := localBytes(ctx, localChunk{p.Target, c.Offset, c.Size}, c.MD5); ok {
			continue
		}
		path, err := safePath(cache, strings.ToLower(c.MD5))
		if err == nil {
			if _, ok := localBytes(ctx, localChunk{path, 0, c.Size}, c.MD5); ok {
				continue
			}
		}
		cacheBytes += c.Size
	}
	return stageBytes + cacheBytes
}

func stageFile(ctx context.Context, a api, p plannedFile, cache string, old map[string][]localChunk, workers int, report *reporter) (int64, error) {
	// A stage file can be retained after cancellation; individual ranges are always
	// rehashed before reuse, so no separate progress bitmap is trusted.
	f, e := os.OpenFile(p.Staged, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	if e = f.Truncate(p.File.Size); e != nil {
		return 0, e
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan chunk)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	var reused int64
	// Content-addressed writes can race for equal chunks; serialize per digest.
	locks := sync.Map{}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				if ctx.Err() != nil {
					continue
				}
				lock, _ := locks.LoadOrStore(c.MD5, &sync.Mutex{})
				lk := lock.(*sync.Mutex)
				lk.Lock()
				data, downloaded, err := chunkBytes(ctx, a, c, p, cache, old)
				lk.Unlock()
				// 仅暂存文件原位校验通过时无需写入，其他复用来源仍需复制。
				if err == nil && data != nil {
					_, err = f.WriteAt(data, c.Offset)
				}
				mu.Lock()
				if err != nil {
					if first == nil {
						first = err
						cancel()
					}
				} else if downloaded == 0 {
					reused += c.Size
				}
				mu.Unlock()
				if err == nil && downloaded > 0 {
					report.downloaded(downloaded)
				}
			}
		}()
	}
loop:
	for _, c := range p.File.Chunks {
		select {
		case jobs <- c:
		case <-ctx.Done():
			break loop
		}
	}
	close(jobs)
	wg.Wait()
	if first != nil {
		return reused, first
	}
	if e = ctx.Err(); e != nil {
		return reused, e
	}
	if e = f.Sync(); e != nil {
		return reused, e
	}
	return reused, nil
}
func chunkBytes(ctx context.Context, a api, c chunk, p plannedFile, cache string, old map[string][]localChunk) ([]byte, int64, error) {
	// 成功且数据为 nil 表示分块已在正确偏移，只需统计复用字节。
	if _, ok := localBytes(ctx, localChunk{p.Staged, c.Offset, c.Size}, c.MD5); ok {
		return nil, 0, nil
	}
	if data, ok := localBytes(ctx, localChunk{p.Target, c.Offset, c.Size}, c.MD5); ok {
		return data, 0, nil
	}
	for _, loc := range old[c.MD5] {
		if loc.Size == c.Size {
			if data, ok := localBytes(ctx, loc, c.MD5); ok {
				return data, 0, nil
			}
		}
	}
	path, e := safePath(cache, strings.ToLower(c.MD5))
	if e != nil {
		return nil, 0, e
	}
	if data, ok := localBytes(ctx, localChunk{path, 0, c.Size}, c.MD5); ok {
		return data, 0, nil
	}
	address, e := c.Download.address(c.ID)
	if e != nil {
		return nil, 0, e
	}
	var data []byte
	var downloaded int64
	for attempt := 0; attempt < 3; attempt++ {
		data, e = a.resource(ctx, address, c.Compressed)
		if e != nil {
			return nil, downloaded, e
		}
		// Count accepted resource bytes once, so retries cannot inflate progress.
		downloaded = int64(len(data))
		if !matches(data, c.CompressedMD5) {
			e = errors.New("压缩块 MD5 校验失败")
			continue
		}
		data, e = decodeResource(data, c.Download.Compression, c.Size, c.MD5)
		if e == nil {
			break
		}
	}
	if e != nil {
		return nil, downloaded, e
	}
	if e = atomicWrite(path, data); e != nil {
		return nil, downloaded, e
	}
	return data, downloaded, nil
}
func atomicWrite(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".abgi-write-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return replaceFile(tmp, path)
}
func writeVersion(root, version string) error {
	path, e := safePath(root, "config.ini")
	if e != nil {
		return e
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	section := ""
	found := false
	for i, line := range lines {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			section = strings.ToLower(s[1 : len(s)-1])
		}
		if section == "general" {
			k, _, ok := strings.Cut(s, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "game_version") {
				lines[i] = "game_version=" + version
				found = true
			}
		}
	}
	if !found {
		return errors.New("config.ini 缺少 game_version，拒绝写入版本")
	}
	return atomicWrite(path, []byte(strings.Join(lines, newline)))
}
