package mermaid

import "slices"

func overlap(a, b Box) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

func grow(b Box, pad float32) Box {
	return Box{Point{b.X - pad, b.Y - pad}, Size{b.W + 2*pad, b.H + 2*pad}}
}

func inside(p Point, b Box) bool {
	return p.X > b.X && p.X < b.X+b.W && p.Y > b.Y && p.Y < b.Y+b.H
}

func segmentHits(a, b Point, box Box) bool {
	if a.X == b.X {
		return a.X > box.X && a.X < box.X+box.W && min(a.Y, b.Y) < box.Y+box.H && max(a.Y, b.Y) > box.Y
	}
	return a.Y > box.Y && a.Y < box.Y+box.H && min(a.X, b.X) < box.X+box.W && max(a.X, b.X) > box.X
}

func ports(b Box, dir Direction, shift float32) (Point, Point) {
	switch dir {
	case Right:
		return Point{b.X + b.W, b.Y + b.H/2 + shift}, Point{b.X + b.W + 8, b.Y + b.H/2 + shift}
	case Left:
		return Point{b.X, b.Y + b.H/2 + shift}, Point{b.X - 8, b.Y + b.H/2 + shift}
	case Up:
		return Point{b.X + b.W/2 + shift, b.Y}, Point{b.X + b.W/2 + shift, b.Y - 8}
	default:
		return Point{b.X + b.W/2 + shift, b.Y + b.H}, Point{b.X + b.W/2 + shift, b.Y + b.H + 8}
	}
}

func opposed(d Direction) Direction {
	return [...]Direction{Up, Left, Down, Right}[d]
}

func routeCompound(d *Diagram, g Graph, headers []Box) {
	type pair = [2]int
	counts, used := map[pair]int{}, map[pair]int{}
	parallel := make(map[pair][][]Point)
	for _, edge := range g.Edges {
		counts[pair{edge.From, edge.To}]++
	}
	usedGroupPort := make(map[[2]int]int)
	for i, edge := range g.Edges {
		a, b := d.Nodes[edge.From], d.Nodes[edge.To]
		from, to := g.Nodes[edge.From], g.Nodes[edge.To]
		dir := g.Direction
		if from.Group == to.Group && from.GroupRef == 0 && to.GroupRef == 0 {
			dir = groupDirection(g, from.Group)
		}
		key := pair{edge.From, edge.To}
		lane := used[key]
		used[key]++
		shift := (float32(lane) - float32(counts[key]-1)/2) * 7
		send, receive := dir, opposed(dir)
		// Attach along the reading direction. Self edges join two sides.
		if edge.From == edge.To {
			receive = Right
			if send == Right {
				receive = Down
			}
		}
		if from.GroupRef != 0 && send == Up {
			send = Right
		}
		if to.GroupRef != 0 && receive == Up {
			receive = Left
		}
		for index, item := range []struct {
			group int
			dir   Direction
		}{{from.GroupRef, send}, {to.GroupRef, receive}} {
			if item.group == 0 {
				continue
			}
			k := [2]int{item.group, int(item.dir)}
			position := usedGroupPort[k]
			usedGroupPort[k]++
			if index == 0 && position > 0 {
				shift += float32((position+1)/2) * 6
			}
		}
		maxShift := min(a.W, a.H, b.W, b.H)/2 - 6
		shift = max(-maxShift, min(maxShift, shift))
		start, first := ports(a, send, shift)
		end, last := ports(b, receive, shift)
		obstacles := make([]Box, 0, len(d.Nodes)+len(headers))
		for j, node := range g.Nodes {
			if node.GroupRef == 0 {
				obstacles = append(obstacles, grow(d.Nodes[j], 5))
			}
		}
		for j, h := range headers {
			if j+1 != from.GroupRef && j+1 != to.GroupRef {
				obstacles = append(obstacles, grow(h, 4))
			}
		}
		// A group endpoint connects to its boundary rather than cutting
		// through the group itself on the way in or out.
		if from.GroupRef != 0 && !inside(last, a) {
			obstacles = append(obstacles, a)
		}
		if to.GroupRef != 0 && !inside(first, b) && from.GroupRef != to.GroupRef {
			obstacles = append(obstacles, b)
		}
		path := routeOrthogonal(first, last, obstacles, shift)
		path = separateParallelPath(path, obstacles, parallel[key])
		if counts[key] > 1 {
			parallel[key] = append(parallel[key], path)
		}
		d.Edges[i].Path = simplifyPath(append(append([]Point{start}, path...), end))
	}
}

// Use a separate rail where the obstacle router gave parallel edges a
// shared segment. The short jogs keep the original endpoint ports intact.
func separateParallelPath(path []Point, obstacles []Box, prior [][]Point) []Point {
	if len(prior) == 0 {
		return path
	}
	out := []Point{path[0]}
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		if manhattan(a, b) >= 18 && sharesRail(a, b, prior) {
			for _, offset := range []float32{-7, 7, -14, 14, -21, 21} {
				c, d := a, b
				if a.X == b.X {
					c.X, d.X = a.X+offset, b.X+offset
				} else {
					c.Y, d.Y = a.Y+offset, b.Y+offset
				}
				if sharesRail(c, d, prior) || slices.ContainsFunc(obstacles, func(o Box) bool {
					return segmentHits(a, c, o) || segmentHits(c, d, o) || segmentHits(d, b, o)
				}) {
					continue
				}
				out = append(out, c, d)
				break
			}
		}
		out = append(out, b)
	}
	return simplifyPath(out)
}

func sharesRail(a, b Point, prior [][]Point) bool {
	for _, path := range prior {
		for i := 1; i < len(path); i++ {
			c, d := path[i-1], path[i]
			if a.X == b.X && a.X == c.X && c.X == d.X &&
				min(max(a.Y, b.Y), max(c.Y, d.Y))-max(min(a.Y, b.Y), min(c.Y, d.Y)) >= 12 {
				return true
			}
			if a.Y == b.Y && a.Y == c.Y && c.Y == d.Y &&
				min(max(a.X, b.X), max(c.X, d.X))-max(min(a.X, b.X), min(c.X, d.X)) >= 12 {
				return true
			}
		}
	}
	return false
}

func routeOrthogonal(a, b Point, boxes []Box, shift float32) []Point {
	clear := func(a, b Point) bool {
		for _, box := range boxes {
			if segmentHits(a, b, box) {
				return false
			}
		}
		return true
	}
	var best []Point
	dist := float32(1e9)
	try := func(path ...Point) {
		length := float32(0)
		for i := 1; i < len(path); i++ {
			if !clear(path[i-1], path[i]) {
				return
			}
			length += manhattan(path[i-1], path[i])
		}
		if length < dist {
			best, dist = path, length
		}
	}
	midX, midY := (a.X+b.X)/2+shift, (a.Y+b.Y)/2+shift
	try(a, Point{a.X, midY}, Point{b.X, midY}, b)
	try(a, Point{midX, a.Y}, Point{midX, b.Y}, b)
	if best != nil {
		return best
	}
	try(a, Point{a.X, b.Y}, b)
	try(a, Point{b.X, a.Y}, b)
	for _, o := range boxes {
		for _, x := range []float32{o.X - 2, o.X + o.W + 2} {
			try(a, Point{x, a.Y}, Point{x, b.Y}, b)
		}
		for _, y := range []float32{o.Y - 2, o.Y + o.H + 2} {
			try(a, Point{a.X, y}, Point{b.X, y}, b)
		}
	}
	if best != nil {
		return best
	}
	if path := findGridPath(a, b, boxes); path != nil {
		return path
	}
	return []Point{a, {a.X, b.Y}, b}
}

func findGridPath(a, b Point, boxes []Box) []Point {
	xs, ys := []float32{a.X, b.X}, []float32{a.Y, b.Y}
	for _, box := range boxes {
		xs = append(xs, box.X, box.X+box.W)
		ys = append(ys, box.Y, box.Y+box.H)
	}
	slices.Sort(xs)
	slices.Sort(ys)
	xs, ys = slices.Compact(xs), slices.Compact(ys)
	index := func(p Point) int {
		x, _ := slices.BinarySearch(xs, p.X)
		y, _ := slices.BinarySearch(ys, p.Y)
		return y*len(xs) + x
	}
	start, end := index(a), index(b)
	// Rasterize obstacles on the compressed grid. Each entry describes
	// its point and the segment to the next point in either axis.
	type cell struct{ block, right, down bool }
	cells := make([]cell, len(xs)*len(ys))
	id := func(x, y int) int { return y*len(xs) + x }
	for _, box := range boxes {
		x0, _ := slices.BinarySearch(xs, box.X)
		x1, _ := slices.BinarySearch(xs, box.X+box.W)
		y0, _ := slices.BinarySearch(ys, box.Y)
		y1, _ := slices.BinarySearch(ys, box.Y+box.H)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c := &cells[id(x, y)]
				if x0 < x && x < x1 {
					c.block = c.block || (y0 < y && y < y1)
					c.down = c.down || y < y1
				}
				if y0 < y && y < y1 && x < x1 {
					c.right = true
				}
			}
		}
	}
	prev := make([]int, len(cells))
	for i := range prev {
		prev[i] = -1
	}
	prev[start] = start
	queue := []int{start}
	add := func(from, to int) {
		if prev[to] < 0 && !cells[to].block {
			prev[to] = from
			queue = append(queue, to)
		}
	}
	for len(queue) > 0 && prev[end] < 0 {
		i := queue[0]
		queue = queue[1:]
		x, y := i%len(xs), i/len(xs)
		if x+1 < len(xs) && !cells[i].right {
			add(i, i+1)
		}
		if x > 0 && !cells[i-1].right {
			add(i, i-1)
		}
		if y+1 < len(ys) && !cells[i].down {
			add(i, i+len(xs))
		}
		if y > 0 && !cells[i-len(xs)].down {
			add(i, i-len(xs))
		}
	}
	if prev[end] < 0 {
		return nil
	}
	var path []Point
	for i := end; ; i = prev[i] {
		path = append(path, Point{xs[i%len(xs)], ys[i/len(xs)]})
		if i == start {
			break
		}
	}
	slices.Reverse(path)
	return simplifyPath(path)
}

func manhattan(a, b Point) float32 { return max(a.X-b.X, b.X-a.X) + max(a.Y-b.Y, b.Y-a.Y) }

func simplifyPath(path []Point) []Point {
	var out []Point
	for _, p := range path {
		if n := len(out); n > 0 {
			b := out[n-1]
			if p == b {
				continue
			}
			if n > 1 {
				a := out[n-2]
				if manhattan(a, b)+manhattan(b, p) == manhattan(a, p) && (a.X == b.X && b.X == p.X || a.Y == b.Y && b.Y == p.Y) {
					out = out[:n-1]
				}
			}
		}
		out = append(out, p)
	}
	return out
}

func placeEdgeLabels(d *Diagram, g Graph, sizes []Size, headers []Box) {
	obstacles := append([]Box(nil), headers...)
	for i, b := range d.Nodes {
		if g.Nodes[i].GroupRef == 0 {
			obstacles = append(obstacles, grow(b, 3))
		}
	}
	for i, edge := range g.Edges {
		if edge.Label == "" {
			continue
		}
		size, path := sizes[i], d.Edges[i].Path
		if len(path) < 2 {
			continue
		}
		var label Box
		found := false
		type segment struct{ a, b Point }
		segs := make([]segment, 0, len(path))
		for j := 1; j < len(path); j++ {
			segs = append(segs, segment{path[j-1], path[j]})
		}
		slices.SortStableFunc(segs, func(a, b segment) int {
			if manhattan(a.a, a.b) > manhattan(b.a, b.b) {
				return -1
			}
			if manhattan(a.a, a.b) < manhattan(b.a, b.b) {
				return 1
			}
			return 0
		})
		for _, s := range segs {
			for _, fraction := range []float32{.5, .3, .7, .15, .85} {
				cx, cy := s.a.X+(s.b.X-s.a.X)*fraction, s.a.Y+(s.b.Y-s.a.Y)*fraction
				for _, offset := range []float32{-1, 1, 0} {
					px, py := cx-size.W/2, cy-size.H/2
					if s.a.X == s.b.X {
						px += offset * (size.W/2 + 3)
					} else {
						py += offset * (size.H/2 + 3)
					}
					b := Box{Point{px, py}, size}
					if !slices.ContainsFunc(obstacles, func(o Box) bool { return overlap(b, o) }) {
						label, found = b, true
						break
					}
				}
				if found {
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			label = Box{Point{d.W + 8, (path[0].Y + path[len(path)-1].Y - size.H) / 2}, size}
			d.W += size.W + 16
		}
		d.Edges[i].Label = label
		obstacles = append(obstacles, grow(label, 2))
	}
	d.fitLabels(g.Edges)
	fitPaths(d)
}

func fitPaths(d *Diagram) {
	minX, minY := float32(0), float32(0)
	for _, e := range d.Edges {
		for _, p := range e.Path {
			minX, minY = min(minX, p.X-margin), min(minY, p.Y-margin)
			d.W, d.H = max(d.W, p.X+margin), max(d.H, p.Y+margin)
		}
	}
	if minX == 0 && minY == 0 {
		return
	}
	d.shift(minX, minY)
}
