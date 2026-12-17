package editor

import (
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

const flowExample = "```mermaid\nflowchart TD\nA([开始]) --> B{文档有改动？}\nB -->|是| C[保存草稿]\nB -->|否| D[直接关闭]\nC --> E((完成))\nD --> E\n```"

func TestFlowchartPreviewAndEdit(t *testing.T) {
	e := New(doc.New(flowExample), NewShared())
	tt := ui.NewTester(e.View, 800, 700)
	tt.Frame()
	tt.Frame()
	label := locales.MermaidFlowchart()
	bounds, ok := tt.Find(label)
	if !ok || bounds.H < 170 || !hasFlowchartInk(tt.Image(), bounds) {
		t.Fatalf("diagram failed to render at %+v", bounds)
	}
	tt.ClickAt(bounds.X+bounds.W/2, bounds.Y+24)
	tt.Frame()
	tt.Frame()
	if e.Active() != 0 || !strings.Contains(e.Draft(), "保存草稿") {
		t.Fatalf("click did not open the source: %q", e.Draft())
	}
	mod := ui.Ctrl
	if runtime.GOOS == "darwin" {
		mod = ui.Cmd
	}
	tt.Key(mod, ui.KeyA)
	tt.Frame()
	tt.Type(strings.Replace(flowExample, "保存草稿", "保存文件", 1))
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.Editing() || !strings.Contains(e.Doc().Source(), "保存文件") {
		t.Fatalf("edit was lost: %q", e.Doc().Source())
	}
	if _, ok := tt.Find(label); !ok {
		t.Fatal("preview was not restored")
	}
}

func TestFlowchartReturnKeepsFenceEditing(t *testing.T) {
	for _, fence := range []string{"```", "~~~"} {
		src := fence + "mermaid\nflowchart TD\nA[开始] --> B[结束]\n" + fence
		e := New(doc.New(src), NewShared())
		e.Activate(0)
		tt := ui.NewTester(e.View, 800, 500)
		tt.Frame()
		tt.Frame()
		// Place the caret at the end of the only edge.
		e.caret = doc.RuneLen(fence + "mermaid\nflowchart TD\nA[开始] --> B[结束]")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		tt.Type("B --> C[确认]")
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		want := strings.Replace(src, "\n"+fence, "\nB --> C[确认]\n"+fence, 1)
		if e.Doc().Source() != want || !tt.HasText(locales.MermaidFlowchart()) {
			t.Fatalf("editing %q fence produced %q, want %q", fence, e.Doc().Source(), want)
		}
	}
}

func TestFlowchartUnsupportedAndUnclosed(t *testing.T) {
	for _, fenced := range []string{
		"```mermaid\nerDiagram\nAlice ||--o{ Bob : contains\n```",
		"```mermaid\nflowchart LR\nA-->B\nstyle B font-size:18px\n```",
		"```mermaid\nflowchart LR\nA-->B",
	} {
		e := New(doc.New(fenced), NewShared())
		tt := ui.NewTester(e.View, 640, 460)
		tt.Frame()
		tt.Frame()
		if tt.HasText(locales.MermaidFlowchart()) || !tt.HasText("mermaid") || e.Doc().Source() != fenced {
			t.Fatalf("expected intact fallback, got %q", tt.Texts())
		}
	}
}

func TestFlowchartWidePreviewAndExport(t *testing.T) {
	source := "```mermaid\nflowchart LR\nA[开始准备材料] --> B[提交审批申请] --> C[人工检查材料] --> D[确认保存记录] --> E[处理完成]\n```"
	e := New(doc.New(source), NewShared())
	tt := ui.NewTester(e.View, 520, 420)
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find(locales.MermaidFlowchart())
	if !ok || r.W < e.measure() {
		t.Fatalf("wide preview size %+v", r)
	}
	tt.ClickAt(170, r.Y+r.H/2)
	tt.Frame()
	if e.Active() != 0 {
		t.Fatal("scrollable preview did not open source")
	}

	export, err := NewExporter(source, "", NewShared(), PageOptions{Width: 270, Height: 180, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	img := export.Page(0).Image
	if export.Pages() != 1 || !hasFlowchartInk(img, ui.Rect{W: 270, H: 100}) ||
		!hasFlowchartInk(img, ui.Rect{X: 220, W: 50, H: 100}) {
		t.Fatal("wide flowchart did not render to the full width of the exported page")
	}
}

func hasFlowchartInk(img image.Image, r ui.Rect) bool {
	inside := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Intersect(img.Bounds())
	bgR, bgG, bgB, _ := img.At(img.Bounds().Min.X, img.Bounds().Min.Y).RGBA()
	for y := inside.Min.Y; y < inside.Max.Y; y++ {
		for x := inside.Min.X; x < inside.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r+8000 < bgR && g+8000 < bgG && b+8000 < bgB {
				return true
			}
		}
	}
	return false
}

const nativeFlow = `` + "```mermaid\n" + `flowchart TD
subgraph client[客户端]
  direction LR
  A[发起审批申请并提交需要处理的资料] --> B[格式校验]
end
subgraph svc[服务端]
  Bypass[人工处理]
  subgraph db[存储]
    C[保存请求] --> D{成功？}
  end
  D -->|失败后重试| C
  D -->|转人工审批| Bypass
end
B --> C
B -.->|离线请求| C
classDef ok fill:#dff8ec,stroke:#15805b,color:#103c30,stroke-width:2px
class C ok
style svc fill:#eef5ff,stroke:#39659b
linkStyle 5 stroke:#5533aa
` + "```"

const nativeSequence = "```mermaid\n" + `sequenceDiagram
  actor U as 用户
  participant A as 审批服务
  participant D as 数据库
  U->>A: 新建申请
  Note over A,D: 审批请求会存档
  alt 审批通过
    A->>D: 保存
    D-->>A: 成功
  else 连接中断
    loop 最多三次
      A->>D: 重试
    end
  end
  opt 用户在线
    A-->>U: 返回结果
  end
` + "```"

const nativeState = "```mermaid\n" + `stateDiagram-v2
  direction LR
  [*] --> Pending
  state "待审批" as Pending
  Pending --> Job: 提交
  state Job {
    direction TB
    [*] --> Running
    Running: 审批中
    Running --> [*]: 审批通过
  }
  Job --> [*]: 完成
` + "```"

func TestMermaidNativeDiagramsInPreviewAndPDF(t *testing.T) {
	for _, tc := range []struct {
		source, label string
	}{
		{nativeFlow, locales.MermaidFlowchart()},
		{nativeSequence, locales.MermaidSequence()},
		{nativeState, locales.MermaidState()},
	} {
		t.Run(tc.label, func(t *testing.T) {
			e := New(doc.New(tc.source), NewShared())
			tt := ui.NewTester(e.View, 720, 760)
			tt.Frame()
			tt.Frame()
			bounds, ok := tt.Find(tc.label)
			if !ok || !hasFlowchartInk(tt.Image(), bounds) {
				t.Fatalf("preview missing: %q", tt.Texts())
			}
			tt.ClickAt(bounds.X+20, bounds.Y+20)
			tt.Frame()
			if e.Active() != 0 {
				t.Fatal("diagram click did not open the source")
			}
			export, err := NewExporter(tc.source, "", NewShared(), PageOptions{Width: 480, Height: 690, Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			page := export.Page(0).Image
			if !hasFlowchartInk(page, ui.Rect{W: 480, H: 690}) {
				t.Fatal("first page does not contain the diagram")
			}
		})
	}
}

func TestMermaidDiagnosticJumpsToDocumentLine(t *testing.T) {
	source := "# Heading\n\n" + "```mermaid\nflowchart TD\nA --> B\nA -->\n```\n"
	e := New(doc.New(source), NewShared())
	tt := ui.NewTester(e.View, 820, 600)
	tt.Frame()
	tt.Frame()
	if !tt.HasText(locales.MermaidInvalid(6) + "  ·  A") {
		t.Fatalf("expected line 6, got %q", tt.Texts())
	}
	if err := tt.Click(locales.MermaidEditLine()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if e.Active() != 1 || e.selA != doc.RuneLen("```mermaid\nflowchart TD\nA --> B\n") {
		t.Fatalf("opened block %d with caret at %d, source %q", e.Active(), e.selA, e.Draft())
	}
	if e.doc.Source() != source {
		t.Fatal("jump changed the document")
	}
}
