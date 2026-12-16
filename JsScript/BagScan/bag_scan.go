package BagScan

import (
	"auto-bgi/bgipath"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// 外部脚本在 BetterGI 中使用的目录名称。
	scriptDirectoryName = "BackpackScanner"
	// 外部脚本的记录目录和文件名称。
	recordDirectoryName = "record"
	latestRecordName    = "扫描结果.txt"
	historyRecordName   = "扫描结果历史记录.txt"
	// 记录文件读取上限，避免异常文件占用过多内存。
	maxRecordFileSize = 8 << 20
	maxRecordLines    = 100000
	maxRecordLineSize = 1 << 20
	// 清理统计时保留历史文件最前面的最近三次扫描。
	retainedBlocks = 3
)

var (
	// 只接受绝对路径，避免把相对路径拼接到不可预期的位置。
	errInvalidBetterGIAddress = errors.New("BetterGI 地址必须是非空绝对路径")
	// 兼容脚本正文中的时间行和历史文件头部时间。
	timestampLinePattern  = regexp.MustCompile(`^时间：(\d{4}-\d{1,2}-\d{1,2} \d{2}:\d{2}:\d{2})(?:\s+耗时：.*)?$`)
	historyHeaderPattern  = regexp.MustCompile(`^===== 第 \d+ 次 · (\d{4}-\d{1,2}-\d{1,2} \d{2}:\d{2}:\d{2}) · 耗时 [\d.]+s =====$`)
	categoryHeaderPattern = regexp.MustCompile(`^【([^】]+)】`)
	// 物品名称允许包含短横线、括号和中文标点，因此从右侧匹配数量。
	materialLinePattern = regexp.MustCompile(`^\s*(.+?)\s+[×x]\s*(\d+)\s*$`)
	// 数量识别失败时仍能辨认材料名，自动化使用它排除不完整的合计。
	unreadableMaterialPattern = regexp.MustCompile(`^(.+)\s+[×x]\s*.*$`)
	utf8BOM                   = []byte{0xEF, 0xBB, 0xBF}
	// 元素宝石名称包含块、断片和碎屑等后缀，统一按基础材料名匹配。
	elementalGemMaterialNames = []string{
		"燃愿玛瑙",
		"涤净青金",
		"最胜紫晶",
		"坚牢黄玉",
		"自在松石",
		"哀叙冰玉",
		"生长碧翡",
	}
)

// Record 是旅行者札记页面使用的统一背包记录结构。
type Record struct {
	Data     string
	Category string
	Cl       string
	Num      string
}

// IsInstalled 判断 BetterGI 中是否已安装背包扫描脚本。
func IsInstalled(betterGIAddress string) bool {
	scriptDir, err := scriptDirectory(betterGIAddress)
	if err != nil {
		return false
	}

	info, err := os.Stat(scriptDir)
	return err == nil && info.IsDir()
}

// List 读取默认账户，兼容旧版无账户参数的调用方式。
func List(betterGIAddress string) ([]Record, error) {
	accounts, err := Accounts(betterGIAddress)
	if err != nil {
		return nil, err
	}
	account := DefaultAccount(accounts)
	if account == nil {
		return make([]Record, 0), nil
	}
	return ListAccount(betterGIAddress, *account)
}

// ListAccount 仅读取指定账户，历史文件没有有效记录时回退到该账户最近一次结果。
func ListAccount(betterGIAddress, account string) ([]Record, error) {
	recordDir, err := accountRecordDirectory(betterGIAddress, account)
	if err != nil {
		return nil, err
	}

	historyPath := filepath.Join(recordDir, historyRecordName)
	hasEmptyHistory := false
	if historyContent, readErr := readRecordFile(historyPath); readErr == nil {
		records, parseErr := Parse(bytes.NewReader(historyContent))
		if parseErr != nil {
			return nil, fmt.Errorf("解析背包扫描历史记录失败: %w", parseErr)
		}
		if len(records) > 0 {
			return records, nil
		}
		hasEmptyHistory = true
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return nil, readErr
	}

	latestPath := filepath.Join(recordDir, latestRecordName)
	latestContent, err := readRecordFile(latestPath)
	if errors.Is(err, os.ErrNotExist) && hasEmptyHistory {
		return make([]Record, 0), nil
	}
	if err != nil {
		return nil, err
	}

	records, err := Parse(bytes.NewReader(latestContent))
	if err != nil {
		return nil, fmt.Errorf("解析背包扫描最近记录失败: %w", err)
	}
	return records, nil
}

// Parse 解析最近一次结果或历史文件中的所有扫描记录。
func Parse(r io.Reader) ([]Record, error) {
	return parseRecords(r, nil)
}

// parseRecords 继续向统计页面返回可识别行，并可为最新快照单独标记数量不明的材料。
func parseRecords(r io.Reader, unknown map[string]bool) ([]Record, error) {
	records := make([]Record, 0)
	currentTime := ""
	currentCategory := ""
	seen := make(map[string]struct{})

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), maxRecordLineSize)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		if lineNumber > maxRecordLines {
			return nil, fmt.Errorf("记录行数超过上限 %d", maxRecordLines)
		}

		line := normalizeLine(scanner.Text())
		if line == "" {
			continue
		}

		// 历史文件头部可以提供时间，正文时间行出现时优先使用正文时间。
		if matches := historyHeaderPattern.FindStringSubmatch(line); len(matches) == 2 {
			currentTime = matches[1]
			currentCategory = ""
			continue
		}
		if matches := timestampLinePattern.FindStringSubmatch(line); len(matches) == 2 {
			currentTime = matches[1]
			currentCategory = ""
			continue
		}

		if matches := categoryHeaderPattern.FindStringSubmatch(line); len(matches) == 2 {
			currentCategory = normalizeCategory(matches[1])
			continue
		}

		// 仅在支持的背包页签内读取物品行，避免把问题和未识别信息误当材料。
		if currentTime == "" || !isMaterialCategory(currentCategory) {
			continue
		}

		matches := materialLinePattern.FindStringSubmatch(line)
		if len(matches) != 3 {
			// 同一材料在其他页签可能有有效行，存在坏行时不能把部分累计值当成总数。
			if unknown != nil {
				if parts := unreadableMaterialPattern.FindStringSubmatch(line); len(parts) == 2 {
					unknown[strings.TrimSpace(parts[1])] = true
				}
			}
			continue
		}

		materialName := strings.TrimSpace(matches[1])
		number := strings.TrimSpace(matches[2])
		if materialName == "" || !isUnsignedInteger(number) {
			if unknown != nil && materialName != "" {
				unknown[materialName] = true
			}
			continue
		}

		// 同一次扫描内同一页签的重复识别只保留第一条，保持脚本汇总结果的一致性。
		key := currentTime + "\x00" + currentCategory + "\x00" + materialName
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		records = append(records, Record{
			Data:     normalizeTimestamp(currentTime),
			Category: classifyMaterialCategory(currentCategory, materialName),
			Cl:       materialName,
			Num:      number,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取背包扫描记录失败: %w", err)
	}
	return records, nil
}

// Delete 清理所有账户的背包扫描历史，每个账户只保留最近三次扫描。
func Delete(betterGIAddress string) error {
	accounts, err := Accounts(betterGIAddress)
	if err != nil {
		return err
	}
	var cleanupErrors []error
	for _, account := range accounts {
		recordDir, err := accountRecordDirectory(betterGIAddress, account.Account)
		if err == nil {
			err = keepLatestInDirectory(recordDir, retainedBlocks)
		}
		if err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("账户 %s: %w", account.Label, err))
		}
	}
	return errors.Join(cleanupErrors...)
}

// KeepLatest 按默认账户历史文件从前到后的顺序保留最近 keep 次扫描。
func KeepLatest(betterGIAddress string, keep int) error {
	if keep <= 0 {
		return fmt.Errorf("保留记录数量必须大于 0")
	}
	accounts, err := Accounts(betterGIAddress)
	if err != nil {
		return err
	}
	account := DefaultAccount(accounts)
	if account == nil {
		return nil
	}
	recordDir, err := accountRecordDirectory(betterGIAddress, *account)
	if err != nil {
		return err
	}
	return keepLatestInDirectory(recordDir, keep)
}

// keepLatestInDirectory 对已经校验过的账户目录执行历史截取。
func keepLatestInDirectory(recordDir string, keep int) error {
	historyPath := filepath.Join(recordDir, historyRecordName)
	content, err := readRecordFile(historyPath)
	if errors.Is(err, os.ErrNotExist) {
		// 脚本尚未生成历史文件时无需报错，最近一次文件仍由脚本自行维护。
		return nil
	}
	if err != nil {
		return err
	}

	offsets, err := findHistoryBlockOffsets(content)
	if err != nil {
		return fmt.Errorf("分析背包扫描历史记录失败: %w", err)
	}
	if len(offsets) <= keep {
		return nil
	}

	// 历史文件按最新在前排列，因此从文件开头截取 keep 个完整块。
	end := offsets[keep]
	retained := append([]byte(nil), content[:end]...)
	if bytes.HasPrefix(content, utf8BOM) && !bytes.HasPrefix(retained, utf8BOM) {
		retained = append(append([]byte(nil), utf8BOM...), retained...)
	}

	info, err := os.Stat(historyPath)
	if err != nil {
		return fmt.Errorf("读取背包扫描历史记录文件信息失败: %w", err)
	}
	if err := writeFileAtomically(historyPath, retained, info.Mode().Perm()); err != nil {
		return fmt.Errorf("清理背包扫描历史记录失败: %w", err)
	}
	return nil
}

// scriptDirectory 返回 BetterGI 下背包扫描脚本目录。
func scriptDirectory(betterGIAddress string) (string, error) {
	root := strings.TrimSpace(betterGIAddress)
	if root == "" || !filepath.IsAbs(root) {
		return "", errInvalidBetterGIAddress
	}
	return bgipath.ResolveBetterGIUserSubpath(filepath.Clean(root), "JsScript", scriptDirectoryName)
}

// recordDirectory 校验脚本和记录目录后返回记录目录路径。
func recordDirectory(betterGIAddress string) (string, error) {
	scriptDir, err := scriptDirectory(betterGIAddress)
	if err != nil {
		return "", err
	}
	scriptInfo, err := os.Lstat(scriptDir)
	if err != nil {
		return "", fmt.Errorf("读取背包扫描脚本目录失败: %w", err)
	}
	if !scriptInfo.IsDir() || scriptInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("背包扫描脚本路径不是目录: %s", scriptDir)
	}

	recordDir := filepath.Join(scriptDir, recordDirectoryName)
	recordInfo, err := os.Lstat(recordDir)
	if err != nil {
		return "", fmt.Errorf("读取背包扫描记录目录失败: %w", err)
	}
	if !recordInfo.IsDir() || recordInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("背包扫描记录路径不是目录: %s", recordDir)
	}
	return recordDir, nil
}

// readRecordFile 以固定大小上限读取外部脚本文件。
func readRecordFile(path string) ([]byte, error) {
	// 拒绝链接和特殊文件，并确认打开的文件仍是校验过的同一文件。
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("检查背包扫描记录 %s 失败: %w", filepath.Base(path), err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("背包扫描记录 %s 不是普通文件", filepath.Base(path))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开背包扫描记录 %s 失败: %w", filepath.Base(path), err)
	}
	defer file.Close()
	openedInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("检查已打开背包扫描记录失败: %w", err)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) {
		return nil, fmt.Errorf("背包扫描记录在读取前已被替换，请重试")
	}

	content, err := io.ReadAll(io.LimitReader(file, maxRecordFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取背包扫描记录 %s 失败: %w", filepath.Base(path), err)
	}
	if len(content) > maxRecordFileSize {
		return nil, fmt.Errorf("背包扫描记录文件 %s 超过 %d MiB", filepath.Base(path), maxRecordFileSize>>20)
	}
	return content, nil
}

// normalizeLine 清理首尾空白和 UTF-8 BOM。
func normalizeLine(line string) string {
	line = strings.TrimSpace(line)
	return strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
}

// normalizeCategory 清理分类名称中的统计数量，兼容不同脚本版本的标题。
func normalizeCategory(category string) string {
	category = strings.TrimSpace(category)
	if index := strings.IndexAny(category, "0123456789"); index >= 0 {
		category = strings.TrimSpace(category[:index])
	}
	return category
}

// isMaterialCategory 判断当前标题是否属于脚本扫描的物品页签。
func isMaterialCategory(category string) bool {
	switch category {
	case "养成道具", "食物", "材料", "锻造矿", "狗粮经验", "抽卡资源&摩拉":
		return true
	default:
		return false
	}
}

// classifyMaterialCategory 按材料名称细分元素宝石、天赋书，并在材料页签内细分原胚和木材。
func classifyMaterialCategory(category string, materialName string) string {
	for _, name := range elementalGemMaterialNames {
		if strings.Contains(materialName, name) {
			return "元素宝石"
		}
	}
	if strings.Contains(materialName, "哲学") ||
		strings.Contains(materialName, "教导") ||
		strings.Contains(materialName, "指引") {
		return "天赋书"
	}
	if category == "材料" && strings.Contains(materialName, "原胚") {
		return "原胚"
	}
	if category == "材料" && strings.Contains(materialName, "木") {
		return "木材"
	}
	return category
}

// normalizeTimestamp 将脚本时间统一为前端和其他统计使用的格式。
func normalizeTimestamp(value string) string {
	value = strings.TrimSpace(value)
	parsed, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil {
		return value
	}
	return parsed.Format("2006/1/2 15:04:05")
}

// isUnsignedInteger 校验数量只包含无符号十进制数字。
func isUnsignedInteger(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}

// findHistoryBlockOffsets 找出历史文件中每次扫描的起始字节偏移。
func findHistoryBlockOffsets(content []byte) ([]int, error) {
	offsets := make([]int, 0)
	lineStart := 0
	lineNumber := 0
	for lineStart < len(content) {
		lineNumber++
		if lineNumber > maxRecordLines {
			return nil, fmt.Errorf("记录行数超过上限 %d", maxRecordLines)
		}

		relativeEnd := bytes.IndexByte(content[lineStart:], '\n')
		lineEnd := len(content)
		nextLineStart := len(content)
		if relativeEnd >= 0 {
			lineEnd = lineStart + relativeEnd
			nextLineStart = lineEnd + 1
		}
		if lineEnd-lineStart > maxRecordLineSize {
			return nil, fmt.Errorf("第 %d 行超过大小上限", lineNumber)
		}

		line := normalizeLine(string(content[lineStart:lineEnd]))
		if historyHeaderPattern.MatchString(line) {
			offsets = append(offsets, lineStart)
		}
		lineStart = nextLineStart
	}
	return offsets, nil
}

// writeFileAtomically 使用临时文件和替换写入，避免清理过程中留下半个历史文件。
func writeFileAtomically(path string, content []byte, mode os.FileMode) (returnErr error) {
	tempFile, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	tempFileClosed := false
	defer func() {
		if !tempFileClosed {
			if closeErr := tempFile.Close(); returnErr == nil && closeErr != nil {
				returnErr = closeErr
			}
		}
		if tempPath != "" {
			_ = os.Remove(tempPath)
		}
	}()

	if err := tempFile.Chmod(mode.Perm()); err != nil {
		return err
	}
	if _, err := tempFile.Write(content); err != nil {
		return err
	}
	if err := tempFile.Sync(); err != nil {
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	tempFileClosed = true
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}

	tempPath = ""
	return nil
}
