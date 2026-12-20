// Package backupmanager 提供 BGI 与 ABGI 配置的统一备份管理能力。
package backupmanager

import (
	"auto-bgi/bgipath"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-bgi/webdavbackup"
	"github.com/studio-b12/gowebdav"
)

// Destination 标识备份目标存储位置。
type Destination string

const (
	// DestinationLocal 表示本地目录。
	DestinationLocal Destination = "local"
	// DestinationWebDAV 表示通用 WebDAV 服务。
	DestinationWebDAV Destination = "webdav"
	// DestinationNutstore 表示坚果云 WebDAV 服务。
	DestinationNutstore Destination = "nutstore"
)

// Kind 标识备份内容类型。
type Kind string

const (
	// KindBGI 表示 BetterGI User 目录。
	KindBGI Kind = "bgi"
	// KindABGI 表示 ABGI 的 main.json 与 archive.db。
	KindABGI Kind = "abgi"
)

const (
	// DefaultLocalPath 保持与旧版 User 备份目录兼容。
	DefaultLocalPath = "Users"
	// DefaultKeepCount 是新配置的默认保留数量。
	DefaultKeepCount = 10
	// MaxKeepCount 限制配置错误导致的过度占用。
	MaxKeepCount = 100
)

// Config 描述一次备份操作使用的运行目录、源目录和存储配置。
type Config struct {
	RuntimeRoot     string
	BetterGIAddress string
	LocalPath       string
	MaxBGICount     int
	MaxABGICount    int
	WebDAV          webdavbackup.Config
	Nutstore        webdavbackup.Config
}

// RemoteClient 抽象 WebDAV 与坚果云的共同文件操作，便于测试注入。
type RemoteClient interface {
	Connect() error
	ReadDir(remotePath string) ([]os.FileInfo, error)
	WriteStream(remotePath string, stream io.Reader, mode os.FileMode) error
	Rename(oldPath, newPath string, overwrite bool) error
	ReadStream(remotePath string) (io.ReadCloser, error)
	Remove(remotePath string) error
}

// RemoteFactory 创建一个远端客户端。
type RemoteFactory func(config webdavbackup.Config) (RemoteClient, error)

// Options 提供时间、远端客户端和进程检测的测试替换点。
type Options struct {
	RemoteFactory  RemoteFactory
	ProcessChecker func(processName string) bool
	Now            func() time.Time
	Timeout        time.Duration
}

// Service 串行执行备份、清理和恢复，避免同一批文件被并发修改。
type Service struct {
	operationMu    sync.Mutex
	remoteFactory  RemoteFactory
	processChecker func(processName string) bool
	now            func() time.Time
	timeout        time.Duration
}

// Record 描述一条已完成的备份记录。
type Record struct {
	Destination Destination `json:"destination"`
	Kind        Kind        `json:"kind"`
	Name        string      `json:"name"`
	CreatedAt   time.Time   `json:"createdAt"`
	Bytes       int64       `json:"bytes"`
	Legacy      bool        `json:"legacy,omitempty"`
}

// ResultItem 描述一次备份操作在一个目标和类型上的结果。
type ResultItem struct {
	Record
	Message string `json:"message,omitempty"`
}

// RunResult 汇总一次批量备份的成功与失败项。
type RunResult struct {
	Items  []ResultItem `json:"items"`
	Errors []ItemError  `json:"errors,omitempty"`
}

// ItemError 描述一个目标或类型的独立失败，不影响其他目标继续执行。
type ItemError struct {
	Destination Destination `json:"destination"`
	Kind        Kind        `json:"kind"`
	Message     string      `json:"message"`
}

// RestoreResult 描述恢复结果及恢复前生成的安全快照。
type RestoreResult struct {
	Record          Record  `json:"record"`
	SafetyBackup    *Record `json:"safetyBackup,omitempty"`
	RequiresRestart bool    `json:"requiresRestart"`
}

// NewService 创建备份服务。
func NewService(options ...Options) *Service {
	var option Options
	if len(options) > 0 {
		option = options[0]
	}
	return &Service{
		remoteFactory:  option.RemoteFactory,
		processChecker: option.ProcessChecker,
		now:            option.Now,
		timeout:        option.Timeout,
	}
}

var defaultService = NewService()

// DefaultService 返回进程内共用的备份服务。
func DefaultService() *Service {
	return defaultService
}

// Run 创建所选目标上的 BGI 与 ABGI 备份，并按目标分别清理旧记录。
func (service *Service) Run(ctx context.Context, config Config, destinations []Destination) (RunResult, error) {
	return service.RunKinds(ctx, config, destinations, []Kind{KindBGI, KindABGI})
}

// RunKind 创建指定类型的备份，供页面上的 BGI 与 ABGI 独立按钮调用。
func (service *Service) RunKind(ctx context.Context, config Config, destinations []Destination, kind Kind) (RunResult, error) {
	return service.RunKinds(ctx, config, destinations, []Kind{kind})
}

// RunKinds 创建指定类型的备份，并按每个存储位置分别执行保留清理。
func (service *Service) RunKinds(ctx context.Context, config Config, destinations []Destination, kinds []Kind) (RunResult, error) {
	if service == nil {
		service = defaultService
	}
	if !service.operationMu.TryLock() {
		return RunResult{}, ErrBusy
	}
	defer service.operationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return RunResult{}, err
	}
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return RunResult{}, err
	}
	uniqueDestinations := uniqueDestinationsList(destinations)
	if len(uniqueDestinations) == 0 {
		return RunResult{}, ErrNoDestination
	}
	uniqueKinds := uniqueKindsList(kinds)
	if len(uniqueKinds) == 0 {
		return RunResult{}, ErrNoKind
	}

	archives := make(map[Kind]string, len(uniqueKinds))
	// 中文注释：保留每类备份创建失败的真实错误，便于结果中说明具体原因。
	archiveErrors := make(map[Kind]error, len(uniqueKinds))
	defer func() {
		for _, archivePath := range archives {
			_ = os.Remove(archivePath)
		}
	}()
	for _, kind := range uniqueKinds {
		archivePath, err := service.createTemporaryArchive(ctx, config, kind)
		if err != nil {
			// 中文注释：某一类源文件缺失时仍允许另一类备份继续执行。
			archives[kind] = ""
			archiveErrors[kind] = err
			continue
		}
		archives[kind] = archivePath
	}

	result := RunResult{Items: make([]ResultItem, 0), Errors: make([]ItemError, 0)}
	for _, destination := range uniqueDestinations {
		for _, kind := range uniqueKinds {
			archivePath := archives[kind]
			if archivePath == "" {
				message := sourceMissingMessage(kind)
				if err := archiveErrors[kind]; err != nil {
					message += ": " + archiveFailureMessage(err)
				}
				result.Errors = append(result.Errors, ItemError{Destination: destination, Kind: kind, Message: message})
				continue
			}
			item, err := service.saveArchive(ctx, config, destination, kind, archivePath)
			if err != nil {
				result.Errors = append(result.Errors, ItemError{Destination: destination, Kind: kind, Message: safeOperationMessage(err)})
				continue
			}
			result.Items = append(result.Items, ResultItem{Record: item, Message: "备份成功"})
		}
	}
	if len(result.Items) == 0 {
		return result, errors.Join(ErrAllFailed, errors.New(formatItemErrors(result.Errors)))
	}
	return result, nil
}

// CreateLocalBGI 创建一份本地 BGI 备份，供定时任务复用统一的保留策略。
func (service *Service) CreateLocalBGI(ctx context.Context, config Config) (Record, error) {
	if service == nil {
		service = defaultService
	}
	if !service.operationMu.TryLock() {
		return Record{}, ErrBusy
	}
	defer service.operationMu.Unlock()
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return Record{}, err
	}
	archivePath, err := service.createTemporaryArchive(ctx, config, KindBGI)
	if err != nil {
		return Record{}, err
	}
	defer os.Remove(archivePath)
	return service.saveArchive(ctx, config, DestinationLocal, KindBGI, archivePath)
}

// CreateLocalABGI 创建一份本地 ABGI 配置备份，供定时任务复用 ABGI 保留策略。
func (service *Service) CreateLocalABGI(ctx context.Context, config Config) (Record, error) {
	if service == nil {
		service = defaultService
	}
	if !service.operationMu.TryLock() {
		return Record{}, ErrBusy
	}
	defer service.operationMu.Unlock()
	if err := contextError(ctx); err != nil {
		return Record{}, err
	}
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return Record{}, err
	}
	archivePath, err := service.createTemporaryArchive(ctx, config, KindABGI)
	if err != nil {
		return Record{}, err
	}
	defer os.Remove(archivePath)
	return service.saveArchive(ctx, config, DestinationLocal, KindABGI, archivePath)
}

// List 列出所有已配置存储位置的备份记录。
func (service *Service) List(ctx context.Context, config Config) ([]Record, error) {
	if service == nil {
		service = defaultService
	}
	if !service.operationMu.TryLock() {
		return nil, ErrBusy
	}
	defer service.operationMu.Unlock()
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	var records []Record
	var listErrors []error
	localRecords, err := service.listLocal(config)
	if err != nil {
		listErrors = append(listErrors, err)
	} else {
		records = append(records, localRecords...)
	}
	for _, destination := range []Destination{DestinationWebDAV, DestinationNutstore} {
		remoteConfig := service.remoteConfig(config, destination)
		if strings.TrimSpace(remoteConfig.URL) == "" {
			continue
		}
		remoteRecords, remoteErr := service.listRemote(ctx, destination, remoteConfig)
		if remoteErr != nil {
			listErrors = append(listErrors, remoteErr)
		} else {
			records = append(records, remoteRecords...)
		}
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].CreatedAt.After(records[j].CreatedAt)
	})
	if len(records) == 0 && len(listErrors) > 0 {
		return nil, errors.Join(listErrors...)
	}
	return records, errors.Join(listErrors...)
}

// TestConnection 测试指定远端存储的连接并返回规范化目录。
func (service *Service) TestConnection(ctx context.Context, config Config, destination Destination) error {
	if service == nil {
		service = defaultService
	}
	// 中文注释：连接测试沿用正式备份的路径安全校验，避免测试通过后实际备份才失败。
	config = normalizeConfig(config)
	if !validDestination(destination) {
		return ErrInvalidDestination
	}
	if destination == DestinationLocal {
		if err := validateConfig(config); err != nil {
			return err
		}
		root, err := resolveLocalRoot(config)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(root, 0755); err != nil {
			return err
		}
		info, err := os.Stat(root)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("本地备份路径不是目录")
		}
		return nil
	}
	remoteConfig := service.remoteConfig(config, destination)
	if err := webdavbackup.ValidateConfig(remoteConfig); err != nil {
		return err
	}
	if err := contextError(ctx); err != nil {
		return err
	}
	client, err := service.newRemoteClient(remoteConfig)
	if err != nil {
		return err
	}
	if err := client.Connect(); err != nil {
		return err
	}
	root, err := remoteRoot(remoteConfig)
	if err != nil {
		return err
	}
	_, err = client.ReadDir(root)
	return err
}

// Delete 删除一个经过严格校验的备份记录。
func (service *Service) Delete(ctx context.Context, config Config, destination Destination, kind Kind, name string) error {
	if service == nil {
		service = defaultService
	}
	// 中文注释：兼容旧页面或旧客户端传入的大写类型和存储位置。
	destination = normalizeDestination(destination)
	kind = normalizeKind(kind)
	// 中文注释：删除前先校验存储位置，避免未知值意外落到 WebDAV 配置。
	if !validDestination(destination) {
		return ErrInvalidDestination
	}
	if !validRecordName(name, kind) {
		return ErrInvalidRecord
	}
	if !service.operationMu.TryLock() {
		return ErrBusy
	}
	defer service.operationMu.Unlock()
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return err
	}
	if err := contextError(ctx); err != nil {
		return err
	}
	if destination == DestinationLocal {
		root, err := resolveLocalRoot(config)
		if err != nil {
			return err
		}
		return os.Remove(filepath.Join(root, name))
	}
	remoteConfig := service.remoteConfig(config, destination)
	if err := webdavbackup.ValidateConfig(remoteConfig); err != nil {
		return err
	}
	client, err := service.newRemoteClient(remoteConfig)
	if err != nil {
		return err
	}
	if err := client.Connect(); err != nil {
		return err
	}
	root, err := remoteRoot(remoteConfig)
	if err != nil {
		return err
	}
	return client.Remove(path.Join(root, name))
}

// Restore 下载或读取备份，先生成当前内容安全快照，再恢复指定类型。
func (service *Service) Restore(ctx context.Context, config Config, destination Destination, kind Kind, name string) (RestoreResult, error) {
	if service == nil {
		service = defaultService
	}
	// 中文注释：恢复接口与删除接口保持相同的请求兼容性。
	destination = normalizeDestination(destination)
	kind = normalizeKind(kind)
	// 中文注释：恢复只允许页面展示的三个存储位置。
	if !validDestination(destination) {
		return RestoreResult{}, ErrInvalidDestination
	}
	if !validRecordName(name, kind) {
		return RestoreResult{}, ErrInvalidRecord
	}
	// 中文注释：ABGI 归档按产品规则只允许查看和删除，不允许从列表或接口恢复。
	if kind == KindABGI {
		return RestoreResult{}, ErrABGIRestoreDisabled
	}
	if !service.operationMu.TryLock() {
		return RestoreResult{}, ErrBusy
	}
	defer service.operationMu.Unlock()
	config = normalizeConfig(config)
	if err := validateConfig(config); err != nil {
		return RestoreResult{}, err
	}
	if kind == KindBGI && service.isBetterGIRunning() {
		return RestoreResult{}, ErrBetterGIRunning
	}
	archivePath, cleanup, err := service.openArchive(ctx, config, destination, kind, name)
	if err != nil {
		return RestoreResult{}, err
	}
	defer cleanup()
	record := Record{Destination: destination, Kind: kind, Name: name}
	if info, statErr := os.Stat(archivePath); statErr == nil {
		record.Bytes = info.Size()
	}
	if parsed, ok := recordFromName(destination, name, record.Bytes, time.Time{}); ok {
		record.CreatedAt = parsed.CreatedAt
		record.Legacy = parsed.Legacy
	}
	if record.CreatedAt.IsZero() {
		if info, statErr := os.Stat(archivePath); statErr == nil {
			record.CreatedAt = info.ModTime()
		}
	}

	safety, err := service.createSafetyBackup(ctx, config, kind)
	if err != nil {
		return RestoreResult{}, err
	}
	if kind == KindBGI {
		if err := service.restoreUser(ctx, config, archivePath); err != nil {
			return RestoreResult{}, err
		}
		return RestoreResult{Record: record, SafetyBackup: safety}, nil
	}
	if err := service.restoreABGI(ctx, config, archivePath); err != nil {
		return RestoreResult{}, err
	}
	return RestoreResult{Record: record, SafetyBackup: safety, RequiresRestart: true}, nil
}

// normalizeConfig 补齐旧配置缺失的默认值。
func normalizeConfig(config Config) Config {
	if strings.TrimSpace(config.RuntimeRoot) == "" {
		config.RuntimeRoot = "."
	}
	if strings.TrimSpace(config.LocalPath) == "" {
		config.LocalPath = DefaultLocalPath
	}
	if config.MaxBGICount <= 0 {
		config.MaxBGICount = DefaultKeepCount
	}
	if config.MaxABGICount <= 0 {
		config.MaxABGICount = DefaultKeepCount
	}
	return config
}

// validateConfig 校验本地路径和数量，远端凭据在实际使用时单独校验。
func validateConfig(config Config) error {
	if strings.TrimSpace(config.BetterGIAddress) == "" {
		return ErrBetterGIPath
	}
	if config.MaxBGICount < 1 || config.MaxBGICount > MaxKeepCount || config.MaxABGICount < 1 || config.MaxABGICount > MaxKeepCount {
		return ErrInvalidKeepCount
	}
	localRoot, err := resolveLocalRoot(config)
	if err != nil {
		return err
	}
	betterRoot, err := filepath.Abs(filepath.Clean(config.BetterGIAddress))
	if err != nil {
		return err
	}
	if pathWithin(filepath.Join(betterRoot, "User"), localRoot) {
		return fmt.Errorf("本地备份目录不能位于 BetterGI User 目录内")
	}
	return nil
}

// createTemporaryArchive 创建对应类型的临时压缩包。
func (service *Service) createTemporaryArchive(ctx context.Context, config Config, kind Kind) (string, error) {
	if err := contextError(ctx); err != nil {
		return "", err
	}
	tempFile, err := os.CreateTemp("", ".abgi-backup-*.zip")
	if err != nil {
		return "", fmt.Errorf("创建临时备份文件失败: %w", err)
	}
	tempPath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("关闭临时备份文件失败: %w", err)
	}
	_ = os.Remove(tempPath)
	var createErr error
	if kind == KindBGI {
		userPath, resolveErr := bgipath.ResolveBetterGIUserDir(config.BetterGIAddress)
		if resolveErr != nil {
			createErr = fmt.Errorf("解析 BetterGI User 目录失败: %w", resolveErr)
		} else {
			// 中文注释：备份侧显式检查源目录，保持路径解析函数对恢复场景的兼容行为。
			if _, lstatErr := os.Lstat(userPath); lstatErr != nil {
				createErr = fmt.Errorf("读取 BetterGI User 目录失败: %w", lstatErr)
			} else {
				_, createErr = webdavbackup.CreateUserArchive(userPath, tempPath)
			}
		}
	} else {
		createErr = createABGIArchive(filepath.Clean(config.RuntimeRoot), tempPath)
	}
	if createErr != nil {
		_ = os.Remove(tempPath)
		return "", createErr
	}
	return tempPath, nil
}

// saveArchive 将临时压缩包发布到目标，并按类型清理旧记录。
func (service *Service) saveArchive(ctx context.Context, config Config, destination Destination, kind Kind, archivePath string) (Record, error) {
	createdAt := service.currentTime()
	namePrefix := "ABGI-"
	if kind == KindBGI {
		namePrefix = "User-"
	}
	if destination == DestinationLocal {
		root, err := resolveLocalRoot(config)
		if err != nil {
			return Record{}, err
		}
		if err := os.MkdirAll(root, 0755); err != nil {
			return Record{}, fmt.Errorf("创建本地备份目录失败: %w", err)
		}
		name, destinationPath, err := nextLocalArchivePath(root, namePrefix, createdAt)
		if err != nil {
			return Record{}, err
		}
		if err := copyFileAtomic(ctx, archivePath, destinationPath); err != nil {
			return Record{}, err
		}
		if err := service.pruneLocal(root, destination, kind, keepCount(config, kind)); err != nil {
			return Record{}, err
		}
		info, err := os.Stat(destinationPath)
		if err != nil {
			return Record{}, err
		}
		return Record{Destination: destination, Kind: kind, Name: name, CreatedAt: createdAt, Bytes: info.Size()}, nil
	}

	remoteConfig := service.remoteConfig(config, destination)
	if err := webdavbackup.ValidateConfig(remoteConfig); err != nil {
		return Record{}, err
	}
	client, err := service.newRemoteClient(remoteConfig)
	if err != nil {
		return Record{}, err
	}
	if err := client.Connect(); err != nil {
		return Record{}, err
	}
	root, err := remoteRoot(remoteConfig)
	if err != nil {
		return Record{}, err
	}
	name := fmt.Sprintf("%s%s.zip", namePrefix, createdAt.Format("2006-01-02-15-04-05"))
	existingEntries, err := client.ReadDir(root)
	if err != nil {
		return Record{}, err
	}
	existingNames := make(map[string]struct{}, len(existingEntries))
	for _, entry := range existingEntries {
		existingNames[entry.Name()] = struct{}{}
	}
	for suffix := 1; ; suffix++ {
		if _, exists := existingNames[name]; exists {
			name = fmt.Sprintf("%s%s-%d.zip", namePrefix, createdAt.Format("2006-01-02-15-04-05"), suffix)
			continue
		}
		remotePath := path.Join(root, name)
		if err := uploadRemoteArchive(ctx, client, remotePath, archivePath, createdAt); err != nil {
			return Record{}, err
		}
		break
	}
	if err := service.pruneRemote(ctx, client, root, destination, kind, keepCount(config, kind)); err != nil {
		return Record{}, err
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		return Record{}, err
	}
	return Record{Destination: destination, Kind: kind, Name: name, CreatedAt: createdAt, Bytes: info.Size()}, nil
}

// listLocal 列出本地目录中的新旧备份文件。
func (service *Service) listLocal(config Config) ([]Record, error) {
	root, err := resolveLocalRoot(config)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		if record, ok := recordFromName(DestinationLocal, entry.Name(), info.Size(), info.ModTime()); ok {
			records = append(records, record)
		}
	}
	return records, nil
}

// listRemote 通过 WebDAV 目录属性列出备份文件。
func (service *Service) listRemote(ctx context.Context, destination Destination, config webdavbackup.Config) ([]Record, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	client, err := service.newRemoteClient(config)
	if err != nil {
		return nil, err
	}
	if err := client.Connect(); err != nil {
		return nil, err
	}
	root, err := remoteRoot(config)
	if err != nil {
		return nil, err
	}
	entries, err := client.ReadDir(root)
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if record, ok := recordFromName(destination, entry.Name(), entry.Size(), entry.ModTime()); ok {
			records = append(records, record)
		}
	}
	return records, nil
}

// openArchive 打开本地记录或将远端记录下载到临时文件。
func (service *Service) openArchive(ctx context.Context, config Config, destination Destination, kind Kind, name string) (string, func(), error) {
	if destination == DestinationLocal {
		root, err := resolveLocalRoot(config)
		if err != nil {
			return "", func() {}, err
		}
		// 中文注释：先把本地目标复制到临时文件，避免恢复前生成安全快照时触发保留清理而删除待恢复文件。
		source, err := os.Open(filepath.Join(root, name))
		if err != nil {
			return "", func() {}, err
		}
		tempFile, err := os.CreateTemp("", ".abgi-restore-*.zip")
		if err != nil {
			_ = source.Close()
			return "", func() {}, err
		}
		tempPath := tempFile.Name()
		_, copyErr := copyWithContext(ctx, tempFile, source)
		closeErr := errors.Join(tempFile.Close(), source.Close())
		if err := errors.Join(copyErr, closeErr); err != nil {
			_ = os.Remove(tempPath)
			return "", func() {}, err
		}
		return tempPath, func() { _ = os.Remove(tempPath) }, nil
	}
	remoteConfig := service.remoteConfig(config, destination)
	if err := webdavbackup.ValidateConfig(remoteConfig); err != nil {
		return "", func() {}, err
	}
	client, err := service.newRemoteClient(remoteConfig)
	if err != nil {
		return "", func() {}, err
	}
	if err := client.Connect(); err != nil {
		return "", func() {}, err
	}
	root, err := remoteRoot(remoteConfig)
	if err != nil {
		return "", func() {}, err
	}
	stream, err := client.ReadStream(path.Join(root, name))
	if err != nil {
		return "", func() {}, err
	}
	tempFile, err := os.CreateTemp("", ".abgi-restore-*.zip")
	if err != nil {
		_ = stream.Close()
		return "", func() {}, err
	}
	tempPath := tempFile.Name()
	_, copyErr := copyWithContext(ctx, tempFile, stream)
	closeErr := errors.Join(tempFile.Close(), stream.Close())
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(tempPath)
		return "", func() {}, err
	}
	return tempPath, func() { _ = os.Remove(tempPath) }, nil
}

// createSafetyBackup 在恢复前保存当前同类型文件。
func (service *Service) createSafetyBackup(ctx context.Context, config Config, kind Kind) (*Record, error) {
	archivePath, err := service.createTemporaryArchive(ctx, config, kind)
	if err != nil {
		// 中文注释：源文件不存在时允许恢复流程继续，由恢复目标负责最终校验。
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer os.Remove(archivePath)
	record, err := service.saveArchive(ctx, config, DestinationLocal, kind, archivePath)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// restoreUser 使用暂存目录和回滚目录安全替换 BetterGI User。
func (service *Service) restoreUser(ctx context.Context, config Config, archivePath string) error {
	realUserDir, err := bgipath.ResolveBetterGIUserDir(config.BetterGIAddress)
	if err != nil {
		return fmt.Errorf("解析 BetterGI User 目录失败: %w", err)
	}
	if err := os.MkdirAll(realUserDir, 0o755); err != nil {
		return fmt.Errorf("创建 BetterGI User 目录失败: %w", err)
	}
	root := filepath.Dir(filepath.Clean(config.BetterGIAddress))
	staging, err := os.MkdirTemp(root, ".backup-user-staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if _, err := webdavbackup.ValidateUserArchive(archivePath); err != nil {
		return err
	}
	if err := webdavbackup.ExtractUserArchive(ctx, archivePath, staging); err != nil {
		return err
	}
	if service.isBetterGIRunning() {
		return ErrBetterGIRunning
	}
	stagedUser := filepath.Join(staging, "User")
	rollback, err := os.MkdirTemp(realUserDir, ".backup-user-rollback-*")
	if err != nil {
		return err
	}
	keepRollback := true
	defer func() {
		if !keepRollback {
			_ = os.RemoveAll(rollback)
		}
	}()
	entries, err := os.ReadDir(realUserDir)
	if err != nil {
		return err
	}
	oldNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() == filepath.Base(rollback) {
			continue
		}
		if err := os.Rename(filepath.Join(realUserDir, entry.Name()), filepath.Join(rollback, entry.Name())); err != nil {
			return rollbackUserContents(realUserDir, rollback, oldNames, err)
		}
		oldNames = append(oldNames, entry.Name())
	}
	newEntries, err := os.ReadDir(stagedUser)
	if err != nil {
		return rollbackUserContents(realUserDir, rollback, oldNames, err)
	}
	installed := make([]string, 0, len(newEntries))
	for _, entry := range newEntries {
		if err := contextError(ctx); err != nil {
			return rollbackInstalledUser(realUserDir, rollback, oldNames, installed, err)
		}
		source := filepath.Join(stagedUser, entry.Name())
		destination := filepath.Join(realUserDir, entry.Name())
		if err := installRestoredUserPath(source, destination); err != nil {
			return rollbackInstalledUser(realUserDir, rollback, oldNames, installed, err)
		}
		installed = append(installed, entry.Name())
	}
	keepRollback = false
	return nil
}

// installRestoredUserPath 原位写入目标树中的普通文件以保留硬链接关系，并递归处理目录。
func installRestoredUserPath(source, destination string) error {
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
			if err := installRestoredUserPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("恢复内容包含不支持的文件类型: %s", source)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return bgipath.WriteFilePreserveHardlink(destination, data, info.Mode().Perm())
}

// rollbackUserContents 清除部分安装内容并恢复真实 User 目录中的原有子项。
func rollbackUserContents(realUserDir, rollback string, oldNames []string, cause error) error {
	var rollbackErrors []error
	for _, entry := range mustReadDir(realUserDir) {
		if entry.Name() == filepath.Base(rollback) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(realUserDir, entry.Name())); err != nil {
			rollbackErrors = append(rollbackErrors, err)
		}
	}
	for _, name := range oldNames {
		if err := os.Rename(filepath.Join(rollback, name), filepath.Join(realUserDir, name)); err != nil {
			rollbackErrors = append(rollbackErrors, err)
		}
	}
	if len(rollbackErrors) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚路径 %s 中仍有旧数据未恢复: %w", rollback, errors.Join(rollbackErrors...)))
	}
	if err := os.RemoveAll(rollback); err != nil {
		return errors.Join(cause, fmt.Errorf("清理回滚路径 %s 失败，旧数据仍可能保留: %w", rollback, err))
	}
	return cause
}

// rollbackInstalledUser 清除已放入的新子项后恢复旧内容。
func rollbackInstalledUser(realUserDir, rollback string, oldNames, installed []string, cause error) error {
	for _, name := range installed {
		_ = os.RemoveAll(filepath.Join(realUserDir, name))
	}
	var rollbackErrors []error
	for _, name := range oldNames {
		if err := os.Rename(filepath.Join(rollback, name), filepath.Join(realUserDir, name)); err != nil {
			rollbackErrors = append(rollbackErrors, err)
		}
	}
	if len(rollbackErrors) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚路径 %s 中仍有旧数据未恢复: %w", rollback, errors.Join(rollbackErrors...)))
	}
	if err := os.RemoveAll(rollback); err != nil {
		return errors.Join(cause, fmt.Errorf("清理回滚路径 %s 失败，旧数据仍可能保留: %w", rollback, err))
	}
	return cause
}

// mustReadDir 在回滚路径上尽力读取目录内容。
func mustReadDir(root string) []os.DirEntry {
	entries, _ := os.ReadDir(root)
	return entries
}

// restoreABGI 校验并原子替换 main.json 与 archive.db。
func (service *Service) restoreABGI(ctx context.Context, config Config, archivePath string) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(config.RuntimeRoot, ".backup-abgi-staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := extractABGIArchive(archivePath, stage); err != nil {
		return err
	}
	return replaceABGIFiles(filepath.Clean(config.RuntimeRoot), stage)
}

// remoteConfig 选择对应存储位置的 WebDAV 凭据。
func (service *Service) remoteConfig(config Config, destination Destination) webdavbackup.Config {
	if destination == DestinationNutstore {
		return config.Nutstore
	}
	return config.WebDAV
}

// newRemoteClient 创建带统一超时和 User-Agent 的 WebDAV 客户端。
func (service *Service) newRemoteClient(config webdavbackup.Config) (RemoteClient, error) {
	if service.remoteFactory != nil {
		return service.remoteFactory(config)
	}
	client := gowebdav.NewClient(config.URL, config.Username, config.Password)
	timeout := 30 * time.Minute
	if service.timeout > 0 {
		timeout = service.timeout
	}
	client.SetTimeout(timeout)
	client.SetHeader("User-Agent", "auto-bgi-backup-manager")
	return client, nil
}

// isBetterGIRunning 判断恢复 User 前 BetterGI 是否仍在运行。
func (service *Service) isBetterGIRunning() bool {
	if service.processChecker != nil {
		return service.processChecker("BetterGI.exe")
	}
	if _, err := exec.LookPath("tasklist"); err == nil {
		output, taskErr := exec.Command("tasklist", "/FI", "IMAGENAME eq BetterGI.exe").Output()
		return taskErr == nil && strings.Contains(strings.ToLower(string(output)), "bettergi.exe")
	}
	return false
}

// currentTime 获取可注入的当前时间。
func (service *Service) currentTime() time.Time {
	if service.now != nil {
		return service.now()
	}
	return time.Now()
}

// keepCount 返回指定类型的保留数量。
func keepCount(config Config, kind Kind) int {
	if kind == KindABGI {
		return config.MaxABGICount
	}
	return config.MaxBGICount
}

// resolveLocalRoot 将相对目录解析到 ABGI 工作目录。
func resolveLocalRoot(config Config) (string, error) {
	base, err := filepath.Abs(strings.TrimSpace(config.RuntimeRoot))
	if err != nil {
		return "", err
	}
	localPath := strings.TrimSpace(config.LocalPath)
	if localPath == "" {
		localPath = DefaultLocalPath
	}
	if !filepath.IsAbs(localPath) {
		localPath = filepath.Join(base, localPath)
	}
	return filepath.Abs(filepath.Clean(localPath))
}

// remoteRoot 将相对远端目录规范化为 WebDAV 路径。
func remoteRoot(config webdavbackup.Config) (string, error) {
	normalized, err := webdavbackup.NormalizeRemotePath(config.RemotePath)
	if err != nil {
		return "", err
	}
	if normalized == "" {
		return "/", nil
	}
	return "/" + normalized, nil
}

// nextLocalArchivePath 生成不会覆盖现有文件的名称。
func nextLocalArchivePath(root, prefix string, now time.Time) (string, string, error) {
	base := prefix + now.Format("2006-01-02-15-04-05")
	for suffix := 0; ; suffix++ {
		name := base + ".zip"
		if suffix > 0 {
			name = fmt.Sprintf("%s-%d.zip", base, suffix)
		}
		candidate := filepath.Join(root, name)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return name, candidate, nil
		} else if err != nil {
			return "", "", err
		}
	}
}

// uploadRemoteArchive 先上传临时文件，再移动成正式文件。
func uploadRemoteArchive(ctx context.Context, client RemoteClient, remotePath, localPath string, now time.Time) error {
	input, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer input.Close()
	tempPath := path.Join(path.Dir(remotePath), "."+path.Base(remotePath)+".upload-"+randomSuffix()+".tmp")
	if err := client.WriteStream(tempPath, input, 0600); err != nil {
		_ = client.Remove(tempPath)
		return err
	}
	if err := contextError(ctx); err != nil {
		_ = client.Remove(tempPath)
		return err
	}
	if err := client.Rename(tempPath, remotePath, true); err != nil {
		_ = client.Remove(tempPath)
		return err
	}
	_ = now
	return nil
}

// pruneLocal 删除超出上限的最旧本地记录。
func (service *Service) pruneLocal(root string, destination Destination, kind Kind, limit int) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	records := make([]Record, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		if record, ok := recordFromName(destination, entry.Name(), info.Size(), info.ModTime()); ok && record.Kind == kind {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].CreatedAt.Before(records[j].CreatedAt) })
	for len(records) > limit {
		if err := os.Remove(filepath.Join(root, records[0].Name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		records = records[1:]
	}
	return nil
}

// pruneRemote 删除超出上限的最旧远端记录。
func (service *Service) pruneRemote(ctx context.Context, client RemoteClient, root string, destination Destination, kind Kind, limit int) error {
	entries, err := client.ReadDir(root)
	if err != nil {
		return err
	}
	records := make([]Record, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if record, ok := recordFromName(destination, entry.Name(), entry.Size(), entry.ModTime()); ok && record.Kind == kind {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].CreatedAt.Before(records[j].CreatedAt) })
	for len(records) > limit {
		if err := contextError(ctx); err != nil {
			return err
		}
		if err := client.Remove(path.Join(root, records[0].Name)); err != nil {
			return err
		}
		records = records[1:]
	}
	return nil
}

// recordFromName 根据文件名和文件属性解析备份记录。
func recordFromName(destination Destination, name string, bytes int64, modified time.Time) (Record, bool) {
	if strings.EqualFold(name, "User.zip") {
		return Record{Destination: destination, Kind: KindBGI, Name: name, CreatedAt: modified, Bytes: bytes, Legacy: true}, true
	}
	kind := Kind("")
	timestamp := ""
	legacy := false
	switch {
	case strings.HasPrefix(name, "User-"):
		kind, timestamp = KindBGI, strings.TrimSuffix(strings.TrimPrefix(name, "User-"), ".zip")
	case strings.HasPrefix(name, "User"):
		kind, timestamp, legacy = KindBGI, strings.TrimSuffix(strings.TrimPrefix(name, "User"), ".zip"), true
	case strings.HasPrefix(name, "ABGI-"):
		kind, timestamp = KindABGI, strings.TrimSuffix(strings.TrimPrefix(name, "ABGI-"), ".zip")
	default:
		return Record{}, false
	}
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return Record{}, false
	}
	createdAt, err := time.ParseInLocation("2006-01-02-15-04-05", timestamp, time.Local)
	if err != nil {
		// 中文注释：带数字后缀的同秒文件先去掉后缀，再按标准时间解析。
		if index := strings.LastIndex(timestamp, "-"); index > 0 && len(timestamp[index+1:]) <= 2 {
			createdAt, err = time.ParseInLocation("2006-01-02-15-04-05", timestamp[:index], time.Local)
		}
	}
	if err != nil {
		createdAt = modified
		legacy = true
	}
	return Record{Destination: destination, Kind: kind, Name: name, CreatedAt: createdAt, Bytes: bytes, Legacy: legacy}, true
}

// validRecordName 阻止删除或恢复任意路径。
func validRecordName(name string, kind Kind) bool {
	// 中文注释：只允许压缩包文件名，具体前缀和类型交给统一的记录解析器判断。
	if strings.ContainsAny(name, `/\\`) || name == "." || name == ".." || !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return false
	}
	record, ok := recordFromName(DestinationLocal, name, 0, time.Time{})
	return ok && record.Kind == normalizeKind(kind)
}

// normalizeDestination 统一存储位置输入，避免旧页面传入大小写差异。
func normalizeDestination(destination Destination) Destination {
	return Destination(strings.ToLower(strings.TrimSpace(string(destination))))
}

// normalizeKind 统一备份类型输入，避免旧页面传入大小写差异。
func normalizeKind(kind Kind) Kind {
	return Kind(strings.ToLower(strings.TrimSpace(string(kind))))
}

// pathWithin 判断候选目录是否位于指定根目录内，避免备份文件进入源 User。
func pathWithin(root, candidate string) bool {
	root = filepath.Clean(root)
	candidate = filepath.Clean(candidate)
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relative)
}

// NormalizeDestinations 规范化并校验备份目标，供配置保存和定时任务共用。
func NormalizeDestinations(destinations []Destination) ([]Destination, error) {
	seen := make(map[Destination]struct{}, len(destinations))
	result := make([]Destination, 0, len(destinations))
	for _, rawDestination := range destinations {
		destination := Destination(strings.ToLower(strings.TrimSpace(string(rawDestination))))
		if !validDestination(destination) {
			return nil, fmt.Errorf("%w: %s", ErrInvalidDestination, rawDestination)
		}
		if _, exists := seen[destination]; exists {
			continue
		}
		seen[destination] = struct{}{}
		result = append(result, destination)
	}
	return result, nil
}

// ConfiguredDestinations 将配置文件中的目标名称转换为备份目标，旧配置默认使用本地目录。
func ConfiguredDestinations(values []string) []Destination {
	if values == nil {
		return []Destination{DestinationLocal}
	}
	destinations := make([]Destination, 0, len(values))
	for _, value := range values {
		destinations = append(destinations, Destination(value))
	}
	normalized, err := NormalizeDestinations(destinations)
	if err != nil {
		return []Destination{DestinationLocal}
	}
	return normalized
}

// uniqueDestinationsList 去除重复目标并过滤未知值。
func uniqueDestinationsList(destinations []Destination) []Destination {
	seen := make(map[Destination]struct{})
	result := make([]Destination, 0, len(destinations))
	for _, destination := range destinations {
		if destination != DestinationLocal && destination != DestinationWebDAV && destination != DestinationNutstore {
			continue
		}
		if _, exists := seen[destination]; exists {
			continue
		}
		seen[destination] = struct{}{}
		result = append(result, destination)
	}
	return result
}

// uniqueKindsList 去除重复类型并过滤不支持的备份内容。
func uniqueKindsList(kinds []Kind) []Kind {
	seen := make(map[Kind]struct{}, len(kinds))
	result := make([]Kind, 0, len(kinds))
	for _, kind := range kinds {
		if kind != KindBGI && kind != KindABGI {
			continue
		}
		if _, exists := seen[kind]; exists {
			continue
		}
		seen[kind] = struct{}{}
		result = append(result, kind)
	}
	return result
}

// validDestination 判断备份目标是否属于已支持的存储位置。
func validDestination(destination Destination) bool {
	return destination == DestinationLocal || destination == DestinationWebDAV || destination == DestinationNutstore
}

// contextError 统一处理取消或超时。
func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// copyWithContext 在复制过程中检查请求是否已取消。
func copyWithContext(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	if ctx == nil {
		return io.Copy(destination, source)
	}
	buffer := make([]byte, 128*1024)
	var written int64
	for {
		if err := contextError(ctx); err != nil {
			return written, err
		}
		count, readErr := source.Read(buffer)
		if count > 0 {
			outputCount, writeErr := destination.Write(buffer[:count])
			written += int64(outputCount)
			if writeErr != nil {
				return written, writeErr
			}
			if outputCount != count {
				return written, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return written, nil
			}
			return written, readErr
		}
	}
}

// copyFileAtomic 将文件复制到临时路径后原子发布。
func copyFileAtomic(ctx context.Context, sourcePath, destinationPath string) error {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()
	parent := filepath.Dir(destinationPath)
	temporary, err := os.CreateTemp(parent, ".backup-publish-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	keep := false
	defer func() {
		_ = temporary.Close()
		if !keep {
			_ = os.Remove(temporaryPath)
		}
	}()
	if _, err := copyWithContext(ctx, temporary, source); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, destinationPath); err != nil {
		return err
	}
	keep = true
	return nil
}

// randomSuffix 生成临时文件名后缀。
func randomSuffix() string {
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err == nil {
		return hex.EncodeToString(bytes)
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// sourceMissingMessage 返回用户可读的源文件错误。
func sourceMissingMessage(kind Kind) string {
	if kind == KindBGI {
		return "BetterGI User 目录不存在或不可读取"
	}
	return "main.json 或 archive.db 不存在或不可读取"
}

// safeOperationMessage 隐藏底层路径和远端凭据。
func safeOperationMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrBetterGIRunning) {
		return "BetterGI.exe 正在运行，请关闭后再恢复 User"
	}
	if errors.Is(err, ErrInvalidKeepCount) {
		return "备份保留数量必须在 1 到 100 之间"
	}
	if errors.Is(err, ErrBetterGIPath) {
		return "请先配置 BetterGI 安装路径"
	}
	if errors.Is(err, ErrInvalidRecord) {
		return "备份记录无效"
	}
	if errors.Is(err, ErrInvalidDestination) {
		return "备份存储位置无效"
	}
	return "备份操作失败，请检查路径、权限和远端配置"
}

// archiveFailureMessage 生成备份源失败原因，同时隐藏可能包含凭据的远端错误。
func archiveFailureMessage(err error) string {
	if err == nil {
		return ""
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Sprintf("%s %s: %v", pathErr.Op, pathErr.Path, pathErr.Err)
	}
	return safeOperationMessage(err)
}

// formatItemErrors 将部分失败压缩为稳定的中文提示。
func formatItemErrors(items []ItemError) string {
	if len(items) == 0 {
		return "没有可用的备份源"
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, string(item.Destination)+"/"+string(item.Kind)+": "+item.Message)
	}
	return strings.Join(parts, "; ")
}
