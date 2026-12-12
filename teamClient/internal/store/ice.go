package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/teamProto"
)

// ICEConfig 是仅向本地受保护页面提供的运行配置，凭据不会以该结构直接落盘。
type ICEConfig struct {
	UseDefaultSTUN bool                      `json:"useDefaultSTUN"`
	CustomServers  []teamProto.ICEServerInfo `json:"customServers"`
}

// ICEView 同时提供可编辑配置和生效列表，远控窗口无需自行猜测公共 STUN。
type ICEView struct {
	ICEConfig
	ICEServers []teamProto.ICEServerInfo `json:"iceServers"`
}

// iceRecord 显式排除明文 credential，防止新增字段时意外序列化 TURN 密码。
type iceRecord struct {
	URLs                 []string `json:"urls"`
	Username             string   `json:"username,omitempty"`
	CredentialCiphertext []byte   `json:"credentialCiphertext,omitempty"`
}

// iceDisk 使用指针识别缺失的布尔值，避免损坏配置静默关闭公共 STUN。
type iceDisk struct {
	Version        int         `json:"version"`
	UseDefaultSTUN *bool       `json:"useDefaultSTUN"`
	CustomServers  []iceRecord `json:"customServers"`
}

// DefaultICEServers 每次返回独立切片，与被控端公共 STUN 的地址和顺序保持一致。
func DefaultICEServers() []teamProto.ICEServerInfo {
	return []teamProto.ICEServerInfo{{URLs: []string{
		"stun:stun.miwifi.com:3478", "stun:stun.chat.bilibili.com:3478",
		"stun:stun.qq.com:3478", "stun:stun.l.google.com:19302",
	}}}
}

// EffectiveServers 合并相同凭据下的重复地址；用户关闭默认 STUN 后不会重新注入。
func (config ICEConfig) EffectiveServers() []teamProto.ICEServerInfo {
	servers := make([]teamProto.ICEServerInfo, 0, len(config.CustomServers)+1)
	if config.UseDefaultSTUN {
		servers = append(servers, DefaultICEServers()...)
	}
	servers = append(servers, config.CustomServers...)
	return deduplicateICEServers(servers)
}

// ICESettings 返回深拷贝，页面修改配置不能影响活跃连接使用的存储快照。
func (s *Store) ICESettings() ICEView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	config := ICEConfig{UseDefaultSTUN: s.ice.UseDefaultSTUN, CustomServers: deduplicateICEServers(s.ice.CustomServers)}
	return ICEView{ICEConfig: config, ICEServers: config.EffectiveServers()}
}

// SaveICESettings 校验并保护每项凭据，完成原子写入后才发布内存中的新配置。
func (s *Store) SaveICESettings(config ICEConfig) (ICEView, error) {
	if err := validateICEConfig(config); err != nil {
		return ICEView{}, err
	}
	config.CustomServers = deduplicateICEServers(config.CustomServers)
	saved := iceDisk{Version: 1, UseDefaultSTUN: &config.UseDefaultSTUN, CustomServers: make([]iceRecord, 0, len(config.CustomServers))}
	for _, server := range config.CustomServers {
		record := iceRecord{URLs: server.URLs, Username: server.Username}
		if server.Credential != "" {
			plain := []byte(server.Credential)
			ciphertext, err := s.protector.Protect(plain)
			clear(plain)
			if err != nil || len(ciphertext) == 0 {
				return ICEView{}, errors.New("保护 ICE 凭据失败")
			}
			record.CredentialCiphertext = ciphertext
		}
		saved.CustomServers = append(saved.CustomServers, record)
	}
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return ICEView{}, errors.New("生成 ICE 配置失败")
	}
	// 写入上限与启动读取上限保持一致，避免成功保存后因膨胀的密文或缩进无法重启。
	if len(data) > 2<<20 {
		return ICEView{}, fmt.Errorf("%w: ICE 配置超过大小限制", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeICESnapshot(s.icePath, data); err != nil {
		return ICEView{}, err
	}
	s.ice = config
	return ICEView{ICEConfig: ICEConfig{UseDefaultSTUN: config.UseDefaultSTUN, CustomServers: deduplicateICEServers(config.CustomServers)}, ICEServers: config.EffectiveServers()}, nil
}

// loadICE 只接受版本化密文结构，损坏或无法解密时明确失败而不是覆盖用户配置。
func (s *Store) loadICE() error {
	s.ice = ICEConfig{UseDefaultSTUN: true, CustomServers: []teamProto.ICEServerInfo{}}
	file, err := os.Open(s.icePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("读取 ICE 配置失败")
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Size() > 2<<20 {
		return errors.New("ICE 配置超过大小限制或无法读取")
	}
	var saved iceDisk
	decoder := json.NewDecoder(io.LimitReader(file, 2<<20+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil || decoder.Decode(new(any)) != io.EOF || saved.Version != 1 || saved.UseDefaultSTUN == nil || len(saved.CustomServers) > 32 {
		return errors.New("ICE 配置格式或版本无效")
	}
	config := ICEConfig{UseDefaultSTUN: *saved.UseDefaultSTUN, CustomServers: make([]teamProto.ICEServerInfo, 0, len(saved.CustomServers))}
	for _, record := range saved.CustomServers {
		server := teamProto.ICEServerInfo{URLs: record.URLs, Username: record.Username}
		if len(record.CredentialCiphertext) > 0 {
			plain, err := s.protector.Unprotect(record.CredentialCiphertext)
			if err != nil {
				return errors.New("解密 ICE 凭据失败，请使用保存配置时的 Windows 用户")
			}
			server.Credential = string(plain)
			clear(plain)
		}
		config.CustomServers = append(config.CustomServers, server)
	}
	if err := validateICEConfig(config); err != nil {
		return errors.New("ICE 配置包含无效服务")
	}
	config.CustomServers = deduplicateICEServers(config.CustomServers)
	s.ice = config
	return nil
}

// validateICEConfig 复用共享协议校验，报错只描述字段，不回显含有凭据的输入。
func validateICEConfig(config ICEConfig) error {
	if len(config.CustomServers) > 32 {
		return fmt.Errorf("%w: ICE 服务最多允许 32 项", ErrInvalid)
	}
	for _, server := range config.CustomServers {
		if err := server.Validate(); err != nil || len(server.Username) > 4096 || len(server.Credential) > 16384 {
			return fmt.Errorf("%w: ICE 服务地址或凭据格式无效", ErrInvalid)
		}
	}
	return nil
}

// deduplicateICEServers 保持用户顺序并深拷贝 URL；凭据不同的同址 TURN 仍可独立使用。
func deduplicateICEServers(servers []teamProto.ICEServerInfo) []teamProto.ICEServerInfo {
	result := make([]teamProto.ICEServerInfo, 0, len(servers))
	seen := make(map[string]bool)
	for _, server := range servers {
		copy := teamProto.ICEServerInfo{URLs: []string{}, Username: server.Username, Credential: server.Credential}
		for _, address := range server.URLs {
			// ICE URI 的主机及协议不区分大小写，transport 枚举已由协议严格限制。
			identity, _ := json.Marshal([]string{strings.ToLower(address), server.Username, server.Credential})
			key := string(identity)
			if !seen[key] {
				seen[key] = true
				copy.URLs = append(copy.URLs, address)
			}
		}
		if len(copy.URLs) > 0 {
			result = append(result, copy)
		}
	}
	return result
}

// writeICESnapshot 使用同目录临时文件和原子替换，失败时保留原有磁盘与内存配置。
func writeICESnapshot(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".ice-*.tmp")
	if err != nil {
		return errors.New("创建 ICE 配置快照失败")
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
		err = os.Rename(temporary, path)
	}
	if err != nil {
		return errors.New("保存 ICE 配置失败")
	}
	return nil
}
