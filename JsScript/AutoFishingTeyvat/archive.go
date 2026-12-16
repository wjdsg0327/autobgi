package AutoFishingTeyvat // 提供提瓦特自动钓鱼冷却记录的安全备份和清理。

import (
	"auto-bgi/bgipath" // 引入记录文件操作和并发保护所需标准库。
	"bytes"            // 比较写入前后的记录文件，避免覆盖脚本新写入的数据。
	"encoding/json"    // 编码清理后的记录对象。
	"fmt"              // 生成备份文件名和错误说明。
	"os"               // 读取、备份和替换记录文件。
	"path/filepath"    // 安全拼接 BetterGI 脚本目录。
	"strings"          // 校验记录标识和点位键。
	"sync"             // 串行化 ABGI 内部的记录修改。
	"time"             // 生成可排序的备份时间戳。
) // 结束标准库导入。

type ArchiveResetRequest struct { // 表示一次冷却记录清理请求。
	Profile string `json:"profile"` // 要修改的记录标识。
	Key     string `json:"key"`     // 要修改的点位键，清理整条记录标识时为空。
	Period  string `json:"period"`  // Daytime、Nighttime 或 all。
} // 结束清理请求结构定义。

type ArchiveMutationResult struct { // 返回记录文件修改结果。
	BackupFile string `json:"backupFile"` // 本次操作自动创建的备份相对路径。
	Profile    string `json:"profile"`    // 实际修改的记录标识。
	Key        string `json:"key"`        // 实际修改的点位键。
	Period     string `json:"period"`     // 实际清理的时段或 all。
} // 结束记录修改结果定义。

var archiveWriteMutex sync.Mutex // 同一进程内串行修改 archive.json，避免互相覆盖。

func dashboardArchivePath(root string) (string, error) { // 计算并校验脚本冷却记录路径。
	if !filepath.IsAbs(root) || strings.TrimSpace(root) == "" { // 要求调用方使用已配置的绝对目录。
		return "", ErrInvalidRoot // 拒绝相对路径和空目录。
	} // 完成根目录检查。
	return bgipath.ResolveBetterGIUserSubpath(root, "JsScript", "AutoFishingTeyvat", "assets", "archive.json") // 返回固定脚本记录文件。
} // 结束记录路径计算。

func dashboardValidateArchiveRequest(request ArchiveResetRequest) error { // 校验记录清理请求的范围。
	if len(request.Profile) > 1024 || strings.ContainsRune(request.Profile, 0) || strings.TrimSpace(request.Profile) == "" { // 记录标识必须是有限的非空文本。
		return settingsError(400, "记录标识无效") // 拒绝无法安全定位的标识。
	} // 完成记录标识校验。
	if len(request.Key) > 4096 || strings.ContainsRune(request.Key, 0) { // 点位键只作为 JSON 键使用，也限制异常长度。
		return settingsError(400, "钓鱼点位键无效") // 拒绝异常输入。
	} // 完成点位键校验。
	if request.Period != "Daytime" && request.Period != "Nighttime" && request.Period != "all" { // 只允许脚本使用的两个时段或整条记录。
		return settingsError(400, "清理时段必须是 Daytime、Nighttime 或 all") // 给出明确参数提示。
	} // 完成时段校验。
	if request.Period == "all" && request.Key != "" { // 整条记录清理不接受点位键。
		return settingsError(400, "清理整条记录时不能指定点位键") // 阻止语义混合的请求。
	} // 完成整条记录参数校验。
	if request.Period != "all" && request.Key == "" { // 单时段清理必须指定具体点位。
		return settingsError(400, "清理单个时段时必须指定点位键") // 阻止误清理。
	} // 完成单点位参数校验。
	return nil // 请求范围合法。
} // 结束请求校验。

func dashboardCreateArchiveBackup(path string) (string, error) { // 为当前记录创建同目录备份。
	data, err := dashboardReadLimitedFile(path) // 读取完整记录以保证备份可直接恢复。
	if err != nil {                             // 处理记录不存在或读取失败。
		if os.IsNotExist(err) { // 尚未运行过脚本时没有可备份记录。
			return "", settingsError(404, "尚未找到钓鱼 CD 记录") // 向页面返回可理解的提示。
		} // 完成缺失文件分支。
		return "", fmt.Errorf("读取钓鱼 CD 记录失败: %w", err) // 保留底层读取错误。
	} // 完成记录读取。
	info, err := os.Stat(path) // 获取原记录权限。
	if err != nil {            // 处理记录在读取后被删除的情况。
		return "", fmt.Errorf("读取钓鱼 CD 记录信息失败: %w", err) // 不创建不完整备份。
	} // 完成文件信息读取。
	stamp := time.Now().Format("20060102-150405.000")                          // 使用本地时间生成可排序的备份标识。
	backupName := fmt.Sprintf("archive.json.backup-%s", stamp)                 // 备份文件仍放在脚本 assets 目录中。
	backupPath := filepath.Join(filepath.Dir(path), backupName)                // 保持备份与源文件同一目录。
	if err := os.WriteFile(backupPath, data, info.Mode().Perm()); err != nil { // 按原文件权限写入完整副本。
		return "", fmt.Errorf("写入钓鱼 CD 备份失败: %w", err) // 不报告虚假的备份成功。
	} // 完成备份写入。
	return filepath.ToSlash(filepath.Join("assets", backupName)), nil // 返回相对 AutoFishingTeyvat 脚本目录的路径。
} // 结束记录备份。

func dashboardWriteArchive(path string, original []byte, archive fishingArchive) error { // 以原子替换方式保存清理后的记录。
	latest, err := dashboardReadLimitedFile(path) // 在写入前重新读取文件，防止覆盖脚本刚写入的记录。
	if err != nil {                               // 处理文件被删除或读取失败。
		return fmt.Errorf("保存前读取钓鱼 CD 记录失败: %w", err) // 不继续替换目标文件。
	} // 完成保存前读取。
	if !bytes.Equal(latest, original) { // 文件内容发生变化时要求用户刷新后重试。
		return settingsError(409, "钓鱼 CD 记录已变化，请刷新后重试") // 避免覆盖 BetterGI 最新记录。
	} // 完成并发内容检查。
	output, err := json.MarshalIndent(archive, "", "  ") // 生成稳定可读的 JSON。
	if err != nil {                                      // 防御异常记录对象编码失败。
		return fmt.Errorf("编码钓鱼 CD 记录失败: %w", err) // 保留原文件不变。
	} // 完成 JSON 编码。
	output = append(output, '\n') // 保持脚本记录的末尾换行。
	info, err := os.Stat(path)    // 读取原文件权限。
	if err != nil {               // 处理文件在并发检查后被删除的情况。
		return fmt.Errorf("读取钓鱼 CD 记录权限失败: %w", err) // 不创建新的记录文件。
	} // 完成权限读取。
	temporary, err := os.CreateTemp(filepath.Dir(path), ".autofishing-archive-*.tmp") // 在同一目录创建待替换文件。
	if err != nil {                                                                   // 处理目录不可写等情况。
		return fmt.Errorf("创建钓鱼 CD 临时文件失败: %w", err) // 保留原始记录。
	} // 完成临时文件创建。
	temporaryPath := temporary.Name()                           // 保存临时路径供替换和清理。
	defer os.Remove(temporaryPath)                              // 所有失败路径都清理临时文件。
	if err := temporary.Chmod(info.Mode().Perm()); err != nil { // 保留原记录权限。
		temporary.Close()                              // 权限失败时立即关闭句柄。
		return fmt.Errorf("设置钓鱼 CD 临时文件权限失败: %w", err) // 不替换原始记录。
	} // 完成临时权限设置。
	if _, err := temporary.Write(output); err != nil { // 写入完整的新记录内容。
		temporary.Close()                            // 写入失败时关闭句柄。
		return fmt.Errorf("写入钓鱼 CD 临时文件失败: %w", err) // 不替换原始记录。
	} // 完成临时文件写入。
	if err := temporary.Sync(); err != nil { // 替换前同步文件内容。
		temporary.Close()                            // 同步失败时关闭句柄。
		return fmt.Errorf("同步钓鱼 CD 临时文件失败: %w", err) // 不替换原始记录。
	} // 完成临时文件同步。
	if err := temporary.Close(); err != nil { // Windows 替换前释放临时文件句柄。
		return fmt.Errorf("关闭钓鱼 CD 临时文件失败: %w", err) // 不替换原始记录。
	} // 完成临时文件关闭。
	if err := settingsReplaceFile(temporaryPath, path); err != nil { // 复用配置文件的同目录原子替换实现。
		return fmt.Errorf("替换钓鱼 CD 记录失败: %w", err) // 返回系统占用或权限原因。
	} // 完成记录替换。
	return nil // 清理后的记录已经安全落盘。
} // 结束原子保存。

func ResetArchive(root string, request ArchiveResetRequest) (ArchiveMutationResult, error) { // 清理指定记录并自动保留备份。
	archiveWriteMutex.Lock()                                         // 串行保护当前进程内的记录修改。
	defer archiveWriteMutex.Unlock()                                 // 所有返回路径都释放写锁。
	if err := dashboardValidateArchiveRequest(request); err != nil { // 先验证清理范围。
		return ArchiveMutationResult{}, err // 非法请求不读取或修改文件。
	} // 完成参数校验。
	path, err := dashboardArchivePath(root) // 计算当前脚本的记录路径。
	if err != nil {                         // 处理未配置目录。
		return ArchiveMutationResult{}, err // 返回明确的目录错误。
	} // 完成路径计算。
	original, err := dashboardReadLimitedFile(path) // 保留并发比较用的原始文件内容。
	if err != nil {                                 // 处理尚无记录或文件不可读。
		if os.IsNotExist(err) { // 记录文件不存在时不能执行清理。
			return ArchiveMutationResult{}, settingsError(404, "尚未找到钓鱼 CD 记录") // 提示用户先运行脚本或刷新页面。
		} // 完成缺失记录处理。
		return ArchiveMutationResult{}, fmt.Errorf("读取钓鱼 CD 记录失败: %w", err) // 保留实际读取错误。
	} // 完成记录读取。
	archive, err := dashboardLoadArchive(path) // 使用与看板相同的结构校验。
	if err != nil {                            // 记录损坏时拒绝覆盖。
		return ArchiveMutationResult{}, err // 保留原文件供用户备份排查。
	} // 完成记录结构检查。
	entries, exists := archive[request.Profile] // 定位目标记录标识。
	if !exists {                                // 不对不存在的标识静默创建记录。
		return ArchiveMutationResult{}, settingsError(404, "记录标识不存在") // 提示用户重新选择。
	} // 完成记录标识定位。
	if request.Period == "all" { // 清理整个记录标识。
		delete(archive, request.Profile) // 删除该标识下的全部昼夜记录。
	} else { // 清理单个点位的一个昼夜时段。
		periods, pointExists := entries[request.Key] // 定位具体点位。
		if !pointExists {                            // 不对不存在点位创建空记录。
			return ArchiveMutationResult{}, settingsError(404, "记录标识中不存在该钓鱼点") // 返回明确提示。
		} // 完成点位定位。
		periods[request.Period] = json.RawMessage("null") // 使用脚本可识别的 null 表示未记录。
		entries[request.Key] = periods                    // 写回当前点位的时段对象。
		archive[request.Profile] = entries                // 写回当前记录标识。
	} // 完成目标范围清理。
	backupFile, err := dashboardCreateArchiveBackup(path) // 修改前自动创建可恢复备份。
	if err != nil {                                       // 备份失败时不修改原始记录。
		return ArchiveMutationResult{}, err // 保证清理操作具备回退依据。
	} // 完成自动备份。
	if err := dashboardWriteArchive(path, original, archive); err != nil { // 以原子方式保存清理结果。
		return ArchiveMutationResult{}, err // 原始记录保持不变或由原子替换保证完整。
	} // 完成清理写入。
	return ArchiveMutationResult{BackupFile: backupFile, Profile: request.Profile, Key: request.Key, Period: request.Period}, nil // 返回可展示的操作结果。
} // 结束记录清理。

func BackupArchive(root string) (ArchiveMutationResult, error) { // 手动备份当前钓鱼冷却记录。
	archiveWriteMutex.Lock()                // 与清理操作共用写锁，避免备份半写入文件。
	defer archiveWriteMutex.Unlock()        // 所有返回路径都释放写锁。
	path, err := dashboardArchivePath(root) // 计算当前脚本记录路径。
	if err != nil {                         // 处理未配置目录。
		return ArchiveMutationResult{}, err // 返回明确的目录错误。
	} // 完成路径计算。
	backupFile, err := dashboardCreateArchiveBackup(path) // 创建完整记录副本。
	if err != nil {                                       // 备份失败时返回具体原因。
		return ArchiveMutationResult{}, err // 不报告虚假成功。
	} // 完成备份操作。
	return ArchiveMutationResult{BackupFile: backupFile}, nil // 返回相对路径供页面展示。
} // 结束手动备份。
