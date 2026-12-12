package GachaLog

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const cacheScanChunkSize int64 = 256 * 1024

var wishURLPrefixes = [][]byte{
	[]byte("https://webstatic.mihoyo.com/hk4e/event/e20190909gacha"),
	[]byte("https://gs.hoyoverse.com/genshin/event/e20190909gacha"),
	[]byte("https://public-operation-hk4e.mihoyo.com/gacha_info/api/getGachaLog"),
	[]byte("https://public-operation-hk4e-sg.hoyoverse.com/gacha_info/api/getGachaLog"),
}

type cacheCandidate struct {
	path    string
	modTime int64
}

func normalizeInstallDir(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if path == "" {
		return "", ErrInstallPathMissing
	}
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", ErrInstallPathInvalid
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrInstallPathInvalid
		}
		return "", err
	}
	if !info.IsDir() {
		name := strings.ToLower(filepath.Base(abs))
		if name != "yuanshen.exe" && name != "genshinimpact.exe" {
			return "", ErrInstallPathInvalid
		}
		abs = filepath.Dir(abs)
	}
	return abs, nil
}

func findCacheCandidates(installDir string) ([]cacheCandidate, error) {
	roots := []string{
		filepath.Join(installDir, "YuanShen_Data", "webCaches"),
		filepath.Join(installDir, "GenshinImpact_Data", "webCaches"),
	}
	var candidates []cacheCandidate
	for _, root := range roots {
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if entry.IsDir() || !strings.EqualFold(entry.Name(), "data_2") {
				return nil
			}
			clean := strings.ToLower(filepath.ToSlash(path))
			if !strings.Contains(clean, "/cache/cache_data/data_2") {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			candidates = append(candidates, cacheCandidate{path: path, modTime: info.ModTime().UnixNano()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(candidates) == 0 {
		return nil, ErrCacheNotFound
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].modTime > candidates[j].modTime })
	return candidates, nil
}

func ExtractWishURL(installPath string) (string, error) {
	installDir, err := normalizeInstallDir(installPath)
	if err != nil {
		return "", err
	}
	candidates, err := findCacheCandidates(installDir)
	if err != nil {
		return "", err
	}
	for _, candidate := range candidates {
		wishURL, scanErr := scanWishURLBackward(candidate.path, cacheScanChunkSize)
		if scanErr == nil {
			return wishURL, nil
		}
		if !errors.Is(scanErr, ErrWishURLNotFound) && !errors.Is(scanErr, ErrInvalidWishURL) {
			return "", scanErr
		}
	}
	return "", ErrWishURLNotFound
}

func scanWishURLBackward(path string, chunkSize int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if chunkSize <= 0 {
		chunkSize = cacheScanChunkSize
	}
	maxPrefix := 0
	for _, prefix := range wishURLPrefixes {
		if len(prefix) > maxPrefix {
			maxPrefix = len(prefix)
		}
	}
	// Auth URLs are normally a few kilobytes. The overlap allows a URL whose
	// prefix starts in one block and whose query continues into the next block.
	overlapSize := maxPrefix + 32*1024
	var suffix []byte
	for end := info.Size(); end > 0; {
		start := end - chunkSize
		if start < 0 {
			start = 0
		}
		buf := make([]byte, end-start)
		if _, err := file.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		window := append(buf, suffix...)
		for search := window; len(search) > 0; {
			raw, index := latestWishURLAt(search)
			if raw == "" {
				break
			}
			if cleaned, cleanErr := cleanWishURL(raw); cleanErr == nil {
				return cleaned, nil
			}
			search = search[:index]
		}
		if len(window) > overlapSize {
			suffix = append([]byte(nil), window[:overlapSize]...)
		} else {
			suffix = append([]byte(nil), window...)
		}
		end = start
	}
	return "", ErrWishURLNotFound
}

func latestWishURL(data []byte) string {
	raw, _ := latestWishURLAt(data)
	return raw
}

func latestWishURLAt(data []byte) (string, int) {
	latest := -1
	for _, prefix := range wishURLPrefixes {
		if index := bytes.LastIndex(data, prefix); index > latest {
			latest = index
		}
	}
	if latest < 0 {
		return "", -1
	}
	end := latest
	for end < len(data) && !isURLTerminator(data[end]) {
		end++
	}
	return string(data[latest:end]), latest
}

func isURLTerminator(value byte) bool {
	return value == 0 || value == '"' || value == '\'' || value < 0x20
}

func cleanWishURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, `\\u0026`, "&")
	raw = strings.ReplaceAll(raw, `\u0026`, "&")
	raw = strings.ReplaceAll(raw, "&amp;", "&")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", ErrInvalidWishURL
	}
	query := u.Query()
	if query.Get("authkey") == "" {
		return "", ErrInvalidWishURL
	}
	for _, key := range []string{"gacha_type", "page", "size", "end_id"} {
		query.Del(key)
	}
	u.RawQuery = query.Encode()
	u.Fragment = ""
	return u.String(), nil
}
