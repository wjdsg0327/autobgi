package bgiStatus

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 默认账号沿用脚本既有文件名，纯文件解析逻辑不依赖配置初始化或 Web 框架。
const defaultEatStatisticsAccount = "默认账户"

// 账号错误供接口区分参数错误、文件缺失与其他读取失败。
var (
	errEatStatisticsInvalidAccount  = errors.New("吃药统计账号参数不合法")
	errEatStatisticsAccountNotFound = errors.New("吃药统计账号不存在")
	// 先识别完整时间，再分离末尾库存，避免日期及药品名中的连字符被错误切分。
	eatStatisticsLinePattern = regexp.MustCompile(`^(?:时间[:：]\s*)?(\d{4}[-/]\d{1,2}[-/]\d{1,2}\s+\d{1,2}:\d{2}:\d{2})\s*-\s*(.+?)\s*-\s*(-?\d+)\s*$`)
)

// EatStatistics 保持旧接口的字段名称，Count 表示该时刻的库存快照。
type EatStatistics struct {
	Time  string
	Name  string
	Count int
}

// validEatStatisticsAccount 仅允许单个 Windows 文件名，阻止目录穿越和特殊路径。
func validEatStatisticsAccount(account string) bool {
	if strings.TrimSpace(account) == "" || account == "." || account == ".." || !utf8.ValidString(account) {
		return false
	}
	return !strings.ContainsAny(account, `\/:*?"<>|`) && !strings.ContainsFunc(account, unicode.IsControl)
}

// listEatStatisticsAccounts 只枚举 assets 顶层普通文本文件，账号名称不包含扩展名。
func listEatStatisticsAccounts(directory string) ([]string, map[string]string, error) {
	accounts := make([]string, 0)
	files := make(map[string]string)
	// Windows 可能把非目录的 ReadDir 错误标为路径不存在，先确认真实目录类型。
	directoryInfo, err := os.Stat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return accounts, files, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("检查账号目录: %w", err)
	}
	if !directoryInfo.IsDir() {
		return nil, nil, errors.New("账号目录路径不是文件夹")
	}
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return accounts, files, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("读取账号目录: %w", err)
	}

	// 拒绝符号链接和目录，记录枚举出的真实文件名，不根据请求拼接任意路径。
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || !strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		info, infoErr := entry.Info()
		if errors.Is(infoErr, os.ErrNotExist) {
			continue
		}
		if infoErr != nil {
			return nil, nil, fmt.Errorf("读取账号文件信息: %w", infoErr)
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if !info.Mode().IsRegular() || !validEatStatisticsAccount(name) {
			continue
		}
		// 大小写扩展名可能在区分大小写的文件系统并存，同名账号仅保留首次枚举的文件。
		if _, exists := files[name]; exists {
			continue
		}
		accounts = append(accounts, name)
		files[name] = filepath.Join(directory, entry.Name())
	}

	// 默认账户优先，其余账号使用稳定的名称顺序，供页面直接选择首项作为回退。
	sort.Slice(accounts, func(i, j int) bool {
		if accounts[i] == defaultEatStatisticsAccount {
			return accounts[j] != defaultEatStatisticsAccount
		}
		if accounts[j] == defaultEatStatisticsAccount {
			return false
		}
		return accounts[i] < accounts[j]
	})
	return accounts, files, nil
}

// readEatStatisticsAccount 只打开已枚举账号，默认文件缺失返回空数据，显式账号缺失报错。
func readEatStatisticsAccount(directory, account string, explicit bool, onBadLine func(int, error)) (map[string][]EatStatistics, error) {
	if !validEatStatisticsAccount(account) {
		return nil, errEatStatisticsInvalidAccount
	}
	_, files, err := listEatStatisticsAccounts(directory)
	if err != nil {
		return nil, err
	}
	path, exists := files[account]
	if !exists {
		return missingEatStatisticsAccount(explicit)
	}

	// 打开前再次检查文件类型，处理账号删除及枚举后被换成符号链接的情况。
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return missingEatStatisticsAccount(explicit)
	}
	if err != nil {
		return nil, fmt.Errorf("检查账号文件: %w", err)
	}
	if !info.Mode().IsRegular() {
		return missingEatStatisticsAccount(explicit)
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return missingEatStatisticsAccount(explicit)
	}
	if err != nil {
		return nil, fmt.Errorf("打开账号文件: %w", err)
	}
	defer file.Close()

	// 校验打开的文件与检查时相同，防止检查与打开之间替换文件导致读取其他路径。
	openedInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("检查已打开账号文件: %w", err)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) {
		return nil, errors.New("账号文件在读取前已被替换，请重试")
	}
	return parseEatStatistics(file, onBadLine)
}

// missingEatStatisticsAccount 集中保持旧默认接口与显式账号查询各自的缺失语义。
func missingEatStatisticsAccount(explicit bool) (map[string][]EatStatistics, error) {
	if explicit {
		return nil, errEatStatisticsAccountNotFound
	}
	return make(map[string][]EatStatistics), nil
}

// parseEatStatistics 保留文件原始记录顺序，忽略空行并报告损坏行及底层扫描错误。
func parseEatStatistics(reader io.Reader, onBadLine func(int, error)) (map[string][]EatStatistics, error) {
	data := make(map[string][]EatStatistics)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(scanner.Text()), "\uFEFF"))
		if line == "" {
			continue
		}
		date, record, err := parseEatStatisticsLine(line)
		if err != nil {
			if onBadLine != nil {
				onBadLine(lineNumber, err)
			}
			continue
		}
		data[date] = append(data[date], record)
	}

	// 扫描中断时拒绝返回部分结果，避免把读取失败误认为账号数据完整。
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("扫描吃药统计文件: %w", err)
	}
	return data, nil
}

// parseEatStatisticsLine 将不同日期格式统一到同一自然日，并拒绝负数、溢出和无效时间。
func parseEatStatisticsLine(line string) (string, EatStatistics, error) {
	parts := eatStatisticsLinePattern.FindStringSubmatch(line)
	if len(parts) != 4 {
		return "", EatStatistics{}, errors.New("记录格式不正确")
	}
	timeText := strings.Join(strings.Fields(strings.ReplaceAll(parts[1], "/", "-")), " ")
	parsedTime, err := time.ParseInLocation("2006-1-2 15:04:05", timeText, time.Local)
	if err != nil {
		return "", EatStatistics{}, errors.New("记录时间不合法")
	}
	name := strings.TrimSpace(parts[2])
	count, err := strconv.Atoi(parts[3])
	if name == "" || err != nil || count < 0 {
		return "", EatStatistics{}, errors.New("药品名称或库存数量不合法")
	}
	return parsedTime.Format("2006-01-02"), EatStatistics{
		Time:  parsedTime.Format("2006-01-02 15:04:05"),
		Name:  name,
		Count: count,
	}, nil
}
