package main

import (
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const rawSample = "Above.\n\n| Ev | Gezegen |\n|---|---|\n| Atreides | Caladan |\n\nBetween.\n\n> [!tip] Spice\n> Baharat akar.\n\nBelow.\n"

// rawLine is the index of the paragraph of the text that starts with s.
func rawLine(t *testing.T, a *app, s string) int {
	t.Helper()
	pt := a.paraTableOf(a.pane(), a.pane().doc.Text())
	for i, para := range pt.paras {
		var line strings.Builder
		for _, r := range para.Runs {
			line.WriteString(r.Text)
		}
		if strings.HasPrefix(line.String(), s) {
			return i
		}
	}
	t.Fatalf("no line starts with %q", s)
	return -1
}

// TestRawBlocksDrawn: with the caret elsewhere, a table's and a callout's lines are there, but drawn in no color, and
// the blocks are drawn over them; the caret going into one by the arrows shows its Markdown, in the text's colors, and
// going out of it draws it again. The text does not change.
func TestRawBlocksDrawn(t *testing.T) {
	a, tt := newTestApp(t, rawSample)
	tt.Frame()
	pn := a.pane()
	before := pn.doc.Text().String()
	head, callout := rawLine(t, a, "| Ev"), rawLine(t, a, "> [!tip]")
	hidden := func(p int) bool {
		_, shut := a.rawShut(pn, p)
		return shut
	}
	if !hidden(head) || !hidden(callout) {
		t.Fatal("with the caret on the first line, the table and the callout are not drawn")
	}
	spans := a.paintSpans(pn, head, pn.doc.Text().ParagraphStyleAt(pn.paras.start[head]), []ui.Span{{Text: "| Ev | Gezegen |"}})
	if spans[0].Color != rawHidden {
		t.Fatalf("a drawn table's Markdown is colored %v", spans[0].Color)
	}
	pn.doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyDown) // the empty room under "Above.", or the table's first line
	tt.Frame()
	for i := 0; i < 3 && hidden(head); i++ {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if hidden(head) {
		t.Fatal("the arrows going into the table do not show its Markdown")
	}
	if !hidden(callout) {
		t.Fatal("the callout shows as Markdown with the caret in the table")
	}
	if spans := a.paintSpans(pn, head, pn.doc.Text().ParagraphStyleAt(pn.paras.start[head]), []ui.Span{{Text: "| Ev |"}}); spans[0].Color == rawHidden {
		t.Fatal("the table's Markdown is drawn in no color with the caret in it")
	}
	for i := 0; i < 8 && hidden(callout); i++ {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if hidden(callout) || !hidden(head) {
		t.Fatalf("going on down to the callout: table drawn %v, callout drawn %v", hidden(head), hidden(callout))
	}
	end := ui.KeyDown // the end of the text: ⌘↓ on macOS, Control+End elsewhere, where Control+↓ is the next paragraph (#716)
	if runtime.GOOS != "darwin" {
		end = ui.KeyEnd
	}
	tt.Key(ui.Cmd, end)
	tt.Frame()
	if !hidden(head) || !hidden(callout) {
		t.Fatal("with the caret below them, the table and the callout are not drawn again")
	}
	if got := pn.doc.Text().String(); got != before {
		t.Fatalf("drawing the blocks changed the text:\n%q\nwas\n%q", got, before)
	}
}

// TestCodeLanguageEndsAtRaw: a table right after a block of code is not colored as that code.
func TestCodeLanguageEndsAtRaw(t *testing.T) {
	a, tt := newTestApp(t, "```go\nfunc f() {}\n```\n| a | b |\n|---|---|\n| 1 | 2 |\n")
	tt.Frame()
	if lang := a.codeLangOf(a.pane(), rawLine(t, a, "| a")); lang != "" {
		t.Fatalf("the table's lines are colored as %q", lang)
	}
}
