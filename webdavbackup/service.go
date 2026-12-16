package webdavbackup

import (
	"auto-bgi/bgipath"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/studio-b12/gowebdav"
)

const defaultTimeout = 30 * time.Minute

// Client 定义 Service 使用的 WebDAV 操作接口，便于测试注入可控实现，
// 同时避免调用方直接依赖 gowebdav.Client。
type Client interface {
	Connect() error
	WriteStream(remotePath string, stream io.Reader, mode os.FileMode) error
	Rename(oldPath, newPath string, overwrite bool) error
	ReadStream(remotePath string) (io.ReadCloser, error)
}

type ClientFactory func(Config) (Client, error)
type ProcessChecker func(processName string) bool

// Options 提供测试替换点和部署相关的本地路径；BackupDir 为空时使用应用现有的 Users 相对目录。
type Options struct {
	ClientFactory  ClientFactory
	ProcessChecker ProcessChecker
	BackupDir      string
	Timeout        time.Duration
	Now            func() time.Time
}

// Service 串行执行上传和恢复操作。零值可以直接使用，注入依赖时应通过 NewService 创建。
type Service struct {
	operationMu sync.Mutex

	clientFactory  ClientFactory
	processChecker ProcessChecker
	backupDir      string
	timeout        time.Duration
	now            func() time.Time

	rename    func(string, string) error
	removeAll func(string) error
}

type TestResult struct {
	Connected  bool   `json:"connected"`
	RemotePath string `json:"remotePath"`
}

type UploadResult struct {
	RemotePath  string `json:"remotePath"`
	LocalBackup string `json:"localBackup"`
	Bytes       int64  `json:"bytes"`
}

type DownloadResult struct {
	RemotePath     string `json:"remotePath"`
	LocalBackup    string `json:"localBackup"`
	Bytes          int64  `json:"bytes"`
	Restored       bool   `json:"restored"`
	HadLocalBackup bool   `json:"hadLocalBackup"`
}

func NewService(options ...Options) *Service {
	var option Options
	if len(options) > 0 {
		option = options[0]
	}
	return &Service{
		clientFactory:  option.ClientFactory,
		processChecker: option.ProcessChecker,
		backupDir:      option.BackupDir,
		timeout:        option.Timeout,
		now:            option.Now,
		rename:         os.Rename,
		removeAll:      os.RemoveAll,
	}
}

var defaultService = NewService()

// DefaultService 返回包级辅助函数共用的进程内服务实例。
func DefaultService() *Service {
	return defaultService
}

func Test(ctx context.Context, config Config) error {
	return defaultService.Test(ctx, config)
}

func Upload(ctx context.Context, config Config, betterGIAddress string) (UploadResult, error) {
	return defaultService.Upload(ctx, config, betterGIAddress)
}

func Download(ctx context.Context, config Config, betterGIAddress string) (DownloadResult, error) {
	return defaultService.Download(ctx, config, betterGIAddress)
}

func Restore(ctx context.Context, config Config, betterGIAddress string) (DownloadResult, error) {
	return defaultService.Download(ctx, config, betterGIAddress)
}

func (service *Service) Test(ctx context.Context, config Config) error {
	_, err := service.TestConnection(ctx, config)
	return err
}

func (service *Service) TestConnection(ctx context.Context, config Config) (TestResult, error) {
	remotePath, err := RemoteFilePath(config)
	if err != nil {
		return TestResult{}, err
	}
	if err := contextError(ctx); err != nil {
		return TestResult{}, newError(KindRemote, "test WebDAV connection", err)
	}
	client, err := service.newClient(normalizedConfig(config))
	if err != nil {
		return TestResult{}, remoteOperationError("create WebDAV client", err, false)
	}
	if err := client.Connect(); err != nil {
		return TestResult{}, remoteOperationError("test WebDAV connection", err, false)
	}
	return TestResult{Connected: true, RemotePath: remotePath}, nil
}

func (service *Service) Upload(ctx context.Context, config Config, betterGIAddress string) (UploadResult, error) {
	remotePath, err := RemoteFilePath(config)
	if err != nil {
		return UploadResult{}, err
	}
	userPath, err := validateLocalRoot(betterGIAddress, true)
	if err != nil {
		return UploadResult{}, err
	}
	if !service.operationMu.TryLock() {
		return UploadResult{}, newError(KindBusy, "upload User backup", ErrBusy)
	}
	defer service.operationMu.Unlock()
	if err := contextError(ctx); err != nil {
		return UploadResult{}, newError(KindLocal, "upload User backup", err)
	}

	localBackup, err := service.nextBackupPath()
	if err != nil {
		return UploadResult{}, err
	}
	bytes, err := CreateUserArchive(userPath, localBackup)
	if err != nil {
		return UploadResult{}, err
	}

	client, err := service.newClient(normalizedConfig(config))
	if err != nil {
		return UploadResult{}, remoteOperationError("create WebDAV client", err, false)
	}
	archive, err := os.Open(localBackup)
	if err != nil {
		return UploadResult{}, newError(KindLocal, "open local User backup", err)
	}
	// 先完整上传到同目录临时文件，再通过 WebDAV MOVE 覆盖正式文件，避免留下半包。
	temporaryRemote := remoteTemporaryPath(remotePath, service.currentTime())
	writeErr := client.WriteStream(temporaryRemote, archive, 0600)
	closeErr := archive.Close()
	if errors.Is(closeErr, os.ErrClosed) {
		closeErr = nil // gowebdav 可能已经关闭可定位的请求体。
	}
	if err := errors.Join(writeErr, closeErr); err != nil {
		cleanupRemote(client, temporaryRemote)
		return UploadResult{}, remoteOperationError("upload temporary User.zip", err, false)
	}
	if err := contextError(ctx); err != nil {
		cleanupRemote(client, temporaryRemote)
		return UploadResult{}, newError(KindRemote, "upload User backup", err)
	}
	if err := client.Rename(temporaryRemote, remotePath, true); err != nil {
		cleanupRemote(client, temporaryRemote)
		return UploadResult{}, remoteOperationError("replace remote User.zip", err, false)
	}

	return UploadResult{RemotePath: remotePath, LocalBackup: localBackup, Bytes: bytes}, nil
}

func (service *Service) Download(ctx context.Context, config Config, betterGIAddress string) (DownloadResult, error) {
	remotePath, err := RemoteFilePath(config)
	if err != nil {
		return DownloadResult{}, err
	}
	userPath, err := validateLocalRoot(betterGIAddress, false)
	if err != nil {
		return DownloadResult{}, err
	}
	if !service.operationMu.TryLock() {
		return DownloadResult{}, newError(KindBusy, "restore User backup", ErrBusy)
	}
	defer service.operationMu.Unlock()
	if service.isBetterGIRunning() {
		return DownloadResult{}, newError(KindRunning, "restore User backup", ErrBetterGIRunning)
	}

	client, err := service.newClient(normalizedConfig(config))
	if err != nil {
		return DownloadResult{}, remoteOperationError("create WebDAV client", err, false)
	}
	stream, err := client.ReadStream(remotePath)
	if err != nil {
		return DownloadResult{}, remoteOperationError("download remote User.zip", err, true)
	}

	rootPath := filepath.Dir(userPath)
	// 临时包写在 BetterGI 所在磁盘，完整下载并通过安全校验后才接触现有 User。
	temporary, err := os.CreateTemp(rootPath, ".webdav-user-download-*.zip")
	if err != nil {
		_ = stream.Close()
		return DownloadResult{}, newError(KindLocal, "create downloaded User.zip", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}()

	bytes, copyErr := copyWithContext(ctx, temporary, stream)
	closeTemporaryErr := temporary.Close()
	closeStreamErr := stream.Close()
	if err := errors.Join(copyErr, closeTemporaryErr, closeStreamErr); err != nil {
		return DownloadResult{}, remoteOperationError("download remote User.zip", err, false)
	}
	if _, err := ValidateUserArchive(temporaryPath); err != nil {
		return DownloadResult{}, err
	}
	if service.isBetterGIRunning() {
		return DownloadResult{}, newError(KindRunning, "restore User backup", ErrBetterGIRunning)
	}

	// 替换前先为当前 User 创建独立快照；本地不存在 User 时允许直接恢复。
	hadLocalUser, err := localUserExists(userPath)
	if err != nil {
		return DownloadResult{}, err
	}
	localBackup := ""
	if hadLocalUser {
		localBackup, err = service.nextBackupPath()
		if err != nil {
			return DownloadResult{}, err
		}
		if _, err := CreateUserArchive(userPath, localBackup); err != nil {
			return DownloadResult{}, err
		}
	}

	// 在同盘暂存目录解压，确保最终目录切换可以使用原子重命名。
	stagingPath, err := os.MkdirTemp(rootPath, ".webdav-user-staging-*")
	if err != nil {
		return DownloadResult{}, newError(KindLocal, "create User restore staging directory", err)
	}
	defer service.removePath(stagingPath)
	if err := ExtractUserArchive(ctx, temporaryPath, stagingPath); err != nil {
		return DownloadResult{}, err
	}
	stagedUser := filepath.Join(stagingPath, "User")
	if service.isBetterGIRunning() {
		return DownloadResult{}, newError(KindRunning, "restore User backup", ErrBetterGIRunning)
	}
	if err := service.replaceUserDirectory(userPath, stagedUser, hadLocalUser); err != nil {
		return DownloadResult{}, err
	}

	return DownloadResult{
		RemotePath:     remotePath,
		LocalBackup:    localBackup,
		Bytes:          bytes,
		Restored:       true,
		HadLocalBackup: hadLocalUser,
	}, nil
}

func (service *Service) Restore(ctx context.Context, config Config, betterGIAddress string) (DownloadResult, error) {
	return service.Download(ctx, config, betterGIAddress)
}

func (service *Service) newClient(config Config) (Client, error) {
	if service != nil && service.clientFactory != nil {
		client, err := service.clientFactory(config)
		if err != nil {
			return nil, err
		}
		if client == nil {
			return nil, fmt.Errorf("client factory returned nil")
		}
		return client, nil
	}
	client := gowebdav.NewClient(config.URL, config.Username, config.Password)
	timeout := defaultTimeout
	if service != nil && service.timeout > 0 {
		timeout = service.timeout
	}
	client.SetTimeout(timeout)
	client.SetHeader("User-Agent", "auto-bgi-webdav-backup")
	return client, nil
}

func validateLocalRoot(betterGIAddress string, requireUser bool) (string, error) {
	if strings.TrimSpace(betterGIAddress) == "" {
		return "", newError(KindLocal, "validate BetterGI directory", fmt.Errorf("BetterGIAddress is required"))
	}
	rootPath, err := filepath.Abs(filepath.Clean(betterGIAddress))
	if err != nil {
		return "", newError(KindLocal, "validate BetterGI directory", err)
	}
	rootInfo, err := os.Stat(rootPath)
	if err != nil {
		return "", newError(KindLocal, "validate BetterGI directory", err)
	}
	if !rootInfo.IsDir() {
		return "", newError(KindLocal, "validate BetterGI directory", fmt.Errorf("%s is not a directory", rootPath))
	}
	userPath, resolveErr := bgipath.ResolveBetterGIUserDir(rootPath)
	if resolveErr != nil {
		return "", newError(KindLocal, "resolve BetterGI User directory", resolveErr)
	}
	if requireUser {
		info, err := os.Stat(userPath)
		if err != nil {
			return "", newError(KindLocal, "stat local User directory", err)
		}
		if !info.IsDir() {
			return "", newError(KindLocal, "validate local User directory", fmt.Errorf("%s is not a directory", userPath))
		}
	}
	return userPath, nil
}

func localUserExists(userPath string) (bool, error) {
	info, err := os.Lstat(userPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, newError(KindLocal, "stat local User directory", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, newError(KindLocal, "stat local User directory", fmt.Errorf("%s is not a regular directory", userPath))
	}
	return true, nil
}

func (service *Service) nextBackupPath() (string, error) {
	backupDir := "Users"
	if service != nil && strings.TrimSpace(service.backupDir) != "" {
		backupDir = service.backupDir
	}
	backupDir = filepath.Clean(backupDir)
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", newError(KindLocal, "create local backup directory", err)
	}
	baseName := "User" + service.currentTime().Format("2006-01-02-15-04-05")
	for suffix := 0; ; suffix++ {
		name := baseName + ".zip"
		if suffix > 0 {
			name = fmt.Sprintf("%s-%d.zip", baseName, suffix)
		}
		candidate := filepath.Join(backupDir, name)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", newError(KindLocal, "check local backup path", err)
		}
	}
}

func (service *Service) currentTime() time.Time {
	if service != nil && service.now != nil {
		return service.now()
	}
	return time.Now()
}

func (service *Service) isBetterGIRunning() bool {
	if service != nil && service.processChecker != nil {
		return service.processChecker("BetterGI.exe")
	}
	return defaultProcessChecker("BetterGI.exe")
}

func defaultProcessChecker(processName string) bool {
	if runtime.GOOS == "windows" {
		output, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+processName).Output()
		return err == nil && strings.Contains(strings.ToLower(string(output)), strings.ToLower(processName))
	}
	return exec.Command("pgrep", "-x", processName).Run() == nil
}

func remoteTemporaryPath(remotePath string, now time.Time) string {
	suffixBytes := make([]byte, 6)
	if _, err := rand.Read(suffixBytes); err != nil {
		suffixBytes = []byte(fmt.Sprintf("%x", now.UnixNano()))
	}
	suffix := hex.EncodeToString(suffixBytes)
	return path.Join(path.Dir(remotePath), "."+path.Base(remotePath)+".upload-"+suffix+".tmp")
}

func cleanupRemote(client Client, remotePath string) {
	if remover, ok := client.(interface{ Remove(string) error }); ok {
		_ = remover.Remove(remotePath)
	}
}

func remoteOperationError(operation string, err error, notFound bool) error {
	if notFound && isRemoteNotFound(err) {
		return newError(KindRemoteMissing, operation, ErrRemoteNotFound)
	}
	return newError(KindRemote, operation, err)
}

func isRemoteNotFound(err error) bool {
	if gowebdav.IsErrNotFound(err) {
		return true
	}
	var statusError gowebdav.StatusError
	return errors.As(err, &statusError) && statusError.Status == 404
}

func (service *Service) replaceUserDirectory(userPath, stagedUser string, hadLocalUser bool) error {
	if info, err := os.Stat(stagedUser); err != nil || !info.IsDir() {
		if err == nil {
			err = fmt.Errorf("staged User path is not a directory")
		}
		return newError(KindArchive, "validate staged User directory", err)
	}

	rename := os.Rename
	if service != nil && service.rename != nil {
		rename = service.rename
	}
	removeAll := os.RemoveAll
	if service != nil && service.removeAll != nil {
		removeAll = service.removeAll
	}

	// 回滚区位于真实目录内部，永不移动外层 User 链接或联接。
	rollbackPath, err := os.MkdirTemp(userPath, ".webdav-user-rollback-*")
	if err != nil {
		return newError(KindLocal, "create User rollback directory", err)
	}
	entries, err := os.ReadDir(userPath)
	if err != nil {
		_ = removeAll(rollbackPath)
		return newError(KindLocal, "read current User directory", err)
	}
	oldNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() == filepath.Base(rollbackPath) {
			continue
		}
		if err := rename(filepath.Join(userPath, entry.Name()), filepath.Join(rollbackPath, entry.Name())); err != nil {
			return newError(KindLocal, "move current User contents for restore", restoreUserContents(userPath, rollbackPath, oldNames, removeAll, err))
		}
		oldNames = append(oldNames, entry.Name())
	}
	newEntries, err := os.ReadDir(stagedUser)
	if err != nil {
		return newError(KindLocal, "read staged User directory", restoreUserContents(userPath, rollbackPath, oldNames, removeAll, err))
	}
	installed := make([]string, 0, len(newEntries))
	for _, entry := range newEntries {
		if err := installStagedUserPath(filepath.Join(stagedUser, entry.Name()), filepath.Join(userPath, entry.Name())); err != nil {
			for _, name := range installed {
				_ = removeAll(filepath.Join(userPath, name))
			}
			return newError(KindLocal, "install restored User contents", restoreUserContents(userPath, rollbackPath, oldNames, removeAll, err))
		}
		installed = append(installed, entry.Name())
	}
	_ = removeAll(rollbackPath)
	return nil
}

// installStagedUserPath 原位写入现存普通文件，避免切断文件硬链接关系。
func installStagedUserPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := os.MkdirAll(destination, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := installStagedUserPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("restored User contains an unsupported file type: %s", source)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return bgipath.WriteFilePreserveHardlink(destination, data, info.Mode().Perm())
}

// restoreUserContents 回滚真实 User 目录中的子项，不触碰外层快捷方式或目录联接。
func restoreUserContents(userPath, rollbackPath string, oldNames []string, removeAll func(string) error, cause error) error {
	var rollbackErrors []error
	for _, name := range oldNames {
		if err := os.Rename(filepath.Join(rollbackPath, name), filepath.Join(userPath, name)); err != nil {
			rollbackErrors = append(rollbackErrors, err)
		}
	}
	if len(rollbackErrors) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚路径 %s 中仍有旧数据未恢复: %w", rollbackPath, errors.Join(rollbackErrors...)))
	}
	if err := removeAll(rollbackPath); err != nil {
		return errors.Join(cause, fmt.Errorf("清理回滚路径 %s 失败，旧数据仍可能保留: %w", rollbackPath, err))
	}
	return cause
}

func (service *Service) removePath(target string) {
	if service != nil && service.removeAll != nil {
		_ = service.removeAll(target)
		return
	}
	_ = os.RemoveAll(target)
}

func randomPathSuffix(now time.Time) string {
	randomBytes := make([]byte, 6)
	if _, err := rand.Read(randomBytes); err == nil {
		return hex.EncodeToString(randomBytes)
	}
	return fmt.Sprintf("%x", now.UnixNano())
}
