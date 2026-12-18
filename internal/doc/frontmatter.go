package doc

import (
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// documentExtensions recognizes the beginning of a metadata mapping.
// A leading horizontal rule and an ordinary first section between rules
// must stay visible, including when the document is printed.
func documentExtensions(src string) parser.Extensions {
	src = strings.TrimPrefix(src, "\xef\xbb\xbf")
	fence, rest := firstSourceLine(src)
	fence = strings.TrimRight(fence, " \t")
	if fence != "---" && fence != "+++" {
		return parser.Default
	}
	for rest != "" {
		var line string
		line, rest = firstSourceLine(rest)
		if strings.TrimRight(line, " \t") == fence {
			break
		}
		line = strings.TrimLeft(line, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if fence == "---" && yamlMappingLine(line) ||
			fence == "+++" && (strings.HasPrefix(line, "[") || strings.Contains(line, "=")) {
			return parser.Default | parser.ExtFrontmatter
		}
		break
	}
	return parser.Default
}

func yamlMappingLine(line string) bool {
	if strings.HasPrefix(line, "{") {
		return true // a YAML flow mapping
	}
	if strings.ContainsRune("-+*=>[", rune(line[0])) {
		return false // prose/list/reference after an opening rule
	}
	for i := 1; i < len(line); i++ {
		if line[i] == ':' && (i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t') {
			return true
		}
	}
	return false
}

func firstSourceLine(src string) (string, string) {
	i := strings.IndexAny(src, "\r\n")
	if i < 0 {
		return src, ""
	}
	end := i + 1
	if src[i] == '\r' && end < len(src) && src[end] == '\n' {
		end++
	}
	return src[:i], src[end:]
}
