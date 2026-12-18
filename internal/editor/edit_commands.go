package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

type textSelection struct{ a, b int }

func (e *Editor) queuedSelection(field ui.Element, base int) {
	if e.selectionAfter == nil {
		return
	}
	a, b := max(0, e.selectionAfter.a-base), max(0, e.selectionAfter.b-base)
	field.SetTextSelection(a, b)
	e.selA, e.selB = a, b
	e.selectionAfter = nil
}

func (e *Editor) changeDraftKey(k ui.TextKey, change textChange) {
	if change.text == e.draft {
		return
	}
	item := e.itemLine >= 0
	e.changeDraft(change)
	if item && e.itemLine >= 0 {
		k.SetText(e.lineDraft)
	} else {
		k.SetText(e.draft)
	}
}

func (e *Editor) indentKey(k ui.TextKey) bool {
	if k.Key != ui.KeyTab || k.Mods & ^ui.Shift != 0 {
		return false
	}
	a, b := e.selInDraftA(), e.selInDraftB()
	outdent := k.Mods&ui.Shift != 0
	if change, ok := codeIndent(e.draft, a, b, outdent); ok {
		e.changeDraftKey(k, change)
		return true
	}
	if change, ok := listIndent(e.draft, a, b, outdent); ok {
		e.changeDraftKey(k, change)
		return true
	}
	return false
}

func (e *Editor) codeReturnKey(k ui.TextKey) bool {
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	a, z := e.selInDraftA(), e.selInDraftB()
	if b, ok := e.doc.Block(e.active); ok {
		switch b.Kind {
		case parser.Frontmatter, parser.FootnoteDefinition:
			src := e.draft
			start, end := doc.ByteOffset(src, a), doc.ByteOffset(src, z)
			lineStart := strings.LastIndexByte(src[:start], '\n') + 1
			indent := leadingSpace(src[lineStart:start])
			if b.Kind == parser.FootnoteDefinition && indentWidth(indent) < 4 {
				indent = "    "
			}
			newline := lineEnding(e.doc.Source()) + indent
			at := a + doc.RuneLen(newline)
			e.changeDraftKey(k, textChange{src[:start] + newline + src[end:], at, at})
			return true
		}
	}
	if change, ok := codeReturn(e.draft, a, z); ok {
		e.changeDraftKey(k, change)
		return true
	}
	return false
}

func (e *Editor) sourceIndent(field ui.Element) {
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeySlash && k.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			e.ToggleSource()
			return true
		}
		if k.Key != ui.KeyTab || k.Mods & ^ui.Shift != 0 {
			return false
		}
		change := indentLines(k.Text(), e.sourceA, e.sourceHead, k.Mods&ui.Shift != 0, 0, len(k.Text()))
		if change.text != e.doc.Source() {
			e.endTyping()
			e.record()
			k.SetText(change.text)
			e.doc.SetSource(change.text)
			e.sourceSelection = &textSelection{change.a, change.b}
			e.endTyping()
		}
		return true
	})
}

// Markdown renders an isolated indented item as code unless its display
// omits the indentation, which the item's container supplies instead.
func itemPreview(line string) string { return strings.TrimLeft(line, " \t") }

// Return on an empty nested list item promotes that item one level.
func (e *Editor) listReturnKey(k ui.TextKey) bool {
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	a, b := e.selInDraftA(), e.selInDraftB()
	if a != b {
		return false
	}
	start, end := lineRange(e.draft, a, b)
	line := e.draft[start:end]
	_, quote, mark, _, ok := listMark(line)
	if !ok || quote || leadingSpace(line) == "" || strings.TrimSpace(line[len(mark):]) != "" {
		return false
	}
	if change, ok := listIndent(e.draft, a, b, true); ok {
		e.changeDraftKey(k, change)
		return true
	}
	return false
}
