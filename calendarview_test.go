package main

import (
	"slices"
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

// TestCalendarDateProperty: a page whose date property names a day is on that day too, as a ring among the dots,
// and the day's card says which property put it there; a date set later moves it, and an own property counts as
// the collection's (#691).
func TestCalendarDateProperty(t *testing.T) {
	a, tt, coll := viewsLibrary(t) // now: 4 November 2026
	due, err := coll.AddProperty("Teslim", PropDate, nil)
	if err != nil {
		t.Fatal(err)
	}
	dune := coll.Pages[0]
	if err := dune.SetValue(due.ID, "2026-11-20"); err != nil {
		t.Fatal(err)
	}
	anna := coll.Pages[1]
	read, err := anna.AddProperty("Okundu", PropDate, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := anna.SetValue(read.ID, "2026-11-20"); err != nil {
		t.Fatal(err)
	}
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	a.pane().calMonth = time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	tt.Frame()
	days := a.calendarDays(a.allLibraryPages(a.pane()), "", "")
	on := days["2026-11-20"]
	if len(on) != 2 || on[0].p != dune || on[0].own || len(on[0].props) != 1 || on[0].props[0] != "Teslim" || on[1].p != anna || on[1].props[0] != "Okundu" {
		t.Fatalf("2026-11-20: %+v", on)
	}
	made := dune.Created.Local().Format("2006-01-02")
	if !slices.ContainsFunc(days[made], func(e calEntry) bool { return e.p == dune && e.own }) {
		t.Fatalf("Dune not on the day it was made (%s): %+v", made, days[made])
	}
	if err := tt.Click(locales.CalendarDayLabel("2026-11-20")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if _, ok := tt.Find(locales.CalendarByProperty("Teslim")); !ok {
		t.Fatalf("the card does not say the property: %v", tt.Texts())
	}

	// set to another day, it leaves the first
	if err := dune.SetValue(due.ID, "2026-11-21"); err != nil {
		t.Fatal(err)
	}
	days = a.calendarDays(a.allLibraryPages(a.pane()), "", "")
	if slices.ContainsFunc(days["2026-11-20"], func(e calEntry) bool { return e.p == dune }) || len(days["2026-11-21"]) != 1 {
		t.Fatalf("moved: 20th %+v, 21st %+v", days["2026-11-20"], days["2026-11-21"])
	}
}

// TestCalendarFilters: the pills over the grid show one collection's pages alone, the journal's days among them only
// with the journal's pill, and All shows them all again; a collection that is gone shows all (#691).
func TestCalendarFilters(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	today, err := a.makeDay(j, a.clock())
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	a.pane().calMonth = time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local)
	tt.Frame()
	for _, name := range []string{locales.CalendarAll(), collDisplayName(j), collDisplayName(coll)} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("no %q pill: %v", name, tt.Texts())
		}
	}
	has := func(filter string, p *Page) bool {
		for _, l := range a.calendarDays(a.allLibraryPages(a.pane()), "", filter) {
			if slices.ContainsFunc(l, func(e calEntry) bool { return e.p == p }) {
				return true
			}
		}
		return false
	}
	dune := coll.Pages[0]
	if !has("", today) || !has("", dune) || has(coll.Dir, today) || !has(coll.Dir, dune) || !has(j.Dir, today) || has(j.Dir, dune) {
		t.Fatal("the filters do not keep their collection's pages alone")
	}

	a.pane().calFilter = coll.Dir
	a.pane().calOpen = true
	a.pane().calDay = time.Date(2026, 11, 4, 0, 0, 0, 0, time.Local)
	tt.Frame()
	if err := tt.Click(locales.CalendarAll()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pane().calFilter != "" {
		t.Fatalf("All did not show all: %q", a.pane().calFilter)
	}
	if a.pane().calOpen {
		t.Fatal("switching calendar filter left open day card open")
	}
	a.pane().calFilter = "Gone"
	a.pane().calOpen = true
	tt.Frame()
	if a.pane().calFilter != "" || a.pane().calOpen {
		t.Fatalf("a filter of a collection that is gone stays: filter=%q open=%v", a.pane().calFilter, a.pane().calOpen)
	}
}
