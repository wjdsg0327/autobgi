package GachaLog

import (
	"auto-bgi/bgipath"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"auto-bgi/config"
)

var locateRunningGameExecutable = findRunningGameExecutable

// ResolveInstallPath reads the current BetterGI file for every sync. It only
// decodes the Genshin install path and never touches or logs unrelated secrets.
func ResolveInstallPath() (string, error) {
	candidates := make([]string, 0, 3)
	if path, err := readBetterGIInstallPath(config.Cfg.BetterGIAddress); err == nil && path != "" {
		candidates = append(candidates, path)
	}
	if runtimePath := strings.TrimSpace(config.BgiCfg.GenShinStartConfigInstallPath); runtimePath != "" {
		candidates = append(candidates, runtimePath)
	}

	hadConfiguredPath := len(candidates) > 0
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		key := strings.ToLower(strings.Trim(strings.TrimSpace(candidate), `"`))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if installDir, err := normalizeInstallDir(candidate); err == nil {
			return installDir, nil
		}
	}

	if executable, err := locateRunningGameExecutable(); err == nil && executable != "" {
		if installDir, normalizeErr := normalizeInstallDir(executable); normalizeErr == nil {
			return installDir, nil
		}
	}
	if hadConfiguredPath {
		return "", ErrInstallPathInvalid
	}
	return "", ErrInstallPathMissing
}

func readBetterGIInstallPath(betterGIAddress string) (string, error) {
	betterGIAddress = strings.Trim(strings.TrimSpace(betterGIAddress), `"`)
	if betterGIAddress == "" {
		return "", ErrInstallPathMissing
	}
	path, pathErr := bgipath.ResolveBetterGIUserSubpath(betterGIAddress, "Config.json")
	if pathErr != nil {
		return "", pathErr
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrInstallPathMissing
		}
		return "", err
	}
	var payload struct {
		GenshinStartConfig struct {
			InstallPath string `json:"installPath"`
		} `json:"genshinStartConfig"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", err
	}
	return strings.TrimSpace(payload.GenshinStartConfig.InstallPath), nil
}
