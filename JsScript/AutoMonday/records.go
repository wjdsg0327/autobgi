package AutoMonday

import (
	"auto-bgi/bgipath"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"auto-bgi/config"
)

const (
	recordFileExtension = ".txt"
	accountFileSuffix   = "_cd"
	maxRecordFiles      = 100
	maxRecordFileSize   = 2 << 20
	maxRecordLines      = 5000
)

var errInvalidBetterGIAddress = errors.New("BetterGI address must be a non-empty absolute path")

type Task struct {
	Name    string    `json:"name"`
	ReadyAt time.Time `json:"readyAt"`
}

type Account struct {
	Account   string    `json:"account"`
	FileName  string    `json:"fileName"`
	UpdatedAt time.Time `json:"updatedAt"`
	Tasks     []Task    `json:"tasks"`
}

type Warning struct {
	FileName string `json:"fileName"`
	Line     int    `json:"line,omitempty"`
	Message  string `json:"message"`
}

type RecordsResponse struct {
	ServerNow time.Time `json:"serverNow"`
	Accounts  []Account `json:"accounts"`
	Warnings  []Warning `json:"warnings"`
}

func recordsDirectory() (string, error) {
	return recordsDirectoryFromRoot(config.Cfg.BetterGIAddress)
}

func recordsDirectoryFromRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" || !filepath.IsAbs(root) {
		return "", errInvalidBetterGIAddress
	}

	return bgipath.ResolveBetterGIUserSubpath(filepath.Clean(root), "JsScript", "AutoMonday", "record")
}

func LoadRecords() (RecordsResponse, error) {
	recordDir, err := recordsDirectory()
	if err != nil {
		return RecordsResponse{}, err
	}

	response, err := loadRecords(recordDir, time.Time{})
	if err != nil {
		return response, err
	}
	response.ServerNow = time.Now()
	return response, nil
}

func loadRecords(recordDir string, serverNow time.Time) (RecordsResponse, error) {
	response := RecordsResponse{
		ServerNow: serverNow,
		Accounts:  make([]Account, 0),
		Warnings:  make([]Warning, 0),
	}

	entries, err := os.ReadDir(recordDir)
	if err != nil {
		return response, err
	}

	recordFileCount := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), recordFileExtension) {
			continue
		}
		if recordFileCount >= maxRecordFiles {
			response.Warnings = append(response.Warnings, Warning{
				FileName: entry.Name(),
				Message:  fmt.Sprintf("TXT 文件数量超过 %d 个，后续文件已忽略", maxRecordFiles),
			})
			break
		}
		recordFileCount++

		account, warnings := readAccountFile(recordDir, entry.Name())
		response.Warnings = append(response.Warnings, warnings...)
		if account == nil {
			continue
		}

		response.Accounts = append(response.Accounts, *account)
	}

	sort.SliceStable(response.Accounts, func(i, j int) bool {
		if response.Accounts[i].Account != response.Accounts[j].Account {
			return response.Accounts[i].Account < response.Accounts[j].Account
		}
		return response.Accounts[i].FileName < response.Accounts[j].FileName
	})
	sort.SliceStable(response.Warnings, func(i, j int) bool {
		if response.Warnings[i].FileName != response.Warnings[j].FileName {
			return response.Warnings[i].FileName < response.Warnings[j].FileName
		}
		return response.Warnings[i].Line < response.Warnings[j].Line
	})

	return response, nil
}

func readAccountFile(recordDir, fileName string) (*Account, []Warning) {
	accountName := accountNameFromFile(fileName)
	if accountName == "" {
		return nil, []Warning{{FileName: fileName, Message: "无法从文件名识别账号，已忽略"}}
	}

	account := Account{
		Account:  accountName,
		FileName: fileName,
		Tasks:    make([]Task, 0),
	}
	warnings := make([]Warning, 0)
	filePath := filepath.Join(recordDir, fileName)

	fileInfo, err := os.Lstat(filePath)
	if err != nil {
		warnings = append(warnings, Warning{FileName: fileName, Message: fmt.Sprintf("读取文件信息失败: %v", err)})
		return nil, warnings
	}
	if !fileInfo.Mode().IsRegular() {
		warnings = append(warnings, Warning{FileName: fileName, Message: "已忽略链接或非常规文件"})
		return nil, warnings
	}
	if fileInfo.Size() > maxRecordFileSize {
		warnings = append(warnings, Warning{
			FileName: fileName,
			Message:  fmt.Sprintf("文件超过 %d MiB，已忽略", maxRecordFileSize>>20),
		})
		return nil, warnings
	}

	file, err := os.Open(filePath)
	if err != nil {
		warnings = append(warnings, Warning{FileName: fileName, Message: fmt.Sprintf("打开文件失败: %v", err)})
		return nil, warnings
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxRecordFileSize+1))
	if err != nil {
		warnings = append(warnings, Warning{FileName: fileName, Message: fmt.Sprintf("读取文件失败: %v", err)})
		return nil, warnings
	}
	if len(content) > maxRecordFileSize {
		warnings = append(warnings, Warning{FileName: fileName, Message: "文件读取过程中超过大小限制，已忽略"})
		return nil, warnings
	}
	account.UpdatedAt = fileInfo.ModTime()

	lines := strings.Split(strings.TrimPrefix(string(content), "\uFEFF"), "\n")
	for index, rawLine := range lines {
		if index >= maxRecordLines {
			warnings = append(warnings, Warning{
				FileName: fileName,
				Line:     index + 1,
				Message:  fmt.Sprintf("记录超过 %d 行，后续内容已忽略", maxRecordLines),
			})
			break
		}
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\uFEFF"))
		if line == "" {
			continue
		}

		name, readyAtText, found := strings.Cut(line, "::")
		name = strings.TrimSpace(name)
		readyAtText = strings.TrimSpace(readyAtText)
		if !found || name == "" || readyAtText == "" {
			warnings = append(warnings, Warning{
				FileName: fileName,
				Line:     index + 1,
				Message:  "记录格式无效，应为 任务名::RFC3339时间",
			})
			continue
		}

		readyAt, err := time.Parse(time.RFC3339Nano, readyAtText)
		if err != nil {
			warnings = append(warnings, Warning{
				FileName: fileName,
				Line:     index + 1,
				Message:  fmt.Sprintf("无法解析就绪时间: %v", err),
			})
			continue
		}

		account.Tasks = append(account.Tasks, Task{Name: name, ReadyAt: readyAt})
	}

	sort.SliceStable(account.Tasks, func(i, j int) bool {
		if !account.Tasks[i].ReadyAt.Equal(account.Tasks[j].ReadyAt) {
			return account.Tasks[i].ReadyAt.Before(account.Tasks[j].ReadyAt)
		}
		return account.Tasks[i].Name < account.Tasks[j].Name
	})

	return &account, warnings
}

func accountNameFromFile(fileName string) string {
	extension := filepath.Ext(fileName)
	name := strings.TrimSpace(strings.TrimSuffix(fileName, extension))
	if len(name) >= len(accountFileSuffix) && strings.EqualFold(name[len(name)-len(accountFileSuffix):], accountFileSuffix) {
		name = strings.TrimSpace(name[:len(name)-len(accountFileSuffix)])
	}
	return name
}

func isRecordsDirectoryMissing(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}

func isInvalidBetterGIAddress(err error) bool {
	return errors.Is(err, errInvalidBetterGIAddress)
}
