//go:build integration

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestCrossParagraphInputSaveAndReopen(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "cross-paragraph-input")
		return
	}
	original := "---\r\ntitle: 原有文档\r\n---\r\n\r\n第一段，替换之前。\r\n\r\n第二段，替换之后。\r\n\r\n" +
		"[文档][help] 与脚注[^n]。\r\n\r\n[help]: https://example.com/\r\n\r\n[^n]: 保留脚注。\r\n"
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	var expected string
	var workflowErr error
	mygo.RunOnMain(func() {
		tt := ui.NewTester(ed.View, 860, 650)
		tt.Frame()
		tt.Frame()
		first, a := tt.Find("第一段，替换之前。")
		last, b := tt.Find("第二段，替换之后。")
		if !a || !b {
			workflowErr = fmt.Errorf("cannot find selection endpoints %v %v", a, b)
			return
		}
		x, y := first.X+first.W/3, first.Y+first.H/2
		z, w := last.X+last.W/2, last.Y+last.H/2
		tt.Press(x, y)
		tt.Move(z, w)
		tt.Release(z, w)
		tt.Frame()
		if _, active := tt.TextCaret(); !active {
			workflowErr = fmt.Errorf("selection did not activate input method support")
			return
		}
		tt.Compose("zhongwen", 8)
		tt.Compose("", 0)
		if d.Content() != original {
			workflowErr = fmt.Errorf("cancel changed the document")
			return
		}
		tt.Compose("zhongwen", 8)
		tt.Type("中文")
		tt.Frame()
		expected = d.Content()
		if !strings.Contains(expected, "中文") || !strings.HasSuffix(expected, "[help]: https://example.com/\r\n\r\n[^n]: 保留脚注。\r\n") {
			workflowErr = fmt.Errorf("commit did not preserve neighboring source: %q", expected)
			return
		}
		ed.Undo()
		tt.Frame()
		if d.Content() != original {
			workflowErr = fmt.Errorf("undo did not restore exact bytes")
			return
		}
		ed.Redo()
		tt.Frame()
		if d.Content() != expected {
			workflowErr = fmt.Errorf("redo did not restore the replacement")
		}
	})
	if workflowErr != nil {
		t.Fatal(workflowErr)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	win := d.Window()
	mygo.RunOnMain(func() { win.Destroy() })
	reopened, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Content() != expected {
		t.Fatal("saved Markdown changed after reopening")
	}
}
