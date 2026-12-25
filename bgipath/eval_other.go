//go:build !windows

package bgipath

import (
	"errors"
	"os"
	"path/filepath"
)

// EvalPath 解析路径中的符号链接；路径不存在时解析最近存在的祖先目录。
func EvalPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("路径不能为空")
	}
	clean := filepath.Clean(path)
	resolved, err := filepath.EvalSymlinks(clean)
	if err == nil {
		return filepath.Clean(resolved), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return evalMissingPath(clean, err)
}

// evalMissingPath 回溯到最近存在的祖先，并把缺失的路径片段拼接回去。
func evalMissingPath(path string, originalErr error) (string, error) {
	current := path
	var suffix []string
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return "", originalErr
		}
		suffix = append([]string{filepath.Base(current)}, suffix...)
		current = parent
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			return filepath.Clean(filepath.Join(append([]string{resolved}, suffix...)...)), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
}
