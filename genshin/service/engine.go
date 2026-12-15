package genshinservice

import (
	"context"
	"net/http"

	"auto-bgi/genshin/update"
)

// GoEngine performs read-only installation validation and version checks.
type GoEngine struct{ HTTPClient *http.Client }

func (e GoEngine) options(req Request) genshinupdate.Options {
	return genshinupdate.Options{GameDir: req.GameDir, GameExe: req.GameExe, Region: genshinupdate.Region(req.Region), HTTPClient: e.HTTPClient}
}

func (e GoEngine) RecoveryRequired(req Request) bool {
	return genshinupdate.RecoveryRequired(e.options(req))
}

func (e GoEngine) Validate(req Request) (Request, error) {
	installation, err := genshinupdate.Detect(e.options(req))
	if err != nil {
		return req, err
	}
	req.GameDir = installation.GameDir
	req.GameExe = installation.GameExe
	req.Region = string(installation.Region)
	req.currentVersion = installation.CurrentVersion
	return req, nil
}

func (e GoEngine) Check(ctx context.Context, req Request) (CheckResponse, error) {
	result, err := genshinupdate.Check(ctx, e.options(req))
	if err != nil {
		return CheckResponse{RecoveryRequired: genshinupdate.RecoveryRequired(e.options(req))}, err
	}
	message := "当前客户端已是最新版本"
	if result.UpdateAvailable {
		message = "发现可用更新，确认后开始下载、安装与校验"
	}
	if result.RecoveryRequired {
		message = "上次更新提交未完成，需要重新运行更新恢复，恢复前禁止启动游戏"
	}
	return CheckResponse{InstallPath: result.GameDir, CurrentVersion: result.CurrentVersion,
		TargetVersion: result.LatestVersion, Region: string(result.Region), AudioLanguages: result.VoiceLanguages,
		EngineReady: true, CanUpdate: result.UpdateAvailable, DownloadBytes: result.DownloadBytes,
		// 预下载分支查询失败时仍返回正式更新信息。
		PreDownloadAvailable: result.PreDownloadAvailable, PreDownloadCompleted: result.PreDownloadCompleted,
		PreDownloadVersion: result.PreDownloadVersion,
		PreDownloadBytes:   result.PreDownloadBytes, PreDownloadRequiredBytes: result.PreDownloadRequiredBytes,
		PreDownloadError: result.PreDownloadError,
		RequiredBytes:    result.RequiredBytes, RecoveryRequired: result.RecoveryRequired, Message: message}, nil
}
