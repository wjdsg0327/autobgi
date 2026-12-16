package ActivitySwitchNotice

import (
	"auto-bgi/bgipath"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"auto-bgi/config"
)

const (
	// 脚本目录名必须与 BetterGI 中的 ActivitySwitchNotice 保持一致。
	scriptDirectoryName = "ActivitySwitchNotice"
	// 识别结果文件由脚本固定覆盖写入，不能把旧结果和本次结果混合。
	recognitionResultFileName = "recognition-result.json"
	// 限制识别结果文件大小，避免异常文件占用过多内存。
	maxRecognitionResultSize int64 = 4 << 20
)

var (
	// 根目录错误单独暴露给路由层，用于返回可操作的参数提示。
	errInvalidBetterGIAddress = errors.New("BetterGI 地址必须是非空绝对路径")
)

// RecognitionSection 描述 ActivitySwitchNotice 某个识别分段的状态和数据。
// Data 使用 RawMessage 保留 null、数字和对象的原始语义，前端不能把未知值当成零。
type RecognitionSection struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
	Reason string          `json:"reason,omitempty"`
}

// RecognitionResult 描述脚本最近一次运行的完整识别快照。
type RecognitionResult struct {
	SchemaVersion int                           `json:"schemaVersion"`
	RunID         string                        `json:"runId"`
	StartedAt     string                        `json:"startedAt"`
	UpdatedAt     string                        `json:"updatedAt"`
	FinishedAt    *string                       `json:"finishedAt"`
	Status        string                        `json:"status"`
	Stage         string                        `json:"stage"`
	Error         string                        `json:"error,omitempty"`
	Sections      map[string]RecognitionSection `json:"sections"`
}

// RecordsResponse 是页面读取接口返回的快照容器。
type RecordsResponse struct {
	ServerNow     time.Time         `json:"serverNow"`
	FileUpdatedAt time.Time         `json:"fileUpdatedAt"`
	Result        RecognitionResult `json:"result"`
}

// recognitionResultPath 根据当前配置计算脚本识别结果文件路径。
func recognitionResultPath(betterGIAddress string) (string, error) {
	root := strings.TrimSpace(betterGIAddress)
	if root == "" || !filepath.IsAbs(root) {
		return "", errInvalidBetterGIAddress
	}

	scriptDirectory, err := bgipath.ResolveBetterGIUserSubpath(filepath.Clean(root), "JsScript", scriptDirectoryName)
	if err != nil {
		return "", err
	}
	return filepath.Join(scriptDirectory, recognitionResultFileName), nil
}

// LoadRecords 读取当前配置 BetterGI 下脚本最近一次识别结果。
func LoadRecords() (RecordsResponse, error) {
	return LoadRecordsFromRoot(config.Cfg.BetterGIAddress)
}

// LoadRecordsFromRoot 允许测试和调用方显式传入 BetterGI 根目录。
func LoadRecordsFromRoot(betterGIAddress string) (RecordsResponse, error) {
	resultPath, err := recognitionResultPath(betterGIAddress)
	if err != nil {
		return RecordsResponse{}, err
	}

	fileInfo, err := os.Lstat(resultPath)
	if err != nil {
		return RecordsResponse{}, fmt.Errorf("读取活动切换通知识别结果失败: %w", err)
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
		return RecordsResponse{}, fmt.Errorf("活动切换通知识别结果不是普通文件")
	}
	if fileInfo.Size() > maxRecognitionResultSize {
		return RecordsResponse{}, fmt.Errorf("活动切换通知识别结果超过 %d MiB", maxRecognitionResultSize>>20)
	}

	file, err := os.Open(resultPath)
	if err != nil {
		return RecordsResponse{}, fmt.Errorf("打开活动切换通知识别结果失败: %w", err)
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxRecognitionResultSize+1))
	if err != nil {
		return RecordsResponse{}, fmt.Errorf("读取活动切换通知识别结果失败: %w", err)
	}
	if int64(len(content)) > maxRecognitionResultSize {
		return RecordsResponse{}, fmt.Errorf("活动切换通知识别结果读取时超过 %d MiB", maxRecognitionResultSize>>20)
	}

	result, err := parseRecognitionResult(content)
	if err != nil {
		return RecordsResponse{}, fmt.Errorf("解析活动切换通知识别结果失败: %w", err)
	}

	return RecordsResponse{
		ServerNow:     time.Now(),
		FileUpdatedAt: fileInfo.ModTime(),
		Result:        result,
	}, nil
}

// parseRecognitionResult 解析并校验顶层 JSON，拒绝尾随内容和非对象结果。
func parseRecognitionResult(content []byte) (RecognitionResult, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))

	var result RecognitionResult
	if err := decoder.Decode(&result); err != nil {
		return RecognitionResult{}, err
	}

	var trailing interface{}
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return RecognitionResult{}, errors.New("识别结果包含多段 JSON 内容")
		}
		return RecognitionResult{}, fmt.Errorf("识别结果尾随内容无效: %w", err)
	}
	if result.Sections == nil {
		result.Sections = make(map[string]RecognitionSection)
	}

	return result, nil
}

// IsInvalidBetterGIAddress 判断是否为 BetterGI 根目录配置错误。
func IsInvalidBetterGIAddress(err error) bool {
	return errors.Is(err, errInvalidBetterGIAddress)
}

// IsResultNotFound 判断是否为脚本尚未生成识别结果。
func IsResultNotFound(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
