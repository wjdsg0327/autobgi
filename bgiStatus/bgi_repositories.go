package bgiStatus

import (
	"auto-bgi/config"
	"auto-bgi/tools"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// GetBGIUpdateRepositories 返回内置仓库、自定义仓库以及当前持久化选择。
func GetBGIUpdateRepositories(c *gin.Context) {
	c.Header("Cache-Control", "no-store") // 中文注释：仓库列表和选择即时读取，浏览器不能复用旧配置。
	repositories, err := config.GetBGIUpdateRepositories()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "读取 BGI 更新仓库失败：" + err.Error()})
		return
	}
	c.JSON(http.StatusOK, repositories)
}

// SaveBGIUpdateRepositories 与在线更新共用维护资格，避免正在查询或安装时切换仓库。
func SaveBGIUpdateRepositories(c *gin.Context) {
	// 配置版本只参与本次并发检查，不进入持久化的仓库配置。
	var next struct {
		config.BGIUpdateConfig
		ExpectedRevision string `json:"expectedRevision"`
	}
	if err := c.ShouldBindJSON(&next); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "BGI 更新仓库参数无效：" + err.Error()})
		return
	}
	// 中文注释：锁顺序固定为维护资格在前、配置锁在后，其他保存入口也遵守相同约定。
	release, ok := tools.TryBeginProgramMaintenance()
	if !ok {
		c.JSON(http.StatusConflict, gin.H{"message": tools.ErrProgramMaintenanceBusy.Error()})
		return
	}
	defer release()
	repositories, err := config.SaveBGIUpdateRepositoriesIfCurrent(next.BGIUpdateConfig, next.ExpectedRevision)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, config.ErrBGIUpdateConfigConflict) {
			status = http.StatusConflict
		} else if errors.Is(err, config.ErrInvalidBGIUpdateConfig) {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"message": "保存 BGI 更新仓库失败：" + err.Error()})
		return
	}
	c.JSON(http.StatusOK, repositories)
}

// bgiUpdateRepositoryExpectation 使用指针区分未提供字段和显式空值，避免旧页面误启动其他源。
type bgiUpdateRepositoryExpectation struct {
	RepositoryID  *string `json:"repositoryId"`
	RepositoryURL *string `json:"repositoryUrl"`
}

// matches 只校验调用方实际提供的字段，不带字段的托盘和旧接口仍使用当前保存选择。
func (expected bgiUpdateRepositoryExpectation) matches(repository config.BGIUpdateRepository) bool {
	return (expected.RepositoryID == nil || *expected.RepositoryID == repository.ID) &&
		(expected.RepositoryURL == nil || *expected.RepositoryURL == repository.URL)
}

// readBGIUpdateRepositoryExpectation 兼容旧版空请求体，同时拒绝格式错误的仓库参数。
func readBGIUpdateRepositoryExpectation(c *gin.Context) (bgiUpdateRepositoryExpectation, error) {
	var expected bgiUpdateRepositoryExpectation
	if c.Request.Body == nil {
		return expected, nil
	}
	err := json.NewDecoder(io.LimitReader(c.Request.Body, 1<<20)).Decode(&expected)
	if errors.Is(err, io.EOF) {
		return expected, nil
	}
	return expected, err
}

// GetBgiUpdateInfoForRepository 按固定仓库读取发布和附件，供已占用维护资格的更新事务复用。
func GetBgiUpdateInfoForRepository(repository config.BGIUpdateRepository) (VersionInfo, error) {
	return getBgiUpdateInfoForRepository(&http.Client{Timeout: 30 * time.Second}, repository)
}

// getBgiUpdateInfoForRepository 注入网络客户端以验证平台适配，不触发真实下载或安装。
func getBgiUpdateInfoForRepository(client *http.Client, repository config.BGIUpdateRepository) (VersionInfo, error) {
	parsed, err := url.ParseRequestURI(repository.URL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return VersionInfo{}, errors.New("BGI 更新仓库地址无效")
	}
	// 中文注释：配置层已经规范化为仓库首页，此处仍限定平台主机，避免错误配置改变请求目标。
	var info VersionInfo
	switch repository.Provider {
	case "cnb":
		if parsed.Host != "cnb.cool" || strings.Trim(parsed.Path, "/") == "" {
			return VersionInfo{}, errors.New("CNB 更新仓库地址无效")
		}
		info, err = getYDVersionInfo(client, strings.TrimRight(repository.URL, "/")+"/-/releases")
	case "github":
		if parsed.Host != "github.com" || len(strings.Split(strings.Trim(parsed.Path, "/"), "/")) != 2 {
			return VersionInfo{}, errors.New("GitHub 更新仓库地址无效")
		}
		info, err = getGitHubVersionInfo(client, "https://api.github.com/repos/"+strings.Trim(parsed.EscapedPath(), "/")+"/releases")
	default:
		return VersionInfo{}, errors.New("不支持的 BGI 更新仓库平台")
	}
	if err != nil {
		return VersionInfo{}, err
	}
	info.Repository = repository // 中文注释：返回实际查询源，与版本、大小和附件地址组成同一份快照。
	return info, nil
}

// getGitHubVersionInfo 读取 GitHub 发布列表，跳过草稿、保留预发布并使用首个有效发布。
func getGitHubVersionInfo(client *http.Client, releaseURL string) (VersionInfo, error) {
	parsed, err := url.ParseRequestURI(releaseURL)
	if err != nil {
		return VersionInfo{}, fmt.Errorf("解析 GitHub 发布列表地址失败: %w", err)
	}
	// 中文注释：翻页共用三十秒预算，避免草稿较多的仓库让版本查询无限等待。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	query := parsed.Query()
	query.Set("per_page", "20")
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		parsed.RawQuery = query.Encode()
		releases, err := getGitHubReleasePage(ctx, client, parsed.String())
		if err != nil {
			return VersionInfo{}, err
		}
		if len(releases) == 0 {
			return VersionInfo{}, errors.New("GitHub 未找到非草稿发布版本")
		}
		for _, release := range releases {
			if !release.Draft {
				// 中文注释：首个非草稿发布缺包或信息错误时直接失败，不隐式改装旧版本。
				return selectBGIReleasePackage(release, "GitHub")
			}
		}
	}
}

// getGitHubReleasePage 使用公开 releases API，响应结构与 CNB 所需字段保持一致。
func getGitHubReleasePage(ctx context.Context, client *http.Client, releaseURL string) ([]cnbReleaseResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建 GitHub 版本请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "auto-bgi")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 GitHub 版本失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// 中文注释：公开接口的访问额度用尽时给出可操作说明，不要求用户配置凭据。
		if resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0") {
			return nil, errors.New("GitHub 版本接口请求限流，请稍后重试")
		}
		return nil, fmt.Errorf("GitHub 版本接口返回 HTTP %d", resp.StatusCode)
	}
	// 中文注释：仅解析发布与附件需要的字段，并限制响应体大小，错误响应不能成为下载来源。
	var releases []cnbReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("解析 GitHub 版本失败: %w", err)
	}
	return releases, nil
}

// selectBGIReleasePackage 统一平台附件匹配，保留公版和茶包版既有的 7z 命名规则。
func selectBGIReleasePackage(release cnbReleaseResponse, platform string) (VersionInfo, error) {
	version := normalizeBGIVersion(release.TagName)
	if version == "" {
		return VersionInfo{}, fmt.Errorf("%s 发布版本号为空", platform)
	}
	assetNames := []string{"BetterGI_" + release.TagName + ".7z"}
	if !strings.HasPrefix(strings.ToLower(release.TagName), "v") {
		assetNames = append(assetNames, "BetterGI_v"+release.TagName+".7z")
	}
	// 中文注释：只接受当前发布标签对应的完整包，避免误选安装器、源码或其他版本附件。
	for _, asset := range release.Assets {
		matched := false
		for _, assetName := range assetNames {
			if asset.Name == assetName {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		downloadURL, err := url.ParseRequestURI(asset.BrowserDownloadUrl)
		if err != nil || downloadURL.Scheme != "https" || downloadURL.Host == "" || downloadURL.User != nil || asset.Size <= 0 {
			return VersionInfo{}, fmt.Errorf("%s 压缩包下载信息无效", platform)
		}
		return VersionInfo{Version: version, CreatedAt: release.CreatedAt, BrowserDownloadUrl: asset.BrowserDownloadUrl, Size: asset.Size}, nil
	}
	return VersionInfo{}, fmt.Errorf("%s 发布中未找到 %s", platform, strings.Join(assetNames, " 或 "))
}
