package Mihoyo

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"gopkg.in/yaml.v3"
)

const mysSignConfigPath = "MihoyoBBSTools/config/config.yaml"

var mysCheckinOptions = []int{1, 2, 3, 4, 5, 6, 8}

var (
	errMysCookieAccountConflict = errors.New("扫码 CK 与现有 SK 账号不一致，请使用同一账号的 CK/SK 手动填充")
	errMysCookieMidConflict     = errors.New("扫码 CK 与现有 SK 的 MID 不一致，请使用同一账号的 CK/SK 手动填充")
)

type fillMysLoginConfigRequest struct {
	LoginResult string `json:"login_result"`
}

type fillMysCheckinConfigRequest struct {
	CheckinList []int `json:"checkin_list"`
}

func FillMysLoginConfig(c *gin.Context) {
	var req fillMysLoginConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "参数格式错误",
		})
		return
	}

	cookie, stoken, err := parseMysLoginResult(req.LoginResult)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}
	deviceID, deviceFP := extractMysLoginDevice(req.LoginResult)

	if err := updateMysLoginConfigWithDevice(mysSignConfigPath, cookie, stoken, deviceID, deviceFP); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	path, err := betterGIUserConfigPath()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err := updateBetterGIMysCookieConfig(path, cookie); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "CK/SK 已写入，BetterGI CK 写入失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "已写入 CK/SK 和 BetterGI CK",
	})
}

func FillMysCookieConfig(c *gin.Context) {
	var req fillMysLoginConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "参数格式错误",
		})
		return
	}

	cookie, err := parseMysLoginCookie(req.LoginResult)
	if err == nil {
		err = validateMysAccountCookie(cookie)
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	if err := updateMysCookieConfig(mysSignConfigPath, cookie); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errMysCookieAccountConflict) || errors.Is(err, errMysCookieMidConflict) {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	path, err := betterGIUserConfigPath()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err := updateBetterGIMysCookieConfig(path, cookie); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "签到 CK 已写入，BetterGI CK 写入失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "已写入扫码 CK，现有 SK 保持不变",
	})
}

func FillMysCheckinConfig(c *gin.Context) {
	var req fillMysCheckinConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "参数格式错误",
		})
		return
	}

	checkinList, err := normalizeMysCheckinList(req.CheckinList)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	if err := updateMysCheckinConfig(mysSignConfigPath, checkinList); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "已写入需要签到的游戏",
	})
}

func FillBetterGICookieConfig(c *gin.Context) {
	var req fillMysLoginConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "参数格式错误",
		})
		return
	}

	cookie, err := parseMysLoginCookie(req.LoginResult)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	path, err := betterGIUserConfigPath()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	if err := updateBetterGIMysCookieConfig(path, cookie); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "已写入 BetterGI CK",
	})
}

func parseMysLoginCookie(loginResult string) (string, error) {
	lines := nonEmptyLoginResultLines(loginResult)
	if len(lines) == 0 {
		return "", errors.New("登录结果中缺少 cookie")
	}
	return enrichMysLoginCookie(lines), nil
}

func parseMysLoginResult(loginResult string) (string, string, error) {
	lines := nonEmptyLoginResultLines(loginResult)
	if len(lines) == 0 {
		return "", "", errors.New("登录结果中缺少 cookie")
	}

	var stoken string
	var stokenLine string
	for _, line := range lines[1:] {
		if value := extractCookieField(line, "stoken"); value != "" {
			stoken = value
			stokenLine = line
			break
		}
		if !strings.Contains(line, ";") {
			stoken = line
			stokenLine = line
			break
		}
	}
	if stoken == "" {
		stoken = extractCookieField(lines[0], "stoken")
		stokenLine = lines[0]
	}

	cookieUID := extractMysCookieUID(lines[0])
	stokenUID := extractMysCookieUID(stokenLine)
	if cookieUID != "" && stokenUID != "" && cookieUID != stokenUID {
		return "", "", errors.New("CK 与 SK 的账号 ID 不一致")
	}
	cookieMid := extractMysCookieMid(lines[0])
	stokenMid := extractMysCookieMid(stokenLine)
	if cookieMid != "" && stokenMid != "" && cookieMid != stokenMid {
		return "", "", errors.New("CK 与 SK 的 MID 不一致")
	}

	cookie := enrichMysLoginCookie(lines)
	if cookie == "" {
		return "", "", errors.New("登录结果中缺少 cookie")
	}
	if err := validateMysAccountCookie(cookie); err != nil {
		return "", "", err
	}
	if stoken == "" {
		return "", "", errors.New("登录结果中缺少 stoken")
	}
	if strings.HasPrefix(stoken, "v2_") && firstNotEmpty(cookieMid, stokenMid) == "" {
		return "", "", errors.New("V2 Stoken 缺少 MID")
	}
	return cookie, stoken, nil
}

func extractMysLoginDevice(loginResult string) (string, string) {
	lines := nonEmptyLoginResultLines(loginResult)
	for _, line := range lines[1:] {
		deviceID := extractCookieField(line, "device_id")
		deviceFP := extractCookieField(line, "device_fp")
		if deviceID != "" || deviceFP != "" {
			return deviceID, deviceFP
		}
	}
	return "", ""
}

func nonEmptyLoginResultLines(loginResult string) []string {
	normalized := strings.ReplaceAll(loginResult, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	lines := strings.Split(normalized, "\n")
	nonEmpty := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			nonEmpty = append(nonEmpty, line)
		}
	}
	return nonEmpty
}

func extractCookieField(cookie string, key string) string {
	for _, part := range strings.Split(cookie, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(name), key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func enrichMysLoginCookie(lines []string) string {
	cookie := lines[0]
	if extractMysCookieMid(cookie) != "" {
		return cookie
	}

	for _, line := range lines[1:] {
		if mid := extractCookieField(line, "mid"); mid != "" {
			cookie = strings.TrimRight(cookie, " ;")
			return cookie + ";mid=" + mid
		}
	}
	return cookie
}

func extractMysCookieUID(cookie string) string {
	return firstNotEmpty(
		extractCookieField(cookie, "account_id"),
		extractCookieField(cookie, "ltuid"),
		extractCookieField(cookie, "login_uid"),
		extractCookieField(cookie, "ltuid_v2"),
		extractCookieField(cookie, "account_id_v2"),
		extractCookieField(cookie, "stuid"),
	)
}

func extractMysCookieMid(cookie string) string {
	return firstNotEmpty(
		extractCookieField(cookie, "mid"),
		extractCookieField(cookie, "account_mid_v2"),
		extractCookieField(cookie, "ltmid_v2"),
	)
}

func validateMysAccountCookie(cookie string) error {
	if extractMysCookieUID(cookie) == "" {
		return errors.New("CK 缺少账号 ID")
	}
	if firstNotEmpty(
		extractCookieField(cookie, "cookie_token"),
		extractCookieField(cookie, "cookie_token_v2"),
	) == "" {
		return errors.New("CK 缺少 cookie_token")
	}
	return nil
}

func normalizeMysCheckinList(checkinList []int) ([]int, error) {
	if len(checkinList) == 0 {
		return nil, errors.New("请至少选择一个需要签到的游戏")
	}

	allowed := make(map[int]bool, len(mysCheckinOptions))
	for _, id := range mysCheckinOptions {
		allowed[id] = true
	}

	selected := make(map[int]bool, len(checkinList))
	for _, id := range checkinList {
		if !allowed[id] {
			return nil, fmt.Errorf("不支持的需要签到的游戏: %d", id)
		}
		selected[id] = true
	}

	normalized := make([]int, 0, len(selected))
	for _, id := range mysCheckinOptions {
		if selected[id] {
			normalized = append(normalized, id)
		}
	}
	if len(normalized) == 0 {
		return nil, errors.New("请至少选择一个需要签到的游戏")
	}
	return normalized, nil
}

func updateMysLoginConfig(path string, cookie string, stoken string) error {
	return updateMysLoginConfigWithDevice(path, cookie, stoken, "", "")
}

func updateMysLoginConfigWithDevice(path string, cookie string, stoken string, deviceID string, deviceFP string) error {
	if err := validateMysAccountCookie(cookie); err != nil {
		return err
	}
	if strings.HasPrefix(stoken, "v2_") && extractMysCookieMid(cookie) == "" {
		return errors.New("V2 Stoken 缺少 MID")
	}

	root, mapping, err := readMysSignConfig(path)
	if err != nil {
		return err
	}

	account := findYamlMappingValue(mapping, "account")
	if account == nil || account.Kind != yaml.MappingNode {
		return errors.New("签到配置缺少 account 节点")
	}

	stuid := extractMysCookieUID(cookie)
	mid := extractMysCookieMid(cookie)

	setYamlStringValue(account, "cookie", cookie)
	setYamlStringValue(account, "stoken", stoken)
	setYamlStringValue(account, "stuid", stuid)
	setYamlStringValue(account, "mid", mid)
	if deviceID != "" || deviceFP != "" {
		device := findYamlMappingValue(mapping, "device")
		if device == nil || device.Kind != yaml.MappingNode {
			return errors.New("签到配置缺少 device 节点")
		}
		setYamlStringValue(device, "name", passportDeviceName)
		setYamlStringValue(device, "model", passportDeviceModel)
		if deviceID != "" {
			setYamlStringValue(device, "id", deviceID)
		}
		if deviceFP != "" {
			setYamlStringValue(device, "fp", deviceFP)
		}
	}

	return writeMysSignConfig(path, root)
}

func updateMysCookieConfig(path string, cookie string) error {
	if err := validateMysAccountCookie(cookie); err != nil {
		return err
	}

	root, mapping, err := readMysSignConfig(path)
	if err != nil {
		return err
	}

	account := findYamlMappingValue(mapping, "account")
	if account == nil || account.Kind != yaml.MappingNode {
		return errors.New("签到配置缺少 account 节点")
	}

	incomingUID := extractMysCookieUID(cookie)
	incomingMid := extractMysCookieMid(cookie)
	existingSToken := yamlMappingString(account, "stoken")
	existingUID := yamlMappingString(account, "stuid")
	existingMid := yamlMappingString(account, "mid")
	if isUsableMysSToken(existingSToken) {
		if existingUID != "" && existingUID != incomingUID {
			return errMysCookieAccountConflict
		}
		if existingMid != "" && incomingMid != "" && existingMid != incomingMid {
			return errMysCookieMidConflict
		}
	}

	setYamlStringValue(account, "cookie", cookie)
	setYamlStringValue(account, "stuid", incomingUID)
	if incomingMid != "" {
		setYamlStringValue(account, "mid", incomingMid)
	}

	return writeMysSignConfig(path, root)
}

func isUsableMysSToken(stoken string) bool {
	stoken = strings.TrimSpace(stoken)
	return stoken != "" && stoken != "StokenError"
}

func updateMysCheckinConfig(path string, checkinList []int) error {
	root, mapping, err := readMysSignConfig(path)
	if err != nil {
		return err
	}

	mihoyobbs := findYamlMappingValue(mapping, "mihoyobbs")
	if mihoyobbs == nil || mihoyobbs.Kind != yaml.MappingNode {
		return errors.New("签到配置缺少 mihoyobbs 节点")
	}
	setYamlIntSequenceValue(mihoyobbs, "checkin_list", checkinList)

	return writeMysSignConfig(path, root)
}

func betterGIUserConfigPath() (string, error) {
	return bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "Config.json")
}

func updateBetterGIMysCookieConfig(path string, cookie string) error {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return errors.New("登录结果中缺少 cookie")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 BetterGI 配置失败: %w", err)
	}
	hasUTF8BOM := bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if hasUTF8BOM {
		raw = raw[3:]
	}
	if !json.Valid(raw) {
		return errors.New("解析 BetterGI 配置失败: 不是有效 JSON")
	}
	if !gjson.GetBytes(raw, "otherConfig").IsObject() {
		return errors.New("BetterGI 配置缺少 otherConfig 节点")
	}
	if !gjson.GetBytes(raw, "otherConfig.miyousheConfig").IsObject() {
		return errors.New("BetterGI 配置缺少 otherConfig.miyousheConfig 节点")
	}

	output, err := sjson.SetBytes(raw, "otherConfig.miyousheConfig.cookie", cookie)
	if err != nil {
		return fmt.Errorf("更新 BetterGI 配置失败: %w", err)
	}
	if hasUTF8BOM {
		output = append([]byte{0xEF, 0xBB, 0xBF}, output...)
	}

	mode := os.FileMode(0644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(path, output, mode); err != nil {
		return fmt.Errorf("写入 BetterGI 配置失败: %w", err)
	}

	config.BgiCfg.MiYouSheConfigCookie = normalizeBetterGICookie(cookie)
	return nil
}

func normalizeBetterGICookie(cookie string) string {
	cookie = strings.ReplaceAll(cookie, " ", "")
	cookie = strings.ReplaceAll(cookie, "\r\n", ";")
	cookie = strings.ReplaceAll(cookie, "\n", ";")
	cookie = strings.ReplaceAll(cookie, "\r", ";")
	for strings.Contains(cookie, ";;") {
		cookie = strings.ReplaceAll(cookie, ";;", ";")
	}
	return cookie
}

func readMysSignConfig(path string) (*yaml.Node, *yaml.Node, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("读取签到配置失败: %w", err)
	}

	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, nil, fmt.Errorf("解析签到配置失败: %w", err)
	}

	mapping, err := yamlRootMapping(&root)
	if err != nil {
		return nil, nil, fmt.Errorf("签到配置格式错误: %w", err)
	}
	return &root, mapping, nil
}

func writeMysSignConfig(path string, root *yaml.Node) error {
	output, err := yaml.Marshal(root)
	if err != nil {
		return fmt.Errorf("序列化签到配置失败: %w", err)
	}

	mode := os.FileMode(0644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(path, output, mode); err != nil {
		return fmt.Errorf("写入签到配置失败: %w", err)
	}
	return nil
}

func yamlRootMapping(root *yaml.Node) (*yaml.Node, error) {
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 {
			return nil, errors.New("配置为空")
		}
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("根节点不是对象")
	}
	return root, nil
}

func findYamlMappingValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func yamlMappingString(mapping *yaml.Node, key string) string {
	if value := findYamlMappingValue(mapping, key); value != nil {
		return strings.TrimSpace(value.Value)
	}
	return ""
}

func setYamlStringValue(mapping *yaml.Node, key string, value string) {
	if target := findYamlMappingValue(mapping, key); target != nil {
		target.Kind = yaml.ScalarNode
		target.Tag = "!!str"
		target.Value = value
		return
	}

	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}

func setYamlIntSequenceValue(mapping *yaml.Node, key string, values []int) {
	sequence := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, value := range values {
		sequence.Content = append(sequence.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!int",
			Value: fmt.Sprintf("%d", value),
		})
	}

	if target := findYamlMappingValue(mapping, key); target != nil {
		*target = *sequence
		return
	}

	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		sequence,
	)
}
