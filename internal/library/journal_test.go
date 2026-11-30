package library

import (
	"path/filepath"
	"testing"
	"time"
)

// A new device that syncs an account whose journal is in another folder (an older one's `gunluk`, called Günlük,
// with only its calendar) has, after the pass, the account's journal and the empty one it made when it opened:
// TidyJournals leaves the account's, with its pages and the views of a journal made now, and the next passes
// take the empty one away from the account and the old device too (#684).
func TestTidyJournalsAfterSync(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	mk := func() (*Store, *SyncState) {
		st, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st, &SyncState{}
	}
	open := func(st *Store) *Library {
		lib, err := OpenLibraryIn(st, StoreRoot)
		if err != nil {
			t.Fatal(err)
		}
		return lib
	}
	pass := func(st *Store, ss *SyncState) {
		if res, err := SyncOnce(st, StoreRoot, remote, ss, nil, now); err != nil || len(res.Errors) > 0 {
			t.Fatalf("%+v %v", res, err)
		}
	}
	journals := func(lib *Library) []*Collection {
		var js []*Collection
		for _, c := range lib.Collections {
			if c.Journal {
				js = append(js, c)
			}
		}
		return js
	}

	// the old device: its journal from before, in gunluk, with two days and only a calendar
	sa, ta := mk()
	la := open(sa)
	old, err := la.NewCollection("Günlük")
	if err != nil {
		t.Fatal(err)
	}
	old.Journal, old.Icon = true, "calendar"
	old.Views, old.ActiveView = []View{{ID: "calendar", Label: "Takvim", Type: "calendar", Sort: "created", DateField: "created"}}, "calendar"
	if err := old.Save(); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-11-28", "2026-11-30"} {
		if _, err := writeDay(old, day); err != nil {
			t.Fatal(err)
		}
	}
	if filepath.Base(old.Dir) != "gunluk" {
		t.Fatalf("the old journal is in %q", old.Dir)
	}
	pass(sa, ta)

	// the new device: the journal it makes when it opens, empty, then its first pass
	sb, tb := mk()
	lb := open(sb)
	fresh, err := lb.NewCollection("Journal")
	if err != nil {
		t.Fatal(err)
	}
	fresh.Journal, fresh.Views, fresh.ActiveView = true, JournalViews(), "calendar"
	if err := fresh.Save(); err != nil {
		t.Fatal(err)
	}
	pass(sb, tb)
	lb = open(sb)
	if n := len(journals(lb)); n != 2 {
		t.Fatalf("after the first pass, %d journals; the test wants the two that make the bug", n)
	}
	trashed, err := lb.TidyJournals()
	if err != nil || len(trashed) != 1 {
		t.Fatalf("trashed %v, %v", trashed, err)
	}
	js := journals(lb)
	if len(js) != 1 || filepath.Base(js[0].Dir) != "gunluk" || len(js[0].All()) != 2 {
		t.Fatalf("journals after tidying: %+v", js)
	}
	if v := js[0].Views; len(v) != 3 || v[0].Type != "calendar" || v[1].Type != "list" || v[2].Type != "table" {
		t.Fatalf("the journal's views: %+v", v)
	}
	if again := open(sb); len(journals(again)) != 1 || len(journals(again)[0].Views) != 3 { // written, not only in memory
		t.Fatalf("read again: %+v", journals(again))
	}

	// the next passes: the empty journal leaves the account, and the old device has one journal with its days
	pass(sb, tb)
	pass(sa, ta)
	la = open(sa)
	if trashed, err := la.TidyJournals(); err != nil || len(trashed) != 0 {
		t.Fatalf("the old device trashed %v, %v", trashed, err)
	}
	if js := journals(la); len(js) != 1 || len(js[0].All()) != 2 || len(js[0].Views) != 3 {
		t.Fatalf("the old device's journals: %+v", js)
	}
}

// TidyJournals never trashes a journal with pages, and between two empty ones keeps the one whose folder comes
// first, so that two devices holding the same files make the same choice.
func TestTidyJournalsKeepsPages(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkJournal := func(name string) *Collection {
		c, err := lib.NewCollection(name)
		if err != nil {
			t.Fatal(err)
		}
		c.Journal, c.Views = true, JournalViews()
		if err := c.Save(); err != nil {
			t.Fatal(err)
		}
		return c
	}
	b, a := mkJournal("Journal"), mkJournal("Günlük")
	if trashed, err := lib.TidyJournals(); err != nil || len(trashed) != 1 || !a.Journal || b.Journal {
		t.Fatalf("two empty: trashed %v, %v; gunluk %v, journal %v", trashed, err, a.Journal, b.Journal)
	}
	c := mkJournal("Days")
	if _, err := writeDay(c, "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	d := mkJournal("More days")
	if _, err := writeDay(d, "2026-11-29"); err != nil {
		t.Fatal(err)
	}
	if trashed, err := lib.TidyJournals(); err != nil || len(trashed) != 1 || a.Journal || !c.Journal || !d.Journal {
		t.Fatalf("with pages: trashed %v, %v", trashed, err)
	}
}

// writeDay writes the page of a day in journal c, as the app does when the day is today.
func writeDay(c *Collection, day string) (*Page, error) {
	c.Creating = true
	defer func() { c.Creating = false }()
	return c.NewPage(nil, day)
}
