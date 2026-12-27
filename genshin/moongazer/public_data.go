package moongazer

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// gearPresetsFallback 是离线及首次启动时使用的 v0.8.4 内置配装预设。
//
//go:embed data/gear_presets_fallback.json
var gearPresetsFallback []byte

// publicDataEntry 保存公开数据的原始响应、ETag 与规范化版本摘要。
type publicDataEntry struct {
	Data      json.RawMessage `json:"data"`
	ETag      string          `json:"etag"`
	Version   string          `json:"version"`
	CheckedAt int64           `json:"checkedAt"`
}

var publicDataLocks sync.Map

// publicDataHandler 仅代理明确白名单中的望月公开索引。
func publicDataHandler(cfg *projectConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		kind := c.Param("dataset")
		suffixes := map[string]string{"spincrystals": "maps/spincrystals", "characters": "guides/characters", "gear": "gear/presets"}
		suffix, ok := suffixes[kind]
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}
		data, source, stale, err := loadPublicData(c.Request.Context(), cfg, kind, suffix)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": data, "source": source, "stale": stale})
	}
}

// loadPublicData 使用每数据集互斥锁防止并发重复请求，并在网络不可用时回退磁盘缓存。
func loadPublicData(ctx context.Context, cfg *projectConfig, kind, suffix string) (json.RawMessage, string, bool, error) {
	lockAny, _ := publicDataLocks.LoadOrStore(kind, &sync.Mutex{})
	lock := lockAny.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	// 旧版路由没有项目配置，直接使用内置回退，避免对 nil 配置调用方法。
	if cfg == nil {
		return fallbackPublicData(kind)
	}
	dir, err := cfg.configuredDir(ctx)
	if err != nil {
		return fallbackPublicData(kind)
	}
	database, err := databasePath(dir)
	if err != nil {
		return fallbackPublicData(kind)
	}
	path := filepath.Join(filepath.Dir(database), "cache", "moongazer-public", kind+".json")
	cached := readPublicDataCache(path)
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://api.moongazer.group/global/v1/"+suffix, nil)
	if err != nil {
		return fallbackToCache(kind, cached, err)
	}
	if cached.ETag != "" {
		request.Header.Set("If-None-Match", cached.ETag)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fallbackToCache(kind, cached, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && len(cached.Data) > 0 {
		cached.CheckedAt = time.Now().Unix()
		_ = writePublicDataCache(path, cached)
		return cached.Data, "remote", false, nil
	}
	if response.StatusCode != http.StatusOK {
		return fallbackToCache(kind, cached, fmt.Errorf("公开数据服务返回 HTTP %d", response.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil {
		return fallbackToCache(kind, cached, err)
	}
	if len(body) > 1<<20 {
		return fallbackToCache(kind, cached, errors.New("公开数据响应超过 1 MiB"))
	}
	var envelope struct {
		Retcode int             `json:"retcode"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Retcode != 0 || !json.Valid(envelope.Data) {
		return fallbackToCache(kind, cached, errors.New("公开数据响应格式无效"))
	}
	normalized, err := canonicalJSON(envelope.Data)
	if err != nil {
		return fallbackToCache(kind, cached, err)
	}
	sum := sha256.Sum256(normalized)
	version := hex.EncodeToString(sum[:])
	entry := publicDataEntry{Data: envelope.Data, ETag: response.Header.Get("ETag"), Version: version, CheckedAt: time.Now().Unix()}
	if err := writePublicDataCache(path, entry); err != nil {
		return envelope.Data, "remote", false, nil
	}
	return envelope.Data, "remote", false, nil
}

// canonicalJSON 将 JSON 解析并按 Go 的稳定键顺序紧凑序列化后计算 SHA-256。
func canonicalJSON(raw []byte) ([]byte, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

// readPublicDataCache 只接受包含有效 JSON 数据和 SHA-256 的小型缓存文件。
func readPublicDataCache(path string) publicDataEntry {
	var entry publicDataEntry
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return entry
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &entry) != nil || !json.Valid(entry.Data) {
		return publicDataEntry{}
	}
	canonical, err := canonicalJSON(entry.Data)
	if err != nil {
		return publicDataEntry{}
	}
	sum := sha256.Sum256(canonical)
	if entry.Version != hex.EncodeToString(sum[:]) {
		return publicDataEntry{}
	}
	return entry
}

// writePublicDataCache 通过同目录临时文件及 rename 原子替换缓存。
func writePublicDataCache(path string, entry publicDataEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".moongazer-public-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err = temp.Write(raw); err != nil {
		temp.Close()
		return err
	}
	if err = temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// fallbackToCache 在网络失败时返回可用的磁盘缓存，gear 缺缓存时返回内嵌预设。
func fallbackToCache(kind string, cached publicDataEntry, cause error) (json.RawMessage, string, bool, error) {
	if len(cached.Data) > 0 {
		return cached.Data, "cache", true, nil
	}
	data, source, stale, err := fallbackPublicData(kind)
	if err != nil {
		return nil, "", false, cause
	}
	if source == "fallback" && cause != nil {
		return data, source, true, nil
	}
	return data, source, stale, nil
}

// fallbackPublicData 仅为 gear 提供本地回退，其余数据集没有内置副本。
func fallbackPublicData(kind string) (json.RawMessage, string, bool, error) {
	if kind != "gear" {
		return nil, "", false, errors.New("公开数据暂不可用且没有本地缓存")
	}
	data := json.RawMessage(strings.TrimSpace(string(gearPresetsFallback)))
	if !json.Valid(data) {
		return nil, "", false, errors.New("内置 gear 预设 JSON 无效")
	}
	return data, "fallback", true, nil
}
