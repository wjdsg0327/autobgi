package genshinupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
)

// 完成标记仅描述通过最终校验的预下载构建和语音选择。
const preloadReadyName = ".abgi-preload-ready.json"

type preloadMarker struct {
	Version        string   `json:"version"`
	BuildID        string   `json:"buildId"`
	Region         Region   `json:"region"`
	VoiceLanguages []string `json:"voiceLanguages"`
}

// 排序副本，保留调用方的语音顺序，空语音列表也写为数组。
func (r CheckResult) preloadMarker() preloadMarker {
	voices := append([]string{}, r.VoiceLanguages...)
	slices.Sort(voices)
	return preloadMarker{Version: r.PreDownloadVersion, BuildID: r.preDownloadBuildID, Region: r.Region, VoiceLanguages: voices}
}

// 标记缺失、损坏或缓存路径无效时，仅视为未完成。
func (r CheckResult) preloadReady(configured string) bool {
	cache, _, err := cacheDir(r.GameDir, configured)
	if err != nil {
		return false
	}
	path, err := safePath(cache, preloadReadyName)
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	var saved preloadMarker
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.VoiceLanguages == nil {
		return false
	}
	// 语音顺序不影响匹配，同版本重新发布的构建必须重新校验。
	want := r.preloadMarker()
	slices.Sort(saved.VoiceLanguages)
	return saved.Version == want.Version && saved.BuildID == want.BuildID && saved.Region == want.Region &&
		slices.Equal(saved.VoiceLanguages, want.VoiceLanguages)
}

// 使用缓存目录内的临时文件原子替换完成标记。
func (r CheckResult) writePreloadMarker(cache string) error {
	path, err := safePath(cache, preloadReadyName)
	if err != nil {
		return err
	}
	data, err := json.Marshal(r.preloadMarker())
	if err != nil {
		return err
	}
	return atomicWrite(path, data)
}

// preloadBuild 仅在分支、构建和所选语音全部通过校验后发布预下载信息。
func (a api) preloadBuild(ctx context.Context, bs gameBranches, r *CheckResult) (build, error) {
	pre := bs.PreDownload
	if pre == nil || r.RecoveryRequired {
		return build{}, nil
	}
	if pre.PackageID == "" || pre.Branch != "predownload" || !validVersion(pre.Tag) {
		return build{}, errors.New("官方预下载分支信息无效")
	}
	if !versionLess(r.CurrentVersion, pre.Tag) || !versionLess(bs.Main.Tag, pre.Tag) {
		return build{}, nil
	}
	var target build
	var ms []manifestMeta
	if contains(pre.DiffTags, r.CurrentVersion) {
		if pb, patchErr := a.patch(ctx, *pre, pre.Tag); patchErr == nil {
			if pms, selectErr := selectPatchManifests(pb, r.VoiceLanguages); selectErr == nil {
				target = build{ID: pb.BuildID, Tag: pb.Tag, Patch: &pb}
				for _, m := range pms {
					if s, ok := m.Stats[r.CurrentVersion]; ok {
						r.PreDownloadBytes += int64(s.Compressed)
						r.PreDownloadRequiredBytes += int64(s.Uncompressed)
					}
				}
			}
		}
	}
	if target.Patch == nil {
		var err error
		target, err = a.build(ctx, *pre, "")
		if err != nil {
			return build{}, err
		}
		if target.Tag != pre.Tag {
			return build{}, fmt.Errorf("预下载构建版本不匹配: %s != %s", target.Tag, pre.Tag)
		}
		ms, err = selectManifests(target, r.VoiceLanguages)
		if err != nil {
			return build{}, err
		}
	}
	// 统计与正式检查保持相同口径，实际空间需求在规划时计算。
	r.PreDownloadAvailable = true
	r.PreDownloadVersion = target.Tag
	r.preDownloadBuildID = target.ID
	if target.Patch == nil {
		for _, m := range ms {
			r.PreDownloadBytes += int64(m.Stats.Compressed)
			r.PreDownloadRequiredBytes += int64(m.Stats.Uncompressed)
		}
	}
	return target, nil
}

// preparePreload 在联网前拒绝待恢复的安装，目标不可用时直接终止。
func preparePreload(ctx context.Context, opts Options) (CheckResult, api, gameBranches, build, error) {
	inst, err := detect(opts)
	r := CheckResult{Installation: inst}
	if err != nil {
		return r, api{}, gameBranches{}, build{}, err
	}
	txn, err := readTransaction(inst.GameDir)
	if err != nil {
		return r, api{}, gameBranches{}, build{}, fmt.Errorf("无法确认更新事务，拒绝预下载: %w", err)
	}
	if txn != nil || inst.RecoveryRequired {
		return r, api{}, gameBranches{}, build{}, errPreloadRecovery
	}
	// 同时保留正式分支，供引擎读取已安装版本的历史块索引。
	a := newAPI(opts, inst.Region)
	bs, err := a.fetchBranches(ctx)
	if err != nil {
		return r, a, bs, build{}, err
	}
	target, err := a.preloadBuild(ctx, bs, &r)
	if err != nil {
		return r, a, bs, build{}, err
	}
	if !r.PreDownloadAvailable {
		return r, a, bs, build{}, errors.New("官方暂未开放适用于当前版本的预下载")
	}
	// 任务通用字段指向本次预下载目标，正式更新可用性仍以主分支为准。
	r.LatestVersion = target.Tag
	r.UpdateAvailable = versionLess(inst.CurrentVersion, bs.Main.Tag)
	r.DownloadBytes = r.PreDownloadBytes
	r.RequiredBytes = r.PreDownloadRequiredBytes
	return r, a, bs, target, nil
}

// 锁前和锁后发现恢复事务时使用同一拒绝原因。
var errPreloadRecovery = errors.New("存在未完成的更新事务，请先恢复正式更新再预下载")
