// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 本文件按望月 v0.6.1 的官方公告接口及缓存格式适配 Go 服务。
package moongazer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Notice 保留望月活动与祈愿公告的字段，所有时间均为毫秒时间戳。
type Notice struct {
	ID       uint64          `json:"id"`
	Wish     bool            `json:"wish"`
	Name     string          `json:"name"`
	Title    string          `json:"title"`
	Start    int64           `json:"start"`
	End      int64           `json:"end"`
	Image    *string         `json:"image"`
	Sections []NoticeSection `json:"sections"`
}

// NoticeSection 只保存分节后的纯文本和图片文件名，页面无需渲染公告 HTML。
type NoticeSection struct {
	Heading string   `json:"heading"`
	Lines   []string `json:"lines"`
	Images  []string `json:"images"`
}

// NoticeList 在网络失败时仍携带最近缓存，供总览继续显示活动。
type NoticeList struct {
	Notices   []Notice `json:"notices"`
	FetchedAt *int64   `json:"fetchedAt"`
	Failed    bool     `json:"failed"`
}

// noticeCache 与客户端 cache/notices/<region>-zh-cn.json 的结构保持一致。
type noticeCache struct {
	FetchedAt int64             `json:"fetchedAt"`
	Notices   []Notice          `json:"notices"`
	Images    map[string]string `json:"images"`
}

// 同一个缓存文件的刷新串行执行，避免前端并发请求重复下载或交叉覆盖缓存。
type noticeCacheLock struct {
	token chan struct{}
}

// newNoticeCacheLock 创建带有单个令牌的缓存锁，等待过程可以响应请求取消。
func newNoticeCacheLock() *noticeCacheLock {
	lock := &noticeCacheLock{token: make(chan struct{}, 1)}
	lock.token <- struct{}{}
	return lock
}

// noticeCacheLocks 按缓存路径保存独立锁，避免不同区服互相等待。
var noticeCacheLocks sync.Map

// 公告请求限定官方 HTTPS 域名，重定向也执行同样的限制。
var noticeHTTPClient = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !allowedNoticeURL(req.URL) {
			return errors.New("望月公告重定向地址不受支持")
		}
		return nil
	},
}

// noticeRegion 与望月一致，只通过 UID 前缀选择服务器，不向公告接口传真实 UID。
func noticeRegion(uid int64) string {
	if uid > 0 {
		switch uid / 100_000_000 {
		case 6:
			return "os_usa"
		case 7:
			return "os_euro"
		case 8, 18:
			return "os_asia"
		case 9:
			return "os_cht"
		}
	}
	// 九位 18… UID 前缀为 1，归国服；十位 18… 前缀为 18，归亚服。
	return "cn_gf01"
}

// noticeCachePath 从实际数据库位置定位同一客户端的数据缓存，兼容便携版和迁移目录。
func (s *Store) noticeCachePath(uid int64) string {
	return filepath.Join(filepath.Dir(s.Path), "cache", "notices", noticeRegion(uid)+"-zh-cn.json")
}

// Notices 优先读取客户端缓存，三小时内直接复用，过期时获取最新官方公告并保留失败回退。
func (s *Store) Notices(ctx context.Context, uid int64) (NoticeList, error) {
	path := s.noticeCachePath(uid)
	value, _ := noticeCacheLocks.LoadOrStore(path, newNoticeCacheLock())
	lock := value.(*noticeCacheLock)
	select {
	case <-ctx.Done():
		return NoticeList{}, ctx.Err()
	case <-lock.token:
		defer func() { lock.token <- struct{}{} }()
	}
	cached, found := readNoticeCache(path)
	if age := time.Now().UnixMilli() - cached.FetchedAt; found && age >= 0 && age < (3*time.Hour).Milliseconds() {
		return cached.list(false), nil
	}
	latest, err := fetchNoticeCache(ctx, noticeRegion(uid))
	if err != nil {
		if found {
			return cached.list(true), nil
		}
		return NoticeList{Notices: []Notice{}, Failed: true}, nil
	}
	// 公告已获取成功时，缓存目录不可写也不会阻断本次展示。
	if data, err := json.Marshal(latest); err == nil {
		_ = writeNoticeCache(path, data)
	}
	return latest.list(false), nil
}

// list 兼容旧版未保存 sections 的缓存，统一返回数组而非 null。
func (cached noticeCache) list(failed bool) NoticeList {
	if cached.Notices == nil {
		cached.Notices = []Notice{}
	}
	for i := range cached.Notices {
		if cached.Notices[i].Sections == nil {
			cached.Notices[i].Sections = []NoticeSection{}
		}
	}
	return NoticeList{Notices: cached.Notices, FetchedAt: &cached.FetchedAt, Failed: failed}
}

// readNoticeCache 读取同格式官方缓存，损坏或不完整的文件交由在线请求恢复。
func readNoticeCache(path string) (noticeCache, bool) {
	var cached noticeCache
	file, err := os.Open(path)
	if err != nil {
		return cached, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		return cached, false
	}
	// 缓存必须只包含一个完整 JSON 值，尾部垃圾或第二个值视为损坏。
	if err := json.Unmarshal(data, &cached); err != nil {
		return cached, false
	}
	return cached, cached.FetchedAt > 0 && cached.Notices != nil
}

// writeNoticeCache 通过同目录临时文件替换缓存，写入失败时保留原文件。
func writeNoticeCache(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".abgi-notice-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

// noticeAPIURL 使用上游同一个公共接口和固定占位账号，中文海外公告仍按服务器区分。
func noticeAPIURL(region, method string) string {
	host, biz := "https://hk4e-api.mihoyo.com", "hk4e_cn"
	if region != "cn_gf01" {
		host, biz = "https://sg-hk4e-api.hoyoverse.com", "hk4e_global"
	}
	return fmt.Sprintf("%s/common/%s/announcement/api/%s?game=hk4e&game_biz=%s&lang=zh-cn&bundle_id=%s&platform=pc&region=%s&level=60&channel_id=1&uid=100000000", host, biz, method, biz, biz, region)
}

// fetchNoticeCache 同时读取公告列表与正文，时间及分节交给与客户端一致的解析规则。
func fetchNoticeCache(ctx context.Context, region string) (noticeCache, error) {
	// 列表与正文共享超时上限，断网时不会为两个请求各等待一个超时周期。
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := noticeGET(ctx, noticeAPIURL(region, "getAnnList"))
	if err != nil {
		return noticeCache{}, err
	}
	content, err := noticeGET(ctx, noticeAPIURL(region, "getAnnContent"))
	if err != nil {
		return noticeCache{}, err
	}
	return parseNoticeCache(list, content)
}

// allowedNoticeURL 与上游一致限制官方图片主机，同时拒绝明文、自定义端口及凭据。
func allowedNoticeURL(address *url.URL) bool {
	host := strings.ToLower(address.Hostname())
	return address.Scheme == "https" && address.User == nil && address.Port() == "" &&
		(strings.HasSuffix(host, ".mihoyo.com") || strings.HasSuffix(host, ".hoyoverse.com"))
}

// noticeGET 为公告及图片统一限制状态、地址、超时和最大八兆响应。
func noticeGET(ctx context.Context, address string) ([]byte, error) {
	parsed, err := url.Parse(address)
	if err != nil || !allowedNoticeURL(parsed) {
		return nil, errors.New("无效的望月公告地址")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ABGI Moongazer/0.6.1")
	response, err := noticeHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("望月公告返回 HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errors.New("望月公告响应超过大小限制")
	}
	return data, nil
}

// NoticeImage 仅读取该区服公告缓存已经映射的图片，所有新下载继续验证官方 HTTPS 地址。
func (s *Store) NoticeImage(ctx context.Context, uid int64, name string) ([]byte, string, error) {
	if !noticeImageName.MatchString(name) {
		return nil, "", errors.New("无效的望月公告图片名称")
	}
	cached, found := readNoticeCache(s.noticeCachePath(uid))
	address := cached.Images[name]
	if imageName, ok := noticeImage(address); !found || !ok || imageName != name {
		return nil, "", errors.New("望月公告缓存未包含该图片")
	}
	path := filepath.Join(filepath.Dir(s.noticeCachePath(uid)), "images", name)
	var data []byte
	// 本地缓存与网络下载使用相同大小限制，避免异常文件拖慢图片请求。
	if file, err := os.Open(path); err == nil {
		data, err = io.ReadAll(io.LimitReader(file, (8<<20)+1))
		file.Close()
		if err != nil || len(data) > 8<<20 {
			data = nil
		}
	}
	if data == nil {
		var err error
		data, err = noticeGET(ctx, address)
		if err != nil {
			return nil, "", err
		}
		_ = writeNoticeCache(path, data)
	}
	kind := "image/" + strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if kind == "image/jpg" {
		kind = "image/jpeg"
	}
	return data, kind, nil
}
