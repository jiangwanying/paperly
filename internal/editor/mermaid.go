package editor

import (
	"errors"
	"image/color"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"paperly/internal/mermaid"
	"paperly/locales"
)

type mermaidDrawing interface {
	size() mermaid.Size
	draw(*ui.Painter, float32, float32, *ui.Theme)
}

type mermaidPreview struct {
	diagram                  mermaidDrawing
	diagnostic               *mermaid.Diagnostic
	kind, title, description string
}

type flowchart struct {
	graph               mermaid.Graph
	diagram             mermaid.Diagram
	nodes, tags, groups []*ui.TextLayout
}

func (f *flowchart) size() mermaid.Size { return f.diagram.Size }

func (e *Editor) mermaidBlock(c *ui.Context, b *markdown.CodeBlockView) {
	if b.Open || b.Info != b.Language {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	source := b.Code()
	preview, found := e.mermaidCharts[source]
	if !found {
		preview = buildMermaidPreview(source, e.sh.Size)
		if len(source) <= mermaid.MaxSource {
			if e.mermaidCharts == nil || len(e.mermaidCharts) >= 32 {
				e.mermaidCharts = make(map[string]mermaidPreview)
			}
			e.mermaidCharts[source] = preview
		}
	}
	if preview.diagnostic != nil {
		if e.printWidth == 0 {
			e.mermaidDiagnostic(c, b, preview.diagnostic)
		}
		markdown.DefaultCodeBlock(c, b)
		return
	}

	label := locales.MermaidFlowchart()
	switch preview.kind {
	case "sequenceDiagram":
		label = locales.MermaidSequence()
	case "stateDiagram", "stateDiagram-v2":
		label = locales.MermaidState()
	}
	if preview.title != "" {
		label = preview.title
	}
	size, t := preview.diagram.size(), e.ui
	draw := func(c *ui.Context, scale float32) {
		ui.Box(c).Size(size.W*scale, size.H*scale).Shrink(0).
			Role(ui.RoleImage).Label(label).Description(preview.description).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.Transform(ui.Scaling(scale, scale), r.X, r.Y, func() {
					preview.diagram.draw(p, r.X, r.Y, t)
				})
			})
	}
	switch {
	case e.printWidth > 0:
		scale := min(1, e.printWidth/size.W)
		ui.Row(c).AlignSelf(ui.Stretch).Justify(ui.Center).Children(func() { draw(c, scale) })
	case size.W > e.measure():
		ui.ScrollHorizontal(c).AlignSelf(ui.Stretch).MinWidth(0).Children(func() { draw(c, 1) })
	default:
		ui.Row(c).AlignSelf(ui.Stretch).Justify(ui.Center).Children(func() { draw(c, 1) })
	}
}

func (e *Editor) mermaidDiagnostic(c *ui.Context, b *markdown.CodeBlockView, d *mermaid.Diagnostic) {
	line := e.doc.LineOf(e.mermaidBase) - 1 + b.SourceLine() + d.Line
	msg := locales.MermaidInvalid(line)
	switch d.Kind {
	case mermaid.Unsupported:
		msg = locales.MermaidUnsupported(line)
	case mermaid.TooLarge:
		msg = locales.MermaidLimit(line)
	}
	if d.Subject != "" && d.Kind != mermaid.TooLarge {
		subject := []rune(d.Subject)
		if len(subject) > 32 {
			subject = append(subject[:32], '…')
		}
		msg += "  ·  " + string(subject)
	}
	rev := e.doc.Revision()
	ui.Row(c.Key("mermaid-diagnostic")).Wrap().Gap(8).AlignItems(ui.Center).Padding(3, 0, 5, 0).Children(func() {
		ui.Text(c, msg).FontSize(12).TextColor(c.Theme().TextMuted)
		if d.Kind != mermaid.TooLarge {
			ui.Button(c, locales.MermaidEditLine()).FontSize(12).OnClick(func() {
				e.Commit()
				if e.doc.Revision() == rev {
					e.editAtByte(e.doc.OffsetOfLine(line))
				}
			})
		}
	})
}

func buildMermaidPreview(source string, fontSize float32) mermaidPreview {
	out := mermaidPreview{kind: mermaid.Header(source)}
	var err error
	switch out.kind {
	case "sequenceDiagram":
		var s mermaid.Sequence
		s, err = mermaid.ParseSequence(source)
		if err == nil {
			d := makeSequence(s, fontSize)
			out.diagram, out.description = d, d.description
		}
	default:
		var g mermaid.Graph
		switch out.kind {
		case "stateDiagram", "stateDiagram-v2":
			g, err = mermaid.ParseState(source)
		default:
			g, err = mermaid.Parse(source)
		}
		if err == nil {
			out.diagram, out.title = makeFlowchart(g, fontSize), g.Title
			labels := make([]string, 0, len(g.Nodes))
			for _, node := range g.Nodes {
				if node.GroupRef == 0 && node.Label != "" {
					labels = append(labels, node.Label)
				}
			}
			out.description = g.Description
			if out.description == "" {
				out.description = strings.Join(labels, ", ")
			}
		}
	}
	if err != nil && !errors.As(err, &out.diagnostic) {
		out.diagnostic = &mermaid.Diagnostic{Kind: mermaid.Invalid, Line: 1}
	}
	return out
}

func makeFlowchart(g mermaid.Graph, fontSize float32) *flowchart {
	chart := &flowchart{graph: g, nodes: make([]*ui.TextLayout, len(g.Nodes)),
		tags: make([]*ui.TextLayout, len(g.Edges)), groups: make([]*ui.TextLayout, len(g.Groups))}
	nodeSizes, edgeSizes := make([]mermaid.Size, len(g.Nodes)), make([]mermaid.Size, len(g.Edges))
	groupSizes := make([]mermaid.Size, len(g.Groups))
	for i, node := range g.Nodes {
		if node.GroupRef == 0 && node.Label != "" {
			chart.nodes[i], nodeSizes[i] = shapeFlowLabel(node.Label, fontSize*0.9, 180)
		}
	}
	for i, group := range g.Groups {
		chart.groups[i], groupSizes[i] = shapeFlowLabel(group.Label, fontSize*0.85, 200)
	}
	for i, edge := range g.Edges {
		if edge.Label != "" {
			chart.tags[i], edgeSizes[i] = shapeFlowLabel(edge.Label, fontSize*0.78, 150)
			edgeSizes[i].W += 10
			edgeSizes[i].H += 4
		}
	}
	chart.diagram = mermaid.LayoutWithGroups(g, nodeSizes, edgeSizes, groupSizes)
	return chart
}

func shapeFlowLabel(label string, size, wrap float32) (*ui.TextLayout, mermaid.Size) {
	font := ui.Font{Size: size}
	layout := ui.ShapeText(label, font, 0)
	w, h := layout.Size()
	if w > wrap {
		layout = ui.ShapeRichTextWith([]ui.Span{{Text: label}}, font, ui.TextShape{Width: wrap, Align: ui.Center})
		_, h = layout.Size()
		w = wrap
	}
	return layout, mermaid.Size{W: w, H: h}
}

func (f *flowchart) draw(p *ui.Painter, x, y float32, t *ui.Theme) {
	for i, group := range f.graph.Groups {
		r := mermaidRect(f.diagram.Groups[i], x, y)
		fill := diagramColor(group.Style.Fill, t.Surface)
		p.Fill(r, fill, 7)
		dash := group.Style.Dash
		if dash == nil {
			dash = []float32{5, 4}
		}
		strokeMermaidRect(p, r, strokeWidth(group.Style.Width, 1), diagramColor(group.Style.Stroke, t.Border), dash)
		p.TextLayout(f.groups[i], r.X+12, r.Y+7, diagramColor(group.Style.Text, t.Text))
	}
	for i, edge := range f.graph.Edges {
		drawFlowEdge(p, x, y, f.diagram.Edges[i].Path, edge, t.TextMuted)
	}
	for i, node := range f.graph.Nodes {
		if node.GroupRef != 0 {
			continue
		}
		r := mermaidRect(f.diagram.Nodes[i], x, y)
		drawFlowNode(p, r, node.Shape, node.Style, t)
		if label := f.nodes[i]; label != nil {
			drawMermaidLabel(p, label, r, diagramColor(node.Style.Text, t.Text))
		}
	}
	for i, label := range f.tags {
		if label == nil {
			continue
		}
		r := mermaidRect(f.diagram.Edges[i].Label, x, y)
		style := f.graph.Edges[i].Paint
		p.Fill(r, diagramColor(style.Fill, t.Background), 4)
		drawMermaidLabel(p, label, r, diagramColor(style.Text, t.Text))
	}
}

func diagramColor(c *color.NRGBA, fallback ui.Color) ui.Color {
	if c == nil {
		return fallback
	}
	return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func mermaidRect(b mermaid.Box, x, y float32) ui.Rect {
	return ui.Rect{X: x + b.X, Y: y + b.Y, W: b.W, H: b.H}
}

func drawMermaidLabel(p *ui.Painter, label *ui.TextLayout, r ui.Rect, ink ui.Color) {
	w, h := label.Size()
	p.TextLayout(label, r.X+(r.W-w)/2, r.Y+(r.H-h)/2, ink)
}

func strokeWidth(width, fallback float32) float32 {
	if width > 0 {
		return width
	}
	return fallback
}

func drawFlowNode(p *ui.Painter, r ui.Rect, shape mermaid.Shape, style mermaid.Style, t *ui.Theme) {
	fill := diagramColor(style.Fill, t.Surface)
	stroke := diagramColor(style.Stroke, t.Accent)
	width := strokeWidth(style.Width, 1.3)
	if shape == mermaid.StateStart || shape == mermaid.StateEnd {
		r.X, r.Y, r.W, r.H = r.X+3, r.Y+3, r.W-6, r.H-6
		if shape == mermaid.StateEnd {
			p.Stroke(r, stroke, r.W/2, width)
			r.X, r.Y, r.W, r.H = r.X+3, r.Y+3, r.W-6, r.H-6
		}
		p.Fill(r, stroke, r.W/2)
		return
	}
	if shape == mermaid.Diamond {
		points := []mermaid.Point{{X: r.X + r.W/2, Y: r.Y}, {X: r.X + r.W, Y: r.Y + r.H/2}, {X: r.X + r.W/2, Y: r.Y + r.H}, {X: r.X, Y: r.Y + r.H/2}}
		var path ui.Path
		path.MoveTo(points[0].X, points[0].Y)
		for _, pt := range points[1:] {
			path.LineTo(pt.X, pt.Y)
		}
		path.Close()
		p.FillPath(&path, fill)
		if style.Fill == nil {
			p.FillPath(&path, t.Accent.Alpha(0.10))
		}
		if len(style.Dash) == 0 {
			p.StrokePath(&path, width, stroke)
		} else {
			strokeMermaidPath(p, 0, 0, append(points, points[0]), width, stroke, style.Dash)
		}
		return
	}
	radius := float32(0)
	switch shape {
	case mermaid.Rounded:
		radius = 9
	case mermaid.Stadium, mermaid.Circle:
		radius = r.H / 2
	}
	p.Fill(r, fill, radius)
	if style.Fill == nil {
		p.Fill(r, t.Accent.Alpha(0.06), radius)
	}
	if len(style.Dash) == 0 {
		p.Stroke(r, stroke, radius, width)
	} else {
		strokeMermaidRect(p, r, width, stroke, style.Dash)
	}
}

func strokeMermaidRect(p *ui.Painter, r ui.Rect, width float32, ink ui.Color, dash []float32) {
	strokeMermaidPath(p, 0, 0, []mermaid.Point{{X: r.X, Y: r.Y}, {X: r.X + r.W, Y: r.Y}, {X: r.X + r.W, Y: r.Y + r.H}, {X: r.X, Y: r.Y + r.H}, {X: r.X, Y: r.Y}}, width, ink, dash)
}

func drawFlowEdge(p *ui.Painter, x, y float32, points []mermaid.Point, edge mermaid.Edge, ink ui.Color) {
	width := float32(1.45)
	if edge.Style == mermaid.Thick {
		width = 2.5
	}
	width = strokeWidth(edge.Paint.Width, width)
	ink = diagramColor(edge.Paint.Stroke, ink)
	dash := edge.Paint.Dash
	if dash == nil && edge.Style == mermaid.Dotted {
		dash = []float32{3, 4}
	}
	strokeMermaidPath(p, x, y, points, width, ink, dash)
	if len(points) > 1 {
		if edge.Arrow {
			drawMermaidArrow(p, x, y, points[len(points)-2], points[len(points)-1], width, ink)
		}
		if edge.BackArrow {
			drawMermaidArrow(p, x, y, points[1], points[0], width, ink)
		}
	}
}

func strokeMermaidPath(p *ui.Painter, x, y float32, points []mermaid.Point, width float32, ink ui.Color, dash []float32) {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if len(dash) == 0 {
			p.Line(x+a.X, y+a.Y, x+b.X, y+b.Y, width, ink)
			continue
		}
		distance := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
		if distance == 0 {
			continue
		}
		dx, dy := (b.X-a.X)/distance, (b.Y-a.Y)/distance
		for offset, j := float32(0), 0; offset < distance; j++ {
			end := min(offset+dash[j%len(dash)], distance)
			if j%2 == 0 {
				p.Line(x+a.X+dx*offset, y+a.Y+dy*offset, x+a.X+dx*end, y+a.Y+dy*end, width, ink)
			}
			offset = end
		}
	}
}

func drawMermaidArrow(p *ui.Painter, x, y float32, start, end mermaid.Point, width float32, ink ui.Color) {
	dx, dy := flowDirection(start, end)
	ex, ey := x+end.X, y+end.Y
	length := 7 + width
	ax, ay := ex-dx*length, ey-dy*length
	var tip ui.Path
	tip.MoveTo(ex, ey).LineTo(ax+dy*4, ay-dx*4).LineTo(ax-dy*4, ay+dx*4).Close()
	p.FillPath(&tip, ink)
}

// Mermaid lines use horizontal and vertical segments.
func flowDirection(a, b mermaid.Point) (dx, dy float32) {
	switch {
	case b.X > a.X:
		return 1, 0
	case b.X < a.X:
		return -1, 0
	case b.Y > a.Y:
		return 0, 1
	default:
		return 0, -1
	}
}
