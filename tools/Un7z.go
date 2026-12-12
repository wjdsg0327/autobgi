package tools

import (
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

//go:embed 7zr.exe
var sevenZipExe embed.FS

// 把内置的 7zr.exe 写到临时文件
func extract7zr() (string, error) {
	f, err := sevenZipExe.Open("7zr.exe")
	if err != nil {
		return "", err
	}
	defer f.Close()

	tmpFile, err := os.CreateTemp("", "7zr-*.exe")
	if err != nil {
		return "", err
	}
	defer tmpFile.Close()

	if _, err := io.Copy(tmpFile, f); err != nil {
		return "", err
	}

	// 设置可执行权限（Windows忽略，但无害）
	_ = os.Chmod(tmpFile.Name(), 0755)

	return tmpFile.Name(), nil
}

func Un7z(src7z, dstDir string) error {
	// 中文注释：先把嵌入的 7zr.exe 写出到临时文件，避免依赖用户机器上的 7-Zip。
	zedExePath, err := extract7zr()
	if err != nil {
		return fmt.Errorf("写出7zr失败: %w", err)
	}
	defer os.Remove(zedExePath) // 中文注释：解压完成后删除临时解压程序。

	// 中文注释：统一把源文件和目标目录转换为绝对路径，避免终端工作目录变化。
	absSrc, err := filepath.Abs(filepath.Clean(src7z))
	if err != nil {
		return fmt.Errorf("解析 7z 源文件路径失败: %w", err)
	}
	absDst, err := filepath.Abs(filepath.Clean(dstDir))
	if err != nil {
		return fmt.Errorf("解析 7z 目标目录失败: %w", err)
	}
	if _, err := os.Stat(absSrc); err != nil {
		return fmt.Errorf("7z 源文件不存在: %w", err)
	}
	if err := os.MkdirAll(absDst, os.ModePerm); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}

	// 中文注释：捕获 7zr 输出并返回给上层，避免真实错误只出现在终端。
	cmd := exec.Command(zedExePath, "x", absSrc, fmt.Sprintf("-o%s", absDst))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // 中文注释：后台运行 7zr，避免更新时弹出终端窗口。
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return fmt.Errorf("解压失败: %w；7zr输出: %s", runErr, detail)
		}
		return fmt.Errorf("解压失败: %w", runErr)
	}

	return nil
}

// Validate7z 使用内嵌 7zr 测试压缩包完整性，不向目标目录写入文件。
func Validate7z(src7z string) error {
	// 中文注释：先解析绝对源路径，避免校验的文件与下载文件不是同一个。
	absSrc, err := filepath.Abs(filepath.Clean(src7z))
	if err != nil {
		return fmt.Errorf("解析 7z 校验路径失败: %w", err)
	}
	if _, err := os.Stat(absSrc); err != nil {
		return fmt.Errorf("7z 校验文件不存在: %w", err)
	}

	// 中文注释：每次校验都使用临时 7zr，并把输出带回调用方用于诊断。
	zedExePath, err := extract7zr()
	if err != nil {
		return fmt.Errorf("写出 7zr 校验程序失败: %w", err)
	}
	defer os.Remove(zedExePath) // 中文注释：校验结束后清理临时程序。

	cmd := exec.Command(zedExePath, "t", absSrc)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // 中文注释：后台运行完整性校验，避免弹出终端窗口。
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return fmt.Errorf("7z完整性校验失败: %w；7zr输出: %s", runErr, detail)
		}
		return fmt.Errorf("7z完整性校验失败: %w", runErr)
	}
	return nil
}
