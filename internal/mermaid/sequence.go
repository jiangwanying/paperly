package mermaid

import (
	"regexp"
	"strings"
)

type Participant struct {
	ID, Label string
	Actor     bool
}

type SequenceKind uint8

const (
	Message SequenceKind = iota
	Note
	Fragment
	Branch
	EndFragment
)

type SequenceRow struct {
	Kind     SequenceKind
	From, To int
	Text     string
	Dotted   bool
	NoArrow  bool
	NoteSide int // left (-1), over (0), right (1)
}

type Sequence struct {
	Participants []Participant
	Rows         []SequenceRow
}

var (
	sequenceID      = `([\pL\pN_][\pL\pN\pM_.-]*?)`
	sequenceMessage = regexp.MustCompile(`^` + sequenceID + `\s*(-->>|->>|-->|->)\s*` + sequenceID + `\s*:\s*(.*)$`)
	sequenceNote    = regexp.MustCompile(`(?i)^note\s+(left of|right of|over)\s+([^:]+):\s*(.*)$`)
	participantID   = regexp.MustCompile(`^[\pL\pN_][\pL\pN\pM_.-]*$`)
)

func ParseSequence(source string) (Sequence, error) {
	if err := checkSource(source); err != nil {
		return Sequence{}, err
	}
	var s Sequence
	ids := map[string]int{}
	get := func(id string) int {
		if n, ok := ids[id]; ok {
			return n
		}
		n := len(s.Participants)
		ids[id] = n
		s.Participants = append(s.Participants, Participant{ID: id, Label: id})
		return n
	}
	type fragment struct {
		kind string
		line int
	}
	var stack []fragment
	line := 1
	for i, st := range splitStatements(source) {
		line = st.line
		word, tail := wordAndTail(st.text)
		if i == 0 {
			if st.text != "sequenceDiagram" {
				return Sequence{}, issue(Invalid, line, "sequenceDiagram")
			}
			continue
		}
		row := SequenceRow{}
		switch strings.ToLower(word) {
		case "participant", "actor":
			id, label := wordAndTail(tail)
			if !participantID.MatchString(id) {
				return Sequence{}, issue(Invalid, line, word)
			}
			n := get(id)
			if label != "" {
				value, ok := strings.CutPrefix(label, "as ")
				value = unquoteLabel(value)
				if !ok || !plainLabel(value) {
					return Sequence{}, issue(Invalid, line, word)
				}
				s.Participants[n].Label = value
			}
			s.Participants[n].Actor = word == "actor"
			if len(s.Participants) > 32 {
				return Sequence{}, issue(TooLarge, line, "")
			}
			continue
		case "alt", "opt", "loop":
			if len(stack) >= 8 {
				return Sequence{}, issue(TooLarge, line, "")
			}
			if tail != "" && !plainLabel(tail) {
				return Sequence{}, issue(Invalid, line, word)
			}
			stack = append(stack, fragment{word, line})
			row.Kind, row.Text = Fragment, st.text
		case "else":
			if len(stack) == 0 || stack[len(stack)-1].kind != "alt" || tail != "" && !plainLabel(tail) {
				return Sequence{}, issue(Invalid, line, word)
			}
			row.Kind, row.Text = Branch, st.text
		case "end":
			if len(stack) == 0 || tail != "" {
				return Sequence{}, issue(Invalid, line, word)
			}
			stack = stack[:len(stack)-1]
			row.Kind = EndFragment
		case "note":
			m := sequenceNote.FindStringSubmatch(st.text)
			if m == nil || !plainLabel(m[3]) {
				return Sequence{}, issue(Invalid, line, word)
			}
			from, to, two := strings.Cut(m[2], ",")
			from, to = strings.TrimSpace(from), strings.TrimSpace(to)
			row.Kind, row.Text = Note, m[3]
			switch strings.ToLower(m[1]) {
			case "left of":
				row.NoteSide = -1
			case "right of":
				row.NoteSide = 1
			}
			if !participantID.MatchString(from) || two && (row.NoteSide != 0 || !participantID.MatchString(to)) {
				return Sequence{}, issue(Invalid, line, word)
			}
			row.From = get(from)
			row.To = row.From
			if two {
				row.To = get(to)
			}
		case "par", "critical", "break", "rect", "activate", "deactivate", "autonumber", "create", "destroy", "box":
			return Sequence{}, issue(Unsupported, line, word)
		default:
			m := sequenceMessage.FindStringSubmatch(st.text)
			if m == nil || !plainLabel(m[4]) {
				kind := Invalid
				if strings.ContainsAny(st.text, "+;") || strings.Contains(st.text, "-x") || strings.Contains(st.text, "-)") || strings.Contains(st.text, "-o") {
					kind = Unsupported
				}
				return Sequence{}, issue(kind, line, word)
			}
			row.Kind, row.Text = Message, m[4]
			row.From, row.To = get(m[1]), get(m[3])
			row.Dotted = strings.HasPrefix(m[2], "--")
			row.NoArrow = !strings.HasSuffix(m[2], ">>")
		}
		if len(s.Participants) > 32 || len(s.Rows) >= 192 {
			return Sequence{}, issue(TooLarge, line, "")
		}
		s.Rows = append(s.Rows, row)
	}
	if len(stack) > 0 {
		last := stack[len(stack)-1]
		return Sequence{}, issue(Invalid, last.line, last.kind)
	}
	if len(s.Participants) == 0 {
		return Sequence{}, issue(Invalid, line, "sequenceDiagram")
	}
	return s, nil
}

func unquoteLabel(label string) string {
	if len(label) >= 2 && label[0] == '"' && label[len(label)-1] == '"' {
		return label[1 : len(label)-1]
	}
	return label
}

type SequencePlacedRow struct {
	Label Box
	Path  []Point
	Box   Box
}

type SequenceDiagram struct {
	Size
	Participants []Box
	Rows         []SequencePlacedRow
	LifeEnd      float32
}

// LayoutSequence measures message spacing before placing lifelines. Each
// message and branch has its own row, so wrapped labels cannot mask arrows.
func LayoutSequence(s Sequence, labels, rowText []Size) SequenceDiagram {
	d := SequenceDiagram{Participants: make([]Box, len(labels)), Rows: make([]SequencePlacedRow, len(rowText))}
	widths, gaps := make([]float32, len(labels)), make([]float32, max(0, len(labels)-1))
	var headerH, left, right, maxFragmentWidth float32
	for i, b := range labels {
		widths[i] = max(78, b.W+22)
		headerH = max(headerH, b.H+18)
		if i > 0 {
			gaps[i-1] = 42
		}
	}
	for i, row := range s.Rows {
		w := rowText[i].W
		switch row.Kind {
		case Fragment, Branch:
			maxFragmentWidth = max(maxFragmentWidth, w+24)
		case Message, Note:
			a, b := min(row.From, row.To), max(row.From, row.To)
			switch {
			case a < b:
				perGap := (w + 34) / float32(b-a)
				for j := a; j < b; j++ {
					gaps[j] = max(gaps[j], perGap-(widths[j]+widths[j+1])/2)
				}
			case row.NoteSide < 0:
				if a == 0 {
					left = max(left, w+29)
				} else {
					gaps[a-1] = max(gaps[a-1], w+24)
				}
			case a == len(labels)-1:
				right = max(right, w+29)
			default:
				gaps[a] = max(gaps[a], w+24)
			}
			if row.Kind == Note && row.NoteSide == 0 && a == b {
				if a == 0 {
					left = max(left, (w-widths[0])/2+12)
				}
				if b == len(labels)-1 {
					right = max(right, (w-widths[b])/2+12)
				}
			}
		}
	}
	x := float32(22) + left
	for i, w := range widths {
		d.Participants[i] = Box{Point{x, 14}, Size{w, headerH}}
		x += w
		if i < len(gaps) {
			x += gaps[i]
		}
	}
	d.W = max(x+22+right, maxFragmentWidth+60)
	d.LifeEnd = 14 + headerH
	y := d.LifeEnd + 12
	center := func(i int) float32 { p := d.Participants[i]; return p.X + p.W/2 }
	var stack []int
	for i, row := range s.Rows {
		label := rowText[i]
		placed := &d.Rows[i]
		inset := float32(9 + 7*len(stack))
		switch row.Kind {
		case Message:
			a, b := center(row.From), center(row.To)
			placed.Label = Box{Point{(a + b - label.W) / 2, y}, label}
			line := y + label.H + 6
			placed.Path = []Point{{a, line}, {b, line}}
			if a == b {
				placed.Label.X = a + 12
				b = a + max(32, label.W+16)
				placed.Path = []Point{{a, line}, {b, line}, {b, line + 16}, {a, line + 16}}
				line += 16
			}
			y = line + 16
		case Note:
			a, b := min(center(row.From), center(row.To)), max(center(row.From), center(row.To))
			x := (a+b-label.W)/2 - 8
			switch row.NoteSide {
			case -1:
				x = a - label.W - 27
			case 1:
				x = b + 11
			}
			placed.Box = Box{Point{x, y}, Size{label.W + 16, label.H + 12}}
			placed.Label = Box{Point{x + 8, y + 6}, label}
			y += placed.Box.H + 14
		case Fragment:
			placed.Box = Box{Point{inset, y}, Size{d.W - 2*inset, 0}}
			placed.Label = Box{Point{inset + 8, y + 6}, label}
			stack = append(stack, i)
			y += label.H + 20
		case Branch:
			inset -= 7
			placed.Path = []Point{{inset, y}, {d.W - inset, y}}
			placed.Label = Box{Point{inset + 8, y + 6}, label}
			y += label.H + 20
		case EndFragment:
			start := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			d.Rows[start].Box.H = y - d.Rows[start].Box.Y + 4
			y += 14
		}
	}
	d.LifeEnd = y
	d.H = y + 14
	return d
}
