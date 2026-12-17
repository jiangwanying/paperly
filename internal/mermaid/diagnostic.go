// Package mermaid parses and lays out a native subset of Mermaid diagrams.
package mermaid

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type Issue uint8

const (
	Invalid Issue = iota
	Unsupported
	TooLarge
)

// Diagnostic identifies a line of the diagram body, starting at one.
type Diagnostic struct {
	Kind    Issue
	Line    int
	Subject string
}

func (d *Diagnostic) Error() string {
	switch d.Kind {
	case Unsupported:
		return fmt.Sprintf("line %d: unsupported Mermaid syntax %q", d.Line, d.Subject)
	case TooLarge:
		return fmt.Sprintf("line %d: diagram exceeds preview limits", d.Line)
	default:
		return fmt.Sprintf("line %d: invalid Mermaid syntax %q", d.Line, d.Subject)
	}
}

func issue(kind Issue, line int, subject string) *Diagnostic {
	return &Diagnostic{Kind: kind, Line: max(1, line), Subject: subject}
}

func checkSource(source string) *Diagnostic {
	switch {
	case len(source) > MaxSource:
		return issue(TooLarge, 1, "")
	case !utf8.ValidString(source):
		return issue(Invalid, 1, "")
	}
	return nil
}

func Header(source string) string {
	for line := range strings.SplitSeq(source, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "%%") && !strings.HasPrefix(line, "%%{") {
			continue
		}
		word, _, _ := strings.Cut(line, ";")
		fields := strings.Fields(word)
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

type sourceStatement struct {
	line int
	text string
}

// splitStatements recognizes separators and comments outside quoted labels.
func splitStatements(source string) []sourceStatement {
	var out []sourceStatement
	line := 0
	for raw := range strings.SplitSeq(source, "\n") {
		line++
		text := strings.TrimSpace(raw)
		if strings.HasPrefix(text, "%%{") {
			out = append(out, sourceStatement{line, text})
			continue
		}
		start, quote, brackets, pipe := 0, false, 0, false
		add := func(end int) {
			if s := strings.TrimSpace(text[start:end]); s != "" {
				out = append(out, sourceStatement{line, s})
			}
		}
		for i := 0; i < len(text); i++ {
			switch text[i] {
			case '"':
				quote = !quote
			case '[', '(', '{':
				if !quote {
					brackets++
				}
			case ']', ')', '}':
				if !quote && brackets > 0 {
					brackets--
				}
			case '|':
				if !quote && brackets == 0 {
					pipe = !pipe
				}
			case ';':
				if !quote && brackets == 0 && !pipe {
					add(i)
					start = i + 1
				}
			case '%':
				if !quote && brackets == 0 && !pipe && strings.HasPrefix(text[i:], "%%") {
					add(i)
					if strings.HasPrefix(text[i:], "%%{") {
						out = append(out, sourceStatement{line, text[i:]})
					}
					start, i = len(text), len(text)
				}
			}
		}
		add(len(text))
	}
	return out
}

func wordAndTail(text string) (word, tail string) {
	word, tail, _ = strings.Cut(strings.ReplaceAll(text, "\t", " "), " ")
	return word, strings.TrimSpace(tail)
}

func plainLabel(text string) bool {
	return text != "" && len(text) <= maxLabel && !strings.ContainsAny(text, "<>`")
}
