package mermaid

const groupPadding = 16

// LayoutWithGroups gives each group its own layout, then positions the group
// as a single item in its parent. Edges may address any visible node or group.
func LayoutWithGroups(g Graph, nodeText, edgeText, groupText []Size) Diagram {
	sizes := make([]Size, len(g.Nodes))
	for i, node := range g.Nodes {
		sizes[i] = nodeSize(node.Shape, nodeText[i])
	}
	if len(g.Groups) == 0 {
		d := layoutFlat(g, sizes, edgeText)
		placeEdgeLabels(&d, g, edgeText, nil)
		return d
	}

	d := Diagram{Nodes: make([]Box, len(g.Nodes)), Groups: make([]Box, len(g.Groups)), Edges: make([]PositionedEdge, len(g.Edges))}
	groupSizes := make([]Size, len(g.Groups))
	// Children are declared after their parents.
	for parent := len(g.Groups); parent >= 0; parent-- {
		entities, graph, captions := compoundLayer(g, parent, edgeText)
		boxes := make([]Size, len(entities))
		for i, entity := range entities {
			if entity.group {
				boxes[i] = groupSizes[entity.index]
			} else {
				boxes[i] = sizes[entity.index]
			}
		}
		placed := layoutFlat(graph, boxes, captions)
		if parent == 0 {
			d.Size = placed.Size
		} else {
			header := groupText[parent-1]
			width := max(placed.W, header.W+2*groupPadding, 88)
			groupSizes[parent-1] = Size{width, max(44, placed.H+header.H+groupPadding)}
			for i := range placed.Nodes {
				placed.Nodes[i].X += (width - placed.W) / 2
				placed.Nodes[i].Y += header.H + groupPadding
			}
		}
		for i, entity := range entities {
			box := placed.Nodes[i]
			if entity.group {
				d.Groups[entity.index] = box
			} else {
				d.Nodes[entity.index] = box
			}
		}
	}
	// Parent boxes become absolute before their descendants.
	for i, group := range g.Groups {
		if group.Parent != 0 {
			b := d.Groups[group.Parent-1]
			d.Groups[i].X += b.X
			d.Groups[i].Y += b.Y
		}
	}
	for i, node := range g.Nodes {
		if node.GroupRef != 0 {
			d.Nodes[i] = d.Groups[node.GroupRef-1]
		} else if node.Group != 0 {
			b := d.Groups[node.Group-1]
			d.Nodes[i].X += b.X
			d.Nodes[i].Y += b.Y
		}
	}
	headers := make([]Box, len(g.Groups))
	for i, b := range d.Groups {
		headers[i] = Box{Point{b.X + groupPadding/2, b.Y + 4}, Size{b.W - groupPadding, groupText[i].H + 8}}
	}
	routeCompound(&d, g, headers)
	placeEdgeLabels(&d, g, edgeText, headers)
	return d
}

type layerItem struct {
	index int
	group bool
}

func compoundLayer(g Graph, parent int, edgeText []Size) ([]layerItem, Graph, []Size) {
	layer := Graph{Direction: groupDirection(g, parent)}
	var entities []layerItem
	indices := map[layerItem]int{}
	add := func(entity layerItem) {
		indices[entity] = len(entities)
		entities = append(entities, entity)
		layer.Nodes = append(layer.Nodes, Node{})
	}
	for i, group := range g.Groups {
		if group.Parent == parent {
			add(layerItem{i, true})
		}
	}
	for i, node := range g.Nodes {
		if node.Group == parent && node.GroupRef == 0 {
			add(layerItem{i, false})
		}
	}
	immediate := func(i int) (int, bool) {
		node := g.Nodes[i]
		if node.GroupRef == parent && parent != 0 {
			return 0, false
		}
		if node.Group == parent && node.GroupRef == 0 {
			return indices[layerItem{i, false}], true
		}
		gid := node.Group
		if node.GroupRef != 0 {
			gid = node.GroupRef
		}
		for gid > 0 {
			up := g.Groups[gid-1].Parent
			if up == parent {
				return indices[layerItem{gid - 1, true}], true
			}
			gid = up
		}
		return 0, false
	}
	pairs := make(map[[2]int]int)
	var captions []Size
	for i, e := range g.Edges {
		from, a := immediate(e.From)
		to, b := immediate(e.To)
		if !a || !b || from == to {
			continue
		}
		key := [2]int{from, to}
		index, found := pairs[key]
		if !found {
			index = len(layer.Edges)
			pairs[key] = index
			layer.Edges = append(layer.Edges, Edge{From: from, To: to})
			captions = append(captions, Size{})
		}
		if label := edgeText[i]; label.W > 0 {
			slot := &captions[index]
			slot.W, slot.H = max(slot.W, label.W+12), max(slot.H, label.H+12)
		}
	}
	return entities, layer, captions
}

func groupDirection(g Graph, group int) Direction {
	for group > 0 {
		item := g.Groups[group-1]
		if item.HasDirection {
			return item.Direction
		}
		group = item.Parent
	}
	return g.Direction
}
