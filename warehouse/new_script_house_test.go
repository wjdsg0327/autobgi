package warehouse

import (
	"archive/zip"
	"auto-bgi/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseHTTPRepoSourceSupportsConfiguredRepos(t *testing.T) {
	tests := []struct {
		name        string
		repoURL     string
		wantKind    repoProviderKind
		wantOwner   string
		wantRepo    string
		wantRawFile string
	}{
		{
			name:        "github",
			repoURL:     "https://github.com/babalae/bettergi-scripts-list.git",
			wantKind:    repoProviderGitHub,
			wantOwner:   "babalae",
			wantRepo:    "bettergi-scripts-list",
			wantRawFile: "https://raw.githubusercontent.com/babalae/bettergi-scripts-list/main/repo/js/demo/main.js",
		},
		{
			name:        "gitcode",
			repoURL:     "https://gitcode.com/huiyadanli/bettergi-scripts-list.git",
			wantKind:    repoProviderGitCode,
			wantOwner:   "huiyadanli",
			wantRepo:    "bettergi-scripts-list",
			wantRawFile: "https://gitcode.com/api/v5/repos/huiyadanli/bettergi-scripts-list/contents/repo/js/demo/main.js?ref=main",
		},
		{
			name:        "cnb",
			repoURL:     "https://cnb.cool/bettergi/bettergi-scripts-list.git",
			wantKind:    repoProviderCNB,
			wantOwner:   "bettergi",
			wantRepo:    "bettergi-scripts-list",
			wantRawFile: "https://cnb.cool/bettergi/bettergi-scripts-list/-/git/raw/main/repo/js/demo/main.js",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, err := parseHTTPRepoSource(tt.repoURL)
			if err != nil {
				t.Fatalf("parseHTTPRepoSource returned error: %v", err)
			}
			if source.Kind != tt.wantKind {
				t.Fatalf("kind = %v, want %v", source.Kind, tt.wantKind)
			}
			if source.Owner != tt.wantOwner || source.Repo != tt.wantRepo {
				t.Fatalf("owner/repo = %s/%s, want %s/%s", source.Owner, source.Repo, tt.wantOwner, tt.wantRepo)
			}
			if got := source.rawFileURL("repo/js/demo/main.js"); got != tt.wantRawFile {
				t.Fatalf("rawFileURL = %q, want %q", got, tt.wantRawFile)
			}
		})
	}
}

func TestArchiveURLUsesConfiguredCNBRepoInsteadOfRepoJSONGitHubURL(t *testing.T) {
	source := httpRepoSource{
		Kind:    repoProviderCNB,
		Owner:   "bettergi",
		Repo:    "bettergi-scripts-list",
		Branch:  "main",
		RepoURL: "https://cnb.cool/bettergi/bettergi-scripts-list.git",
	}
	repoData := RepoData{
		URL: "https://github.com/babalae/bettergi-scripts-list/archive/refs/heads/main.zip",
	}

	got := source.archiveURL(repoData)
	want := "https://cnb.cool/bettergi/bettergi-scripts-list/-/git/archive/main.zip"
	if got != want {
		t.Fatalf("archiveURL = %q, want %q", got, want)
	}
}

func TestDownloadScriptDirectoryRecursively(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	mux.HandleFunc("/contents/repo/js/Demo", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, []remoteRepoEntry{
			{Type: "file", Path: "repo/js/Demo/manifest.json", DownloadURL: server.URL + "/raw/repo/js/Demo/manifest.json"},
			{Type: "dir", Path: "repo/js/Demo/assets"},
		})
	})
	mux.HandleFunc("/contents/repo/js/Demo/assets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, []remoteRepoEntry{
			{Type: "file", Path: "repo/js/Demo/assets/readme.txt", DownloadURL: server.URL + "/raw/repo/js/Demo/assets/readme.txt"},
		})
	})
	mux.HandleFunc("/raw/repo/js/Demo/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"Demo","version":"1.2.3"}`))
	})
	mux.HandleFunc("/raw/repo/js/Demo/assets/readme.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("asset"))
	})

	source := httpRepoSource{
		Kind:           repoProviderGitHub,
		Branch:         "main",
		ContentsAPIURL: server.URL + "/contents",
		Client:         server.Client(),
	}
	dst := t.TempDir()

	if err := source.downloadDirectory("repo/js/Demo", dst); err != nil {
		t.Fatalf("downloadDirectory returned error: %v", err)
	}

	manifest, err := os.ReadFile(filepath.Join(dst, "manifest.json"))
	if err != nil {
		t.Fatalf("manifest was not downloaded: %v", err)
	}
	if string(manifest) != `{"name":"Demo","version":"1.2.3"}` {
		t.Fatalf("manifest content = %q", string(manifest))
	}

	asset, err := os.ReadFile(filepath.Join(dst, "assets", "readme.txt"))
	if err != nil {
		t.Fatalf("nested asset was not downloaded: %v", err)
	}
	if string(asset) != "asset" {
		t.Fatalf("asset content = %q", string(asset))
	}
}

func TestListDirectoryRequestsJSONForCNBContents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!DOCTYPE html><html></html>"))
			return
		}
		writeJSON(t, w, struct {
			Entries []remoteRepoEntry `json:"entries"`
		}{
			Entries: []remoteRepoEntry{
				{Type: "blob", Path: "repo/js/Demo/main.js", Name: "main.js"},
			},
		})
	}))
	defer server.Close()

	source := httpRepoSource{
		Kind:           repoProviderCNB,
		Branch:         "main",
		ContentsAPIURL: server.URL,
		Client:         server.Client(),
	}

	entries, err := source.listDirectory("repo/js/Demo")
	if err != nil {
		t.Fatalf("listDirectory returned error: %v", err)
	}
	if len(entries) != 1 || entries[0].Path != "repo/js/Demo/main.js" {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestArchiveClientUsesLongerTimeoutForZipDownload(t *testing.T) {
	source := httpRepoSource{}

	archiveClient := source.archiveClient()
	if archiveClient.Timeout < 10*time.Minute {
		t.Fatalf("archive client timeout = %s, want at least 10m", archiveClient.Timeout)
	}
	if archiveClient.Timeout <= source.client().Timeout {
		t.Fatalf("archive client timeout = %s, want longer than regular client timeout %s", archiveClient.Timeout, source.client().Timeout)
	}
}

func TestExtractScriptDirectoryFromArchive(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/js/Demo/manifest.json":       `{"name":"Demo","version":"1.2.3"}`,
		"bettergi-scripts-list-main/repo/js/Demo/assets/readme.txt":   "asset",
		"bettergi-scripts-list-main/repo/js/Other/manifest.json":      `{"name":"Other"}`,
		"bettergi-scripts-list-main/repo/pathing/Other/pathing.json":  "{}",
		"bettergi-scripts-list-main/docs/readme.md":                   "docs",
		"bettergi-scripts-list-main/repo/js/Demo/assets/nested/a.txt": "nested",
	})

	dst := t.TempDir()
	if err := extractScriptDirectoryFromArchive(archivePath, "Demo", dst); err != nil {
		t.Fatalf("extractScriptDirectoryFromArchive returned error: %v", err)
	}

	manifest, err := os.ReadFile(filepath.Join(dst, "manifest.json"))
	if err != nil {
		t.Fatalf("manifest was not extracted: %v", err)
	}
	if string(manifest) != `{"name":"Demo","version":"1.2.3"}` {
		t.Fatalf("manifest = %q", string(manifest))
	}

	asset, err := os.ReadFile(filepath.Join(dst, "assets", "readme.txt"))
	if err != nil {
		t.Fatalf("asset was not extracted: %v", err)
	}
	if string(asset) != "asset" {
		t.Fatalf("asset = %q", string(asset))
	}

	if _, err := os.Stat(filepath.Join(dst, "..", "Other", "manifest.json")); err == nil {
		t.Fatalf("other script should not be extracted")
	}
}

func TestExtractPathingDirectoryFromArchive(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/routeA/pathing.json":      `{"name":"routeA"}`,
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/routeA/assets/readme.txt": "asset",
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/routeB/pathing.json":      `{"name":"routeB"}`,
		"bettergi-scripts-list-main/repo/js/Demo/manifest.json":                   `{"name":"Demo"}`,
	})

	dst := t.TempDir()
	if err := extractPathingDirectoryFromArchive(archivePath, "采集cd管理/routeA", dst); err != nil {
		t.Fatalf("extractPathingDirectoryFromArchive returned error: %v", err)
	}

	pathing, err := os.ReadFile(filepath.Join(dst, "pathing.json"))
	if err != nil {
		t.Fatalf("pathing.json was not extracted: %v", err)
	}
	if string(pathing) != `{"name":"routeA"}` {
		t.Fatalf("pathing.json = %q", string(pathing))
	}

	asset, err := os.ReadFile(filepath.Join(dst, "assets", "readme.txt"))
	if err != nil {
		t.Fatalf("nested asset was not extracted: %v", err)
	}
	if string(asset) != "asset" {
		t.Fatalf("asset = %q", string(asset))
	}

	if _, err := os.Stat(filepath.Join(dst, "..", "routeB", "pathing.json")); err == nil {
		t.Fatalf("other route should not be extracted")
	}
}

func TestExtractPathingDirectoryFromArchiveSupportsArchiveWithoutRoot(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"repo/pathing/采集cd管理/routeA/pathing.json": `{"name":"routeA"}`,
		"repo/pathing/采集cd管理/routeA/note.txt":     "note",
		"repo/js/Demo/manifest.json":              `{"name":"Demo"}`,
	})

	dst := t.TempDir()
	if err := extractPathingDirectoryFromArchive(archivePath, "采集cd管理/routeA", dst); err != nil {
		t.Fatalf("extractPathingDirectoryFromArchive returned error: %v", err)
	}

	pathing, err := os.ReadFile(filepath.Join(dst, "pathing.json"))
	if err != nil {
		t.Fatalf("pathing.json was not extracted: %v", err)
	}
	if string(pathing) != `{"name":"routeA"}` {
		t.Fatalf("pathing.json = %q", string(pathing))
	}
}

func TestInstallDownloadedScriptPreservesSavedFiles(t *testing.T) {
	root := t.TempDir()
	config.Cfg.BetterGIAddress = root

	localScript := filepath.Join(root, "User", "JsScript", "Demo")
	if err := os.MkdirAll(filepath.Join(localScript, "records"), 0o755); err != nil {
		t.Fatalf("create local script failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localScript, "records", "keep.txt"), []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write saved local file failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localScript, "old.txt"), []byte("remove me"), 0o644); err != nil {
		t.Fatalf("write old local file failed: %v", err)
	}

	downloaded := t.TempDir()
	if err := os.WriteFile(filepath.Join(downloaded, "manifest.json"), []byte(`{
		"name":"Demo",
		"version":"2.0.0",
		"saved_files":["records/*.txt"]
	}`), 0o644); err != nil {
		t.Fatalf("write downloaded manifest failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(downloaded, "main.js"), []byte("new script"), 0o644); err != nil {
		t.Fatalf("write downloaded script failed: %v", err)
	}

	if err := installDownloadedScript("Demo", downloaded); err != nil {
		t.Fatalf("installDownloadedScript returned error: %v", err)
	}

	kept, err := os.ReadFile(filepath.Join(localScript, "records", "keep.txt"))
	if err != nil {
		t.Fatalf("saved file was not restored: %v", err)
	}
	if string(kept) != "keep me" {
		t.Fatalf("saved file content = %q", string(kept))
	}

	if _, err := os.Stat(filepath.Join(localScript, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file should be removed, stat err = %v", err)
	}
	if newScript, err := os.ReadFile(filepath.Join(localScript, "main.js")); err != nil || string(newScript) != "new script" {
		t.Fatalf("new script = %q, err = %v", string(newScript), err)
	}
}

func TestListPathingFilesFromArchive(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/01-清水玉-2个.json":        `{"name":"a"}`,
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/nested/02-清水玉-4个.json": `{"name":"b"}`,
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/readme.txt":            "note",
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/树莓/01-树莓-99个.json":         `{"name":"other"}`,
	})

	files, err := listPathingFilesFromArchive(archivePath, "采集cd管理/清水玉")
	if err != nil {
		t.Fatalf("listPathingFilesFromArchive returned error: %v", err)
	}
	want := []string{"01-清水玉-2个.json", "nested/02-清水玉-4个.json"}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files = %#v, want %#v", files, want)
	}
}

func TestExtractPathingFilesFromArchive(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/01-清水玉-2个.json":        `{"name":"a"}`,
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/nested/02-清水玉-4个.json": `{"name":"b"}`,
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/readme.txt":            "note",
	})
	dst := t.TempDir()

	err := extractPathingFilesFromArchive(archivePath, "采集cd管理/清水玉", []string{"nested/02-清水玉-4个.json"}, dst)
	if err != nil {
		t.Fatalf("extractPathingFilesFromArchive returned error: %v", err)
	}

	extracted, err := os.ReadFile(filepath.Join(dst, "nested", "02-清水玉-4个.json"))
	if err != nil {
		t.Fatalf("selected file was not extracted: %v", err)
	}
	if string(extracted) != `{"name":"b"}` {
		t.Fatalf("extracted file = %q", string(extracted))
	}
	if _, err := os.Stat(filepath.Join(dst, "01-清水玉-2个.json")); !os.IsNotExist(err) {
		t.Fatalf("unselected file should not be extracted, stat err = %v", err)
	}
}

func TestExtractPathingFilesFromArchiveRejectsMissingFile(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/pathing/采集cd管理/清水玉/01-清水玉-2个.json": `{"name":"a"}`,
	})

	err := extractPathingFilesFromArchive(archivePath, "采集cd管理/清水玉", []string{"missing.json"}, t.TempDir())
	if err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestCleanRequestedPathingFilesRejectsUnsafePath(t *testing.T) {
	if _, err := cleanRequestedPathingFiles([]string{"../escape.json"}); err == nil {
		t.Fatal("expected unsafe path error")
	}
}

func writeTestZip(t *testing.T, archivePath string, files map[string]string) {
	t.Helper()
	out, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip failed: %v", err)
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	defer zw.Close()
	for name, content := range files {
		writer, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry failed: %v", err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry failed: %v", err)
		}
	}
}

func TestInstallDownloadedScriptRejectsMissingManifest(t *testing.T) {
	root := t.TempDir()
	config.Cfg.BetterGIAddress = root

	localScript := filepath.Join(root, "User", "JsScript", "Demo")
	if err := os.MkdirAll(localScript, 0o755); err != nil {
		t.Fatalf("create local script failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localScript, "old.txt"), []byte("still here"), 0o644); err != nil {
		t.Fatalf("write old local file failed: %v", err)
	}

	err := installDownloadedScript("Demo", t.TempDir())
	if err == nil {
		t.Fatalf("expected missing manifest error")
	}

	oldFile, readErr := os.ReadFile(filepath.Join(localScript, "old.txt"))
	if readErr != nil {
		t.Fatalf("old script was modified after failed install: %v", readErr)
	}
	if string(oldFile) != "still here" {
		t.Fatalf("old file content = %q", string(oldFile))
	}
}

func TestBackupDownloadedScriptHistoryUsesScriptName(t *testing.T) {
	workspace := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd failed: %v", err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}
	defer os.Chdir(oldWd)

	downloaded := filepath.Join(workspace, "download-random-name")
	if err := os.MkdirAll(downloaded, 0o755); err != nil {
		t.Fatalf("create downloaded dir failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(downloaded, "manifest.json"), []byte(`{"name":"Demo","version":"2.0.0"}`), 0o644); err != nil {
		t.Fatalf("write manifest failed: %v", err)
	}

	if err := backupDownloadedScriptHistory("Demo", downloaded, "2.0.0"); err != nil {
		t.Fatalf("backupDownloadedScriptHistory returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(workspace, "historyVersion", "Demo-version-2.0.0", "manifest.json")); err != nil {
		t.Fatalf("history backup was not stored under script name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "historyVersion", "download-random-name-version-2.0.0")); !os.IsNotExist(err) {
		t.Fatalf("history backup should not use temp directory name")
	}
}

func TestDownloadAndInstallUsesArchiveInsteadOfRawFiles(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"bettergi-scripts-list-main/repo/js/Demo/manifest.json": `{"name":"Demo","version":"2.0.0"}`,
		"bettergi-scripts-list-main/repo/js/Demo/main.js":       "new script",
	})

	root := t.TempDir()
	config.Cfg.BetterGIAddress = root

	remote := Index{Name: "Demo", Version: "2.0.0"}
	if _, err := installHTTPScriptFromArchive("Demo", remote, archivePath, false); err != nil {
		t.Fatalf("installHTTPScriptFromArchive returned error: %v", err)
	}

	mainFile, err := os.ReadFile(filepath.Join(root, "User", "JsScript", "Demo", "main.js"))
	if err != nil {
		t.Fatalf("main.js was not installed: %v", err)
	}
	if string(mainFile) != "new script" {
		t.Fatalf("main.js = %q", string(mainFile))
	}
}

func TestInstallHTTPScriptFromArchiveInstallsLinneaMiningPackagesInsideScript(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		// CNB 的压缩包没有 bettergi-scripts-list-main 这类顶层目录，
		// 这里直接模拟 repo/js 和 packages 都位于仓库根目录的结构。
		"repo/js/LinneaMining/manifest.json": `{"name":"LinneaMining","version":"0.2.5"}`,
		"repo/js/LinneaMining/main.js":       `import {startMonthCardWatcher} from "../../../packages/utils/tool"`,
		"packages/utils/tool.js":             "export const shared = true",
		"packages/assets/files/data.json":    `{"ok":true}`,
	})

	root := t.TempDir()
	config.Cfg.BetterGIAddress = root

	remote := Index{Name: "LinneaMining", Version: "0.2.5"}
	if _, err := installHTTPScriptFromArchive("LinneaMining", remote, archivePath, false); err != nil {
		t.Fatalf("installHTTPScriptFromArchive returned error: %v", err)
	}

	sharedTool, err := os.ReadFile(filepath.Join(root, "User", "JsScript", "LinneaMining", "packages", "utils", "tool.js"))
	if err != nil {
		t.Fatalf("script packages tool was not installed: %v", err)
	}
	if string(sharedTool) != "export const shared = true" {
		t.Fatalf("shared tool = %q", string(sharedTool))
	}

	if _, err := os.Stat(filepath.Join(root, "User", "JsScript", "LinneaMining", "packages", "assets", "files", "data.json")); err != nil {
		t.Fatalf("script package asset was not installed: %v", err)
	}
	// LinneaMining 的 packages 只允许进入脚本目录，不能创建全局 BetterGI/packages。
	if _, err := os.Stat(filepath.Join(root, "packages")); !os.IsNotExist(err) {
		t.Fatalf("global packages should not be created, stat err = %v", err)
	}
}

func TestDownloadArchiveReusesCachedZipWhenRepoTimeUnchanged(t *testing.T) {
	workspace := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd failed: %v", err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}
	defer os.Chdir(oldWd)

	archiveHits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		archiveHits++
		_, _ = w.Write([]byte("zip-bytes"))
	}))
	defer server.Close()

	source := httpRepoSource{
		Kind:    repoProviderGitHub,
		Owner:   "bettergi",
		Repo:    "bettergi-scripts-list",
		Branch:  "main",
		RepoURL: "https://github.com/bettergi/bettergi-scripts-list.git",
		Client:  server.Client(),
	}
	repoData := RepoData{Time: "20260525185632", URL: server.URL + "/repo.zip"}

	firstPath, err := source.downloadArchive(repoData)
	if err != nil {
		t.Fatalf("first downloadArchive returned error: %v", err)
	}
	secondPath, err := source.downloadArchive(repoData)
	if err != nil {
		t.Fatalf("second downloadArchive returned error: %v", err)
	}

	if archiveHits != 1 {
		t.Fatalf("archive was downloaded %d times, want 1", archiveHits)
	}
	if firstPath != secondPath {
		t.Fatalf("cache path changed: %q != %q", firstPath, secondPath)
	}
	data, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatalf("cached archive was not readable: %v", err)
	}
	if string(data) != "zip-bytes" {
		t.Fatalf("cached archive content = %q", string(data))
	}
}

func TestDownloadArchiveOverwritesSingleCacheWhenRepoTimeChanges(t *testing.T) {
	workspace := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd failed: %v", err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}
	defer os.Chdir(oldWd)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old.zip":
			_, _ = w.Write([]byte("old-zip"))
		case "/new.zip":
			_, _ = w.Write([]byte("new-zip"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	source := httpRepoSource{
		Kind:    repoProviderGitHub,
		Owner:   "bettergi",
		Repo:    "bettergi-scripts-list",
		Branch:  "main",
		RepoURL: "https://github.com/bettergi/bettergi-scripts-list.git",
		Client:  server.Client(),
	}

	firstPath, err := source.downloadArchive(RepoData{Time: "20260525185632", URL: server.URL + "/old.zip"})
	if err != nil {
		t.Fatalf("first downloadArchive returned error: %v", err)
	}
	secondPath, err := source.downloadArchive(RepoData{Time: "20260526120000", URL: server.URL + "/new.zip"})
	if err != nil {
		t.Fatalf("second downloadArchive returned error: %v", err)
	}
	if firstPath != secondPath {
		t.Fatalf("cache should reuse one archive path, got %q then %q", firstPath, secondPath)
	}

	data, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatalf("cached archive was not readable: %v", err)
	}
	if string(data) != "new-zip" {
		t.Fatalf("cached archive content = %q", string(data))
	}

	zipCount := 0
	if err := filepath.WalkDir("cache/newScriptHouse", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == "repo.zip" {
			zipCount++
		}
		return nil
	}); err != nil {
		t.Fatalf("walk cache failed: %v", err)
	}
	if zipCount != 1 {
		t.Fatalf("repo.zip cache count = %d, want 1", zipCount)
	}
}

// TestNewScriptHousePublicListAndBatchUpdate 验证公共列表与批量更新共用新压缩包链路。
func TestNewScriptHousePublicListAndBatchUpdate(t *testing.T) {
	workspace := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("读取当前目录失败: %v", err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatalf("切换测试目录失败: %v", err)
	}
	defer os.Chdir(oldWd)

	oldAddress := config.Cfg.BetterGIAddress
	config.Cfg.BetterGIAddress = workspace
	defer func() { config.Cfg.BetterGIAddress = oldAddress }()

	localScript := filepath.Join(workspace, "User", "JsScript", "Demo")
	if err := os.MkdirAll(localScript, 0o755); err != nil {
		t.Fatalf("创建本地脚本目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localScript, "manifest.json"), []byte(`{"name":"演示脚本","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatalf("写入本地 manifest 失败: %v", err)
	}

	archivePath := filepath.Join(t.TempDir(), "repo.zip")
	writeTestZip(t, archivePath, map[string]string{
		"repo/js/Demo/manifest.json": `{"name":"演示脚本","version":"2.0.0"}`,
		"repo/js/Demo/main.js":       "new script",
	})
	archiveData, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("读取测试压缩包失败: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repo.zip" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(archiveData)
	}))
	defer server.Close()

	repoData := RepoData{
		Time: "20260706010101",
		URL:  server.URL + "/repo.zip",
		Indexes: []Index{{
			Name: "js",
			Children: []Index{{
				Name:        "Demo",
				Version:     "2.0.0",
				Description: "演示脚本",
			}},
		}},
	}
	source := httpRepoSource{RepoURL: server.URL, Branch: "main", Client: server.Client()}
	oldLoader := loadScriptHouseRepoData
	loadScriptHouseRepoData = func() (RepoData, httpRepoSource, error) {
		return repoData, source, nil
	}
	defer func() { loadScriptHouseRepoData = oldLoader }()

	state, err := ListNewScriptHouseScripts()
	if err != nil {
		t.Fatalf("读取公共脚本列表失败: %v", err)
	}
	if len(state.Data) != 1 || state.Data[0].Mark != "有更新" {
		t.Fatalf("脚本列表状态不正确: %#v", state.Data)
	}
	item, found, err := FindNewScriptHouseScriptState("Demo")
	if err != nil || !found || item.NewVersion != "2.0.0" {
		t.Fatalf("单脚本状态查询不正确: item=%#v found=%t err=%v", item, found, err)
	}

	summary, err := BatchUpdateNewScriptHouseScripts()
	if err != nil {
		t.Fatalf("公共批量更新失败: %v", err)
	}
	if len(summary.Updated) != 1 || summary.Updated[0].Name != "Demo" {
		t.Fatalf("批量更新结果不正确: %#v", summary)
	}
	mainFile, err := os.ReadFile(filepath.Join(localScript, "main.js"))
	if err != nil || string(mainFile) != "new script" {
		t.Fatalf("脚本未通过压缩包更新: content=%q err=%v", string(mainFile), err)
	}
}

// TestNewScriptHouseServiceValidationAndDelete 验证公共服务拒绝空名称和越界删除。
func TestNewScriptHouseServiceValidationAndDelete(t *testing.T) {
	if _, err := InstallNewScriptHouseScript(" "); err == nil {
		t.Fatal("空脚本名称不应进入安装流程")
	}
	if _, err := UpdateNewScriptHouseScript(""); err == nil {
		t.Fatal("空脚本名称不应进入更新流程")
	}
	if _, err := UpdateSelectedNewScriptHouseScripts(nil); err == nil {
		t.Fatal("空指定列表不应进入远程查询流程")
	}
	if err := DeleteNewScriptHouseScript("../Demo"); err == nil {
		t.Fatal("越界脚本名称不应被删除")
	}

	oldAddress := config.Cfg.BetterGIAddress
	config.Cfg.BetterGIAddress = t.TempDir()
	defer func() { config.Cfg.BetterGIAddress = oldAddress }()
	scriptDir := filepath.Join(config.Cfg.BetterGIAddress, "User", "JsScript", "Demo")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatalf("创建待删除脚本失败: %v", err)
	}
	if err := DeleteNewScriptHouseScript("Demo"); err != nil {
		t.Fatalf("删除脚本失败: %v", err)
	}
	if _, err := os.Stat(scriptDir); !os.IsNotExist(err) {
		t.Fatalf("脚本目录仍然存在: %v", err)
	}
}

// TestNewScriptHouseHistoryAndSummaryText 验证历史查询包装和中文结果摘要。
func TestNewScriptHouseHistoryAndSummaryText(t *testing.T) {
	workspace := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("读取当前目录失败: %v", err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatalf("切换测试目录失败: %v", err)
	}
	defer os.Chdir(oldWd)
	if err := os.MkdirAll(filepath.Join("historyVersion", "Demo-version-1.2.3"), 0o755); err != nil {
		t.Fatalf("创建历史版本失败: %v", err)
	}

	versions, err := QueryNewScriptHouseHistory("Demo")
	if err != nil || !reflect.DeepEqual(versions, []string{"1.2.3"}) {
		t.Fatalf("历史版本查询结果不正确: versions=%v err=%v", versions, err)
	}
	summary := NewScriptHouseUpdateSummary{
		Updated:  []NewScriptHouseUpdatedItem{{Name: "Demo", ChineseName: "演示脚本", Version: "2.0.0"}},
		Skipped:  []string{"Manual 需要手动更新"},
		Failures: []string{"Broken: 下载失败"},
	}
	text := summary.SummaryText()
	for _, want := range []string{"已更新：演示脚本 v2.0.0", "已跳过：Manual 需要手动更新", "失败：Broken: 下载失败"} {
		if !strings.Contains(text, want) {
			t.Fatalf("摘要缺少 %q: %s", want, text)
		}
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, data any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		t.Fatalf("encode test JSON failed: %v", err)
	}
}
