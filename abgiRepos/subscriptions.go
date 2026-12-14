package abgiRepos

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// SubscriptionRecord 保存上次成功安装的远端快照，本地路径仅用于展示。
type SubscriptionRecord struct {
	ID                string    `json:"id"`
	Category          string    `json:"category"`
	Path              string    `json:"path"`
	Directory         bool      `json:"directory"`
	LocalRelativePath string    `json:"localRelativePath"`
	InstalledVersion  string    `json:"installedVersion"`
	RemoteModified    string    `json:"remoteModified"`
	RemoteSize        int64     `json:"remoteSize"`
	RemoteFileCount   int       `json:"remoteFileCount"`
	SubscribedAt      time.Time `json:"subscribedAt"`
	LastSyncedAt      time.Time `json:"lastSyncedAt"`
}

// 检查结果只在请求期间生成，避免覆盖已安装版本。
type subscriptionStatus struct {
	SubscriptionRecord
	HasUpdate       bool   `json:"hasUpdate"`
	MissingRemote   bool   `json:"missingRemote"`
	LatestVersion   string `json:"latestVersion"`
	LatestModified  string `json:"latestModified"`
	LatestSize      int64  `json:"latestSize"`
	LatestFileCount int    `json:"latestFileCount"`
}

// 默认在程序工作目录下创建数据目录。
func (s *Service) subscriptionsFile() string {
	if file := strings.TrimSpace(s.options.SubscriptionsFile); file != "" {
		return file
	}
	return filepath.Join("data", "abgi-repos-subscriptions.json")
}

// 仅将不存在的清单视为空，拒绝使用损坏或路径不合法的记录进行更新。
func (s *Service) readSubscriptions() ([]SubscriptionRecord, error) {
	raw, err := os.ReadFile(s.subscriptionsFile())
	if errors.Is(err, os.ErrNotExist) {
		return []SubscriptionRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	var records []SubscriptionRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	for i := range records {
		r := &records[i]
		category, path, err := normalizeRepositoryFile(r.Category, r.Path)
		if err != nil || category != r.Category || path != r.Path || r.ID != category+":"+path ||
			(r.Directory && category != CategoryJS && category != CategoryPathing) {
			return nil, errUnsafeRepositoryPath
		}
		r.LocalRelativePath = localUserRelativePath(category, path)
	}
	return records, nil
}

// 同目录写入并同步临时文件，最后一次改名替换，失败时保留原清单。
func (s *Service) writeSubscriptions(records []SubscriptionRecord) error {
	file := s.subscriptionsFile()
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".subscriptions-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = json.NewEncoder(tmp).Encode(records); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), file)
}

// 每次列表检查或批量更新只加载一次文件树。
func (s *Service) subscriptionTree(c *gin.Context) ([]*bridgeNode, *remoteError) {
	resp, remoteErr := s.getJSON(c, "tree", nil)
	if remoteErr != nil {
		return nil, remoteErr
	}
	var tree treeResponse
	if decodeJSONResponse(resp, &tree) != nil {
		return nil, &remoteError{http.StatusBadGateway, "仓库服务返回的文件树无效"}
	}
	return tree.Tree, nil
}

// 旧版目录没有汇总字段时，递归计算文件大小和数量。
func nodeStats(node *bridgeNode) (int64, int) {
	if node.Type != "directory" {
		return node.Size, 1
	}
	var size int64
	var count int
	if node.TotalSize == 0 || node.FileCount == 0 {
		for _, child := range node.Children {
			if child == nil {
				continue
			}
			n, files := nodeStats(child)
			size += n
			count += files
		}
	}
	if node.TotalSize != 0 {
		size = node.TotalSize
	} else if size == 0 {
		size = node.Size
	}
	if node.FileCount != 0 {
		count = node.FileCount
	}
	return size, count
}

// 写入和检查使用相同的元数据来源，时间兼容字符串与数字时间戳。
func checkSubscription(r SubscriptionRecord, node *bridgeNode) subscriptionStatus {
	status := subscriptionStatus{SubscriptionRecord: r}
	if node == nil || (r.Directory && node.Type != "directory") || (!r.Directory && node.Type != "file") {
		status.MissingRemote = true
		return status
	}
	if r.Directory && r.Category == CategoryJS && node.Manifest != nil {
		status.LatestVersion = strings.TrimSpace(node.Manifest.Version)
	}
	if json.Unmarshal(node.Modified, &status.LatestModified) != nil {
		status.LatestModified = string(node.Modified)
	}
	status.LatestSize, status.LatestFileCount = nodeStats(node)
	status.HasUpdate = (status.LatestVersion != "" && status.LatestVersion != r.InstalledVersion) ||
		status.LatestModified != r.RemoteModified || status.LatestSize != r.RemoteSize || status.LatestFileCount != r.RemoteFileCount
	return status
}

// 调用方持有订阅变更锁。每项落盘成功后立即保存进度，重复订阅保留首次时间。
func (s *Service) syncSubscription(c *gin.Context, records *[]SubscriptionRecord, r *SubscriptionRecord, node *bridgeNode, subscriber string) (gin.H, *remoteError) {
	var result gin.H
	var remoteErr *remoteError
	if r.Directory {
		result, remoteErr = s.installDirectory(c, r.Category, r.Path, subscriber, s.betterGIAddress(), node)
	} else {
		result, remoteErr = s.installFile(c, r.Category, r.Path, subscriber, s.betterGIAddress())
	}
	if remoteErr != nil {
		return nil, remoteErr
	}

	// 优先记录实际安装的脚本版本，缺失时采用树摘要。
	status := checkSubscription(*r, node)
	r.LocalRelativePath = localUserRelativePath(r.Category, r.Path)
	r.RemoteModified, r.RemoteSize, r.RemoteFileCount = status.LatestModified, status.LatestSize, status.LatestFileCount
	r.InstalledVersion = status.LatestVersion
	if version, _ := result["scriptVersion"].(string); version != "" {
		r.InstalledVersion = version
	}
	if status.MissingRemote {
		r.RemoteSize, r.RemoteFileCount = result["size"].(int64), 1
	}
	r.LastSyncedAt = time.Now().UTC()
	r.SubscribedAt = r.LastSyncedAt
	index := slices.IndexFunc(*records, func(old SubscriptionRecord) bool { return old.ID == r.ID })
	next := slices.Clone(*records)
	if index < 0 {
		next = append(next, *r)
	} else {
		r.SubscribedAt = next[index].SubscribedAt
		next[index] = *r
	}
	if err := s.writeSubscriptions(next); err != nil {
		return nil, &remoteError{http.StatusInternalServerError, "保存本地订阅清单失败"}
	}
	*records = next
	return result, nil
}

// 离线列表只读本地快照，无需等待批量下载结束。
func (s *Service) handleSubscriptions(c *gin.Context) {
	records, err := s.readSubscriptions()
	if err != nil {
		writeBridgeError(c, http.StatusInternalServerError, "读取本地订阅清单失败")
		return
	}
	check := strings.ToLower(c.Query("checkUpdate"))
	if check == "0" || check == "false" {
		c.JSON(http.StatusOK, gin.H{"subscriptions": records, "updateCount": 0})
		return
	}
	tree, remoteErr := s.subscriptionTree(c)
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	items := make([]subscriptionStatus, 0, len(records))
	count := 0
	for _, r := range records {
		item := checkSubscription(r, findBridgeNode(tree, r.Category+"/"+r.Path))
		if item.HasUpdate {
			count++
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"subscriptions": items, "updateCount": count})
}

// 按清单顺序更新，单项失败继续下一项，缺失和无变化项均计入跳过。
func (s *Service) handleUpdateAll(c *gin.Context) {
	s.subscriptionMu.Lock()
	defer s.subscriptionMu.Unlock()
	records, err := s.readSubscriptions()
	if err != nil {
		writeBridgeError(c, http.StatusInternalServerError, "读取本地订阅清单失败")
		return
	}
	tree, remoteErr := s.subscriptionTree(c)
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	updated := []SubscriptionRecord{}
	failed := []gin.H{}
	skipped := 0
	for _, r := range records {
		node := findBridgeNode(tree, r.Category+"/"+r.Path)
		if !checkSubscription(r, node).HasUpdate {
			skipped++
			continue
		}
		if _, syncErr := s.syncSubscription(c, &records, &r, node, ""); syncErr != nil {
			failed = append(failed, gin.H{"id": r.ID, "category": r.Category, "path": r.Path, "error": syncErr.message})
			continue
		}
		updated = append(updated, r)
	}
	c.JSON(http.StatusOK, gin.H{"updated": updated, "skipped": skipped, "failed": failed})
}

// 只删除已订阅的目标，重新计算路径并拒绝分类根、链接和类型变化。
func (s *Service) removeLocalSubscription(r SubscriptionRecord) error {
	base := s.betterGIAddress()
	target, err := ResolveTargetPath(r.Category, r.Path, base)
	if err != nil {
		return errUnsafeRepositoryPath
	}
	root, err := ResolveCategoryRoot(r.Category, base)
	if err != nil || target == root || ensureNoSymlinkPath(filepath.Dir(root), target) != nil {
		return errUnsafeRepositoryPath
	}
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() != r.Directory {
		return errUnsafeRepositoryPath
	}
	if r.Directory {
		return os.RemoveAll(target)
	}
	return os.Remove(target)
}

// 支持 JSON 与查询参数，默认保留本地内容。
func (s *Service) handleUnsubscribe(c *gin.Context) {
	var input struct {
		Category    string `json:"category" form:"category"`
		Path        string `json:"path" form:"path"`
		DeleteLocal bool   `json:"deleteLocal" form:"deleteLocal"`
	}
	var err error
	if c.Request.ContentLength != 0 {
		err = c.ShouldBindJSON(&input)
	} else {
		err = c.ShouldBindQuery(&input)
	}
	category, path, pathErr := normalizeRepositoryFile(input.Category, input.Path)
	if err != nil || pathErr != nil {
		writeBridgeError(c, http.StatusBadRequest, "取消订阅参数无效")
		return
	}
	s.subscriptionMu.Lock()
	defer s.subscriptionMu.Unlock()
	records, err := s.readSubscriptions()
	if err != nil {
		writeBridgeError(c, http.StatusInternalServerError, "读取本地订阅清单失败")
		return
	}
	index := slices.IndexFunc(records, func(r SubscriptionRecord) bool { return r.Category == category && r.Path == path })
	if index < 0 {
		writeBridgeError(c, http.StatusNotFound, "未找到本地订阅")
		return
	}
	if input.DeleteLocal {
		if err := s.removeLocalSubscription(records[index]); err != nil {
			if errors.Is(err, errUnsafeRepositoryPath) {
				writeBridgeError(c, http.StatusBadRequest, "本地订阅路径无效")
			} else {
				writeBridgeError(c, http.StatusInternalServerError, "删除本地订阅文件失败")
			}
			return
		}
	}
	if err := s.writeSubscriptions(slices.Delete(records, index, index+1)); err != nil {
		writeBridgeError(c, http.StatusInternalServerError, "保存本地订阅清单失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"category": category, "path": path, "deleted": true})
}
