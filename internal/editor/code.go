package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	codeui "github.com/egoist/mygo/ui/editor"

	"paperly/internal/doc"
	"paperly/locales"
)

type codeFence struct {
	bodyStart, bodyEnd int // byte offsets, excluding the closing fence
	infoStart, infoEnd int
}

func readCodeFence(src string) (codeFence, bool) {
	first := strings.IndexByte(src, '\n')
	if first < 0 {
		return codeFence{}, false
	}
	header := strings.TrimSuffix(src[:first], "\r")
	trimmed := strings.TrimLeft(header, " ")
	indent := len(header) - len(trimmed)
	if indent > 3 || len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return codeFence{}, false
	}
	run := 0
	for run < len(trimmed) && trimmed[run] == trimmed[0] {
		run++
	}
	if run < 3 || (trimmed[0] == '`' && strings.ContainsRune(trimmed[run:], '`')) {
		return codeFence{}, false
	}
	infoStart := indent + run
	for infoStart < len(header) && (header[infoStart] == ' ' || header[infoStart] == '\t') {
		infoStart++
	}
	infoEnd := infoStart
	for infoEnd < len(header) && header[infoEnd] != ' ' && header[infoEnd] != '\t' {
		infoEnd++
	}
	end := len(src)
	last := strings.LastIndexByte(strings.TrimRight(src, "\r\n"), '\n') + 1
	if last > first {
		closing := strings.TrimSpace(src[last:])
		if len(closing) >= run && strings.Trim(closing, string(trimmed[0])) == "" {
			end = last
		}
	}
	return codeFence{first + 1, end, infoStart, infoEnd}, true
}

func (e *Editor) codeToolbar(c *ui.Context) {
	fence, ok := readCodeFence(e.draft)
	if !ok {
		return
	}
	current := e.draft[fence.infoStart:fence.infoEnd]
	if current != e.codeLanguageSource {
		e.codeLanguageSource = current
		e.codeLanguage = current
	}
	plain := locales.CodePlainText()
	if e.codeLanguage == "" {
		e.codeLanguage = plain
	}
	options := []string{plain}
	if current != "" && codeui.LanguageNamed(current) == nil {
		options = append(options, current)
	}
	for _, lang := range codeui.Languages() {
		options = append(options, lang.Name)
	}
	if lang := codeui.LanguageNamed(current); lang != nil && e.codeLanguage == current {
		e.codeLanguage = lang.Name
	}
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Padding(0, 0, 8, 0).Children(func() {
		ui.Text(c, locales.CodeLanguage()).FontSize(12).TextColor(c.Theme().TextMuted)
		ui.Select(c, &e.codeLanguage, options).Placeholder(locales.CodePlainText()).Width(160).Label(locales.CodeLanguage()).
			OnChange(func() { e.setCodeLanguage(e.codeLanguage) })
		ui.Text(c, locales.CodeIndentHint()).FontSize(12).TextColor(c.Theme().TextMuted)
	})
}

func (e *Editor) setCodeLanguage(language string) {
	fence, ok := readCodeFence(e.draft)
	if !ok {
		return
	}
	if language == locales.CodePlainText() {
		language = ""
	}
	language = strings.ToLower(language)
	old := e.draft[fence.infoStart:fence.infoEnd]
	e.codeLanguageSource = language
	if old == language {
		return
	}
	before := e.draft
	out := before[:fence.infoStart] + language + before[fence.infoEnd:]
	adjust := func(pos int) int {
		bytePos := doc.ByteOffset(before, pos)
		if bytePos >= fence.infoEnd {
			bytePos += len(language) - len(old)
		}
		return doc.RuneOffset(out, bytePos)
	}
	e.changeDraft(textChange{out, adjust(e.selA), adjust(e.selB)})
}

func codeIndent(src string, a, b int, outdent bool) (textChange, bool) {
	f, ok := readCodeFence(src)
	if !ok {
		return textChange{}, false
	}
	start, end := lineRange(src, a, b)
	if start < f.bodyStart || end > f.bodyEnd || start >= f.bodyEnd {
		return textChange{src, a, b}, true
	}
	return indentLines(src, a, b, outdent, f.bodyStart, f.bodyEnd), true
}

func codeReturn(src string, a, b int) (textChange, bool) {
	f, ok := readCodeFence(src)
	if !ok {
		return textChange{}, false
	}
	at, end := doc.ByteOffset(src, a), doc.ByteOffset(src, b)
	if at < f.bodyStart || end > f.bodyEnd {
		return textChange{}, false
	}
	lineStart := strings.LastIndexByte(src[:at], '\n') + 1
	before := src[lineStart:at]
	prefix := leadingSpace(before)
	nl := lineEnding(src)
	increase := strings.HasSuffix(strings.TrimRight(before, " \t"), "{") ||
		strings.HasSuffix(strings.TrimRight(before, " \t"), "[") ||
		strings.HasSuffix(strings.TrimRight(before, " \t"), "(") ||
		strings.HasSuffix(strings.TrimRight(before, " \t"), ":")
	next := prefix
	if increase {
		next += "    "
	}
	insert := nl + next
	caret := doc.RuneOffset(src, at) + doc.RuneLen(insert)
	suffix := src[end:]
	tail := strings.TrimLeft(suffix, " \t")
	if increase && len(tail) > 0 && strings.ContainsRune("}])", rune(tail[0])) {
		insert += nl + prefix
		suffix = tail
	}
	return textChange{src[:at] + insert + suffix, caret, caret}, true
}
