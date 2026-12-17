package mermaid

import (
	"fmt"
	"strings"
)

// ParseState converts a state diagram to the same graph used for a
// flowchart. Start and end pseudostates are separate in each composite.
func ParseState(source string) (Graph, error) {
	if err := checkSource(source); err != nil {
		return Graph{}, err
	}
	p := flowParser{ids: make(map[string]int), groupIDs: make(map[string]int), classes: make(map[string]Style)}
	p.Direction = Down
	line := 1
	for i, st := range splitStatements(source) {
		line, p.line = st.line, st.line
		word, tail := wordAndTail(st.text)
		if i == 0 {
			if (word != "stateDiagram-v2" && word != "stateDiagram") || tail != "" {
				return Graph{}, issue(Invalid, line, word)
			}
			continue
		}
		ok := false
		switch word {
		case "}":
			ok = p.group != 0 && tail == ""
			if ok {
				p.group = p.Groups[p.group-1].Parent
			}
		case "direction":
			dir, valid := readDirection(tail)
			ok = valid
			if ok && p.group == 0 {
				p.Direction = dir
			} else if ok {
				g := &p.Groups[p.group-1]
				g.Direction, g.HasDirection = dir, true
			}
		case "state":
			if strings.Contains(tail, "<<") {
				return Graph{}, issue(Unsupported, line, "state stereotype")
			}
			ok = p.stateDeclaration(tail)
		case "classDef", "class", "style":
			if err := p.readStyle(word, tail); err != nil {
				return Graph{}, err
			}
			ok = true
		case "note", "namespace", "--":
			return Graph{}, issue(Unsupported, line, word)
		default:
			if before, after, has := strings.Cut(st.text, "-->"); has {
				dest, label, _ := strings.Cut(after, ":")
				from, to := p.stateRef(strings.TrimSpace(before), true), p.stateRef(strings.TrimSpace(dest), false)
				label = strings.TrimSpace(label)
				ok = from >= 0 && to >= 0 && (label == "" || plainLabel(label))
				if ok {
					p.Edges = append(p.Edges, Edge{From: from, To: to, Label: label, Arrow: true})
					p.limit = len(p.Edges) > maxEdges
				}
			} else if name, label, has := strings.Cut(st.text, ":"); has {
				i := p.stateRef(strings.TrimSpace(name), true)
				label = strings.TrimSpace(label)
				ok = i >= 0 && plainLabel(label)
				if ok {
					p.Nodes[i].Label = label
				}
			}
		}
		if p.limit {
			return Graph{}, issue(TooLarge, line, "")
		}
		if !ok {
			return Graph{}, issue(Invalid, line, word)
		}
	}
	if p.group != 0 {
		return Graph{}, issue(Invalid, p.groupOpen[p.group-1], "state")
	}
	if len(p.Nodes) == 0 {
		return Graph{}, issue(Invalid, line, "stateDiagram")
	}
	for i := range p.Nodes {
		n := &p.Nodes[i]
		if p.groupIDs[n.ID] != 0 && n.Label == n.ID {
			n.Shape = Rectangle
		}
	}
	if err := p.finish(); err != nil {
		return Graph{}, err
	}
	return p.Graph, nil
}

func (p *flowParser) stateDeclaration(s string) bool {
	raw, composite := strings.CutSuffix(s, "{")
	raw = strings.TrimSpace(raw)
	id, label := raw, raw
	if strings.HasPrefix(raw, "\"") {
		var rest string
		var ok bool
		label, rest, ok = strings.Cut(raw[1:], "\"")
		if !ok {
			return false
		}
		id, ok = strings.CutPrefix(strings.TrimSpace(rest), "as ")
		if !ok {
			return false
		}
		id = strings.TrimSpace(id)
	}
	if !participantID.MatchString(id) || !plainLabel(label) {
		return false
	}
	if composite {
		if !p.startGroup(id) {
			return false
		}
		p.Groups[p.group-1].Label = label
		return true
	}
	i := p.stateRef(id, true)
	if i < 0 {
		return false
	}
	p.Nodes[i].Label = label
	return true
}

func (p *flowParser) stateRef(id string, start bool) int {
	shape, label := Rounded, id
	if id == "[*]" {
		suffix := "end"
		if start {
			suffix = "start"
		}
		id = fmt.Sprintf("*%d-%s", p.group, suffix)
		label = ""
		shape = StateEnd
		if start {
			shape = StateStart
		}
	} else if !participantID.MatchString(id) {
		return -1
	}
	if i, ok := p.ids[id]; ok {
		return i
	}
	if len(p.Nodes) == maxNodes {
		p.limit = true
		return -1
	}
	i := len(p.Nodes)
	p.ids[id] = i
	if shape == Rounded && p.groupIDs[id] != 0 {
		shape = Rectangle
	}
	p.Nodes = append(p.Nodes, Node{ID: id, Label: label, Shape: shape, Group: p.group})
	return i
}
