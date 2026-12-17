package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"paperly/internal/mermaid"
)

type sequenceChart struct {
	sequence           mermaid.Sequence
	layout             mermaid.SequenceDiagram
	participants, rows []*ui.TextLayout
	description        string
}

func makeSequence(s mermaid.Sequence, fontSize float32) *sequenceChart {
	d := &sequenceChart{sequence: s, participants: make([]*ui.TextLayout, len(s.Participants)), rows: make([]*ui.TextLayout, len(s.Rows))}
	participants, rows := make([]mermaid.Size, len(s.Participants)), make([]mermaid.Size, len(s.Rows))
	names := make([]string, len(s.Participants))
	for i, p := range s.Participants {
		d.participants[i], participants[i] = shapeFlowLabel(p.Label, fontSize*0.9, 150)
		names[i] = p.Label
	}
	for i, row := range s.Rows {
		if row.Text != "" {
			d.rows[i], rows[i] = shapeFlowLabel(row.Text, fontSize*0.81, 220)
		}
	}
	d.layout = mermaid.LayoutSequence(s, participants, rows)
	d.description = strings.Join(names, ", ")
	return d
}

func (d *sequenceChart) size() mermaid.Size { return d.layout.Size }

func (d *sequenceChart) draw(p *ui.Painter, x, y float32, t *ui.Theme) {
	for i, row := range d.sequence.Rows {
		if row.Kind == mermaid.Fragment {
			r := mermaidRect(d.layout.Rows[i].Box, x, y)
			p.Fill(r, t.Accent.Alpha(0.035), 5)
			p.Stroke(r, t.Border, 5, 1)
		}
	}
	for _, box := range d.layout.Participants {
		cx := box.X + box.W/2
		life := []mermaid.Point{{X: cx, Y: box.Y + box.H}, {X: cx, Y: d.layout.LifeEnd}}
		strokeMermaidPath(p, x, y, life, 1, t.TextMuted.Alpha(0.65), []float32{4, 4})
	}
	for i, box := range d.layout.Participants {
		r := mermaidRect(box, x, y)
		style := mermaid.Style{}
		shape := mermaid.Rectangle
		if d.sequence.Participants[i].Actor {
			shape = mermaid.Rounded
		}
		drawFlowNode(p, r, shape, style, t)
		drawMermaidLabel(p, d.participants[i], r, t.Text)
	}
	for i, row := range d.sequence.Rows {
		placed := d.layout.Rows[i]
		label := d.rows[i]
		r := mermaidRect(placed.Label, x, y)
		switch row.Kind {
		case mermaid.Message:
			style := mermaid.Solid
			if row.Dotted {
				style = mermaid.Dotted
			}
			drawFlowEdge(p, x, y, placed.Path, mermaid.Edge{Arrow: !row.NoArrow, Style: style}, t.Text)
		case mermaid.Note:
			box := mermaidRect(placed.Box, x, y)
			p.Fill(box, t.Background, 4)
			p.Fill(box, t.Accent.Alpha(0.12), 4)
			p.Stroke(box, t.Accent.Alpha(0.7), 4, 1)
		case mermaid.Fragment, mermaid.Branch:
			if row.Kind == mermaid.Branch {
				strokeMermaidPath(p, x, y, placed.Path, 1, t.TextMuted, []float32{4, 4})
			}
			r.X, r.Y, r.W, r.H = r.X-5, r.Y-2, r.W+10, r.H+4
			p.Fill(r, t.Background, 3)
			p.Fill(r, t.Accent.Alpha(0.10), 3)
		}
		if label != nil {
			if row.Kind == mermaid.Message {
				p.Fill(r, t.Background, 3)
			}
			drawMermaidLabel(p, label, r, t.Text)
		}
	}
}
