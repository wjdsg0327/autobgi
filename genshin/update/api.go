package genshinupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type number int64

func (n *number) UnmarshalJSON(b []byte) error {
	v, e := strconv.ParseInt(strings.Trim(string(b), "\""), 10, 64)
	*n = number(v)
	return e
}

type downloadSpec struct {
	Encryption  int    `json:"encryption"`
	Compression int    `json:"compression"`
	Prefix      string `json:"url_prefix"`
	Suffix      string `json:"url_suffix"`
}

func (d downloadSpec) address(id string) (string, error) {
	if d.Encryption != 0 || (d.Compression != 0 && d.Compression != 1) {
		return "", fmt.Errorf("不支持的 Sophon 加密/压缩: %d/%d", d.Encryption, d.Compression)
	}
	if id == "" || strings.ContainsAny(id, "/\\?#") {
		return "", fmt.Errorf("无效 Sophon ID %q", id)
	}
	s := strings.TrimRight(d.Prefix, "/") + "/" + id + d.Suffix
	u, e := url.Parse(s)
	if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return "", fmt.Errorf("无效下载地址")
	}
	return s, nil
}

type manifestMeta struct {
	Matching string `json:"matching_field"`
	Manifest struct {
		ID           string `json:"id"`
		Checksum     string `json:"checksum"`
		Compressed   number `json:"compressed_size"`
		Uncompressed number `json:"uncompressed_size"`
	} `json:"manifest"`
	Download downloadSpec `json:"manifest_download"`
	Chunks   downloadSpec `json:"chunk_download"`
	Stats    struct {
		Compressed   number `json:"compressed_size"`
		Uncompressed number `json:"uncompressed_size"`
	} `json:"stats"`
}
type build struct {
	ID        string         `json:"build_id"`
	Tag       string         `json:"tag"`
	Manifests []manifestMeta `json:"manifests"`
	Patch     *patchBuild
}
type branch struct {
	PackageID string   `json:"package_id"`
	Branch    string   `json:"branch"`
	Password  string   `json:"password"`
	Tag       string   `json:"tag"`
	DiffTags  []string `json:"diff_tags"`
}
type patchStats struct {
	Compressed   number `json:"compressed_size"`
	Uncompressed number `json:"uncompressed_size"`
	FileCount    number `json:"file_count"`
	ChunkCount   number `json:"chunk_count"`
}
type patchManifestMeta struct {
	Matching string `json:"matching_field"`
	Manifest struct {
		ID           string `json:"id"`
		Checksum     string `json:"checksum"`
		Compressed   number `json:"compressed_size"`
		Uncompressed number `json:"uncompressed_size"`
	} `json:"manifest"`
	DiffDownload     downloadSpec          `json:"diff_download"`
	ManifestDownload downloadSpec          `json:"manifest_download"`
	Stats            map[string]patchStats `json:"stats"`
}
type patchBuild struct {
	BuildID   string              `json:"build_id"`
	PatchID   string              `json:"patch_id"`
	Tag       string              `json:"tag"`
	Manifests []patchManifestMeta `json:"manifests"`
}
type api struct {
	client                          *http.Client
	hyp, downloader, launcher, game string
}

func newAPI(opts Options, region Region) api {
	client := opts.HTTPClient
	if client == nil {
		// 为并发分块下载保留足够的同源连接，沿用默认代理和拨号策略。
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns = 64
		transport.MaxIdleConnsPerHost = 32
		transport.MaxConnsPerHost = 32
		transport.IdleConnTimeout = 90 * time.Second
		transport.TLSHandshakeTimeout = 10 * time.Second
		transport.ForceAttemptHTTP2 = true
		client = &http.Client{Transport: transport, Timeout: 2 * time.Minute}
	}
	a := api{client: client, hyp: "https://hyp-api.mihoyo.com", downloader: "https://downloader-api.mihoyo.com", launcher: "jGHBHlcOq1", game: "1Z8W5NHUQb"}
	switch region {
	case RegionGlobal:
		a.hyp = "https://sg-hyp-api.hoyoverse.com"
		a.downloader = "https://sg-downloader-api.hoyoverse.com"
		a.launcher = "VYTpXlbWo8"
		a.game = "gopR6Cufr3"
	case RegionBilibili:
		a.launcher = "umfgRO5gh5"
		a.game = "T2S0Gz4Dr2"
	}
	return a
}
func (a api) get(ctx context.Context, address string, out any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "ABGI-GenshinUpdater/1.0")
	resp, e := a.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("官方 API HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if e != nil {
		return e
	}
	if len(b) > 4<<20 {
		return fmt.Errorf("官方 API 响应过大")
	}
	var wrap struct {
		Code    int             `json:"retcode"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if e = json.Unmarshal(b, &wrap); e != nil {
		return fmt.Errorf("解析官方 API: %w", e)
	}
	if wrap.Code != 0 || len(wrap.Data) == 0 || string(wrap.Data) == "null" {
		return fmt.Errorf("官方 API 错误 %d: %s", wrap.Code, wrap.Message)
	}
	return json.Unmarshal(wrap.Data, out)
}

// post 用于 Sophon 的空请求体 POST 查询接口。
func (a api) post(ctx context.Context, address string, out any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(""))
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "ABGI-GenshinUpdater/1.0")
	req.Header.Set("Content-Type", "application/json")
	resp, e := a.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("官方 API HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if e != nil || len(b) > 4<<20 {
		if e != nil {
			return e
		}
		return fmt.Errorf("官方 API 响应过大")
	}
	var wrap struct {
		Code    int             `json:"retcode"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if e = json.Unmarshal(b, &wrap); e != nil {
		return fmt.Errorf("解析官方 API: %w", e)
	}
	if wrap.Code != 0 || len(wrap.Data) == 0 || string(wrap.Data) == "null" {
		return fmt.Errorf("官方 API 错误 %d: %s", wrap.Code, wrap.Message)
	}
	return json.Unmarshal(wrap.Data, out)
}
func (a api) patch(ctx context.Context, b branch, tag string) (patchBuild, error) {
	q := url.Values{"branch": {b.Branch}, "package_id": {b.PackageID}, "password": {b.Password}, "tag": {tag}}
	var out patchBuild
	e := a.post(ctx, a.downloader+"/downloader/sophon_chunk/api/getPatchBuild?"+q.Encode(), &out)
	if e == nil && (!validVersion(out.Tag) || out.Tag != tag || out.BuildID == "" || out.PatchID == "" || len(out.Manifests) == 0) {
		e = fmt.Errorf("Sophon 增量构建无效")
	}
	return out, e
}

// gameBranches 保存同一次官方查询返回的正式分支和可选预下载分支。
type gameBranches struct {
	Main        branch
	PreDownload *branch
}

// branches 保留只取正式分支的调用方式。
func (a api) branches(ctx context.Context) (branch, error) {
	bs, err := a.fetchBranches(ctx)
	return bs.Main, err
}

// fetchBranches 单独解析可选字段，避免预下载数据异常影响正式更新。
func (a api) fetchBranches(ctx context.Context) (gameBranches, error) {
	var data struct {
		Branches []struct {
			Game struct {
				ID string `json:"id"`
			} `json:"game"`
			Main        branch          `json:"main"`
			PreDownload json.RawMessage `json:"pre_download"`
		} `json:"game_branches"`
	}
	q := url.Values{"launcher_id": {a.launcher}, "language": {"zh-cn"}, "game_ids[]": {a.game}}
	e := a.get(ctx, a.hyp+"/hyp/hyp-connect/api/getGameBranches?"+q.Encode(), &data)
	if e != nil {
		return gameBranches{}, e
	}
	for _, b := range data.Branches {
		if b.Game.ID == a.game && b.Main.PackageID != "" && validVersion(b.Main.Tag) && b.Main.Branch == "main" {
			bs := gameBranches{Main: b.Main}
			// 格式异常时保留无效分支，让预下载校验单独报告错误。
			if len(b.PreDownload) != 0 && json.Unmarshal(b.PreDownload, &bs.PreDownload) != nil {
				bs.PreDownload = &branch{}
			}
			return bs, nil
		}
	}
	return gameBranches{}, fmt.Errorf("官方 API 未返回原神正式分支")
}
func (a api) build(ctx context.Context, b branch, tag string) (build, error) {
	q := url.Values{"branch": {b.Branch}, "package_id": {b.PackageID}, "password": {b.Password}}
	if tag != "" {
		q.Set("tag", tag)
	}
	var result build
	err := a.get(ctx, a.downloader+"/downloader/sophon_chunk/api/getBuild?"+q.Encode(), &result)
	if err == nil && (!validVersion(result.Tag) || len(result.Manifests) == 0 || result.ID == "") {
		err = fmt.Errorf("Sophon 构建缺少版本或清单")
	}
	if err == nil && tag != "" && result.Tag != tag {
		err = fmt.Errorf("Sophon 历史版本不匹配: %s != %s", result.Tag, tag)
	}
	return result, err
}
func (a api) deprecated(ctx context.Context) ([]string, error) {
	q := url.Values{"launcher_id": {a.launcher}, "language": {"zh-cn"}, "game_ids[]": {a.game}, "channel": {"1"}, "sub_channel": {"1"}}
	if a.launcher == "umfgRO5gh5" {
		q.Set("channel", "14")
		q.Set("sub_channel", "0")
	}
	var data struct {
		Configs []struct {
			Game struct {
				ID string `json:"id"`
			} `json:"game"`
			Files []struct {
				Name string `json:"name"`
			} `json:"deprecated_files"`
		} `json:"deprecated_file_configs"`
	}
	if err := a.get(ctx, a.hyp+"/hyp/hyp-connect/api/getGameDeprecatedFileConfigs?"+q.Encode(), &data); err != nil {
		return nil, err
	}
	for _, c := range data.Configs {
		if c.Game.ID == a.game {
			var names []string
			for _, f := range c.Files {
				names = append(names, f.Name)
			}
			return names, nil
		}
	}
	return nil, fmt.Errorf("官方 API 未返回原神废弃文件配置")
}

func selectManifests(b build, voices []string) ([]manifestMeta, error) {
	wanted := map[string]bool{"game": true}
	for _, v := range voices {
		wanted[v] = true
	}
	var out []manifestMeta
	for _, m := range b.Manifests {
		if wanted[m.Matching] {
			out = append(out, m)
			delete(wanted, m.Matching)
		}
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("Sophon 构建缺少请求的游戏/语音包: %v", wanted)
	}
	return out, nil
}
func selectPatchManifests(b patchBuild, voices []string) ([]patchManifestMeta, error) {
	wanted := map[string]bool{"game": true}
	for _, v := range voices {
		wanted[v] = true
	}
	var out []patchManifestMeta
	for _, m := range b.Manifests {
		if wanted[m.Matching] {
			out = append(out, m)
			delete(wanted, m.Matching)
		}
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("Sophon 增量构建缺少请求的游戏/语音包: %v", wanted)
	}
	return out, nil
}
func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// prepare 只加载正式构建，保留分支快照供 Check 后续查询。
func prepare(ctx context.Context, opts Options) (CheckResult, api, gameBranches, build, error) {
	var result CheckResult
	inst, err := detect(opts)
	if err != nil {
		return result, api{}, gameBranches{}, build{}, err
	}
	result.Installation = inst
	txn, err := readTransaction(inst.GameDir)
	if err != nil {
		return result, api{}, gameBranches{}, build{}, err
	}
	if txn != nil {
		if txn.Region != inst.Region {
			return result, api{}, gameBranches{}, build{}, fmt.Errorf("恢复事务的区服与当前安装不一致")
		}
		inst.VoiceLanguages = txn.VoiceLanguages
		result.VoiceLanguages = txn.VoiceLanguages
	}
	a := newAPI(opts, inst.Region)
	b, err := a.fetchBranches(ctx)
	if err != nil {
		return result, a, b, build{}, err
	}
	targetTag := b.Main.Tag
	if txn != nil {
		targetTag = txn.TargetVersion
	}
	var target build
	// 增量接口失败时静默回退到原有完整构建接口。
	if txn == nil && contains(b.Main.DiffTags, inst.CurrentVersion) {
		if pb, pe := a.patch(ctx, b.Main, targetTag); pe == nil {
			if pms, selectErr := selectPatchManifests(pb, inst.VoiceLanguages); selectErr == nil {
				target = build{ID: pb.BuildID, Tag: pb.Tag, Patch: &pb}
				for _, m := range pms {
					if s, ok := m.Stats[inst.CurrentVersion]; ok {
						result.DownloadBytes += int64(s.Compressed)
						result.RequiredBytes += int64(s.Uncompressed)
					}
				}
			}
		}
	}
	if target.Patch == nil {
		target, err = a.build(ctx, b.Main, targetTag)
	}
	if err != nil {
		return result, a, b, target, err
	}
	var ms []manifestMeta
	if target.Patch == nil {
		ms, err = selectManifests(target, inst.VoiceLanguages)
	} else {
		_, err = selectPatchManifests(*target.Patch, inst.VoiceLanguages)
	}
	if err != nil {
		return result, a, b, target, err
	}
	result.LatestVersion = target.Tag
	result.UpdateAvailable = txn != nil || versionLess(inst.CurrentVersion, target.Tag)
	for _, m := range ms {
		result.DownloadBytes += int64(m.Stats.Compressed)
		result.RequiredBytes += int64(m.Stats.Uncompressed)
	}
	return result, a, b, target, nil
}
func versionLess(a, b string) bool {
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.ParseUint(aa[i], 10, 64)
		y, _ := strconv.ParseUint(bb[i], 10, 64)
		if x != y {
			return x < y
		}
	}
	return false
}
func check(ctx context.Context, opts Options) (CheckResult, error) {
	r, a, bs, _, e := prepare(ctx, opts)
	r.RecoveryRequired = RecoveryRequired(opts)
	if e != nil || r.RecoveryRequired {
		return r, e
	}
	// 正式检查已完成，预下载失败或超时仅记录在独立字段。
	preCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := a.preloadBuild(preCtx, bs, &r); err != nil {
		r.PreDownloadError = err.Error()
	}
	return r, nil
}
