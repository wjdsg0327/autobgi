package Notice

import (
	"auto-bgi/config"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	goldmarkAst "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extensionAst "github.com/yuin/goldmark/extension/ast"
	goldmarkText "github.com/yuin/goldmark/text"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// NoticeRuntimeStatus 保存通知模板需要读取的运行状态快照。
type NoticeRuntimeStatus struct {
	Group         string
	Route         string
	JSScript      string
	JSProgress    string // 脚本进度保留日志中的原始文案。
	ExpectedToEnd string
	Progress      string
}

// NoticeTemplateContext 保存一次通知渲染时可以插入模板的动态参数。
type NoticeTemplateContext struct {
	Time          string `json:"time"`
	Log           string `json:"log"`
	Group         string `json:"group"`
	Route         string `json:"route"`
	JSScript      string `json:"jsScript"`
	JSProgress    string `json:"jsProgress"` // 脚本进度供编辑器预览和通知模板共同使用。
	ExpectedToEnd string `json:"expectedToEnd"`
	Progress      string `json:"progress"`
}

// noticeRuntimeStatusProvider 由 bgiStatus 注册，避免 Notice 与 bgiStatus 形成循环依赖。
var (
	noticeRuntimeStatusMu       sync.RWMutex
	noticeRuntimeStatusProvider func() NoticeRuntimeStatus
)

// SetNoticeRuntimeStatusProvider 注册当前运行状态读取函数。
func SetNoticeRuntimeStatusProvider(provider func() NoticeRuntimeStatus) {
	noticeRuntimeStatusMu.Lock()
	defer noticeRuntimeStatusMu.Unlock()
	noticeRuntimeStatusProvider = provider
}

// currentNoticeRuntimeStatus 读取状态提供者，未注册时返回空快照。
func currentNoticeRuntimeStatus() NoticeRuntimeStatus {
	noticeRuntimeStatusMu.RLock()
	provider := noticeRuntimeStatusProvider
	noticeRuntimeStatusMu.RUnlock()
	if provider == nil {
		return NoticeRuntimeStatus{}
	}
	return provider()
}

// BuildNoticeTemplateContext 构造通知模板的动态参数上下文。
func BuildNoticeTemplateContext(logText string, now time.Time) NoticeTemplateContext {
	status := currentNoticeRuntimeStatus()
	group := strings.TrimSpace(status.Group)
	if group == "" {
		group = strings.TrimSpace(config.Cfg.Account.GouLangGroupName)
	}
	return NoticeTemplateContext{
		Time:          now.Format("2006-01-02 15:04:05"),
		Log:           noticeValueOrEmpty(noticeLogValue(logText)),
		Group:         noticeValueOrEmpty(group),
		Route:         noticeValueOrEmpty(status.Route),
		JSScript:      noticeValueOrEmpty(status.JSScript),
		JSProgress:    noticeValueOrEmpty(status.JSProgress), // 未产生脚本进度时沿用“暂无”。
		ExpectedToEnd: noticeValueOrEmpty(status.ExpectedToEnd),
		Progress:      noticeValueOrEmpty(status.Progress),
	}
}

// noticeValueOrEmpty 将缺失运行值统一显示为用户可识别的“暂无”。
func noticeValueOrEmpty(value string) string {
	if strings.TrimSpace(value) == "" {
		return "暂无"
	}
	return value
}

// noticeLogValue 从日志自动化生成的复合通知中提取真正的日志内容。
// 例如“⚠️通知：💗111💗\n时间...\n配置组...”只保留“💗111💗”。
func noticeLogValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	firstLine := strings.SplitN(trimmed, "\n", 2)[0]
	for _, prefix := range []string{"⚠️通知：", "⚠️通知:", "⚠通知：", "⚠通知:"} {
		if strings.HasPrefix(firstLine, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(firstLine, prefix))
		}
	}
	return trimmed
}

// ValidateNoticeTemplate 校验配置页提交的统一通知模板。
func ValidateNoticeTemplate(template config.NoticeTemplate) error {
	if !template.Enabled || strings.TrimSpace(template.Markdown) == "" {
		return nil
	}
	if err := validateNoticeMarkdown(template.Markdown); err != nil {
		return err
	}
	templateType := strings.ToLower(strings.TrimSpace(template.Type))
	if templateType != "text" && templateType != "image" {
		return fmt.Errorf("通知模板类型必须是 text 或 image")
	}
	if template.TextColor != "" {
		if _, err := parseNoticeColor(template.TextColor); err != nil {
			return err
		}
	}
	if template.FontSize != 0 && (template.FontSize < minNoticeFontSize || template.FontSize > maxNoticeFontSize) {
		return fmt.Errorf("图片模板字号必须在 %d 到 %d 之间", minNoticeFontSize, maxNoticeFontSize)
	}
	if position := strings.TrimSpace(template.TextPosition); position != "" && normalizeNoticePosition(position) != position {
		return fmt.Errorf("图片模板文字位置无效: %s", template.TextPosition)
	}
	if strings.TrimSpace(template.BackgroundImage) != "" {
		if _, err := resolveNoticeBackgroundPath(template.BackgroundImage); err != nil {
			return err
		}
	}
	return nil
}

// isNoticeTemplateEnabled 判断当前模板是否足以改变旧版通知行为。
func isNoticeTemplateEnabled(template config.NoticeTemplate) bool {
	if !template.Enabled || strings.TrimSpace(template.Markdown) == "" {
		return false
	}
	if validateNoticeMarkdown(template.Markdown) != nil {
		return false
	}
	templateType := strings.ToLower(strings.TrimSpace(template.Type))
	return templateType == "text" || templateType == "image"
}

// renderNoticeTemplateMarkdown 只替换已约定的模板占位符，未知占位符保持原样。
func renderNoticeTemplateMarkdown(markdown string, context NoticeTemplateContext) string {
	replacements := map[string]string{
		"{{时间}}":            context.Time,
		"{{日志}}":            context.Log,
		"{{配置组}}":           context.Group,
		"{{正在运行路线}}":        context.Route,
		"{{正在运行js脚本}}":      context.JSScript,
		"{{jsProgress}}":    context.JSProgress, // 脚本进度使用固定英文变量名。
		"{{ExpectedToEnd}}": context.ExpectedToEnd,
		"{{进度条}}":           context.Progress,
	}
	result := markdown
	for placeholder, value := range replacements {
		result = strings.ReplaceAll(result, placeholder, value)
	}
	return result
}

// QQTemplateRenderResult 保存统一 QQBot 模板渲染结果和临时图片路径。
type QQTemplateRenderResult struct {
	Enabled   bool
	Text      string
	ImagePath string
	Truncated bool
}

// RenderQQTemplate 统一渲染 QQBot 的文字或图片模板，发送入口只负责选择目标。
func RenderQQTemplate(context NoticeTemplateContext) (QQTemplateRenderResult, error) {
	if !isNoticeTemplateEnabled(config.Cfg.Notice.Template) {
		return QQTemplateRenderResult{}, nil
	}
	if strings.TrimSpace(context.Time) == "" {
		context.Time = time.Now().Format("2006-01-02 15:04:05")
	}
	context.Log = noticeValueOrEmpty(context.Log)
	context.Group = noticeValueOrEmpty(context.Group)
	context.Route = noticeValueOrEmpty(context.Route)
	context.JSScript = noticeValueOrEmpty(context.JSScript)
	// 直接传入上下文时也统一补齐脚本进度的空值。
	context.JSProgress = noticeValueOrEmpty(context.JSProgress)
	context.ExpectedToEnd = noticeValueOrEmpty(context.ExpectedToEnd)
	context.Progress = noticeValueOrEmpty(context.Progress)
	renderedText := renderNoticeTemplateMarkdown(config.Cfg.Notice.Template.Markdown, context)
	limitedText := truncateNoticeRenderedText(renderedText)
	result := QQTemplateRenderResult{
		Enabled:   true,
		Text:      limitedText,
		Truncated: limitedText != renderedText,
	}
	if strings.EqualFold(config.Cfg.Notice.Template.Type, "image") {
		imagePath, err := renderNoticeImageToTemp(config.Cfg.Notice.Template, result.Text)
		if err != nil {
			return result, err
		}
		result.ImagePath = imagePath
	}
	return result, nil
}

// noticeRenderLine 描述图片模板中的一行文本和对应的视觉样式。
type noticeRenderLine struct {
	Text     string
	Segments []noticeInlineSegment
	Size     float64
	Color    color.RGBA
}

// noticeInlineSegment 保存一段文字的 Markdown 行内样式。
type noticeInlineSegment struct {
	Text           string
	Bold           bool
	Italic         bool
	Underline      bool
	Code           bool
	Strike         bool
	ProgressFilled bool
	ProgressEmpty  bool
}

// noticeInlineResult 保存 Markdown 行内节点转换后的文本和基础样式。
type noticeInlineResult struct {
	Text     string
	Segments []noticeInlineSegment
	Bold     bool
	Italic   bool
	Code     bool
	Strike   bool
}

// mergeNoticeInlineResult 合并多个行内节点，保留文本和样式标记。
func mergeNoticeInlineResult(left, right noticeInlineResult) noticeInlineResult {
	return noticeInlineResult{
		Text:     left.Text + right.Text,
		Segments: append(append([]noticeInlineSegment{}, left.Segments...), right.Segments...),
		Bold:     left.Bold || right.Bold,
		Italic:   left.Italic || right.Italic,
		Code:     left.Code || right.Code,
		Strike:   left.Strike || right.Strike,
	}
}

// QQBot 原生 Markdown 使用双下划线表示下划线加粗，这里用私有标记交给图片绘制器处理。
const noticeUnderlineStart = "\uE000"
const noticeUnderlineEnd = "\uE001"

// preprocessQQMarkdown 将 QQBot 专用的双下划线语法转换为内部标记。
func preprocessQQMarkdown(markdown string) string {
	pattern := regexp.MustCompile("(?s)__([^_\n]+?)__")
	return pattern.ReplaceAllString(markdown, noticeUnderlineStart+"$1"+noticeUnderlineEnd)
}

// renderNoticeTextInline 将普通文本、QQBot 下划线和进度条 Emoji 拆成带样式的行内节点。
func renderNoticeTextInline(value string) noticeInlineResult {
	result := noticeInlineResult{Text: value}
	remaining := value
	plainStart := 0
	flushPlain := func(end int) {
		if end > plainStart {
			result.Segments = append(result.Segments, noticeInlineSegment{Text: remaining[plainStart:end]})
		}
	}
	for len(remaining) > 0 {
		if strings.HasPrefix(remaining, noticeUnderlineStart) {
			flushPlain(0)
			remaining = remaining[len(noticeUnderlineStart):]
			end := strings.Index(remaining, noticeUnderlineEnd)
			if end < 0 {
				result.Segments = append(result.Segments, noticeInlineSegment{Text: remaining, Bold: true, Underline: true})
				break
			}
			result.Segments = append(result.Segments, noticeInlineSegment{Text: remaining[:end], Bold: true, Underline: true})
			remaining = remaining[end+len(noticeUnderlineEnd):]
			plainStart = 0
			continue
		}
		if strings.HasPrefix(remaining, "🟩") || strings.HasPrefix(remaining, "⬜") {
			flushPlain(0)
			filled := strings.HasPrefix(remaining, "🟩")
			segment := noticeInlineSegment{Text: string([]rune(remaining)[0])}
			if filled {
				segment.ProgressFilled = true
			} else {
				segment.ProgressEmpty = true
			}
			result.Segments = append(result.Segments, segment)
			remaining = remaining[len([]byte(segment.Text)):]
			plainStart = 0
			continue
		}
		if plainStart == 0 {
			if !strings.Contains(remaining, noticeUnderlineStart) && !strings.Contains(remaining, "🟩") && !strings.Contains(remaining, "⬜") {
				result.Segments = append(result.Segments, noticeInlineSegment{Text: remaining})
				break
			}
		}
		next := len(remaining)
		for _, marker := range []string{noticeUnderlineStart, "🟩", "⬜"} {
			if index := strings.Index(remaining[plainStart:], marker); index >= 0 && plainStart+index < next {
				next = plainStart + index
			}
		}
		if next == len(remaining) {
			flushPlain(next)
			break
		}
		flushPlain(next)
		remaining = remaining[next:]
		plainStart = 0
	}
	if len(result.Segments) == 0 {
		result.Segments = []noticeInlineSegment{{Text: value}}
	}
	return result
}

// renderNoticeInlineNode 使用 Goldmark AST 读取常用 Markdown 行内语法。
func renderNoticeInlineNode(node goldmarkAst.Node, source []byte) noticeInlineResult {
	switch current := node.(type) {
	case *goldmarkAst.Text:
		result := renderNoticeTextInline(string(current.Text(source)))
		if current.SoftLineBreak() || current.HardLineBreak() {
			result.Text += "\n"
			if len(result.Segments) == 0 {
				result.Segments = []noticeInlineSegment{{Text: "\n"}}
			} else {
				result.Segments[len(result.Segments)-1].Text += "\n"
			}
		}
		return result
	case *goldmarkAst.String:
		return renderNoticeTextInline(string(current.Text(source)))
	case *goldmarkAst.CodeSpan:
		result := renderNoticeInlineChildren(current, source)
		for index := range result.Segments {
			result.Segments[index].Code = true
		}
		result.Code = true
		return result
	case *goldmarkAst.Emphasis:
		result := renderNoticeInlineChildren(current, source)
		if current.Level >= 2 {
			result.Bold = true
			for index := range result.Segments {
				result.Segments[index].Bold = true
			}
		} else {
			result.Italic = true
			for index := range result.Segments {
				result.Segments[index].Italic = true
			}
		}
		return result
	case *extensionAst.Strikethrough:
		result := renderNoticeInlineChildren(current, source)
		result.Strike = true
		for index := range result.Segments {
			result.Segments[index].Strike = true
		}
		return result
	case *extensionAst.TaskCheckBox:
		if current.IsChecked {
			return noticeInlineResult{Text: "☑ ", Segments: []noticeInlineSegment{{Text: "☑ "}}}
		}
		return noticeInlineResult{Text: "☐ ", Segments: []noticeInlineSegment{{Text: "☐ "}}}
	case *goldmarkAst.Link:
		return renderNoticeInlineChildren(current, source)
	case *goldmarkAst.Image:
		result := renderNoticeInlineChildren(current, source)
		if strings.TrimSpace(result.Text) == "" {
			result.Text = "图片"
		}
		dimensionPattern := regexp.MustCompile(`\s+#(\d+)px\s+#(\d+)px\s*$`)
		dimensions := dimensionPattern.FindStringSubmatch(result.Text)
		if len(dimensions) == 3 {
			result.Text = dimensionPattern.ReplaceAllString(result.Text, "") + " " + dimensions[1] + "×" + dimensions[2]
		}
		result.Text = "[图片: " + result.Text + "]"
		result.Segments = []noticeInlineSegment{{Text: result.Text}}
		return result
	case *goldmarkAst.AutoLink:
		return noticeInlineResult{Text: string(current.URL(source)), Segments: []noticeInlineSegment{{Text: string(current.URL(source))}}}
	default:
		return renderNoticeInlineChildren(node, source)
	}
}

// renderNoticeInlineChildren 递归拼接一个行内节点的子节点文本。
func renderNoticeInlineChildren(node goldmarkAst.Node, source []byte) noticeInlineResult {
	result := noticeInlineResult{}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		result = mergeNoticeInlineResult(result, renderNoticeInlineNode(child, source))
	}
	return result
}

// appendNoticeInlineLine 将行内结果拆成带样式的图片文字行。
func appendNoticeInlineLine(lines *[]noticeRenderLine, result noticeInlineResult, size float64, colorValue color.RGBA, prefix string) {
	segments := append([]noticeInlineSegment{}, result.Segments...)
	if len(segments) == 0 {
		segments = []noticeInlineSegment{{Text: result.Text, Bold: result.Bold, Italic: result.Italic, Code: result.Code, Strike: result.Strike}}
	}
	current := make([]noticeInlineSegment, 0)
	firstLine := true
	emit := func() {
		linePrefix := ""
		if firstLine {
			linePrefix = prefix
		}
		copySegments := append([]noticeInlineSegment{}, current...)
		if linePrefix != "" {
			copySegments = append([]noticeInlineSegment{{Text: linePrefix}}, copySegments...)
		}
		lineText := ""
		for _, segment := range copySegments {
			lineText += segment.Text
		}
		*lines = append(*lines, noticeRenderLine{Text: lineText, Segments: copySegments, Size: size, Color: colorValue})
		current = make([]noticeInlineSegment, 0)
		firstLine = false
	}
	for _, segment := range segments {
		parts := strings.Split(segment.Text, "\n")
		for index, part := range parts {
			if part != "" {
				current = append(current, noticeInlineSegment{Text: part, Bold: segment.Bold, Italic: segment.Italic, Code: segment.Code, Strike: segment.Strike, Underline: segment.Underline, ProgressFilled: segment.ProgressFilled, ProgressEmpty: segment.ProgressEmpty})
			}
			if index < len(parts)-1 {
				emit()
			}
		}
	}
	if len(current) > 0 || firstLine {
		emit()
	}
}

// appendNoticeCodeLines 将围栏代码块和缩进代码块按等宽风格绘制。
func appendNoticeCodeLines(lines *[]noticeRenderLine, node goldmarkAst.Node, source []byte, textColor color.RGBA) {
	segments := node.Lines()
	if segments == nil || segments.Len() == 0 {
		*lines = append(*lines, noticeRenderLine{Text: "  ", Segments: []noticeInlineSegment{{Text: "  ", Code: true}}, Size: 18, Color: textColor})
		return
	}
	for index := 0; index < segments.Len(); index++ {
		segment := segments.At(index)
		value := strings.TrimRight(string(segment.Value(source)), "\r\n")
		*lines = append(*lines, noticeRenderLine{Text: "  " + value, Segments: []noticeInlineSegment{{Text: "  " + value, Code: true}}, Size: 18, Color: color.RGBA{R: 220, G: 220, B: 220, A: 255}})
	}
}

// appendNoticeTableRow 将 GFM 表格行绘制为分隔清晰的文本行。
func appendNoticeTableRow(lines *[]noticeRenderLine, node goldmarkAst.Node, source []byte, textColor color.RGBA, header bool) {
	cells := make([]string, 0)
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		cell, ok := child.(*extensionAst.TableCell)
		if !ok {
			continue
		}
		result := renderNoticeInlineChildren(cell, source)
		cells = append(cells, strings.TrimSpace(result.Text))
	}
	if len(cells) == 0 {
		return
	}
	size := 20.0
	if header {
		size = 23
	}
	*lines = append(*lines, noticeRenderLine{Text: "│ " + strings.Join(cells, " │ ") + " │", Size: size, Color: textColor})
}

// appendNoticeList 将有序、无序和嵌套任务列表转换为带缩进的图片文字。
func appendNoticeList(lines *[]noticeRenderLine, list *goldmarkAst.List, source []byte, textColor color.RGBA, indent string) {
	index := 0
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		item, ok := child.(*goldmarkAst.ListItem)
		if !ok {
			continue
		}
		index++
		marker := "• "
		if list.IsOrdered() {
			marker = fmt.Sprintf("%d. ", list.Start+index-1)
		}
		firstBlock := true
		for block := item.FirstChild(); block != nil; block = block.NextSibling() {
			switch current := block.(type) {
			case *goldmarkAst.Paragraph, *goldmarkAst.TextBlock:
				prefix := indent + marker
				if !firstBlock {
					prefix = indent + strings.Repeat(" ", len([]rune(marker)))
				}
				appendNoticeInlineLine(lines, renderNoticeInlineChildren(current, source), 21, textColor, prefix)
			case *goldmarkAst.List:
				appendNoticeList(lines, current, source, textColor, indent+"  ")
			default:
				appendNoticeBlockNode(lines, block, source, textColor, indent+"  ")
			}
			firstBlock = false
		}
	}
}

// appendNoticeBlockNode 递归处理 Goldmark 的块级 Markdown 节点。
func appendNoticeBlockNode(lines *[]noticeRenderLine, node goldmarkAst.Node, source []byte, textColor color.RGBA, prefix string) {
	switch current := node.(type) {
	case *goldmarkAst.Document:
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			appendNoticeBlockNode(lines, child, source, textColor, prefix)
		}
	case *goldmarkAst.Heading:
		size := 34 - float64(current.Level*2)
		appendNoticeInlineLine(lines, renderNoticeInlineChildren(current, source), size, textColor, prefix)
	case *goldmarkAst.Paragraph, *goldmarkAst.TextBlock:
		appendNoticeInlineLine(lines, renderNoticeInlineChildren(current, source), 22, textColor, prefix)
	case *goldmarkAst.FencedCodeBlock, *goldmarkAst.CodeBlock:
		appendNoticeCodeLines(lines, current, source, textColor)
	case *goldmarkAst.Blockquote:
		before := len(*lines)
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			appendNoticeBlockNode(lines, child, source, textColor, prefix+"│ ")
		}
		if len(*lines) == before {
			*lines = append(*lines, noticeRenderLine{Text: prefix + "│", Size: 22, Color: textColor})
		}
	case *goldmarkAst.List:
		appendNoticeList(lines, current, source, textColor, prefix)
	case *goldmarkAst.ThematicBreak:
		*lines = append(*lines, noticeRenderLine{Text: prefix + "────────────────────", Size: 18, Color: textColor})
	case *extensionAst.Table:
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			appendNoticeBlockNode(lines, child, source, textColor, prefix)
		}
	case *extensionAst.TableHeader:
		appendNoticeTableRow(lines, current, source, textColor, true)
	case *extensionAst.TableRow:
		appendNoticeTableRow(lines, current, source, textColor, false)
	case *extensionAst.TableCell:
		appendNoticeInlineLine(lines, renderNoticeInlineChildren(current, source), 20, textColor, prefix)
	default:
		if node.HasChildren() {
			for child := node.FirstChild(); child != nil; child = child.NextSibling() {
				appendNoticeBlockNode(lines, child, source, textColor, prefix)
			}
		}
	}
}

// markdownToNoticeLines 使用 Goldmark GFM 解析器生成图片模板文字行。
func markdownToNoticeLines(markdown string, textColor color.RGBA, fontSize int) []noticeRenderLine {
	source := []byte(preprocessQQMarkdown(strings.ReplaceAll(markdown, "\r\n", "\n")))
	document := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(goldmarkText.NewReader(source))
	lines := make([]noticeRenderLine, 0)
	appendNoticeBlockNode(&lines, document, source, textColor, "")
	baseSize := noticeFontSize(fontSize)
	scale := baseSize / float64(defaultNoticeFontSize)
	for index := range lines {
		lines[index].Size *= scale
	}
	if len(lines) == 0 {
		lines = append(lines, noticeRenderLine{Text: "暂无", Size: 22, Color: textColor})
	}
	return lines
}

// noticeFontLoader 按字号缓存字体，减少长通知图片的重复解析开销。
type noticeFontLoader struct {
	fonts  map[float64]font.Face
	closes []func()
}

// newNoticeFontLoader 创建字体加载器，并预先确认中文字体可读取。
func newNoticeFontLoader() (*noticeFontLoader, error) {
	if _, err := readNoticeFontBytes(); err != nil {
		return nil, err
	}
	return &noticeFontLoader{fonts: make(map[float64]font.Face), closes: make([]func(), 0)}, nil
}

// noticeFontBytesCache 缓存字体字节，避免每种字号重复读取磁盘文件。
var (
	noticeFontBytesOnce sync.Once
	noticeFontBytes     []byte
	noticeFontBytesErr  error
)

// readNoticeFontBytes 依次尝试项目字体和 Windows 中文字体，保证服务端能绘制中文。
func readNoticeFontBytes() ([]byte, error) {
	noticeFontBytesOnce.Do(func() {
		candidates := []string{
			filepath.Join("abgiSSE", "abgiFont", "HYW.ttf"),
			filepath.Join(config.Cfg.BasePath, "abgiSSE", "abgiFont", "HYW.ttf"),
			filepath.Join(os.Getenv("WINDIR"), "Fonts", "msyh.ttc"),
		}
		for _, candidate := range candidates {
			if strings.TrimSpace(candidate) == "" {
				continue
			}
			if data, err := os.ReadFile(candidate); err == nil {
				noticeFontBytes = data
				return
			}
		}
		noticeFontBytesErr = errors.New("找不到通知图片字体，请检查 abgiSSE/abgiFont/HYW.ttf")
	})
	return noticeFontBytes, noticeFontBytesErr
}

// face 返回指定字号的字体对象，并由调用方统一释放。
func (loader *noticeFontLoader) face(size float64) (font.Face, error) {
	if face, ok := loader.fonts[size]; ok {
		return face, nil
	}
	fontBytes, err := readNoticeFontBytes()
	if err != nil {
		return nil, err
	}
	parsed, collectionErr := opentype.ParseCollection(fontBytes)
	var truetypeFont *opentype.Font
	if collectionErr == nil {
		truetypeFont, err = parsed.Font(0)
	} else {
		truetypeFont, err = opentype.Parse(fontBytes)
	}
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(truetypeFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	loader.fonts[size] = face
	if closer, ok := face.(interface{ Close() error }); ok {
		loader.closes = append(loader.closes, func() { _ = closer.Close() })
	}
	return face, nil
}

// close 释放字体缓存占用的资源。
func (loader *noticeFontLoader) close() {
	for _, closer := range loader.closes {
		closer()
	}
}

// wrapNoticeText 按字体实际宽度拆分中英文混排文本，避免图片文字超出背景边界。
func wrapNoticeText(text string, face font.Face, maxWidth int) []string {
	if text == "" {
		return []string{""}
	}
	result := make([]string, 0)
	current := []rune{}
	for _, char := range []rune(text) {
		candidate := string(append(append([]rune{}, current...), char))
		if len(current) > 0 && font.MeasureString(face, candidate).Round() > maxWidth {
			result = append(result, string(current))
			current = []rune{char}
		} else {
			current = append(current, char)
		}
	}
	if len(current) > 0 {
		result = append(result, string(current))
	}
	return result
}

// noticeSegmentSize 根据 Markdown 行内样式选择绘制字号。
func noticeSegmentSize(baseSize float64, segment noticeInlineSegment) float64 {
	if segment.Code {
		return 18
	}
	if segment.Bold {
		return baseSize + 1.5
	}
	return baseSize
}

// noticeSegmentColor 为代码片段使用更醒目的颜色，普通文本继续使用模板颜色。
func noticeSegmentColor(lineColor color.RGBA, segment noticeInlineSegment) color.RGBA {
	if segment.Code {
		return color.RGBA{R: 255, G: 224, B: 145, A: 255}
	}
	return lineColor
}

// noticeSegmentWidth 计算一段行内文本的实际宽度。
func noticeSegmentWidth(loader *noticeFontLoader, baseSize float64, segment noticeInlineSegment) (int, error) {
	if segment.ProgressFilled || segment.ProgressEmpty {
		return int(math.Round(noticeSegmentSize(baseSize, segment))), nil
	}
	face, err := loader.face(noticeSegmentSize(baseSize, segment))
	if err != nil {
		return 0, err
	}
	return font.MeasureString(face, segment.Text).Round(), nil
}

// wrapNoticeRenderLine 按行内 Markdown 样式分片换行，避免粗体或代码片段破坏布局。
func wrapNoticeRenderLine(loader *noticeFontLoader, line noticeRenderLine, maxWidth int) ([]noticeRenderLine, error) {
	segments := append([]noticeInlineSegment{}, line.Segments...)
	if len(segments) == 0 {
		segments = []noticeInlineSegment{{Text: line.Text}}
	}
	result := make([]noticeRenderLine, 0)
	current := make([]noticeInlineSegment, 0)
	currentWidth := 0
	flush := func() {
		lineText := ""
		for _, segment := range current {
			lineText += segment.Text
		}
		result = append(result, noticeRenderLine{Text: lineText, Segments: append([]noticeInlineSegment{}, current...), Size: line.Size, Color: line.Color})
		current = make([]noticeInlineSegment, 0)
		currentWidth = 0
	}
	for _, segment := range segments {
		for _, char := range []rune(segment.Text) {
			unit := noticeInlineSegment{Text: string(char), Bold: segment.Bold, Italic: segment.Italic, Code: segment.Code, Strike: segment.Strike, Underline: segment.Underline, ProgressFilled: segment.ProgressFilled, ProgressEmpty: segment.ProgressEmpty}
			unitWidth, err := noticeSegmentWidth(loader, line.Size, unit)
			if err != nil {
				return nil, err
			}
			if currentWidth > 0 && currentWidth+unitWidth > maxWidth {
				flush()
			}
			current = append(current, unit)
			currentWidth += unitWidth
		}
	}
	if len(current) > 0 || len(result) == 0 {
		flush()
	}
	return result, nil
}

// parseNoticeColor 解析用户选择的十六进制文字颜色。
func parseNoticeColor(value string) (color.RGBA, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(value, "#"))
	if raw == "" {
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}, nil
	}
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return color.RGBA{}, fmt.Errorf("文字颜色必须是六位十六进制颜色")
	}
	var channels [3]uint8
	for index := range channels {
		part := raw[index*2 : index*2+2]
		parsed, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			return color.RGBA{}, fmt.Errorf("文字颜色格式无效: %s", value)
		}
		channels[index] = uint8(parsed)
	}
	return color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: 255}, nil
}

// normalizeNoticePosition 将图片模板文字位置限制为九宫格位置。
func normalizeNoticePosition(value string) string {
	position := strings.ToLower(strings.TrimSpace(value))
	switch position {
	case "top-left", "top-center", "top-right", "center-left", "center", "center-right", "bottom-left", "bottom-center", "bottom-right":
		return position
	default:
		return "top-left"
	}
}

// noticePositionParts 将九宫格位置拆分为水平和垂直对齐方式。
func noticePositionParts(value string) (string, string) {
	position := normalizeNoticePosition(value)
	if position == "center" {
		return "center", "center"
	}
	parts := strings.SplitN(position, "-", 2)
	if len(parts) != 2 {
		return "left", "top"
	}
	return parts[1], parts[0]
}

// resolveNoticeBackgroundPath 将配置中的图片路径限制在 img 目录内，防止路径穿越。
func resolveNoticeBackgroundPath(value string) (string, error) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return "", errors.New("图片模板缺少背景图")
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(raw, "/img/") {
		raw = strings.TrimPrefix(raw, "/")
	}
	if !strings.HasPrefix(raw, "img/") {
		raw = filepath.ToSlash(filepath.Join("img", raw))
	}
	root, err := filepath.Abs("img")
	if err != nil {
		return "", err
	}
	candidate, err := filepath.Abs(filepath.FromSlash(raw))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", errors.New("图片模板背景图路径必须位于 img 目录内")
	}
	return candidate, nil
}

// drawNoticeProgressBlock 绘制进度条 Emoji，避免字体不包含彩色 Emoji 时出现方框。
func drawNoticeProgressBlock(canvas *image.RGBA, x, baseline, size int, filled bool) {
	if size < 8 {
		size = 8
	}
	side := size - 3
	if side < 5 {
		side = 5
	}
	top := baseline - size + 2
	value := color.RGBA{R: 232, G: 235, B: 240, A: 255}
	if filled {
		value = color.RGBA{R: 56, G: 190, B: 92, A: 255}
	}
	draw.Draw(canvas, image.Rect(x, top, x+side, top+side), image.NewUniform(value), image.Point{}, draw.Src)
	if !filled {
		border := color.RGBA{R: 160, G: 170, B: 180, A: 255}
		for offset := 0; offset < side; offset++ {
			canvas.Set(x+offset, top, border)
			canvas.Set(x+offset, top+side-1, border)
			canvas.Set(x, top+offset, border)
			canvas.Set(x+side-1, top+offset, border)
		}
	}
}

// drawNoticeStrike 绘制删除线，补足 Markdown 删除线的视觉效果。
func drawNoticeStrike(canvas *image.RGBA, x, y, width int, value color.RGBA) {
	for offset := 0; offset < width; offset++ {
		canvas.Set(x+offset, y, value)
	}
}

// renderNoticeImageToTemp 将已替换变量的 Markdown 绘制到背景图并保存临时 PNG。
func renderNoticeImageToTemp(template config.NoticeTemplate, markdown string) (string, error) {
	if err := validateNoticeMarkdown(markdown); err != nil {
		return "", err
	}
	if !acquireNoticeRenderSlot() {
		return "", ErrNoticeTemplateBusy
	}
	defer releaseNoticeRenderSlot()
	backgroundPath, err := resolveNoticeBackgroundPath(template.BackgroundImage)
	if err != nil {
		return "", err
	}
	file, err := os.Open(backgroundPath)
	if err != nil {
		return "", fmt.Errorf("读取通知背景图失败: %w", err)
	}
	defer file.Close()
	background, _, err := image.Decode(file)
	if err != nil {
		return "", fmt.Errorf("解析通知背景图失败: %w", err)
	}
	backgroundWidth := background.Bounds().Dx()
	backgroundHeight := background.Bounds().Dy()
	backgroundPixels := int64(backgroundWidth) * int64(backgroundHeight)
	if backgroundWidth <= 0 || backgroundHeight <= 0 || backgroundWidth > maxNoticeImageWidth || backgroundHeight > maxNoticeImageHeight || backgroundPixels > maxNoticeImagePixels {
		return "", fmt.Errorf("通知背景图尺寸超出限制，最大为 %d×%d", maxNoticeImageWidth, maxNoticeImageHeight)
	}
	textColor, err := parseNoticeColor(template.TextColor)
	if err != nil {
		return "", err
	}
	loader, err := newNoticeFontLoader()
	if err != nil {
		return "", err
	}
	defer loader.close()

	padding := 56
	maxWidth := background.Bounds().Dx() - padding*2
	if maxWidth < 120 {
		return "", errors.New("通知背景图宽度太小，无法放置文字")
	}
	lines := markdownToNoticeLines(markdown, textColor, template.FontSize)
	type laidOutLine struct {
		segments []noticeInlineSegment
		color    color.RGBA
		size     float64
		width    int
		height   int
	}
	layout := make([]laidOutLine, 0)
	totalHeight := padding
	for _, line := range lines {
		wrapped, wrapErr := wrapNoticeRenderLine(loader, line, maxWidth)
		if wrapErr != nil {
			return "", wrapErr
		}
		for _, piece := range wrapped {
			widthValue := 0
			heightValue := 24
			for _, segment := range piece.Segments {
				segmentWidth, widthErr := noticeSegmentWidth(loader, piece.Size, segment)
				if widthErr != nil {
					return "", widthErr
				}
				widthValue += segmentWidth
				face, faceErr := loader.face(noticeSegmentSize(piece.Size, segment))
				if faceErr != nil {
					return "", faceErr
				}
				if metricsHeight := face.Metrics().Height.Round(); metricsHeight > heightValue {
					heightValue = metricsHeight
				}
			}
			layout = append(layout, laidOutLine{segments: piece.Segments, color: piece.Color, size: piece.Size, width: widthValue, height: heightValue})
			totalHeight += heightValue + 8
		}
	}
	totalHeight += padding
	width := background.Bounds().Dx()
	height := background.Bounds().Dy()
	if totalHeight > height {
		height = totalHeight
	}
	if height > maxNoticeImageHeight || int64(width)*int64(height) > maxNoticeOutputPixels {
		return "", fmt.Errorf("通知图片内容过长，最大输出高度为 %d", maxNoticeImageHeight)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), background, background.Bounds().Min, draw.Src)
	if height > background.Bounds().Dy() {
		bottomColor := background.At(background.Bounds().Min.X, background.Bounds().Max.Y-1)
		extra := image.Rect(0, background.Bounds().Dy(), width, height)
		draw.Draw(canvas, extra, image.NewUniform(bottomColor), image.Point{}, draw.Src)
	}

	horizontal, vertical := noticePositionParts(template.TextPosition)
	contentHeight := totalHeight - padding*2
	startY := padding
	if vertical == "center" {
		startY = (height - contentHeight) / 2
	} else if vertical == "bottom" {
		startY = height - padding - contentHeight
	}
	startY += template.TextOffsetY
	if startY < 0 {
		startY = 0
	}
	currentY := startY
	for _, line := range layout {
		x := padding
		if horizontal == "center" {
			x = (width - line.width) / 2
		} else if horizontal == "right" {
			x = width - padding - line.width
		}
		x += template.TextOffsetX
		if x < 0 {
			x = 0
		}
		baseline := currentY + line.height - 6
		currentX := x
		for _, segment := range line.segments {
			if segment.ProgressFilled || segment.ProgressEmpty {
				size := int(math.Round(noticeSegmentSize(line.size, segment)))
				drawNoticeProgressBlock(canvas, currentX, baseline, size, segment.ProgressFilled)
				currentX += size
				continue
			}
			face, faceErr := loader.face(noticeSegmentSize(line.size, segment))
			if faceErr != nil {
				return "", faceErr
			}
			segmentWidth := font.MeasureString(face, segment.Text).Round()
			if segment.Code {
				codeRect := image.Rect(currentX-2, baseline-face.Metrics().Ascent.Round()-3, currentX+segmentWidth+2, baseline+face.Metrics().Descent.Round()+3)
				draw.Draw(canvas, codeRect, image.NewUniform(color.RGBA{R: 50, G: 50, B: 65, A: 210}), image.Point{}, draw.Over)
			}
			segmentColor := noticeSegmentColor(line.color, segment)
			drawer := &font.Drawer{Dst: canvas, Src: image.NewUniform(segmentColor), Face: face, Dot: fixed.P(currentX, baseline)}
			drawer.DrawString(segment.Text)
			if segment.Bold {
				boldDrawer := &font.Drawer{Dst: canvas, Src: image.NewUniform(segmentColor), Face: face, Dot: fixed.P(currentX+1, baseline)}
				boldDrawer.DrawString(segment.Text)
			}
			if segment.Strike {
				drawNoticeStrike(canvas, currentX, baseline-face.Metrics().Ascent.Round()/2, segmentWidth, segmentColor)
			}
			if segment.Underline {
				drawNoticeStrike(canvas, currentX, baseline+face.Metrics().Descent.Round()/2+2, segmentWidth, segmentColor)
			}
			currentX += segmentWidth
		}
		currentY += line.height + 8
	}

	output, err := os.CreateTemp("", "abgi-notice-*.png")
	if err != nil {
		return "", fmt.Errorf("创建通知临时图片失败: %w", err)
	}
	outputPath := output.Name()
	if err := png.Encode(output, canvas); err != nil {
		_ = output.Close()
		_ = os.Remove(outputPath)
		return "", fmt.Errorf("生成通知图片失败: %w", err)
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(outputPath)
		return "", fmt.Errorf("保存通知图片失败: %w", err)
	}
	return outputPath, nil
}

// noticeTemplatePreviewContext 返回编辑器使用的示例上下文，避免预览出现空白字段。
func noticeTemplatePreviewContext(logText string) NoticeTemplateContext {
	if strings.TrimSpace(logText) == "" {
		logText = "这是一条示例通知日志"
	}
	return BuildNoticeTemplateContext(logText, time.Now())
}

// noticeTemplateImagePreview 生成前端预览图，同时返回经过变量替换的 Markdown。
func noticeTemplateImagePreview(template config.NoticeTemplate, logText string) (string, string, error) {
	context := noticeTemplatePreviewContext(logText)
	markdown := renderNoticeTemplateMarkdown(template.Markdown, context)
	path, err := renderNoticeImageToTemp(template, markdown)
	return markdown, path, err
}

// FormatNoticeProgress 将整数百分比格式化为固定十格的 Emoji 进度条。
func FormatNoticeProgress(percent int) string {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(math.Round(float64(percent) / 10))
	return strings.Repeat("🟩", filled) + strings.Repeat("⬜", 10-filled) + fmt.Sprintf(" %d%%", percent)
}

// noticeTemplateVariables 返回前端可插入的变量清单。
func noticeTemplateVariables() map[string]string {
	return map[string]string{
		"时间":                    "{{时间}}",
		"日志":                    "{{日志}}",
		"配置组":                   "{{配置组}}",
		"正在运行路线":                "{{正在运行路线}}",
		"正在运行js脚本":              "{{正在运行js脚本}}",
		"脚本进度":                  "{{jsProgress}}", // 与编辑器变量按钮保持一致。
		"ExpectedToEnd（预计结束时间）": "{{ExpectedToEnd}}",
		"进度条":                   "{{进度条}}",
	}
}
