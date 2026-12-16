package bgipath

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ResolveBetterGIUserDir 解析 BetterGI 的 User 目录到其真实物理路径。
func ResolveBetterGIUserDir(betterGIAddress string) (string, error) {
	if strings.TrimSpace(betterGIAddress) == "" {
		return "", errors.New("BetterGI 路径不能为空")
	}
	base, err := filepath.Abs(betterGIAddress)
	if err != nil {
		return "", err
	}
	base = filepath.Clean(base)
	shortcut := filepath.Join(base, "User.lnk")
	if _, err = os.Lstat(shortcut); err == nil {
		target, linkErr := resolveShortcut(shortcut)
		if linkErr != nil {
			return "", linkErr
		}
		return resolveDirectory(target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	user := filepath.Join(base, "User")
	if _, err = os.Lstat(user); errors.Is(err, os.ErrNotExist) {
		return user, nil
	} else if err != nil {
		return "", err
	}
	return resolveDirectory(user)
}

// ResolveBetterGIUserSubpath 解析 User 目录下的子路径，并跟随路径片段中的快捷方式与链接。
func ResolveBetterGIUserSubpath(betterGIAddress string, elem ...string) (string, error) {
	current, err := ResolveBetterGIUserDir(betterGIAddress)
	if err != nil {
		return "", err
	}
	for _, part := range elem {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		if _, statErr := os.Lstat(current); statErr == nil {
			if strings.EqualFold(filepath.Ext(current), ".lnk") {
				current, err = resolveShortcut(current)
				if err != nil {
					return "", err
				}
			}
			if current, err = filepath.EvalSymlinks(current); err != nil {
				return "", err
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		} else if !strings.EqualFold(filepath.Ext(current), ".lnk") {
			// 当前路径尚不存在时，优先检查同名快捷方式；目标异常必须向上返回错误。
			shortcut := current + ".lnk"
			if _, shortcutErr := os.Lstat(shortcut); shortcutErr == nil {
				target, resolveErr := resolveShortcut(shortcut)
				if resolveErr != nil {
					return "", resolveErr
				}
				current, err = filepath.EvalSymlinks(target)
				if err != nil {
					return "", err
				}
			} else if !errors.Is(shortcutErr, os.ErrNotExist) {
				return "", shortcutErr
			}
		}
	}
	return filepath.Clean(current), nil
}

// UserDirOrDefault 保持旧调用方的无错误返回行为。
func UserDirOrDefault(betterGIAddress string) string {
	if path, err := ResolveBetterGIUserDir(betterGIAddress); err == nil {
		return path
	}
	return filepath.Join(strings.TrimSpace(betterGIAddress), "User")
}

// resolveDirectory 解析链接并确认目标是现存目录。
func resolveDirectory(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("目标不是目录: " + path)
	}
	return filepath.Clean(real), nil
}

// WalkDirFollowSymlinks 遍历目录并跟随目录符号链接，同时阻止祖先循环。
func WalkDirFollowSymlinks(root string, fn fs.WalkDirFunc) error {
	resolved, err := ResolveWalkRoot(root)
	if err != nil {
		return err
	}
	ancestors := map[string]bool{resolved: true}
	return walkFollow(resolved, resolved, ancestors, fn)
}

// ResolveWalkRoot 解析遍历根目录可能包含的快捷方式或文件系统链接。
func ResolveWalkRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("遍历根目录不能为空")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Ext(abs), ".lnk") {
		abs, err = resolveShortcut(abs)
		if err != nil {
			return "", err
		}
	}
	return resolveDirectory(abs)
}

// walkFollow 执行递归遍历，并以物理目录路径识别祖先循环。
func walkFollow(physical, logical string, ancestors map[string]bool, fn fs.WalkDirFunc) error {
	entries, err := os.ReadDir(physical)
	if err != nil {
		if walkErr := fn(logical, nil, err); walkErr != nil {
			return walkErr
		}
		return nil
	}
	for _, entry := range entries {
		name := filepath.Join(logical, entry.Name())
		child := filepath.Join(physical, entry.Name())
		info, statErr := os.Lstat(child)
		if statErr != nil {
			if err := fn(name, nil, statErr); err != nil && err != fs.SkipDir {
				return err
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, targetErr := os.Stat(child)
			if targetErr != nil {
				continue
			}
			if target.IsDir() {
				real, evalErr := filepath.EvalSymlinks(child)
				if evalErr != nil || ancestors[real] {
					continue
				}
				wrapped := fs.FileInfoToDirEntry(target)
				if err := fn(name, wrapped, nil); err != nil {
					if err == fs.SkipDir {
						continue
					}
					return err
				}
				next := clonePaths(ancestors)
				next[real] = true
				if err := walkFollow(real, name, next, fn); err != nil {
					return err
				}
				continue
			}
			info = target
		}
		de := fs.FileInfoToDirEntry(info)
		if err := fn(name, de, nil); err != nil {
			if err == fs.SkipDir && info.IsDir() {
				continue
			}
			return err
		}
		if info.IsDir() {
			real, evalErr := filepath.EvalSymlinks(child)
			if evalErr != nil {
				continue
			}
			if ancestors[real] {
				continue
			}
			next := clonePaths(ancestors)
			next[real] = true
			if err := walkFollow(real, name, next, fn); err != nil {
				return err
			}
		}
	}
	return nil
}

// clonePaths 复制当前递归祖先集合，避免兄弟分支互相影响。
func clonePaths(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}
