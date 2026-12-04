package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestUnifiedJournalCalendarShowsAllLibraryItems: the Journal's calendar gathers the pages of every collection, the
// day chosen shows its pages beside the weeks, and a press on one of them opens it.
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
	tt.Frame()
	if !sameDay(a.pane().calDay, time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("the day was not chosen: %v", a.pane().calDay)
	}
	if _, ok := tt.Find(locales.ViewsOpenLabel("Anna Karenina")); !ok {
		t.Fatalf("the day does not show Anna Karenina from %q: %v", coll.Name, tt.Texts())
	}
	if err := tt.Click(locales.ViewsOpenLabel("Anna Karenina")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pane().screen != screenPage || a.pane().page == nil || a.pane().page.Title != "Anna Karenina" {
		t.Fatal("the page did not open")
	}
}

// TestCalendarKeys: the screen comes with the keys on today; the arrows go from day to day and on into the next
// month, PageUp goes back a month, Return goes into the day's pages and Escape comes back to the day; Return on today
// with nothing on it makes today's page.
func TestCalendarKeys(t *testing.T) {
	a, tt, _ := viewsLibrary(t) // now: 4 November 2026
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	tt.Frame()
	tt.Frame()
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }
	if !sameDay(a.pane().calDay, day(2026, 11, 4)) {
		t.Fatalf("not on today: %v", a.pane().calDay)
	}
	if !tt.Focused(locales.CalendarDayLabel("2026-11-04")) {
		t.Fatal("today has not the keys")
	}
	for _, k := range []struct {
		key  ui.Key
		want time.Time
	}{
		{ui.KeyRight, day(2026, 11, 5)}, {ui.KeyDown, day(2026, 11, 12)}, {ui.KeyLeft, day(2026, 11, 11)},
		{ui.KeyUp, day(2026, 11, 4)}, {ui.KeyPageDown, day(2026, 12, 4)}, {ui.KeyDown, day(2026, 12, 11)},
		{ui.KeyPageUp, day(2026, 11, 11)}, {ui.KeyDown, day(2026, 11, 18)}, {ui.KeyDown, day(2026, 11, 25)},
		{ui.KeyDown, day(2026, 12, 2)},
	} {
		tt.Key(0, k.key)
		tt.Frame()
		tt.Frame()
		if !sameDay(a.pane().calDay, k.want) || !sameMonth(a.pane().calMonth, k.want) {
			t.Fatalf("%v: on %v in %v, want %v", k.key, a.pane().calDay, a.pane().calMonth, k.want)
		}
	}
	// a day with a page: Return goes into it, Escape back to the day
	a.openCalDay(day(2026, 10, 25))
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if a.pane().calLine != 1 {
		t.Fatalf("Return did not go into the day: line %d", a.pane().calLine)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.pane().screen != screenCollection || a.pane().calLine != 0 || !sameDay(a.pane().calDay, day(2026, 10, 25)) {
		t.Fatalf("Escape did not come back to the day: screen %v line %d", a.pane().screen, a.pane().calLine)
	}
	// today, nothing on it: Return makes its page
	a.openCalDay(day(2026, 11, 4))
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.pane().screen != screenPage || a.pane().page == nil || !sameDay(dayOf(a.pane().page), day(2026, 11, 4)) {
		t.Fatal("Return on today did not make its page")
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
	days := a.calendarDays(a.allLibraryPages())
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
	tt.Frame()
	if !tt.HasText(locales.CalendarByProperty("Teslim")) {
		t.Fatalf("the day does not say the property: %v", tt.Texts())
	}

	// set to another day, it leaves the first
	if err := dune.SetValue(due.ID, "2026-11-21"); err != nil {
		t.Fatal(err)
	}
	days = a.calendarDays(a.allLibraryPages())
	if slices.ContainsFunc(days["2026-11-20"], func(e calEntry) bool { return e.p == dune }) || len(days["2026-11-21"]) != 1 {
		t.Fatalf("moved: 20th %+v, 21st %+v", days["2026-11-20"], days["2026-11-21"])
	}
}
