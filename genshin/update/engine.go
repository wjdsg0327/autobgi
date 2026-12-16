package genshinupdate

import (
	"bufio"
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

	"github.com/aesterial/hdiff-go/patch"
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

// patchManifest 保存解码后的增量资产索引。
type patchManifest struct {
	SophonPatchProto
	DiffDownload downloadSpec
}

// patchManifest 下载并校验增量清单。
func (a api) patchManifest(ctx context.Context, m patchManifestMeta) (patchManifest, error) {
	address, err := m.ManifestDownload.address(m.Manifest.ID)
	if err != nil {
		return patchManifest{}, err
	}
	b, err := a.resource(ctx, address, int64(m.Manifest.Compressed))
	if err != nil {
		return patchManifest{}, err
	}
	b, err = decodeResource(b, m.ManifestDownload.Compression, int64(m.Manifest.Uncompressed), m.Manifest.Checksum)
	if err != nil {
		return patchManifest{}, fmt.Errorf("增量清单 %s: %w", m.Matching, err)
	}
	p, err := parsePatchProto(b)
	return patchManifest{SophonPatchProto: p, DiffDownload: m.DiffDownload}, err
}

// patchFile 保存单个目标文件采用的 patch 方式及数据块。
type patchFile struct {
	plannedFile
	mode  string
	chunk SophonPatchAssetChunk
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
	if target.Patch != nil {
		return runPatch(ctx, opts, callback, preload, result, report, check, a, bs, target, root, cache, rel, txn)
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

// runPatch 执行增量下载、合成与和完整更新相同的安全提交流程。
func runPatch(ctx context.Context, opts Options, callback func(Progress), preload bool, result Result, report *reporter, check CheckResult, a api, bs gameBranches, target build, root, cache, rel string, txn *transaction) (Result, error) {
	selected, err := selectPatchManifests(*target.Patch, check.VoiceLanguages)
	if err != nil {
		return result, err
	}
	var manifests []patchManifest
	for _, meta := range selected {
		m, e := a.patchManifest(ctx, meta)
		if e != nil {
			return result, e
		}
		manifests = append(manifests, m)
	}
	type assetRef struct {
		asset        SophonPatchAssetProperty
		chunk        SophonPatchAssetChunk
		meta         patchManifestMeta
		downloadSpec downloadSpec
	}
	assets := map[string]assetRef{}
	var unused []string
	for i, pm := range manifests {
		for _, asset := range pm.PatchAssets {
			if len(asset.AssetInfos) == 0 {
				continue
			}
			var chosen *SophonPatchAssetChunk
			for _, info := range asset.AssetInfos {
				if info.VersionTag == check.CurrentVersion {
					c := info.Chunk
					chosen = &c
					break
				}
			}
			if chosen != nil {
				key := strings.ToLower(strings.ReplaceAll(asset.AssetName, "\\", "/"))
				if _, ok := assets[key]; ok {
					return result, fmt.Errorf("重复 Patch 文件路径: %s", asset.AssetName)
				}
				assets[key] = assetRef{asset: asset, chunk: *chosen, meta: selected[i], downloadSpec: manifests[i].DiffDownload}
			}
		}
		for _, u := range pm.UnusedAssets {
			if u.VersionTag == check.CurrentVersion {
				for _, group := range u.AssetInfos {
					for _, f := range group.Assets {
						unused = append(unused, f.FileName)
					}
				}
			}
		}
	}
	var plan []patchFile
	paths := map[string]bool{}
	reserved := strings.ToLower(filepath.ToSlash(rel))
	for _, ref := range assets {
		f := gameFile{Name: ref.asset.AssetName, MD5: ref.asset.AssetHashMd5, Size: ref.asset.AssetSize}
		key := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
		if key == transactionName || key == "config.ini" || key == ".abgi-update.lock" || key == reserved || strings.HasPrefix(key, reserved+"/") {
			return result, fmt.Errorf("Patch 清单覆盖保留路径: %s", f.Name)
		}
		if paths[key] {
			return result, fmt.Errorf("重复 Patch 路径: %s", f.Name)
		}
		paths[key] = true
		path, e := safePath(root, f.Name)
		if e != nil {
			return result, e
		}
		stage, e := safePath(cache, stageName(f))
		if e != nil {
			return result, e
		}
		p := patchFile{plannedFile: plannedFile{File: f, Target: path, Staged: stage}, chunk: ref.chunk}
		p.Complete = fileMatches(ctx, path, f.Size, f.MD5)
		if p.chunk.VersionTag == check.CurrentVersion {
			if p.chunk.OriginalFileName == "" {
				p.mode = "copy"
			} else {
				p.mode = "patch"
			}
		} else {
			p.mode = "download"
		}
		if p.Complete {
			p.mode = "complete"
		}
		plan = append(plan, p)
	}
	// 合并补丁清单删除项与官方废弃文件。
	deprecated := unused
	if txn != nil {
		deprecated = append(deprecated, txn.Deletions...)
	} else if !preload {
		d, e := a.deprecated(ctx)
		if e != nil {
			return result, e
		}
		deprecated = append(deprecated, d...)
	}
	deleteSet := map[string]bool{}
	var deletions []string
	for _, name := range deprecated {
		key := strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
		if paths[key] || deleteSet[key] {
			continue
		}
		if key == transactionName || key == "config.ini" || key == ".abgi-update.lock" || key == reserved || strings.HasPrefix(key, reserved+"/") {
			return result, fmt.Errorf("删除清单包含保留路径: %s", name)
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
			deleteSet[key] = true
		} else if !os.IsNotExist(e) {
			return result, e
		}
	}
	patchesDir, err := safePath(cache, "patches")
	if err != nil {
		return result, err
	}
	if err = os.MkdirAll(patchesDir, 0700); err != nil {
		return result, err
	}
	type neededPatch struct {
		chunk        SophonPatchAssetChunk
		downloadSpec downloadSpec
	}
	needed := map[string]neededPatch{}
	patchSpecs := map[string]downloadSpec{}
	var needSpace int64
	var fullDownloadBytes int64
	for i := range plan {
		p := &plan[i]
		if p.Complete {
			continue
		}
		if fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
			continue
		}
		if p.mode == "download" {
			needSpace += p.File.Size
			fullDownloadBytes += p.File.Size
			continue
		}
		c := p.chunk
		oldPath, e := safePath(root, c.OriginalFileName)
		if p.mode == "patch" && (e != nil || !fileMatches(ctx, oldPath, c.OriginalFileLength, c.OriginalFileMd5)) {
			p.mode = "download"
			needSpace += p.File.Size
			fullDownloadBytes += p.File.Size
			continue
		}
		ref := assets[strings.ToLower(strings.ReplaceAll(p.File.Name, "\\", "/"))]
		if _, exists := needed[c.PatchName]; !exists {
			needed[c.PatchName] = neededPatch{chunk: c, downloadSpec: ref.downloadSpec}
			patchSpecs[c.PatchName] = ref.downloadSpec
			needSpace += c.PatchSize
		}
		needSpace += p.File.Size
	}
	var patchDownloadBytes int64
	for _, item := range needed {
		patchDownloadBytes += item.chunk.PatchSize
	}
	report.p.DownloadBytes = patchDownloadBytes + fullDownloadBytes
	result.RequiredBytes = needSpace
	if err = ensureFreeSpace(root, needSpace); err != nil {
		return result, err
	}
	for name, item := range needed {
		c := item.chunk
		if name == "" || !validMD5(c.PatchMd5) || c.PatchSize <= 0 || c.PatchOffset < 0 || c.PatchLength <= 0 || c.PatchOffset > c.PatchSize-c.PatchLength {
			return result, fmt.Errorf("无效 Patch 资源: %s", name)
		}
	}
	for name, item := range needed {
		c := item.chunk
		path, e := safePath(patchesDir, name)
		if e != nil {
			return result, e
		}
		if fileMatches(ctx, path, c.PatchSize, c.PatchMd5) {
			continue
		}
		address, e := patchSpecs[name].address(name)
		if e != nil {
			address = ""
		}
		if address == "" {
			return result, fmt.Errorf("Patch 下载地址无效: %s", name)
		}
		if e = downloadPatch(ctx, a, path, address, c.PatchSize, c.PatchMd5, report); e != nil {
			return result, e
		}
	}
	var full *build
	var fullFiles map[string]gameFile
	loadFull := func() error {
		if full != nil {
			return nil
		}
		b := bs.Main
		if preload {
			if bs.PreDownload == nil {
				return errors.New("预下载分支缺失")
			}
			b = *bs.PreDownload
		}
		x, e := a.build(ctx, b, target.Tag)
		if e != nil {
			return e
		}
		ms, e := selectManifests(x, check.VoiceLanguages)
		if e != nil {
			return e
		}
		fullFiles = map[string]gameFile{}
		for _, m := range ms {
			fs, e := a.manifest(ctx, m)
			if e != nil {
				return e
			}
			for _, f := range fs {
				fullFiles[strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))] = f
			}
		}
		full = &x
		return nil
	}
	for i := range plan {
		p := &plan[i]
		if p.Complete || fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
			continue
		}
		report.send("downloading", "下载并合成增量资源", p.File.Name, i)
		if p.mode == "copy" || p.mode == "patch" {
			patchPath, e := safePath(patchesDir, p.chunk.PatchName)
			if e != nil {
				return result, e
			}
			if p.chunk.PatchOffset < 0 || p.chunk.PatchLength <= 0 || p.chunk.PatchOffset > p.chunk.PatchSize-p.chunk.PatchLength {
				return result, fmt.Errorf("Patch 分段越界: %s", p.File.Name)
			}
			src, e := os.Open(patchPath)
			if e != nil {
				return result, e
			}
			section := io.NewSectionReader(src, p.chunk.PatchOffset, p.chunk.PatchLength)
			if p.mode == "patch" {
				old, e := safePath(root, p.chunk.OriginalFileName)
				if e == nil && fileMatches(ctx, old, p.chunk.OriginalFileLength, p.chunk.OriginalFileMd5) {
					patched := func() bool {
						oldFile, e := os.Open(old)
						if e != nil {
							return false
						}
						defer oldFile.Close()
						outFile, e := os.Create(p.Staged)
						if e != nil {
							return false
						}
						bw := bufio.NewWriterSize(outFile, 1<<20)
						e = patch.ApplyTo(oldFile, p.chunk.OriginalFileLength, section, p.chunk.PatchLength, bw)
						if e == nil {
							e = bw.Flush()
						}
						if e == nil {
							e = outFile.Sync()
						}
						closeErr := outFile.Close()
						if e == nil {
							e = closeErr
						}
						if e != nil {
							_ = os.Remove(p.Staged)
							return false
						}
						if fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
							return true
						}
						_ = os.Remove(p.Staged)
						return false
					}()
					if patched {
						_ = src.Close()
						continue
					}
				}
			}
			if p.mode == "copy" {
				out, e := os.Create(p.Staged)
				if e == nil {
					_, e = io.Copy(out, section)
					if e == nil {
						e = out.Sync()
					}
					ce := out.Close()
					if e == nil {
						e = ce
					}
				}
				if e == nil && fileMatches(ctx, p.Staged, p.File.Size, p.File.MD5) {
					_ = src.Close()
					continue
				}
			}
			_ = src.Close()
			p.mode = "download"
		}
		if p.mode == "download" {
			if err = loadFull(); err != nil {
				return result, err
			}
			f, ok := fullFiles[strings.ToLower(strings.ReplaceAll(p.File.Name, "\\", "/"))]
			if !ok {
				return result, fmt.Errorf("完整清单缺少文件: %s", p.File.Name)
			}
			p.File = f
			if err = os.MkdirAll(filepath.Dir(p.Staged), 0700); err != nil {
				return result, err
			}
			_, err = stageFile(ctx, a, p.plannedFile, filepath.Join(cache, "chunks"), nil, 12, report)
			if err != nil {
				return result, err
			}
		}
	}
	report.send("verifying", "校验所有目标文件", "", 0)
	for _, p := range plan {
		path := p.Staged
		if p.Complete {
			path = p.Target
		}
		if !fileMatches(ctx, path, p.File.Size, p.File.MD5) {
			return result, fmt.Errorf("最终文件校验失败: %s", p.File.Name)
		}
	}
	if preload {
		if err = check.writePreloadMarker(cache); err != nil {
			return result, err
		}
		result.PreDownloadCompleted = true
		result.DownloadedBytes = report.p.DownloadedBytes
		report.send("completed", "原神预下载完成", "", len(plan))
		return result, nil
	}
	if err = writeTransaction(root, transaction{TargetVersion: target.Tag, Region: check.Region, VoiceLanguages: check.VoiceLanguages, Deletions: deletions}); err != nil {
		return result, err
	}
	report.send("committing", "提交已验证的游戏文件", "", 0)
	for _, p := range plan {
		if !p.Complete {
			if err = os.MkdirAll(filepath.Dir(p.Target), 0755); err != nil {
				return result, err
			}
			if err = replaceFile(p.Staged, p.Target); err != nil {
				return result, err
			}
			result.UpdatedFiles++
		}
	}
	for _, name := range deletions {
		path, e := safePath(root, name)
		if e != nil {
			return result, e
		}
		if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
			return result, e
		}
	}
	if err = writeVersion(root, target.Tag); err != nil {
		return result, err
	}
	if err = os.Remove(filepath.Join(root, transactionName)); err != nil {
		return result, err
	}
	for _, p := range plan {
		_ = os.Remove(p.Staged)
	}
	_ = os.RemoveAll(patchesDir)
	result.DownloadedBytes = report.p.DownloadedBytes
	report.send("completed", "原神客户端更新完成", "", len(plan))
	return result, nil
}

// downloadPatch 下载并校验补丁文件，进度按实际接收字节更新。
func downloadPatch(ctx context.Context, a api, path, address string, size int64, hash string, report *reporter) error {
	req, e := newRequest(ctx, address)
	if e != nil {
		return e
	}
	resp, e := a.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Patch 下载 HTTP %d", resp.StatusCode)
	}
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	h := md5.New()
	n, e := io.Copy(io.MultiWriter(f, h), contextReader{ctx, resp.Body})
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
	report.downloaded(n)
	if n != size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), hash) {
		_ = os.Remove(path)
		return errors.New("Patch 大小或 MD5 校验失败")
	}
	return nil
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
