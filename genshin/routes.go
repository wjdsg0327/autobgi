// Package genshin assembles Genshin-specific backend routes and host adapters.
package genshin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/genshin/internal/userpath"
	"auto-bgi/genshin/maintenance"
	"auto-bgi/genshin/service"
	"auto-bgi/genshin/update"
	"github.com/gin-gonic/gin"
)

// Settings contains only the host configuration needed to locate the game.
type Settings struct {
	BetterGIAddress string
	InstallPath     string
}

// Options keeps this module independent of the host's config and embedded payload.
type Options struct {
	ReadSettings func() Settings
	EnsureHelper func(executable string) (string, error)
	// Logf 由宿主注入日志函数，避免本模块依赖宿主日志包。
	Logf func(format string, args ...any)
}

// NewRuntime 在网页路由注册前创建共享更新服务，并接入持久化恢复保护。
func NewRuntime(options Options) *Runtime {
	defaults := func() genshinservice.Request {
		var settings Settings
		if options.ReadSettings != nil {
			settings = options.ReadSettings()
		}
		return installationDefaults(settings)
	}
	runtime := &Runtime{
		service: genshinservice.New(
			genshinservice.HelperEngine{EnsureHelper: options.EnsureHelper, Logf: options.Logf},
			genshinservice.WindowsProcesses{},
		),
		defaults: defaults,
		logf:     options.Logf,
	}
	maintenance.TrackRecovery("configured-genshin", func() bool {
		req := defaults()
		return genshinupdate.RecoveryRequired(genshinupdate.Options{GameDir: req.GameDir, GameExe: req.GameExe})
	})
	return runtime
}

// RegisterRoutes 在鉴权路由组上复用已初始化的更新服务。
func (r *Runtime) RegisterRoutes(api *gin.RouterGroup) {
	genshinservice.RegisterRoutes(api, r.service, r.defaults, func(ctx context.Context, req genshinservice.Request) (any, error) {
		return (genshinservice.GoEngine{}).Check(ctx, req)
	})
}

// installationDefaults reads only the install path, without loading account data.
func installationDefaults(settings Settings) genshinservice.Request {
	path := settings.InstallPath
	if configPath, err := userpath.Path(settings.BetterGIAddress, "Config.json"); err == nil {
		data, err := os.ReadFile(configPath)
		if err == nil {
			var saved struct {
				GenshinStartConfig struct {
					InstallPath string `json:"installPath"`
				} `json:"genshinStartConfig"`
			}
			if json.Unmarshal(data, &saved) == nil && strings.TrimSpace(saved.GenshinStartConfig.InstallPath) != "" {
				path = saved.GenshinStartConfig.InstallPath
			}
		}
	}
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return genshinservice.Request{GameExe: path}
	}
	return genshinservice.Request{GameDir: path}
}
