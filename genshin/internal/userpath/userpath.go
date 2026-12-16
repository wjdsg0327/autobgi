// Package userpath 提供 BetterGI User 目录定位及安全文件写入辅助函数。
package userpath

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve 返回 BetterGI 的 User 目录，优先使用 User.lnk，再跟随目录符号链接或联接点。
func Resolve(bgiRoot string) (string, error) {
	if strings.TrimSpace(bgiRoot) == "" || !filepath.IsAbs(bgiRoot) {
		return "", errors.New("BetterGI 安装目录必须是绝对路径")
	}
	linkPath := filepath.Join(bgiRoot, "User.lnk")
	if info, err := os.Stat(linkPath); err == nil && !info.IsDir() {
		target, resolveErr := resolveShortcut(linkPath)
		if resolveErr != nil {
			return "", fmt.Errorf("解析 User.lnk 失败: %w", resolveErr)
		}
		if target == "" {
			return "", errors.New("解析 User.lnk 失败: 目标路径为空")
		}
		resolvedTarget, absErr := filepath.Abs(target)
		if absErr != nil {
			return "", fmt.Errorf("解析 User.lnk 目标路径失败: %w", absErr)
		}
		targetInfo, statErr := os.Stat(resolvedTarget)
		if statErr != nil || !targetInfo.IsDir() {
			if statErr == nil {
				statErr = errors.New("目标不是目录")
			}
			return "", fmt.Errorf("User.lnk 目标不可用: %w", statErr)
		}
		return resolvedTarget, nil
	}
	userPath := filepath.Join(bgiRoot, "User")
	resolved, err := filepath.EvalSymlinks(userPath)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

// Path 将相对 User 路径拼接到解析后的目录，避免调用方重复处理链接入口。
func Path(bgiRoot string, parts ...string) (string, error) {
	root, err := Resolve(bgiRoot)
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{root}, parts...)...), nil
}

// WriteFilePreserveHardlink 写入已有文件时保留其 inode，从而保护 Windows 文件硬链接。
func WriteFilePreserveHardlink(path string, data []byte, perm os.FileMode) error {
	if linked, err := isHardlinked(path); err != nil {
		return fmt.Errorf("检查文件硬链接失败：%w", err)
	} else if linked {
		file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, perm)
		if openErr != nil {
			return openErr
		}
		_, writeErr := file.Write(data)
		return errors.Join(writeErr, file.Sync(), file.Close())
	}
	return atomicWrite(path, data, perm)
}

// atomicWrite 为普通文件保留原有的临时文件替换语义。
func atomicWrite(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".abgi-write-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpPath) }
	if _, err = tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err = tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err = tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err = tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err = os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
