package CDCollectionManagement

import (
	"auto-bgi/bgipath"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"auto-bgi/config"
)

const (
	collectionBlacklistMaxFileSize    int64 = 1 << 20
	collectionBlacklistMaxItems             = 5000
	collectionBlacklistMaxItemLength        = 200
	collectionBlacklistMaxNameLength        = 120
	collectionBlacklistRequestLimit   int64 = 64 << 10
	collectionBlacklistMissingVersion       = "missing"
)

var collectionBlacklistMutex sync.RWMutex

// CollectionBlacklistData 是单个采集账户的黑名单数据。
type CollectionBlacklistData struct {
	Name     string   `json:"name"`
	Accounts []string `json:"accounts"`
	Items    []string `json:"items"`
	Version  string   `json:"version"`
}

type collectionBlacklistError struct {
	Status  int
	Code    string
	Message string
	Err     error
}

func (err *collectionBlacklistError) Error() string {
	if err.Err == nil {
		return err.Message
	}
	return fmt.Sprintf("%s: %v", err.Message, err.Err)
}

func (err *collectionBlacklistError) Unwrap() error {
	return err.Err
}

func newCollectionBlacklistError(status int, code, message string, err error) error {
	return &collectionBlacklistError{Status: status, Code: code, Message: message, Err: err}
}

func collectionBlacklistHTTPError(err error) (int, string, string) {
	var blacklistErr *collectionBlacklistError
	if errors.As(err, &blacklistErr) {
		return blacklistErr.Status, blacklistErr.Code, blacklistErr.Message
	}
	return http.StatusInternalServerError, "blacklist_storage_error", "黑名单处理失败"
}

// ReadCollectionBlacklist 读取指定账户的采集脚本黑名单。
func ReadCollectionBlacklist(name string) (CollectionBlacklistData, error) {
	collectionBlacklistMutex.RLock()
	defer collectionBlacklistMutex.RUnlock()

	root, err := openCollectionBlacklistRoot()
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	defer root.Close()
	accounts, err := listCollectionBlacklistAccounts(root)
	if err != nil {
		return CollectionBlacklistData{}, err
	}

	accountName := name
	if accountName == "" {
		if len(accounts) == 0 {
			return CollectionBlacklistData{
				Accounts: accounts,
				Items:    []string{},
				Version:  collectionBlacklistMissingVersion,
			}, nil
		}
		accountName = accounts[0]
	} else {
		accountName, err = normalizeCollectionBlacklistAccount(accountName)
		if err != nil {
			return CollectionBlacklistData{}, err
		}
	}

	items, version, err := readCollectionBlacklistItems(root, accountName)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	return CollectionBlacklistData{Name: accountName, Accounts: accounts, Items: items, Version: version}, nil
}

// AddCollectionBlacklistItem 向指定账户新增一个黑名单条目。
func AddCollectionBlacklistItem(name, item, expectedVersion string) (CollectionBlacklistData, error) {
	accountName, normalizedItem, err := normalizeCollectionBlacklistInput(name, item)
	if err != nil {
		return CollectionBlacklistData{}, err
	}

	collectionBlacklistMutex.Lock()
	defer collectionBlacklistMutex.Unlock()

	root, err := openCollectionBlacklistRoot()
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	defer root.Close()
	items, currentVersion, err := readCollectionBlacklistItems(root, accountName)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	if err = validateCollectionBlacklistVersion(expectedVersion, currentVersion); err != nil {
		return CollectionBlacklistData{}, err
	}
	if collectionBlacklistContains(items, normalizedItem) {
		return CollectionBlacklistData{}, newCollectionBlacklistError(http.StatusConflict, "blacklist_item_exists", "该黑名单条目已存在", nil)
	}
	if len(items) >= collectionBlacklistMaxItems {
		return CollectionBlacklistData{}, newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_too_many_items", "黑名单条目数量已达上限", nil)
	}

	items = append(items, normalizedItem)
	newVersion, err := writeCollectionBlacklistItems(root, accountName, items, currentVersion)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	accounts, err := listCollectionBlacklistAccounts(root)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	return CollectionBlacklistData{Name: accountName, Accounts: accounts, Items: items, Version: newVersion}, nil
}

// UpdateCollectionBlacklistItem 将指定账户中的旧条目替换为新条目。
func UpdateCollectionBlacklistItem(name, oldItem, newItem, expectedVersion string) (CollectionBlacklistData, error) {
	accountName, normalizedOldItem, err := normalizeCollectionBlacklistInput(name, oldItem)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	normalizedNewItem, err := normalizeCollectionBlacklistItem(newItem)
	if err != nil {
		return CollectionBlacklistData{}, err
	}

	collectionBlacklistMutex.Lock()
	defer collectionBlacklistMutex.Unlock()

	root, err := openCollectionBlacklistRoot()
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	defer root.Close()
	items, currentVersion, err := readCollectionBlacklistItems(root, accountName)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	if err = validateCollectionBlacklistVersion(expectedVersion, currentVersion); err != nil {
		return CollectionBlacklistData{}, err
	}
	oldIndex := collectionBlacklistIndex(items, normalizedOldItem)
	if oldIndex < 0 {
		return CollectionBlacklistData{}, newCollectionBlacklistError(http.StatusNotFound, "blacklist_item_not_found", "未找到要修改的黑名单条目", nil)
	}
	if normalizedOldItem != normalizedNewItem && collectionBlacklistContains(items, normalizedNewItem) {
		return CollectionBlacklistData{}, newCollectionBlacklistError(http.StatusConflict, "blacklist_item_exists", "新的黑名单条目已存在", nil)
	}

	items[oldIndex] = normalizedNewItem
	newVersion, err := writeCollectionBlacklistItems(root, accountName, items, currentVersion)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	accounts, err := listCollectionBlacklistAccounts(root)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	return CollectionBlacklistData{Name: accountName, Accounts: accounts, Items: items, Version: newVersion}, nil
}

// DeleteCollectionBlacklistItem 从指定账户删除一个黑名单条目。
func DeleteCollectionBlacklistItem(name, item, expectedVersion string) (CollectionBlacklistData, error) {
	accountName, normalizedItem, err := normalizeCollectionBlacklistInput(name, item)
	if err != nil {
		return CollectionBlacklistData{}, err
	}

	collectionBlacklistMutex.Lock()
	defer collectionBlacklistMutex.Unlock()

	root, err := openCollectionBlacklistRoot()
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	defer root.Close()
	items, currentVersion, err := readCollectionBlacklistItems(root, accountName)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	if err = validateCollectionBlacklistVersion(expectedVersion, currentVersion); err != nil {
		return CollectionBlacklistData{}, err
	}
	itemIndex := collectionBlacklistIndex(items, normalizedItem)
	if itemIndex < 0 {
		return CollectionBlacklistData{}, newCollectionBlacklistError(http.StatusNotFound, "blacklist_item_not_found", "未找到要删除的黑名单条目", nil)
	}

	items = append(items[:itemIndex], items[itemIndex+1:]...)
	newVersion, err := writeCollectionBlacklistItems(root, accountName, items, currentVersion)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	accounts, err := listCollectionBlacklistAccounts(root)
	if err != nil {
		return CollectionBlacklistData{}, err
	}
	return CollectionBlacklistData{Name: accountName, Accounts: accounts, Items: items, Version: newVersion}, nil
}

func normalizeCollectionBlacklistInput(name, item string) (string, string, error) {
	accountName, err := normalizeCollectionBlacklistAccount(name)
	if err != nil {
		return "", "", err
	}
	normalizedItem, err := normalizeCollectionBlacklistItem(item)
	if err != nil {
		return "", "", err
	}
	return accountName, normalizedItem, nil
}

func normalizeCollectionBlacklistAccount(name string) (string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称不能为空", nil)
	}
	if trimmedName != name {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称首尾不能包含空白字符", nil)
	}
	if utf8.RuneCountInString(name) > collectionBlacklistMaxNameLength {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称过长", nil)
	}
	if strings.HasSuffix(strings.ToLower(name), ".json") {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称不能包含 .json 后缀", nil)
	}
	if strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称不能包含路径分隔符", nil)
	}
	if err := validateWindowsRelativePath(name + ".json"); err != nil {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称包含非法字符", err)
	}
	return name, nil
}

func normalizeCollectionBlacklistItem(item string) (string, error) {
	normalizedItem := strings.TrimSpace(item)
	if normalizedItem == "" {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_item", "黑名单条目不能为空", nil)
	}
	if utf8.RuneCountInString(normalizedItem) > collectionBlacklistMaxItemLength {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_item", "黑名单条目过长", nil)
	}
	for _, character := range normalizedItem {
		if unicode.IsControl(character) {
			return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_item", "黑名单条目不能包含控制字符", nil)
		}
	}
	return normalizedItem, nil
}

func openCollectionBlacklistRoot() (*os.Root, error) {
	betterGIAddress := strings.TrimSpace(config.Cfg.BetterGIAddress)
	if betterGIAddress == "" {
		return nil, newCollectionBlacklistError(http.StatusServiceUnavailable, "collection_script_unavailable", "未配置 BetterGI 路径", nil)
	}

	scriptPath := filepath.Join(bgipath.UserDirOrDefault(filepath.Clean(betterGIAddress)), "JsScript", "采集cd管理")
	scriptInfo, err := os.Stat(scriptPath)
	if err != nil {
		return nil, newCollectionBlacklistError(
			http.StatusServiceUnavailable,
			"collection_script_unavailable",
			"未找到采集cd管理脚本",
			fmt.Errorf("检查路径 %q 失败: %w", scriptPath, err),
		)
	}
	if !scriptInfo.IsDir() {
		return nil, newCollectionBlacklistError(
			http.StatusServiceUnavailable,
			"collection_script_unavailable",
			"采集cd管理脚本路径不是文件夹",
			fmt.Errorf("路径 %q 不是文件夹", scriptPath),
		)
	}
	scriptRoot, err := os.OpenRoot(scriptPath)
	if err != nil {
		return nil, newCollectionBlacklistError(
			http.StatusServiceUnavailable,
			"collection_script_unavailable",
			"无法访问采集cd管理脚本",
			fmt.Errorf("打开路径 %q 失败: %w", scriptPath, err),
		)
	}
	defer scriptRoot.Close()

	if err = scriptRoot.Mkdir("blacklists", 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "创建黑名单目录失败", err)
	}
	blacklistPath := filepath.Join(scriptPath, "blacklists")
	rootInfo, err := os.Stat(blacklistPath)
	if err != nil {
		return nil, newCollectionBlacklistError(
			http.StatusInternalServerError,
			"blacklist_storage_error",
			"无法访问黑名单目录",
			fmt.Errorf("检查路径 %q 失败: %w", blacklistPath, err),
		)
	}
	if !rootInfo.IsDir() {
		return nil, newCollectionBlacklistError(
			http.StatusInternalServerError,
			"blacklist_storage_error",
			"黑名单路径不是文件夹",
			fmt.Errorf("路径 %q 不是文件夹", blacklistPath),
		)
	}
	blacklistRoot, err := os.OpenRoot(blacklistPath)
	if err != nil {
		return nil, newCollectionBlacklistError(
			http.StatusInternalServerError,
			"blacklist_storage_error",
			"打开黑名单目录失败",
			fmt.Errorf("打开路径 %q 失败: %w", blacklistPath, err),
		)
	}
	return blacklistRoot, nil
}

func listCollectionBlacklistAccounts(root *os.Root) ([]string, error) {
	directory, err := root.Open(".")
	if err != nil {
		return nil, newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "读取黑名单账户失败", err)
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return nil, newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "读取黑名单账户失败", err)
	}

	accounts := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		location, locationErr := resolveCollectionBlacklistFile(root, entry.Name())
		if locationErr != nil || !location.exists {
			continue
		}
		location.close()
		accountName := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if _, nameErr := normalizeCollectionBlacklistAccount(accountName); nameErr != nil {
			continue
		}
		accounts = append(accounts, accountName)
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		return strings.ToLower(accounts[i]) < strings.ToLower(accounts[j])
	})
	return accounts, nil
}

func collectionBlacklistFileName(name string) (string, error) {
	fileName := name + ".json"
	if filepath.Base(fileName) != fileName || validateWindowsRelativePath(fileName) != nil {
		return "", newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称不合法", nil)
	}
	return fileName, nil
}

type collectionBlacklistFileLocation struct {
	root     *os.Root
	name     string
	exists   bool
	ownsRoot bool
}

func (location *collectionBlacklistFileLocation) close() {
	if location != nil && location.ownsRoot && location.root != nil {
		_ = location.root.Close()
	}
}

// resolveCollectionBlacklistFile 解析账户文件软链接，并把后续操作固定在实际目标目录内。
func resolveCollectionBlacklistFile(root *os.Root, fileName string) (*collectionBlacklistFileLocation, error) {
	if filepath.Base(fileName) != fileName || validateWindowsRelativePath(fileName) != nil {
		return nil, newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_name", "账户名称不合法", nil)
	}
	fileInfo, err := root.Lstat(fileName)
	if errors.Is(err, os.ErrNotExist) {
		return &collectionBlacklistFileLocation{root: root, name: fileName}, nil
	}
	if err != nil {
		return nil, newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "检查黑名单文件失败", err)
	}
	if fileInfo.Mode()&os.ModeSymlink == 0 {
		if !fileInfo.Mode().IsRegular() {
			return nil, newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件必须是普通 JSON 文件或有效软链接", nil)
		}
		return &collectionBlacklistFileLocation{root: root, name: fileName, exists: true}, nil
	}

	linkPath := filepath.Join(root.Name(), fileName)
	resolvedPath, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		return nil, newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单软链接目标不存在或无法访问", err)
	}
	resolvedPath = filepath.Clean(resolvedPath)
	targetInfo, err := os.Stat(resolvedPath)
	if err != nil || !targetInfo.Mode().IsRegular() {
		return nil, newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单软链接目标必须是普通 JSON 文件", err)
	}
	targetRoot, err := os.OpenRoot(filepath.Dir(resolvedPath))
	if err != nil {
		return nil, newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "无法访问黑名单软链接目标", err)
	}
	return &collectionBlacklistFileLocation{
		root:     targetRoot,
		name:     filepath.Base(resolvedPath),
		exists:   true,
		ownsRoot: true,
	}, nil
}

func readCollectionBlacklistItems(root *os.Root, name string) ([]string, string, error) {
	fileName, err := collectionBlacklistFileName(name)
	if err != nil {
		return nil, "", err
	}
	location, err := resolveCollectionBlacklistFile(root, fileName)
	if err != nil {
		return nil, "", err
	}
	defer location.close()
	if !location.exists {
		return []string{}, collectionBlacklistMissingVersion, nil
	}
	fileInfo, err := location.root.Lstat(location.name)
	if err != nil {
		return nil, "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "读取黑名单文件失败", err)
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
		return nil, "", newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件必须是普通 JSON 文件", nil)
	}
	if fileInfo.Size() > collectionBlacklistMaxFileSize {
		return nil, "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_file_too_large", "黑名单文件超过大小限制", nil)
	}

	data, err := location.root.ReadFile(location.name)
	if err != nil {
		return nil, "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "读取黑名单文件失败", err)
	}
	if int64(len(data)) > collectionBlacklistMaxFileSize {
		return nil, "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_file_too_large", "黑名单文件超过大小限制", nil)
	}
	var rawItems []string
	if err = json.Unmarshal(data, &rawItems); err != nil || rawItems == nil {
		return nil, "", newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件格式错误，请修正为字符串数组", err)
	}
	if len(rawItems) > collectionBlacklistMaxItems {
		return nil, "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_too_many_items", "黑名单条目数量超过限制", nil)
	}

	items := make([]string, 0, len(rawItems))
	seen := make(map[string]struct{}, len(rawItems))
	for _, rawItem := range rawItems {
		normalizedItem, itemErr := normalizeCollectionBlacklistItem(rawItem)
		if itemErr != nil {
			return nil, "", newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件包含无效条目", itemErr)
		}
		if _, exists := seen[normalizedItem]; exists {
			continue
		}
		seen[normalizedItem] = struct{}{}
		items = append(items, normalizedItem)
	}
	return items, collectionBlacklistVersion(data), nil
}

func writeCollectionBlacklistItems(root *os.Root, name string, items []string, sourceVersion string) (version string, returnErr error) {
	fileName, err := collectionBlacklistFileName(name)
	if err != nil {
		return "", err
	}
	location, err := resolveCollectionBlacklistFile(root, fileName)
	if err != nil {
		return "", err
	}
	defer location.close()
	if fileInfo, lstatErr := location.root.Lstat(location.name); lstatErr == nil {
		if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
			return "", newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件必须是普通 JSON 文件", nil)
		}
	} else if !errors.Is(lstatErr, os.ErrNotExist) {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "检查黑名单文件失败", lstatErr)
	}

	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "生成黑名单数据失败", err)
	}
	if int64(len(data)) > collectionBlacklistMaxFileSize {
		return "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_file_too_large", "黑名单内容超过大小限制", nil)
	}
	tempFile, tempName, err := createCollectionBlacklistTemp(location.root)
	if err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "创建黑名单临时文件失败", err)
	}
	tempFileClosed := false
	defer func() {
		if !tempFileClosed {
			if closeErr := tempFile.Close(); returnErr == nil && closeErr != nil {
				returnErr = newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "关闭黑名单临时文件失败", closeErr)
			}
		}
		_ = location.root.Remove(tempName)
	}()

	if err = tempFile.Chmod(0o644); err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "设置黑名单文件权限失败", err)
	}
	if _, err = tempFile.Write(data); err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "写入黑名单临时文件失败", err)
	}
	if err = tempFile.Sync(); err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "同步黑名单临时文件失败", err)
	}
	if err = tempFile.Close(); err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "关闭黑名单临时文件失败", err)
	}
	tempFileClosed = true
	currentVersion, err := readCollectionBlacklistVersion(location.root, location.name)
	if err != nil {
		return "", err
	}
	if currentVersion != sourceVersion {
		return "", newCollectionBlacklistError(http.StatusConflict, "blacklist_version_conflict", "黑名单已被脚本更新，请刷新后重试", nil)
	}
	if err = location.root.Rename(tempName, location.name); err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "替换黑名单文件失败", err)
	}
	return collectionBlacklistVersion(data), nil
}

func validateCollectionBlacklistVersion(expectedVersion, currentVersion string) error {
	if expectedVersion == "" {
		return newCollectionBlacklistError(http.StatusBadRequest, "blacklist_version_required", "缺少黑名单版本，请刷新后重试", nil)
	}
	if expectedVersion != collectionBlacklistMissingVersion {
		if len(expectedVersion) != sha256.Size*2 {
			return newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_version", "黑名单版本格式错误", nil)
		}
		for _, character := range expectedVersion {
			if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f')) {
				return newCollectionBlacklistError(http.StatusBadRequest, "invalid_blacklist_version", "黑名单版本格式错误", nil)
			}
		}
	}
	if expectedVersion != currentVersion {
		return newCollectionBlacklistError(http.StatusConflict, "blacklist_version_conflict", "黑名单已被脚本更新，请刷新后重试", nil)
	}
	return nil
}

func createCollectionBlacklistTemp(root *os.Root) (*os.File, string, error) {
	for attempt := 0; attempt < 10; attempt++ {
		var randomBytes [12]byte
		if _, err := rand.Read(randomBytes[:]); err != nil {
			return nil, "", err
		}
		tempName := fmt.Sprintf(".blacklist-%x.tmp", randomBytes[:])
		tempFile, err := root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return tempFile, tempName, nil
	}
	return nil, "", fmt.Errorf("无法生成唯一临时文件名")
}

func readCollectionBlacklistVersion(root *os.Root, fileName string) (string, error) {
	fileInfo, err := root.Lstat(fileName)
	if errors.Is(err, os.ErrNotExist) {
		return collectionBlacklistMissingVersion, nil
	}
	if err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "检查黑名单文件版本失败", err)
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
		return "", newCollectionBlacklistError(http.StatusUnprocessableEntity, "invalid_blacklist_file", "黑名单文件必须是普通 JSON 文件", nil)
	}
	if fileInfo.Size() > collectionBlacklistMaxFileSize {
		return "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_file_too_large", "黑名单文件超过大小限制", nil)
	}
	data, err := root.ReadFile(fileName)
	if err != nil {
		return "", newCollectionBlacklistError(http.StatusInternalServerError, "blacklist_storage_error", "读取黑名单文件版本失败", err)
	}
	if int64(len(data)) > collectionBlacklistMaxFileSize {
		return "", newCollectionBlacklistError(http.StatusRequestEntityTooLarge, "blacklist_file_too_large", "黑名单文件超过大小限制", nil)
	}
	return collectionBlacklistVersion(data), nil
}

func collectionBlacklistVersion(data []byte) string {
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash[:])
}

func collectionBlacklistContains(items []string, item string) bool {
	return collectionBlacklistIndex(items, item) >= 0
}

func collectionBlacklistIndex(items []string, item string) int {
	for index, candidate := range items {
		if candidate == item {
			return index
		}
	}
	return -1
}
