package main

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// journalDays makes the journal's pages of days, each by a clock set to it, and leaves the clock at now.
func journalDays(t *testing.T, a *app, now time.Time, days ...string) {
	t.Helper()
	for _, s := range days {
		d, _ := time.ParseInLocation("2006-01-02", s, time.Local)
		a.clock = func() time.Time { return d.Add(9 * time.Hour) }
		if _, err := a.todayPage(); err != nil {
			t.Fatal(err)
		}
	}
	a.clock = func() time.Time { return now }
}

// The day before and after the one shown are the nearest days with pages, from the open day or from today.
func TestJournalStepDay(t *testing.T) {
	a, tt := newTestApp(t, "Metin\n")
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.Local)
	journalDays(t, a, now, "2026-11-01", "2026-11-03", "2026-11-06", "2026-11-09")
	tt.Frame()
	notes := a.pane().page
	shown := func() string {
		t.Helper()
		if a.pane().page == nil {
			return ""
		}
		return a.pane().page.Title
	}
	// from a page not of the journal: the days around today
	a.stepDay(-1)
	if shown() != "2026-11-06" {
		t.Fatalf("before today: %q", shown())
	}
	for _, want := range []string{"2026-11-03", "2026-11-01"} {
		a.stepDay(-1)
		if shown() != want {
			t.Fatalf("back: %q, not %s", shown(), want)
		}
	}
	a.notice = ""
	a.stepDay(-1)
	if shown() != "2026-11-01" || a.notice == "" {
		t.Fatalf("before the first: %q %q", shown(), a.notice)
	}
	a.stepDay(2) // a count passes over one
	if shown() != "2026-11-06" {
		t.Fatalf("two on: %q", shown())
	}
	a.stepDay(9)
	if shown() != "2026-11-09" {
		t.Fatalf("as far as there are: %q", shown())
	}
	a.open(notes)
	a.notice = ""
	a.stepDay(1)
	if shown() != notes.Title || a.notice == "" {
		t.Fatalf("after today: %q %q", shown(), a.notice)
	}
	// the commands are in the palette, under Git
	have := map[string]string{}
	for _, it := range a.commands() {
		have[it.id] = it.cat
	}
	for _, n := range []string{"previousDay", "nextDay", "common_goDate"} {
		if have[n] != "common_go" {
			t.Fatalf("%q: %q", n, have[n])
		}
	}
	a.runCmdTitled(t, "Önceki gün")
	if shown() != "2026-11-06" {
		t.Fatalf("the command: %q", shown())
	}
}

// runCmdTitled runs the palette's command of that title.
func (a *app) runCmdTitled(t *testing.T, title string) {
	t.Helper()
	for _, it := range a.commands() {
		if it.title == title {
			a.runItem(it)
			return
		}
	}
	t.Fatalf("no command %q", title)
}

// Tarihe git takes a day said in words, in the palette; a day without a page says so.
func TestJournalGoToDate(t *testing.T) {
	a, tt := newTestApp(t, "Metin\n")
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.Local)
	journalDays(t, a, now, "2026-11-03", "2026-11-06")
	tt.Frame()
	a.runCmdTitled(t, "Tarihe git")
	if !a.pal.open || a.pal.query != ">Tarihe git " {
		t.Fatalf("palette: %+v", a.pal)
	}
	items := a.commandItems("Tarihe git 3 gün önce")
	if len(items) == 0 || items[0].title != "Tarihe git: "+shortDate(now.AddDate(0, 0, -3)) || items[0].off != "" {
		t.Fatalf("first: %+v", items[0])
	}
	a.runItem(items[0])
	if a.pane().page == nil || a.pane().page.Title != "2026-11-06" {
		t.Fatalf("opened %+v", a.pane().page)
	}
	if it := a.dateItems("go to date last tuesday"); len(it) != 1 || it[0].off != "" {
		t.Fatalf("in English: %+v", it)
	}
	if it := a.dateItems("tarihe git yarın"); len(it) != 1 || it[0].off == "" {
		t.Fatalf("a day with no page: %+v", it)
	}
	if it := a.dateItems("tarihe git bugün"); len(it) != 1 || it[0].off != "" { // today's is made
		t.Fatalf("today: %+v", it)
	}
	if it := a.dateItems("tarihe git elma"); len(it) != 1 || it[0].off == "" {
		t.Fatalf("not a day: %+v", it)
	}
	if it := a.dateItems("tarih"); it != nil {
		t.Fatalf("nothing said: %+v", it)
	}
}

// In the normal mode, [ and ] go to the day before and after.
func TestJournalKeys(t *testing.T) {
	a, tt := newTestApp(t, "Metin\n")
	a.settings.EscNormal = true // Esc into the normal mode
	tt.SetSize(1100, 800)
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.Local)
	journalDays(t, a, now, "2026-11-03", "2026-11-06")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if !a.kb.normal {
		t.Fatal("not in the normal mode")
	}
	tt.TypeKey(0, ui.KeyBracketLeft, "[")
	tt.Frame()
	if a.pane().page == nil || a.pane().page.Title != "2026-11-06" {
		t.Fatalf("[: %+v", a.pane().page)
	}
	tt.TypeKey(0, ui.KeyBracketLeft, "[")
	tt.Frame()
	tt.TypeKey(0, ui.KeyBracketRight, "]")
	tt.Frame()
	if a.pane().page.Title != "2026-11-06" {
		t.Fatalf("[ ]: %q", a.pane().page.Title)
	}
}

// A page of the journal keeps its day: after a journey to another time zone a late evening page is still on its day,
// and today does not get a second page (#144).
func TestJournalDayKeptAcrossZones(t *testing.T) {
	was := time.Local
	defer func() { time.Local = was }()
	time.Local = time.FixedZone("İstanbul", 3*3600)
	a, _ := newTestApp(t, "x\n")
	late := time.Date(2026, 11, 9, 23, 30, 0, 0, time.Local)
	a.clock = func() time.Time { return late }
	p, err := a.todayPage()
	if err != nil {
		t.Fatal(err)
	}
	time.Local = time.FixedZone("New York", -5*3600) // 23:30 in İstanbul is 15:30 in New York, the same day; and back
	time.Local = time.FixedZone("Tokyo", 9*3600)     // 23:30 in İstanbul is 05:30 the next day in Tokyo
	day := time.Date(2026, 11, 9, 0, 0, 0, 0, time.Local)
	c, _ := a.journal()
	if got := a.journalPage(c, day); got != p {
		t.Fatalf("the page of 9 November moved: %v", dayOf(p))
	}
	if got := a.journalPage(c, day.AddDate(0, 0, 1)); got != nil {
		t.Fatal("the next day took the page")
	}
}

// A journal with a default name ("Günlük" or "Journal", e.g. synced from a phone in another language)
// displays in the window's language without rewriting collection.json; a custom name stays as it is.
func TestJournalDisplayNameFollowsLanguage(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	c, err := a.lib.NewCollection("Günlük")
	if err != nil {
		t.Fatal(err)
	}
	c.Journal, c.Icon = true, "calendar"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	withLang(t, "en")
	a.openCollection(c)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if got := collDisplayName(c); got != "Journal" {
		t.Fatalf("English display name = %q, want Journal", got)
	}
	if a.paneTitle() != "Journal" || a.pane().collName != "Journal" {
		t.Fatalf("pane in English: title=%q collName=%q", a.paneTitle(), a.pane().collName)
	}
	if !tt.HasText("Journal") {
		t.Fatalf("sidebar/view does not show Journal in English: %v", tt.Texts())
	}
	if c.Name != "Günlük" {
		t.Fatalf("collection.json name was mutated to %q", c.Name)
	}

	withLang(t, "tr")
	tt.Frame()
	if got := collDisplayName(c); got != "Günlük" {
		t.Fatalf("Turkish display name = %q, want Günlük", got)
	}
	if a.paneTitle() != "Günlük" || a.pane().collName != "Günlük" {
		t.Fatalf("pane in Turkish: title=%q collName=%q", a.paneTitle(), a.pane().collName)
	}

	// A custom name is preserved verbatim in both languages.
	if err := c.Rename("My Diary"); err != nil {
		t.Fatal(err)
	}
	withLang(t, "en")
	if got := collDisplayName(c); got != "My Diary" {
		t.Fatalf("custom name in English = %q, want My Diary", got)
	}
	withLang(t, "tr")
	if got := collDisplayName(c); got != "My Diary" {
		t.Fatalf("custom name in Turkish = %q, want My Diary", got)
	}
}

// When sync leaves two collections marked Journal, journalColl prefers the one with the most pages.
func TestJournalCollPrefersNonEmpty(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	empty, err := a.lib.NewCollection("Journal")
	if err != nil {
		t.Fatal(err)
	}
	empty.Journal = true
	real, err := a.lib.NewCollection("Günlük")
	if err != nil {
		t.Fatal(err)
	}
	real.Journal = true
	real.Creating = true
	if _, err := real.NewPage(nil, "2026-11-28"); err != nil {
		t.Fatal(err)
	}
	real.Creating = false
	if got := a.journalColl(); got != real {
		t.Fatalf("journalColl = %q, want %q", got.Name, real.Name)
	}
}

// The sidebar lists a journal's days by their dates, newest first, whatever order they were made in, and lights up
// today's, the light moving to the new day as the date changes (#685).
func TestJournalDaysInTree(t *testing.T) {
	a, tt := newTestApp(t, "Metin\n")
	notes := a.pane().page
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	journalDays(t, a, now, "2026-11-26", "2026-11-05", "2026-11-27", "2026-11-28")
	c, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	c.Open = true
	a.open(notes)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	order := func(want ...string) {
		t.Helper()
		last := float32(-1)
		for _, d := range want {
			r, ok := tt.Find(d)
			if !ok {
				t.Fatalf("%s is not in the tree", d)
			}
			if r.Y <= last {
				t.Fatalf("%s is above the day before it in %v", d, want)
			}
			last = r.Y
		}
	}
	order("2026-11-28", "2026-11-27", "2026-11-26", "2026-11-05")
	if want := []string{"2026-11-28", "2026-11-27", "2026-11-26", "2026-11-05"}; !slices.EqualFunc(c.Pages, want, func(p *Page, s string) bool { return p.Title == s }) {
		t.Fatalf("the journal's pages: %v", c.Pages)
	}
	// the ground at the end of a day's row, past its title
	ground := func(d string) color.RGBA {
		t.Helper()
		r, ok := tt.Find(d)
		if !ok {
			t.Fatalf("%s is not in the tree", d)
		}
		return tt.Image().RGBAAt(int(r.X+r.W)-6, int(r.Y+r.H/2))
	}
	if ground("2026-11-28") == ground("2026-11-27") || ground("2026-11-27") != ground("2026-11-26") {
		t.Fatalf("today's row is not lit: %v %v %v", ground("2026-11-28"), ground("2026-11-27"), ground("2026-11-26"))
	}
	// two days on: today's page is made, and goes first, lit; the 28th is a day like the others
	journalDays(t, a, now.AddDate(0, 0, 2), "2026-11-30")
	a.open(notes)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	order("2026-11-30", "2026-11-28", "2026-11-27")
	if ground("2026-11-30") == ground("2026-11-28") || ground("2026-11-28") != ground("2026-11-27") {
		t.Fatalf("the light did not move: %v %v %v", ground("2026-11-30"), ground("2026-11-28"), ground("2026-11-27"))
	}
	// a day is not dragged among the others: they are in date order
	at := -1
	for j, e := range a.rows {
		switch {
		case e.page != nil && e.page.Title == "2026-11-05":
			a.drag.page = e.page
		case e.page != nil && e.page.Title == "2026-11-27":
			at = j
		}
	}
	a.drag.over, a.drag.y = true, (float32(at)+0.5)*rowH
	a.aimTree()
	if a.drag.target != nil {
		t.Fatalf("a day dropped at %v", a.drag.target)
	}
	a.drag.page = nil
}
