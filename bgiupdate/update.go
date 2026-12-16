// Package bgiupdate 提供 BetterGI 更新所需的路径解析、备份和事务替换能力。
package bgiupdate

import (
	"auto-bgi/bgipath"
	"auto-bgi/tools"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ProgressFunc 用于向调用方报告更新阶段和面向用户的说明。
type ProgressFunc func(phase string, message string)

// Paths 保存更新流程使用的绝对路径。
type Paths struct {
	ABGIRoot       string
	BetterGI       string
	Uploads        string
	Users          string
	HistoryVersion string
}

// PreparedPackage 保存已经校验并解压完成的更新包，等待调用方关闭 BetterGI 后覆盖。
type PreparedPackage struct {
	paths       Paths     // 中文注释：记录本次事务解析出的绝对目录。
	sourceRoot  string    // 中文注释：记录已校验的新版本文件根目录。
	extractRoot string    // 中文注释：记录临时解压目录，事务结束后统一清理。
	backupDone  bool      // 中文注释：标记本次 User 快照是否已经完成。
	cleanupOnce sync.Once // 中文注释：保证临时目录只清理一次。
}

// updateMutex 串行化在线更新、手动上传和历史版本回滚。
var updateMutex sync.Mutex

// WithUpdateLock 在同一把更新锁内执行下载后的替换或历史回滚。
func WithUpdateLock(fn func() error) error {
	updateMutex.Lock()
	defer updateMutex.Unlock()
	return fn()
}

// ApplyPackage 使用更新锁将 BetterGI 压缩包安全安装到目标目录。
func ApplyPackage(packagePath string, betterGIPath string, abgiRoot string, progress ProgressFunc) error {
	return WithUpdateLock(func() error {
		return ApplyPackageLocked(packagePath, betterGIPath, abgiRoot, progress)
	})
}

// ApplyPackageLocked 在调用方已经持有更新锁时执行安装事务。
func ApplyPackageLocked(packagePath string, betterGIPath string, abgiRoot string, progress ProgressFunc) error {
	prepared, err := PreparePackageLocked(packagePath, betterGIPath, abgiRoot, progress)
	if err != nil {
		return err
	}
	defer prepared.Cleanup()
	if err := BackupPreparedPackageLocked(prepared, progress); err != nil {
		return err
	}
	return ApplyPreparedPackageLocked(prepared, progress)
}

// PreparePackageLocked 校验并解压更新包，但不会关闭 BetterGI 或修改正式安装目录。
func PreparePackageLocked(packagePath string, betterGIPath string, abgiRoot string, progress ProgressFunc) (*PreparedPackage, error) {
	paths, err := ResolvePaths(betterGIPath, abgiRoot)
	if err != nil {
		return nil, err
	}
	archivePath := strings.TrimSpace(packagePath)
	if !filepath.IsAbs(archivePath) {
		archivePath = filepath.Join(paths.ABGIRoot, archivePath)
	}
	archivePath, err = filepath.Abs(filepath.Clean(archivePath))
	if err != nil {
		return nil, fmt.Errorf("解析更新包绝对路径失败: %w", err)
	}
	if _, err := os.Stat(archivePath); err != nil {
		return nil, fmt.Errorf("更新包不存在: %w", err)
	}

	// 中文注释：先保存当前 User 快照，后续校验或解压失败时备份仍然保留。
	reportProgress(progress, "backup", "正在备份 User")
	if _, err := backupUser(paths); err != nil {
		return nil, err
	}

	// 中文注释：先校验压缩包，确保下载失败时不会关闭或改动正在运行的 BetterGI。
	reportProgress(progress, "validating", "正在校验 BGI 更新包")
	if err := tools.Validate7z(archivePath); err != nil {
		return nil, fmt.Errorf("更新包校验失败: %w", err)
	}

	// 解压目录放在 BetterGI 同一磁盘上，后续可以逐文件覆盖，避免整体重命名安装目录。
	transactionID := time.Now().Format("20060102-150405.000000000")
	transactionParent := filepath.Dir(paths.BetterGI)
	extractRoot := filepath.Join(transactionParent, ".abgi-update-"+transactionID+"-extract")
	cleanupExtract := true
	defer func() {
		if cleanupExtract {
			_ = os.RemoveAll(extractRoot)
		}
	}()

	// 清理同名的旧临时目录，避免上次异常退出留下的内容影响本次事务。
	if err := os.RemoveAll(extractRoot); err != nil {
		return nil, fmt.Errorf("清理解压临时目录失败: %w", err)
	}
	if err := os.MkdirAll(extractRoot, 0o755); err != nil {
		return nil, fmt.Errorf("创建解压临时目录失败: %w", err)
	}

	// 解压到临时目录，当前 BetterGI 目录在此阶段仍保持不变。
	reportProgress(progress, "validating", "正在解压并检查 BGI 文件")
	if err := tools.Un7z(archivePath, extractRoot); err != nil {
		return nil, fmt.Errorf("解压 BGI 更新包失败: %w", err)
	}
	sourceRoot, err := locateInstallRoot(extractRoot, filepath.Base(paths.BetterGI))
	if err != nil {
		return nil, err
	}
	if !fileExistsInsensitive(sourceRoot, "BetterGI.exe") {
		return nil, fmt.Errorf("更新包中未找到 BetterGI.exe")
	}

	cleanupExtract = false
	return &PreparedPackage{
		paths:       paths,
		sourceRoot:  sourceRoot,
		extractRoot: extractRoot,
		backupDone:  true,
	}, nil
}

// Cleanup 清理已经准备好的临时解压目录。
func (prepared *PreparedPackage) Cleanup() {
	if prepared == nil {
		return
	}
	prepared.cleanupOnce.Do(func() {
		_ = os.RemoveAll(prepared.extractRoot)
	})
}

// BackupPreparedPackageLocked 为本次准备好的更新包创建一次 User 快照。
func BackupPreparedPackageLocked(prepared *PreparedPackage, progress ProgressFunc) error {
	if prepared == nil {
		return errors.New("更新包准备结果为空")
	}
	if prepared.backupDone {
		return nil
	}
	// 中文注释：备份失败时不进入关闭进程和文件覆盖阶段，半成品由备份函数清理。
	reportProgress(progress, "backup", "正在备份 User")
	if _, err := backupUser(prepared.paths); err != nil {
		return err
	}
	prepared.backupDone = true
	return nil
}

// ApplyPreparedPackageLocked 在调用方已经关闭 BetterGI 后直接覆盖现有安装目录。
func ApplyPreparedPackageLocked(prepared *PreparedPackage, progress ProgressFunc) error {
	if prepared == nil {
		return errors.New("更新包准备结果为空")
	}
	if !prepared.backupDone {
		if err := BackupPreparedPackageLocked(prepared, progress); err != nil {
			return err
		}
	}
	// 中文注释：直接覆盖当前安装目录中的新版本文件，保留旧版本残留和 User/log 内容。
	reportProgress(progress, "replacing", "正在覆盖 BGI 文件，保留旧目录内容")
	if err := applyInstallInPlace(prepared.sourceRoot, prepared.paths.BetterGI); err != nil {
		return fmt.Errorf("覆盖 BGI 文件失败: %w", err)
	}
	reportProgress(progress, "done", "BGI 更新文件已替换")
	return nil
}

// ResolvePaths 从可执行文件目录和 BetterGI 配置生成所有绝对路径。
func ResolvePaths(betterGIPath string, abgiRoot string) (Paths, error) {
	root := strings.TrimSpace(abgiRoot)
	if root == "" {
		executable, err := os.Executable()
		if err != nil {
			return Paths{}, fmt.Errorf("获取 ABGI 可执行文件路径失败: %w", err)
		}
		root = filepath.Dir(executable)
	} else if !filepath.IsAbs(root) {
		// 中文注释：调用方传入相对 ABGI 根目录时，也按当前程序目录解析。
		executable, executableErr := os.Executable()
		if executableErr != nil {
			return Paths{}, fmt.Errorf("获取 ABGI 可执行文件路径失败: %w", executableErr)
		}
		root = filepath.Join(filepath.Dir(executable), root)
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return Paths{}, fmt.Errorf("解析 ABGI 根目录失败: %w", err)
	}
	root = filepath.Clean(root)

	target := strings.TrimSpace(betterGIPath)
	if target == "" {
		return Paths{}, errors.New("BetterGIAddress 为空，拒绝执行更新")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return Paths{}, fmt.Errorf("解析 BetterGI 目录失败: %w", err)
	}
	target = filepath.Clean(target)
	if isFilesystemRoot(target) {
		return Paths{}, fmt.Errorf("BetterGI 目录不能是磁盘根目录: %s", target)
	}
	if strings.EqualFold(target, root) {
		return Paths{}, fmt.Errorf("BetterGI 目录不能与 ABGI 程序目录相同: %s", target)
	}

	// 所有目录均从 ABGI 可执行文件目录派生，避免依赖终端当前工作目录。
	return Paths{
		ABGIRoot:       root,
		BetterGI:       target,
		Uploads:        filepath.Join(root, "uploads"),
		Users:          filepath.Join(root, "Users"),
		HistoryVersion: filepath.Join(root, "historyVersion"),
	}, nil
}

// backupUser 为当前 User 创建本次事务唯一的压缩快照，不处理 log。
func backupUser(paths Paths) (string, error) {
	timestamp := time.Now().Format("20060102-150405.000000000")
	userDir, userDirErr := bgipath.ResolveBetterGIUserDir(paths.BetterGI)
	if userDirErr != nil {
		return "", fmt.Errorf("解析 BetterGI User 目录失败: %w", userDirErr)
	}
	userBackup := filepath.Join(paths.Users, "User"+timestamp+".zip")
	backupComplete := false
	defer func() {
		// 中文注释：只在 User 备份本身失败时清理半成品，覆盖失败则保留完整快照。
		if !backupComplete {
			_ = os.Remove(userBackup)
		}
	}()

	if err := os.MkdirAll(filepath.Dir(userBackup), 0o755); err != nil {
		return "", fmt.Errorf("创建 User 备份目录失败: %w", err)
	}

	// 中文注释：缺失的 User 目录使用临时空目录打包，避免备份阶段改变正式安装目录。
	userSource := userDir
	temporaryUserRoot := ""
	if _, statErr := os.Stat(userDir); errors.Is(statErr, os.ErrNotExist) {
		userEntry := filepath.Join(paths.BetterGI, "User")
		shortcutEntry := filepath.Join(paths.BetterGI, "User.lnk")
		if exists(userEntry) || exists(shortcutEntry) {
			return "", fmt.Errorf("BetterGI User 链接目标不可用")
		}
		// 中文注释：临时空目录仍保留 User 根名，确保备份包结构与真实目录一致。
		temporaryUserRoot = filepath.Join(paths.Users, ".empty-user-"+timestamp)
		temporaryUser := filepath.Join(temporaryUserRoot, "User")
		if err := os.MkdirAll(temporaryUser, 0o755); err != nil {
			return "", fmt.Errorf("创建空 User 备份目录失败: %w", err)
		}
		userSource = temporaryUser
		defer os.RemoveAll(temporaryUserRoot)
	} else if statErr != nil {
		return "", fmt.Errorf("检查 BetterGI User 目录失败: %w", statErr)
	}
	var zipErr error
	if filepath.Base(filepath.Clean(userSource)) == "User" {
		// 中文注释：已有 User 命名目录沿用原打包方式，保持普通目录的兼容行为。
		zipErr = tools.ZipDir(userSource, userBackup, true)
	} else {
		// 中文注释：外置 User 目录统一写入 User 顶层目录，保证快照结构稳定。
		zipErr = tools.ZipDirWithRootName(userSource, userBackup, "User")
	}
	if err := zipErr; err != nil {
		return "", fmt.Errorf("备份 User 失败: %w", err)
	}
	backupComplete = true
	return userBackup, nil
}

// applyInstallInPlace 将解压后的新版本逐项覆盖到现有安装目录。
func applyInstallInPlace(sourceRoot string, currentRoot string) error {
	// 中文注释：当前目录不存在时只创建根目录，不删除也不搬走任何已有文件。
	if err := os.MkdirAll(currentRoot, 0o755); err != nil {
		return fmt.Errorf("创建 BetterGI 目录失败: %w", err)
	}
	entries, err := os.ReadDir(sourceRoot)
	if err != nil {
		return fmt.Errorf("读取新 BGI 目录失败: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		sourcePath := filepath.Join(sourceRoot, name)
		destinationPath := filepath.Join(currentRoot, name)
		// 中文注释：已有 User/log 是用户数据，整个顶层目录都跳过，防止新包覆盖配置和日志。
		userShortcutPath := filepath.Join(currentRoot, "User.lnk")
		if strings.EqualFold(name, "User") && (pathEntryExists(destinationPath) || pathEntryExists(userShortcutPath)) {
			continue
		}
		if protectedTopLevel(name) && exists(destinationPath) {
			continue
		}
		if err := copyInstallPath(sourcePath, destinationPath); err != nil {
			return fmt.Errorf("覆盖文件 %s 失败: %w", destinationPath, err)
		}
	}
	// 中文注释：两类保护目录在新包和旧目录中都不存在时仍创建空目录，保证安装结构稳定。
	for _, name := range []string{"User", "log"} {
		destinationPath := filepath.Join(currentRoot, name)
		if !exists(destinationPath) && !(strings.EqualFold(name, "User") && pathEntryExists(filepath.Join(currentRoot, "User.lnk"))) {
			if err := os.MkdirAll(destinationPath, 0o755); err != nil {
				return fmt.Errorf("创建空 %s 目录失败: %w", name, err)
			}
		}
	}
	return nil
}

// pathEntryExists 使用 Lstat 判断路径项本身是否存在，包括失效符号链接。
func pathEntryExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// copyInstallPath 递归复制更新包路径，并对每个文件采用同目录临时文件替换。
func copyInstallPath(source string, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return copySymlinkAtomic(source, destination)
	}
	if !info.IsDir() {
		return copyFileAtomic(source, destination, info.Mode())
	}
	if err := ensureDirectory(destination, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		childSource := filepath.Join(source, entry.Name())
		childDestination := filepath.Join(destination, entry.Name())
		if err := copyInstallPath(childSource, childDestination); err != nil {
			return err
		}
	}
	return nil
}

// ensureDirectory 确保目标路径是目录；文件与目录类型冲突时只替换冲突路径。
func ensureDirectory(path string, mode os.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		return os.MkdirAll(path, mode.Perm())
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	if err := removeExistingPath(path); err != nil {
		return err
	}
	return os.MkdirAll(path, mode.Perm())
}

// copyFileAtomic 将文件写入目标目录中的临时文件后再替换目标，避免留下半截文件。
func copyFileAtomic(source string, destination string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	tempFile, err := os.CreateTemp(filepath.Dir(destination), "."+filepath.Base(destination)+".abgi-copy-*")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	cleanupTemp := true
	defer func() {
		_ = tempFile.Close()
		if cleanupTemp {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := io.Copy(tempFile, input); err != nil {
		return err
	}
	// 中文注释：尽量把完整内容刷入磁盘后再替换，减少机器断电留下半文件的概率。
	if err := tempFile.Sync(); err != nil {
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	// 中文注释：新包文件不能把旧目录整体删掉，否则目录中的旧残留文件会丢失；
	// 中文注释：遇到文件与目录冲突时报告具体路径，让本次更新停在冲突处。
	if destinationInfo, statErr := os.Lstat(destination); statErr == nil &&
		destinationInfo.IsDir() && destinationInfo.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("目标路径是目录，无法覆盖为文件")
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	if err := removeExistingPath(destination); err != nil {
		return err
	}
	if err := os.Rename(tempPath, destination); err != nil {
		return err
	}
	cleanupTemp = false
	// 中文注释：临时文件默认权限较严格，替换后恢复更新包中的基础权限位。
	if err := os.Chmod(destination, mode.Perm()); err != nil {
		return err
	}
	return nil
}

// copySymlinkAtomic 复制符号链接；Windows 普通安装包通常不包含此类文件。
func copySymlinkAtomic(source string, destination string) error {
	target, err := os.Readlink(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	// 中文注释：符号链接也不能覆盖现有目录，避免误删目录内未被新包覆盖的旧文件。
	if destinationInfo, statErr := os.Lstat(destination); statErr == nil &&
		destinationInfo.IsDir() && destinationInfo.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("目标路径是目录，无法覆盖为符号链接")
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	if err := removeExistingPath(destination); err != nil {
		return err
	}
	if err := os.Symlink(target, destination); err != nil {
		return err
	}
	return nil
}

// removeExistingPath 删除单个文件或符号链接冲突；不会递归删除旧目录及其残留文件。
func removeExistingPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("目标路径是目录，拒绝递归删除: %s", path)
	}
	return os.Remove(path)
}

// locateInstallRoot 兼容压缩包直接放文件或包含一层 BetterGI 根目录的两种格式。
func locateInstallRoot(extractRoot string, expectedBase string) (string, error) {
	if fileExistsInsensitive(extractRoot, "BetterGI.exe") {
		return extractRoot, nil
	}
	expected := filepath.Join(extractRoot, expectedBase)
	if fileExistsInsensitive(expected, "BetterGI.exe") {
		return expected, nil
	}
	entries, err := os.ReadDir(extractRoot)
	if err != nil {
		return "", fmt.Errorf("读取更新包解压目录失败: %w", err)
	}
	var candidate string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(extractRoot, entry.Name())
		if !fileExistsInsensitive(path, "BetterGI.exe") {
			continue
		}
		if candidate != "" {
			return "", errors.New("更新包包含多个 BetterGI 根目录，无法确定安装目录")
		}
		candidate = path
	}
	if candidate == "" {
		return "", errors.New("更新包根目录无效，未找到 BetterGI.exe")
	}
	return candidate, nil
}

// protectedTopLevel 判断顶层保护目录名称，Windows 大小写不敏感。
func protectedTopLevel(name string) bool {
	return strings.EqualFold(name, "User") || strings.EqualFold(name, "log")
}

// fileExistsInsensitive 判断目录下指定文件是否存在并兼容大小写差异。
func fileExistsInsensitive(root string, name string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) {
			return !entry.IsDir()
		}
	}
	return false
}

// exists 判断文件或目录是否存在。
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// isFilesystemRoot 防止错误配置导致删除或替换磁盘根目录。
func isFilesystemRoot(path string) bool {
	clean := filepath.Clean(path)
	root := filepath.VolumeName(clean) + string(os.PathSeparator)
	return clean == root || clean == string(os.PathSeparator)
}

// reportProgress 允许调用方不传回调，便于历史调用兼容。
func reportProgress(progress ProgressFunc, phase string, message string) {
	if progress != nil {
		progress(phase, message)
	}
}
