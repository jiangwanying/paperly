package mermaid

import (
	"math"
	"slices"
)

type Point struct{ X, Y float32 }
type Size struct{ W, H float32 }
type Box struct {
	Point // upper left corner
	Size
}

type PositionedEdge struct {
	Path  []Point
	Label Box
}

type Diagram struct {
	Size
	Nodes  []Box
	Groups []Box
	Edges  []PositionedEdge
}

const (
	margin  = 14
	nodeGap = 30
	laneGap = 12
)

// Layout assigns ranks to a parsed graph and routes edges between the ranks.
// nodeText and edgeText contain the measured label sizes in graph order.
func Layout(g Graph, nodeText, edgeText []Size) Diagram {
	return LayoutWithGroups(g, nodeText, edgeText, make([]Size, len(g.Groups)))
}

func layoutFlat(g Graph, nodeSizes, edgeText []Size) Diagram {
	if len(g.Nodes) == 0 {
		return Diagram{}
	}
	ranks := graphRanks(g)
	layers := make([][]int, slices.Max(ranks)+1)
	for i, rank := range ranks {
		layers[rank] = append(layers[rank], i)
	}

	horizontal := g.Direction == Right || g.Direction == Left
	// Work in coordinates for a top-down diagram. Swap the axes for
	// horizontal diagrams, keeping their glyphs and shapes upright.
	orient := func(s Size) Size {
		if horizontal {
			return Size{s.H, s.W}
		}
		return s
	}
	d := Diagram{Nodes: make([]Box, len(g.Nodes)), Edges: make([]PositionedEdge, len(g.Edges))}
	rowHeights := make([]float32, len(layers))
	rowWidths := make([]float32, len(layers))
	for rank, layer := range layers {
		for _, i := range layer {
			s := orient(nodeSizes[i])
			d.Nodes[i].Size = s
			rowWidths[rank] += s.W + nodeGap
			rowHeights[rank] = max(rowHeights[rank], s.H)
		}
		rowWidths[rank] -= nodeGap
	}
	contentWidth := slices.Max(rowWidths)

	type routing struct {
		fromLane, toLane int
		outer            bool
	}
	routes := make([]routing, len(g.Edges))
	// Positions of the lanes in each gap, calculated below from their height.
	lanes := make([][]float32, len(layers)+1)
	nextLane := func(gap int, size float32) int {
		lane := len(lanes[gap])
		lanes[gap] = append(lanes[gap], size)
		return lane
	}
	seen := make(map[[2]int]bool)
	for i, edge := range g.Edges {
		fromGap, toGap := ranks[edge.From]+1, ranks[edge.To]
		pair := [2]int{edge.From, edge.To}
		outer := fromGap != toGap || seen[pair]
		seen[pair] = true
		label := orient(edgeText[i])
		r := routing{outer: outer}
		if outer {
			r.fromLane = nextLane(fromGap, 0)
			r.toLane = nextLane(toGap, 0)
		} else {
			r.fromLane = nextLane(fromGap, label.H+4)
		}
		routes[i] = r
	}

	y := float32(margin)
	for gap, sizes := range lanes {
		if len(sizes) != 0 {
			y += laneGap
			for lane, height := range sizes {
				lanes[gap][lane] = y + height/2
				y += height + laneGap
			}
		} else if gap > 0 && gap < len(layers) {
			y += nodeGap
		}
		if gap == len(layers) {
			break
		}
		x := margin + (contentWidth-rowWidths[gap])/2
		for _, i := range layers[gap] {
			box := &d.Nodes[i]
			box.Point = Point{x, y + (rowHeights[gap]-box.H)/2}
			x += box.W + nodeGap
		}
		y += rowHeights[gap]
	}
	d.Size = Size{contentWidth + 2*margin, y + margin}

	rightmost := float32(margin) + contentWidth
	outside := rightmost + nodeGap
	for i, edge := range g.Edges {
		a, b := d.Nodes[edge.From], d.Nodes[edge.To]
		start, end := Point{a.X + a.W/2, a.Y + a.H}, Point{b.X + b.W/2, b.Y}
		r := routes[i]
		fromY := lanes[ranks[edge.From]+1][r.fromLane]
		points := []Point{start, {start.X, fromY}}
		label := orient(edgeText[i])
		var labelCenter Point
		if r.outer {
			toY := lanes[ranks[edge.To]][r.toLane]
			points = append(points, Point{outside, fromY}, Point{outside, toY}, Point{end.X, toY})
			labelCenter = Point{outside + label.W/2 + 7, (fromY + toY) / 2}
			outside += max(laneGap, label.W+14)
		} else {
			points = append(points, Point{end.X, fromY})
			labelCenter = Point{(start.X + end.X) / 2, fromY}
		}
		points = append(points, end)
		d.Edges[i].Path = slices.Compact(points)
		for _, point := range d.Edges[i].Path {
			d.W = max(d.W, point.X+margin)
		}
		if edge.Label != "" {
			d.Edges[i].Label = Box{Point{labelCenter.X - label.W/2, labelCenter.Y - label.H/2}, label}
		}
	}

	d.fitLabels(g.Edges)

	reverse := g.Direction == Up || g.Direction == Left
	if reverse || horizontal {
		transform := func(p Point) Point {
			if reverse {
				p.Y = d.H - p.Y
			}
			if horizontal {
				p.X, p.Y = p.Y, p.X
			}
			return p
		}
		transformBox := func(b Box) Box {
			if reverse {
				b.Y += b.H
			}
			return Box{transform(b.Point), orient(b.Size)}
		}
		for i, box := range d.Nodes {
			d.Nodes[i] = transformBox(box)
		}
		for i := range d.Edges {
			edge := &d.Edges[i]
			edge.Label = transformBox(edge.Label)
			for j, point := range edge.Path {
				edge.Path[j] = transform(point)
			}
		}
		d.Size = orient(d.Size)
	}
	return d
}

// Labels can extend past the nodes, particularly on a single straight
// connector with a long caption. Include them in the diagram's bounds.
func (d *Diagram) fitLabels(edges []Edge) {
	var minX, minY float32
	for i, edge := range edges {
		if edge.Label == "" {
			continue
		}
		b := d.Edges[i].Label
		minX, minY = min(minX, b.X-margin), min(minY, b.Y-margin)
		d.W, d.H = max(d.W, b.X+b.W+margin), max(d.H, b.Y+b.H+margin)
	}
	if minX == 0 && minY == 0 {
		return
	}
	d.shift(minX, minY)
}

func (d *Diagram) shift(minX, minY float32) {
	d.W, d.H = d.W-minX, d.H-minY
	for i := range d.Groups {
		d.Groups[i].X -= minX
		d.Groups[i].Y -= minY
	}
	for i := range d.Nodes {
		d.Nodes[i].X -= minX
		d.Nodes[i].Y -= minY
	}
	for i := range d.Edges {
		edge := &d.Edges[i]
		edge.Label.X -= minX
		edge.Label.Y -= minY
		for j := range edge.Path {
			edge.Path[j].X -= minX
			edge.Path[j].Y -= minY
		}
	}
}

func nodeSize(shape Shape, text Size) Size {
	size := Size{max(56, text.W+28), max(34, text.H+16)}
	switch shape {
	case Diamond:
		// The whole label rectangle has to fit within the sloping sides.
		size = Size{max(72, 2*text.W+20), max(46, 2*text.H+12)}
	case Stadium:
		size.W = max(size.W, text.W+size.H+12)
	case StateStart, StateEnd:
		return Size{24, 24}
	case Circle:
		d := max(44, float32(math.Hypot(float64(text.W), float64(text.H)))+18)
		size = Size{d, d}
	}
	return size
}

// graphRanks ignores DFS back edges while assigning ranks. Layout still
// renders those edges, using the space outside the layers for their return.
func graphRanks(g Graph) []int {
	out := make([][]int, len(g.Nodes))
	for i, edge := range g.Edges {
		out[edge.From] = append(out[edge.From], i)
	}
	state := make([]uint8, len(g.Nodes))
	backEdge := make([]bool, len(g.Edges))
	order := make([]int, 0, len(g.Nodes))
	var visit func(int)
	visit = func(i int) {
		state[i] = 1
		for _, j := range out[i] {
			to := g.Edges[j].To
			switch state[to] {
			case 0:
				visit(to)
			case 1:
				backEdge[j] = true
			}
		}
		state[i] = 2
		order = append(order, i)
	}
	for i := range g.Nodes {
		if state[i] == 0 {
			visit(i)
		}
	}
	ranks := make([]int, len(g.Nodes))
	for _, i := range slices.Backward(order) {
		for _, j := range out[i] {
			if !backEdge[j] {
				to := g.Edges[j].To
				ranks[to] = max(ranks[to], ranks[i]+1)
			}
		}
	}
	return ranks
}
