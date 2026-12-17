package editor

import (
	"strings"

	"paperly/internal/doc"
)

// textChange describes a replacement and its resulting selection in runes.
type textChange struct {
	text string
	a, b int
}

func lineEnding(s string) string {
	if strings.Contains(s, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func lineRange(s string, a, b int) (start, end int) {
	a, b = doc.ByteOffset(s, a), doc.ByteOffset(s, b)
	start = strings.LastIndexByte(s[:a], '\n') + 1
	if b > a && b > 0 && s[b-1] == '\n' {
		b--
	}
	end = strings.IndexByte(s[b:], '\n')
	if end < 0 {
		end = len(s)
	} else {
		end += b
	}
	return
}

func leadingSpace(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }

func indentWidth(s string) int {
	n := 0
	for _, ch := range leadingSpace(s) {
		if ch == '\t' {
			n += 4 - n%4
		} else {
			n++
		}
	}
	return n
}

// indentLines applies one indent to each selected line. Boundary positions
// are adjusted by the actual per-line edit, including tabs and CRLF.
func indentLines(s string, a, b int, outdent bool, first, last int) textChange {
	return indentLinesBy(s, a, b, outdent, first, last, 4)
}

func indentLinesBy(s string, a, b int, outdent bool, first, last, step int) textChange {
	start, end := lineRange(s, a, b)
	start, end = max(start, first), min(end, last)
	if start > end {
		return textChange{s, a, b}
	}
	aByte, bByte := doc.ByteOffset(s, a), doc.ByteOffset(s, b)
	newA, newB := aByte, bByte
	var result strings.Builder
	result.WriteString(s[:start])
	for at := start; at <= end; {
		stop := strings.IndexByte(s[at:end], '\n')
		if stop < 0 {
			stop = end
		} else {
			stop += at
		}
		line := s[at:stop]
		cut, prefix := 0, strings.Repeat(" ", step)
		if outdent {
			prefix = ""
			if strings.HasPrefix(line, "\t") {
				cut = 1
			} else {
				for cut < min(step, len(line)) && line[cut] == ' ' {
					cut++
				}
			}
		}
		delta := len(prefix) - cut
		adjust := func(pos int) int {
			if pos < at {
				return 0
			}
			if pos < at+cut {
				return len(prefix) - (pos - at)
			}
			return delta
		}
		newA += adjust(aByte)
		newB += adjust(bByte)
		result.WriteString(prefix)
		result.WriteString(line[cut:])
		if stop == end {
			break
		}
		result.WriteByte('\n')
		at = stop + 1
	}
	result.WriteString(s[end:])
	text := result.String()
	return textChange{text, doc.RuneOffset(text, newA), doc.RuneOffset(text, newB)}
}

// listIndent moves the selected list item and its descendants together.
// A first item cannot indent without a preceding sibling to contain it.
func listIndent(s string, a, b int, outdent bool) (textChange, bool) {
	start, end := lineRange(s, a, b)
	lines := strings.Split(s[start:end], "\n")
	base := indentWidth(lines[0])
	_, quote, _, _, isList := listMark(lines[0])
	if !isList || quote {
		return textChange{}, false
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if _, q, _, _, ok := listMark(line); !ok || q {
			return textChange{}, false
		}
	}
	step := 4
	if !outdent {
		// Find a preceding sibling at this level. A parent at a shallower
		// level cannot make the first child any deeper by itself.
		found := false
		for at := start; at > 0; {
			previousEnd := at - 1
			at = strings.LastIndexByte(s[:previousEnd], '\n') + 1
			line := s[at:previousEnd]
			if strings.TrimSpace(line) == "" {
				continue
			}
			_, q, mark, _, ok := listMark(line)
			width := indentWidth(line)
			if !ok || q || width < base {
				break
			}
			if width == base {
				found = true
				// Long ordered markers need enough indentation to put the
				// child inside the preceding item's content.
				marker := strings.TrimLeft(mark, " \t")
				if ordered := reNumMark.FindString(marker); ordered != "" {
					step = max(step, len(ordered))
				}
				break
			}
		}
		if !found {
			return textChange{s, a, b}, true
		}
	} else {
		if base == 0 {
			return textChange{s, a, b}, true
		}
		step = min(4, base)
		for at := start; at > 0; {
			previousEnd := at - 1
			at = strings.LastIndexByte(s[:previousEnd], '\n') + 1
			line := s[at:previousEnd]
			if _, q, _, _, ok := listMark(line); ok && !q && indentWidth(line) < base {
				step = base - indentWidth(line)
				break
			}
		}
	}
	// Include nested items following the final selected item.
	for end < len(s) {
		next := end + 1
		nextEnd := strings.IndexByte(s[next:], '\n')
		if nextEnd < 0 {
			nextEnd = len(s)
		} else {
			nextEnd += next
		}
		if strings.TrimSpace(s[next:nextEnd]) != "" && indentWidth(s[next:nextEnd]) <= base {
			break
		}
		end = nextEnd
	}
	change := indentLinesBy(s, a, doc.RuneOffset(s, end), outdent, start, end, step)
	// A caret remains a caret rather than selecting the entire subtree.
	if a == b {
		change.b = change.a
	}
	return change, true
}

func (e *Editor) changeDraft(change textChange) {
	if change.text == e.draft {
		return
	}
	e.endTyping()
	e.draft = change.text
	e.sync()
	e.selA, e.selB = change.a, change.b
	e.caret = change.b
	e.refocusItem()
	e.resyncItem()
	e.selectionAfter = &textSelection{change.a, change.b}
	e.endTyping()
}
