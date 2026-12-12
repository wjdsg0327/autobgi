// Package store 将节点视图和解密入口分开，防止接口序列化时意外泄露凭据。
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("节点不存在")
	ErrDisabled = errors.New("节点已停用")
	ErrInvalid  = errors.New("节点参数无效")
)

// Protector 的替换边界用于跨平台与隔离测试；生产 Windows 实现始终使用当前用户 DPAPI。
type Protector interface {
	Protect([]byte) ([]byte, error)
	Unprotect([]byte) ([]byte, error)
}

// View 不包含任何明文或密文凭据字段，因此可以直接交给本地前端。
type View struct {
	ID               string     `json:"id"`
	DisplayName      string     `json:"displayName"`
	SystemName       string     `json:"systemName"`
	Address          string     `json:"address"`
	Enabled          bool       `json:"enabled"`
	ConnectionStatus string     `json:"connectionStatus"`
	LastCheckedAt    *time.Time `json:"lastCheckedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	HasAPIKey        bool       `json:"hasApiKey"`
}

// Input 的空密钥仅在更新时表示保留已有凭据，避免编辑名称时必须再次输入。
type Input struct {
	DisplayName string `json:"displayName"`
	Address     string `json:"address"`
	APIKey      string `json:"apiKey"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// 保留业务端熟悉的类型别名，方便调用方对照既有团酱接口。
type ConnectionView = View
type ConnectionInput = Input

// Remote 只允许后端取用，禁止通过 JSON 将内部代理凭据返回浏览器。
type Remote struct {
	Address string `json:"-"`
	APIKey  string `json:"-"`
}

// record 将磁盘密文与公共视图组合，落盘时不会出现 apiKey 明文字段。
type record struct {
	View
	Ciphertext []byte `json:"apiKeyCiphertext"`
}

// diskData 使用版本号拒绝误读未来文件，避免升级后静默覆盖不兼容数据。
type diskData struct {
	Version int      `json:"version"`
	Nodes   []record `json:"nodes"`
}

// Store 的写入先持久化完整快照再发布内存状态，使保存失败不影响现有节点。
type Store struct {
	mu        sync.RWMutex
	path      string
	protector Protector
	nodes     []record
	icePath   string
	ice       ICEConfig
}

// Open 默认为用户配置目录，显式目录使开发、自检与测试不会覆盖用户节点。
func Open(dataDir string, protector Protector) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("读取用户配置目录: %w", err)
		}
		dataDir = filepath.Join(base, "ABGI", "teamClient")
	}
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("创建节点数据目录: %w", err)
	}
	if protector == nil {
		protector, err = NewProtector(dataDir)
		if err != nil {
			return nil, err
		}
	}
	s := &Store{path: filepath.Join(dataDir, "nodes.json"), protector: protector, nodes: []record{}, icePath: filepath.Join(dataDir, "ice.json")}
	// 节点文件尚未创建时也读取网络配置，保证首次打开和再次启动遵循同一偏好。
	if err := s.loadICE(); err != nil {
		return nil, err
	}
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取节点文件: %w", err)
	}
	defer file.Close()
	var saved diskData
	decoder := json.NewDecoder(io.LimitReader(file, 8*1024*1024+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&saved); err != nil {
		return nil, fmt.Errorf("节点文件格式无效: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) || saved.Version != 1 {
		return nil, errors.New("节点文件版本或尾部内容无效")
	}
	seen := make(map[string]bool)
	for _, node := range saved.Nodes {
		if node.ID == "" || seen[node.ID] || len(node.Ciphertext) == 0 {
			return nil, errors.New("节点文件包含无效标识或缺少加密凭据")
		}
		if _, _, _, err := normalize(Input{DisplayName: node.DisplayName, Address: node.Address}, false); err != nil {
			return nil, errors.New("节点文件包含无效名称或地址")
		}
		seen[node.ID] = true
	}
	s.nodes = saved.Nodes
	if s.nodes == nil {
		s.nodes = []record{}
	}
	return s, nil
}

// List 返回独立快照，时间指针也复制，防止调用方意外修改内部状态。
func (s *Store) List() []View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	views := make([]View, 0, len(s.nodes))
	for _, node := range s.nodes {
		views = append(views, publicView(node))
	}
	return views
}

// Get 使用与列表相同的脱敏边界，所有公开读接口都没有解密步骤。
func (s *Store) Get(id string) (View, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index := s.index(id)
	if index < 0 {
		return View{}, ErrNotFound
	}
	return publicView(s.nodes[index]), nil
}

// Create 在加锁前保护凭据，避免平台调用阻塞节点列表读取。
func (s *Store) Create(input Input) (View, error) {
	name, address, key, err := normalize(input, true)
	if err != nil {
		return View{}, err
	}
	ciphertext, err := s.protector.Protect([]byte(key))
	if err != nil {
		return View{}, errors.New("保护节点凭据失败")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return View{}, err
	}
	now := time.Now().UTC()
	view := View{ID: hex.EncodeToString(random[:]), DisplayName: name, Address: address, Enabled: true,
		ConnectionStatus: "unknown", CreatedAt: now, UpdatedAt: now, HasAPIKey: true}
	if input.Enabled != nil {
		view.Enabled = *input.Enabled
	}
	node := record{View: view, Ciphertext: ciphertext}
	s.mu.Lock()
	defer s.mu.Unlock()
	nodes := append(slices.Clone(s.nodes), node)
	if err := s.commit(nodes); err != nil {
		return View{}, err
	}
	return publicView(node), nil
}

// Update 保留空密钥与未指定的启用状态；地址或凭据改变后要求重新检测连接。
func (s *Store) Update(id string, input Input) (View, error) {
	name, address, key, err := normalize(input, false)
	if err != nil {
		return View{}, err
	}
	var ciphertext []byte
	if key != "" {
		ciphertext, err = s.protector.Protect([]byte(key))
		if err != nil {
			return View{}, errors.New("保护节点凭据失败")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.index(id)
	if index < 0 {
		return View{}, ErrNotFound
	}
	nodes := slices.Clone(s.nodes)
	node := &nodes[index]
	if node.Address != address || key != "" {
		node.ConnectionStatus, node.SystemName, node.LastCheckedAt = "unknown", "", nil
	}
	node.DisplayName, node.Address, node.UpdatedAt = name, address, time.Now().UTC()
	if ciphertext != nil {
		node.Ciphertext = ciphertext
	}
	if input.Enabled != nil {
		node.Enabled = *input.Enabled
	}
	if err := s.commit(nodes); err != nil {
		return View{}, err
	}
	return publicView(*node), nil
}

// SetEnabled 只更改可连接状态，停用后后端 Remote 会立即拒绝新代理请求。
func (s *Store) SetEnabled(id string, enabled bool) (View, error) {
	return s.change(id, func(node *record) { node.Enabled = enabled })
}

// SetStatus 只接受既定连接状态，远端名称也限制为可显示文本。
func (s *Store) SetStatus(id, status, systemName string) (View, error) {
	if status != "online" && status != "offline" && status != "auth_failed" && status != "unknown" {
		return View{}, ErrInvalid
	}
	return s.change(id, func(node *record) {
		now := time.Now().UTC()
		node.ConnectionStatus, node.LastCheckedAt = status, &now
		if systemName != "" {
			node.SystemName = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, string([]rune(systemName)[:min(128, utf8.RuneCountInString(systemName))]))
		}
	})
}

// change 为简单状态变更复用快照事务，不在失败时留下半更新数据。
func (s *Store) change(id string, update func(*record)) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.index(id)
	if index < 0 {
		return View{}, ErrNotFound
	}
	nodes := slices.Clone(s.nodes)
	update(&nodes[index])
	nodes[index].UpdatedAt = time.Now().UTC()
	if err := s.commit(nodes); err != nil {
		return View{}, err
	}
	return publicView(nodes[index]), nil
}

// Delete 提交新快照后才移除内存节点，磁盘异常不会导致用户丢失连接。
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.index(id)
	if index < 0 {
		return ErrNotFound
	}
	nodes := append(slices.Clone(s.nodes[:index]), s.nodes[index+1:]...)
	return s.commit(nodes)
}

// Remote 在锁外解密，只向受信任的 Go 代理代码提供凭据。
func (s *Store) Remote(id string) (Remote, error) {
	s.mu.RLock()
	index := s.index(id)
	if index < 0 {
		s.mu.RUnlock()
		return Remote{}, ErrNotFound
	}
	node := s.nodes[index]
	s.mu.RUnlock()
	if !node.Enabled {
		return Remote{}, ErrDisabled
	}
	plain, err := s.protector.Unprotect(node.Ciphertext)
	if err != nil {
		return Remote{}, errors.New("解密节点凭据失败，请在当前 Windows 用户下重新保存密钥")
	}
	defer clear(plain)
	return Remote{Address: node.Address, APIKey: string(plain)}, nil
}

// index 的调用方必须持有读锁或写锁，避免切片遍历与提交并发。
func (s *Store) index(id string) int {
	for index := range s.nodes {
		if s.nodes[index].ID == id {
			return index
		}
	}
	return -1
}

// publicView 对可变引用做深拷贝，HasAPIKey 始终从实际密文推导。
func publicView(node record) View {
	view := node.View
	view.HasAPIKey = len(node.Ciphertext) > 0
	if view.LastCheckedAt != nil {
		value := *view.LastCheckedAt
		view.LastCheckedAt = &value
	}
	return view
}

// commit 使用同目录临时文件与原子替换，进程意外退出也不会留下截断 JSON。
func (s *Store) commit(nodes []record) error {
	data, err := json.MarshalIndent(diskData{Version: 1, Nodes: nodes}, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(s.path), ".nodes-*.tmp")
	if err != nil {
		return fmt.Errorf("创建节点快照失败: %w", err)
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary, s.path)
	}
	if err != nil {
		return fmt.Errorf("保存节点快照失败: %w", err)
	}
	s.nodes = nodes
	return nil
}

// normalize 与网页约束保持一致，地址只允许 HTTP 源以免泄露凭据到拼接路径。
func normalize(input Input, keyRequired bool) (string, string, string, error) {
	name, address, key := strings.TrimSpace(input.DisplayName), strings.TrimSpace(input.Address), strings.TrimSpace(input.APIKey)
	if name == "" || utf8.RuneCountInString(name) > 128 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", "", "", fmt.Errorf("%w: 节点名称需要 1 到 128 个字符且不能包含控制字符", ErrInvalid)
	}
	parsed, err := url.Parse(address)
	if err != nil || len(address) > 2048 || parsed == nil || parsed.Opaque != "" || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawPath != "" || strings.IndexFunc(address, unicode.IsControl) >= 0 {
		return "", "", "", fmt.Errorf("%w: 地址只能填写 HTTP/HTTPS 协议、主机和端口", ErrInvalid)
	}
	parsed.Path, parsed.Host = "", strings.ToLower(parsed.Host)
	if key == "" && keyRequired {
		return "", "", "", fmt.Errorf("%w: 请输入节点密钥", ErrInvalid)
	}
	if key != "" {
		letters, digits := false, false
		for _, r := range key {
			letters = letters || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			digits = digits || (r >= '0' && r <= '9')
		}
		if len(key) < 12 || len(key) > 256 || !letters || !digits || strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return "", "", "", fmt.Errorf("%w: 密钥需 12 到 256 位、包含字母和数字且不含空白", ErrInvalid)
		}
	}
	return name, parsed.String(), key, nil
}
