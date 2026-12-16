// Package flowresource 提供编排页对 BetterGI 本地脚本和地图追踪路线的读写。
package flowresource

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"auto-bgi/genshin/internal/userpath"
	"auto-bgi/genshin/workflow"
	"github.com/tidwall/pretty"
)

// Document 返回编辑器打开的资源及其磁盘版本。脚本仅编辑 manifest 声明的入口。
type Document struct {
	Key      string `json:"key"`
	Entry    string `json:"entry"`
	Content  string `json:"content"`
	Revision string `json:"revision"`
}

// Mutation 用于创建、修改和删除。修改与删除均需匹配打开时的版本。
type Mutation struct {
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	Content  string `json:"content"`
	Revision string `json:"revision"`
}

// 区分参数错误、版本冲突及文件系统故障，供 HTTP 层选择状态码。
var (
	errInvalid  = errors.New("资源无效")
	errConflict = errors.New("资源冲突")
	writeMu     sync.Mutex
	bom         = []byte{0xef, 0xbb, 0xbf}
)

// localKey 校验每一级原始名称，避免 Windows 设备名、目录回退和路径别名。
func localKey(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	for _, part := range strings.Split(value, "/") {
		if !filepath.IsLocal(part) || part == "." || strings.ContainsAny(part, "<>:\"|?*") ||
			strings.ContainsFunc(part, func(r rune) bool { return r < 32 }) ||
			strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", fmt.Errorf("%w：请输入有效的相对路径", errInvalid)
		}
	}
	return filepath.FromSlash(value), nil
}

// resourcePath 将编辑器标识映射到固定的原生资源目录。
func resourcePath(kind, key string) (string, error) {
	key, err := localKey(key)
	if err != nil {
		return "", err
	}
	switch {
	case kind == "js" && filepath.Base(key) == key:
		return filepath.Join("JsScript", key), nil
	case kind == "pathing" && strings.EqualFold(filepath.Ext(key), ".json"):
		return filepath.Join("AutoPathing", key), nil
	default:
		return "", fmt.Errorf("%w：脚本使用单级目录，路线使用 .json 相对路径", errInvalid)
	}
}

// openUser 固定 BetterGI 安装目录边界；未配置的路径不能退回当前工作目录。
func openUser(install string) (*os.Root, error) {
	if strings.TrimSpace(install) == "" || !filepath.IsAbs(install) {
		return nil, fmt.Errorf("%w：请先设置 BetterGI 安装目录", errInvalid)
	}
	path, err := userpath.Resolve(install)
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(path)
}

// checkLinks 阻止编辑软链接或联接点的别名；新资源可以有尚未创建的父目录。
func checkLinks(root *os.Root, path string) error {
	var current string
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return fmt.Errorf("%w：资源路径不能包含链接", errInvalid)
		}
	}
	return nil
}

// scriptManifest 仅读取定位入口和设置所需的字段，编辑脚本时保留整个原始清单。
type scriptManifest struct {
	Main       string `json:"main"`
	SettingsUI string `json:"settings_ui"`
}

// nativeJSON 兼容 BetterGI 允许的 BOM、行注释和尾随逗号；写盘仍使用用户原文。
func nativeJSON(data []byte) []byte {
	data = bytes.TrimPrefix(data, bom)
	if json.Valid(data) {
		return data
	}
	return pretty.Spec(data)
}

// manifestPath 兼容清单里的 ./ 前缀，随后按相同规则检查绝对路径和回退段。
func manifestPath(path string) (string, error) {
	path = strings.ReplaceAll(path, "\\", "/")
	for strings.HasPrefix(path, "./") {
		path = strings.TrimPrefix(path, "./")
	}
	return localKey(path)
}

// readManifest 按原生 manifest 解析相对路径，兼容带 UTF-8 BOM 的脚本。
func readManifest(root *os.Root, script string) (scriptManifest, []byte, error) {
	var manifest scriptManifest
	filename := filepath.Join(script, "manifest.json")
	if err := checkLinks(root, filename); err != nil {
		return manifest, nil, err
	}
	data, err := root.ReadFile(filename)
	if err != nil {
		return manifest, nil, err
	}
	if err := json.Unmarshal(nativeJSON(data), &manifest); err != nil {
		return manifest, nil, fmt.Errorf("%w：manifest.json 格式错误：%v", errInvalid, err)
	}
	return manifest, data, nil
}

// readDocument 同时纳入清单和入口文件的摘要，外部切换入口后旧编辑器不能覆盖新入口。
func readDocument(root *os.Root, kind, key, location string) (Document, error) {
	path := location
	entry := filepath.Base(location)
	h := sha256.New()
	if kind == "js" {
		manifest, data, err := readManifest(root, location)
		if err != nil {
			return Document{}, err
		}
		entry, err = manifestPath(manifest.Main)
		ext := strings.ToLower(filepath.Ext(entry))
		if err != nil || (ext != ".js" && ext != ".mjs" && ext != ".cjs") {
			return Document{}, fmt.Errorf("%w：清单的 main 必须是相对 JS 入口", errInvalid)
		}
		path = filepath.Join(location, entry)
		sum := sha256.Sum256(data)
		h.Write(sum[:])
	}
	if err := checkLinks(root, path); err != nil {
		return Document{}, err
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return Document{}, err
	}
	if !utf8.Valid(data) {
		return Document{}, fmt.Errorf("%w：文件不是 UTF-8 文本", errInvalid)
	}
	h.Write(data)
	return Document{Key: key, Entry: filepath.ToSlash(entry), Content: string(data), Revision: hex.EncodeToString(h.Sum(nil))}, nil
}

// Settings 读取脚本声明的设置项，包括默认值、选项及扩展字段。
func Settings(root *os.Root, key string) (json.RawMessage, error) {
	location, err := resourcePath("js", key)
	if err != nil {
		return nil, err
	}
	manifest, _, err := readManifest(root, location)
	if err != nil {
		return nil, err
	}
	file := manifest.SettingsUI
	if file == "" {
		file = "settings.json"
	}
	rel, err := manifestPath(file)
	if err != nil || !strings.EqualFold(filepath.Ext(rel), ".json") {
		return nil, fmt.Errorf("%w：设置文件必须是相对 JSON 路径", errInvalid)
	}
	path := filepath.Join(location, rel)
	if err := checkLinks(root, path); err != nil {
		return nil, err
	}
	data, err := root.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && manifest.SettingsUI == "" {
		return json.RawMessage("[]"), nil
	}
	if err != nil {
		return nil, err
	}
	data = bytes.TrimSpace(nativeJSON(data))
	if len(data) == 0 || data[0] != '[' || !json.Valid(data) {
		return nil, fmt.Errorf("%w：脚本设置必须是 JSON 数组", errInvalid)
	}
	return data, nil
}

// validateContent 校验路线点坐标结构，其他原生属性及第三方扩展字段按原文保留。
func validateContent(kind, content string) error {
	data := strings.TrimPrefix(content, "\ufeff")
	if strings.TrimSpace(data) == "" {
		return fmt.Errorf("%w：资源内容不能为空", errInvalid)
	}
	if kind == "pathing" {
		var route struct {
			Info      map[string]json.RawMessage `json:"info"`
			Positions []struct {
				X *float64 `json:"x"`
				Y *float64 `json:"y"`
			} `json:"positions"`
		}
		if err := json.Unmarshal(nativeJSON([]byte(data)), &route); err != nil || route.Info == nil || route.Positions == nil {
			return fmt.Errorf("%w：路线需要 info 对象和 positions 数组，坐标应为数值", errInvalid)
		}
		for index, point := range route.Positions {
			if point.X == nil || point.Y == nil {
				return fmt.Errorf("%w：第 %d 个路线点缺少 x 或 y 坐标", errInvalid, index+1)
			}
		}
	}
	return nil
}

// createResource 先准备完整新脚本目录或路线文件，再一次发布到 BGI 可见的位置。
func createResource(root *os.Root, req Mutation, location string) error {
	if err := checkLinks(root, location); err != nil {
		return err
	}
	if _, err := root.Lstat(location); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return fmt.Errorf("%w：同名资源已经存在", errConflict)
		}
		return err
	}
	dir := filepath.Dir(location)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".abgi-"+rand.Text()+".tmp")
	if req.Kind == "pathing" {
		if err := writeNew(root, tmp, []byte(req.Content)); err != nil {
			return err
		}
		defer root.Remove(tmp)
		return root.Link(tmp, location)
	}
	if err := root.Mkdir(tmp, 0755); err != nil {
		return err
	}
	defer root.RemoveAll(tmp)
	manifest, err := json.MarshalIndent(map[string]any{"manifest_version": 1, "name": req.Key, "version": "1.0", "main": "main.js"}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeNew(root, filepath.Join(tmp, "manifest.json"), manifest); err != nil {
		return err
	}
	if err := writeNew(root, filepath.Join(tmp, "main.js"), []byte(req.Content)); err != nil {
		return err
	}
	return root.Rename(tmp, location)
}

// writeNew 独占创建临时文件并检查关闭结果，写入失败时移除不完整内容。
func writeNew(root *os.Root, path string, data []byte) error {
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = root.Remove(path)
	}
	return err
}

// mutate 串行处理当前服务内的创建、更新及删除，并在发布修改前复核磁盘版本。
func mutate(root *os.Root, req Mutation, method string) (Document, error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	location, err := resourcePath(req.Kind, req.Key)
	if err != nil {
		return Document{}, err
	}
	if method != "DELETE" {
		if err := validateContent(req.Kind, req.Content); err != nil {
			return Document{}, err
		}
	}
	if method == "POST" {
		if err := createResource(root, req, location); err != nil {
			return Document{}, err
		}
		return readDocument(root, req.Kind, req.Key, location)
	}
	// 源内容或清单变化时提示重新打开，调用方可保留未提交的草稿。
	checkRevision := func() (Document, error) {
		doc, err := readDocument(root, req.Kind, req.Key, location)
		if err != nil {
			return Document{}, err
		}
		if req.Revision != doc.Revision {
			return Document{}, fmt.Errorf("%w：资源已变更，请重新打开后再操作", errConflict)
		}
		return doc, nil
	}
	doc, err := checkRevision()
	if err != nil {
		return Document{}, err
	}
	if method == "DELETE" {
		// 将整个脚本项目或路线移出 BGI 可见目录，避免递归删除一半后留下损坏项目。
		workflow.MutationMu.Lock()
		defer workflow.MutationMu.Unlock()
		if err := checkReferences(root, req.Kind, req.Key); err != nil {
			return Document{}, err
		}
		const deletedDir = ".abgi-deleted-resources"
		if err := checkLinks(root, deletedDir); err != nil {
			return Document{}, err
		}
		destDir := filepath.Join(deletedDir, rand.Text(), filepath.Dir(location))
		if err := root.MkdirAll(destDir, 0755); err != nil {
			return Document{}, err
		}
		if _, err := checkRevision(); err != nil {
			return Document{}, err
		}
		return Document{}, root.Rename(location, filepath.Join(destDir, filepath.Base(location)))
	}
	// JS 只改入口正文，其余清单、设置、图片与依赖文件保留原状。
	target := location
	if req.Kind == "js" {
		target = filepath.Join(location, doc.Entry)
	}
	tmp := filepath.Join(filepath.Dir(target), ".abgi-"+rand.Text()+".tmp")
	if err := writeNew(root, tmp, []byte(req.Content)); err != nil {
		return Document{}, err
	}
	defer root.Remove(tmp)
	if _, err := checkRevision(); err != nil {
		return Document{}, err
	}
	if err := userpath.WriteFilePreserveHardlink(filepath.Join(root.Name(), target), []byte(req.Content), 0644); err != nil {
		return Document{}, err
	}
	return readDocument(root, req.Kind, req.Key, location)
}

// checkReferences 扫描当前安装的原生配置组，包含停用的项目和各层子目录。
func checkReferences(root *os.Root, kind, key string) error {
	groups, err := root.OpenRoot("ScriptGroup")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer groups.Close()
	var names []string
	err = fs.WalkDir(groups.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(path), ".json") {
			return nil
		}
		// 文件名来自服务端目录扫描，兼容已有配置组文件链接到外置 JSON 的用法。
		// 这里只提取引用关系；编辑和删除的所有资源路径仍受 os.Root 边界限制。
		data, err := os.ReadFile(filepath.Join(groups.Name(), filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		var group struct {
			Projects []struct{ Name, FolderName, Type string }
		}
		if err := json.Unmarshal(nativeJSON(data), &group); err != nil {
			return fmt.Errorf("%w：配置组 %s 无法解析，无法确认是否引用该资源", errConflict, path)
		}
		for _, item := range group.Projects {
			resource := item.FolderName
			match := kind == "js" && strings.EqualFold(item.Type, "Javascript")
			if kind == "pathing" && strings.EqualFold(item.Type, "Pathing") {
				match = true
				resource = filepath.Join(resource, item.Name)
			}
			if match && strings.EqualFold(filepath.Clean(resource), filepath.Clean(key)) {
				names = append(names, strings.TrimSuffix(path, filepath.Ext(path)))
				break
			}
		}
		return nil
	})
	if err == nil && len(names) > 0 {
		return fmt.Errorf("%w：请先从这些配置组移除并保存引用：%s", errConflict, strings.Join(names, "、"))
	}
	return err
}
