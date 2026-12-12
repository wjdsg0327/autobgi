package MysSignIn

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"auto-bgi/autoLog"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const runnerResultPrefix = "__ABGI_MYS_RESULT__"

//go:embed mihoyo_account_runner.py
var embeddedAccountRunner []byte

type ExecutionResult struct {
	Status  string
	Summary string
	Output  string
}

type AccountRunner interface {
	Run(context.Context, accountRecord) ExecutionResult
}

type pythonRunner struct {
	toolDir   string
	python    string
	runner    string
	available bool
	writeOnce sync.Once
	writeErr  error
}

type runnerMarker struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
}

var secretPattern = regexp.MustCompile(`(?i)((?:"|')?(?:cookie_token(?:_v2)?|stoken(?:_v2)?|ltoken(?:_v2)?|login_ticket(?:_v2)?|game_token|combo_token)(?:"|')?\s*(?:=|:)\s*(?:"|')?)([^;\s,"'}]+)`)

func newPythonRunner(toolDir string) (*pythonRunner, error) {
	candidates := []string{
		filepath.Join(toolDir, "venv", "Scripts", "python.exe"),
		filepath.Join(toolDir, "venv", "python.exe"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return &pythonRunner{toolDir: toolDir, python: candidate, runner: filepath.Join(toolDir, ".abgi_mihoyo_account_runner.py"), available: true}, nil
		}
	}
	// 开发目录缺少内置虚拟环境时仍保留账户管理；真正签到时按账户返回执行环境不可用。
	return &pythonRunner{toolDir: toolDir, python: candidates[0], runner: filepath.Join(toolDir, ".abgi_mihoyo_account_runner.py")}, nil
}

func (r *pythonRunner) prepare() error {
	r.writeOnce.Do(func() {
		existing, err := os.ReadFile(r.runner)
		if err == nil && bytes.Equal(existing, embeddedAccountRunner) {
			return
		}
		if err != nil && !os.IsNotExist(err) {
			r.writeErr = fmt.Errorf("读取米游社执行器失败: %w", err)
			return
		}
		if err := os.WriteFile(r.runner, embeddedAccountRunner, 0600); err != nil {
			r.writeErr = fmt.Errorf("写入米游社执行器失败: %w", err)
		}
	})
	return r.writeErr
}

func decodeOutput(data []byte) string {
	if utf8.Valid(data) {
		return strings.TrimSpace(string(data))
	}
	decoded, err := io.ReadAll(transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder()))
	if err != nil {
		return strings.TrimSpace(string(data))
	}
	return strings.TrimSpace(string(decoded))
}

func redactSecrets(value string) string {
	return secretPattern.ReplaceAllString(value, "$1***")
}

func collectPipe(reader io.Reader, lines chan<- string, waitGroup *sync.WaitGroup) {
	defer waitGroup.Done()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if line := decodeOutput(scanner.Bytes()); line != "" {
			lines <- line
		}
	}
	if err := scanner.Err(); err != nil {
		lines <- "读取签到进程输出失败: " + err.Error()
	}
}

func statusFromRunner(code int) string {
	switch code {
	case 0:
		return StatusSuccess
	case 2:
		return StatusPartial
	case 3:
		return StatusCaptcha
	default:
		return StatusFailed
	}
}

func (r *pythonRunner) Run(ctx context.Context, account accountRecord) ExecutionResult {
	if !r.available {
		return ExecutionResult{Status: StatusFailed, Summary: "签到执行环境不可用，请安装 MihoyoBBSTools 及其 Python 环境", Output: "签到执行环境不可用"}
	}
	if err := r.prepare(); err != nil {
		return ExecutionResult{Status: StatusFailed, Summary: err.Error(), Output: err.Error()}
	}
	command := exec.CommandContext(ctx, r.python, r.runner, r.toolDir, account.ConfigPath)
	command.Dir = r.toolDir
	command.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return ExecutionResult{Status: StatusFailed, Summary: err.Error(), Output: err.Error()}
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return ExecutionResult{Status: StatusFailed, Summary: err.Error(), Output: err.Error()}
	}
	if err := command.Start(); err != nil {
		return ExecutionResult{Status: StatusFailed, Summary: err.Error(), Output: err.Error()}
	}

	lineChannel := make(chan string, 32)
	var pipeWait sync.WaitGroup
	pipeWait.Add(2)
	go collectPipe(stdout, lineChannel, &pipeWait)
	go collectPipe(stderr, lineChannel, &pipeWait)
	go func() {
		pipeWait.Wait()
		close(lineChannel)
	}()

	marker := runnerMarker{Status: 1}
	markerFound := false
	output := make([]string, 0, 64)
	for line := range lineChannel {
		if strings.HasPrefix(line, runnerResultPrefix) {
			if json.Unmarshal([]byte(strings.TrimPrefix(line, runnerResultPrefix)), &marker) == nil {
				markerFound = true
			}
			continue
		}
		redacted := redactSecrets(line)
		output = append(output, redacted)
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("MysSignIn[%s]: %s", account.Name, redacted)
		}
	}
	waitErr := command.Wait()
	joined := strings.Join(output, "\n")
	if ctx.Err() != nil {
		return ExecutionResult{Status: StatusInterrupted, Summary: ctx.Err().Error(), Output: joined}
	}
	if waitErr != nil || !markerFound {
		summary := "签到执行器未返回有效结果"
		if waitErr != nil && !errors.Is(waitErr, context.Canceled) {
			summary = waitErr.Error()
		}
		return ExecutionResult{Status: StatusFailed, Summary: summary, Output: joined}
	}
	return ExecutionResult{Status: statusFromRunner(marker.Status), Summary: redactSecrets(marker.Message), Output: joined}
}
