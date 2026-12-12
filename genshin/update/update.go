// Package genshinupdate implements the HoYoPlay Sophon chunk updater in pure Go.
// It never launches or stops game processes; the caller owns that coordination.
package genshinupdate

import (
	"context"
	"net/http"
)

type Region string

const (
	RegionCN       Region = "cn"
	RegionGlobal   Region = "global"
	RegionBilibili Region = "bilibili"
)

// Options accepts either GameDir or GameExe. CacheDir defaults to
// GameDir/.abgi-update. VoiceLanguages nil preserves installed voice packs.
type Options struct {
	GameDir        string   `json:"gameDir"`
	GameExe        string   `json:"gameExe,omitempty"`
	Region         Region   `json:"region,omitempty"`
	CacheDir       string   `json:"cacheDir,omitempty"`
	VoiceLanguages []string `json:"voiceLanguages,omitempty"`
	Workers        int      `json:"workers,omitempty"`
	// HTTPClient is injectable for offline tests. Nil uses bounded HTTP timeouts.
	HTTPClient *http.Client `json:"-"`
}

type Installation struct {
	RecoveryRequired bool     `json:"recoveryRequired"`
	GameDir          string   `json:"gameDir"`
	GameExe          string   `json:"gameExe"`
	Region           Region   `json:"region"`
	CurrentVersion   string   `json:"currentVersion"`
	VoiceLanguages   []string `json:"voiceLanguages"`
}

type CheckResult struct {
	Installation
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	// DownloadBytes is the upper bound before local chunk reuse is calculated.
	DownloadBytes int64 `json:"downloadBytes"`
	RequiredBytes int64 `json:"requiredBytes"`
}

type Progress struct {
	Stage           string `json:"stage"` // checking, planning, downloading, verifying, committing, completed
	Message         string `json:"message"`
	CurrentFile     string `json:"currentFile,omitempty"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	DownloadBytes   int64  `json:"downloadBytes"`
	CompletedFiles  int    `json:"completedFiles"`
	TotalFiles      int    `json:"totalFiles"`
}

type Result struct {
	CheckResult
	Status          string `json:"status"` // completed, cancelled, failed
	Error           string `json:"error,omitempty"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	ReusedBytes     int64  `json:"reusedBytes"`
	UpdatedFiles    int    `json:"updatedFiles"`
}

// Detect validates an existing installation without network access.
func Detect(opts Options) (Installation, error) { return detect(opts) }

// Check reads only official API metadata; it does not fetch game resources.
func Check(ctx context.Context, opts Options) (CheckResult, error) { return check(ctx, opts) }

// Run verifies local chunks, downloads missing chunks, stages and verifies complete
// files, then commits files and finally config.ini. Cancellation is honored before
// commit; once commit begins it finishes without cancellation. Errors during commit
// retain a persistent transaction and return RecoveryRequired. Progress is synchronous.
func Run(ctx context.Context, opts Options, progress func(Progress)) (Result, error) {
	return run(ctx, opts, progress)
}
