package CDCollectionManagement

import (
	"archive/zip"
	"auto-bgi/bgipath"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	routePackageType                  = "abgi.collection-routes"
	routePackageSchemaVersion         = 1
	routePackageMaxArchiveSize  int64 = 50 << 20
	routePackageMaxEntries            = 10000
	routePackageMaxFileSize     int64 = 10 << 20
	routePackageMaxTotalSize    int64 = 200 << 20
	routePackageMaxManifestSize int64 = 1 << 20
)

var routePackageMutex sync.RWMutex

type ExportRoutesRequest struct {
	BasePath  string   `json:"basePath"`
	FilePaths []string `json:"filePaths"`
}

type RoutePackageManifest struct {
	PackageType        string    `json:"packageType"`
	SchemaVersion      int       `json:"schemaVersion"`
	SourceRelativePath string    `json:"sourceRelativePath"`
	RouteCount         int       `json:"routeCount"`
	GeneratedAt        time.Time `json:"generatedAt"`
}

type RoutePackageImportResult struct {
	TargetPath   string   `json:"-"`
	Imported     int      `json:"imported"`
	Skipped      int      `json:"skipped"`
	Files        []string `json:"files"`
	SkippedFiles []string `json:"skippedFiles"`
}

type routePackageError struct {
	Status  int
	Code    string
	Message string
	Err     error
}

func (err *routePackageError) Error() string {
	if err.Err == nil {
		return err.Message
	}
	return fmt.Sprintf("%s: %v", err.Message, err.Err)
}

func (err *routePackageError) Unwrap() error {
	return err.Err
}

type exportRouteFile struct {
	SourcePath  string
	ArchivePath string
	Size        int64
}

type importRouteFile struct {
	RelativePath string
	StagedPath   string
	Hash         string
	Skip         bool
}

func newRoutePackageError(status int, code, message string, err error) error {
	return &routePackageError{Status: status, Code: code, Message: message, Err: err}
}

func routePackageHTTPError(err error) (int, string, string) {
	var packageErr *routePackageError
	if errors.As(err, &packageErr) {
		return packageErr.Status, packageErr.Code, packageErr.Message
	}
	return http.StatusInternalServerError, "route_package_error", "路线包处理失败"
}

// CreateRoutePackage 将筛选后的路线写入标准压缩包，并返回临时文件和下载文件名。
func CreateRoutePackage(req ExportRoutesRequest) (string, string, error) {
	routePackageMutex.RLock()
	defer routePackageMutex.RUnlock()

	rootPath, err := resolvePathingRoot()
	if err != nil {
		return "", "", err
	}
	basePath, err := resolveExistingDirectoryInRoot(rootPath, req.BasePath)
	if err != nil {
		return "", "", err
	}
	if len(req.FilePaths) == 0 {
		return "", "", newRoutePackageError(http.StatusBadRequest, "empty_routes", "没有可导出的路线文件", nil)
	}
	if len(req.FilePaths)+1 > routePackageMaxEntries {
		return "", "", newRoutePackageError(http.StatusRequestEntityTooLarge, "too_many_entries", "导出路线数量超过压缩包条目上限", nil)
	}

	files, err := validateExportFiles(rootPath, basePath, req.FilePaths)
	if err != nil {
		return "", "", err
	}
	baseRelative, err := filepath.Rel(rootPath, basePath)
	if err != nil {
		return "", "", newRoutePackageError(http.StatusInternalServerError, "route_package_error", "计算导出目录失败", err)
	}
	if baseRelative == "." {
		baseRelative = ""
	} else {
		baseRelative = filepath.ToSlash(baseRelative)
	}

	manifest := RoutePackageManifest{
		PackageType:        routePackageType,
		SchemaVersion:      routePackageSchemaVersion,
		SourceRelativePath: baseRelative,
		RouteCount:         len(files),
		GeneratedAt:        time.Now().UTC(),
	}
	tempFile, err := os.CreateTemp(filepath.Dir(rootPath), ".route-package-export-*.zip")
	if err != nil {
		return "", "", newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建导出临时文件失败", err)
	}
	tempPath := tempFile.Name()
	if err = writeRoutePackage(tempFile, manifest, files); err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		return "", "", err
	}
	if err = tempFile.Close(); err != nil {
		os.Remove(tempPath)
		return "", "", newRoutePackageError(http.StatusInternalServerError, "route_package_error", "完成路线包写入失败", err)
	}
	packageInfo, err := os.Stat(tempPath)
	if err != nil {
		os.Remove(tempPath)
		return "", "", newRoutePackageError(http.StatusInternalServerError, "route_package_error", "读取导出压缩包信息失败", err)
	}
	if packageInfo.Size() > routePackageMaxArchiveSize {
		os.Remove(tempPath)
		return "", "", newRoutePackageError(http.StatusRequestEntityTooLarge, "archive_too_large", "导出压缩包超过 50MB，请缩小筛选范围", nil)
	}

	return tempPath, routePackageDownloadName(rootPath, basePath), nil
}

func validateExportFiles(rootPath, basePath string, requested []string) ([]exportRouteFile, error) {
	files := make([]exportRouteFile, 0, len(requested))
	pathKeys := make(map[string]struct{}, len(requested))
	baseNameKeys := make(map[string]struct{}, len(requested))

	for _, requestedPath := range requested {
		cleanPath, err := resolveExistingRegularFileInRoot(rootPath, requestedPath)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(filepath.Ext(cleanPath), ".json") {
			return nil, newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "只能导出 JSON 路线文件", nil)
		}
		relativePath, err := filepath.Rel(basePath, cleanPath)
		if err != nil || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
			return nil, newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出文件不在所选目录范围内", err)
		}
		if err = validateWindowsRelativePath(filepath.ToSlash(relativePath)); err != nil {
			return nil, newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出文件路径不合法", err)
		}
		pathKey := strings.ToLower(filepath.ToSlash(relativePath))
		if _, exists := pathKeys[pathKey]; exists {
			return nil, newRoutePackageError(http.StatusBadRequest, "duplicate_route_path", "导出列表包含重复路线", nil)
		}
		baseNameKey := strings.ToLower(filepath.Base(cleanPath))
		if _, exists := baseNameKeys[baseNameKey]; exists {
			return nil, newRoutePackageError(http.StatusBadRequest, "duplicate_route_name", "导出路线存在重复文件名", nil)
		}
		if err = validateRouteJSONFile(cleanPath, routePackageMaxFileSize); err != nil {
			return nil, err
		}
		fileInfo, err := os.Stat(cleanPath)
		if err != nil {
			return nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "读取导出路线大小失败", err)
		}
		pathKeys[pathKey] = struct{}{}
		baseNameKeys[baseNameKey] = struct{}{}
		files = append(files, exportRouteFile{
			SourcePath:  cleanPath,
			ArchivePath: path.Join("routes", filepath.ToSlash(relativePath)),
			Size:        fileInfo.Size(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].ArchivePath) < strings.ToLower(files[j].ArchivePath)
	})
	return files, nil
}

func writeRoutePackage(writer io.Writer, manifest RoutePackageManifest, files []exportRouteFile) error {
	zipWriter := zip.NewWriter(writer)
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "生成路线包清单失败", err)
	}
	manifestWriter, err := zipWriter.Create("manifest.json")
	if err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建路线包清单失败", err)
	}
	if _, err = manifestWriter.Write(manifestData); err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "写入路线包清单失败", err)
	}
	totalSize := int64(len(manifestData))
	for _, routeFile := range files {
		totalSize += routeFile.Size
		if totalSize > routePackageMaxTotalSize {
			return newRoutePackageError(http.StatusRequestEntityTooLarge, "package_uncompressed_too_large", "导出内容解压总大小超过 200MB，请缩小筛选范围", nil)
		}
	}

	for _, routeFile := range files {
		entryWriter, createErr := zipWriter.Create(routeFile.ArchivePath)
		if createErr != nil {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建路线包文件失败", createErr)
		}
		sourceFile, openErr := os.Open(routeFile.SourcePath)
		if openErr != nil {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "读取导出路线失败", openErr)
		}
		_, copyErr := io.Copy(entryWriter, sourceFile)
		closeErr := sourceFile.Close()
		if copyErr != nil {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "写入导出路线失败", copyErr)
		}
		if closeErr != nil {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "关闭导出路线失败", closeErr)
		}
	}
	if err = zipWriter.Close(); err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "完成路线包压缩失败", err)
	}
	return nil
}

func routePackageDownloadName(rootPath, basePath string) string {
	prefix := "采集路线"
	if !samePath(rootPath, basePath) {
		prefix = filepath.Base(basePath)
	}
	return fmt.Sprintf("%s-筛选结果-%s.zip", prefix, time.Now().Format("20060102-150405"))
}

func routePackageContentDisposition(fileName string) string {
	return fmt.Sprintf("attachment; filename=route-package.zip; filename*=UTF-8''%s", url.PathEscape(fileName))
}

// ImportRoutePackage 在同盘临时目录完成校验和冲突预检，全部通过后再写入目标目录。
func ImportRoutePackage(upload *multipart.FileHeader, targetPath string) (RoutePackageImportResult, error) {
	routePackageMutex.Lock()
	defer routePackageMutex.Unlock()

	result := RoutePackageImportResult{Files: []string{}, SkippedFiles: []string{}}
	if upload == nil {
		return result, newRoutePackageError(http.StatusBadRequest, "invalid_package", "请选择路线压缩包", nil)
	}
	if !strings.EqualFold(filepath.Ext(upload.Filename), ".zip") {
		return result, newRoutePackageError(http.StatusBadRequest, "invalid_package", "只支持 ZIP 路线包", nil)
	}
	if upload.Size < 0 || upload.Size > routePackageMaxArchiveSize {
		return result, newRoutePackageError(http.StatusRequestEntityTooLarge, "archive_too_large", "压缩包不能超过 50MB", nil)
	}

	rootPath, err := resolvePathingRoot()
	if err != nil {
		return result, err
	}
	cleanTargetPath, err := resolveExistingDirectoryInRoot(rootPath, targetPath)
	if err != nil {
		return result, err
	}
	tempDir, err := os.MkdirTemp(filepath.Dir(rootPath), ".route-package-import-*")
	if err != nil {
		return result, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建导入临时目录失败", err)
	}
	defer os.RemoveAll(tempDir)

	archivePath := filepath.Join(tempDir, "package.zip")
	if err = copyUploadedArchive(upload, archivePath); err != nil {
		return result, err
	}
	stagingPath := filepath.Join(tempDir, "staging")
	if err = os.Mkdir(stagingPath, 0o755); err != nil {
		return result, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建导入暂存目录失败", err)
	}
	files, err := inspectAndStageRoutePackage(archivePath, stagingPath)
	if err != nil {
		return result, err
	}
	if err = preflightImportedRoutes(rootPath, cleanTargetPath, files); err != nil {
		return result, err
	}
	result, err = installImportedRoutes(cleanTargetPath, files)
	if err != nil {
		return RoutePackageImportResult{}, err
	}
	result.TargetPath = cleanTargetPath
	return result, nil
}

func copyUploadedArchive(upload *multipart.FileHeader, archivePath string) error {
	source, err := upload.Open()
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_package", "读取上传压缩包失败", err)
	}
	defer source.Close()
	destination, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建压缩包临时文件失败", err)
	}
	written, copyErr := io.Copy(destination, io.LimitReader(source, routePackageMaxArchiveSize+1))
	closeErr := destination.Close()
	if copyErr != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_package", "保存上传压缩包失败", copyErr)
	}
	if closeErr != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "完成上传压缩包写入失败", closeErr)
	}
	if written > routePackageMaxArchiveSize {
		return newRoutePackageError(http.StatusRequestEntityTooLarge, "archive_too_large", "压缩包不能超过 50MB", nil)
	}
	return nil
}

func inspectAndStageRoutePackage(archivePath, stagingPath string) ([]*importRouteFile, error) {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, newRoutePackageError(http.StatusBadRequest, "invalid_package", "压缩包已损坏或格式不正确", err)
	}
	defer archive.Close()
	if len(archive.File) == 0 || len(archive.File) > routePackageMaxEntries {
		return nil, newRoutePackageError(http.StatusBadRequest, "invalid_package", "压缩包条目数量不合法或超过 10000 个", nil)
	}

	entryKeys := make(map[string]struct{}, len(archive.File))
	baseNameKeys := make(map[string]struct{})
	files := make([]*importRouteFile, 0)
	var manifest RoutePackageManifest
	manifestFound := false
	var totalSize uint64

	for _, entry := range archive.File {
		entryName, relativePath, isManifest, validationErr := validateZipEntry(entry)
		if validationErr != nil {
			return nil, validationErr
		}
		entryKey := strings.ToLower(entryName)
		if _, exists := entryKeys[entryKey]; exists {
			return nil, newRoutePackageError(http.StatusBadRequest, "duplicate_route_path", "压缩包包含大小写重复路径", nil)
		}
		entryKeys[entryKey] = struct{}{}
		if entry.FileInfo().IsDir() {
			if entry.UncompressedSize64 != 0 || entry.CompressedSize64 != 0 {
				return nil, newRoutePackageError(http.StatusBadRequest, "invalid_entry_type", "压缩包目录条目不能包含数据", nil)
			}
			continue
		}
		if entry.UncompressedSize64 > uint64(routePackageMaxTotalSize)-totalSize {
			return nil, newRoutePackageError(http.StatusRequestEntityTooLarge, "package_uncompressed_too_large", "压缩包解压总大小不能超过 200MB", nil)
		}
		totalSize += entry.UncompressedSize64

		if isManifest {
			if manifestFound {
				return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "压缩包包含重复清单", nil)
			}
			if entry.UncompressedSize64 > uint64(routePackageMaxManifestSize) {
				return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单过大", nil)
			}
			if err = readManifestEntry(entry, &manifest); err != nil {
				return nil, err
			}
			manifestFound = true
			continue
		}

		baseNameKey := strings.ToLower(path.Base(relativePath))
		if _, exists := baseNameKeys[baseNameKey]; exists {
			return nil, newRoutePackageError(http.StatusBadRequest, "duplicate_route_name", "压缩包内存在重复路线文件名", nil)
		}
		baseNameKeys[baseNameKey] = struct{}{}
		stagedPath := filepath.Join(stagingPath, filepath.FromSlash(relativePath))
		if err = stageRouteEntry(entry, stagedPath); err != nil {
			return nil, err
		}
		hash, err := hashFile(stagedPath)
		if err != nil {
			return nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "计算暂存路线摘要失败", err)
		}
		files = append(files, &importRouteFile{
			RelativePath: relativePath,
			StagedPath:   stagedPath,
			Hash:         hash,
		})
	}
	if !manifestFound {
		return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包缺少 manifest.json", nil)
	}
	if manifest.PackageType != routePackageType || manifest.SchemaVersion != routePackageSchemaVersion {
		return nil, newRoutePackageError(http.StatusBadRequest, "unsupported_package", "不是受支持的采集路线标准包", nil)
	}
	if manifest.GeneratedAt.IsZero() {
		return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单缺少生成时间", nil)
	}
	if manifest.RouteCount != len(files) {
		return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单中的路线数量不一致", nil)
	}
	if manifest.SourceRelativePath != "" {
		if err = validateWindowsRelativePath(strings.ReplaceAll(manifest.SourceRelativePath, "\\", "/")); err != nil {
			return nil, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包来源目录不合法", err)
		}
	}
	if len(files) == 0 {
		return nil, newRoutePackageError(http.StatusBadRequest, "empty_routes", "路线包中没有路线文件", nil)
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].RelativePath) < strings.ToLower(files[j].RelativePath)
	})
	return files, nil
}

func validateZipEntry(entry *zip.File) (string, string, bool, error) {
	entryName := entry.Name
	if entryName == "" || strings.Contains(entryName, "\\") || strings.HasPrefix(entryName, "/") || path.IsAbs(entryName) {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_path", "压缩包包含非法路径", nil)
	}
	cleanName := path.Clean(entryName)
	if cleanName == "." || cleanName == ".." || strings.HasPrefix(cleanName, "../") || cleanName != strings.TrimSuffix(entryName, "/") {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_path", "压缩包包含路径穿越或非规范路径", nil)
	}
	mode := entry.Mode()
	if mode&os.ModeSymlink != 0 {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_type", "压缩包不允许包含符号链接", nil)
	}
	if !entry.FileInfo().IsDir() && !mode.IsRegular() {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_type", "压缩包包含特殊文件", nil)
	}
	if strings.EqualFold(cleanName, "manifest.json") {
		if entry.FileInfo().IsDir() {
			return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "manifest.json 不能是目录", nil)
		}
		return "manifest.json", "", true, nil
	}
	if cleanName != "routes" && !strings.HasPrefix(cleanName, "routes/") {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_package", "标准路线包只能包含 manifest.json 和 routes 目录", nil)
	}
	if cleanName == "routes" {
		if !entry.FileInfo().IsDir() {
			return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_path", "routes 必须是目录", nil)
		}
		return cleanName, "", false, nil
	}
	relativePath := strings.TrimPrefix(cleanName, "routes/")
	if err := validateWindowsRelativePath(relativePath); err != nil {
		return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_entry_path", "压缩包路线路径不合法", err)
	}
	if !entry.FileInfo().IsDir() {
		if !strings.EqualFold(path.Ext(relativePath), ".json") {
			return "", "", false, newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "routes 目录只允许 JSON 路线文件", nil)
		}
		if entry.UncompressedSize64 > uint64(routePackageMaxFileSize) {
			return "", "", false, newRoutePackageError(http.StatusRequestEntityTooLarge, "route_file_too_large", "单个路线文件不能超过 10MB", nil)
		}
	}
	return cleanName, relativePath, false, nil
}

func readManifestEntry(entry *zip.File, manifest *RoutePackageManifest) error {
	reader, err := entry.Open()
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "读取路线包清单失败", err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, routePackageMaxManifestSize+1))
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "读取路线包清单失败", err)
	}
	if int64(len(data)) > routePackageMaxManifestSize {
		return newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单过大", nil)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(manifest); err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单格式错误", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return newRoutePackageError(http.StatusBadRequest, "invalid_manifest", "路线包清单包含多余内容", nil)
	}
	return nil
}

func stageRouteEntry(entry *zip.File, stagedPath string) error {
	if err := os.MkdirAll(filepath.Dir(stagedPath), 0o755); err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建路线暂存目录失败", err)
	}
	reader, err := entry.Open()
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "读取压缩包路线失败", err)
	}
	defer reader.Close()
	destination, err := os.OpenFile(stagedPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建路线暂存文件失败", err)
	}
	written, copyErr := io.Copy(destination, io.LimitReader(reader, routePackageMaxFileSize+1))
	closeErr := destination.Close()
	if copyErr != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "解压路线文件失败", copyErr)
	}
	if closeErr != nil {
		return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "完成路线暂存写入失败", closeErr)
	}
	if written > routePackageMaxFileSize || written != int64(entry.UncompressedSize64) {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "路线文件大小异常或超过 10MB", nil)
	}
	return validateRouteJSONFile(stagedPath, routePackageMaxFileSize)
}

func validateRouteJSONFile(filePath string, maxSize int64) error {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "读取路线文件失败", err)
	}
	if !fileInfo.Mode().IsRegular() || fileInfo.Size() > maxSize {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "路线文件不是普通文件或超过 10MB", nil)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_file", "读取路线文件失败", err)
	}
	var route map[string]json.RawMessage
	if err = json.Unmarshal(data, &route); err != nil {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_json", "路线 JSON 格式错误", err)
	}
	info, hasInfo := route["info"]
	positions, hasPositions := route["positions"]
	if !hasInfo || !jsonValueHasType(info, '{') || !hasPositions || !jsonValueHasType(positions, '[') {
		return newRoutePackageError(http.StatusBadRequest, "invalid_route_structure", "路线 JSON 必须包含 info 对象和 positions 数组", nil)
	}
	return nil
}

func jsonValueHasType(value json.RawMessage, expected byte) bool {
	trimmed := bytes.TrimSpace(value)
	return len(trimmed) > 0 && trimmed[0] == expected
}

func preflightImportedRoutes(rootPath, targetPath string, files []*importRouteFile) error {
	existingBaseNames, existingPaths, err := scanExistingRouteFiles(rootPath)
	if err != nil {
		return err
	}
	for _, routeFile := range files {
		destinationPath := filepath.Join(targetPath, filepath.FromSlash(routeFile.RelativePath))
		if err = validateDestinationParents(targetPath, filepath.Dir(destinationPath)); err != nil {
			return err
		}
		destinationKey := strings.ToLower(destinationPath)
		baseNameKey := strings.ToLower(filepath.Base(destinationPath))
		if paths := existingBaseNames[baseNameKey]; len(paths) > 0 {
			for _, existingPath := range paths {
				if !samePath(existingPath, destinationPath) {
					return newRoutePackageError(http.StatusConflict, "duplicate_route_name", fmt.Sprintf("路线文件名已在其他目录存在: %s", filepath.Base(destinationPath)), nil)
				}
			}
		}
		if existingPath, exists := existingPaths[destinationKey]; exists {
			info, lstatErr := os.Lstat(existingPath)
			if lstatErr != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				return newRoutePackageError(http.StatusConflict, "route_conflict", fmt.Sprintf("目标路径不是可比较的普通文件: %s", routeFile.RelativePath), lstatErr)
			}
			existingHash, hashErr := hashFile(existingPath)
			if hashErr != nil {
				return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "计算已有路线摘要失败", hashErr)
			}
			if existingHash != routeFile.Hash {
				return newRoutePackageError(http.StatusConflict, "route_conflict", fmt.Sprintf("同路径路线内容不同: %s", routeFile.RelativePath), nil)
			}
			routeFile.Skip = true
			continue
		}
		if _, lstatErr := os.Lstat(destinationPath); lstatErr == nil {
			return newRoutePackageError(http.StatusConflict, "route_conflict", fmt.Sprintf("目标路径已存在: %s", routeFile.RelativePath), nil)
		} else if !os.IsNotExist(lstatErr) {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "检查目标路线失败", lstatErr)
		}
	}
	return nil
}

func scanExistingRouteFiles(rootPath string) (map[string][]string, map[string]string, error) {
	baseNames := make(map[string][]string)
	paths := make(map[string]string)
	err := filepath.WalkDir(rootPath, func(currentPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !info.Mode().IsRegular() || (!isActiveRouteFileName(entry.Name()) && !IsDisabledRouteFileName(entry.Name())) {
			return nil
		}
		actualPath := filepath.Clean(currentPath)
		logicalName := logicalRouteFileName(entry.Name())
		logicalPath := filepath.Join(filepath.Dir(actualPath), logicalName)
		pathKey := strings.ToLower(logicalPath)
		baseNameKey := strings.ToLower(logicalName)
		if existingPath, exists := paths[pathKey]; exists && !samePath(existingPath, actualPath) {
			return newRoutePackageError(http.StatusConflict, "duplicate_route_name", fmt.Sprintf("同一路线同时存在启用和禁用文件: %s", logicalName), nil)
		}
		paths[pathKey] = actualPath
		baseNames[baseNameKey] = append(baseNames[baseNameKey], logicalPath)
		return nil
	})
	if err != nil {
		return nil, nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "扫描已有路线失败", err)
	}
	return baseNames, paths, nil
}

func validateDestinationParents(targetPath, destinationDir string) error {
	relativePath, err := filepath.Rel(targetPath, destinationDir)
	if err != nil || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relativePath) {
		return newRoutePackageError(http.StatusBadRequest, "invalid_entry_path", "导入目标路径越界", err)
	}
	currentPath := targetPath
	if relativePath == "." {
		return nil
	}
	for _, component := range strings.Split(relativePath, string(os.PathSeparator)) {
		currentPath = filepath.Join(currentPath, component)
		info, lstatErr := os.Lstat(currentPath)
		if os.IsNotExist(lstatErr) {
			continue
		}
		if lstatErr != nil {
			return newRoutePackageError(http.StatusInternalServerError, "route_package_error", "检查目标目录失败", lstatErr)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return newRoutePackageError(http.StatusBadRequest, "invalid_target_path", "导入目标目录包含符号链接或非目录节点", nil)
		}
	}
	return nil
}

func installImportedRoutes(targetPath string, files []*importRouteFile) (RoutePackageImportResult, error) {
	result := RoutePackageImportResult{Files: []string{}, SkippedFiles: []string{}}
	installedPaths := make([]string, 0, len(files))
	createdDirs := make([]string, 0)
	rollback := func() {
		for index := len(installedPaths) - 1; index >= 0; index-- {
			os.Remove(installedPaths[index])
		}
		for index := len(createdDirs) - 1; index >= 0; index-- {
			os.Remove(createdDirs[index])
		}
	}

	for _, routeFile := range files {
		if routeFile.Skip {
			result.Skipped++
			result.SkippedFiles = append(result.SkippedFiles, routeFile.RelativePath)
			continue
		}
		destinationPath := filepath.Join(targetPath, filepath.FromSlash(routeFile.RelativePath))
		newDirs, err := createMissingDirectories(targetPath, filepath.Dir(destinationPath))
		if err != nil {
			rollback()
			return RoutePackageImportResult{}, err
		}
		createdDirs = append(createdDirs, newDirs...)
		if err = os.Rename(routeFile.StagedPath, destinationPath); err != nil {
			rollback()
			return RoutePackageImportResult{}, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "写入路线文件失败，已回滚本批导入", err)
		}
		installedPaths = append(installedPaths, destinationPath)
		result.Imported++
		result.Files = append(result.Files, routeFile.RelativePath)
	}
	return result, nil
}

func createMissingDirectories(targetPath, destinationDir string) ([]string, error) {
	relativePath, err := filepath.Rel(targetPath, destinationDir)
	if err != nil {
		return nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "计算目标目录失败", err)
	}
	if relativePath == "." {
		return nil, nil
	}
	created := make([]string, 0)
	cleanupCreated := func() {
		for index := len(created) - 1; index >= 0; index-- {
			os.Remove(created[index])
		}
	}
	currentPath := targetPath
	for _, component := range strings.Split(relativePath, string(os.PathSeparator)) {
		currentPath = filepath.Join(currentPath, component)
		info, lstatErr := os.Lstat(currentPath)
		if lstatErr == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				cleanupCreated()
				return nil, newRoutePackageError(http.StatusBadRequest, "invalid_target_path", "目标目录包含符号链接或非目录节点", nil)
			}
			continue
		}
		if !os.IsNotExist(lstatErr) {
			cleanupCreated()
			return nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "检查目标目录失败", lstatErr)
		}
		if err = os.Mkdir(currentPath, 0o755); err != nil {
			cleanupCreated()
			return nil, newRoutePackageError(http.StatusInternalServerError, "route_package_error", "创建目标目录失败", err)
		}
		created = append(created, currentPath)
	}
	return created, nil
}

func resolvePathingRoot() (string, error) {
	rootPath := filepath.Clean(pathingRootDir())
	info, err := os.Stat(rootPath)
	if err != nil {
		return "", newRoutePackageError(http.StatusInternalServerError, "pathing_unavailable", "采集路线根目录不可用", err)
	}
	if !info.IsDir() {
		return "", newRoutePackageError(http.StatusInternalServerError, "pathing_unavailable", "采集路线根路径不是目录", nil)
	}
	resolvedPath, err := bgipath.EvalPath(rootPath)
	if err != nil {
		return "", newRoutePackageError(http.StatusInternalServerError, "pathing_unavailable", "解析采集路线根目录失败", err)
	}
	return filepath.Clean(resolvedPath), nil
}

func resolveExistingDirectoryInRoot(rootPath, requestedPath string) (string, error) {
	cleanPath := strings.TrimSpace(requestedPath)
	if cleanPath == "" {
		cleanPath = rootPath
	}
	cleanPath = filepath.Clean(cleanPath)
	resolvedPath, err := bgipath.EvalPath(cleanPath)
	if err != nil {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_target_path", "目标目录不存在或无法访问", err)
	}
	resolvedPath = filepath.Clean(resolvedPath)
	if !pathWithinRoot(rootPath, resolvedPath) {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_target_path", "目标目录不在采集路线范围内", nil)
	}
	info, err := os.Stat(resolvedPath)
	if err != nil || !info.IsDir() {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_target_path", "目标路径不是目录", err)
	}
	return resolvedPath, nil
}

func resolveExistingRegularFileInRoot(rootPath, requestedPath string) (string, error) {
	cleanPath := filepath.Clean(strings.TrimSpace(requestedPath))
	if strings.TrimSpace(requestedPath) == "" {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出文件路径不能为空", nil)
	}
	lstatInfo, err := os.Lstat(cleanPath)
	if err != nil {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出路线不存在或无法访问", err)
	}
	if lstatInfo.Mode()&os.ModeSymlink != 0 || !lstatInfo.Mode().IsRegular() {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出路线必须是普通文件且不能是符号链接", nil)
	}
	resolvedPath, err := bgipath.EvalPath(cleanPath)
	if err != nil {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "解析导出路线失败", err)
	}
	resolvedPath = filepath.Clean(resolvedPath)
	if !pathWithinRoot(rootPath, resolvedPath) {
		return "", newRoutePackageError(http.StatusBadRequest, "invalid_file_path", "导出路线不在采集路线范围内", nil)
	}
	return resolvedPath, nil
}

func pathWithinRoot(rootPath, targetPath string) bool {
	relativePath, err := filepath.Rel(rootPath, targetPath)
	return err == nil && relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relativePath)
}

func validateWindowsRelativePath(relativePath string) error {
	if relativePath == "" || strings.Contains(relativePath, "\\") || strings.HasPrefix(relativePath, "/") || path.IsAbs(relativePath) {
		return fmt.Errorf("路径为空或不是规范相对路径")
	}
	cleanPath := path.Clean(relativePath)
	if cleanPath == "." || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") || cleanPath != relativePath {
		return fmt.Errorf("路径包含穿越或冗余片段")
	}
	for _, component := range strings.Split(cleanPath, "/") {
		if component == "" || component == "." || component == ".." {
			return fmt.Errorf("路径片段不合法")
		}
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") || strings.ContainsAny(component, `<>:"|?*`) {
			return fmt.Errorf("路径包含 Windows 非法字符")
		}
		for _, character := range component {
			if character < 32 {
				return fmt.Errorf("路径包含控制字符")
			}
		}
		stem := component
		if dotIndex := strings.IndexByte(stem, '.'); dotIndex >= 0 {
			stem = stem[:dotIndex]
		}
		if isWindowsReservedName(stem) {
			return fmt.Errorf("路径包含 Windows 保留名称")
		}
	}
	return nil
}

func isWindowsReservedName(name string) bool {
	upperName := strings.ToUpper(strings.TrimSpace(name))
	switch upperName {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upperName) == 4 {
		prefix := upperName[:3]
		last := upperName[3]
		return (prefix == "COM" || prefix == "LPT") && last >= '1' && last <= '9'
	}
	return false
}

func hashFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err = io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func samePath(firstPath, secondPath string) bool {
	return strings.EqualFold(filepath.Clean(firstPath), filepath.Clean(secondPath))
}
