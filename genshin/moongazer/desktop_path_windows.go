//go:build windows

package moongazer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const desktopFilename = "Moongazer.exe"

// desktopExecutable 将已保存的项目位置对应到桌面程序。首次打开项目时数据库可以尚未创建。
func desktopExecutable(location string) (string, error) {
	path, err := desktopLocalPath(strings.TrimSpace(location))
	if err != nil {
		return "", err
	}
	switch {
	case strings.EqualFold(filepath.Base(path), desktopFilename):
		return verifiedDesktopFile(path)
	case strings.EqualFold(filepath.Base(path), dbName):
		return desktopForDatabase(path)
	}
	// 明确选择的项目目录优先使用自己的程序。即使该程序无效，也不能改为启动其他副本。
	exe := filepath.Join(path, desktopFilename)
	if _, err := os.Lstat(exe); !errors.Is(err, os.ErrNotExist) {
		return verifiedDesktopFile(exe)
	}
	return desktopForDatabase(filepath.Join(path, dbName))
}

// desktopLocalPath 逐级检查真实本机目录，避免访问 UNC、映射网络盘或经目录联接跳转的位置。
func desktopLocalPath(path string) (string, error) {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || !localPath(path) || strings.Contains(path[2:], ":") {
		return "", errors.New("请选择本机磁盘上望月程序或项目目录的绝对路径")
	}
	root := volume + `\`
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", err
	}
	switch windows.GetDriveType(rootPtr) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK, windows.DRIVE_CDROM:
	default:
		return "", errors.New("望月程序必须位于本机磁盘")
	}
	// 从盘符向下检查，遇到重解析点即停止，避免在检查后续文件时先访问链接目标。
	path = filepath.Clean(path)
	current := root
	for part := range strings.SplitSeq(path[len(root):], `\`) {
		if part == "" {
			continue
		}
		if !filepath.IsLocal(part) || strings.ContainsAny(part, `<>"|?*`) || strings.TrimRight(part, " .") != part {
			return "", errors.New("望月程序路径包含无效的 Windows 文件名")
		}
		current = filepath.Join(current, part)
		name, err := windows.UTF16PtrFromString(current)
		if err != nil {
			return "", err
		}
		attrs, err := windows.GetFileAttributes(name)
		if err != nil {
			return "", fmt.Errorf("读取望月路径 %s 失败：%w", current, err)
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return "", errors.New("望月程序路径包含链接或重解析点，请选择其实际本机目录")
		}
	}
	return path, nil
}

// desktopForDatabase 对旧配置只接受便携包规定的相邻布局，或该 Windows 用户安装版当前使用的同一文件。
func desktopForDatabase(path string) (string, error) {
	const chooseProject = "请在望月设置中选择包含 Moongazer.exe 的项目目录"
	db, err := desktopLocalPath(path)
	if err != nil {
		return "", errors.New(chooseProject)
	}
	configuredFile, err := os.Stat(db)
	if err != nil || !configuredFile.Mode().IsRegular() {
		return "", errors.New(chooseProject)
	}
	dir := filepath.Dir(db)
	if strings.EqualFold(filepath.Base(dir), "app-data") {
		project := filepath.Dir(dir)
		marker, err := desktopLocalPath(filepath.Join(project, "portable"))
		if err == nil && regularFile(marker) {
			return verifiedDesktopFile(filepath.Join(project, desktopFilename))
		}
	}
	// 安装版可能迁移过数据目录。沿用读取页的目录指针，先核实该指针本身也在本地。
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		if _, err := desktopLocalPath(filepath.Join(roaming, appID, "data-location")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", errors.New(chooseProject)
		}
	}
	installed, err := desktopLocalPath(installedDatabase())
	if err != nil {
		return "", errors.New(chooseProject)
	}
	installedFile, err := os.Stat(installed)
	if err != nil || !os.SameFile(configuredFile, installedFile) {
		return "", errors.New(chooseProject)
	}
	// 有便携标记的程序使用自己的 app-data，即使放在默认安装目录也不能用来控制安装版。
	project, err := installedDesktopDirectory()
	if err != nil {
		return "", err
	}
	if _, err := desktopLocalPath(filepath.Join(project, "portable")); !errors.Is(err, os.ErrNotExist) {
		return "", errors.New(chooseProject)
	}
	return verifiedDesktopFile(filepath.Join(project, desktopFilename))
}

// installedDesktopDirectory 读取望月按用户安装的 NSIS 记录；首次安装的默认位置位于 LocalAppData 下。
func installedDesktopDirectory() (string, error) {
	const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Moongazer`
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return desktopLocalPath(filepath.Join(os.Getenv("LOCALAPPDATA"), "Moongazer"))
	}
	if err != nil {
		return "", fmt.Errorf("读取望月安装记录失败：%w", err)
	}
	defer key.Close()
	dir, _, err := key.GetStringValue("InstallLocation")
	if err != nil {
		return "", fmt.Errorf("读取望月安装目录失败：%w", err)
	}
	// NSIS 写入的目录可能带一对引号，此值只作为目录，始终使用固定的桌面程序文件名。
	return desktopLocalPath(strings.Trim(strings.TrimSpace(dir), `"`))
}

// isManagedCopyPath 识别望月放在 Program Files 下的提权同步助手或免 UAC 启动副本目录。
func isManagedCopyPath(path string) bool {
	dir := filepath.Dir(path)
	appDir := filepath.Dir(dir)
	parent := filepath.Base(filepath.Dir(appDir))
	return strings.HasPrefix(strings.ToUpper(filepath.Base(dir)), "S-1-") &&
		strings.EqualFold(filepath.Base(appDir), appID) &&
		(strings.EqualFold(parent, "Moongazer") || strings.EqualFold(parent, "Moongazer App"))
}

// verifiedDesktopFile 核对用户选择的项目程序，拒绝把提权运行副本作为项目目录。
func verifiedDesktopFile(path string) (string, error) {
	path, err := verifiedDesktopBinary(path)
	if err != nil {
		return "", err
	}
	// 上游在 Program Files/Moongazer 或 Program Files/Moongazer App 的应用标识/用户 SID 下保存同名副本。
	if isManagedCopyPath(path) {
		return "", errors.New("此位置是望月提权运行副本，请选择桌面客户端的项目目录")
	}
	return path, nil
}

// verifiedDesktopBinary 核对本机普通文件、完整文件名和程序自己的 Windows 产品信息。
func verifiedDesktopBinary(path string) (string, error) {
	path, err := desktopLocalPath(path)
	if err != nil {
		return "", err
	}
	// 从打开的句柄取得普通文件的实际位置。短文件名、盘符别名最终对应到同一个客户端。
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开望月程序失败：%w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("请选择本机的 Moongazer.exe 程序文件")
	}
	var final [32768]uint16
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &final[0], uint32(len(final)), 0)
	if err != nil || n == 0 || n >= uint32(len(final)) {
		return "", errors.New("无法确认望月程序的实际本机路径")
	}
	path = strings.TrimPrefix(windows.UTF16ToString(final[:n]), `\\?\`)
	if !localPath(path) || !strings.EqualFold(filepath.Base(path), desktopFilename) {
		return "", errors.New("请选择本机的 Moongazer.exe 程序文件")
	}
	if !desktopProductMatches(path) {
		return "", errors.New("文件产品信息与望月桌面客户端不符，请选择望月发行包中的 Moongazer.exe")
	}
	return path, nil
}

// elevatedDesktopCopy 解析与当前项目程序配对的望月免 UAC 提权运行副本路径。
func elevatedDesktopCopy(exe string, owner *windows.SID) string {
	if owner == nil {
		return ""
	}
	programFiles := strings.TrimSpace(os.Getenv("ProgramFiles"))
	if programFiles == "" {
		programFiles = strings.TrimSpace(os.Getenv("ProgramW6432"))
	}
	return elevatedDesktopCopyIn(programFiles, exe, owner.String())
}

// elevatedDesktopCopyIn 在指定 ProgramFiles 根目录下校验 origin.json 与副本签名，返回规范化的副本路径。
func elevatedDesktopCopyIn(programFiles, exe, sid string) string {
	programFiles = strings.TrimSpace(programFiles)
	exe = strings.TrimSpace(exe)
	sid = strings.TrimSpace(sid)
	if programFiles == "" || exe == "" || sid == "" {
		return ""
	}
	copyDir, err := desktopLocalPath(filepath.Join(programFiles, "Moongazer App", appID, sid))
	if err != nil {
		return ""
	}
	const maxOriginSize = 64 << 10
	originPath, err := desktopLocalPath(filepath.Join(copyDir, "origin.json"))
	if err != nil {
		return ""
	}
	file, err := os.Open(originPath)
	if err != nil {
		return ""
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxOriginSize {
		file.Close()
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(file, maxOriginSize+1))
	file.Close()
	if err != nil || len(data) > maxOriginSize {
		return ""
	}
	var origin struct {
		Exe string `json:"exe"`
	}
	if err := json.Unmarshal(data, &origin); err != nil {
		return ""
	}
	originRaw := strings.TrimSpace(origin.Exe)
	if originRaw == "" {
		return ""
	}
	originChecked, err := desktopLocalPath(originRaw)
	if err != nil {
		return ""
	}
	originExe, err := filepath.EvalSymlinks(originChecked)
	if err != nil {
		return ""
	}
	if originExe != exe {
		originInfo, originErr := os.Stat(originExe)
		exeInfo, exeErr := os.Stat(exe)
		if originErr != nil || exeErr != nil || !os.SameFile(originInfo, exeInfo) {
			return ""
		}
	}
	// 副本位于受保护的 Program Files/Moongazer App 目录，仅校验二进制身份，不走项目目录拦截。
	copyExe, err := verifiedDesktopBinary(filepath.Join(copyDir, desktopFilename))
	if err != nil {
		return ""
	}
	normalized, err := filepath.EvalSymlinks(copyExe)
	if err != nil {
		return ""
	}
	return normalized
}

// desktopProductMatches 根据 PE 版本资源核对产品和厂商，只识别程序身份，不限制望月版本号。
func desktopProductMatches(path string) bool {
	var handle windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &handle)
	if err != nil || size == 0 || size > 4<<20 {
		return false
	}
	data := make([]byte, size)
	block := unsafe.Pointer(&data[0])
	if err := windows.GetFileVersionInfo(path, 0, size, block); err != nil {
		return false
	}
	// Translation 每项由语言、代码页两个 WORD 组成，使用文件自己的语言表而非系统显示语言。
	var translations *uint16
	var bytes uint32
	if err := windows.VerQueryValue(block, `\VarFileInfo\Translation`, unsafe.Pointer(&translations), &bytes); err != nil || translations == nil || bytes < 4 || bytes%4 != 0 || bytes > size {
		return false
	}
	locales := unsafe.Slice(translations, bytes/2)
	for i := 0; i < len(locales); i += 2 {
		prefix := fmt.Sprintf(`\StringFileInfo\%04x%04x\`, locales[i], locales[i+1])
		value := func(key string) string {
			var text *uint16
			var length uint32
			if err := windows.VerQueryValue(block, prefix+key, unsafe.Pointer(&text), &length); err != nil || text == nil || length > size/2 {
				return ""
			}
			return strings.TrimSpace(windows.UTF16ToString(unsafe.Slice(text, length)))
		}
		if strings.EqualFold(value("ProductName"), "Moongazer") && strings.EqualFold(value("CompanyName"), "Capybara_sea") {
			return true
		}
	}
	return false
}
