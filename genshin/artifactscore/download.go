package artifactscore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

// ruleHTTPClient 设置单请求超时；整次同步另受调用层上下文限制。
var ruleHTTPClient = &http.Client{Timeout: 45 * time.Second}

// upstreamCommit 与 upstreamTree 仅映射 GitHub 下载所需的公开字段。
type upstreamCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

type upstreamTree struct {
	Truncated bool `json:"truncated"`
	Tree      []struct {
		Path string `json:"path"`
		Type string `json:"type"`
		SHA  string `json:"sha"`
		Size int64  `json:"size"`
	} `json:"tree"`
}

// downloadSnapshot 先固定提交，再发现角色文件；不会把不同版本的公式和角色规则混在一起。
func downloadSnapshot(ctx context.Context, previous *ruleSnapshot) (*ruleSnapshot, error) {
	const apiBase = "https://api.github.com/repos/yoimiya-kokomi/miao-plugin"
	data, err := downloadRuleURL(ctx, apiBase+"/commits/master", 1<<20)
	if err != nil {
		return nil, err
	}
	var commit upstreamCommit
	if err = json.Unmarshal(data, &commit); err != nil {
		return nil, err
	}
	if !gitSHA.MatchString(commit.SHA) || commit.Commit.Committer.Date.IsZero() {
		return nil, fmt.Errorf("GitHub 未返回有效的规则提交")
	}
	if previous != nil && previous.Commit == commit.SHA {
		// 保持旧快照不可变，复用只读文件内容即可避免重复下载。
		snapshot := *previous
		snapshot.CheckedAt = time.Now().UTC()
		return &snapshot, nil
	}
	data, err = downloadRuleURL(ctx, apiBase+"/git/trees/"+commit.SHA+"?recursive=1", 16<<20)
	if err != nil {
		return nil, err
	}
	var tree upstreamTree
	if err = json.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	if tree.Truncated {
		return nil, fmt.Errorf("GitHub 文件树不完整，暂不切换规则")
	}
	snapshot := &ruleSnapshot{
		Schema: snapshotSchema, Commit: commit.SHA, UpdatedAt: commit.Commit.Committer.Date,
		CheckedAt: time.Now().UTC(), Files: make(map[string]string), Blobs: make(map[string]string),
	}
	names := make([]string, 0)
	var totalSize int64
	for _, entry := range tree.Tree {
		if entry.Type != "blob" || !isRulePath(entry.Path) {
			continue
		}
		totalSize += entry.Size
		if entry.Size < 0 || entry.Size > maxFileSize || totalSize > maxSnapshotSize || len(names) >= maxRuleFiles || !gitSHA.MatchString(entry.SHA) {
			return nil, fmt.Errorf("上游规则数量、大小或校验信息异常")
		}
		names = append(names, entry.Path)
		snapshot.Blobs[entry.Path] = entry.SHA
		if previous != nil && previous.Blobs[entry.Path] == entry.SHA {
			if content, ok := previous.Files[entry.Path]; ok {
				snapshot.Files[entry.Path] = content
			}
		}
	}
	for _, required := range requiredRulePaths {
		if _, ok := snapshot.Blobs[required]; !ok {
			return nil, fmt.Errorf("上游缺少必要评分模块 %s", required)
		}
	}
	// 并发数固定为六个，首次同步不为每个角色无限创建网络连接。
	sort.Strings(names)
	jobs := make(chan string)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	var resultMu sync.Mutex
	var firstErr error
	for worker := 0; worker < 6; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for name := range jobs {
				resultMu.Lock()
				_, cached := snapshot.Files[name]
				resultMu.Unlock()
				if cached {
					continue
				}
				content, fetchErr := downloadRuleURL(ctx, "https://raw.githubusercontent.com/yoimiya-kokomi/miao-plugin/"+commit.SHA+"/"+name, maxFileSize)
				if fetchErr == nil && gitBlobHash(string(content)) != snapshot.Blobs[name] {
					fetchErr = fmt.Errorf("下载规则校验失败：%s", name)
				}
				resultMu.Lock()
				if fetchErr != nil {
					if firstErr == nil {
						firstErr = fetchErr
						cancel()
					}
				} else {
					snapshot.Files[name] = string(content)
				}
				resultMu.Unlock()
			}
		}()
	}
dispatch:
	for _, name := range names {
		select {
		case jobs <- name:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	workers.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = validateSnapshot(snapshot); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// downloadRuleURL 只请求公开源码，禁止把账号面板信息放入网络请求。
func downloadRuleURL(ctx context.Context, address string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "ABGI-Miao-ArtifactScore")
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := ruleHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("规则源请求失败：HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("规则源响应过大")
	}
	return data, nil
}
