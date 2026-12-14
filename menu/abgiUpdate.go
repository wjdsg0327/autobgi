package menu

import (
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"auto-bgi/tools"
	"context"
	"crypto/sha256"
	"debug/pe"
	_ "embed"
	"errors"
	"fmt"
	"github.com/inconshreveable/go-update"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/version.txt
var CurrentVersion string

// errABGIUpToDate 供托盘和定时任务区分已是最新版与更新失败。
var errABGIUpToDate = errors.New("当前版本为最新版本")

var versionHTTPClient = &http.Client{Timeout: 15 * time.Second}
var updateHTTPClient = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 90 * time.Second}}

func GetVersion() (string, error) {
	targetURL := strings.TrimSpace(abgiConstant.GetLastVersion)
	if targetURL == "" {
		return "", errors.New("未配置 ABGI 版本检查地址（请通过 build.bat 构建或配置 .build.env / ABGI_GET_LAST_VERSION）")
	}

	// 创建请求
	req, err := http.NewRequest("GET", targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("创建版本请求失败: %w", err)
	}

	// 添加请求头，比如 User-Agent
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")

	// 发送请求
	resp, err := versionHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求最新版本失败: %w", err)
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

	autoLog.Sugar.Infof("当前最新版本: %s", release)
	return release, nil
}

// 更新版本
// Update 函数用于执行程序的更新操作
// 它会从指定的URL下载新版本并应用更新
// 如果更新过程中出现任何错误，将返回错误信息
// UpdateResult 保存更新后的版本和文件摘要，供重启助手确认新程序已就绪。
type UpdateResult struct {
	TargetVersion     string
	SHA256            string
	OldExecutablePath string // 保存本次更新生成的旧程序备份，交给重启助手回滚或清理。
}

// ABGIUpdateProgress 描述在线更新当前阶段及下载统计信息。
type ABGIUpdateProgress struct {
	Phase   string
	Message string
	Percent float64
	Current int64
	Total   int64
	Speed   int64
	Source  string
}

// 更新下载最多尝试三次，避免短暂的 CDN 断流直接让用户看到失败。
const updateDownloadAttempts = 3

// 每次重试前逐步增加等待时间，给远端连接和中间 CDN 留出恢复时间。
const updateDownloadRetryDelay = time.Second

// updateSourceURLs 合并编译配置与运行时镜像列表并去重。
func updateSourceURLs() []string {
	items := []string{strings.TrimSpace(os.Getenv("ABGI_UPDATE_URL")), strings.TrimSpace(abgiConstant.ABgiUpdateUrl)}
	items = append(items, strings.FieldsFunc(os.Getenv("ABGI_UPDATE_MIRRORS"), func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' })...)
	seen := map[string]bool{}
	result := []string{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" && !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}

// downloadUpdateFileProgress 探测 Range 能力，支持时并发分片，否则回退单流下载。
func downloadUpdateFileProgress(client *http.Client, source, dir string, progress func(int64, int64, int64)) (updateDownloadResult, error) {
	if client == nil {
		client = updateHTTPClient
	}
	probeCtx, probeCancel := context.WithTimeout(context.Background(), 20*time.Second)
	probeReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, source, nil)
	if err != nil {
		probeCancel()
		return updateDownloadResult{}, err
	}
	probeReq.Header.Set("Range", "bytes=0-0")
	probeReq.Header.Set("Accept-Encoding", "identity")
	probeResp, err := client.Do(probeReq)
	probeCancel()
	if err != nil {
		return updateDownloadResult{}, err
	}
	total := probeResp.ContentLength
	if cr := probeResp.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			if n, e := strconv.ParseInt(cr[i+1:], 10, 64); e == nil {
				total = n
			}
		}
	}
	rangeOK := probeResp.StatusCode == http.StatusPartialContent && total > 0
	probeResp.Body.Close()
	if !rangeOK || total < 2*1024*1024 {
		return downloadUpdateFileWithProgress(client, source, dir, progress)
	}
	tmp, err := os.CreateTemp(dir, ".abgi-update-*.tmp")
	if err != nil {
		return updateDownloadResult{}, err
	}
	path := tmp.Name()
	remove := true
	defer func() {
		_ = tmp.Close()
		if remove {
			_ = os.Remove(path)
		}
	}()
	if err = tmp.Truncate(total); err != nil {
		return updateDownloadResult{}, err
	}
	const workers = 4
	type segment struct{ start, end int64 }
	segments := make(chan segment, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var completed int64
	startTime := time.Now()
	var firstErr error
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for part := range segments {
				var e error
				offset := part.start
				for attempt := 0; attempt < updateDownloadAttempts; attempt++ {
					offset, e = downloadRange(client, source, tmp, offset, part.end, func(n int64) {
						mu.Lock()
						completed += n
						elapsed := time.Since(startTime).Seconds()
						speed := int64(0)
						if elapsed > 0 {
							speed = int64(float64(completed) / elapsed)
						}
						progress(completed, total, speed)
						mu.Unlock()
					})
					if e == nil {
						break
					}
					if attempt+1 < updateDownloadAttempts {
						time.Sleep(updateDownloadRetryDelay * time.Duration(attempt+1))
					}
				}
				if e != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = e
					}
					mu.Unlock()
				}
			}
		}()
	}
	chunk := (total + workers - 1) / workers
	for i := 0; i < workers; i++ {
		s := int64(i) * chunk
		e := s + chunk - 1
		if e >= total {
			e = total - 1
		}
		if s <= e {
			segments <- segment{s, e}
		}
	}
	close(segments)
	wg.Wait()
	if firstErr != nil {
		return updateDownloadResult{}, firstErr
	}
	if err = tmp.Sync(); err != nil {
		return updateDownloadResult{}, err
	}
	_ = tmp.Close()
	h, err := os.Open(path)
	if err != nil {
		return updateDownloadResult{}, err
	}
	sum := sha256.New()
	n, err := io.Copy(sum, h)
	h.Close()
	if err != nil || n != total {
		return updateDownloadResult{}, fmt.Errorf("分片文件长度校验失败: %w", err)
	}
	remove = false
	return updateDownloadResult{Path: path, SHA256: fmt.Sprintf("%x", sum.Sum(nil)), ByteCount: n}, nil
}

// downloadRange 将指定字节区间写入临时文件，支持从断点 offset 继续并返回最新写入位置。
func downloadRange(client *http.Client, source string, file *os.File, start, end int64, progress func(int64)) (int64, error) {
	if start > end {
		return start, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	stallTimer := time.AfterFunc(20*time.Second, cancel)
	defer stallTimer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return start, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return start, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return start, fmt.Errorf("Range 请求状态异常: %d", resp.StatusCode)
	}
	buf := make([]byte, 64*1024)
	offset := start
	for {
		stallTimer.Reset(20 * time.Second)
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, w := file.WriteAt(buf[:n], offset); w != nil {
				return offset, w
			}
			offset += int64(n)
			progress(int64(n))
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return offset, e
		}
	}
	if offset != end+1 {
		return offset, fmt.Errorf("分片长度不完整")
	}
	return offset, nil
}

// downloadUpdateFileWithProgress 对不支持分片的源执行带进度单流下载。
func downloadUpdateFileWithProgress(client *http.Client, source, dir string, progress func(int64, int64, int64)) (updateDownloadResult, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, source, nil)
	if err != nil {
		return updateDownloadResult{}, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return updateDownloadResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return updateDownloadResult{}, fmt.Errorf("下载失败，HTTP状态码: %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp(dir, ".abgi-update-*.tmp")
	if err != nil {
		return updateDownloadResult{}, err
	}
	path := tmp.Name()
	remove := true
	defer func() {
		tmp.Close()
		if remove {
			os.Remove(path)
		}
	}()
	hash := sha256.New()
	buf := make([]byte, 64*1024)
	var current int64
	began := time.Now()
	for {
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, err = io.MultiWriter(tmp, hash).Write(buf[:n]); err != nil {
				return updateDownloadResult{}, err
			}
			current += int64(n)
			speed := int64(float64(current) / time.Since(began).Seconds())
			progress(current, resp.ContentLength, speed)
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return updateDownloadResult{}, e
		}
	}
	if resp.ContentLength >= 0 && current != resp.ContentLength {
		return updateDownloadResult{}, fmt.Errorf("更新文件长度校验失败，期望 %d 字节，实际 %d 字节", resp.ContentLength, current)
	}
	if err = tmp.Close(); err != nil {
		return updateDownloadResult{}, err
	}
	remove = false
	return updateDownloadResult{Path: path, SHA256: fmt.Sprintf("%x", hash.Sum(nil)), ByteCount: current}, nil
}

// updateDownloadResult 保存已完整落盘的更新文件信息。
type updateDownloadResult struct {
	Path      string
	SHA256    string
	ByteCount int64
}

// downloadUpdateFile 使用独立临时文件下载更新包，失败时重新建立 HTTP 请求。
func downloadUpdateFile(downloadURL, tempDir string) (updateDownloadResult, error) {
	return downloadUpdateFileWithClient(updateHTTPClient, downloadURL, tempDir)
}

// downloadUpdateFileWithClient 为下载流程注入 HTTP 客户端，便于隔离测试和复用重试逻辑。
func downloadUpdateFileWithClient(client *http.Client, downloadURL, tempDir string) (updateDownloadResult, error) {
	// 调用方未提供客户端时回退到生产环境的统一客户端。
	if client == nil {
		client = updateHTTPClient
	}

	var lastErr error
	for attempt := 1; attempt <= updateDownloadAttempts; attempt++ {
		result, err := downloadUpdateFileOnce(client, downloadURL, tempDir)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if attempt == updateDownloadAttempts {
			break
		}

		// 记录每次重试原因，便于定位 CDN 截断、代理断开等问题。
		if autoLog.Sugar != nil {
			autoLog.Sugar.Warnf("更新文件下载第 %d/%d 次失败，准备重试：%v", attempt, updateDownloadAttempts, err)
		}
		time.Sleep(updateDownloadRetryDelay * time.Duration(attempt))
	}

	// 返回最后一次失败原因，同时明确本次已经执行过有限重试。
	return updateDownloadResult{}, fmt.Errorf("下载更新文件失败（已尝试 %d 次）: %w", updateDownloadAttempts, lastErr)
}

// downloadUpdateFileOnce 执行一次完整下载并校验响应长度，绝不返回半截文件。
func downloadUpdateFileOnce(client *http.Client, downloadURL, tempDir string) (updateDownloadResult, error) {
	// 显式关闭压缩，确保 Content-Length 与实际写入字节数保持同一语义。
	request, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return updateDownloadResult{}, fmt.Errorf("创建下载请求失败: %w", err)
	}
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("User-Agent", "auto-bgi-updater")

	response, err := client.Do(request)
	if err != nil {
		return updateDownloadResult{}, fmt.Errorf("下载请求失败: %w", err)
	}
	defer response.Body.Close()

	// 只有成功的二进制响应才允许进入临时文件写入流程。
	if response.StatusCode != http.StatusOK {
		return updateDownloadResult{}, fmt.Errorf("下载失败，HTTP状态码: %d", response.StatusCode)
	}
	contentType := response.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(contentType), "text/html") {
		return updateDownloadResult{}, fmt.Errorf("下载链接返回了网页内容而非二进制文件 (Content-Type: %s)", contentType)
	}

	// 每次尝试都创建新临时文件，避免重试时把前一次的半截内容混入结果。
	temporaryFile, err := os.CreateTemp(tempDir, ".abgi-update-*.tmp")
	if err != nil {
		return updateDownloadResult{}, fmt.Errorf("创建更新临时文件失败: %w", err)
	}
	temporaryPath := temporaryFile.Name()
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	hasher := sha256.New()
	bytesWritten, copyErr := io.Copy(io.MultiWriter(temporaryFile, hasher), response.Body)
	closeErr := temporaryFile.Close()
	if copyErr != nil {
		return updateDownloadResult{}, fmt.Errorf("保存更新文件失败，已写入 %d 字节（期望 %d 字节）: %w", bytesWritten, response.ContentLength, copyErr)
	}
	if closeErr != nil {
		return updateDownloadResult{}, fmt.Errorf("关闭更新临时文件失败: %w", closeErr)
	}

	// Gitee/CDN 断流时通常表现为 Content-Length 与实际字节数不一致。
	if response.ContentLength >= 0 && bytesWritten != response.ContentLength {
		return updateDownloadResult{}, fmt.Errorf("更新文件长度校验失败，期望 %d 字节，实际 %d 字节", response.ContentLength, bytesWritten)
	}

	removeTemporary = false
	return updateDownloadResult{
		Path:      temporaryPath,
		SHA256:    fmt.Sprintf("%x", hasher.Sum(nil)),
		ByteCount: bytesWritten,
	}, nil
}

// Update 执行更新并保持原有错误返回接口，供定时任务继续调用。
func Update() error {
	_, err := UpdateWithResult()
	return err
}

// UpdateWithResult 下载并原子替换程序，同时返回目标版本和文件摘要。
func UpdateWithResult() (UpdateResult, error) {
	return UpdateWithProgress(nil)
}

// UpdateWithProgress 执行更新并在阶段或下载进度变化时通知调用方。
func UpdateWithProgress(onProgress func(ABGIUpdateProgress)) (UpdateResult, error) {
	var result UpdateResult
	progress := func(p ABGIUpdateProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}
	progress(ABGIUpdateProgress{Phase: "checking", Message: "正在检查版本"})
	//版本判断
	version, err := GetVersion()
	if err != nil {
		return result, fmt.Errorf("获取最新版本失败: %w", err)
	}
	result.TargetVersion = strings.TrimSpace(version)
	// 托盘可直接发起更新，上游未给出目标版本时继续运行当前程序。
	if result.TargetVersion == "" {
		return result, fmt.Errorf("获取最新版本失败: 版本号为空")
	}
	// 当前版本也供网页和重启助手并发读取，仅在比较时去除嵌入文本的空白。
	if strings.TrimSpace(CurrentVersion) == result.TargetVersion {
		autoLog.Sugar.Infof("当前版本为最新版本")
		return result, errABGIUpToDate
	}
	// 先准备独立更新助手，确保替换主程序后一定具备自启动能力。
	executablePath := normalizeUpdateExecutablePath(mustExecutablePath())
	progress(ABGIUpdateProgress{Phase: "preparing", Message: "正在准备更新"})
	if err := tools.PrepareUpdater(executablePath); err != nil {
		return result, fmt.Errorf("更新前准备重启助手失败: %w", err)
	}

	urls := updateSourceURLs()
	if len(urls) == 0 {
		return result, errors.New("未配置 ABGI 更新下载地址（请通过 build.bat 构建或配置 .build.env / ABGI_UPDATE_URL）")
	}

	// 记录开始下载新版本的日志。
	autoLog.Sugar.Infof("开始下载新版本: %s", urls[0])
	// 先写入同目录临时文件，并在网络断流时重新下载。
	var downloaded updateDownloadResult
	var lastDownloadErr error
	for _, source := range urls {
		progress(ABGIUpdateProgress{Phase: "downloading", Message: "正在下载更新", Source: source})
		downloaded, lastDownloadErr = downloadUpdateFileProgress(updateHTTPClient, source, filepath.Dir(executablePath), func(current, total int64, speed int64) {
			percent := float64(0)
			if total > 0 {
				percent = float64(current) * 100 / float64(total)
			}
			progress(ABGIUpdateProgress{Phase: "downloading", Message: "正在下载更新", Current: current, Total: total, Percent: percent, Speed: speed, Source: source})
		})
		if lastDownloadErr == nil {
			break
		}
	}
	err = lastDownloadErr
	if err != nil {
		return result, err
	}
	tmpPath := downloaded.Path
	defer os.Remove(tmpPath)
	result.SHA256 = downloaded.SHA256
	progress(ABGIUpdateProgress{Phase: "verifying", Message: "正在校验更新文件", Current: downloaded.ByteCount, Total: downloaded.ByteCount, Percent: 100, Source: downloaded.Path})
	// 读取临时文件头并校验最小长度，拒绝网页或空文件。
	check, err := os.Open(tmpPath)
	if err != nil {
		return result, fmt.Errorf("打开更新临时文件失败: %w", err)
	}
	head := make([]byte, 2)
	_, err = io.ReadFull(check, head)
	check.Close()
	if err != nil || string(head) != "MZ" {
		return result, fmt.Errorf("下载的文件可能已损坏或不是有效的 PE 文件 (缺少 MZ 头)")
	}
	// 解析完整 PE 结构，避免仅凭 MZ 头接受被截断的可执行文件。
	peFile, err := pe.Open(tmpPath)
	if err != nil {
		return result, fmt.Errorf("下载的文件 PE 结构校验失败: %w", err)
	}
	_ = peFile.Close()
	// 使用已完整落盘的文件执行原子更新。
	reader, err := os.Open(tmpPath)
	if err != nil {
		return result, fmt.Errorf("读取更新临时文件失败: %w", err)
	}
	backupPath := newUpdateBackupPath(executablePath)
	progress(ABGIUpdateProgress{Phase: "applying", Message: "正在应用更新", Percent: 100})
	err = update.Apply(reader, update.Options{ // 显式使用唯一备份路径，避免残留 .old 被 Windows 锁定。
		TargetPath:  executablePath,
		OldSavePath: backupPath,
	})
	reader.Close()
	if err != nil {
		return result, fmt.Errorf("应用更新失败: %w", err)
	}
	result.OldExecutablePath = backupPath // 只有替换成功后才把备份路径交给重启助手。

	// 记录更新成功的日志，并提示用户重启程序
	autoLog.Sugar.Infof("更新成功！目标版本: %s，文件SHA256: %s", result.TargetVersion, result.SHA256)

	// 更新成功，返回nil表示无错误
	return result, nil
}

// mustExecutablePath 获取当前程序目录，失败时回退到当前目录以便返回可诊断错误。
func mustExecutablePath() string {
	path, err := os.Executable()
	if err != nil {
		return "."
	}
	return path
}

// normalizeUpdateExecutablePath 将进程可能返回的隐藏旧镜像路径还原为主程序路径。
func normalizeUpdateExecutablePath(path string) string {
	name := filepath.Base(path)
	if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".old") {
		return path
	}
	stem := strings.TrimSuffix(strings.TrimPrefix(name, "."), ".old")
	parts := strings.Split(stem, ".")
	if len(parts) > 1 {
		if _, err := strconv.ParseInt(parts[len(parts)-1], 10, 64); err == nil {
			stem = strings.Join(parts[:len(parts)-1], ".")
		}
	}
	return filepath.Join(filepath.Dir(path), stem)
}

// newUpdateBackupPath 为每次更新生成独立备份，避免固定 .auto-bgi.exe.old 发生路径冲突。
func newUpdateBackupPath(executablePath string) string {
	return filepath.Join(filepath.Dir(executablePath), fmt.Sprintf(".%s.%d.old", filepath.Base(executablePath), time.Now().UnixNano()))
}
