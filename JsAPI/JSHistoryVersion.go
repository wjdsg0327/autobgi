package JsAPI

import (
	"auto-bgi/ScriptRepo"
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/bgiupdate"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/tools"
	"fmt"
	abgiCopy "github.com/otiai10/copy"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 备份历史版本
func BackupHistoryVersion(jsPath string, version string) string {
	//捕获异常
	defer func() {
		if err := recover(); err != nil {
			autoLog.Sugar.Errorf("备份历史版本失败: %v", err)
		}
	}()

	jsName := filepath.Base(jsPath)
	historyRoot := filepath.Join(".", "historyVersion")
	if strings.EqualFold(jsName, "BetterGI.7z") {
		// 中文注释：BGI 历史包固定保存到 ABGI 可执行文件目录，避免终端工作目录变化。
		paths, resolveErr := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
		if resolveErr != nil {
			autoLog.Sugar.Errorf("解析 BGI 历史目录失败: %v", resolveErr)
			return ""
		}
		historyRoot = paths.HistoryVersion
	}
	if err := os.MkdirAll(historyRoot, 0o755); err != nil {
		autoLog.Sugar.Errorf("创建历史版本目录失败: %v", err)
		return ""
	}

	err := abgiCopy.Copy(jsPath, filepath.Join(historyRoot, jsName+"-version-"+version))
	if err != nil {
		return ""
	}

	// 清理旧版本，仅保留最近5个 ---
	files, err := os.ReadDir(historyRoot)
	if err == nil {
		type fileInfo struct {
			name string
			time time.Time
		}
		var historyFiles []fileInfo

		// 1. 筛选出属于当前 jsName 的备份文件
		for _, f := range files {
			if !f.IsDir() && strings.HasPrefix(f.Name(), jsName+"-version-") {
				info, err := f.Info()
				if err == nil {
					historyFiles = append(historyFiles, fileInfo{f.Name(), info.ModTime()})
				}
			}
		}

		// 2. 按修改时间从新到旧排序
		sort.Slice(historyFiles, func(i, j int) bool {
			return historyFiles[i].time.After(historyFiles[j].time)
		})

		// 3. 如果超过5个，删除最早的
		if len(historyFiles) > 5 {
			for i := 5; i < len(historyFiles); i++ {
				oldFile := filepath.Join(historyRoot, historyFiles[i].name)
				if err := os.Remove(oldFile); err != nil {
					autoLog.Sugar.Errorf("清理历史版本失败: %s, 错误: %v", historyFiles[i].name, err)
				} else {
					autoLog.Sugar.Infof("已清理过期的历史版本: %s", historyFiles[i].name)
				}
			}
		} else {
			autoLog.Sugar.Infof("%s 版本少于5个", jsName)
		}
	}
	// ---------------------------------------

	autoLog.Sugar.Infof("历史版本备份成功：%s-%s", jsName, version)
	return "历史版本备份成功"

}

// 根据脚本名称查询历史版本
func QueryHistoryVersion(jsName string) ([]string, error) {

	historyRoot := filepath.Join(".", "historyVersion")
	prefixes := []string{jsName + "-version-"}
	if strings.EqualFold(strings.TrimSpace(jsName), "BetterGI") || strings.EqualFold(strings.TrimSpace(jsName), "BetterGI.7z") {
		// 中文注释：BGI 历史包与下载包统一使用绝对历史目录和 BetterGI.7z 前缀。
		paths, resolveErr := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
		if resolveErr != nil {
			return nil, resolveErr
		}
		historyRoot = paths.HistoryVersion
		prefixes = []string{"BetterGI.7z-version-", "BetterGI-version-"}
	}

	entries, err := os.ReadDir(historyRoot)
	if err != nil {
		fmt.Printf("读取目录失败: %v\n", err)
		return nil, err
	}

	var matchedFiles []string
	for _, entry := range entries {

		// 中文注释：脚本屋历史版本保存为目录，旧版 BGI 历史包保存为文件，两种结构都需要参与匹配。
		for _, prefix := range prefixes {
			if strings.HasPrefix(entry.Name(), prefix) {
				matchedFiles = append(matchedFiles, strings.TrimPrefix(entry.Name(), prefix))
				break
			}
		}
	}

	return matchedFiles, nil
}

// 版本回滚
func RollbackHistoryVersion(jsName string, version string) (string, error) {

	ScriptRepo.RepoLock.Lock()
	defer ScriptRepo.RepoLock.Unlock()

	// 仓库中 js 脚本目录
	subFolderPath, err := findSubFolder("./historyVersion", jsName+"-version-"+version)
	if err != nil {
		autoLog.Sugar.Errorf("查找子文件夹失败: %v", err)
		return fmt.Sprintf("未找到子文件夹: %s", jsName), err
	}

	// 本地 js 脚本目录
	targetPath, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", jsName)
	if err != nil {
		return "", err
	}

	// manifest 中指定的待备份文件或目录
	manifest, err := config.ReadManifest(subFolderPath)
	if err != nil {
		return err.Error(), err
	}
	files := manifest.SavedFiles

	// 备份路径
	backupRoot := filepath.Join("backups", jsName)

	//先删除旧备份文件
	err = os.RemoveAll(backupRoot)
	if err != nil {
		autoLog.Sugar.Errorf("旧文件删除失败：%s,错误：%s", jsName, err)
		return "", err
	}
	autoLog.Sugar.Infof("旧文件删除成功")

	// 开始备份
	for _, pattern := range files {
		fullPattern := filepath.Join(targetPath, pattern)
		matches, err := filepath.Glob(fullPattern)
		if err != nil {
			autoLog.Sugar.Warnf("路径匹配失败: %s, 错误: %v", fullPattern, err)
			continue
		}

		for _, match := range matches {
			relPath, _ := filepath.Rel(targetPath, match)
			dstPath := filepath.Join(backupRoot, relPath)

			err := abgiCopy.Copy(match, dstPath)
			if err != nil {
				autoLog.Sugar.Warnf("备份失败: %s -> %s, 错误: %v", match, dstPath, err)
			} else {
				autoLog.Sugar.Infof("备份成功: %s -> %s", match, dstPath)
			}
		}
	}

	// 删除原 js 脚本目录
	os.RemoveAll(targetPath)

	// 拷贝更新的 js 脚本目录
	err = abgiCopy.Copy(subFolderPath, targetPath)
	if err != nil {
		return err.Error(), err
	}

	// 4. 还原备份内容到新脚本目录
	for _, pattern := range files {
		backupPattern := filepath.Join(backupRoot, pattern)
		matches, err := filepath.Glob(backupPattern)
		if err != nil {
			autoLog.Sugar.Warnf("还原匹配失败: %s, 错误: %v", backupPattern, err)
			continue
		}

		for _, backupItem := range matches {
			relPath, _ := filepath.Rel(backupRoot, backupItem)
			restorePath := filepath.Join(targetPath, relPath)

			_ = os.MkdirAll(filepath.Dir(restorePath), os.ModePerm)

			if err := abgiCopy.Copy(backupItem, restorePath); err != nil {
				autoLog.Sugar.Warnf("还原失败: %s -> %s, 错误: %v", backupItem, restorePath, err)
			} else {
				autoLog.Sugar.Infof("还原成功: %s -> %s", backupItem, restorePath)
			}
		}
	}

	autoLog.Sugar.Infof("Js脚本: %s 版本回滚到: %s", jsName, version)
	return fmt.Sprintf("版本回滚到: %s", version), nil

}

// 查找 repo 目录下是否存在名为 targetFolder 的子文件夹
func findSubFolder(root string, targetFolder string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if entry.IsDir() && entry.Name() == targetFolder {
			return filepath.Join(root, entry.Name()), nil
		}
	}

	return "", fmt.Errorf("未找到子文件夹: %s", targetFolder)
}

// bgi 版本回滚
func BgiRollbackHistoryVersion(jsName string, version string) error {
	// 中文注释：历史回滚与在线更新共用同一把锁和目录切换事务，避免并发覆盖安装目录。
	paths, err := bgiupdate.ResolvePaths(config.Cfg.BetterGIAddress, "")
	if err != nil {
		return err
	}

	return bgiupdate.WithUpdateLock(func() error {
		// 中文注释：历史包定位也放在锁内，避免在线更新清理历史文件后才开始回滚。
		archivePath, err := findBgiHistoryArchive(paths.HistoryVersion, jsName, version)
		if err != nil {
			return err
		}
		// 中文注释：先校验并解压历史压缩包，准备失败时保持当前版本继续运行。
		prepared, err := bgiupdate.PreparePackageLocked(archivePath, paths.BetterGI, paths.ABGIRoot, nil)
		if err != nil {
			return err
		}
		defer prepared.Cleanup()
		if err := bgiupdate.BackupPreparedPackageLocked(prepared, nil); err != nil {
			return err
		}
		// 中文注释：回滚也必须关闭 BetterGI 自带更新器，避免它占用待覆盖的安装文件。
		if err := control.CloseSoftwareForUpdate(); err != nil {
			return err
		}
		if err := waitBetterGIExit(); err != nil {
			restartBetterGI(paths.BetterGI)
			return err
		}
		if err := bgiupdate.ApplyPreparedPackageLocked(prepared, nil); err != nil {
			// 中文注释：直接覆盖失败时保留已完成的文件更新，这里仅尝试启动当前目录中的 BetterGI。
			restartBetterGI(paths.BetterGI)
			return err
		}
		return nil
	})
}

// findBgiHistoryArchive 从绝对历史目录中解析用户选择的 BGI 历史包。
func findBgiHistoryArchive(historyRoot string, jsName string, version string) (string, error) {
	// 中文注释：只允许历史目录中的文件，拒绝通过版本参数拼接出目录外路径。
	historyRoot, err := filepath.Abs(filepath.Clean(historyRoot))
	if err != nil {
		return "", fmt.Errorf("解析 BGI 历史目录失败: %w", err)
	}
	entries, err := os.ReadDir(historyRoot)
	if err != nil {
		return "", fmt.Errorf("读取 BGI 历史版本失败: %w", err)
	}
	requested := strings.TrimSpace(version)
	requestedName := filepath.Base(requested)
	prefixes := []string{"BetterGI.7z-version-", "BetterGI-version-"}
	if strings.EqualFold(filepath.Ext(filepath.Base(jsName)), ".7z") {
		prefixes = append([]string{filepath.Base(jsName) + "-version-"}, prefixes...)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		matched := strings.EqualFold(name, requestedName)
		if !matched {
			for _, prefix := range prefixes {
				if strings.HasSuffix(name, prefix+requested) {
					matched = true
					break
				}
			}
		}
		if matched {
			return filepath.Join(historyRoot, name), nil
		}
	}
	return "", fmt.Errorf("未找到 BGI 历史版本: %s", version)
}

// toolsValidateBgiArchive 在 JsAPI 中保留清晰的错误边界，避免回滚误报为空错误。
func toolsValidateBgiArchive(archivePath string) error {
	if err := tools.Validate7z(archivePath); err != nil {
		return fmt.Errorf("历史 BGI 压缩包校验失败: %w", err)
	}
	return nil
}

// waitBetterGIExit 确认 taskkill 返回后进程已经退出。
func waitBetterGIExit() error {
	// 中文注释：同时等待主程序和自带更新器退出，确保回滚覆盖阶段不会遇到文件占用。
	processNames := []string{"BetterGI.exe", "BetterGI.update.exe"}
	for i := 0; i < 30; i++ {
		running := false
		for _, processName := range processNames {
			if control.CheckProcessRunning(processName) {
				running = true
				break
			}
		}
		if !running {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("BetterGI.exe 或 BetterGI.update.exe 进程未能在回滚前退出")
}

// restartBetterGI 在回滚失败后恢复当前仍然完整的安装目录。
func restartBetterGI(betterGIPath string) {
	executablePath := filepath.Join(betterGIPath, "BetterGI.exe")
	if _, err := os.Stat(executablePath); err == nil && !control.CheckProcessRunning("BetterGI.exe") {
		control.OpenSoftware(executablePath)
	}
}
