package combatstrategy

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"auto-bgi/genshin/internal/userpath"
)

// Service 由宿主注入目录和已有角色资料，不反向依赖根 Go 模块。
type Service struct {
	Roots      func() (betterGI, data string)
	Characters func() []Character
	Candidates func() []Snippet
	mu         sync.Mutex
}

// Failure 保留可供前端处理的冲突类型和语法诊断。
type Failure struct {
	Code        string       `json:"code"`
	Message     string       `json:"message"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

func (e *Failure) Error() string { return e.Message }

// FileDocument 的版本基于原始字节；正文统一 LF 交给编辑器，覆盖时恢复原格式。
type FileDocument struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Version string `json:"version"`
	BOM     bool   `json:"bom"`
	Newline string `json:"newline"`
}
type FileItem struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}
type FileList struct {
	Files       []FileItem `json:"files"`
	Directories []string   `json:"directories"`
	Warnings    []string   `json:"warnings"`
}
type SaveRequest struct {
	Path            string `json:"path"`
	Content         string `json:"content"`
	Mode            string `json:"mode"`
	ExpectedVersion string `json:"expectedVersion"`
}

// GetCatalog 合并已安装 BetterGI 的标准角色和别名；读不到时使用宿主已有角色表。
func (s *Service) GetCatalog() Catalog {
	characters := []Character{}
	if s.Characters != nil {
		characters = s.Characters()
	}
	// 养成目录按元素区分旅行者，但 TXT 执行器使用统一的无空格角色名称。
	standardized := make([]Character, 0, len(characters))
	seenCharacters := map[string]bool{}
	for _, character := range characters {
		character.Name = TXTCharacterName(character.Name)
		if !seenCharacters[character.Name] {
			seenCharacters[character.Name] = true
			standardized = append(standardized, character)
		}
	}
	characters = standardized
	bgi, _ := s.Roots()
	if bgi != "" {
		if data, err := os.ReadFile(filepath.Join(bgi, "GameTask", "AutoFight", "Assets", "combat_avatar.json")); err == nil && len(data) < 2*1024*1024 {
			var installed []struct {
				Name  string   `json:"name"`
				Alias []string `json:"alias"`
			}
			if json.Unmarshal(data, &installed) == nil {
				for _, item := range installed {
					if item.Name == "" || item.Name == "未知角色" {
						continue
					}
					found := false
					for index := range characters {
						if characters[index].Name == item.Name {
							characters[index].Aliases = item.Alias
							found = true
							break
						}
					}
					if !found {
						characters = append(characters, Character{item.Name, item.Alias})
					}
				}
			}
		}
	}
	snippets := BuiltinSnippets()
	if s.Candidates != nil {
		for _, candidate := range s.Candidates() {
			candidate.Character = TXTCharacterName(candidate.Character)
			snippets = append(snippets, candidate)
		}
	}
	return Catalog{Actions(), characters, snippets, DocURL, MaxBytes, KeyNames()}
}

// TXTCharacterName 将养成用途的旅行者元素标签转换成宿主策略角色名。
func TXTCharacterName(name string) string {
	if strings.HasPrefix(name, "旅行者 (") || strings.HasPrefix(name, "旅行者（") {
		return "旅行者"
	}
	return name
}

// strategyRoot 使用 Go 的目录句柄沙箱约束所有后续读写，拒绝链接越界。
func (s *Service) strategyRoot(create bool) (*os.Root, error) {
	bgi, _ := s.Roots()
	if strings.TrimSpace(bgi) == "" {
		return nil, errors.New("请先配置 BetterGI 目录")
	}
	userRoot, err := userpath.Resolve(bgi)
	if err != nil {
		return nil, fmt.Errorf("无法访问 BetterGI User 目录：%w", err)
	}
	root, err := os.OpenRoot(userRoot)
	if err != nil {
		return nil, fmt.Errorf("无法访问 BetterGI 目录：%w", err)
	}
	defer root.Close()
	if create {
		if err = root.MkdirAll("AutoFight", 0755); err != nil {
			return nil, err
		}
	}
	return root.OpenRoot("AutoFight")
}

// normalizePath 只允许相对 TXT 路径，兼容来自浏览器的正斜线。
func normalizePath(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	if value == "" || strings.HasPrefix(value, "/") || len(value) > 240 {
		return "", errors.New("策略路径不能为空、不能为绝对路径且不能超过 240 字节")
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `<>:"|?*`) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", errors.New("策略路径包含不允许的目录或文件名")
		}
		for _, char := range part {
			if char < 32 {
				return "", errors.New("策略路径不能含控制字符")
			}
		}
		device := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		// Windows 也将 COM¹、LPT² 等上标数字识别为设备名称，不能按字节长度判断。
		portDevice := (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) && utf8.RuneCountInString(device[3:]) == 1 && strings.ContainsAny(device[3:], "123456789¹²³")
		if device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" || portDevice {
			return "", errors.New("不能使用 Windows 保留名称")
		}
	}
	if !strings.EqualFold(filepath.Ext(value), ".txt") {
		return "", errors.New("策略文件必须使用 .txt 扩展名")
	}
	if strings.TrimSpace(strings.TrimSuffix(filepath.Base(value), filepath.Ext(value))) == "" {
		return "", errors.New("策略文件名不能为空")
	}
	return value, nil
}

// List 递归读取实际 TXT 文件，目录和不可读项分别返回，避免单个异常清空列表。
func (s *Service) List() (FileList, error) {
	result := FileList{[]FileItem{}, []string{""}, []string{}}
	root, err := s.strategyRoot(false)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			result.Warnings = append(result.Warnings, path+"：无法读取")
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() {
			if path != "." {
				result.Directories = append(result.Directories, path)
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".txt") {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		result.Files = append(result.Files, FileItem{path, info.Size(), info.ModTime().Format(time.RFC3339)})
		return nil
	})
	sort.Slice(result.Files, func(i, j int) bool { return result.Files[i].Path < result.Files[j].Path })
	return result, err
}

// readBytes 对读取施加大小和常规文件限制，防止设备文件及过大文件进入编辑器。
func readBytes(root *os.Root, path string) ([]byte, error) {
	file, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBytes+3 {
		return nil, errors.New("仅支持不超过 128 KiB 的普通 TXT 文件")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxBytes+4))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})) > MaxBytes || !utf8.Valid(data) {
		return nil, errors.New("文件必须是 UTF-8，且正文不能超过 128 KiB")
	}
	return data, nil
}

// digest 同时用于文件版本、收藏版本及隔离不同源路径的备份目录。
func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func document(path string, data []byte) FileDocument {
	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	} else if bytes.Contains(data, []byte("\r")) {
		newline = "\r"
	}
	bom := bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf})
	content := strings.ReplaceAll(strings.ReplaceAll(string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), "\r\n", "\n"), "\r", "\n")
	return FileDocument{path, content, digest(data), bom, newline}
}
func (s *Service) Read(path string) (FileDocument, error) {
	path, err := normalizePath(path)
	if err != nil {
		return FileDocument{}, err
	}
	root, err := s.strategyRoot(false)
	if err != nil {
		return FileDocument{}, err
	}
	defer root.Close()
	data, err := readBytes(root, path)
	if err != nil {
		return FileDocument{}, err
	}
	return document(path, data), nil
}

// Save 先校验再写入；新建通过硬链接发布完整临时文件，绝不覆盖同名文件。
func (s *Service) Save(req SaveRequest) (FileDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := normalizePath(req.Path)
	if err != nil {
		return FileDocument{}, err
	}
	if req.Mode != "create" && req.Mode != "update" {
		return FileDocument{}, errors.New("保存模式必须为 create 或 update")
	}
	content := strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(req.Content, "\ufeff"), "\r\n", "\n"), "\r", "\n")
	diagnostics := Validate(content, s.GetCatalog().Characters)
	if HasErrors(diagnostics) {
		return FileDocument{}, &Failure{"validation", "策略存在语法错误，请先修正", diagnostics}
	}
	root, err := s.strategyRoot(true)
	if err != nil {
		return FileDocument{}, err
	}
	defer root.Close()
	old, readErr := readBytes(root, path)
	if req.Mode == "create" && !errors.Is(readErr, os.ErrNotExist) {
		if readErr != nil {
			return FileDocument{}, readErr
		}
		return FileDocument{}, &Failure{Code: "conflict", Message: "同名文件已存在，请更换文件名"}
	}
	if req.Mode == "update" && (readErr != nil || req.ExpectedVersion == "" || digest(old) != req.ExpectedVersion) {
		return FileDocument{}, &Failure{Code: "conflict", Message: "原文件已改变或被删除，请重新读取或另存为副本"}
	}
	data := []byte(content)
	if req.Mode == "update" {
		original := document(path, old)
		data = []byte(strings.ReplaceAll(content, "\n", original.Newline))
		// 按实际落盘的正文检查大小，避免恢复 CRLF 后生成编辑器无法再次打开的文件。
		if len(data) > MaxBytes {
			return FileDocument{}, errors.New("保留原文件换行后正文超过 128 KiB，请缩短策略或另存为新文件")
		}
		if original.BOM {
			data = append([]byte{0xef, 0xbb, 0xbf}, data...)
		}
		if err = s.backup(path, old); err != nil {
			return FileDocument{}, fmt.Errorf("备份失败，原文件未覆盖：%w", err)
		}
	}
	// 所选父目录必须已经存在，避免路径输入意外创建目录树。
	if info, err := root.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return FileDocument{}, errors.New("保存目录不存在，请选择已有目录")
	}
	temp, err := writeTemp(root, filepath.Dir(path), data)
	if err != nil {
		return FileDocument{}, err
	}
	defer root.Remove(temp)
	if req.Mode == "create" {
		err = root.Link(temp, path)
	} else {
		// 在发布前再次核对，拦截编辑器保存期间可观察到的外部修改。
		latest, e := readBytes(root, path)
		if e != nil || digest(latest) != req.ExpectedVersion {
			return FileDocument{}, &Failure{Code: "conflict", Message: "保存期间文件被外部修改，已保留编辑内容"}
		}
		err = userpath.WriteFilePreserveHardlink(filepath.Join(root.Name(), path), data, 0600)
	}
	if errors.Is(err, os.ErrExist) {
		return FileDocument{}, &Failure{Code: "conflict", Message: "同名文件已存在，请另存新名称"}
	}
	if err != nil {
		return FileDocument{}, fmt.Errorf("写入失败，未发布临时文件：%w", err)
	}
	return document(path, data), nil
}

// randomID 为临时文件和个人连招分配不可预测标识。
func randomID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}
func writeTemp(root *os.Root, dir string, data []byte) (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, ".abgi-"+id+".tmp")
	file, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = root.Remove(path)
		return "", err
	}
	return path, nil
}

// dataRoot 的配置独立于 BetterGI，收藏可在未配置游戏目录时使用。
func (s *Service) dataRoot() (*os.Root, error) {
	_, dir := s.Roots()
	if dir == "" {
		return nil, errors.New("ABGI 数据目录未配置")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}
func (s *Service) backup(path string, data []byte) error {
	root, err := s.dataRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	// 同一路径但不同 BetterGI 安装目录的备份互相隔离。
	bgi, _ := s.Roots()
	dir := "backups/" + digest([]byte(strings.ToLower(bgi+"/"+path)))
	if err = root.MkdirAll(dir, 0700); err != nil {
		return err
	}
	id, err := randomID()
	if err != nil {
		return err
	}
	name := dir + "/" + time.Now().UTC().Format("20060102T150405.000000000") + "-" + id + ".bak"
	if err = root.WriteFile(name, data, 0600); err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return err
	}
	// ReadDir 按名称排序，时间前缀保证保留最近十份。
	for len(entries) > 10 {
		if err = root.Remove(dir + "/" + entries[0].Name()); err != nil {
			return err
		}
		entries = entries[1:]
	}
	return nil
}

// readSnippets 在文件损坏时返回错误，不把未知状态当空收藏覆盖。
func readSnippets(root *os.Root) ([]Snippet, error) {
	items := []Snippet{}
	file, err := root.Open("snippets.json")
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8*1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8*1024*1024 {
		return nil, errors.New("连招收藏文件过大")
	}
	if err = json.Unmarshal(data, &items); err != nil {
		return nil, errors.New("连招收藏文件损坏，请保留文件并修复后重试")
	}
	if items == nil {
		return nil, errors.New("连招收藏文件必须为数组，不能为 null")
	}
	return items, nil
}
func (s *Service) Snippets() ([]Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.dataRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readSnippets(root)
}

// ChangeSnippet 对单条收藏做版本检查，同一主机的多个浏览器不会静默覆盖彼此编辑。
func (s *Service) ChangeSnippet(id, version string, item Snippet, remove bool) ([]Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.dataRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	items, err := readSnippets(root)
	if err != nil {
		return nil, err
	}
	index := -1
	for i := range items {
		if items[i].ID == id {
			index = i
			break
		}
	}
	if id != "" && (index < 0 || version == "" || items[index].Version != version) {
		return nil, &Failure{Code: "conflict", Message: "连招已被其他浏览器修改或删除，请刷新后重试"}
	}
	if remove {
		if index < 0 {
			return nil, errors.New("请选择需要删除的连招")
		}
		items = append(items[:index], items[index+1:]...)
	} else {
		item.Name = strings.TrimSpace(item.Name)
		item.Content = strings.TrimSpace(item.Content)
		if item.Name == "" || utf8.RuneCountInString(item.Name) > 80 || utf8.RuneCountInString(item.Description) > 1000 || utf8.RuneCountInString(item.Character) > 80 {
			return nil, errors.New("连招名称必填且不超过 80 字；说明不超过 1000 字")
		}
		if strings.ContainsAny(item.Content, "\r\n;|") {
			return nil, errors.New("收藏只包含一个连续动作串，请不要填写角色前缀、分号或轮次分段")
		}
		diagnostics := Validate("连招角色 "+item.Content, nil)
		if HasErrors(diagnostics) {
			return nil, &Failure{"validation", "连招动作存在语法错误", diagnostics}
		}
		if id == "" {
			if len(items) >= 500 {
				return nil, errors.New("最多收藏 500 条连招")
			}
			id, err = randomID()
			if err != nil {
				return nil, err
			}
		}
		item.ID = id
		item.Source = "个人收藏"
		item.Category = "personal"
		item.Version = ""
		data, _ := json.Marshal(item)
		item.Version = digest(data)
		if index < 0 {
			items = append(items, item)
		} else {
			items[index] = item
		}
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) > 8*1024*1024 {
		return nil, errors.New("连招收藏总大小不能超过 8 MiB")
	}
	temp, err := writeTemp(root, ".", data)
	if err != nil {
		return nil, err
	}
	defer root.Remove(temp)
	if err = userpath.WriteFilePreserveHardlink(filepath.Join(root.Name(), "snippets.json"), data, 0600); err != nil {
		return nil, err
	}
	return items, nil
}
