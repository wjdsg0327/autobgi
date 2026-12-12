package macro

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	macroDirMode     = 0o755
	macroFileMode    = 0o644
	manifestFileName = "manifest.json"
	eventsFileName   = "events.json"
	previewFileName  = "preview.jpg"
	packageExt       = ".abgimacro.zip"
)

// Store 负责宏文件的本地持久化和宏包导入导出。
type Store struct {
	root string
}

// NewStore 创建宏存储。root 为空时使用默认 macros 目录。
func NewStore(root string) *Store {
	if strings.TrimSpace(root) == "" {
		root = "macros"
	}
	return &Store{root: root}
}

// Root 返回宏存储根目录。
func (s *Store) Root() string {
	return s.root
}

// ensureRoot 确保存储根目录存在。
func (s *Store) ensureRoot() error {
	return os.MkdirAll(s.root, macroDirMode)
}

// Save 校验并保存宏数据。每个宏独占一个以 ID 命名的目录。
func (s *Store) Save(m Macro, preview []byte) error {
	if err := validateMacro(m); err != nil {
		return err
	}
	id, err := cleanID(m.Manifest.ID)
	if err != nil {
		return err
	}
	m.Manifest.ID = id
	if err := s.ensureRoot(); err != nil {
		return err
	}
	dir := s.macroDir(id)
	if err := os.MkdirAll(dir, macroDirMode); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, manifestFileName), m.Manifest); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, eventsFileName), m.Events); err != nil {
		return err
	}
	if len(preview) > 0 {
		if err := os.WriteFile(filepath.Join(dir, previewFileName), preview, macroFileMode); err != nil {
			return err
		}
	}
	return nil
}

// List 扫描本地宏目录并返回按创建时间倒序排列的摘要。
func (s *Store) List() ([]MacroSummary, error) {
	if err := s.ensureRoot(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	items := make([]MacroSummary, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := s.ReadManifest(entry.Name())
		if err != nil {
			continue
		}
		summary := manifestToSummary(manifest)
		previewPath := filepath.Join(s.macroDir(entry.Name()), previewFileName)
		if _, err := os.Stat(previewPath); err == nil {
			summary.HasPreview = true
			summary.PreviewURL = "/api/macro/preview/" + manifest.ID
		}
		items = append(items, summary)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

// Read 读取完整宏数据，并再次校验 manifest 与 events 是否一致。
func (s *Store) Read(id string) (Macro, error) {
	id, err := cleanID(id)
	if err != nil {
		return Macro{}, err
	}
	manifest, err := s.ReadManifest(id)
	if err != nil {
		return Macro{}, err
	}
	var events []Event
	if err := readJSON(filepath.Join(s.macroDir(id), eventsFileName), &events); err != nil {
		return Macro{}, err
	}
	m := Macro{Manifest: manifest, Events: events}
	if err := validateMacro(m); err != nil {
		return Macro{}, err
	}
	return m, nil
}

// ResolveID 支持用户输入 ID 或名称；名称匹配忽略大小写。
func (s *Store) ResolveID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("宏 ID 或名称不能为空")
	}
	if id, err := cleanID(value); err == nil {
		if _, err := s.ReadManifest(id); err == nil {
			return id, nil
		}
	}
	items, err := s.List()
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if item.ID == value || strings.EqualFold(item.Name, value) {
			return item.ID, nil
		}
	}
	return "", fmt.Errorf("未找到宏: %s", value)
}

// Detail 返回宏摘要和完整事件数组。
func (s *Store) Detail(id string) (MacroDetail, error) {
	m, err := s.Read(id)
	if err != nil {
		return MacroDetail{}, err
	}
	summary := manifestToSummary(m.Manifest)
	if _, err := os.Stat(filepath.Join(s.macroDir(m.Manifest.ID), previewFileName)); err == nil {
		summary.HasPreview = true
		summary.PreviewURL = "/api/macro/preview/" + m.Manifest.ID
	}
	return MacroDetail{MacroSummary: summary, Events: m.Events}, nil
}

// ReadManifest 读取并校验 manifest.json。
func (s *Store) ReadManifest(id string) (Manifest, error) {
	id, err := cleanID(id)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := readJSON(filepath.Join(s.macroDir(id), manifestFileName), &manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, validateManifest(manifest)
}

// Delete 删除指定宏目录。
func (s *Store) Delete(id string) error {
	id, err := cleanID(id)
	if err != nil {
		return err
	}
	return os.RemoveAll(s.macroDir(id))
}

// UpdateMetadata 只更新 manifest 中的名称和说明，不改动事件文件。
func (s *Store) UpdateMetadata(id string, req UpdateMacroRequest) (MacroSummary, error) {
	id, err := cleanID(id)
	if err != nil {
		return MacroSummary{}, err
	}
	manifest, err := s.ReadManifest(id)
	if err != nil {
		return MacroSummary{}, err
	}
	manifest.Name = trimMacroText(req.Name, maxMacroName)
	manifest.Description = trimMacroText(req.Description, maxDescription)
	if strings.TrimSpace(manifest.Name) == "" {
		return MacroSummary{}, errors.New("宏名称不能为空")
	}
	if err := validateManifest(manifest); err != nil {
		return MacroSummary{}, err
	}
	if err := writeJSON(filepath.Join(s.macroDir(id), manifestFileName), manifest); err != nil {
		return MacroSummary{}, err
	}
	summary := manifestToSummary(manifest)
	if _, err := os.Stat(filepath.Join(s.macroDir(id), previewFileName)); err == nil {
		summary.HasPreview = true
		summary.PreviewURL = "/api/macro/preview/" + manifest.ID
	}
	return summary, nil
}

// PreviewPath 返回预览图文件路径。
func (s *Store) PreviewPath(id string) (string, error) {
	id, err := cleanID(id)
	if err != nil {
		return "", err
	}
	path := filepath.Join(s.macroDir(id), previewFileName)
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return path, nil
}

// Export 导出自包含 .abgimacro.zip 宏包。
func (s *Store) Export(id string, w io.Writer) error {
	m, err := s.Read(id)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	defer zw.Close()
	if err := addJSONToZip(zw, manifestFileName, m.Manifest); err != nil {
		return err
	}
	if err := addJSONToZip(zw, eventsFileName, m.Events); err != nil {
		return err
	}
	previewPath := filepath.Join(s.macroDir(m.Manifest.ID), previewFileName)
	if _, err := os.Stat(previewPath); err == nil {
		if err := addFileToZip(zw, previewFileName, previewPath); err != nil {
			return err
		}
	}
	return nil
}

// Import 校验宏包后写入本地宏库。
func (s *Store) Import(path string) (MacroSummary, error) {
	m, preview, err := readMacroPackage(path)
	if err != nil {
		return MacroSummary{}, err
	}
	if err := s.Save(m, preview); err != nil {
		return MacroSummary{}, err
	}
	summary := manifestToSummary(m.Manifest)
	if len(preview) > 0 {
		summary.HasPreview = true
		summary.PreviewURL = "/api/macro/preview/" + m.Manifest.ID
	}
	return summary, nil
}

// macroDir 返回指定宏 ID 对应的目录路径。
func (s *Store) macroDir(id string) string {
	return filepath.Join(s.root, id)
}

// readMacroPackage 读取宏包。只接受固定文件名，拒绝脚本和额外路径。
func readMacroPackage(path string) (Macro, []byte, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return Macro{}, nil, fmt.Errorf("宏包无法打开: %w", err)
	}
	defer reader.Close()

	var manifest Manifest
	var events []Event
	var preview []byte
	hasManifest := false
	hasEvents := false

	for _, file := range reader.File {
		name := filepath.ToSlash(file.Name)
		// 防止 zip slip：宏包内路径必须是顶层相对文件名。
		if !isSafeZipName(name) {
			return Macro{}, nil, fmt.Errorf("宏包包含非法路径: %s", file.Name)
		}
		switch name {
		case manifestFileName:
			if err := readZipJSON(file, &manifest); err != nil {
				return Macro{}, nil, err
			}
			hasManifest = true
		case eventsFileName:
			if err := readZipJSON(file, &events); err != nil {
				return Macro{}, nil, err
			}
			hasEvents = true
		case previewFileName:
			data, err := readZipFile(file, 5*1024*1024)
			if err != nil {
				return Macro{}, nil, err
			}
			preview = data
		}
	}
	if !hasManifest {
		return Macro{}, nil, errors.New("宏包缺少 manifest.json")
	}
	if !hasEvents {
		return Macro{}, nil, errors.New("宏包缺少 events.json")
	}
	m := Macro{Manifest: manifest, Events: events}
	if err := validateMacro(m); err != nil {
		return Macro{}, nil, err
	}
	return m, preview, nil
}

// isSafeZipName 校验 zip 内路径，避免绝对路径和 ../ 穿越。
func isSafeZipName(name string) bool {
	if name == "" || filepath.IsAbs(name) || strings.Contains(name, "\\") {
		return false
	}
	clean := pathClean(name)
	return clean == name && !strings.HasPrefix(clean, "../") && clean != ".."
}

// pathClean 用平台无关方式规整 zip 路径。
func pathClean(name string) string {
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean == "." {
		return ""
	}
	return clean
}

// writeJSON 以稳定的缩进格式写 JSON，便于人工排查宏包内容。
func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, macroFileMode)
}

// readJSON 从本地文件读取 JSON。
func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

// addJSONToZip 将 JSON 对象写入 zip。
func addJSONToZip(zw *zip.Writer, name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(macroFileMode)
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

// addFileToZip 将本地文件写入 zip。
func addFileToZip(zw *zip.Writer, name string, path string) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(macroFileMode)
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(writer, file)
	return err
}

// readZipJSON 从 zip 条目读取 JSON，并限制最大体积。
func readZipJSON(file *zip.File, value any) error {
	data, err := readZipFile(file, 20*1024*1024)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

// readZipFile 读取 zip 条目，使用 LimitReader 防止异常大文件占满内存。
func readZipFile(file *zip.File, maxBytes int64) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	limited := io.LimitReader(reader, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s 过大", file.Name)
	}
	return data, nil
}

// manifestToSummary 将 manifest 转成列表展示用摘要。
func manifestToSummary(manifest Manifest) MacroSummary {
	return MacroSummary{
		ID:               manifest.ID,
		Name:             manifest.Name,
		Description:      manifest.Description,
		CreatedAt:        manifest.CreatedAt,
		Screen:           manifest.Screen,
		EventCount:       manifest.EventCount,
		DurationMs:       manifest.DurationMs,
		SourceAppVersion: manifest.SourceAppVersion,
		CoordinateMode:   manifest.CoordinateMode,
	}
}

// cleanID 校验宏 ID 只能作为单层目录名使用。
func cleanID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", errors.New("宏 ID 不能为空")
	}
	if id == "." {
		return "", errors.New("宏 ID 非法: .")
	}
	if filepath.Base(id) != id || strings.Contains(id, "..") || strings.ContainsAny(id, `\/<>:"|?*`) {
		return "", fmt.Errorf("宏 ID 非法: %s", id)
	}
	return id, nil
}
