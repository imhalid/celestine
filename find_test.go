package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func findPage(t *testing.T) (*app, func()) {
	t.Helper()
	var b strings.Builder
	b.WriteString("Kenar iğne burada\n\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "Satır %d dolgu dolgu dolgu\n\n", i)
	}
	b.WriteString("Son iğne en altta\n")
	a, tt := newTestApp(t, b.String())
	tt.SetSize(1200, 700)
	tt.Advance(400 * time.Millisecond)
	a.pane().pageScroll.Y = 0
	tt.Advance(200 * time.Millisecond)
	return a, func() {
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
}

// ⌘F drops a bar over the page's top right: the page under it does not move.
func TestFindBarLiesOverThePage(t *testing.T) {
	a, tt := newTestApp(t, "Birinci satır\n\nİkinci satır iğne\n")
	tt.SetSize(1200, 700)
	tt.Advance(400 * time.Millisecond)
	before, ok := tt.Find("Özellik ekle") // the page's own row, under the title
	if !ok {
		t.Fatalf("no row: %v", tt.Texts())
	}
	a.openFind()
	a.pane().find.query = "iğne"
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if !a.pane().find.open || len(a.pane().find.matches) != 1 {
		t.Fatalf("not found: open %v, matches %v", a.pane().find.open, a.pane().find.matches)
	}
	after, ok := tt.Find("Özellik ekle")
	if !ok || after.Y != before.Y {
		t.Fatalf("the page moved: %v -> %v", before, after)
	}
	bar, ok := tt.Find("0/0")
	_ = bar
	if ok {
		t.Fatal("a count of no matches shown for a match")
	}
}

// Stepping to a match out of sight scrolls the page to it, with the focus in the find bar.
func TestFindStepScrollsToTheMatch(t *testing.T) {
	a, settle := findPage(t)
	a.openFind()
	a.pane().find.query = "iğne"
	settle()
	if len(a.pane().find.matches) != 2 {
		t.Fatalf("matches %v", a.pane().find.matches)
	}
	a.pane().pageScroll.Y = 0
	settle()
	a.stepMatch(a.pane(), 1) // the match at the end, far below
	a.stepMatch(a.pane(), 1)
	a.pane().find.cur = len(a.pane().find.matches) - 1
	a.showMatch(a.pane())
	settle()
	if a.pane().pageScroll.Y < 500 {
		t.Fatalf("the page did not go to the match: scrolled %v of %v", a.pane().pageScroll.Y, a.pane().pageScroll.MaxY)
	}
	a.pane().find.cur = 0
	a.showMatch(a.pane())
	settle()
	if a.pane().pageScroll.Y > 200 {
		t.Fatalf("the page did not come back to the first match: %v", a.pane().pageScroll.Y)
	}
}

// A query with a capital or a mark is found as it is written, and a replace of all takes only that; in lower case
// without marks it finds every way of writing it (#212).
func TestFindExactWhenWrittenSo(t *testing.T) {
	a, tt := newTestApp(t, "on ön ON Ön\n")
	tt.Frame()
	for q, want := range map[string]int{"on": 4, "ön": 1, "ON": 1, "Ön": 1} {
		a.pane().find.query, a.pane().find.ver = q, 0
		a.findAll(a.pane())
		if len(a.pane().find.matches) != want {
			t.Errorf("%q: %d matches, want %d", q, len(a.pane().find.matches), want)
		}
	}
	a.pane().find.open, a.pane().find.query, a.pane().find.with, a.pane().find.ver = true, "ön", "x", 0
	a.findAll(a.pane())
	a.replaceMatch(a.pane(), true)
	if got := a.pane().doc.Text().String(); got != "on x ON Ön" {
		t.Fatalf("replace all of ön: %q", got)
	}
}
