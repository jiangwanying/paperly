package mermaid

import (
	"errors"
	"testing"
)

func TestCompoundFlowchartUsesGroupGeometryAndPaint(t *testing.T) {
	g, err := Parse(`flowchart TD
subgraph group1["组一"]
  direction LR
  A["输入内容"] --> B[校验]
end
subgraph group2["组二"]
  C[保存]
  subgraph nested[复核]
    D[完成]
  end
end
B --> |申请| C --> D
D -.->|重试| C
A --> |通知| D
group1 --> group2
classDef status fill:#def,stroke:navy,color:black,stroke-width:2px
B:::status
style group2 fill:lightblue
linkStyle 2 stroke:red
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Groups) != 3 || g.Groups[2].Parent != 2 || g.Nodes[1].Style.Width != 2 || g.Edges[2].Paint.Stroke.R != 255 {
		t.Fatalf("missing group or style: %+v", g)
	}
	nodeText, edgeText := make([]Size, len(g.Nodes)), make([]Size, len(g.Edges))
	groupText := []Size{{75, 20}, {80, 20}, {50, 20}}
	for i := range nodeText {
		nodeText[i] = Size{60, 30}
	}
	for i, e := range g.Edges {
		if e.Label != "" {
			edgeText[i] = Size{70, 21}
		}
	}
	d := LayoutWithGroups(g, nodeText, edgeText, groupText)
	if d.Nodes[1].X <= d.Nodes[0].X || !inside(d.Nodes[3].Point, d.Groups[2]) || !inside(d.Groups[2].Point, d.Groups[1]) {
		t.Fatalf("subgraph geometry is incorrect: %+v", d)
	}
	for i, e := range d.Edges {
		if len(e.Path) < 2 {
			t.Fatalf("edge %d has no path", i)
		}
		for j := 1; j < len(e.Path); j++ {
			a, b := e.Path[j-1], e.Path[j]
			if a.X != b.X && a.Y != b.Y {
				t.Fatalf("edge %d is not orthogonal", i)
			}
			for k, node := range d.Nodes {
				if k != g.Edges[i].From && k != g.Edges[i].To && g.Nodes[k].GroupRef == 0 && segmentHits(a, b, node) {
					t.Fatalf("edge %d crosses node %d", i, k)
				}
			}
		}
		if g.Edges[i].Label != "" {
			for j, node := range d.Nodes {
				if g.Nodes[j].GroupRef == 0 && overlap(e.Label, node) {
					t.Fatalf("label %d overlaps node %d", i, j)
				}
			}
		}
	}
}

func TestMermaidDiagnosticsKeepLineAndCategory(t *testing.T) {
	for _, tc := range []struct {
		src  string
		line int
		kind Issue
	}{
		{"%% note\nflowchart LR\nA-->B; click A someURL", 3, Unsupported},
		{"flowchart LR\nA -->", 2, Invalid},
		{"flowchart LR\nA --> B\nsubgraph open\nC-->D", 3, Invalid},
	} {
		_, err := Parse(tc.src)
		var d *Diagnostic
		if !errors.As(err, &d) || d.Line != tc.line || d.Kind != tc.kind {
			t.Errorf("diagnostic for %q was %v", tc.src, err)
		}
	}
}

func TestSequenceNestedFragmentsAndMessages(t *testing.T) {
	s, err := ParseSequence(`sequenceDiagram
actor U as 用户
participant S as 服务
U->>S: 请求
alt 成功
Note over U,S: 事务提交
S-->>U: 响应
else 失败
loop 重试
S->>S: 检查状态
end
end
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Participants) != 2 || !s.Participants[0].Actor || s.Participants[0].Label != "用户" || !s.Rows[3].Dotted {
		t.Fatalf("unexpected sequence: %+v", s)
	}
	rows := make([]Size, len(s.Rows))
	for i, r := range s.Rows {
		if r.Text != "" {
			rows[i] = Size{90, 20}
		}
	}
	d := LayoutSequence(s, []Size{{70, 20}, {70, 20}}, rows)
	if len(d.Rows[6].Path) != 4 || d.Rows[1].Box.H <= d.Rows[5].Box.H || !overlap(d.Rows[1].Box, d.Rows[5].Box) {
		t.Fatalf("unexpected nested sequence layout: %+v", d)
	}
}

func TestCompositeStateKeepsDistinctStartAndEndNodes(t *testing.T) {
	g, err := ParseState(`stateDiagram-v2
[*] --> Start
Start --> Work: submit
state Work {
  [*] --> Review
  Review --> [*]: done
}
Work --> [*]
`)
	if err != nil {
		t.Fatal(err)
	}
	var start, end, aliases int
	for _, n := range g.Nodes {
		switch n.Shape {
		case StateStart:
			start++
		case StateEnd:
			end++
		}
		if n.GroupRef != 0 {
			aliases++
		}
	}
	if start != 2 || end != 2 || aliases != 1 {
		t.Fatalf("pseudostates: start %d, end %d, group endpoints %d", start, end, aliases)
	}
}
