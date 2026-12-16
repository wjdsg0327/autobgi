package MysSignIn

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/genshin/mysaccount"
	"gopkg.in/yaml.v3"
)

const (
	legacySourceLoginResult = "loginResult"
	legacySourceSignConfig  = "signConfig"
	legacySourceBetterGI    = "bettergi"
)

// PreviewLegacyImport 返回三个固定来源的脱敏状态，不读取凭据到浏览器。
func (m *Manager) PreviewLegacyImport() ([]LegacyImportPreview, error) {
	sources := []LegacyImportPreview{
		{Source: legacySourceLoginResult, Label: "根目录登录结果"},
		{Source: legacySourceSignConfig, Label: "旧签到配置"},
		{Source: legacySourceBetterGI, Label: "BetterGI CK"},
	}
	for index := range sources {
		loginResult, err := m.readLegacySource(sources[index].Source)
		if err != nil {
			sources[index].Message = err.Error()
			continue
		}
		credentials, err := parseAccountCredentials(mysaccount.PlatformCN, loginResult)
		if err != nil {
			sources[index].Message = err.Error()
			continue
		}
		sources[index].Available = true
		sources[index].UIDMasked = maskIdentity(credentials.UID)
		sources[index].CredentialStatus = credentialStatus(credentials.Cookie, credentials.SToken)
		sources[index].AlreadyExists = m.accountUIDExists(credentials.UID)
	}
	return sources, nil
}

// ImportLegacySources 将用户选中的固定来源转换为账户，重复 UID 只报告已有账户。
func (m *Manager) ImportLegacySources(sources []string) ([]Account, []string, error) {
	allowed := map[string]bool{
		legacySourceLoginResult: true,
		legacySourceSignConfig:  true,
		legacySourceBetterGI:    true,
	}
	imported := make([]Account, 0, len(sources))
	skipped := make([]string, 0)
	seen := make(map[string]bool)
	for _, source := range sources {
		if !allowed[source] {
			return nil, nil, fmt.Errorf("不支持的导入来源: %s", source)
		}
		if seen[source] {
			continue
		}
		seen[source] = true
		loginResult, err := m.readLegacySource(source)
		if err != nil {
			skipped = append(skipped, source+"："+err.Error())
			continue
		}
		credentials, err := parseAccountCredentials(mysaccount.PlatformCN, loginResult)
		if err != nil {
			skipped = append(skipped, source+"："+err.Error())
			continue
		}
		if m.accountUIDExists(credentials.UID) {
			skipped = append(skipped, source+"：该 UID 已存在")
			continue
		}
		account, err := m.CreateAccount(CreateAccountRequest{
			Name:        "导入账号 " + maskIdentity(credentials.UID),
			LoginResult: loginResult,
		})
		if err != nil {
			skipped = append(skipped, source+"："+err.Error())
			continue
		}
		imported = append(imported, account)
	}
	return imported, skipped, nil
}

// accountUIDExists 对旧国服来源只检查同平台的 UID，国际服可使用相同账号编号。
func (m *Manager) accountUIDExists(uid string) bool {
	records, err := m.listRecords()
	if err != nil {
		return false
	}
	for _, record := range records {
		if record.Platform == mysaccount.PlatformCN && strings.TrimSpace(record.UID) == strings.TrimSpace(uid) {
			return true
		}
	}
	return false
}

// readLegacySource 把固定来源读取成兼容的 CK/SK 文本，原文件始终保持不变。
func (m *Manager) readLegacySource(source string) (string, error) {
	switch source {
	case legacySourceLoginResult:
		raw, err := os.ReadFile("mihoyo_login_result.txt")
		if err != nil {
			return "", errors.New("根目录没有登录结果文件")
		}
		return strings.TrimSpace(string(raw)), nil
	case legacySourceSignConfig:
		toolDir := filepath.Dir(filepath.Dir(m.accountsDir))
		path := filepath.Join(toolDir, "config", "config.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", errors.New("旧签到配置不存在")
		}
		return loginResultFromSignConfig(raw)
	case legacySourceBetterGI:
		return loginResultFromBetterGI()
	default:
		return "", errors.New("未知导入来源")
	}
}

// loginResultFromSignConfig 从旧 YAML 提取 CK/SK，保留旧配置文件不变。
func loginResultFromSignConfig(raw []byte) (string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return "", errors.New("旧签到配置解析失败")
	}
	mapping := root.Content
	if len(mapping) == 0 {
		return "", errors.New("旧签到配置为空")
	}
	account := yamlNodeMapValue(mapping[0], "account")
	if account == nil {
		return "", errors.New("旧签到配置缺少 account")
	}
	cookie := yamlNodeString(yamlNodeMapValue(account, "cookie"))
	stoken := yamlNodeString(yamlNodeMapValue(account, "stoken"))
	if cookie == "" {
		return "", errors.New("旧签到配置缺少 CK")
	}
	if stoken == "" || stoken == "StokenError" {
		return cookie, nil
	}
	return cookie + "\n" + stoken, nil
}

// loginResultFromBetterGI 从 BetterGI 的固定配置节点提取 CK，支持仅 CK 账户导入。
func loginResultFromBetterGI() (string, error) {
	path, pathErr := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "Config.json")
	if pathErr != nil {
		return "", pathErr
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("BetterGI 配置不存在")
	}
	var document struct {
		OtherConfig struct {
			MiyousheConfig struct {
				Cookie string `json:"cookie"`
			} `json:"miyousheConfig"`
		} `json:"otherConfig"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return "", errors.New("BetterGI 配置解析失败")
	}
	if strings.TrimSpace(document.OtherConfig.MiyousheConfig.Cookie) == "" {
		return "", errors.New("BetterGI 配置缺少 CK")
	}
	return document.OtherConfig.MiyousheConfig.Cookie, nil
}

// yamlNodeMapValue 读取 YAML 映射节点中的子节点。
func yamlNodeMapValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}
	return nil
}

// yamlNodeString 将 YAML 标量安全转换成去空白字符串。
func yamlNodeString(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	return strings.TrimSpace(node.Value)
}
