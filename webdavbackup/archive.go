package webdavbackup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ArchiveInfo 描述校验通过的 User 压缩包。
type ArchiveInfo struct {
	Entries           int
	UncompressedBytes uint64
}

// CreateUserArchive 将 sourceUser 压缩到 destination，并以 User/ 作为包内根目录。
// 只有 ZIP 完整写入并成功关闭后才会替换目标文件。
func CreateUserArchive(sourceUser, destination string) (int64, error) {
	info, err := os.Lstat(sourceUser)
	if err != nil {
		return 0, newError(KindLocal, "open local User directory", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return 0, newError(KindLocal, "open local User directory", fmt.Errorf("%s is not a regular directory", sourceUser))
	}

	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return 0, newError(KindLocal, "create local backup directory", err)
	}
	temporary, err := os.CreateTemp(parent, ".user-backup-*.zip")
	if err != nil {
		return 0, newError(KindLocal, "create local backup", err)
	}
	temporaryPath := temporary.Name()
	keepTemporary := false
	defer func() {
		_ = temporary.Close()
		if !keepTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	zipWriter := zip.NewWriter(temporary)
	if err := addUserRoot(zipWriter, info); err != nil {
		_ = zipWriter.Close()
		return 0, newError(KindLocal, "create User archive", err)
	}

	err = filepath.WalkDir(sourceUser, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == sourceUser {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link is not supported: %s", current)
		}

		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(sourceUser, current)
		if err != nil {
			return err
		}
		archiveName := path.Join("User", filepath.ToSlash(relative))

		if entryInfo.IsDir() {
			header, err := zip.FileInfoHeader(entryInfo)
			if err != nil {
				return err
			}
			header.Name = archiveName + "/"
			header.Method = zip.Store
			_, err = zipWriter.CreateHeader(header)
			return err
		}
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", current)
		}

		header, err := zip.FileInfoHeader(entryInfo)
		if err != nil {
			return err
		}
		header.Name = archiveName
		header.Method = zip.Deflate
		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, input)
		closeErr := input.Close()
		return errors.Join(copyErr, closeErr)
	})
	if err != nil {
		_ = zipWriter.Close()
		return 0, newError(KindLocal, "create User archive", err)
	}
	if err := zipWriter.Close(); err != nil {
		return 0, newError(KindLocal, "finish User archive", err)
	}
	if err := temporary.Sync(); err != nil {
		return 0, newError(KindLocal, "flush User archive", err)
	}
	if err := temporary.Close(); err != nil {
		return 0, newError(KindLocal, "close User archive", err)
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		return 0, newError(KindLocal, "publish local User archive", err)
	}
	keepTemporary = true

	archiveInfo, err := os.Stat(destination)
	if err != nil {
		return 0, newError(KindLocal, "stat local User archive", err)
	}
	return archiveInfo.Size(), nil
}

func addUserRoot(writer *zip.Writer, sourceInfo os.FileInfo) error {
	header := &zip.FileHeader{Name: "User/", Method: zip.Store}
	header.SetMode(os.ModeDir | sourceInfo.Mode().Perm())
	header.SetModTime(sourceInfo.ModTime())
	_, err := writer.CreateHeader(header)
	return err
}

// ValidateUserArchive 确认所有条目都是 User/ 下的普通文件或目录，并阻止利用平台路径别名
// 越出目标目录或覆盖其他条目。
func ValidateUserArchive(archivePath string) (ArchiveInfo, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return ArchiveInfo{}, newError(KindArchive, "open downloaded User.zip", err)
	}
	defer reader.Close()

	archiveInfo, err := validateArchiveReader(&reader.Reader)
	if err != nil {
		return ArchiveInfo{}, newError(KindArchive, "validate downloaded User.zip", err)
	}
	if err := verifyArchiveContents(&reader.Reader); err != nil {
		return ArchiveInfo{}, newError(KindArchive, "validate downloaded User.zip", err)
	}
	return archiveInfo, nil
}

// verifyArchiveContents 强制 archive/zip 将每个普通文件读到 EOF，以触发 CRC 和压缩大小校验。
// 仅校验目录结构可能会误接收中央目录完整但文件数据已经损坏的 ZIP。
func verifyArchiveContents(reader *zip.Reader) error {
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		input, err := file.Open()
		if err != nil {
			return fmt.Errorf("read archive entry %q: %w", file.Name, err)
		}
		_, copyErr := io.Copy(io.Discard, input)
		closeErr := input.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return fmt.Errorf("read archive entry %q: %w", file.Name, err)
		}
	}
	return nil
}

func validateArchiveReader(reader *zip.Reader) (ArchiveInfo, error) {
	if len(reader.File) == 0 {
		return ArchiveInfo{}, fmt.Errorf("archive is empty")
	}

	types := make(map[string]bool, len(reader.File))
	// Windows 路径不区分大小写，按小写建立索引可阻止大小写别名相互覆盖。
	canonical := make(map[string]string, len(reader.File))
	var result ArchiveInfo
	for _, file := range reader.File {
		cleaned, err := validateArchiveEntry(file)
		if err != nil {
			return ArchiveInfo{}, err
		}
		key := strings.ToLower(cleaned)
		if previous, exists := canonical[key]; exists {
			return ArchiveInfo{}, fmt.Errorf("duplicate archive path %q conflicts with %q", cleaned, previous)
		}
		canonical[key] = cleaned
		types[cleaned] = file.FileInfo().IsDir()
		result.Entries++
		if result.UncompressedBytes > ^uint64(0)-file.UncompressedSize64 {
			return ArchiveInfo{}, fmt.Errorf("archive size overflows uint64")
		}
		result.UncompressedBytes += file.UncompressedSize64
	}

	for entry, directory := range types {
		if entry == "User" {
			if !directory {
				return ArchiveInfo{}, fmt.Errorf("User archive root is not a directory")
			}
			continue
		}
		for parent := path.Dir(entry); parent != "." && parent != "/"; parent = path.Dir(parent) {
			if parentIsDirectory, exists := types[parent]; exists && !parentIsDirectory {
				return ArchiveInfo{}, fmt.Errorf("archive file %q is used as a directory", parent)
			}
			if parent == "User" {
				break
			}
		}
	}
	return result, nil
}

func validateArchiveEntry(file *zip.File) (string, error) {
	name := file.Name
	if name == "" || strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("archive contains an empty or NUL path")
	}
	if strings.Contains(name, "\\") {
		return "", fmt.Errorf("archive path %q uses backslashes", name)
	}
	if path.IsAbs(name) || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("archive path %q is absolute", name)
	}

	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" || strings.HasSuffix(trimmed, "/") || path.Clean(trimmed) != trimmed {
		return "", fmt.Errorf("archive path %q is not canonical", name)
	}
	if strings.HasSuffix(name, "/") && !file.FileInfo().IsDir() {
		return "", fmt.Errorf("archive file %q has a directory suffix", name)
	}
	segments := strings.Split(trimmed, "/")
	if len(segments) == 0 || segments[0] != "User" {
		return "", fmt.Errorf("archive path %q is outside User/", name)
	}
	for _, segment := range segments {
		if err := validateWindowsPathSegment(segment); err != nil {
			return "", fmt.Errorf("archive path %q is unsafe: %w", name, err)
		}
	}

	mode := file.FileInfo().Mode()
	if mode&os.ModeSymlink != 0 {
		return "", fmt.Errorf("archive path %q is a symbolic link", name)
	}
	if file.FileInfo().IsDir() {
		return trimmed, nil
	}
	if !mode.IsRegular() {
		return "", fmt.Errorf("archive path %q is not a regular file", name)
	}
	if trimmed == "User" {
		return "", fmt.Errorf("User archive root is not a directory")
	}
	return trimmed, nil
}

func validateWindowsPathSegment(segment string) error {
	if segment == "" || segment == "." || segment == ".." {
		return fmt.Errorf("invalid path segment")
	}
	if strings.ContainsAny(segment, "<>:\"|?*") {
		return fmt.Errorf("path segment contains a reserved character")
	}
	if strings.HasSuffix(segment, " ") || strings.HasSuffix(segment, ".") {
		return fmt.Errorf("path segment has an unsafe suffix")
	}
	base := strings.ToUpper(strings.SplitN(segment, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return fmt.Errorf("path segment uses a reserved device name")
	}
	return nil
}

// ExtractUserArchive 校验 archivePath 并解压到 destination；destination 应为新建的暂存目录。
func ExtractUserArchive(ctx context.Context, archivePath, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return newError(KindArchive, "open downloaded User.zip", err)
	}
	defer reader.Close()
	if _, err := validateArchiveReader(&reader.Reader); err != nil {
		return newError(KindArchive, "validate downloaded User.zip", err)
	}

	destination, err = filepath.Abs(destination)
	if err != nil {
		return newError(KindLocal, "resolve restore staging directory", err)
	}
	if err := os.MkdirAll(destination, 0755); err != nil {
		return newError(KindLocal, "create restore staging directory", err)
	}

	for _, file := range reader.File {
		if err := contextError(ctx); err != nil {
			return newError(KindLocal, "extract User archive", err)
		}
		cleaned, err := validateArchiveEntry(file)
		if err != nil {
			return newError(KindArchive, "validate downloaded User.zip", err)
		}
		target := filepath.Join(destination, filepath.FromSlash(cleaned))
		if !isWithin(destination, target) {
			return newError(KindArchive, "validate downloaded User.zip", fmt.Errorf("archive path %q escapes staging directory", file.Name))
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, directoryMode(file.Mode())); err != nil {
				return newError(KindLocal, "extract User archive", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return newError(KindLocal, "extract User archive", err)
		}
		input, err := file.Open()
		if err != nil {
			return newError(KindArchive, "read downloaded User.zip", err)
		}
		output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode(file.Mode()))
		if err != nil {
			_ = input.Close()
			return newError(KindLocal, "extract User archive", err)
		}
		_, copyErr := copyWithContext(ctx, output, input)
		closeOutputErr := output.Close()
		closeInputErr := input.Close()
		if err := errors.Join(copyErr, closeOutputErr, closeInputErr); err != nil {
			return newError(KindArchive, "extract User archive", err)
		}
	}
	return nil
}

func isWithin(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relative)
}

func fileMode(mode os.FileMode) os.FileMode {
	if permission := mode.Perm(); permission != 0 {
		return permission
	}
	return 0600
}

func directoryMode(mode os.FileMode) os.FileMode {
	if permission := mode.Perm(); permission != 0 {
		return permission
	}
	return 0755
}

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
