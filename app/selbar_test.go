package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// A selection brings up no toolbar (#707): its formats are the editor's keys, and ⌘K over it asks for its link in
// the field, which Return sets; with nothing selected ⌘K opens the palette.
func TestSelectionLinkByKeys(t *testing.T) {
	a, tt := newTestApp(t, "Bir iki üç\n")
	tt.Frame()
	a.pane().doc.SetSelection(4, 7) // "iki"
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(locales.SelectionLinkAddress()); ok || a.pane().sel.link {
		t.Fatal("a selection brought up something over it")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(100 * time.Millisecond)
	if got := mdOf(a.pane().doc); got != "Bir **iki** üç" {
		t.Fatalf("⌘B did not make it bold: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.pal.open || !a.pane().sel.link {
		t.Fatalf("⌘K over a selection: palette %v, link field %v", a.pal.open, a.pane().sel.link)
	}
	if _, ok := tt.Find(locales.SelectionLinkAddress()); !ok {
		t.Fatal("no field for the link's address")
	}
	tt.Key(0, ui.KeyEscape) // put away, the page stays
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.pane().sel.link || a.atHome(a.pane()) {
		t.Fatalf("Escape in the field: open %v, home %v", a.pane().sel.link, a.atHome(a.pane()))
	}
	a.pane().doc.SetSelection(4, 7)
	a.pane().refocus = true
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	typeEach(tt, "https://example.com")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if got := mdOf(a.pane().doc); !strings.Contains(got, "](https://example.com)") {
		t.Fatalf("not linked: %q", got)
	}
	// nothing selected: the palette
	a.pane().doc.SetSelection(1, 1)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.pal.open || a.pane().sel.link {
		t.Fatalf("⌘K with nothing selected: palette %v, link field %v", a.pal.open, a.pane().sel.link)
	}
}
