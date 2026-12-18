package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

var bracketClosers = map[rune]rune{
	'(':  ')',
	'[':  ']',
	'{':  '}',
	'"':  '"',
	'\'': '\'',
	'`':  '`',
	'（':  '）',
	'【':  '】',
	'「':  '」',
	'『':  '』',
	'“':  '”',
	'‘':  '’',
	'《':  '》',
}

// pairInput retains text and selection, never a UI element. Only a single
// committed character qualifies. Pasting, composition and bursts of edits
// pass through intact.
type pairInput struct {
	text                          string
	a, b                          int
	typed                         string
	events                        int
	blocked, composing, backspace bool
}

func (s *pairInput) observe(ev ui.InputEvent) {
	switch ev.Kind {
	case ui.InputCompose:
		s.composing = ev.Text != ""
		s.blocked = true
	case ui.InputText:
		s.events++
		s.typed = ev.Text
		s.blocked = s.blocked || s.composing
		s.composing = false
	case ui.InputCommand:
		s.blocked = true
	case ui.InputKeyDown:
		switch ev.Key {
		case ui.KeyBackspace:
			s.backspace = ev.Mods == 0
		case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyTab:
			s.blocked = true
		}
	}
}

func bindPairs(field ui.Element, value *string, state *pairInput, code bool, observe func(ui.InputEvent)) bool {
	before := *state
	current := *value
	change := textChange{current, 0, 0}
	changed := false
	if !before.blocked && field.Focused() {
		if before.events == 1 && utf8.RuneCountInString(before.typed) == 1 {
			change, changed = pairedText(before, current, code)
		} else if before.backspace && before.events == 0 {
			change, changed = eraseEmptyPair(before, current)
		}
	}
	if changed {
		field.ReplaceText(0, doc.RuneLen(current), change.text)
		field.SetTextSelection(change.a, change.b)
	}
	state.text = *value
	state.a, state.b = field.TextSelection()
	state.typed = ""
	state.events = 0
	state.blocked, state.backspace = false, false
	field.ObserveInput(func(event ui.InputEvent) {
		observe(event)
		state.observe(event)
	})
	return changed
}

func pairedText(s pairInput, current string, code bool) (textChange, bool) {
	a, b := doc.ByteOffset(s.text, s.a), doc.ByteOffset(s.text, s.b)
	if s.text[:a]+s.typed+s.text[b:] != current {
		return textChange{}, false
	}
	ch, _ := utf8.DecodeRuneInString(s.typed)
	var next, prev rune
	if b < len(s.text) {
		next, _ = utf8.DecodeRuneInString(s.text[b:])
	}
	if a > 0 {
		prev, _ = utf8.DecodeLastRuneInString(s.text[:a])
	}
	// Escaped punctuation is literal Markdown or code.
	slashes := 0
	for i := a - 1; i >= 0 && s.text[i] == '\\'; i-- {
		slashes++
	}
	if slashes%2 != 0 {
		return textChange{}, false
	}
	closing := strings.ContainsRune(")]}\"'）】」』”’》", ch) || ch == '`'
	if a == b && next == ch && closing {
		return textChange{s.text, s.a + 1, s.a + 1}, true
	}

	close := bracketClosers[ch]
	switch ch {
	case '*', '_', '~':
		if !code && a != b {
			close = ch
		}
	case '`':
		if a == b && (a == 0 || prev == '\n' || prev == '`') {
			close = 0
		}
	}
	if close == 0 {
		return textChange{}, false
	}
	if a == b {
		if (ch == '\'' || ch == '"') && (unicode.IsLetter(prev) || unicode.IsNumber(prev)) {
			return textChange{}, false
		}
		if next != 0 && !unicode.IsSpace(next) && !strings.ContainsRune(")]},:;", next) {
			return textChange{}, false
		}
	}
	out := s.text[:a] + string(ch) + s.text[a:b] + string(close) + s.text[b:]
	if a != b {
		return textChange{out, s.a + 1, s.b + 1}, true
	}
	return textChange{out, s.a + 1, s.a + 1}, true
}

func eraseEmptyPair(s pairInput, current string) (textChange, bool) {
	if s.a != s.b || s.a == 0 {
		return textChange{}, false
	}
	at := doc.ByteOffset(s.text, s.a)
	if at >= len(s.text) {
		return textChange{}, false
	}
	open, n := utf8.DecodeLastRuneInString(s.text[:at])
	close, size := utf8.DecodeRuneInString(s.text[at:])
	partner, known := bracketClosers[open]
	if !known || partner != close || current != s.text[:at-n]+s.text[at:] {
		return textChange{}, false
	}
	return textChange{s.text[:at-n] + s.text[at+size:], s.a - 1, s.a - 1}, true
}
