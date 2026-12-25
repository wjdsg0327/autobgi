package AutoHoeingOneDragon // 提供锄地脚本黑名单和拾取模板的安全管理。

import (
	"auto-bgi/bgipath" // 导入管理接口所需的标准库。
	"crypto/sha256"    // 计算黑名单文件版本。
	"encoding/hex"     // 将黑名单哈希转换为字符串。
	"encoding/json"    // 编解码黑名单 JSON。
	"errors"           // 识别文件不存在和管理错误。
	"fmt"              // 生成管理错误消息。
	"io"               // 限制并复制模板文件。
	"net/http"         // 提供管理错误的 HTTP 状态码。
	"os"               // 读取和写入脚本目录。
	"path/filepath"    // 安全拼接脚本和模板路径。
	"sort"             // 保证模板列表顺序稳定。
	"strings"          // 校验相对路径和黑名单文本。
	"unicode"          // 拒绝控制字符账户和黑名单文本。
) // 结束标准库导入。

const pickupFileMaxSize int64 = 8 << 20 // 限制单张拾取模板图片最多八兆字节。

const maxBlacklistItems = 1000 // 限制单个账户最多保存一千条黑名单。

const maxBlacklistItemLength = 128 // 限制单条黑名单文本长度。

type BlacklistSnapshot struct { // 描述当前账户的黑名单和文件版本。
	Items   []string `json:"blacklist"` // 返回去重后的黑名单内容。
	Version string   `json:"version"`   // 返回黑名单文件内容哈希。
} // 结束黑名单快照定义。

type PickupItem struct { // 描述一个可管理的拾取模板图片。
	Path  string `json:"path"`  // 返回相对于所在模板根目录的斜杠路径。
	Name  string `json:"name"`  // 返回模板文件名。
	Added bool   `json:"added"` // 标记源模板是否已经存在于保留目录。
} // 结束拾取模板定义。

type PickupItemsData struct { // 描述拾取模板源目录和保留目录。
	Kept      []PickupItem `json:"kept"`      // 返回其他/保留目录中的模板。
	Available []PickupItem `json:"available"` // 返回怪物掉落材料目录中的模板。
} // 结束拾取模板目录定义。

type HoeingManagementError struct { // 描述管理接口可以直接返回的业务错误。
	Status  int    // 保存 HTTP 状态码。
	Message string // 保存中文错误说明。
} // 结束管理错误定义。

func (e *HoeingManagementError) Error() string { // 实现 error 接口。
	return e.Message // 返回面向用户的错误说明。
} // 结束错误文本方法。

func newHoeingManagementError(status int, message string) error { // 创建统一管理错误。
	return &HoeingManagementError{Status: status, Message: message} // 返回可被接口层识别的错误。
} // 结束管理错误创建。

func validateManagementProfile(profile string) error { // 校验写入操作使用的账户名。
	text := strings.TrimSpace(profile)                    // 清理账户名前后空白。
	if text == "" || text != profile || len(text) > 256 { // 拒绝空账户、隐藏空白和过长账户。
		return newHoeingManagementError(http.StatusBadRequest, "账户名称无效") // 返回参数错误。
	} // 结束账户基本校验。
	for _, char := range text { // 检查账户中的每个字符。
		if char == 0 || char == '/' || char == '\\' || unicode.IsControl(char) { // 拒绝路径分隔符和控制字符。
			return newHoeingManagementError(http.StatusBadRequest, "账户名称包含非法字符") // 防止账户名改变写入目录。
		} // 结束非法字符检查。
	} // 结束账户字符遍历。
	return nil // 返回账户校验成功。
} // 结束账户校验。

func scriptDirectoryForManagement(root string) (string, error) { // 返回经过根目录校验的目标脚本目录。
	if strings.TrimSpace(root) == "" || !filepath.IsAbs(root) { // 拒绝空目录和相对目录。
		return "", ErrInvalidRoot // 复用看板根目录错误。
	} // 结束根目录校验。
	return bgipath.ResolveBetterGIUserSubpath(root, "JsScript", "AutoHoeingOneDragon") // 限定管理范围为目标脚本目录。
} // 结束脚本目录计算。

func blacklistFilePath(root, profile string) (string, error) { // 计算当前账户黑名单文件路径。
	if err := validateManagementProfile(profile); err != nil { // 先校验账户名。
		return "", err // 拒绝不安全账户名。
	} // 结束账户名校验。
	directory, err := scriptDirectoryForManagement(root) // 计算目标脚本目录。
	if err != nil {                                      // 检查 BetterGI 根目录。
		return "", err // 返回根目录错误。
	} // 结束根目录检查。
	return filepath.Join(directory, "blacklists", profile+".json"), nil // 返回账户黑名单文件。
} // 结束黑名单路径计算。

func loadBlacklistSnapshot(path string, warnings *[]string) BlacklistSnapshot { // 读取黑名单和版本供看板展示。
	result := BlacklistSnapshot{Items: []string{}, Version: ""} // 初始化稳定空结果。
	data, err := readLimitedFile(path, dashboardMaxFileSize)    // 使用统一大小限制读取黑名单文件。
	if err != nil {                                             // 处理黑名单文件不存在或读取失败。
		if !errors.Is(err, os.ErrNotExist) { // 缺少文件视为尚未配置，其他错误需要提示。
			*warnings = append(*warnings, fmt.Sprintf("读取黑名单失败: %v", err)) // 保存读取警告。
		} // 结束文件错误分类。
		return result // 返回空黑名单。
	} // 结束文件读取。
	if err := json.Unmarshal(data, &result.Items); err != nil { // 解析黑名单数组。
		*warnings = append(*warnings, fmt.Sprintf("黑名单 JSON 无效: %v", err))           // 保存格式警告。
		return BlacklistSnapshot{Items: []string{}, Version: blacklistVersion(data)} // 保留版本以便用户修复文件。
	} // 结束 JSON 解析。
	result.Items = uniqueStrings(result.Items) // 清理空项和重复项。
	result.Version = blacklistVersion(data)    // 计算当前文件版本。
	return result                              // 返回黑名单快照。
} // 结束黑名单快照读取。

func blacklistVersion(data []byte) string { // 计算黑名单内容的稳定版本。
	digest := sha256.Sum256(data)        // 对原始 JSON 字节计算哈希。
	return hex.EncodeToString(digest[:]) // 返回十六进制版本字符串。
} // 结束黑名单版本计算。

func validateBlacklistItems(items []string) ([]string, error) { // 校验并去重黑名单内容。
	if len(items) > maxBlacklistItems { // 限制黑名单总条目数。
		return nil, newHoeingManagementError(http.StatusRequestEntityTooLarge, "黑名单条目数量超过限制") // 返回数量错误。
	} // 结束数量校验。
	cleaned := make([]string, 0, len(items))      // 创建清理后的条目数组。
	seen := make(map[string]struct{}, len(items)) // 建立重复项索引。
	for _, raw := range items {                   // 遍历所有输入条目。
		item := strings.TrimSpace(raw)                        // 清理条目两侧空白。
		if item == "" || len(item) > maxBlacklistItemLength { // 拒绝空文本和过长文本。
			return nil, newHoeingManagementError(http.StatusBadRequest, "黑名单条目不能为空或过长") // 返回文本错误。
		} // 结束长度校验。
		for _, char := range item { // 检查条目中的每个字符。
			if unicode.IsControl(char) { // 拒绝换行等控制字符。
				return nil, newHoeingManagementError(http.StatusBadRequest, "黑名单条目不能包含控制字符") // 返回字符错误。
			} // 结束控制字符检查。
		} // 结束条目字符遍历。
		if _, exists := seen[item]; exists { // 检查重复条目。
			continue // 重复项只保留一份。
		} // 结束重复项检查。
		seen[item] = struct{}{}         // 记录新条目。
		cleaned = append(cleaned, item) // 保留输入顺序。
	} // 结束条目遍历。
	return cleaned, nil // 返回合法黑名单。
} // 结束黑名单校验。

func saveBlacklist(root, profile, expectedVersion string, items []string) (BlacklistSnapshot, error) { // 原子保存指定账户黑名单。
	path, err := blacklistFilePath(root, profile) // 计算并校验目标路径。
	if err != nil {                               // 检查账户和根目录。
		return BlacklistSnapshot{}, err // 返回参数错误。
	} // 结束路径校验。
	cleaned, err := validateBlacklistItems(items) // 校验请求条目。
	if err != nil {                               // 检查条目合法性。
		return BlacklistSnapshot{}, err // 返回条目错误。
	} // 结束条目校验。
	currentData, readErr := os.ReadFile(path) // 读取当前文件用于版本核对。
	currentVersion := ""                      // 缺少文件时使用空版本。
	if readErr == nil {                       // 当前文件存在时计算版本。
		currentVersion = blacklistVersion(currentData) // 计算当前文件哈希。
	} else if !errors.Is(readErr, os.ErrNotExist) { // 其他读取错误不能覆盖文件。
		return BlacklistSnapshot{}, fmt.Errorf("读取黑名单失败: %w", readErr) // 返回文件读取错误。
	} // 结束当前版本读取。
	if expectedVersion != currentVersion { // 检查客户端版本是否仍然有效。
		return BlacklistSnapshot{}, newHoeingManagementError(http.StatusConflict, "黑名单已被其他操作修改，请刷新后重试") // 防止覆盖脚本新写入。
	} // 结束版本冲突检查。
	encoded, err := json.MarshalIndent(cleaned, "", "  ") // 生成稳定缩进 JSON。
	if err != nil {                                       // 检查 JSON 编码错误。
		return BlacklistSnapshot{}, fmt.Errorf("编码黑名单失败: %w", err) // 返回编码错误。
	} // 结束 JSON 编码。
	encoded = append(encoded, '\n')                       // 追加换行保持脚本文件可读。
	directory := filepath.Dir(path)                       // 获取黑名单目录。
	if err := os.MkdirAll(directory, 0o755); err != nil { // 确保黑名单目录存在。
		return BlacklistSnapshot{}, fmt.Errorf("创建黑名单目录失败: %w", err) // 返回目录错误。
	} // 结束目录创建。
	temporary, err := os.CreateTemp(directory, ".blacklist-*.tmp") // 创建同目录临时文件以支持原子替换。
	if err != nil {                                                // 检查临时文件创建。
		return BlacklistSnapshot{}, fmt.Errorf("创建黑名单临时文件失败: %w", err) // 返回临时文件错误。
	} // 结束临时文件创建。
	temporaryPath := temporary.Name()              // 保存临时文件路径用于清理。
	defer os.Remove(temporaryPath)                 // 失败时删除临时文件。
	if err := temporary.Chmod(0o644); err != nil { // 设置普通文件权限。
		temporary.Close()                                            // 关闭临时文件句柄。
		return BlacklistSnapshot{}, fmt.Errorf("设置黑名单权限失败: %w", err) // 返回权限错误。
	} // 结束权限设置。
	if _, err := temporary.Write(encoded); err != nil { // 写入黑名单内容。
		temporary.Close()                                          // 关闭临时文件句柄。
		return BlacklistSnapshot{}, fmt.Errorf("写入黑名单失败: %w", err) // 返回写入错误。
	} // 结束内容写入。
	if err := temporary.Sync(); err != nil { // 同步临时文件内容。
		temporary.Close()                                          // 关闭临时文件句柄。
		return BlacklistSnapshot{}, fmt.Errorf("同步黑名单失败: %w", err) // 返回同步错误。
	} // 结束文件同步。
	if err := temporary.Close(); err != nil { // 关闭临时文件句柄。
		return BlacklistSnapshot{}, fmt.Errorf("关闭黑名单临时文件失败: %w", err) // 返回关闭错误。
	} // 结束文件关闭。
	if err := os.Rename(temporaryPath, path); err != nil { // 原子替换原始黑名单文件。
		return BlacklistSnapshot{}, fmt.Errorf("替换黑名单失败: %w", err) // 返回替换错误。
	} // 结束原子替换。
	return BlacklistSnapshot{Items: cleaned, Version: blacklistVersion(encoded)}, nil // 返回写入后的黑名单快照。
} // 结束黑名单保存。

func normalizePickupRelativePath(raw string) (string, error) { // 校验并规范拾取模板相对路径。
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))                                            // 统一斜杠并清理空白。
	if text == "" || strings.ContainsRune(text, 0) || filepath.IsAbs(text) || strings.HasPrefix(text, "/") { // 拒绝空路径、绝对路径和控制字符。
		return "", newHoeingManagementError(http.StatusBadRequest, "拾取模板路径无效") // 返回路径参数错误。
	} // 结束绝对路径校验。
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(text)))                                         // 规范相对路径。
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, ":") { // 拒绝路径穿越和盘符。
		return "", newHoeingManagementError(http.StatusBadRequest, "拾取模板路径不能越界") // 返回越界错误。
	} // 结束越界校验。
	if strings.ToLower(filepath.Ext(cleaned)) != ".png" { // 只允许 PNG 模板。
		return "", newHoeingManagementError(http.StatusBadRequest, "拾取模板必须是 PNG 图片") // 返回扩展名错误。
	} // 结束扩展名校验。
	return cleaned, nil // 返回安全相对路径。
} // 结束拾取模板路径校验。

func pickupDirectories(root string) (string, string, error) { // 计算源模板和保留模板目录。
	directory, err := scriptDirectoryForManagement(root) // 计算目标脚本目录。
	if err != nil {                                      // 检查根目录。
		return "", "", err // 返回根目录错误。
	} // 结束根目录检查。
	return filepath.Join(directory, "assets", "targetItems", "怪物掉落材料"), filepath.Join(directory, "assets", "targetItems", "其他", "保留"), nil // 返回两个模板根目录。
} // 结束模板目录计算。

func listPickupFiles(directory string, added map[string]bool) ([]PickupItem, error) { // 遍历一个拾取模板目录。
	result := []PickupItem{}                      // 初始化稳定数组。
	if _, err := os.Stat(directory); err != nil { // 跟随父级 Junction 检查模板目录是否存在。
		if errors.Is(err, os.ErrNotExist) { // 缺少目录视为空模板目录。
			return result, nil // 返回空列表。
		} // 结束缺少目录处理。
		return result, err // 返回其他目录错误。
	} // 结束目录检查。
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error { // 递归遍历模板文件。
		if walkErr != nil { // 检查当前条目遍历错误。
			return walkErr // 中止目录读取并报告错误。
		} // 结束遍历错误处理。
		if entry.IsDir() { // 目录继续递归。
			return nil // 继续访问目录内容。
		} // 结束目录判断。
		if entry.Type()&os.ModeSymlink != 0 || strings.ToLower(filepath.Ext(entry.Name())) != ".png" { // 跳过符号链接和非 PNG 文件。
			return nil // 继续读取其他模板。
		} // 结束文件类型过滤。
		info, err := entry.Info()                                                      // 读取模板文件信息。
		if err != nil || !info.Mode().IsRegular() || info.Size() > pickupFileMaxSize { // 只接受普通且大小合适的图片。
			return nil // 忽略不符合模板要求的文件。
		} // 结束文件信息校验。
		relative, err := filepath.Rel(directory, path) // 计算模板相对路径。
		if err != nil {                                // 检查相对路径计算。
			return err // 返回路径计算错误。
		} // 结束相对路径计算。
		relative = filepath.ToSlash(relative)                                                                      // 统一 API 使用斜杠路径。
		result = append(result, PickupItem{Path: relative, Name: filepath.Base(relative), Added: added[relative]}) // 收集模板元数据。
		return nil                                                                                                 // 继续遍历其他模板。
	}) // 结束模板遍历。
	if err != nil { // 检查目录遍历结果。
		return result, err // 返回目录读取错误。
	} // 结束目录遍历检查。
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path }) // 按相对路径稳定排序。
	return result, nil                                                                 // 返回模板列表。
} // 结束模板目录读取。

func loadPickupItems(root string) (PickupItemsData, error) { // 读取源模板和保留模板列表。
	sourceDirectory, keptDirectory, err := pickupDirectories(root) // 计算模板目录。
	if err != nil {                                                // 检查根目录。
		return PickupItemsData{}, err // 返回根目录错误。
	} // 结束根目录检查。
	kept, err := listPickupFiles(keptDirectory, map[string]bool{}) // 先读取保留目录。
	if err != nil {                                                // 检查保留目录读取。
		return PickupItemsData{}, fmt.Errorf("读取保留拾取模板失败: %w", err) // 返回保留目录错误。
	} // 结束保留目录读取。
	added := make(map[string]bool, len(kept)) // 建立源模板已添加索引。
	for _, item := range kept {               // 遍历保留模板。
		added[item.Path] = true // 标记同路径源模板已经添加。
	} // 结束保留模板遍历。
	available, err := listPickupFiles(sourceDirectory, added) // 读取怪物掉落材料模板。
	if err != nil {                                           // 检查源目录读取。
		return PickupItemsData{}, fmt.Errorf("读取怪物掉落材料模板失败: %w", err) // 返回源目录错误。
	} // 结束源目录读取。
	return PickupItemsData{Kept: kept, Available: available}, nil // 返回两个模板列表。
} // 结束拾取模板列表读取。

func safePickupPath(directory, relative string) (string, error) { // 将相对路径安全映射到模板根目录。
	cleaned, err := normalizePickupRelativePath(relative) // 校验相对路径。
	if err != nil {                                       // 检查路径合法性。
		return "", err // 返回路径错误。
	} // 结束路径校验。
	target := filepath.Join(directory, filepath.FromSlash(cleaned))                                     // 拼接目标路径。
	computed, err := filepath.Rel(directory, target)                                                    // 再次计算相对路径确认范围。
	if err != nil || computed == ".." || strings.HasPrefix(computed, ".."+string(filepath.Separator)) { // 拒绝映射到根目录之外。
		return "", newHoeingManagementError(http.StatusBadRequest, "拾取模板路径不能越界") // 返回路径越界错误。
	} // 结束范围校验。
	if err := rejectPickupSymlinkComponents(directory, target); err != nil { // 拒绝通过父目录符号链接访问范围外文件。
		return "", err // 返回符号链接错误。
	} // 结束符号链接检查。
	return target, nil // 返回安全绝对路径。
} // 结束安全路径映射。

func rejectPickupSymlinkComponents(directory, target string) error { // 检查模板路径的每一级目录和文件。
	relative, err := filepath.Rel(directory, target) // 计算目标相对根目录的路径。
	if err != nil {                                  // 检查相对路径计算。
		return newHoeingManagementError(http.StatusBadRequest, "拾取模板路径不能越界") // 返回路径错误。
	} // 结束相对路径计算。
	current := directory                                                       // 从模板根目录内部开始检查，不拒绝其父级 Junction。
	for _, part := range strings.Split(relative, string(filepath.Separator)) { // 逐级检查路径组件。
		if part == "" || part == "." { // 跳过空组件和当前目录。
			continue // 继续检查后续组件。
		} // 结束空组件处理。
		current = filepath.Join(current, part) // 拼接当前检查路径。
		info, err := os.Lstat(current)         // 使用 Lstat 检查是否为符号链接。
		if errors.Is(err, os.ErrNotExist) {    // 尚未创建的目标组件可以继续处理。
			continue // 继续检查后续组件。
		} // 结束缺失组件处理。
		if err != nil { // 其他文件系统错误不能继续访问。
			return fmt.Errorf("检查拾取模板路径失败: %w", err) // 返回路径检查错误。
		} // 结束文件系统错误处理。
		if info.Mode()&os.ModeSymlink != 0 { // 拒绝任何路径组件符号链接。
			return newHoeingManagementError(http.StatusBadRequest, "拾取模板路径不能包含符号链接") // 返回符号链接错误。
		} // 结束符号链接判断。
	} // 结束路径组件遍历。
	return nil // 返回路径安全。
} // 结束符号链接路径检查。

func copyPickupItem(root, relative string) (PickupItemsData, error) { // 将源模板复制到保留目录。
	sourceDirectory, keptDirectory, err := pickupDirectories(root) // 计算源和目标目录。
	if err != nil {                                                // 检查根目录。
		return PickupItemsData{}, err // 返回根目录错误。
	} // 结束根目录检查。
	sourcePath, err := safePickupPath(sourceDirectory, relative) // 校验源模板路径。
	if err != nil {                                              // 检查源路径。
		return PickupItemsData{}, err // 返回路径错误。
	} // 结束源路径检查。
	keptPath, err := safePickupPath(keptDirectory, relative) // 校验目标模板路径。
	if err != nil {                                          // 检查目标路径。
		return PickupItemsData{}, err // 返回路径错误。
	} // 结束目标路径检查。
	sourceInfo, err := os.Lstat(sourcePath) // 使用 Lstat 拒绝源符号链接。
	if err != nil {                         // 检查源文件存在性。
		if errors.Is(err, os.ErrNotExist) { // 区分源文件缺失。
			return PickupItemsData{}, newHoeingManagementError(http.StatusNotFound, "源拾取模板不存在") // 返回源文件不存在。
		} // 结束源文件缺失判断。
		return PickupItemsData{}, fmt.Errorf("读取源拾取模板失败: %w", err) // 返回源文件错误。
	} // 结束源文件读取。
	if sourceInfo.Mode()&os.ModeSymlink != 0 || !sourceInfo.Mode().IsRegular() || sourceInfo.Size() > pickupFileMaxSize { // 校验源文件类型和大小。
		return PickupItemsData{}, newHoeingManagementError(http.StatusBadRequest, "源拾取模板不是可用 PNG 文件") // 返回源文件错误。
	} // 结束源文件校验。
	if _, err := os.Lstat(keptPath); err == nil { // 检查目标文件是否已经存在。
		return PickupItemsData{}, newHoeingManagementError(http.StatusConflict, "该拾取模板已经存在") // 禁止覆盖目标模板。
	} else if !errors.Is(err, os.ErrNotExist) { // 其他目标检查错误不能继续复制。
		return PickupItemsData{}, fmt.Errorf("检查目标拾取模板失败: %w", err) // 返回目标检查错误。
	} // 结束目标存在性检查。
	if err := os.MkdirAll(filepath.Dir(keptPath), 0o755); err != nil { // 创建保留目录层级。
		return PickupItemsData{}, fmt.Errorf("创建保留模板目录失败: %w", err) // 返回目录创建错误。
	} // 结束目录创建。
	source, err := os.Open(sourcePath) // 打开源图片。
	if err != nil {                    // 检查源图片打开。
		return PickupItemsData{}, fmt.Errorf("打开源拾取模板失败: %w", err) // 返回打开错误。
	} // 结束源图片打开。
	defer source.Close()                                                                // 确保源图片关闭。
	destination, err := os.OpenFile(keptPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // 以排他模式创建目标图片。
	if err != nil {                                                                     // 检查目标创建。
		return PickupItemsData{}, fmt.Errorf("创建保留拾取模板失败: %w", err) // 返回目标创建错误。
	} // 结束目标创建。
	copyErr := func() error { // 使用局部函数统一处理复制和关闭错误。
		defer destination.Close()                                                   // 确保目标图片关闭。
		_, err := io.Copy(destination, io.LimitReader(source, pickupFileMaxSize+1)) // 限制实际复制大小。
		return err                                                                  // 返回复制结果。
	}() // 完成模板复制。
	if copyErr != nil { // 检查复制结果。
		os.Remove(keptPath)                                           // 删除不完整目标文件。
		return PickupItemsData{}, fmt.Errorf("复制拾取模板失败: %w", copyErr) // 返回复制错误。
	} // 结束复制检查。
	return loadPickupItems(root) // 返回复制后的最新模板列表。
} // 结束拾取模板复制。

func deletePickupItem(root, relative string) (PickupItemsData, error) { // 从保留目录删除一个拾取模板。
	_, keptDirectory, err := pickupDirectories(root) // 计算保留目录。
	if err != nil {                                  // 检查根目录。
		return PickupItemsData{}, err // 返回根目录错误。
	} // 结束根目录检查。
	keptPath, err := safePickupPath(keptDirectory, relative) // 校验目标路径。
	if err != nil {                                          // 检查目标路径。
		return PickupItemsData{}, err // 返回路径错误。
	} // 结束目标路径检查。
	info, err := os.Lstat(keptPath) // 检查保留模板文件。
	if err != nil {                 // 检查文件存在性。
		if errors.Is(err, os.ErrNotExist) { // 区分文件不存在。
			return PickupItemsData{}, newHoeingManagementError(http.StatusNotFound, "保留拾取模板不存在") // 返回文件不存在。
		} // 结束文件缺失判断。
		return PickupItemsData{}, fmt.Errorf("读取保留拾取模板失败: %w", err) // 返回文件检查错误。
	} // 结束文件检查。
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() { // 拒绝删除目录和符号链接。
		return PickupItemsData{}, newHoeingManagementError(http.StatusBadRequest, "保留拾取模板不是普通文件") // 返回文件类型错误。
	} // 结束文件类型检查。
	if err := os.Remove(keptPath); err != nil { // 删除保留目录中的模板。
		return PickupItemsData{}, fmt.Errorf("删除保留拾取模板失败: %w", err) // 返回删除错误。
	} // 结束删除操作。
	return loadPickupItems(root) // 返回删除后的最新模板列表。
} // 结束拾取模板删除。
