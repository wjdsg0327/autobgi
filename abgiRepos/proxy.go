package abgiRepos

// This file contains the ABGI-side bridge for the standalone repository
// service.  The browser talks to ABGI only; the upstream repository address is
// resolved in this package and is never included in a response.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"auto-bgi/config"
	"github.com/gin-gonic/gin"
)

// defaultRepositoryURL 通过编译期 -ldflags -X 注入，未注入时在 init() 中回退读取环境变量。
var defaultRepositoryURL = ""

func init() {
	defaultRepositoryURL = config.ResolveBuildEnv(defaultRepositoryURL, "ABGI_REPOSITORY_URL")
}

const (
	defaultDownloadLimit = 100 << 20
	defaultUploadLimit   = 50 << 20
	batchUploadFactor    = 4
	maxFolderFiles       = 500
	maxFolderSize        = 200 << 20
	maxJSONResponseSize  = 8 << 20
	maxManifestSize      = 1 << 20
)

// Options configures the local bridge.  Empty values are resolved at request
// time from environment variables and main.json, which makes a running ABGI
// instance pick up a changed repository endpoint without exposing it to the
// browser.  Tests and embedders can provide a custom HTTP client and paths.
type Options struct {
	RemoteURL       string
	BetterGIAddress string
	Client          *http.Client
	MaxDownloadSize int64
	MaxUploadSize   int64
	// SubscriptionsFile 可指定独立的本地订阅清单。
	SubscriptionsFile string
}

// Service is the ABGI-side repository bridge.
type Service struct {
	options Options
	client  *http.Client
	writeMu sync.Mutex
	// 串行处理订阅变更，防止批量更新重新写入已取消的记录。
	subscriptionMu sync.Mutex
}

// NewService creates a bridge service.  It does not make network requests or
// create any local directories until a request needs them.
func NewService(options Options) *Service {
	if options.MaxDownloadSize <= 0 || options.MaxDownloadSize > 1<<30 {
		options.MaxDownloadSize = defaultDownloadLimit
	}
	if options.MaxUploadSize <= 0 || options.MaxUploadSize > defaultUploadLimit {
		options.MaxUploadSize = defaultUploadLimit
	}
	client := options.Client
	if client == nil {
		transport := http.DefaultTransport
		if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = defaultTransport.Clone()
		}
		client = &http.Client{
			Transport: transport,
			Timeout:   2 * time.Minute,
			// The bridge must not follow a redirect to an arbitrary host.  A
			// redirect response is converted to a generic upstream error.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	} else {
		// Do not mutate a caller-owned client, but still enforce the bridge's
		// redirect boundary when a custom client did not set one.  Otherwise a
		// 3xx response could be followed to a host outside the configured
		// repository before we get a chance to sanitize it.
		copyClient := *client
		if copyClient.CheckRedirect == nil {
			copyClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			}
		}
		if copyClient.Timeout <= 0 {
			copyClient.Timeout = 2 * time.Minute
		}
		client = &copyClient
	}
	return &Service{options: options, client: client}
}

// NewServiceWithConfig is a small convenience for callers that only need a
// fixed endpoint and BetterGI root.  NewService remains the more flexible API
// because it also accepts limits and a custom HTTP client.
func NewServiceWithConfig(remoteURL, betterGIAddress string) *Service {
	return NewService(Options{RemoteURL: remoteURL, BetterGIAddress: betterGIAddress})
}

// RegisterRoutes is the package-level convenience used by menu/menu.go.  The
// caller normally passes the already-authenticated /api route group.
func RegisterRoutes(group *gin.RouterGroup, services ...*Service) {
	var service *Service
	if len(services) > 0 {
		service = services[0]
	}
	if service == nil {
		service = NewService(Options{})
	}
	service.RegisterRoutes(group)
}

// RegisterEngineRoutes is useful for focused tests or integrations that own
// the Gin engine rather than an existing authenticated /api group.  Production
// ABGI should use RegisterRoutes from inside its auth-protected group.
func RegisterEngineRoutes(engine *gin.Engine, services ...*Service) {
	if engine == nil {
		return
	}
	RegisterRoutes(engine.Group("/api"), services...)
}

// RegisterRoutes installs the browser-facing relative routes below
// /abgiRepos.  The upstream /api/repository prefix is intentionally absent
// from this public surface.
func (s *Service) RegisterRoutes(group *gin.RouterGroup) {
	if s == nil {
		s = NewService(Options{})
	}
	repository := group.Group("/abgiRepos")
	repository.GET("/categories", s.handleCategories)
	repository.GET("/tree", s.handleTree)
	repository.GET("/files/:category/*path", s.handleDownload)
	repository.POST("/subscriptions", s.handleSubscribe)
	// 本地订阅管理与旧订阅入口共用相同的路径映射。
	repository.GET("/subscriptions", s.handleSubscriptions)
	repository.POST("/subscriptions/update-all", s.handleUpdateAll)
	repository.DELETE("/subscriptions", s.handleUnsubscribe)
	repository.POST("/subscribe", s.handleSubscribe)
	repository.POST("/upload", s.handleUpload)
	repository.POST("/admin/login", s.handleAdminLogin)
	repository.POST("/admin/codes", s.handleCreateCode)
	repository.GET("/admin/codes", s.handleListCodes)
	repository.DELETE("/admin/codes/:id", s.handleDeleteCode)
	repository.DELETE("/admin/files/:category/*path", s.handleAdminDeleteFile)
	// 管理操作只允许转发到固定的上游端点。
	for _, endpoint := range []string{"admin/files/rename", "admin/files/batch-delete"} {
		repository.POST("/"+endpoint, func(c *gin.Context) { s.proxyAdminJSON(c, endpoint, http.MethodPost) })
	}
}

type bridgeCategory struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type bridgeNode struct {
	Name     string          `json:"name"`
	Path     string          `json:"path"`
	Type     string          `json:"type"`
	Size     int64           `json:"size,omitempty"`
	Modified json.RawMessage `json:"modified,omitempty"`
	Children []*bridgeNode   `json:"children,omitempty"`
	// 新仓库提供目录统计和脚本摘要，旧仓库可省略。
	FileCount int                 `json:"fileCount,omitempty"`
	TotalSize int64               `json:"totalSize,omitempty"`
	Manifest  *bridgeNodeManifest `json:"manifest,omitempty"`
}

// 树中的清单摘要使用驼峰字段，安装时仍校验实际脚本清单。
type bridgeNodeManifest struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	SavedFiles  []string `json:"savedFiles"`
}

type treeResponse struct {
	Categories []bridgeCategory `json:"categories"`
	Tree       []*bridgeNode    `json:"tree"`
}

type subscriptionResponse struct {
	ID         string    `json:"id"`
	Category   string    `json:"category"`
	Path       string    `json:"path"`
	Subscriber string    `json:"subscriber"`
	CreatedAt  time.Time `json:"createdAt"`
}

// bridgeScriptManifest 是脚本目录中 manifest.json 的最小兼容模型。
// name、version 和 saved_files 允许通过 JSON 大小写差异读取，兼容 BGI
// 现有脚本清单的写法。
type bridgeScriptManifest struct {
	Name       string
	Version    string
	SavedFiles []string
}

type uploadResponse struct {
	Category string `json:"category"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
}

type batchUploadResponse struct {
	Category string           `json:"category"`
	Files    []uploadResponse `json:"files"`
	Count    int              `json:"count"`
	Size     int64            `json:"size"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type codeResponse struct {
	ID        string    `json:"id"`
	Code      string    `json:"code,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	// Permanent 用于把仓库服务返回的永久授权码类型透传给管理界面。
	Permanent bool `json:"permanent,omitempty"`
	// 授权码备注同时用于创建结果和列表。
	Note string `json:"note,omitempty"`
}

type codesResponse struct {
	Codes []codeResponse `json:"codes"`
}

var localCategories = []bridgeCategory{
	{Key: CategoryJS, Name: "JS 脚本", Description: "BetterGI JavaScript 脚本"},
	{Key: CategoryPathing, Name: "Pathing 地图追踪", Description: "地图追踪路线文件"},
	{Key: CategoryCombat, Name: "Combat 战斗策略", Description: "战斗策略文件"},
	{Key: CategoryConfig, Name: "Config 配置组", Description: "配置组示例 JSON 文件"},
}

func cloneLocalCategories() []bridgeCategory {
	return append([]bridgeCategory(nil), localCategories...)
}

func (s *Service) handleCategories(c *gin.Context) {
	response, err := s.getJSON(c, "categories", nil)
	if err != nil {
		writeBridgeError(c, err.status, err.message)
		return
	}
	var payload struct {
		Categories []bridgeCategory `json:"categories"`
	}
	if err := decodeJSONResponse(response, &payload); err != nil {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
		return
	}
	if len(payload.Categories) == 0 {
		payload.Categories = cloneLocalCategories()
	}
	c.JSON(http.StatusOK, gin.H{"categories": payload.Categories})
}

func (s *Service) handleTree(c *gin.Context) {
	response, err := s.getJSON(c, "tree", nil)
	if err != nil {
		writeBridgeError(c, err.status, err.message)
		return
	}
	var payload treeResponse
	if err := decodeJSONResponse(response, &payload); err != nil {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
		return
	}
	if len(payload.Categories) == 0 {
		payload.Categories = cloneLocalCategories()
	}
	if payload.Tree == nil {
		payload.Tree = []*bridgeNode{}
	}
	c.JSON(http.StatusOK, gin.H{"categories": payload.Categories, "tree": payload.Tree})
}

func (s *Service) handleDownload(c *gin.Context) {
	category, relative, err := normalizeRepositoryFile(c.Param("category"), strings.TrimPrefix(c.Param("path"), "/"))
	if err != nil {
		writeBridgeError(c, http.StatusBadRequest, "仓库文件路径无效")
		return
	}
	response, remoteErr := s.requestRemoteFile(c, category, relative)
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	defer response.Body.Close()
	if response.ContentLength > s.options.MaxDownloadSize {
		writeBridgeError(c, http.StatusRequestEntityTooLarge, "文件超过下载大小限制")
		return
	}

	filename := filepath.Base(filepath.FromSlash(relative))
	if filename == "." || filename == string(filepath.Separator) || filename == "" {
		filename = "repository-file"
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	c.Header("X-Content-Type-Options", "nosniff")
	contentType := safeContentType(response.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = mime.TypeByExtension(strings.ToLower(filepath.Ext(filename)))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	if response.ContentLength >= 0 {
		c.Header("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	c.Status(http.StatusOK)
	limited := io.LimitReader(response.Body, s.options.MaxDownloadSize+1)
	if _, copyErr := io.Copy(c.Writer, limited); copyErr != nil {
		// The status and headers have already been sent.  There is no safe way
		// to append an error body without corrupting the file response.
		return
	}
}

func (s *Service) handleSubscribe(c *gin.Context) {
	var input struct {
		Category   string `json:"category"`
		Path       string `json:"path"`
		Subscriber string `json:"subscriber"`
		Directory  bool   `json:"directory"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		writeBridgeError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	category, relative, err := normalizeRepositoryFile(input.Category, input.Path)
	if err != nil {
		writeBridgeError(c, http.StatusBadRequest, "仓库文件路径无效")
		return
	}
	// 首次订阅和更新共用安装逻辑，只有主动订阅需要向仓库登记。
	if input.Directory && category != CategoryJS && category != CategoryPathing {
		writeBridgeError(c, http.StatusBadRequest, "只有 JS 脚本和地图追踪支持文件夹订阅")
		return
	}
	s.subscriptionMu.Lock()
	defer s.subscriptionMu.Unlock()
	if _, err := ResolveTargetPath(category, relative, s.betterGIAddress()); err != nil {
		writeBridgeError(c, http.StatusBadRequest, "BetterGI 用户目录不可用")
		return
	}
	records, err := s.readSubscriptions()
	if err != nil {
		writeBridgeError(c, http.StatusInternalServerError, "读取本地订阅清单失败")
		return
	}
	// 单文件兼容没有文件树的旧仓库，目录必须先取得完整树。
	tree, remoteErr := s.subscriptionTree(c)
	if remoteErr != nil && input.Directory {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	record := SubscriptionRecord{ID: category + ":" + relative, Category: category, Path: relative, Directory: input.Directory}
	result, remoteErr := s.syncSubscription(c, &records, &record, findBridgeNode(tree, category+"/"+relative), normalizeSubscriber(c, input.Subscriber))
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	c.JSON(http.StatusCreated, result)
}

// 批量更新传入空订阅者，跳过上游的重复登记。
func (s *Service) registerSubscription(c *gin.Context, category, relative, subscriber string) (subscriptionResponse, *remoteError) {
	var decoded subscriptionResponse
	if subscriber == "" {
		return decoded, nil
	}
	payload := map[string]string{"category": category, "path": relative, "subscriber": subscriber}
	response, remoteErr := s.postJSON(c, "subscriptions", payload, nil)
	if remoteErr != nil {
		return decoded, remoteErr
	}
	if decodeJSONResponse(response, &decoded) != nil {
		return decoded, &remoteError{http.StatusBadGateway, "仓库服务返回的订阅结果无效"}
	}
	return decoded, nil
}

// 安装单文件时先暂存下载内容，再登记并提交。
func (s *Service) installFile(c *gin.Context, category, relative, subscriber, betterGIAddress string) (gin.H, *remoteError) {
	target, err := ResolveTargetPath(category, relative, betterGIAddress)
	if err != nil {
		return nil, &remoteError{http.StatusBadRequest, "BetterGI 用户目录不可用"}
	}

	// Download before reporting subscription success. A failed upstream
	// download therefore cannot appear as a successful subscription.
	response, remoteErr := s.requestRemoteFile(c, category, relative)
	if remoteErr != nil {
		return nil, remoteErr
	}
	tempPath, size, stageErr := s.stageDownloadedFile(response, target)
	response.Body.Close()
	if stageErr != nil {
		return nil, stageErr
	}
	defer os.Remove(tempPath)

	decoded, requestErr := s.registerSubscription(c, category, relative, subscriber)
	if requestErr != nil {
		return nil, requestErr
	}
	if err := s.commitDownloadedFile(category, relative, betterGIAddress, tempPath, target); err != nil {
		return nil, &remoteError{http.StatusInternalServerError, "保存订阅文件失败"}
	}
	// These fields are derived from the validated request, rather than copied
	// from an arbitrary upstream response.  Besides keeping the local contract
	// stable, this prevents a compromised repository from injecting an absolute
	// URL or filesystem path into the browser response.
	decoded.Category = category
	decoded.Path = relative
	decoded.Subscriber = subscriber
	decoded.ID = sanitizeOpaqueID(decoded.ID)
	if decoded.CreatedAt.IsZero() {
		decoded.CreatedAt = time.Now().UTC()
	}
	localPath := localUserRelativePath(category, relative)
	return gin.H{
		"id": decoded.ID, "category": decoded.Category, "path": decoded.Path,
		"subscriber": decoded.Subscriber, "createdAt": decoded.CreatedAt,
		"localPath": localPath, "size": size, "downloaded": true,
	}, nil
}

// 使用本次检查的树节点安装目录，沿用原来的完整路径和大小校验。
func (s *Service) installDirectory(c *gin.Context, category, relative, subscriber, betterGIAddress string, node *bridgeNode) (gin.H, *remoteError) {
	if node == nil {
		return nil, &remoteError{http.StatusNotFound, "仓库文件夹不存在"}
	}
	if node.Type != "directory" {
		return nil, &remoteError{http.StatusBadRequest, "订阅路径不是文件夹"}
	}
	filePaths := make([]string, 0)
	if err := collectBridgeFilePaths(node, category, &filePaths); err != nil {
		return nil, &remoteError{http.StatusBadRequest, "仓库文件夹路径无效"}
	}
	if len(filePaths) == 0 {
		return nil, &remoteError{http.StatusNotFound, "仓库文件夹为空"}
	}
	if len(filePaths) > maxFolderFiles {
		return nil, &remoteError{http.StatusRequestEntityTooLarge, "文件夹内文件数量超过限制"}
	}

	// JS 脚本必须先读取并校验 manifest，Pathing 目录保持原有的普通同步协议。
	manifest := bridgeScriptManifest{}
	savedPatterns := []string(nil)
	var err error
	if category == CategoryJS {
		manifestRelative := filepath.ToSlash(filepath.Join(relative, "manifest.json"))
		var remoteErr *remoteError
		manifest, remoteErr = s.fetchRemoteManifest(c, category, manifestRelative)
		if remoteErr != nil {
			// 清单缺失属于脚本订阅参数错误，统一返回 400，避免把上游文件
			// 不存在的 404 暴露成普通目录下载失败。
			if remoteErr.status == http.StatusNotFound {
				remoteErr = &remoteError{status: http.StatusBadRequest, message: "JS 脚本目录缺少 manifest.json"}
			}
			return nil, remoteErr
		}
		savedPatterns, err = validateSavedFilePatterns(manifest.SavedFiles)
		if err != nil {
			return nil, &remoteError{http.StatusBadRequest, "脚本 manifest.json 的 saved_files 无效"}
		}
		// 某些旧仓库树没有把 manifest 放入 children，仍然把清单补进完整安装目录。
		hasManifest := false
		for _, filePath := range filePaths {
			if filepath.ToSlash(filePath) == manifestRelative {
				hasManifest = true
				break
			}
		}
		if !hasManifest {
			filePaths = append(filePaths, manifestRelative)
			if len(filePaths) > maxFolderFiles {
				return nil, &remoteError{http.StatusRequestEntityTooLarge, "文件夹内文件数量超过限制"}
			}
		}
	}

	target, err := ResolveTargetPath(category, relative, betterGIAddress)
	if err != nil {
		return nil, &remoteError{http.StatusBadRequest, "BetterGI 用户目录不可用"}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, &remoteError{http.StatusInternalServerError, "无法创建 BetterGI 文件目录"}
	}
	// 临时目录和正式目录放在同一父目录，Windows 下可以通过 Rename 完成目录级提交。
	staging, err := os.MkdirTemp(filepath.Dir(target), ".abgi-repository-staging-*")
	if err != nil {
		return nil, &remoteError{http.StatusInternalServerError, "无法创建订阅临时目录"}
	}
	stagingConsumed := false
	defer func() {
		if !stagingConsumed {
			_ = os.RemoveAll(staging)
		}
	}()

	var totalSize int64
	for _, filePath := range filePaths {
		_, pathErr := ResolveTargetPath(category, filePath, betterGIAddress)
		if pathErr != nil {
			return nil, &remoteError{http.StatusBadRequest, "BetterGI 用户目录不可用"}
		}
		directoryPrefix := filepath.ToSlash(filepath.Join(category, relative)) + "/"
		repositoryPath := filepath.ToSlash(filepath.Join(category, filePath))
		if !strings.HasPrefix(repositoryPath, directoryPrefix) {
			return nil, &remoteError{http.StatusBadRequest, "仓库文件路径超出订阅目录"}
		}
		subPath := strings.TrimPrefix(repositoryPath, directoryPrefix)
		if subPath == "" {
			return nil, &remoteError{http.StatusBadRequest, "仓库文件路径无效"}
		}
		stagedTarget := filepath.Join(staging, filepath.FromSlash(subPath))
		fileResponse, fileErr := s.requestRemoteFile(c, category, filePath)
		if fileErr != nil {
			return nil, fileErr
		}
		tempPath, size, stageErr := s.stageDownloadedFile(fileResponse, stagedTarget)
		_ = fileResponse.Body.Close()
		if stageErr != nil {
			return nil, stageErr
		}
		totalSize += size
		if totalSize > maxFolderSize {
			_ = os.Remove(tempPath)
			return nil, &remoteError{http.StatusRequestEntityTooLarge, "文件夹总大小超过限制"}
		}
		if err := replaceLocalFile(tempPath, stagedTarget); err != nil {
			return nil, &remoteError{http.StatusInternalServerError, "写入订阅临时目录失败"}
		}
	}

	decoded, requestErr := s.registerSubscription(c, category, relative, subscriber)
	if requestErr != nil {
		return nil, requestErr
	}

	// 备份和目录替换必须在同一把写锁内完成，避免两个订阅请求交错读取、
	// 覆盖彼此刚恢复的用户文件。
	s.writeMu.Lock()
	preservedCount := 0
	if category == CategoryJS && len(savedPatterns) > 0 {
		preservedCount, err = preserveSavedFiles(target, staging, savedPatterns)
		if err != nil {
			s.writeMu.Unlock()
			return nil, &remoteError{http.StatusBadRequest, "备份脚本用户文件失败"}
		}
	}
	if err := s.commitDownloadedDirectoryLocked(category, relative, betterGIAddress, staging, target); err != nil {
		s.writeMu.Unlock()
		return nil, &remoteError{http.StatusInternalServerError, "保存订阅目录失败"}
	}
	s.writeMu.Unlock()
	stagingConsumed = true
	decoded.Category = category
	decoded.Path = relative
	decoded.Subscriber = subscriber
	decoded.ID = sanitizeOpaqueID(decoded.ID)
	if decoded.CreatedAt.IsZero() {
		decoded.CreatedAt = time.Now().UTC()
	}
	return gin.H{
		"id": decoded.ID, "category": category, "path": relative,
		"subscriber": subscriber, "createdAt": decoded.CreatedAt,
		"localPath": localUserRelativePath(category, relative),
		"count":     len(filePaths), "size": totalSize, "directory": true, "downloaded": true,
		"preservedCount": preservedCount, "scriptName": manifest.Name, "scriptVersion": manifest.Version,
	}, nil
}

func findBridgeNode(nodes []*bridgeNode, path string) *bridgeNode {
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Path == path {
			return node
		}
		if found := findBridgeNode(node.Children, path); found != nil {
			return found
		}
	}
	return nil
}

func collectBridgeFilePaths(node *bridgeNode, category string, result *[]string) error {
	if node == nil {
		return nil
	}
	if node.Type == "file" {
		prefix := category + "/"
		if !strings.HasPrefix(node.Path, prefix) {
			return errors.New("file path outside category")
		}
		_, relative, err := normalizeRepositoryFile(category, strings.TrimPrefix(node.Path, prefix))
		if err != nil {
			return err
		}
		*result = append(*result, relative)
		return nil
	}
	if node.Type != "directory" {
		return errors.New("unknown repository node type")
	}
	for _, child := range node.Children {
		if err := collectBridgeFilePaths(child, category, result); err != nil {
			return err
		}
	}
	return nil
}

// fetchRemoteManifest 下载并解析脚本目录的 manifest.json。
// 清单在任何本地目录创建和文件写入前完成大小、JSON 结构校验。
func (s *Service) fetchRemoteManifest(c *gin.Context, category, relative string) (bridgeScriptManifest, *remoteError) {
	response, remoteErr := s.requestRemoteFile(c, category, relative)
	if remoteErr != nil {
		return bridgeScriptManifest{}, remoteErr
	}
	defer response.Body.Close()
	if response.ContentLength > maxManifestSize {
		return bridgeScriptManifest{}, &remoteError{status: http.StatusRequestEntityTooLarge, message: "manifest.json 超过大小限制"}
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxManifestSize+1))
	if err != nil {
		return bridgeScriptManifest{}, &remoteError{status: http.StatusBadGateway, message: "下载 manifest.json 失败"}
	}
	if len(raw) > maxManifestSize {
		return bridgeScriptManifest{}, &remoteError{status: http.StatusRequestEntityTooLarge, message: "manifest.json 超过大小限制"}
	}
	manifest, err := decodeBridgeManifest(raw)
	if err != nil {
		return bridgeScriptManifest{}, &remoteError{status: http.StatusBadRequest, message: "manifest.json 格式无效"}
	}
	return manifest, nil
}

// decodeBridgeManifest 兼容 BGI 清单字段的大小写和 savedFiles 写法。
func decodeBridgeManifest(raw []byte) (bridgeScriptManifest, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return bridgeScriptManifest{}, err
	}
	if values == nil {
		return bridgeScriptManifest{}, errors.New("manifest must be a JSON object")
	}
	var manifest bridgeScriptManifest
	for key, value := range values {
		switch {
		case strings.EqualFold(key, "name"):
			if err := json.Unmarshal(value, &manifest.Name); err != nil {
				return bridgeScriptManifest{}, err
			}
		case strings.EqualFold(key, "version"):
			if err := json.Unmarshal(value, &manifest.Version); err != nil {
				return bridgeScriptManifest{}, err
			}
		case strings.EqualFold(key, "saved_files") || strings.EqualFold(key, "savedFiles"):
			if err := json.Unmarshal(value, &manifest.SavedFiles); err != nil {
				return bridgeScriptManifest{}, err
			}
		}
	}
	manifest.Name = strings.TrimSpace(manifest.Name)
	manifest.Version = strings.TrimSpace(manifest.Version)
	if len(manifest.Name) > 256 || len(manifest.Version) > 128 {
		return bridgeScriptManifest{}, errors.New("manifest metadata is too long")
	}
	return manifest, nil
}

// validateSavedFilePatterns 校验 BGI saved_files 的 filepath.Glob 规则。
// 路径只能位于脚本目录内，禁止盘符、遍历、控制字符和非法 Glob。
func validateSavedFilePatterns(patterns []string) ([]string, error) {
	if len(patterns) > maxFolderFiles {
		return nil, errors.New("too many saved_files patterns")
	}
	result := make([]string, 0, len(patterns))
	seen := make(map[string]struct{}, len(patterns))
	for _, raw := range patterns {
		pattern := strings.TrimSpace(raw)
		if pattern == "" || strings.IndexByte(pattern, 0) >= 0 || strings.ContainsAny(pattern, "\r\n\t") {
			return nil, errors.New("empty or unsafe saved_files pattern")
		}
		pattern = strings.ReplaceAll(pattern, "\\", "/")
		if strings.HasPrefix(pattern, "/") || bridgeWindowsDrivePrefix(pattern) || filepath.VolumeName(pattern) != "" {
			return nil, errors.New("saved_files pattern must be relative")
		}
		for _, part := range strings.Split(pattern, "/") {
			if part == ".." || strings.Contains(part, ":") {
				return nil, errors.New("saved_files pattern contains traversal")
			}
			for _, r := range part {
				if unicode.IsControl(r) {
					return nil, errors.New("saved_files pattern contains control characters")
				}
			}
		}
		cleaned := pathpkg.Clean(pattern)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return nil, errors.New("saved_files pattern is unsafe")
		}
		// filepath.Glob 在这里仅用于提前验证括号等 Glob 语法。
		if _, err := filepath.Glob(filepath.FromSlash(cleaned)); err != nil {
			return nil, err
		}
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		result = append(result, cleaned)
	}
	return result, nil
}

// preserveSavedFiles 按 BGI 的 Glob 语义把本地用户文件复制到 staging。
// 复制发生在旧目录上，任何错误都会让 staging 直接废弃，旧目录不会被修改。
func preserveSavedFiles(target, staging string, patterns []string) (int, error) {
	preserved := make(map[string]struct{})
	for _, pattern := range patterns {
		matches, err := filepath.Glob(filepath.Join(target, filepath.FromSlash(pattern)))
		if err != nil {
			return 0, err
		}
		for _, match := range matches {
			relPath, err := filepath.Rel(target, match)
			if err != nil || relPath == "." || !isWithinPath(target, match) {
				return 0, errors.New("saved_files match escapes script directory")
			}
			if err := ensureNoSymlinkPath(target, match); err != nil {
				return 0, err
			}
			key := filepath.Clean(relPath)
			if _, exists := preserved[key]; exists {
				continue
			}
			destination := filepath.Join(staging, relPath)
			if !isWithinPath(staging, destination) {
				return 0, errors.New("saved_files destination escapes staging")
			}
			if err := copyRepositoryPath(match, destination); err != nil {
				return 0, err
			}
			preserved[key] = struct{}{}
		}
	}
	return len(preserved), nil
}

// ensureNoSymlinkPath 检查从 root 到 target 的每一级目录和目标本身。
// 这样可以阻止 Glob 命中符号链接或 Junction 后把用户数据带出脚本目录。
func ensureNoSymlinkPath(root, target string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	if !isWithinPath(root, target) {
		return errors.New("path escapes root")
	}
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return err
	}
	current := root
	if info, statErr := os.Lstat(current); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("root is a symbolic link")
		}
		// 根目录也要检查 Junction，不能只检查子路径组件。
		statInfo, statErr := os.Stat(current)
		if statErr != nil {
			return statErr
		}
		if !os.SameFile(info, statInfo) {
			return errors.New("root is a junction")
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if relative == "." {
		return nil
	}
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return nil
			}
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("path contains a symbolic link")
		}
		// Windows Junction 可能不会暴露为 ModeSymlink，比较 Lstat 和
		// Stat 的文件身份，避免重解析点把保留文件带到目录外。
		statInfo, statErr := os.Stat(current)
		if statErr != nil {
			return statErr
		}
		if !os.SameFile(info, statInfo) {
			return errors.New("path contains a junction")
		}
	}
	return nil
}

// copyRepositoryPath 递归复制普通文件和目录，并拒绝符号链接及特殊文件。
func copyRepositoryPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("refusing to copy symbolic link")
	}
	if info.IsDir() {
		if existing, statErr := os.Lstat(destination); statErr == nil {
			if existing.Mode()&os.ModeSymlink != 0 {
				return errors.New("destination is a symbolic link")
			}
			if !existing.IsDir() {
				if err := os.Remove(destination); err != nil {
					return err
				}
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		if err := os.MkdirAll(destination, 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyRepositoryPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return errors.New("saved_files contains a special file")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	if existing, statErr := os.Lstat(destination); statErr == nil {
		if existing.Mode()&os.ModeSymlink != 0 {
			return errors.New("destination is a symbolic link")
		}
		if existing.IsDir() {
			if err := os.RemoveAll(destination); err != nil {
				return err
			}
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

// commitDownloadedDirectory 用目录改名完成一次提交，并在改名失败时恢复旧目录。
func (s *Service) commitDownloadedDirectory(category, relative, betterGIAddress, staging, target string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.commitDownloadedDirectoryLocked(category, relative, betterGIAddress, staging, target)
}

// commitDownloadedDirectoryLocked 是已持有写锁时使用的目录提交实现。
func (s *Service) commitDownloadedDirectoryLocked(category, relative, betterGIAddress, staging, target string) error {
	validated, err := ResolveTargetPath(category, relative, betterGIAddress)
	if err != nil || filepath.Clean(validated) != filepath.Clean(target) {
		return errors.New("target path changed")
	}
	parent := filepath.Dir(target)
	if filepath.Clean(filepath.Dir(staging)) != filepath.Clean(parent) {
		return errors.New("staging directory is outside target parent")
	}
	if err := ensureNoSymlinkPath(parent, staging); err != nil {
		return err
	}
	// 提交前再次检查正式目录本身，阻止并发创建的符号链接或 Junction 被替换。
	if err := ensureNoSymlinkPath(parent, target); err != nil {
		return err
	}
	if info, statErr := os.Lstat(target); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("target is a symbolic link")
	} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	oldPath := ""
	oldMoved := false
	if _, statErr := os.Lstat(target); statErr == nil {
		oldPath, err = os.MkdirTemp(parent, ".abgi-repository-old-*")
		if err != nil {
			return err
		}
		_ = os.Remove(oldPath)
		if err := os.Rename(target, oldPath); err != nil {
			return err
		}
		oldMoved = true
	}
	if err := os.Rename(staging, target); err != nil {
		if oldMoved {
			_ = os.Rename(oldPath, target)
		}
		return err
	}
	if oldMoved {
		// 新目录已经提交；旧目录只作为清理残留，清理失败不回滚已完成的提交。
		_ = os.RemoveAll(oldPath)
	}
	return nil
}

func (s *Service) handleUpload(c *gin.Context) {
	if c.Request.Body == nil {
		writeBridgeError(c, http.StatusBadRequest, "缺少上传表单")
		return
	}
	batchLimit := s.options.MaxUploadSize * batchUploadFactor
	requestLimit := batchLimit + (2 << 20)
	if c.Request.ContentLength > requestLimit {
		writeBridgeError(c, http.StatusRequestEntityTooLarge, "上传文件超过大小限制")
		return
	}
	// ParseMultipartForm's memory argument is not a hard request limit.  Wrap
	// the body so chunked requests cannot bypass the bridge's upload limit.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, requestLimit)
	if err := c.Request.ParseMultipartForm(8 << 20); err != nil {
		writeBridgeError(c, http.StatusBadRequest, "上传表单解析失败")
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	category, err := normalizeCategory(c.PostForm("category"))
	if err != nil {
		writeBridgeError(c, http.StatusBadRequest, "仓库分类无效")
		return
	}
	if c.Request.MultipartForm == nil {
		writeBridgeError(c, http.StatusBadRequest, "缺少上传文件")
		return
	}
	headers := c.Request.MultipartForm.File["file"]
	if len(headers) == 0 {
		writeBridgeError(c, http.StatusBadRequest, "缺少上传文件")
		return
	}
	if len(headers) > 500 {
		writeBridgeError(c, http.StatusRequestEntityTooLarge, "上传文件数量超过限制")
		return
	}
	paths := c.Request.MultipartForm.Value["path"]
	relatives := make([]string, 0, len(headers))
	var declaredTotal int64
	for index, header := range headers {
		if header.Size > s.options.MaxUploadSize {
			writeBridgeError(c, http.StatusRequestEntityTooLarge, "文件超过大小限制")
			return
		}
		declaredTotal += header.Size
		if declaredTotal > batchLimit {
			writeBridgeError(c, http.StatusRequestEntityTooLarge, "批量上传超过大小限制")
			return
		}
		relative := ""
		if index < len(paths) {
			relative = strings.TrimSpace(paths[index])
		}
		if relative == "" {
			relative = filepath.Base(filepath.FromSlash(strings.ReplaceAll(header.Filename, "\\", "/")))
		}
		_, relative, err = normalizeRepositoryFile(category, relative)
		if err != nil {
			writeBridgeError(c, http.StatusBadRequest, "仓库文件路径无效")
			return
		}
		relatives = append(relatives, relative)
	}
	code := strings.TrimSpace(c.GetHeader("X-Repository-Code"))
	if code == "" {
		code = strings.TrimSpace(c.PostForm("code"))
	}
	if code == "" {
		// 上传授权码支持限时和永久两种类型，空值时统一提示用户重新填写。
		writeBridgeError(c, http.StatusForbidden, "需要限时或永久授权码")
		return
	}
	pipeReader, pipeWriter := io.Pipe()
	// If endpoint validation or the HTTP client fails before consuming the
	// request, unblock the multipart producer and avoid a goroutine leak.
	defer pipeReader.Close()
	multipartWriter := multipart.NewWriter(pipeWriter)
	contentType := multipartWriter.FormDataContentType()
	go func() {
		defer pipeWriter.Close()
		if err := multipartWriter.WriteField("category", category); err != nil {
			_ = pipeWriter.CloseWithError(err)
			return
		}
		// Keep the form fallback in addition to the header.  Older clients send
		// the one-time code as a field, while the current UI uses the header.
		if err := multipartWriter.WriteField("code", code); err != nil {
			_ = pipeWriter.CloseWithError(err)
			return
		}
		var totalWritten int64
		for index, header := range headers {
			if err := multipartWriter.WriteField("path", relatives[index]); err != nil {
				_ = pipeWriter.CloseWithError(err)
				return
			}
			file, err := header.Open()
			if err != nil {
				_ = pipeWriter.CloseWithError(err)
				return
			}
			part, err := multipartWriter.CreateFormFile("file", filepath.Base(filepath.FromSlash(relatives[index])))
			if err != nil {
				_ = file.Close()
				_ = pipeWriter.CloseWithError(err)
				return
			}
			written, copyErr := io.Copy(part, io.LimitReader(file, s.options.MaxUploadSize+1))
			_ = file.Close()
			if copyErr != nil {
				_ = pipeWriter.CloseWithError(copyErr)
				return
			}
			if written > s.options.MaxUploadSize {
				_ = pipeWriter.CloseWithError(errors.New("upload exceeds bridge limit"))
				return
			}
			totalWritten += written
			if totalWritten > batchLimit {
				_ = pipeWriter.CloseWithError(errors.New("batch upload exceeds bridge limit"))
				return
			}
		}
		if err := multipartWriter.Close(); err != nil {
			_ = pipeWriter.CloseWithError(err)
		}
	}()

	remoteResponse, remoteErr := s.postRaw(c, "upload", pipeReader, contentType, map[string]string{
		"X-Repository-Code": code,
	})
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	if len(headers) == 1 {
		var decoded uploadResponse
		if err := decodeJSONResponse(remoteResponse, &decoded); err != nil {
			writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
			return
		}
		// Return only fields owned by the bridge. In particular, do not copy an
		// upstream error or URL from an arbitrary JSON response.
		decoded.Category = category
		decoded.Path = filepath.ToSlash(filepath.Join(category, relatives[0]))
		decoded.Name = filepath.Base(filepath.FromSlash(relatives[0]))
		c.JSON(http.StatusCreated, decoded)
		return
	}
	var upstream batchUploadResponse
	if err := decodeJSONResponse(remoteResponse, &upstream); err != nil {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
		return
	}
	if len(upstream.Files) != len(headers) {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的文件数量无效")
		return
	}
	decoded := batchUploadResponse{Category: category, Count: len(headers), Files: make([]uploadResponse, len(headers))}
	for index := range headers {
		var size int64
		if index < len(upstream.Files) {
			size = upstream.Files[index].Size
		}
		decoded.Files[index] = uploadResponse{
			Category: category,
			Path:     filepath.ToSlash(filepath.Join(category, relatives[index])),
			Name:     filepath.Base(filepath.FromSlash(relatives[index])),
			Size:     size,
		}
		decoded.Size += size
	}
	c.JSON(http.StatusCreated, decoded)
}

func (s *Service) handleAdminLogin(c *gin.Context) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		writeBridgeError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	remoteResponse, remoteErr := s.postJSON(c, "admin/login", input, nil)
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	var decoded loginResponse
	if err := decodeJSONResponse(remoteResponse, &decoded); err != nil || decoded.Token == "" {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的登录结果无效")
		return
	}
	c.JSON(http.StatusOK, decoded)
}

func (s *Service) handleCreateCode(c *gin.Context) {
	token, ok := adminToken(c)
	if !ok {
		writeBridgeError(c, http.StatusUnauthorized, "需要管理员授权")
		return
	}
	var input struct {
		TTLMinutes int `json:"ttlMinutes"`
		// Permanent 为 true 时明确创建没有过期时间的授权码。
		Permanent bool `json:"permanent"`
		// 空备注兼容旧版仓库。
		Note string `json:"note,omitempty"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&input); err != nil {
			writeBridgeError(c, http.StatusBadRequest, "请求参数格式错误")
			return
		}
	}
	if !input.Permanent && (input.TTLMinutes < 0 || input.TTLMinutes > 7*24*60) {
		writeBridgeError(c, http.StatusBadRequest, "授权码有效期无效")
		return
	}
	remoteResponse, remoteErr := s.postJSON(c, "admin/codes", input, map[string]string{"X-Repository-Admin-Token": token})
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	var decoded codeResponse
	if err := decodeJSONResponse(remoteResponse, &decoded); err != nil {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
		return
	}
	c.JSON(http.StatusCreated, decoded)
}

func (s *Service) handleListCodes(c *gin.Context) {
	s.proxyAdminJSON(c, "admin/codes", http.MethodGet)
}

// handleDeleteCode 转发管理员撤销授权码请求，并保持无响应体的 204 语义。
func (s *Service) handleDeleteCode(c *gin.Context) {
	token, ok := adminToken(c)
	if !ok {
		writeBridgeError(c, http.StatusUnauthorized, "需要管理员授权")
		return
	}
	id := sanitizeOpaqueID(c.Param("id"))
	if id == "" {
		writeBridgeError(c, http.StatusBadRequest, "授权码编号无效")
		return
	}
	endpoint := pathpkg.Join("admin", "codes", id)
	remoteResponse, remoteErr := s.requestRemote(c, http.MethodDelete, endpoint, nil, map[string]string{
		"X-Repository-Admin-Token": token,
	})
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	if remoteResponse != nil && remoteResponse.Body != nil {
		_, _ = io.Copy(io.Discard, remoteResponse.Body)
		_ = remoteResponse.Body.Close()
	}
	c.Status(http.StatusNoContent)
}

func (s *Service) handleAdminDeleteFile(c *gin.Context) {
	token, ok := adminToken(c)
	if !ok {
		writeBridgeError(c, http.StatusUnauthorized, "需要管理员授权")
		return
	}
	category, relative, err := normalizeRepositoryFile(c.Param("category"), strings.TrimPrefix(c.Param("path"), "/"))
	if err != nil {
		writeBridgeError(c, http.StatusBadRequest, "仓库文件路径无效")
		return
	}
	endpoint := pathpkg.Join("admin", "files", category, relative)
	remoteResponse, remoteErr := s.requestRemote(c, http.MethodDelete, endpoint, nil, map[string]string{
		"X-Repository-Admin-Token": token,
	})
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	if remoteResponse != nil && remoteResponse.Body != nil {
		_, _ = io.Copy(io.Discard, remoteResponse.Body)
		_ = remoteResponse.Body.Close()
	}
	// 远端同时支持文件和二级目录删除，中转层继续保持 204 语义以兼容旧版前端。
	c.Status(http.StatusNoContent)
}

func (s *Service) proxyAdminJSON(c *gin.Context, endpoint, method string) {
	token, ok := adminToken(c)
	if !ok {
		writeBridgeError(c, http.StatusUnauthorized, "需要管理员授权")
		return
	}
	// 文件管理使用独立 JSON 协议，保留请求字段和上游成功状态码。
	headers := map[string]string{"X-Repository-Admin-Token": token}
	if method == http.MethodPost {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONResponseSize))
		if err != nil || !json.Valid(body) {
			writeBridgeError(c, http.StatusBadRequest, "请求参数格式错误")
			return
		}
		resp, remoteErr := s.postRaw(c, endpoint, bytes.NewReader(body), "application/json", headers)
		if remoteErr != nil {
			writeBridgeError(c, remoteErr.status, remoteErr.message)
			return
		}
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			c.Status(resp.StatusCode)
			return
		}
		var result json.RawMessage
		if decodeJSONResponse(resp, &result) != nil {
			writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
			return
		}
		c.JSON(resp.StatusCode, result)
		return
	}
	remoteResponse, remoteErr := s.requestRemote(c, method, endpoint, nil, headers)
	if remoteErr != nil {
		writeBridgeError(c, remoteErr.status, remoteErr.message)
		return
	}
	var payload codesResponse
	if err := decodeJSONResponse(remoteResponse, &payload); err != nil {
		writeBridgeError(c, http.StatusBadGateway, "仓库服务返回的数据无效")
		return
	}
	if payload.Codes == nil {
		payload.Codes = []codeResponse{}
	}
	for index := range payload.Codes {
		payload.Codes[index].ID = sanitizeOpaqueID(payload.Codes[index].ID)
	}
	c.JSON(http.StatusOK, payload)
}

// remoteError is intentionally separate from error strings returned by the
// upstream.  Its public message never contains the configured remote URL.
type remoteError struct {
	status  int
	message string
}

func (s *Service) getJSON(c *gin.Context, endpoint string, headers map[string]string) (*http.Response, *remoteError) {
	return s.requestRemote(c, http.MethodGet, endpoint, nil, headers)
}

func (s *Service) postJSON(c *gin.Context, endpoint string, payload any, headers map[string]string) (*http.Response, *remoteError) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, &remoteError{status: http.StatusInternalServerError, message: "请求参数编码失败"}
	}
	if headers == nil {
		headers = map[string]string{}
	}
	headers = cloneHeaders(headers)
	headers["Content-Type"] = "application/json"
	return s.requestRemote(c, http.MethodPost, endpoint, bytes.NewReader(body), headers)
}

func (s *Service) postRaw(c *gin.Context, endpoint string, body io.Reader, contentType string, headers map[string]string) (*http.Response, *remoteError) {
	if headers == nil {
		headers = map[string]string{}
	}
	headers = cloneHeaders(headers)
	headers["Content-Type"] = contentType
	return s.requestRemote(c, http.MethodPost, endpoint, body, headers)
}

func (s *Service) requestRemote(c *gin.Context, method, endpoint string, body io.Reader, headers map[string]string) (*http.Response, *remoteError) {
	base, err := s.remoteBaseURL()
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务地址未配置"}
	}
	remoteURL, err := buildRemoteEndpoint(base, endpoint)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务地址无效"}
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), method, remoteURL, body)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "无法连接仓库服务"}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "ABGI-Repository-Bridge/1")
	for key, value := range headers {
		if strings.EqualFold(key, "Host") || strings.EqualFold(key, "Authorization") {
			continue
		}
		request.Header.Set(key, value)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务暂时不可用"}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		status, message := mapRemoteStatus(response.StatusCode)
		response.Body.Close()
		return nil, &remoteError{status: status, message: message}
	}
	return response, nil
}

func (s *Service) requestRemoteFile(c *gin.Context, category, relative string) (*http.Response, *remoteError) {
	base, err := s.remoteBaseURL()
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务地址未配置"}
	}
	endpoint := pathpkg.Join("files", category, relative)
	remoteURL, err := buildRemoteEndpoint(base, endpoint)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务地址无效"}
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, remoteURL, nil)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "无法连接仓库服务"}
	}
	request.Header.Set("Accept", "application/octet-stream")
	request.Header.Set("User-Agent", "ABGI-Repository-Bridge/1")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, &remoteError{status: http.StatusBadGateway, message: "仓库服务暂时不可用"}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		status, message := mapRemoteStatus(response.StatusCode)
		response.Body.Close()
		return nil, &remoteError{status: status, message: message}
	}
	if response.ContentLength > s.options.MaxDownloadSize {
		response.Body.Close()
		return nil, &remoteError{status: http.StatusRequestEntityTooLarge, message: "文件超过下载大小限制"}
	}
	return response, nil
}

func decodeJSONResponse(response *http.Response, target any) error {
	if response == nil || response.Body == nil {
		return errors.New("empty response")
	}
	defer response.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxJSONResponseSize))
	return decoder.Decode(target)
}

func mapRemoteStatus(status int) (int, string) {
	switch status {
	case http.StatusBadRequest:
		return http.StatusBadRequest, "仓库请求参数无效"
	case http.StatusUnauthorized:
		return http.StatusUnauthorized, "管理员授权无效或已过期"
	case http.StatusForbidden:
		// 仓库服务的 403 主要表示上传授权码无效、过期或已经消费。
		return http.StatusForbidden, "授权码无效、已过期或已经使用，请重新生成限时或永久授权码"
	case http.StatusNotFound:
		return http.StatusNotFound, "仓库文件不存在"
	case http.StatusRequestEntityTooLarge:
		return http.StatusRequestEntityTooLarge, "文件超过大小限制"
	default:
		return http.StatusBadGateway, "仓库服务暂时不可用"
	}
}

func writeBridgeError(c *gin.Context, status int, message string) {
	if status < 400 || status > 599 {
		status = http.StatusBadGateway
	}
	if strings.TrimSpace(message) == "" {
		message = "仓库服务暂时不可用"
	}
	c.JSON(status, gin.H{"status": "error", "error": message, "code": status})
}

func normalizeCategory(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case CategoryJS, CategoryPathing, CategoryCombat, CategoryConfig:
		return value, nil
	default:
		return "", errors.New("unsupported repository category")
	}
}

func normalizeRepositoryFile(category, relative string) (string, string, error) {
	category, err := normalizeCategory(category)
	if err != nil {
		return "", "", err
	}
	relative, err = normalizeRepositoryPath(relative)
	if err != nil {
		return "", "", err
	}
	return category, relative, nil
}

func normalizeRepositoryPath(value string) (string, error) {
	if value == "" || strings.TrimSpace(value) == "" {
		return "", errors.New("repository file path is empty")
	}
	if strings.IndexByte(value, 0) >= 0 || strings.ContainsAny(value, "\r\n\t") {
		return "", errors.New("repository file path contains control characters")
	}
	portable := strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	if portable == "" || strings.HasPrefix(portable, "/") || bridgeWindowsDrivePrefix(portable) || filepath.VolumeName(portable) != "" {
		return "", errors.New("repository file path must be relative")
	}
	parts := strings.Split(portable, "/")
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." || strings.Contains(part, ":") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", errors.New("repository file path is unsafe")
		}
		for _, r := range part {
			if unicode.IsControl(r) {
				return "", errors.New("repository file path contains control characters")
			}
		}
	}
	cleaned := pathpkg.Clean(portable)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("repository file path is unsafe")
	}
	return cleaned, nil
}

func bridgeWindowsDrivePrefix(value string) bool {
	return len(value) >= 2 && ((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) && value[1] == ':'
}

func cloneHeaders(headers map[string]string) map[string]string {
	result := make(map[string]string, len(headers)+1)
	for key, value := range headers {
		result[key] = value
	}
	return result
}

func (s *Service) remoteBaseURL() (string, error) {
	raw := strings.TrimSpace(s.options.RemoteURL)
	if raw == "" {
		for _, key := range []string{"ABGI_REPOSITORY_URL", "ABGI_REPOSITORY_ENDPOINT", "ABGI_REPOSITORY_BASE_URL", "ABGI_REPO_URL"} {
			if value := strings.TrimSpace(os.Getenv(key)); value != "" {
				raw = value
				break
			}
		}
	}
	if raw == "" {
		raw = readRepositoryURLFromMainJSON()
	}
	if raw == "" {
		// RepoUrl is retained for compatibility with existing ABGI configs.  A
		// .git URL is a source repository rather than the HTTP service and is
		// deliberately ignored.
		candidate := readMainJSONValue("RepoUrl", "repoUrl")
		if strings.HasPrefix(strings.ToLower(candidate), "http://") || strings.HasPrefix(strings.ToLower(candidate), "https://") {
			if !strings.HasSuffix(strings.ToLower(strings.TrimRight(candidate, "/")), ".git") {
				raw = candidate
			}
		}
	}
	if raw == "" {
		raw = defaultRepositoryURL
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid repository URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("unsupported repository URL scheme")
	}
	if strings.ContainsAny(parsed.Host, "\r\n\t") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("invalid repository URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func readRepositoryURLFromMainJSON() string {
	paths := []string{"main.json"}
	if executable, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(executable), "main.json"))
	}
	for _, candidate := range paths {
		raw, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			continue
		}
		for _, key := range []string{"ABGIRepositoryURL", "AbgiRepositoryURL", "abgiRepositoryUrl", "repositoryUrl", "RepositoryURL"} {
			if value, ok := values[key]; ok {
				var text string
				if json.Unmarshal(value, &text) == nil && strings.TrimSpace(text) != "" {
					return strings.TrimSpace(text)
				}
			}
		}
		// Also accept a small nested section so deployments can keep bridge
		// settings together without requiring a new client build.
		for _, sectionKey := range []string{"ABGIRepository", "AbgiRepos", "abgiRepos", "Repository"} {
			section, ok := values[sectionKey]
			if !ok {
				continue
			}
			var nested map[string]json.RawMessage
			if json.Unmarshal(section, &nested) != nil {
				continue
			}
			for _, key := range []string{"URL", "url", "endpoint", "Endpoint", "baseURL", "BaseURL"} {
				value, ok := nested[key]
				if !ok {
					continue
				}
				var text string
				if json.Unmarshal(value, &text) == nil && strings.TrimSpace(text) != "" {
					return strings.TrimSpace(text)
				}
			}
		}
	}
	return ""
}

func buildRemoteEndpoint(base, endpoint string) (string, error) {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid repository URL")
	}
	root := strings.TrimRight(parsed.Path, "/")
	if !strings.HasSuffix(root, "/api/repository") {
		root = pathpkg.Join(root, "api/repository")
	}
	joined := pathpkg.Join(root, endpoint)
	parsed.Path = joined
	// 远端文件名可能包含空格、中文、问号、井号或百分号；逐段编码，
	// 避免这些字符被 URL 解析成查询参数、片段或错误的转义序列。
	parsed.RawPath = escapeRemotePath(joined)
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

// escapeRemotePath 只编码路径段，保留斜杠作为目录分隔符。
func escapeRemotePath(value string) string {
	parts := strings.Split(value, "/")
	for index, part := range parts {
		parts[index] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (s *Service) betterGIAddress() string {
	if value := strings.TrimSpace(s.options.BetterGIAddress); value != "" {
		return value
	}
	for _, key := range []string{"ABGI_BETTERGI_ADDRESS", "BETTERGI_ADDRESS"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return readMainJSONValue("BetterGIAddress", "betterGIAddress")
}

// readMainJSONValue intentionally reads the file instead of importing the
// global ABGI config package.  The latter performs a Windows registry lookup
// during init and may terminate a lightweight bridge test process when ABGI
// has never been installed.  Running ABGI still gets the same value from its
// normal main.json next to the executable.
func readMainJSONValue(keys ...string) string {
	paths := []string{"main.json"}
	if executable, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(executable), "main.json"))
	}
	for _, candidate := range paths {
		raw, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil {
			continue
		}
		for _, key := range keys {
			value, ok := values[key]
			if !ok {
				continue
			}
			var text string
			if json.Unmarshal(value, &text) == nil && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}

func (s *Service) stageDownloadedFile(response *http.Response, target string) (string, int64, *remoteError) {
	if response == nil || response.Body == nil {
		return "", 0, &remoteError{status: http.StatusBadGateway, message: "仓库服务返回空文件"}
	}
	if response.ContentLength > s.options.MaxDownloadSize {
		return "", 0, &remoteError{status: http.StatusRequestEntityTooLarge, message: "文件超过下载大小限制"}
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", 0, &remoteError{status: http.StatusInternalServerError, message: "无法创建 BetterGI 文件目录"}
	}
	temporary, err := os.CreateTemp(parent, ".abgi-repository-download-*")
	if err != nil {
		return "", 0, &remoteError{status: http.StatusInternalServerError, message: "无法创建下载临时文件"}
	}
	temporaryName := temporary.Name()
	cleanup := func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryName)
	}
	limited := io.LimitReader(response.Body, s.options.MaxDownloadSize+1)
	size, copyErr := io.Copy(temporary, limited)
	if copyErr != nil || size > s.options.MaxDownloadSize {
		cleanup()
		if size > s.options.MaxDownloadSize {
			return "", 0, &remoteError{status: http.StatusRequestEntityTooLarge, message: "文件超过下载大小限制"}
		}
		return "", 0, &remoteError{status: http.StatusBadGateway, message: "下载仓库文件失败"}
	}
	if err := temporary.Sync(); err != nil {
		cleanup()
		return "", 0, &remoteError{status: http.StatusInternalServerError, message: "保存下载文件失败"}
	}
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryName)
		return "", 0, &remoteError{status: http.StatusInternalServerError, message: "保存下载文件失败"}
	}
	return temporaryName, size, nil
}

func (s *Service) commitDownloadedFile(category, relative, betterGIAddress, temporary, target string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	validated, err := ResolveTargetPath(category, relative, betterGIAddress)
	if err != nil || filepath.Clean(validated) != filepath.Clean(target) {
		return errors.New("target path changed")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if info, statErr := os.Lstat(target); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("target is a symbolic link")
	}
	return replaceLocalFile(temporary, target)
}

func replaceLocalFile(source, destination string) error {
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	info, statErr := os.Lstat(destination)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return os.Rename(source, destination)
		}
		return statErr
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("refusing to replace symbolic link")
	}
	if err := os.Remove(destination); err != nil {
		return err
	}
	return os.Rename(source, destination)
}

func localUserRelativePath(category, relative string) string {
	directory := map[string]string{
		CategoryJS:      "JsScript",
		CategoryPathing: "AutoPathing",
		CategoryCombat:  "AutoFight",
		CategoryConfig:  "ScriptGroup",
	}[category]
	return filepath.ToSlash(filepath.Join("User", directory, relative))
}

func normalizeSubscriber(c *gin.Context, explicit string) string {
	if value := strings.TrimSpace(explicit); value != "" {
		return truncateSubscriber(value)
	}
	if value := strings.TrimSpace(c.GetString("authUserKey")); value != "" {
		return truncateSubscriber(value)
	}
	if value := strings.TrimSpace(c.GetHeader("X-Repository-Subscriber")); value != "" {
		return truncateSubscriber(value)
	}
	return "anonymous"
}

func truncateSubscriber(value string) string {
	if len(value) <= 120 {
		return value
	}
	return value[:120]
}

func sanitizeOpaqueID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 {
		return ""
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return ""
	}
	return value
}

func adminToken(c *gin.Context) (string, bool) {
	token := strings.TrimSpace(c.GetHeader("X-Repository-Admin-Token"))
	if token == "" {
		authorization := strings.TrimSpace(c.GetHeader("Authorization"))
		const bearerPrefix = "Bearer "
		if len(authorization) > len(bearerPrefix) && strings.EqualFold(authorization[:len(bearerPrefix)], bearerPrefix) {
			token = strings.TrimSpace(authorization[len(bearerPrefix):])
		}
	}
	return token, token != ""
}

func safeContentType(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	if mediaType, _, err := mime.ParseMediaType(value); err == nil && mediaType != "" {
		return value
	}
	return ""
}
