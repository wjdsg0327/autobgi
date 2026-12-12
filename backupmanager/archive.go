package backupmanager

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// createABGIArchive 将 ABGI 根目录下的两个文件打包到同一压缩包。
func createABGIArchive(runtimeRoot, destination string) error {
	files := []string{"main.json", "archive.db"}
	tempPath := destination + ".writing"
	_ = os.Remove(tempPath)
	output, err := os.Create(tempPath)
	if err != nil {
		return fmt.Errorf("创建 ABGI 备份失败: %w", err)
	}
	zipWriter := zip.NewWriter(output)
	closeZip := func() error { return zipWriter.Close() }
	for _, name := range files {
		sourcePath := filepath.Join(runtimeRoot, name)
		info, statErr := os.Lstat(sourcePath)
		if statErr != nil {
			_ = closeZip()
			_ = output.Close()
			_ = os.Remove(tempPath)
			return statErr
		}
		if !info.Mode().IsRegular() {
			_ = closeZip()
			_ = output.Close()
			_ = os.Remove(tempPath)
			return fmt.Errorf("ABGI 文件不是普通文件: %s", name)
		}
		input, openErr := os.Open(sourcePath)
		if openErr != nil {
			_ = closeZip()
			_ = output.Close()
			_ = os.Remove(tempPath)
			return openErr
		}
		header, headerErr := zip.FileInfoHeader(info)
		if headerErr != nil {
			_ = input.Close()
			_ = closeZip()
			_ = output.Close()
			_ = os.Remove(tempPath)
			return headerErr
		}
		header.Name = name
		header.Method = zip.Deflate
		writer, createErr := zipWriter.CreateHeader(header)
		if createErr == nil {
			_, createErr = io.Copy(writer, input)
		}
		closeErr := input.Close()
		if createErr == nil {
			createErr = closeErr
		}
		if createErr != nil {
			_ = closeZip()
			_ = output.Close()
			_ = os.Remove(tempPath)
			return createErr
		}
	}
	if err := closeZip(); err != nil {
		_ = output.Close()
		_ = os.Remove(tempPath)
		return err
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		_ = os.Remove(tempPath)
		return err
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	if err := os.Rename(tempPath, destination); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

// extractABGIArchive 校验 ABGI 压缩包只包含 main.json 与 archive.db。
func extractABGIArchive(archivePath, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("打开 ABGI 备份失败: %w", err)
	}
	defer reader.Close()
	seen := make(map[string]bool, 2)
	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() || (entry.Name != "main.json" && entry.Name != "archive.db") || seen[entry.Name] {
			return fmt.Errorf("ABGI 备份内容不安全")
		}
		seen[entry.Name] = true
		input, openErr := entry.Open()
		if openErr != nil {
			return openErr
		}
		outputPath := filepath.Join(destination, entry.Name)
		output, createErr := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if createErr != nil {
			// 中文注释：创建目标文件失败时先关闭压缩包条目，避免对 nil 文件句柄调用 Close。
			_ = input.Close()
			return createErr
		}
		_, createErr = io.Copy(output, input)
		closeOutputErr := output.Close()
		closeInputErr := input.Close()
		if createErr == nil {
			createErr = closeOutputErr
		}
		if createErr == nil {
			createErr = closeInputErr
		}
		if createErr != nil {
			return createErr
		}
	}
	if !seen["main.json"] || !seen["archive.db"] {
		return fmt.Errorf("ABGI 备份缺少 main.json 或 archive.db")
	}
	return nil
}

// replaceABGIFiles 用回滚文件保证两个 ABGI 文件不会只替换一半。
func replaceABGIFiles(runtimeRoot, stage string) error {
	type replacement struct {
		name string
	}
	replacements := []replacement{{name: "main.json"}, {name: "archive.db"}}
	rollbackDir, err := os.MkdirTemp(runtimeRoot, ".backup-abgi-rollback-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(rollbackDir)
	moved := make([]string, 0, len(replacements))
	for _, item := range replacements {
		target := filepath.Join(runtimeRoot, item.name)
		rollback := filepath.Join(rollbackDir, item.name)
		if _, statErr := os.Stat(target); statErr == nil {
			if err := os.Rename(target, rollback); err != nil {
				rollbackABGI(runtimeRoot, rollbackDir, moved)
				return err
			}
			moved = append(moved, item.name)
		} else if !os.IsNotExist(statErr) {
			rollbackABGI(runtimeRoot, rollbackDir, moved)
			return statErr
		}
	}
	installed := make([]string, 0, len(replacements))
	for _, item := range replacements {
		if err := os.Rename(filepath.Join(stage, item.name), filepath.Join(runtimeRoot, item.name)); err != nil {
			for _, name := range installed {
				_ = os.Remove(filepath.Join(runtimeRoot, name))
			}
			rollbackABGI(runtimeRoot, rollbackDir, moved)
			return err
		}
		installed = append(installed, item.name)
	}
	return nil
}

// rollbackABGI 恢复已经移动到回滚目录的旧文件。
func rollbackABGI(runtimeRoot, rollbackDir string, names []string) {
	for _, name := range names {
		_ = os.Rename(filepath.Join(rollbackDir, name), filepath.Join(runtimeRoot, name))
	}
}
