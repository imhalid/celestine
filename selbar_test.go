package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A selection brings up the bar: a mark is applied from it, and a link is
// asked for in the bar itself.
func TestSelectionBar(t *testing.T) {
	a, tt := newTestApp(t, "Bir iki üç\n")
	tt.Frame()
	if tt.HasText("Kalın (⌘B)") {
		t.Fatal("a bar with nothing selected")
	}
	a.pane().doc.SetSelection(4, 7) // "iki"
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Kalın (⌘B)") {
		an, ca := a.pane().doc.Selection()
		t.Fatalf("no bar: sel %d,%d focused %v pressed %v boxes %d slash %v", an, ca, a.pane().focused, a.pane().edPressed, len(a.pane().boxes), a.slash.open)
	}
	if err := tt.Click("Kalın (⌘B)"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if got := mdOf(a.pane().doc); got != "Bir **iki** üç" {
		t.Fatalf("not bold: %q", got)
	}
	// the selection stayed, the bar too: a link
	if err := tt.Click("Bağlantı (⌘K)"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	typeEach(tt, "https://example.com")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if got := mdOf(a.pane().doc); !strings.Contains(got, "[**iki**](https://example.com)") && !strings.Contains(got, "](https://example.com)") {
		t.Fatalf("not linked: %q", got)
	}
}

// The bar goes by the keys (#705): ⌘. lights its first button, → goes on, Return presses, and the selection and the
// editor's focus stay; Escape goes back to the text, and ⌘K over the selection asks for its link.
func TestSelectionBarKeys(t *testing.T) {
	a, tt := newTestApp(t, "Bir iki üç\n")
	tt.Frame()
	a.pane().doc.SetSelection(4, 7) // "iki"
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Kalın (⌘B)") {
		t.Fatal("no bar")
	}
	tt.Key(ui.Cmd, ui.KeyPeriod)
	tt.Frame()
	if b := a.pane().sel; !b.keyed || b.keyAt != 0 {
		t.Fatalf("⌘. did not take the keys into the bar: keyed %v at %d", b.keyed, b.keyAt)
	}
	if !tt.HasText("uygula") {
		t.Fatal("the status bar does not say the bar's keys")
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if got := mdOf(a.pane().doc); got != "Bir *iki* üç" {
		t.Fatalf("→ and Return did not make it italic: %q", got)
	}
	if an, ca := a.pane().doc.Selection(); an != 4 || ca != 7 || !a.pane().focused {
		t.Fatalf("the selection or the focus went: %d,%d focused %v", an, ca, a.pane().focused)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft) // past the first: it stays there
	if at := a.pane().sel.keyAt; at != 0 {
		t.Fatalf("← went to %d", at)
	}
	tt.Key(ui.Cmd, ui.KeyPeriod) // a second ⌘. leaves the bar, the selection kept
	tt.Frame()
	if an, ca := a.pane().doc.Selection(); a.pane().sel.keyed || an != 4 || ca != 7 {
		t.Fatalf("a second ⌘.: keyed %v, selection %d,%d", a.pane().sel.keyed, an, ca)
	}
	tt.Key(ui.Cmd, ui.KeyPeriod)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.pane().sel.keyed || a.atHome(a.pane()) {
		t.Fatalf("Escape: the keys in the bar %v, home %v", a.pane().sel.keyed, a.atHome(a.pane()))
	}
	if an, ca := a.pane().doc.Selection(); an != 4 || ca != 7 || mdOf(a.pane().doc) != "Bir *iki* üç" {
		t.Fatalf("Escape changed the text: %d,%d %q", an, ca, mdOf(a.pane().doc))
	}
	// ⌘K over the selection: the bar asks for its link, and the palette stays shut
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.pal.open || !a.pane().sel.link {
		t.Fatalf("⌘K over a selection: palette %v, link field %v", a.pal.open, a.pane().sel.link)
	}
	typeEach(tt, "https://example.com")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if got := mdOf(a.pane().doc); !strings.Contains(got, "](https://example.com)") {
		t.Fatalf("not linked: %q", got)
	}
}
