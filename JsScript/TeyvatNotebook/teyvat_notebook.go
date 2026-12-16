package TeyvatNotebook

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
	scriptDirectoryName = "提瓦特记事本"
	recordDirectoryName = "record"
	recordFileExtension = ".txt"
	materialLinePrefix  = "提瓦特记事本-"

	inputTimeLayout  = "2006/1/2 15:04:05"
	outputTimeLayout = "2006/1/2 15:04:05"

	// 限制外部脚本记录的读取规模，避免异常文件占用过多内存。
	maxRecordFiles    = 100
	maxRecordFileSize = 8 << 20
	maxRecordLines    = 100000
	maxRecordLineSize = 1 << 20
	retainedBlocks    = 3
)

var (
	errInvalidBetterGIAddress = errors.New("BetterGI 地址必须是非空绝对路径")
	timestampLinePattern      = regexp.MustCompile(`^\d{4}/\d{1,2}/\d{1,2} \d{2}:\d{2}:\d{2}$`)
	utf8BOM                   = []byte{0xEF, 0xBB, 0xBF}
)

// Record 是提供给背包统计等调用方使用的统一记录结构。
type Record struct {
	Data string
	Cl   string
	Num  string
	// SourceID 是记录所属 TXT 文件标识，自动化规则可据此固定数据来源。
	SourceID string
}

type recordFile struct {
	path     string
	fileBase string
	mode     os.FileMode
	size     int64
}

// IsInstalled 判断 BetterGI 中是否已安装提瓦特记事本脚本。
func IsInstalled(betterGIAddress string) bool {
	scriptDir, err := scriptDirectory(betterGIAddress)
	if err != nil {
		return false
	}

	info, err := os.Stat(scriptDir)
	return err == nil && info.IsDir()
}

// List 读取提瓦特记事本 record 目录下所有账号的 TXT 记录。
func List(betterGIAddress string) ([]Record, error) {
	return listRecords(betterGIAddress, "")
}

// ListSource 按服务端列举的记录标识读取一个文件，找不到时不会回退到其他来源。
func ListSource(betterGIAddress, sourceID string) ([]Record, error) {
	if sourceID == "" {
		return nil, errors.New("提瓦特记事本记录标识不能为空")
	}
	return listRecords(betterGIAddress, sourceID)
}

// Sources 枚举可选择的文件标识，目录展示无需逐个解析文件内容。
func Sources(betterGIAddress string) ([]string, error) {
	files, err := listRecordFiles(betterGIAddress, "")
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(files))
	for _, file := range files {
		if source := normalizeFileBase(file.fileBase); source != "" {
			sources = append(sources, source)
		}
	}
	return sources, nil
}

// listRecords 复用统一解析和文件边界检查，指定来源时仅打开匹配的普通文件。
func listRecords(betterGIAddress, sourceID string) ([]Record, error) {
	files, err := listRecordFiles(betterGIAddress, sourceID)
	if err != nil {
		return nil, err
	}
	if sourceID != "" && len(files) != 1 {
		return nil, errors.New("提瓦特记事本记录不存在或名称不唯一，请刷新来源列表")
	}

	records := make([]Record, 0)
	for _, file := range files {
		content, err := readRecordFile(file.path)
		if err != nil {
			return nil, err
		}

		fileRecords, err := parseRecords(bytes.NewReader(content), file.fileBase, sourceID != "")
		if err != nil {
			return nil, fmt.Errorf("解析提瓦特记事本记录 %s 失败: %w", filepath.Base(file.path), err)
		}
		records = append(records, fileRecords...)
	}

	return records, nil
}

// Parse 解析单个账号文件，并将文件名与材料名直接拼接为记录名称。
func Parse(r io.Reader, fileBase string) ([]Record, error) {
	return parseRecords(r, fileBase, false)
}

// parseRecords 对固定来源保留最新识别失败行的时间与材料名；历史统计仍只接收有效数量。
func parseRecords(r io.Reader, fileBase string, includeUnknown bool) ([]Record, error) {
	fileBase = normalizeFileBase(fileBase)
	if fileBase == "" {
		return nil, errors.New("提瓦特记事本记录缺少文件标识")
	}
	records := make([]Record, 0)
	currentTime := ""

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

		// 形似时间戳但日期无效时也要切断当前块，防止后续材料串入上一块。
		if timestampLinePattern.MatchString(line) {
			currentTime = ""
			if recordTime, ok := parseTimestamp(line); ok {
				currentTime = recordTime.Format(outputTimeLayout)
			}
			continue
		}

		if currentTime == "" {
			continue
		}

		materialName, number, ok := parseMaterialLine(line)
		if !ok && (!includeUnknown || materialName == "") {
			continue
		}
		firstChar := strings.SplitN(fileBase, "", 2)[0]
		records = append(records, Record{
			Data:     currentTime,
			Cl:       firstChar + "-" + materialName,
			Num:      number,
			SourceID: fileBase,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取提瓦特记事本记录失败: %w", err)
	}

	return records, nil
}

// Delete 清理所有账号记录文件，每个文件固定保留最近三个完整时间块。
func Delete(betterGIAddress string) error {
	return KeepLatest(betterGIAddress, retainedBlocks)
}

// KeepLatest 将每个账号 TXT 裁剪为最后 keep 个完整时间块。
func KeepLatest(betterGIAddress string, keep int) error {
	if keep <= 0 {
		return fmt.Errorf("保留记录数量必须大于 0")
	}

	files, err := listRecordFiles(betterGIAddress, "")
	if err != nil {
		return err
	}

	// 清理前检查所有文件大小，避免在遇到超限文件前已改写部分记录。
	for _, file := range files {
		if file.size > maxRecordFileSize {
			return fmt.Errorf("提瓦特记事本记录文件 %s 超过 %d MiB", filepath.Base(file.path), maxRecordFileSize>>20)
		}
	}

	for _, file := range files {
		content, err := readRecordFile(file.path)
		if err != nil {
			return err
		}

		blockOffsets, err := findTimestampBlockOffsets(content)
		if err != nil {
			return fmt.Errorf("分析提瓦特记事本记录 %s 失败: %w", filepath.Base(file.path), err)
		}

		// 没有有效时间块时不重写文件，避免误删无法识别的原始内容。
		if len(blockOffsets) == 0 || len(blockOffsets) <= keep {
			continue
		}

		start := blockOffsets[len(blockOffsets)-keep]
		retained := append([]byte(nil), content[start:]...)
		if bytes.HasPrefix(content, utf8BOM) && !bytes.HasPrefix(retained, utf8BOM) {
			retained = append(append([]byte(nil), utf8BOM...), retained...)
		}

		if err := writeFileAtomically(file.path, retained, file.mode); err != nil {
			return fmt.Errorf("清理提瓦特记事本记录 %s 失败: %w", filepath.Base(file.path), err)
		}
	}

	return nil
}

func scriptDirectory(betterGIAddress string) (string, error) {
	root := strings.TrimSpace(betterGIAddress)
	if root == "" || !filepath.IsAbs(root) {
		return "", errInvalidBetterGIAddress
	}

	return bgipath.ResolveBetterGIUserSubpath(filepath.Clean(root), "JsScript", scriptDirectoryName)
}

func listRecordFiles(betterGIAddress, sourceID string) ([]recordFile, error) {
	scriptDir, err := scriptDirectory(betterGIAddress)
	if err != nil {
		return nil, err
	}

	scriptInfo, err := os.Stat(scriptDir)
	if err != nil {
		return nil, fmt.Errorf("读取提瓦特记事本脚本目录失败: %w", err)
	}
	if !scriptInfo.IsDir() {
		return nil, fmt.Errorf("提瓦特记事本脚本路径不是目录: %s", scriptDir)
	}

	recordDir := filepath.Join(scriptDir, recordDirectoryName)
	entries, err := os.ReadDir(recordDir)
	if err != nil {
		return nil, fmt.Errorf("读取提瓦特记事本记录目录失败: %w", err)
	}

	files := make([]recordFile, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), recordFileExtension) {
			continue
		}
		// 只匹配目录项派生的标识，用户提交的记录名不会参与路径拼接。
		fileBase := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if sourceID != "" && normalizeFileBase(fileBase) != sourceID {
			continue
		}
		path := filepath.Join(recordDir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("读取提瓦特记事本记录文件信息失败: %w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if len(files) >= maxRecordFiles {
			return nil, fmt.Errorf("提瓦特记事本 TXT 文件数量超过上限 %d", maxRecordFiles)
		}

		files = append(files, recordFile{
			path:     path,
			fileBase: fileBase,
			mode:     info.Mode().Perm(),
			size:     info.Size(),
		})
	}

	return files, nil
}

func readRecordFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开提瓦特记事本记录 %s 失败: %w", filepath.Base(path), err)
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxRecordFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取提瓦特记事本记录 %s 失败: %w", filepath.Base(path), err)
	}
	if len(content) > maxRecordFileSize {
		return nil, fmt.Errorf("提瓦特记事本记录文件 %s 读取时超过 %d MiB", filepath.Base(path), maxRecordFileSize>>20)
	}

	return content, nil
}

func normalizeFileBase(fileBase string) string {
	fileBase = strings.TrimSpace(fileBase)
	if fileBase == "" {
		return ""
	}
	fileBase = strings.TrimSpace(filepath.Base(fileBase))
	extension := filepath.Ext(fileBase)
	if strings.EqualFold(extension, recordFileExtension) {
		fileBase = strings.TrimSuffix(fileBase, extension)
	}
	return strings.TrimSpace(fileBase)
}

func normalizeLine(line string) string {
	line = strings.TrimSpace(line)
	return strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
}

func parseTimestamp(line string) (time.Time, bool) {
	recordTime, err := time.Parse(inputTimeLayout, line)
	return recordTime, err == nil
}

func parseMaterialLine(line string) (string, string, bool) {
	if !strings.HasPrefix(line, materialLinePrefix) {
		return "", "", false
	}

	payload := strings.TrimSpace(strings.TrimPrefix(line, materialLinePrefix))
	separator := strings.LastIndex(payload, "-")
	if separator <= 0 {
		return "", "", false
	}

	materialName := strings.TrimSpace(payload[:separator])
	number := strings.TrimSpace(payload[separator+1:])
	if materialName == "" || !isUnsignedInteger(number) {
		return materialName, "", false
	}

	return materialName, number, true
}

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

func findTimestampBlockOffsets(content []byte) ([]int, error) {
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
		if timestampLinePattern.MatchString(line) {
			if _, ok := parseTimestamp(line); ok {
				offsets = append(offsets, lineStart)
			}
		}

		lineStart = nextLineStart
	}

	return offsets, nil
}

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
