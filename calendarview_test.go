package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestUnifiedJournalCalendarShowsAllLibraryItems verifies that the single
// Journal calendar aggregates pages from both the Journal and regular
// collections, and lets the user open items from the expanded day card.
func TestUnifiedJournalCalendarShowsAllLibraryItems(t *testing.T) {
	a, tt, coll := viewsLibrary(t) // now: 4 November 2026; Dune created 2026-10-25, Anna 2026-10-02
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	a.pane().calMonth = time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Gün: 2026-10-25"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !a.pane().calOpen {
		t.Fatal("the first day did not open")
	}
	if _, ok := tt.Find(locales.ViewsOpenLabel("Anna Karenina")); !ok {
		t.Fatalf("Journal calendar day card did not show collection item Anna Karenina from %q: %v", coll.Name, tt.Texts())
	}
	next := time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local)
	a.openCalDay(next)
	tt.Frame()
	if a.pane().calOpen || !sameDay(a.pane().calNext, next) || !sameDay(a.pane().calDay, time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("the open day should close first: open %v next %v day %v", a.pane().calOpen, a.pane().calNext, a.pane().calDay)
	}
	tt.Advance(800 * time.Millisecond)
	if !a.pane().calOpen || !sameDay(a.pane().calDay, next) || !a.pane().calNext.IsZero() {
		t.Fatalf("the next day did not open: open %v next %v day %v", a.pane().calOpen, a.pane().calNext, a.pane().calDay)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(600 * time.Millisecond)
	if a.pane().calOpen {
		t.Fatal("Esc did not close the day")
	}
}
