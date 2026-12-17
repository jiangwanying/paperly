package mermaid

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestParseFlowchart(t *testing.T) {
	g, err := Parse(`%% A flowchart with Chinese labels
flowchart LR; 开始([开始])-->检查{"输入有效 [吗]?"}
检查 -->|通过| B[保存]; 检查 -.->|"重试 | 返回"| retry-input(重新输入)
B ==>|继续| C((完成)) --- D
D -- "审核" --> 检查
B["保存文档"] %% a later definition updates B
`)
	if err != nil {
		t.Fatal(err)
	}
	wantNodes := []Node{
		{ID: "开始", Label: "开始", Shape: Stadium}, {ID: "检查", Label: "输入有效 [吗]?", Shape: Diamond},
		{ID: "B", Label: "保存文档", Shape: Rectangle}, {ID: "retry-input", Label: "重新输入", Shape: Rounded},
		{ID: "C", Label: "完成", Shape: Circle}, {ID: "D", Label: "D", Shape: Rectangle},
	}
	wantEdges := []Edge{
		{From: 0, To: 1, Label: "", Arrow: true, Style: Solid}, {From: 1, To: 2, Label: "通过", Arrow: true, Style: Solid},
		{From: 1, To: 3, Label: "重试 | 返回", Arrow: true, Style: Dotted}, {From: 2, To: 4, Label: "继续", Arrow: true, Style: Thick},
		{From: 4, To: 5, Label: "", Arrow: false, Style: Solid}, {From: 5, To: 1, Label: "审核", Arrow: true, Style: Solid},
	}
	if g.Direction != Right || !reflect.DeepEqual(g.Nodes, wantNodes) || !reflect.DeepEqual(g.Edges, wantEdges) {
		t.Fatalf("parsed %+v", g)
	}
}

func TestUnsupportedFlowchartFallsBack(t *testing.T) {
	for _, src := range []string{
		"sequenceDiagram\nAlice->>Bob: Hello",
		"flowchart TD\nA-->B\nsubgraph Flow\nC-->D",
		"flowchart TD\nA-->B; classDef danger font-size:14px",
		"flowchart TD\nA-->B\nclick A \"https://example.com\"",
		"flowchart TD\nA[\"A<br>B\"]",
		"flowchart TD\nA[/a/]",
		"flowchart TD\nA -->",
		"flowchart TD\nA[\"unclosed]",
		"flowchart TD\nA%%{init: {}}%%",
		"flowchart TD\n" + strings.Repeat("%", MaxSource),
		"flowchart TD",
	} {
		if g, err := Parse(src); err == nil || len(g.Nodes) != 0 || len(g.Edges) != 0 {
			t.Errorf("expected intact fallback for %.50q, got %+v", src, g)
		}
	}
	var many strings.Builder
	many.WriteString("flowchart TD\n")
	for i := range maxNodes + 1 {
		fmt.Fprintf(&many, "n%d\n", i)
	}
	if _, err := Parse(many.String()); err == nil {
		t.Error("unbounded node count")
	}
}

func TestLayoutFlowchartDirectionsAndEdges(t *testing.T) {
	for _, direction := range []string{"TD", "TB", "LR", "RL", "BT"} {
		t.Run(direction, func(t *testing.T) {
			g, err := Parse("graph " + direction + "\nA-->B-->D; A-->C-->D; D-->A; D-->D; A-->D; A-->B")
			if err != nil {
				t.Fatal(err)
			}
			nodeText := []Size{{18, 14}, {30, 14}, {44, 18}, {18, 14}}
			g.Edges[0].Label = "Long caption on a link"
			edgeText := make([]Size, len(g.Edges))
			edgeText[0] = Size{260, 19}
			d := Layout(g, nodeText, edgeText)
			a, b, dest := d.Nodes[0], d.Nodes[1], d.Nodes[2]
			aligned := a.Y+a.H < b.Y && b.Y+b.H < dest.Y
			switch direction {
			case "LR":
				aligned = a.X+a.W < b.X && b.X+b.W < dest.X
			case "RL":
				aligned = dest.X+dest.W < b.X && b.X+b.W < a.X
			case "BT":
				aligned = dest.Y+dest.H < b.Y && b.Y+b.H < a.Y
			}
			if !aligned || len(d.Edges) != len(g.Edges) {
				t.Fatalf("wrong direction or missing edges: %+v", d)
			}
			insideDiagram := func(p Point) bool { return 0 <= p.X && p.X <= d.W && 0 <= p.Y && p.Y <= d.H }
			for i, edge := range d.Edges {
				from, to := d.Nodes[g.Edges[i].From], d.Nodes[g.Edges[i].To]
				onBorder := func(p Point, b Box) bool {
					return p.X >= b.X && p.X <= b.X+b.W && p.Y >= b.Y && p.Y <= b.Y+b.H &&
						(p.X == b.X || p.X == b.X+b.W || p.Y == b.Y || p.Y == b.Y+b.H)
				}
				if len(edge.Path) < 2 || !onBorder(edge.Path[0], from) || !onBorder(edge.Path[len(edge.Path)-1], to) {
					t.Fatalf("edge %d lacks node ports: %+v", i, edge.Path)
				}
				for j := 1; j < len(edge.Path); j++ {
					p, q := edge.Path[j-1], edge.Path[j]
					if !insideDiagram(p) || !insideDiagram(q) || p == q || (p.X != q.X && p.Y != q.Y) {
						t.Fatalf("edge %d has invalid segment: %v to %v", i, p, q)
					}
				}
			}
			label := d.Edges[0].Label
			if !insideDiagram(label.Point) || !insideDiagram(Point{label.X + label.W, label.Y + label.H}) {
				t.Fatalf("caption is clipped: %+v", label)
			}
		})
	}
}
