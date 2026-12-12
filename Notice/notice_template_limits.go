package Notice

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// 通知模板限制统一集中管理，避免预览、上传和实际发送使用不同阈值。
const (
	maxNoticeMarkdownBytes  = 64 << 10
	maxNoticeMarkdownLines  = 1000
	maxNoticePreviewBody    = 256 << 10
	maxNoticeRenderedBytes  = 64 << 10
	maxNoticeImageWidth     = 4096
	maxNoticeImageHeight    = 8192
	maxNoticeImagePixels    = 16 * 1024 * 1024
	maxNoticeOutputPixels   = 32 * 1024 * 1024
	maxNoticeRenderParallel = 2
	defaultNoticeFontSize   = 22
	minNoticeFontSize       = 10
	maxNoticeFontSize       = 72
)

// ErrNoticeTemplateBusy 表示图片模板渲染并发已达到上限。
var ErrNoticeTemplateBusy = errors.New("通知模板图片渲染繁忙，请稍后重试")

// noticeRenderSlots 限制预览和实际发送同时占用的图片渲染资源。
var noticeRenderSlots = make(chan struct{}, maxNoticeRenderParallel)

// noticeFontSize 返回图片模板实际字号，0表示沿用旧版默认字号。
func noticeFontSize(value int) float64 {
	if value <= 0 {
		return defaultNoticeFontSize
	}
	return float64(value)
}

// validateNoticeMarkdown 限制模板体积和行数，避免超长输入消耗过多内存。
func validateNoticeMarkdown(markdown string) error {
	if len([]byte(markdown)) > maxNoticeMarkdownBytes {
		return fmt.Errorf("Markdown 模板不能超过 %d KiB", maxNoticeMarkdownBytes/1024)
	}
	if strings.Count(markdown, "\n")+1 > maxNoticeMarkdownLines {
		return fmt.Errorf("Markdown 模板不能超过 %d 行", maxNoticeMarkdownLines)
	}
	return nil
}

// acquireNoticeRenderSlot 尝试占用图片渲染槽位，调用方必须在结束时释放。
func acquireNoticeRenderSlot() bool {
	select {
	case noticeRenderSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

// releaseNoticeRenderSlot 释放一个图片渲染槽位。
func releaseNoticeRenderSlot() {
	select {
	case <-noticeRenderSlots:
	default:
	}
}

// truncateNoticeRenderedText 限制变量替换后文本的大小，并避免截断中文半个 UTF-8 字符。
func truncateNoticeRenderedText(value string) string {
	data := []byte(value)
	if len(data) <= maxNoticeRenderedBytes {
		return value
	}
	data = data[:maxNoticeRenderedBytes]
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
	}
	return string(data) + "\n…"
}
