package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Every caret draws through typing, erasing, a jump and a page change, and the
// cycle of ⇧⌘M goes through them all.
func TestCaretKindsDraw(t *testing.T) {
	for k := caretKind(0); k < caretCount(); k++ {
		a, tt := newTestApp(t, "")
		a.caretKind = k
		tt.SetSize(700, 420)
		tt.Frame()
		typeEach(tt, "merhaba dünya Ali")
		tt.Key(0, ui.KeyEnter)
		typeEach(tt, "bir iki ")
		tt.Advance(80 * time.Millisecond)
		tt.Key(0, ui.KeyBackspace)
		tt.Key(0, ui.KeyBackspace)
		tt.Advance(80 * time.Millisecond)
		a.pane().doc.SetSelection(0, 0)
		tt.Frame()
		tt.Advance(120 * time.Millisecond)
		a.setCaret((k + 1) % caretCount())
		if a.caretKind != (k+1)%caretCount() {
			t.Fatalf("the cycle: %d", a.caretKind)
		}
	}
	for k := caretKind(0); k < caretCount(); k++ {
		if caretName(k) == "" {
			t.Fatalf("caret %d has no name", k)
		}
	}
}

// The settings show every caret as a tile.
func TestCaretTiles(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	tt.SetSize(1000, 700)
	a.pane().show(screenSettings)
	a.pane().settingsTab = tabEditor
	tt.Advance(900 * time.Millisecond)
	for k := caretKind(0); k < caretCount(); k++ {
		if !tt.HasText(msg(caretName(k))) { // shown in the window's language: Line is Çizgi
			t.Fatalf("no tile for %s: %v", caretName(k), tt.Texts())
		}
	}
}

// The jelly, on, stretches a caret that is not the slime; every caret still draws.
func TestJellyOnEveryCaret(t *testing.T) {
	for k := caretKind(0); k < caretCount(); k++ {
		a, tt := newTestApp(t, "")
		a.settings.Jelly = true
		a.caretKind = k
		tt.SetSize(700, 420)
		tt.Frame()
		typeEach(tt, "merhaba dünya")
		tt.Key(0, ui.KeyEnter)
		typeEach(tt, "bir iki")
		tt.Advance(80 * time.Millisecond)
	}
}

// The caret takes the look of the text it is in.
func TestCaretStyleFollowsText(t *testing.T) {
	a, tt := newTestApp(t, "(a **kalın** _eğik_ ~~çizili~~ [b {c")
	tt.SetSize(700, 420)
	tt.Frame()
	for _, c := range []struct {
		find    string
		after   bool // the caret after it
		strike  bool
		bracket rune
	}{
		{"(a ", true, false, '('},
		{"kalın", true, false, '('},
		{"çizili", true, true, '('},
		{"[b ", true, false, '['},
		{"{c", true, false, '{'},
	} {
		s := a.pane().doc.Text().String()
		i := strings.Index(s, c.find)
		if i < 0 {
			t.Fatalf("no %q in %q", c.find, s)
		}
		at := len([]rune(s[:i])) + len([]rune(c.find))
		a.pane().doc.SetSelection(at, at)
		tt.Frame()
		st := a.styleAt(at)
		if st.strike != c.strike || st.bracket != c.bracket {
			t.Errorf("after %q: %+v", c.find, st)
		}
	}
}
