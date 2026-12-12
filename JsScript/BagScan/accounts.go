package BagScan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 账户错误供接口区分无效参数和账户记录已经被移除的情况。
var (
	ErrInvalidAccount  = errors.New("背包扫描账户参数不合法")
	ErrAccountNotFound = errors.New("背包扫描账户不存在，请刷新账户列表")
)

// Account 使用目录名作为账户标识，空标识专门代表旧版根目录记录。
type Account struct {
	Account string `json:"account"`
	Label   string `json:"label"`
}

// Accounts 只枚举根目录和一层账户目录中确实存在普通记录文件的账户。
func Accounts(betterGIAddress string) ([]Account, error) {
	accounts := make([]Account, 0)
	recordDir, err := recordDirectory(betterGIAddress)
	if errors.Is(err, os.ErrNotExist) {
		return accounts, nil
	}
	if err != nil {
		return nil, err
	}
	if hasRecordFile(recordDir) {
		accounts = append(accounts, Account{Account: "", Label: "未命名账户（根目录）"})
	}
	entries, err := os.ReadDir(recordDir)
	if err != nil {
		return nil, fmt.Errorf("读取背包扫描账户目录失败: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !validAccount(entry.Name()) {
			continue
		}
		directory := filepath.Join(recordDir, entry.Name())
		if _, err := checkedAccountDirectory(recordDir, directory); err != nil || !hasRecordFile(directory) {
			continue
		}
		accounts = append(accounts, Account{Account: entry.Name(), Label: entry.Name()})
	}
	// 旧版根账户优先，其次脚本默认账户，其余账户按目录名称稳定排序。
	sort.Slice(accounts, func(i, j int) bool {
		left, right := accountPriority(accounts[i].Account), accountPriority(accounts[j].Account)
		if left != right {
			return left < right
		}
		return accounts[i].Account < accounts[j].Account
	})
	return accounts, nil
}

// DefaultAccount 返回稳定默认账户，无记录时返回 nil，根账户返回指向空字符串的指针。
func DefaultAccount(accounts []Account) *string {
	if len(accounts) == 0 {
		return nil
	}
	account := accounts[0].Account
	return &account
}

// accountPriority 保持账户列表和无参数读取采用相同的默认顺序。
func accountPriority(account string) int {
	switch account {
	case "":
		return 0
	case "默认账户":
		return 1
	default:
		return 2
	}
}

// validAccount 拒绝特殊路径和 Windows 文件名别名，空字符串保留为根账户标识。
func validAccount(account string) bool {
	return utf8.ValidString(account) && account != "." && account != ".." &&
		strings.TrimSpace(account) == account && !strings.HasSuffix(account, ".") &&
		!strings.ContainsAny(account, `\/:*?"<>|`) && !strings.ContainsFunc(account, unicode.IsControl)
}

// hasRecordFile 仅把普通扫描文本视为账户记录，调试文件夹和链接不会成为账户。
func hasRecordFile(directory string) bool {
	for _, name := range []string{historyRecordName, latestRecordName} {
		if info, err := os.Lstat(filepath.Join(directory, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// accountRecordDirectory 只接受已枚举的账户，显式账户缺失时禁止回退其他用户。
func accountRecordDirectory(betterGIAddress, account string) (string, error) {
	if !validAccount(account) {
		return "", ErrInvalidAccount
	}
	accounts, err := Accounts(betterGIAddress)
	if err != nil {
		return "", err
	}
	for _, candidate := range accounts {
		if candidate.Account != account {
			continue
		}
		recordDir, err := recordDirectory(betterGIAddress)
		if err != nil {
			return "", err
		}
		directory := recordDir
		if account != "" {
			directory = filepath.Join(recordDir, account)
		}
		return checkedAccountDirectory(recordDir, directory)
	}
	return "", ErrAccountNotFound
}

// checkedAccountDirectory 再次检查链接与实际路径边界，防止账户目录逃逸记录根目录。
func checkedAccountDirectory(recordDir, directory string) (string, error) {
	info, err := os.Lstat(directory)
	if err != nil {
		return "", fmt.Errorf("检查背包扫描账户目录失败: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrInvalidAccount
	}
	resolvedRoot, err := filepath.EvalSymlinks(recordDir)
	if err != nil {
		return "", fmt.Errorf("解析背包扫描记录根目录失败: %w", err)
	}
	resolvedDirectory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", fmt.Errorf("解析背包扫描账户目录失败: %w", err)
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedDirectory)
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrInvalidAccount
	}
	return directory, nil
}
