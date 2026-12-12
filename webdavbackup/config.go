package webdavbackup

import (
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

const remoteArchiveName = "User.zip"

// Config 只包含 WebDAV 客户端所需字段，与应用持久化配置分离以避免包循环依赖。
type Config struct {
	URL        string `json:"URL"`
	Username   string `json:"Username"`
	Password   string `json:"Password"`
	RemotePath string `json:"RemotePath"`
}

// ValidateConfig 校验连接凭据，并确保 RemotePath 不会越出 URL 指定的 WebDAV 根目录。
func ValidateConfig(config Config) error {
	rawURL := strings.TrimSpace(config.URL)
	if rawURL == "" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL is required"))
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		// url.Parse 的错误可能包含原始输入，因此即使畸形 URL 带有用户信息也不能向接口回显。
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("invalid URL"))
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme != "http" && scheme != "https" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL scheme must be http or https"))
	}
	if parsed.Host == "" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL host is required"))
	}
	if parsed.Hostname() == "" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL hostname is required"))
	}
	if port := parsed.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL port must be numeric"))
		}
	}
	if parsed.User != nil {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("credentials must not be embedded in URL"))
	}
	if parsed.Fragment != "" || parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(rawURL, "#") {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("URL must not contain a query or fragment"))
	}
	if strings.TrimSpace(config.Username) == "" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("username is required"))
	}
	if strings.TrimSpace(config.Password) == "" {
		return newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("password is required"))
	}
	if _, err := NormalizeRemotePath(config.RemotePath); err != nil {
		return err
	}
	return nil
}

// NormalizeRemotePath 返回使用正斜杠分隔的 WebDAV 相对目录，空值表示根目录。
func NormalizeRemotePath(remotePath string) (string, error) {
	remotePath = strings.TrimSpace(remotePath)
	if remotePath == "" {
		return "", nil
	}
	// 单个或连续正斜杠也视为 WebDAV 根目录；其他带前导斜杠的路径会在下方被拒绝。
	if strings.Trim(remotePath, "/") == "" {
		return "", nil
	}
	if strings.Contains(remotePath, "\\") {
		return "", newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("remote path must use forward slashes"))
	}
	if strings.ContainsAny(remotePath, "\x00\r\n") {
		return "", newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("remote path contains control characters"))
	}
	trimmed := strings.Trim(remotePath, "/")
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(remotePath, "/") {
		return "", newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("remote path must be relative"))
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("remote path contains an invalid segment"))
		}
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", newError(KindInvalidConfig, "validate WebDAV config", fmt.Errorf("remote path escapes the WebDAV root"))
	}
	return cleaned, nil
}

// RemoteFilePath 根据有效配置生成固定的远端 User.zip 路径。
func RemoteFilePath(config Config) (string, error) {
	if err := ValidateConfig(config); err != nil {
		return "", err
	}
	remoteDir, err := NormalizeRemotePath(config.RemotePath)
	if err != nil {
		return "", err
	}
	if remoteDir == "" {
		return "/" + remoteArchiveName, nil
	}
	return "/" + path.Join(remoteDir, remoteArchiveName), nil
}

func normalizedConfig(config Config) Config {
	config.URL = strings.TrimSpace(config.URL)
	config.RemotePath, _ = NormalizeRemotePath(config.RemotePath)
	return config
}
