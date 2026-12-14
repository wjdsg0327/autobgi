package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	buildEnvOnce sync.Once
	buildEnvMap  map[string]string
)

// ResolveBuildEnv 按“编译期注入值 -> 系统环境变量 -> 本地 .build.env”顺序解析配置。
func ResolveBuildEnv(injected, envName string) string {
	if v := strings.TrimSpace(injected); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
		return v
	}
	buildEnvOnce.Do(loadBuildEnvFile)
	if buildEnvMap == nil {
		return ""
	}
	return buildEnvMap[strings.ToUpper(strings.TrimSpace(envName))]
}

func loadBuildEnvFile() {
	path := findBuildEnvPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	parsed := make(map[string]string)
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		if key == "" {
			continue
		}
		parsed[key] = strings.TrimSpace(val)
	}
	buildEnvMap = parsed
}

func findBuildEnvPath() string {
	const fileName = ".build.env"
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 3; i++ {
			candidate := filepath.Join(dir, fileName)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), fileName)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
