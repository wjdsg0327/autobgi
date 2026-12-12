package bgiStatus

import (
	"auto-bgi/JsAPI"
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"auto-bgi/bgiupdate"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/tools"
	"context"
	"encoding/json" // 解析 CNB 发布接口的结构化响应。
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

func GetVersion() (string, error) {

	// 创建请求
	unix := time.Now().Unix()
	req, err := http.NewRequest("GET", abgiConstant.BgiRunForVersion+strconv.FormatInt(unix, 10), nil)
	if err != nil {
		return "", fmt.Errorf("创建版本请求失败: %w", err)
	}

	// 添加请求头，比如 User-Agent
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")

	// 发送请求
	// 中文注释：版本查询使用有界超时，避免网络异常长期占用更新状态。
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求版本信息失败: %w", err)
	}
	defer resp.Body.Close()

	// 检查状态码
	if resp.StatusCode != http.StatusOK {
		// 读取简短的 body 用于诊断（限长）
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("http status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	// 读取为纯文本
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	release := strings.TrimSpace(string(b))

	return release, nil
}

// VersionInfo 保持版本信息既有响应字段，并返回本次查询使用的仓库。
type VersionInfo struct { // 定义版本查询和下载共用的信息。
	Version            string                     `json:"version"`              // 保存不带 v 前缀的版本号。
	CreatedAt          string                     `json:"created_at"`           // 保存发布创建时间。
	BrowserDownloadUrl string                     `json:"browser_download_url"` // 保存对应版本的压缩包地址。
	Size               int                        `json:"size"`                 // 保存压缩包的字节数。
	Repository         config.BGIUpdateRepository `json:"repository"`           // 固定本次查询所属的仓库，防止切换仓库后混用结果。
} // 结束版本信息定义。

const cnbReleasesURL = "https://cnb.cool/bettergi/better-genshin-impact/-/releases" // 公版 CNB 发布列表地址。
const cnbLCBReleasesURL = "https://cnb.cool/asdbr/BetterGI_LCB/-/releases"          // 茶包版固定使用的 CNB 发布列表地址。

type cnbReleaseResponse struct { // 只解析版本检查所需的发布字段。
	TagName    string     `json:"tag_name"`   // 读取发布标签。
	CreatedAt  string     `json:"created_at"` // 读取创建时间。
	Draft      bool       `json:"draft"`      // 识别草稿发布。
	Prerelease bool       `json:"prerelease"` // 保留预发布标记，此类版本同样参与选择。
	Assets     []struct { // 遍历发布附件以定位完整压缩包。
		Name               string `json:"name"`                 // 读取附件名称。
		BrowserDownloadUrl string `json:"browser_download_url"` // 使用 CNB 正式的下载地址字段。
		Size               int    `json:"size"`                 // 读取附件字节数。
	} `json:"assets"` // 对应发布附件列表。
} // 结束 CNB 响应定义。

// normalizeBGIVersion 去掉空白和可选的 v 前缀，保留预发布后缀。
func normalizeBGIVersion(version string) string { // 统一 CNB 标签与本地配置的版本格式。
	version = strings.TrimSpace(version)                                    // 去除版本号两端的空白。
	if strings.HasPrefix(version, "v") || strings.HasPrefix(version, "V") { // 兼容 CNB 标签前缀。
		version = version[1:] // 仅去掉一个前缀，不改变完整版本号。
	} // 结束前缀处理。
	return version // 保留 alpha 等后缀用于相等判断。
} // 结束版本规范化。

// HasNewerBGIVersion 判断公版远端版本是否与当前版本不同。
func HasNewerBGIVersion(currentVersion, latestVersion string) bool { // 供下载入口、网页和机器人共用比较规则。
	latest := normalizeBGIVersion(latestVersion)   // 统一远端版本格式。
	current := normalizeBGIVersion(currentVersion) // 保留本地预发布版本的完整后缀。
	return latest != "" && latest != current       // 远端版本非空且不同即可更新，不比较版本大小。
} // 结束版本比较。

// getCNBReleasePage 获取按创建时间倒序排列的一页发布记录。
func getCNBReleasePage(ctx context.Context, client *http.Client, releaseURL string) ([]cnbReleaseResponse, error) { // 在每页请求结束时释放响应连接。
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil) // 让分页请求共用查询超时。
	if err != nil {                                                              // 检查请求地址。
		return nil, fmt.Errorf("创建 CNB 版本请求失败: %w", err) // 返回构造失败原因。
	} // 结束请求检查。
	req.Header.Set("Accept", "application/vnd.cnb.api+json") // 请求 JSON，避免返回网页 HTML。
	req.Header.Set("User-Agent", "auto-bgi")                 // 标识查询客户端。
	resp, err := client.Do(req)                              // 使用有超时的客户端查询发布信息。
	if err != nil {                                          // 处理连接失败与超时。
		return nil, fmt.Errorf("请求 CNB 版本失败: %w", err) // 返回网络错误。
	} // 结束网络检查。
	defer resp.Body.Close()               // 释放响应连接。
	if resp.StatusCode != http.StatusOK { // 非成功状态不能作为版本信息处理。
		return nil, fmt.Errorf("CNB 版本接口返回 HTTP %d", resp.StatusCode) // 报告接口状态码。
	} // 结束状态检查。
	var releases []cnbReleaseResponse                                                           // 接收包含正式版和预发布的列表。
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&releases); err != nil { // 限制响应大小并解析发布数组。
		return nil, fmt.Errorf("解析 CNB 版本失败: %w", err) // 返回格式错误。
	} // 结束解析检查。
	return releases, nil // 保持 CNB 返回的创建时间顺序。
} // 结束分页请求。

// getYDVersionInfo 从 CNB 获取最新非草稿发布及其完整压缩包，包含预发布。
func getYDVersionInfo(client *http.Client, releaseURL string) (VersionInfo, error) { // 注入客户端和列表地址以便验证网络异常。
	parsedURL, err := url.ParseRequestURI(releaseURL) // 解析列表地址以安全设置分页参数。
	if err != nil {                                   // 处理无效查询地址。
		return VersionInfo{}, fmt.Errorf("解析 CNB 发布列表地址失败: %w", err) // 返回地址错误。
	} // 结束地址检查。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // 为整次分页查询设置总等待上限。
	defer cancel()                                                           // 释放查询计时器。
	query := parsedURL.Query()                                               // 保留地址中已有的其他查询参数。
	query.Set("page_size", "20")                                             // 每页读取二十条发布记录。
	for page := 1; ; page++ {                                                // 从最新一页开始查找首个非草稿发布。
		query.Set("page", strconv.Itoa(page))                               // 设置当前页码。
		parsedURL.RawQuery = query.Encode()                                 // 编码分页参数。
		releases, err := getCNBReleasePage(ctx, client, parsedURL.String()) // 获取当前页并立即释放响应连接。
		if err != nil {                                                     // 查询失败时停止版本选择。
			return VersionInfo{}, err // 向调用方传递实际错误。
		} // 结束分页错误处理。
		if len(releases) == 0 { // 空页代表没有可继续查找的发布记录。
			return VersionInfo{}, errors.New("CNB 未找到非草稿发布版本") // 避免使用空版本启动下载。
		} // 结束空列表检查。
		for _, release := range releases { // 按 CNB 创建时间倒序选择，不比较版本号大小。
			if release.Draft { // 只排除草稿，正式版和预发布均可作为目标。
				continue // 继续检查当前页的后续记录。
			} // 结束草稿过滤。
			// 中文注释：两个平台统一校验发布附件，最新发布缺包时明确失败，不回落到旧版本。
			return selectBGIReleasePackage(release, "CNB")
		} // 当前页全部为草稿时继续下一页。
	} // 结束分页遍历。
} // 结束 CNB 查询。

// GetYDVersionInfo 获取 CNB 公版最新版本，包含预发布并兼容既有调用方。
func GetYDVersionInfo() VersionInfo { // 保留原有公开方法签名。
	info, err := getYDVersionInfo(&http.Client{Timeout: 30 * time.Second}, cnbReleasesURL) // 查询包含预发布的最新非草稿版本。
	if err != nil {                                                                        // 记录失败并返回可供调用方识别的零值。
		fmt.Printf("获取 CNB 版本信息失败: %v\n", err) // 输出具体失败原因。
		return VersionInfo{}                   // 保持原有失败返回约定。
	} // 结束失败处理。
	return info // 返回版本号、时间、下载链接和大小。
} // 结束公开查询入口。

// GetBgiUpdateInfo 获取已保存仓库的版本与对应压缩包信息。
func GetBgiUpdateInfo() (VersionInfo, error) { // 对外提供版本检查和下载共用的查询入口。
	repository, err := config.SelectedBGIUpdateRepository() // 中文注释：网页、托盘和其他调用方统一读取持久化选择。
	if err != nil {
		return VersionInfo{}, err
	}
	return GetBgiUpdateInfoForRepository(repository) // 中文注释：把仓库和附件一起固定为本次查询的快照。
} // 结束统一版本查询。

// hasBgiUpdate 统一公版和茶包版的版本比较方式。
func hasBgiUpdate(latestVersion string) bool { // 统一两个下载入口的更新判断。
	return HasNewerBGIVersion(config.BgiCfg.RunForVersion, latestVersion) // 两个渠道统一按规范化版本号判断是否更新。
} // 结束更新判断。

// 上传bgi压缩包
func UploadBgi(c *gin.Context) {
	// 上传期间禁止重启宿主，遇到其他维护任务时直接通知调用方。
	release, ok := tools.TryBeginProgramMaintenance()
	if !ok {
		writeBgiStartError(c, tools.ErrProgramMaintenanceBusy)
		return
	}
	defer release()

	// 单文件上传
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 使用可执行文件目录解析上传位置，避免终端工作目录导致 user 找不到。
	paths, err := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dst := filepath.Join(paths.Uploads, "BetterGI.7z")

	// 上传、校验和替换共用更新锁，防止与在线更新或历史回滚并发修改同一压缩包。
	closeAttempted := false
	err = bgiupdate.WithUpdateLock(func() error {
		// 中文注释：无论上传、关闭进程还是替换哪一步失败，都删除本次临时更新包。
		defer os.Remove(dst)
		// 中文注释：先保存更新包，完整校验和解压在准备阶段执行，失败时不关闭正在运行的 BetterGI。
		if err := os.MkdirAll(paths.Uploads, 0o755); err != nil {
			return fmt.Errorf("创建上传目录失败: %w", err)
		}
		_ = os.Remove(dst)
		if err := c.SaveUploadedFile(file, dst); err != nil {
			return fmt.Errorf("保存上传文件失败: %w", err)
		}
		prepared, err := bgiupdate.PreparePackageLocked(dst, paths.BetterGI, paths.ABGIRoot, updateStatusProgress)
		if err != nil {
			return err
		}
		defer prepared.Cleanup()
		if err := bgiupdate.BackupPreparedPackageLocked(prepared, updateStatusProgress); err != nil {
			return err
		}

		// 中文注释：在关服前用有界请求获取历史备份名称，避免手动上传关服后再等待网络。
		version, _ := GetVersion()
		version = strings.TrimSpace(version)
		if version == "" {
			version = "manual-" + time.Now().Format("20060102-150405")
		}

		// 中文注释：更新包校验、解压和 User 备份均完成后才关闭 BetterGI。
		closeAttempted = true
		if err := closeBgiForUpdate(); err != nil {
			return err
		}
		_ = JsAPI.BackupHistoryVersion(dst, version+".zip")
		if err := bgiupdate.ApplyPreparedPackageLocked(prepared, updateStatusProgress); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		// 只有进入关闭阶段才可能需要恢复 BetterGI，准备失败保留原运行状态。
		if closeAttempted {
			restartBgiIfStopped(paths.BetterGI)
		}
		autoLog.Sugar.Error("更新失败:", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"message":  err.Error(),
			"filename": file.Filename,
			"size":     file.Size,
		})
		return
	}

	//更新仓库
	go func() {
		GitPull()
	}()
	// 更新成功后以绝对路径启动 BetterGI，避免 cmd start 解析工作目录。
	control.OpenSoftware(filepath.Join(paths.BetterGI, "BetterGI.exe"))

	c.JSON(http.StatusOK, gin.H{
		"message":  "更新成功",
		"filename": file.Filename,
		"size":     file.Size,
	})
}

type BgiDownloadStatus struct {
	Status     string
	Percent    float64
	Current    int64
	Total      int64
	Error      string
	Phase      string
	Message    string
	Repository config.BGIUpdateRepository // 中文注释：记录正在执行任务的实际仓库，切换页面不会改变它。
}

// 在线更新沿用五分钟检查间隔，网页和托盘共用启动结果。
const (
	invokeInterval   = 5 * time.Minute
	bgiAlreadyLatest = "当前版本已经是最新版本"
)

var (
	errBgiUpdateTooFrequent = errors.New("当前仓库操作过于频繁，请等待5分钟后再试")
	errBgiRepositoryChanged = errors.New("更新仓库已变化，请刷新版本信息后重试") // 中文注释：防止旧页面安装其他页面刚选中的仓库。
	lastInvokeByRepository  = make(map[string]time.Time)       // 中文注释：冷却按规范化仓库地址隔离，切换其他仓库可以立即检查。
	bgiDownloadStatusMu     sync.RWMutex
	bgiDownloadStatus       = BgiDownloadStatus{Status: "idle"}
)

// bgiDownloadActive 判断是否已经存在正在执行的下载或替换事务。
func bgiDownloadActive(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "starting", "downloading", "updating", "backup", "validating", "replacing":
		return true
	default:
		return false
	}
}

// reserveBgiDownload 在维护资格内捕获仓库并检查冷却，返回空释放函数表示已有 BGI 任务。
func reserveBgiDownload(expected bgiUpdateRepositoryExpectation) (func(), config.BGIUpdateRepository, error) {
	bgiDownloadStatusMu.Lock()
	defer bgiDownloadStatusMu.Unlock()
	if bgiDownloadActive(bgiDownloadStatus.Status) {
		// 中文注释：活动任务已冻结仓库；旧页面的不同仓库请求不能被误报为已启动。
		if !expected.matches(bgiDownloadStatus.Repository) {
			return nil, config.BGIUpdateRepository{}, errBgiRepositoryChanged
		}
		return nil, bgiDownloadStatus.Repository, nil
	}
	// ABGI 更新或重启期间不开始下载，避免覆盖文件时宿主提前退出。
	release, ok := tools.TryBeginProgramMaintenance()
	if !ok {
		return nil, config.BGIUpdateRepository{}, tools.ErrProgramMaintenanceBusy
	}
	// 中文注释：始终先取维护资格再读取配置，保存仓库也采用此顺序，避免死锁和查询期间切源。
	repository, err := config.SelectedBGIUpdateRepository()
	if err != nil {
		release()
		return nil, config.BGIUpdateRepository{}, err
	}
	if !expected.matches(repository) {
		release()
		return nil, config.BGIUpdateRepository{}, errBgiRepositoryChanged
	}
	// 中文注释：只有本仓库实际开始查询才消耗冷却，重复点击、维护冲突和过期选择都不计入。
	now := time.Now()
	if now.Sub(lastInvokeByRepository[repository.URL]) < invokeInterval {
		release()
		return nil, config.BGIUpdateRepository{}, errBgiUpdateTooFrequent
	}
	for repositoryURL, lastInvoke := range lastInvokeByRepository {
		if now.Sub(lastInvoke) >= invokeInterval {
			delete(lastInvokeByRepository, repositoryURL)
		}
	}
	lastInvokeByRepository[repository.URL] = now
	bgiDownloadStatus = BgiDownloadStatus{Status: "starting", Phase: "downloading", Message: "正在准备 BGI 更新", Repository: repository}
	return release, repository, nil
}

// DownloadBgiProgress 允许通过 SSE 启动新任务，也允许直接订阅已经运行的任务。
func DownloadBgiProgress(c *gin.Context) {
	message, err := StartOnlineBGIUpdate(nil)
	if err != nil {
		writeBgiStartError(c, err)
		return
	}
	if message == bgiAlreadyLatest {
		c.JSON(http.StatusOK, gin.H{"message": message})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}

	ctx := c.Request.Context()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	sentDone := false

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			bgiDownloadStatusMu.RLock()
			status := bgiDownloadStatus
			bgiDownloadStatusMu.RUnlock()

			if status.Status == "idle" {
				return
			}

			c.SSEvent("progress", gin.H{
				"percent":    fmt.Sprintf("%.2f", status.Percent),
				"current":    status.Current,
				"total":      status.Total,
				"status":     status.Status,
				"error":      status.Error,
				"phase":      status.Phase,
				"message":    status.Message,
				"repository": status.Repository, // 中文注释：订阅方可辨认实际更新源。
			})
			flusher.Flush()

			if !sentDone && (status.Status == "done" || status.Status == "error") {
				sentDone = true
				if status.Status == "done" {
					c.SSEvent("done", "success")
				} else {
					c.SSEvent("error", status.Error)
				}
				flusher.Flush()
				return
			}
		}
	}

}

func GetBgiDownloadStatus(c *gin.Context) {
	bgiDownloadStatusMu.RLock()
	status := bgiDownloadStatus
	bgiDownloadStatusMu.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"status":     status.Status,
		"percent":    fmt.Sprintf("%.2f", status.Percent),
		"current":    status.Current,
		"total":      status.Total,
		"error":      status.Error,
		"phase":      status.Phase,
		"message":    status.Message,
		"repository": status.Repository, // 中文注释：刷新页面时仍显示正在运行任务的源。
	})
}

// StartDownloadBgi 将在线更新的启动结果转换为现有网页接口的响应。
func StartDownloadBgi(c *gin.Context) {
	// 中文注释：新页面携带查询时的源，旧调用方空请求体仍保持兼容。
	expected, err := readBGIUpdateRepositoryExpectation(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "更新仓库参数无效：" + err.Error()})
		return
	}
	message, err := startOnlineBGIUpdate(expected, nil)
	if err != nil {
		writeBgiStartError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": message})
}

// writeBgiStartError 统一返回限频、维护冲突或版本查询失败。
func writeBgiStartError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errBgiUpdateTooFrequent):
		c.JSON(http.StatusTooManyRequests, gin.H{"message": err.Error()})
	case errors.Is(err, tools.ErrProgramMaintenanceBusy), errors.Is(err, errBgiRepositoryChanged):
		c.JSON(http.StatusConflict, gin.H{"message": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// StartOnlineBGIUpdate 按已保存仓库启动在线更新，保留网页旧接口和托盘调用方式。
func StartOnlineBGIUpdate(onFinished func(error)) (string, error) {
	return startOnlineBGIUpdate(bgiUpdateRepositoryExpectation{}, onFinished)
}

// startOnlineBGIUpdate 在同一维护事务内校验页面期望源、选择发布并冻结下载信息。
func startOnlineBGIUpdate(expected bgiUpdateRepositoryExpectation, onFinished func(error)) (string, error) {
	release, repository, err := reserveBgiDownload(expected)
	if err != nil {
		return "", err
	}
	if release == nil {
		return "下载任务已在进行中", nil
	}

	// 未启动后台下载时由当前调用释放占用，确保查询失败或无需更新后仍可重启。
	launched := false
	defer func() {
		if !launched {
			bgiDownloadStatusMu.Lock()
			bgiDownloadStatus = BgiDownloadStatus{Status: "idle", Phase: "idle"}
			release()
			bgiDownloadStatusMu.Unlock()
		}
	}()
	info, err := GetBgiUpdateInfoForRepository(repository) // 中文注释：使用占用维护资格时捕获的源，不再次跟随配置变化。
	if err != nil {
		autoLog.Sugar.Error("获取 BGI 版本失败：", err)
		return "", err
	}
	autoLog.Sugar.Infof("BGI 更新仓库 %s（%s），当前版本 %s，远端版本 %s", repository.Name, repository.URL, config.BgiCfg.RunForVersion, info.Version)
	if !hasBgiUpdate(info.Version) {
		return bgiAlreadyLatest, nil
	}

	// 使用本次查询选中的附件，后台任务接管维护资格直至失败或重启交接完成。
	bgiDownloadStatusMu.Lock()
	bgiDownloadStatus = BgiDownloadStatus{Status: "downloading", Phase: "downloading", Message: "正在下载 BGI 更新包", Repository: repository}
	bgiDownloadStatusMu.Unlock()
	launched = true
	go func() {
		exit, err := runBgiDownload(info)
		bgiDownloadStatusMu.Lock()
		if err != nil {
			bgiDownloadStatus.Status = "error"
			bgiDownloadStatus.Phase = "error"
			bgiDownloadStatus.Error = err.Error()
			bgiDownloadStatus.Message = err.Error()
			release()
		} else {
			bgiDownloadStatus.Status = "done"
			bgiDownloadStatus.Phase = "done"
			bgiDownloadStatus.Percent = 100
			bgiDownloadStatus.Message = "BGI 更新完成，即将重启 ABGI"
		}
		bgiDownloadStatusMu.Unlock()

		// 安排成功后一直保留维护资格，并在托盘发送结果后执行正常退出。
		if err != nil {
			autoLog.Sugar.Error("BGI 更新任务结束：", err)
		} else {
			defer exit()
		}
		if onFinished != nil {
			onFinished(err)
		}
	}()
	return "下载任务已启动", nil
}

// runBgiDownload 完成下载和安装，重启助手就绪后返回供调用方执行的退出动作。
func runBgiDownload(info VersionInfo) (exit func(), err error) {
	version := info.Version
	closeAttempted := false
	defer func() {
		// 安装异常也必须通知网页和托盘，进入关闭阶段后的失败需要恢复 BetterGI。
		if value := recover(); value != nil {
			err = fmt.Errorf("BGI 更新异常：%v", value)
		}
		if err != nil && closeAttempted {
			restartBgiIfStopped(config.Cfg.BetterGIAddress)
		}
	}()

	// 下载、校验和替换共用更新锁，避免手动上传或历史回滚同时切换目录。
	err = bgiupdate.WithUpdateLock(func() error {
		paths, err := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
		if err != nil {
			return err
		}
		dst := filepath.Join(paths.Uploads, "BetterGI.7z")
		// 中文注释：下载任务结束后清理固定更新包，防止下次请求误用上一次残留文件。
		defer os.Remove(dst)
		_ = os.Remove(dst)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
		defer cancel()

		updateStatusPhase("downloading", "正在下载 BGI 更新包")
		err = downloadFileWithProgress(ctx, info.BrowserDownloadUrl, dst, int64(info.Size), func(current, total int64) { // 使用固定附件和元数据大小。
			var percent float64
			if total > 0 {
				percent = float64(current) / float64(total) * 100
			}
			bgiDownloadStatusMu.Lock()
			bgiDownloadStatus.Current = current
			bgiDownloadStatus.Total = total
			bgiDownloadStatus.Percent = percent
			bgiDownloadStatusMu.Unlock()
		})
		if err != nil {
			_ = os.Remove(dst)
			return fmt.Errorf("下载 BGI 失败: %w", err)
		}
		prepared, err := bgiupdate.PreparePackageLocked(dst, paths.BetterGI, paths.ABGIRoot, updateStatusProgress)
		if err != nil {
			return err
		}
		defer prepared.Cleanup()
		if err := bgiupdate.BackupPreparedPackageLocked(prepared, updateStatusProgress); err != nil {
			return err
		}

		// 中文注释：下载、校验、解压和备份均成功后才关闭 BetterGI，准备失败时当前版本继续运行。
		closeAttempted = true
		if err := closeBgiForUpdate(); err != nil {
			return err
		}
		versionInfoBackup := JsAPI.BackupHistoryVersion(dst, version+".zip")
		if versionInfoBackup == "" {
			autoLog.Sugar.Warn("BGI 更新包历史备份失败，继续执行安装事务")
		}
		if err := bgiupdate.ApplyPreparedPackageLocked(prepared, updateStatusProgress); err != nil {
			return err
		}
		_ = os.Remove(dst)
		config.BgiCfg.RunForVersion = version
		updateStatusPhase("starting", "正在启动更新后的 BetterGI")
		control.OpenSoftware(filepath.Join(paths.BetterGI, "BetterGI.exe"))
		return nil
	})

	if err != nil {
		return nil, err
	}

	// 安装已完成，维持活动状态到助手确认就绪，网页可以继续读取真实重启结果。
	closeAttempted = false
	bgiDownloadStatusMu.Lock()
	bgiDownloadStatus.Status = "starting"
	bgiDownloadStatus.Phase = "starting"
	bgiDownloadStatus.Percent = 100
	bgiDownloadStatus.Message = "BGI 已更新，正在等待重启 ABGI"
	bgiDownloadStatusMu.Unlock()
	time.Sleep(10 * time.Second)

	// 当前任务已持有维护资格，直接与助手握手，握手失败不影响已安装的 BetterGI。
	exit, err = tools.PrepareRestart("", tools.RestartHealthURL(), false)
	if err != nil {
		return nil, fmt.Errorf("BGI 已更新，但未能安排 ABGI 重启：%w", err)
	}
	return exit, nil
}

// updateStatusPhase 更新 SSE 和轮询接口共用的阶段信息。
func updateStatusPhase(phase string, message string) {
	bgiDownloadStatusMu.Lock()
	bgiDownloadStatus.Phase = phase
	bgiDownloadStatus.Message = message
	bgiDownloadStatusMu.Unlock()
}

// updateStatusProgress 将共享更新事务的阶段回传到前端状态。
func updateStatusProgress(phase string, message string) {
	updateStatusPhase(phase, message)
}

// closeBgiForUpdate 只在更新包下载并校验成功后关闭 BetterGI，并确认进程已退出。
func closeBgiForUpdate() error {
	updateStatusPhase("replacing", "正在关闭 BetterGI，必要时请求管理员权限")
	// 中文注释：更新时允许 control 请求一次 UAC 提权，避免高权限 BetterGI 拒绝普通 taskkill。
	if err := control.CloseSoftwareForUpdate(); err != nil {
		return err
	}
	// 中文注释：主进程退出后仍检查自带更新器，避免它稍后重启并继续锁定安装目录。
	processNames := []string{"BetterGI.exe", "BetterGI.update.exe"}
	for i := 0; i < 30; i++ {
		running := false
		for _, processName := range processNames {
			if control.CheckProcessRunning(processName) {
				running = true
				break
			}
		}
		if !running {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("BetterGI.exe 或 BetterGI.update.exe 进程未能在更新前退出")
}

// restartBgiIfStopped 在更新事务失败后恢复旧版 BetterGI 的可用状态。
func restartBgiIfStopped(betterGIPath string) {
	if control.CheckProcessRunning("BetterGI.exe") {
		return
	}
	// 中文注释：恢复启动同样按 ABGI 可执行文件目录解析相对配置，避免失败路径再次受终端目录影响。
	if paths, err := bgiupdate.ResolvePaths(betterGIPath, ""); err == nil {
		betterGIPath = paths.BetterGI
	}
	executablePath := filepath.Join(betterGIPath, "BetterGI.exe")
	if _, err := os.Stat(executablePath); err == nil {
		control.OpenSoftware(executablePath)
	}
}

// 下载完成后发送成功事件
// ProgressFunc 用于反馈下载进度
// current: 已下载字节数, total: 总字节数
type ProgressFunc func(current, total int64)

// 自定义一个 Writer 来监听并反馈下载进度
type progressWriter struct {
	writer     io.Writer
	total      int64
	downloaded int64
	onProgress ProgressFunc
}

// 每次 io.Copy 写入数据时，都会调用这个 Write 方法
func (pw *progressWriter) Write(p []byte) (int, error) {
	n, err := pw.writer.Write(p)
	if n > 0 {
		pw.downloaded += int64(n)
		if pw.onProgress != nil {
			pw.onProgress(pw.downloaded, pw.total)
		}
	}
	return n, err
}

// 流式下载 + 进度监听
func downloadFileWithProgress(ctx context.Context, reqURL string, dst string, expectedSize int64, onProgress ProgressFunc) error {
	// 中文注释：网络短暂断流时重新下载完整临时文件，不把半截压缩包交给解压流程。
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		err := downloadFileWithProgressOnce(ctx, reqURL, dst, expectedSize, onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}
	return fmt.Errorf("下载文件失败（已重试 3 次）: %w", lastErr)
}

// downloadFileWithProgressOnce 执行一次完整下载并检查响应长度。
func downloadFileWithProgressOnce(ctx context.Context, reqURL string, dst string, expectedSize int64, onProgress ProgressFunc) error { // 接收已选定附件的大小，避免重复查询最新版本。
	// 1. 验证 URL
	parsed, err := url.ParseRequestURI(reqURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("invalid http/https url")
	}

	// 2. 发起单次完整的 GET 请求
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status: %s", resp.Status)
	}

	// 3. 确定文件总大小 (Content-Length)
	contentLength := resp.ContentLength // 优先使用实际下载响应中的文件大小。
	if contentLength <= 0 {             // 分块传输等情况下使用该附件的发布元数据。
		contentLength = expectedSize // 不再重新查询 CNB 最新发布。
	} // 结束文件大小回退。

	// 4. 准备临时文件
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, "download-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	// defer 保证发生错误或正常完成时清理未重命名的临时文件
	defer func() {
		tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	// 5. 绑定进度监听并流式写入文件
	pw := &progressWriter{
		writer:     tmpFile,
		total:      contentLength,
		onProgress: onProgress,
	}

	// 核心：io.Copy 会边下载边写入，底层会自动调用 pw.Write 触发进度更新
	// 这个过程一直持续到文件下载完毕，只有 1 次 HTTP 请求
	_, err = io.Copy(pw, resp.Body)
	if err != nil {
		return fmt.Errorf("公版下载失败: %w", err)
	}
	// 中文注释：下载结束后比较实际字节数，拒绝被截断的压缩包。
	if contentLength > 0 && pw.downloaded != contentLength {
		return fmt.Errorf("下载文件大小不完整: 期望 %d 字节，实际 %d 字节", contentLength, pw.downloaded)
	}
	if expectedSize > 0 && pw.downloaded != expectedSize {
		return fmt.Errorf("下载文件大小与发布信息不一致: 期望 %d 字节，实际 %d 字节", expectedSize, pw.downloaded)
	}

	// 6. 确保数据落盘并原子重命名
	if err := tmpFile.Sync(); err != nil {
		return err
	}
	tmpFile.Close()

	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}

	return nil
}

//// downloadFileWithProgress 支持分片下载并实时反馈进度
//func downloadFileWithProgress(ctx context.Context, reqURL string, dst string, onProgress ProgressFunc) error {
//	// 1. 验证 URL
//	parsed, err := url.ParseRequestURI(reqURL)
//	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
//		return errors.New("invalid http/https url")
//	}
//
//	var contentLength int64
//
//	// 如果版本号包含 "lcb"，直接使用大小
//	if !strings.Contains(strings.ToLower(config.BgiCfg.RunForVersion), "lcb") {
//		contentLength = int64(GetYDVersionInfo().Size)
//	} else {
//		// 2. 获取文件总大小
//		headReq, err := http.NewRequestWithContext(ctx, http.MethodHead, reqURL, nil)
//		if err != nil {
//			return err
//		}
//		resp, err := http.DefaultClient.Do(headReq)
//		if err != nil {
//			return fmt.Errorf("head request failed: %w", err)
//		}
//		defer resp.Body.Close()
//
//		if resp.StatusCode != http.StatusOK {
//			return fmt.Errorf("server returned status: %s", resp.Status)
//		}
//
//		contentLength, _ = strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
//		if contentLength <= 0 {
//			return errors.New("cannot determine file size")
//		}
//	}
//
//	// 3. 准备临时文件
//	dir := filepath.Dir(dst)
//	if err := os.MkdirAll(dir, 0o755); err != nil {
//		return err
//	}
//	tmpFile, err := os.CreateTemp(dir, "download-*.tmp")
//	if err != nil {
//		return err
//	}
//	tmpPath := tmpFile.Name()
//	defer func() {
//		tmpFile.Close()
//		_ = os.Remove(tmpPath) // 如果成功 Rename，此处删除会失效，符合预期
//	}()
//
//	// 4. 分片下载逻辑
//	const chunkSize = 1024 * 1024 // 每次下载 1MB
//	var downloaded int64 = 0
//
//	for downloaded < contentLength {
//		// 检查上下文是否取消
//		select {
//		case <-ctx.Done():
//			return ctx.Err()
//		default:
//		}
//
//		end := downloaded + chunkSize - 1
//		if end >= contentLength {
//			end = contentLength - 1
//		}
//		expectedSize := end - downloaded + 1
//
//		var lastErr error
//		const maxRetries = 10
//		success := false
//
//		for i := 0; i < maxRetries; i++ {
//			if i > 0 {
//				autoLog.Sugar.Warnf("下载分片失败，正在重试 (%d/%d): %v", i, maxRetries, lastErr)
//				time.Sleep(time.Second * time.Duration(i))
//			}
//
//			// 重置文件指针到当前分片起始位置
//			if _, err := tmpFile.Seek(downloaded, 0); err != nil {
//				return fmt.Errorf("seek failed: %w", err)
//			}
//
//			// 创建带 Range 头的请求
//			req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
//			if err != nil {
//				return err
//			}
//			rangeHeader := fmt.Sprintf("bytes=%d-%d", downloaded, end)
//			req.Header.Set("Range", rangeHeader)
//
//			resp, err := http.DefaultClient.Do(req)
//			if err != nil {
//				lastErr = err
//				continue
//			}
//
//			// 检查状态码
//			if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
//				resp.Body.Close()
//				lastErr = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
//				continue
//			}
//
//			// 写入文件
//			n, err := io.Copy(tmpFile, resp.Body)
//			resp.Body.Close()
//
//			if err != nil {
//				lastErr = err
//				continue
//			}
//
//			if n != expectedSize {
//				lastErr = fmt.Errorf("short write: expected %d bytes, got %d", expectedSize, n)
//				continue
//			}
//
//			downloaded += n
//			success = true
//			break
//		}
//
//		if !success {
//			return fmt.Errorf("download chunk failed after %d retries: %w", maxRetries, lastErr)
//		}
//
//		// 5. 触发进度回调
//		if onProgress != nil {
//			onProgress(downloaded, contentLength)
//		}
//	}
//
//	// 6. 原子重命名
//	if err := tmpFile.Sync(); err != nil {
//		return err
//	}
//	tmpFile.Close()
//
//	if err := os.Rename(tmpPath, dst); err != nil {
//		return err
//	}
//
//	return nil
//}

// 更新bgi
func UpdateBgi() error {
	// 兼容调用与其他更新入口共用维护资格，文件覆盖结束前禁止重启宿主。
	release, ok := tools.TryBeginProgramMaintenance()
	if !ok {
		return tools.ErrProgramMaintenanceBusy
	}
	defer release()

	// 中文注释：保留旧调用方，统一转入新的绝对路径事务更新流程。
	paths, err := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
	if err != nil {
		return err
	}
	archivePath := filepath.Join(paths.Uploads, "BetterGI.7z")
	// 中文注释：兼容入口也必须把关服和目录替换放进同一把锁，避免与其他更新请求交错。
	closeAttempted := false
	if err := bgiupdate.WithUpdateLock(func() error {
		prepared, err := bgiupdate.PreparePackageLocked(archivePath, paths.BetterGI, paths.ABGIRoot, updateStatusProgress)
		if err != nil {
			return err
		}
		defer prepared.Cleanup()
		if err := bgiupdate.BackupPreparedPackageLocked(prepared, updateStatusProgress); err != nil {
			return err
		}
		closeAttempted = true
		if err := closeBgiForUpdate(); err != nil {
			return err
		}
		return bgiupdate.ApplyPreparedPackageLocked(prepared, updateStatusProgress)
	}); err != nil {
		// 压缩包准备失败时保持原来的进程状态。
		if closeAttempted {
			restartBgiIfStopped(paths.BetterGI)
		}
		return err
	}
	_ = os.Remove(archivePath)
	return nil
}

// 获取更新url
func GetTeaBaoUpdateUrl() string {
	info, err := GetBgiUpdateInfo() // 复用当前渠道的版本与附件查询结果。
	if err != nil {                 // 查询失败时保持旧调用方收到空地址的约定。
		autoLog.Sugar.Errorf("获取 BGI 下载地址失败: %v", err) // 记录实际错误便于定位发布接口问题。
		return ""                                      // 不返回可能指向旧版本的固定地址。
	} // 结束查询失败处理。
	return info.BrowserDownloadUrl // 返回与版本号同一发布记录的附件地址。
}
