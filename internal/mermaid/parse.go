package mermaid

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Direction uint8

const (
	Down Direction = iota
	Right
	Up
	Left
)

type Shape uint8

const (
	Rectangle Shape = iota
	Rounded
	Diamond
	Stadium
	Circle
	StateStart
	StateEnd
)

type Node struct {
	ID, Label string
	Shape     Shape
	Group     int // one-based group, zero for the root
	GroupRef  int // one-based group for an edge that explicitly names it
	Style     Style
}

type LineStyle uint8

const (
	Solid LineStyle = iota
	Dotted
	Thick
)

type Edge struct {
	From, To  int // indexes into Graph.Nodes
	Label     string
	Arrow     bool
	Style     LineStyle
	BackArrow bool
	Paint     Style
}

type Group struct {
	ID, Label    string
	Parent       int
	Direction    Direction
	HasDirection bool
	Style        Style
}

type Graph struct {
	Direction          Direction
	Nodes              []Node
	Edges              []Edge
	Groups             []Group
	Title, Description string
}

const (
	MaxSource = 24 << 10
	maxNodes  = 64
	maxEdges  = 128
	maxLabel  = 256 // UTF-8 bytes
)

type styleDirective struct {
	line                int
	kind, target, class string
	style               Style
}

// Parse accepts one flowchart, with group membership and styles bound after
// parsing. An incomplete graph is never shown as a successful preview.
func Parse(source string) (Graph, error) {
	if err := checkSource(source); err != nil {
		return Graph{}, err
	}
	p := flowParser{ids: make(map[string]int), groupIDs: make(map[string]int), classes: make(map[string]Style)}
	statements := splitStatements(source)
	lastLine := 1
	for i, stmt := range statements {
		p.rest, p.line = stmt.text, stmt.line
		lastLine = stmt.line
		word, tail := wordAndTail(stmt.text)
		switch {
		case strings.HasPrefix(word, "%%{"):
			return Graph{}, issue(Unsupported, stmt.line, "%%{…}%%")
		case i == 0:
			if word != "flowchart" && word != "graph" {
				return Graph{}, issue(Unsupported, stmt.line, word)
			}
			if !p.header() {
				return Graph{}, issue(Invalid, stmt.line, word)
			}
		default:
			if err := p.readStatement(word, tail); err != nil {
				return Graph{}, err
			}
		}
	}
	if p.group != 0 {
		return Graph{}, issue(Invalid, p.groupOpen[p.group-1], "subgraph")
	}
	if len(p.Nodes) == 0 {
		return Graph{}, issue(Invalid, lastLine, "flowchart")
	}
	if err := p.finish(); err != nil {
		return Graph{}, err
	}
	return p.Graph, nil
}

type flowParser struct {
	Graph
	ids, groupIDs map[string]int
	classes       map[string]Style
	directives    []styleDirective
	rest          string
	group, line   int
	groupOpen     []int
	limit         bool
}

func (p *flowParser) readStatement(word, tail string) *Diagnostic {
	ok := false
	switch {
	case word == "subgraph":
		ok = p.startGroup(tail)
	case word == "end":
		ok = p.group != 0 && tail == ""
		if ok {
			p.group = p.Groups[p.group-1].Parent
		}
	case word == "direction":
		dir, valid := readDirection(tail)
		ok = p.group != 0 && valid
		if ok {
			group := &p.Groups[p.group-1]
			group.Direction, group.HasDirection = dir, true
		}
	case word == "classDef", word == "class", word == "style", word == "linkStyle":
		return p.readStyle(word, tail)
	case word == "click", strings.HasPrefix(word, "accDescr{"):
		return issue(Unsupported, p.line, word)
	case strings.HasPrefix(word, "accTitle:"), strings.HasPrefix(word, "accDescr:"):
		kind, label, _ := strings.Cut(p.rest, ":")
		label = strings.TrimSpace(label)
		ok = plainLabel(label)
		if kind == "accTitle" {
			p.Title = label
		} else {
			p.Description = label
		}
	default:
		ok = p.statement()
	}
	if p.limit {
		return issue(TooLarge, p.line, "")
	}
	if !ok {
		return issue(Invalid, p.line, word)
	}
	return nil
}

func (p *flowParser) startGroup(text string) bool {
	if len(p.Groups) >= 24 || len(p.groupOpen) >= 24 {
		p.limit = true
		return false
	}
	p.rest = text
	id := p.id()
	label := ""
	if p.take("[") {
		var ok bool
		label, ok = p.label("]")
		if id == "" || !ok || p.rest != "" {
			return false
		}
	} else {
		label = strings.Trim(strings.TrimSpace(text), string(rune(34)))
		if id == "" || p.rest != "" {
			id = ""
		}
	}
	if !plainLabel(label) {
		return false
	}
	if id != "" {
		if p.groupIDs[id] != 0 {
			return false
		}
		p.groupIDs[id] = len(p.Groups) + 1
	}
	p.Groups = append(p.Groups, Group{ID: id, Label: label, Parent: p.group})
	p.groupOpen = append(p.groupOpen, p.line)
	p.group = len(p.Groups)
	return true
}

func (p *flowParser) readStyle(kind, text string) *Diagnostic {
	target, body := wordAndTail(text)
	if target == "" || body == "" {
		return issue(Invalid, p.line, kind)
	}
	d := styleDirective{line: p.line, kind: kind, target: target}
	if kind == "class" {
		d.class = body
	} else {
		style, what, key, ok := parseStyle(body)
		if !ok {
			if key == "" {
				key = kind
			}
			return issue(what, p.line, key)
		}
		d.style = style
	}
	if kind == "classDef" {
		for name := range strings.SplitSeq(target, ",") {
			p.classes[name] = p.classes[name].with(d.style)
		}
	} else {
		p.directives = append(p.directives, d)
	}
	return nil
}

func (p *flowParser) finish() *Diagnostic {
	for i := range p.Nodes {
		node := &p.Nodes[i]
		if group := p.groupIDs[node.ID]; group != 0 {
			if node.Label != node.ID || node.Shape != Rectangle {
				return issue(Invalid, p.groupOpen[group-1], node.ID)
			}
			node.GroupRef = group
		}
		node.Style = p.classes["default"]
	}
	for i := range p.Groups {
		p.Groups[i].Style = p.classes["default"]
	}
	for _, kind := range []string{"class", "style"} {
		for _, d := range p.directives {
			if d.kind == kind {
				if err := p.applyNodeStyle(d); err != nil {
					return err
				}
			}
		}
	}
	// The default supplies properties not set by explicit edge overrides.
	for _, d := range p.directives {
		if d.kind == "linkStyle" && d.target == "default" {
			for i := range p.Edges {
				p.Edges[i].Paint = p.Edges[i].Paint.with(d.style)
			}
		}
	}
	for _, d := range p.directives {
		if d.kind != "linkStyle" || d.target == "default" {
			continue
		}
		for raw := range strings.SplitSeq(d.target, ",") {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || n >= len(p.Edges) {
				return issue(Invalid, d.line, "linkStyle")
			}
			p.Edges[n].Paint = p.Edges[n].Paint.with(d.style)
		}
	}
	return nil
}

func (p *flowParser) applyNodeStyle(d styleDirective) *Diagnostic {
	style := d.style
	if d.kind == "class" {
		for name := range strings.SplitSeq(d.class, ",") {
			part, ok := p.classes[strings.TrimSpace(name)]
			if !ok {
				return issue(Invalid, d.line, name)
			}
			style = style.with(part)
		}
	}
	for target := range strings.SplitSeq(d.target, ",") {
		target = strings.TrimSpace(target)
		if group := p.groupIDs[target]; group != 0 {
			item := &p.Groups[group-1]
			item.Style = item.Style.with(style)
		} else if i, ok := p.ids[target]; ok {
			node := &p.Nodes[i]
			node.Style = node.Style.with(style)
		} else {
			return issue(Invalid, d.line, target)
		}
	}
	return nil
}

func (p *flowParser) take(prefix string) bool {
	if tail, ok := strings.CutPrefix(p.rest, prefix); ok {
		p.rest = strings.TrimLeftFunc(tail, unicode.IsSpace)
		return true
	}
	return false
}

func readDirection(word string) (Direction, bool) {
	switch word {
	case "TD", "TB":
		return Down, true
	case "LR":
		return Right, true
	case "BT":
		return Up, true
	case "RL":
		return Left, true
	}
	return Down, false
}

func (p *flowParser) header() bool {
	p.id()
	if p.rest == "" {
		return true
	}
	var ok bool
	p.Direction, ok = readDirection(p.rest)
	return ok
}

func (p *flowParser) statement() bool {
	from, ok := p.nodeList()
	if !ok {
		return false
	}
	for p.rest != "" {
		edge, ok := p.edge()
		if !ok {
			return false
		}
		to, ok := p.nodeList()
		if !ok {
			return false
		}
		if len(p.Edges)+len(from)*len(to) > maxEdges {
			p.limit = true
			return false
		}
		for _, a := range from {
			for _, b := range to {
				link := edge
				link.From, link.To = a, b
				p.Edges = append(p.Edges, link)
			}
		}
		from = to
	}
	return true
}

func (p *flowParser) nodeList() ([]int, bool) {
	var list []int
	for {
		id, ok := p.node()
		if !ok || len(list) >= maxNodes {
			return nil, false
		}
		list = append(list, id)
		if !p.take("&") {
			return list, true
		}
	}
}

// id reads an identifier without eating the dashes that open a connector.
func (p *flowParser) id() string {
	n := 0
	for n < len(p.rest) {
		r, size := utf8.DecodeRuneInString(p.rest[n:])
		if !idRune(r) {
			next, _ := utf8.DecodeRuneInString(p.rest[n+size:])
			if r != '-' || n == 0 || !idRune(next) {
				break
			}
		}
		n += size
	}
	id := p.rest[:n]
	p.rest = strings.TrimLeftFunc(p.rest[n:], unicode.IsSpace)
	return id
}

func idRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func (p *flowParser) node() (int, bool) {
	id := p.id()
	switch id {
	case "", "end", "subgraph", "direction", "classDef", "class", "style", "linkStyle", "click", "accTitle", "accDescr":
		return 0, false
	}
	shape := Rectangle
	var end string
	switch {
	case p.take("(["):
		shape, end = Stadium, "])"
	case p.take("(("):
		shape, end = Circle, "))"
	case p.take("["):
		end = "]"
	case p.take("("):
		shape, end = Rounded, ")"
	case p.take("{"):
		shape, end = Diamond, "}"
	}
	label := id
	if end != "" {
		var ok bool
		label, ok = p.label(end)
		if !ok {
			return 0, false
		}
	}
	if len(label) > maxLabel {
		return 0, false
	}
	i, exists := p.ids[id]
	if !exists {
		if len(p.Nodes) == maxNodes {
			p.limit = true
			return 0, false
		}
		i = len(p.Nodes)
		p.ids[id] = i
		p.Nodes = append(p.Nodes, Node{ID: id, Label: label, Shape: shape, Group: p.group})
	} else {
		node := &p.Nodes[i]
		if end != "" {
			node.Label, node.Shape = label, shape
		}
		if node.Group == 0 && p.group != 0 && p.groupIDs[id] == 0 {
			node.Group = p.group
		}
	}
	if p.take(":::") {
		name := p.id()
		if name == "" {
			return 0, false
		}
		p.directives = append(p.directives, styleDirective{line: p.line, kind: "class", target: id, class: name})
	}
	return i, true
}

func (p *flowParser) edge() (Edge, bool) {
	var e Edge
	switch {
	case p.take("<-.->"):
		e.Arrow, e.BackArrow, e.Style = true, true, Dotted
	case p.take("<==>"):
		e.Arrow, e.BackArrow, e.Style = true, true, Thick
	case p.take("<-->"):
		e.Arrow, e.BackArrow = true, true
	case p.take("-->"):
		e.Arrow = true
	case p.take("-.->"):
		e.Arrow, e.Style = true, Dotted
	case p.take("==>"):
		e.Arrow, e.Style = true, Thick
	case p.take("---"):
	case strings.HasPrefix(p.rest, "-- "), strings.HasPrefix(p.rest, "--\t"):
		p.take("--")
		var ok bool
		e.Label, ok = p.label("-->")
		e.Arrow = true
		return e, ok
	default:
		return Edge{}, false
	}
	if p.take("|") {
		var ok bool
		e.Label, ok = p.label("|")
		return e, ok
	}
	return e, true
}

// label supports plain or double-quoted text. Quoting permits delimiters
// inside the label. Markup, Markdown strings and newlines need a renderer of
// their own and must fall back to the source.
func (p *flowParser) label(end string) (string, bool) {
	var value string
	if strings.HasPrefix(p.rest, "\"") {
		var ok bool
		value, p.rest, ok = strings.Cut(p.rest[1:], "\"")
		p.rest = strings.TrimLeftFunc(p.rest, unicode.IsSpace)
		if !ok || !p.take(end) {
			return "", false
		}
	} else {
		var tail string
		var ok bool
		value, tail, ok = strings.Cut(p.rest, end)
		value = strings.TrimSpace(value)
		if !ok || strings.ContainsAny(value, "\"[](){}|") ||
			(end == "]" && strings.HasPrefix(value, "/")) ||
			(end == "]" && strings.HasPrefix(value, "\\")) {
			return "", false
		}
		p.rest = strings.TrimLeftFunc(tail, unicode.IsSpace)
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxLabel || strings.ContainsAny(value, "<>`") {
		return "", false
	}
	return value, true
}
