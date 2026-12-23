package OneRemote

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsCurrentVersionKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	termServiceParametersKey = `SYSTEM\CurrentControlSet\Services\TermService\Parameters`
)

type ConcurrentRDPStatus struct {
	Enforced             bool   `json:"enforced"`
	Supported            bool   `json:"supported"`
	Provider             string `json:"provider"`
	Reason               string `json:"reason"`
	ProductName          string `json:"productName,omitempty"`
	EditionID            string `json:"editionId,omitempty"`
	InstallationType     string `json:"installationType,omitempty"`
	SingleSessionPerUser *bool  `json:"singleSessionPerUser"`
}

type concurrentRDPHostInfo struct {
	ProductName          string
	EditionID            string
	InstallationType     string
	ServiceDLL           string
	ListenerAvailable    bool
	SingleSessionPerUser *bool
}

func ensureConcurrentRDPSessions() error {
	status, err := detectConcurrentRDPStatus()
	if err != nil {
		return fmt.Errorf("%w: 无法可靠检查系统并发会话能力: %v", ErrRDPConcurrentSessionsUnavailable, err)
	}
	if !status.Supported {
		return fmt.Errorf("%w: %s", ErrRDPConcurrentSessionsUnavailable, status.Reason)
	}
	return nil
}

func currentConcurrentRDPStatus() ConcurrentRDPStatus {
	status, err := detectConcurrentRDPStatus()
	if err != nil {
		status.Supported = false
		status.Provider = "unknown"
		status.Reason = fmt.Sprintf("无法可靠检查系统并发会话能力: %v", err)
	}
	return status
}

func detectConcurrentRDPStatus() (ConcurrentRDPStatus, error) {
	policy := readSingleSessionPerUserPolicy()
	info, err := readConcurrentRDPHostInfo()
	if err != nil {
		return ConcurrentRDPStatus{SingleSessionPerUser: policy}, err
	}
	info.SingleSessionPerUser = policy
	status := evaluateConcurrentRDPHost(info)
	return status, nil
}

// readSingleSessionPerUserPolicy 只读查询系统和策略位置的会话限制值。
func readSingleSessionPerUserPolicy() *bool {
	paths := []string{
		// 组策略覆盖系统配置；无法读取覆盖项时保守返回未知。
		`SOFTWARE\Policies\Microsoft\Windows NT\Terminal Services`,
		`SYSTEM\CurrentControlSet\Control\Terminal Server`,
	}
	for _, path := range paths {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				continue
			}
			return nil
		}
		value, _, err := key.GetIntegerValue("fSingleSessionPerUser")
		_ = key.Close()
		if err == nil {
			if value > 1 {
				return nil
			}
			result := value != 0
			return &result
		}
		if !errors.Is(err, registry.ErrNotExist) {
			return nil
		}
	}
	return nil
}

func readConcurrentRDPHostInfo() (concurrentRDPHostInfo, error) {
	versionKey, err := registry.OpenKey(registry.LOCAL_MACHINE, windowsCurrentVersionKey, registry.QUERY_VALUE)
	if err != nil {
		return concurrentRDPHostInfo{}, fmt.Errorf("打开 Windows 版本注册表失败: %w", err)
	}
	defer versionKey.Close()

	productName, _, err := versionKey.GetStringValue("ProductName")
	if err != nil {
		return concurrentRDPHostInfo{}, fmt.Errorf("读取 ProductName 失败: %w", err)
	}
	editionID, _, _ := versionKey.GetStringValue("EditionID")
	installationType, _, err := versionKey.GetStringValue("InstallationType")
	if err != nil {
		return concurrentRDPHostInfo{}, fmt.Errorf("读取 InstallationType 失败: %w", err)
	}

	serviceKey, err := registry.OpenKey(registry.LOCAL_MACHINE, termServiceParametersKey, registry.QUERY_VALUE)
	if err != nil {
		return concurrentRDPHostInfo{}, fmt.Errorf("打开 TermService 注册表失败: %w", err)
	}
	defer serviceKey.Close()
	serviceDLL, _, err := serviceKey.GetStringValue("ServiceDll")
	if err != nil {
		return concurrentRDPHostInfo{}, fmt.Errorf("读取 TermService ServiceDll 失败: %w", err)
	}

	return concurrentRDPHostInfo{
		ProductName:       strings.TrimSpace(productName),
		EditionID:         strings.TrimSpace(editionID),
		InstallationType:  strings.TrimSpace(installationType),
		ServiceDLL:        strings.TrimSpace(serviceDLL),
		ListenerAvailable: localRDPListenerAvailable(configuredLocalPort()),
	}, nil
}

func evaluateConcurrentRDPHost(info concurrentRDPHostInfo) ConcurrentRDPStatus {
	status := ConcurrentRDPStatus{
		ProductName:          info.ProductName,
		EditionID:            info.EditionID,
		InstallationType:     info.InstallationType,
		SingleSessionPerUser: info.SingleSessionPerUser,
	}
	installationType := strings.ToLower(strings.TrimSpace(info.InstallationType))
	productName := strings.ToLower(strings.TrimSpace(info.ProductName))
	editionID := strings.ToLower(strings.TrimSpace(info.EditionID))

	if installationType != "client" && installationType != "" {
		status.Supported = true
		status.Provider = "windows-server"
		status.Reason = "Windows Server/RDS 支持后台并发 RDP 会话"
		return status
	}
	if editionID == "serverrdsh" || strings.Contains(productName, "multi-session") || strings.Contains(productName, "virtual desktops") {
		status.Supported = true
		status.Provider = "enterprise-multi-session"
		status.Reason = "Windows Enterprise Multi-Session 支持后台并发 RDP 会话"
		return status
	}

	serviceDLL := strings.TrimSpace(info.ServiceDLL)
	if serviceDLL != "" && !strings.EqualFold(filepath.Base(serviceDLL), "termsrv.dll") {
		if info.ListenerAvailable {
			status.Supported = true
			status.Provider = "external-termservice"
			status.Reason = "检测到已运行并监听的外部多会话 TermService"
			return status
		}
		status.Provider = "external-termservice"
		status.Reason = "检测到外部 TermService，但本机 RDP 端口未监听，无法确认其多会话能力"
		return status
	}

	status.Provider = "native-client"
	product := strings.TrimSpace(info.ProductName)
	if product == "" {
		product = "当前 Windows Client"
	}
	status.Reason = fmt.Sprintf("%s 原生 RDP 不支持后台并发会话，已阻止启动以保护主用户", product)
	return status
}
