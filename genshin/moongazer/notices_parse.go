// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 公告正文、时间段与分节规则移植自望月 v0.6.1 的 notices.rs。
package moongazer

import (
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// 公告接口中只保留需要展示的字段，其余字段随上游更新可继续忽略。
type noticeAPIItem struct {
	ID        uint64 `json:"ann_id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	Banner    string `json:"banner"`
	Tag       string `json:"tag_label"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Content   string `json:"content"`
}

// 公告时间标签是经过 HTML 转义的正文内容，普通 HTML 标签需要先移除。
var noticeTimeTag = regexp.MustCompile(`(?s)<t\s[^>]*>(.*?)</t>`)
var noticeTables = regexp.MustCompile(`(?is)<table\b.*?</table>`)
var noticeImages = regexp.MustCompile(`(?is)<img\b[^>]*>`)
var noticeImageSource = regexp.MustCompile(`(?i)\ssrc="([^"]*)"`)
var noticeLineEnds = regexp.MustCompile(`(?i)</(?:p|div|li)>|<br\s*/?>`)
var noticeImageName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(?i:png|jpe?g|webp)$`)

// parseNoticeCache 只导出活动分组，并从正文时间段取代公告板的展示期限。
func parseNoticeCache(listData, contentData []byte) (noticeCache, error) {
	var list struct {
		Retcode *int `json:"retcode"`
		Data    *struct {
			Timezone *int `json:"timezone"`
			List     []struct {
				TypeID int             `json:"type_id"`
				List   []noticeAPIItem `json:"list"`
			} `json:"list"`
		} `json:"data"`
	}
	var content struct {
		Retcode *int `json:"retcode"`
		Data    *struct {
			List []noticeAPIItem `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listData, &list); err != nil {
		return noticeCache{}, err
	}
	if err := json.Unmarshal(contentData, &content); err != nil {
		return noticeCache{}, err
	}
	if list.Retcode == nil || *list.Retcode != 0 || content.Retcode == nil || *content.Retcode != 0 || list.Data == nil || list.Data.List == nil || content.Data == nil {
		return noticeCache{}, errors.New("望月官方公告数据不完整")
	}
	zone := 8
	if list.Data.Timezone != nil {
		zone = *list.Data.Timezone
	}
	if zone <= -24 || zone >= 24 {
		return noticeCache{}, errors.New("望月官方公告时区无效")
	}
	location := time.FixedZone("notice", zone*3600)
	bodies := make(map[uint64]string, len(content.Data.List))
	for _, item := range content.Data.List {
		bodies[item.ID] = item.Content
	}
	// 更新说明的展示期限覆盖当前版本，结束时间即下个版本的更新时刻。
	var versionStart, versionEnd int64
	var versionOK bool
	for _, group := range list.Data.List {
		for _, item := range group.List {
			if !versionOK && (strings.Contains(item.Subtitle, "版本更新说明") || strings.Contains(item.Subtitle, "Update Details")) {
				start, startOK := noticeTime(item.StartTime, "2006-01-02 15:04:05", location)
				end, endOK := noticeTime(item.EndTime, "2006-01-02 15:04:05", location)
				// 仅锁定首条时间完整的版本公告，跳过坏条目后继续查找有效版本。
				if startOK && endOK {
					versionStart, versionEnd, versionOK = start, end, true
				}
			}
		}
	}
	cached := noticeCache{FetchedAt: time.Now().UnixMilli(), Notices: []Notice{}, Images: map[string]string{}}
	for _, group := range list.Data.List {
		if group.TypeID != 1 {
			continue
		}
		for _, item := range group.List {
			start, startOK := noticeTime(item.StartTime, "2006-01-02 15:04:05", location)
			end, endOK := noticeTime(item.EndTime, "2006-01-02 15:04:05", location)
			if item.ID == 0 || !startOK || !endOK {
				continue
			}
			// 当前版本内上架、跨下版本首日仍展示的公告视为预告；本版本活动通常只延后一小时下架。
			if versionOK {
				switch {
				case start >= versionStart && start < versionEnd && end-versionEnd > (24*time.Hour).Milliseconds():
					start = versionEnd
				case versionStart > start && versionStart < end:
					start = versionStart
				}
			}
			body := bodies[item.ID]
			// 正文中的明确时间始终优先；仅“版本更新后”或缺少时间时使用上述回退值。
			start, end = noticePeriod(body, location, start, end)
			var image *string
			if name, ok := noticeImage(item.Banner); ok {
				image = &name
				cached.Images[name] = item.Banner
			}
			cached.Notices = append(cached.Notices, Notice{
				ID: item.ID, Wish: item.Tag == "扭蛋" || item.Tag == "2",
				Name: noticePlainText(item.Subtitle), Title: noticePlainText(item.Title),
				Start: start, End: end, Image: image, Sections: noticeSections(body, cached.Images),
			})
		}
	}
	return cached, nil
}

// noticeTime 明确使用服务器时区解析无时区文本，避免 ABGI 所在电脑时区影响结果。
func noticeTime(text, layout string, location *time.Location) (int64, bool) {
	parsed, err := time.ParseInLocation(layout, strings.TrimSpace(text), location)
	return parsed.UnixMilli(), err == nil
}

// noticePeriod 匹配正文首个“时间 ~ 时间”或“版本更新后 ~ 时间”的转义时间标签。
func noticePeriod(body string, location *time.Location, start, end int64) (int64, int64) {
	text := html.UnescapeString(stripNoticeTags(body))
	matches := noticeTimeTag.FindAllStringSubmatchIndex(text, -1)
	for i, match := range matches {
		before := 0
		if i > 0 {
			before = matches[i-1][1]
		}
		between := strings.TrimSpace(stripNoticeTags(text[before:match[0]]))
		if !strings.HasSuffix(between, "~") {
			continue
		}
		parsedEnd, ok := noticeTime(text[match[2]:match[3]], "2006/01/02 15:04", location)
		if !ok {
			continue
		}
		if i > 0 && between == "~" {
			previous := matches[i-1]
			if parsedStart, ok := noticeTime(text[previous[2]:previous[3]], "2006/01/02 15:04", location); ok {
				start = parsedStart
			}
		}
		return start, parsedEnd
	}
	return start, end
}

// noticeSections 去掉重复的表格，保留“〓标题〓”下的纯文本、正文图片与时间标签内容。
func noticeSections(body string, images map[string]string) []NoticeSection {
	text := noticeTables.ReplaceAllString(body, "")
	text = noticeImages.ReplaceAllStringFunc(text, func(tag string) string {
		match := noticeImageSource.FindStringSubmatch(tag)
		if len(match) != 2 {
			return ""
		}
		return "\n\x01" + match[1] + "\n"
	})
	text = noticeLineEnds.ReplaceAllString(text, "\n")
	text = html.UnescapeString(stripNoticeTags(text))
	text = noticeTimeTag.ReplaceAllString(text, "$1")
	text = stripNoticeTags(text)
	sections := []NoticeSection{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "〓") && strings.HasSuffix(line, "〓") && len(line) >= len("〓〓") {
			heading := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "〓"), "〓"))
			sections = append(sections, NoticeSection{Heading: heading, Lines: []string{}, Images: []string{}})
			continue
		}
		if len(sections) == 0 {
			sections = append(sections, NoticeSection{Lines: []string{}, Images: []string{}})
		}
		section := &sections[len(sections)-1]
		if address, ok := strings.CutPrefix(line, "\x01"); ok {
			if name, ok := noticeImage(address); ok {
				images[name] = address
				section.Images = append(section.Images, name)
			}
		} else {
			section.Lines = append(section.Lines, strings.Join(strings.Fields(line), " "))
		}
	}
	result := make([]NoticeSection, 0, len(sections))
	for _, section := range sections {
		if len(section.Lines) != 0 || len(section.Images) != 0 {
			result = append(result, section)
		}
	}
	return result
}

// noticeImage 只接受官方静态图片的普通文件名，缓存路径不会拼入远端目录或用户输入。
func noticeImage(address string) (string, bool) {
	parsed, err := url.Parse(address)
	if err != nil || !allowedNoticeURL(parsed) {
		return "", false
	}
	name := path.Base(parsed.Path)
	return name, noticeImageName.MatchString(name)
}

// stripNoticeTags 按上游顺序移除真实标签，稍后解码的转义时间标签仍可被识别。
func stripNoticeTags(text string) string {
	var result strings.Builder
	inside := false
	for _, char := range text {
		switch {
		case char == '<':
			inside = true
		case char == '>' && inside:
			inside = false
		case !inside:
			result.WriteRune(char)
		}
	}
	return result.String()
}

// noticePlainText 规范标题中的 HTML 实体与连续空白，向页面交付纯文本。
func noticePlainText(text string) string {
	return strings.Join(strings.Fields(html.UnescapeString(stripNoticeTags(text))), " ")
}
