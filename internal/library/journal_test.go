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
	if v := js[0].Views; len(v) != 1 || v[0].Type != "calendar" {
		t.Fatalf("the journal's views: %+v", v)
	}
	if again := open(sb); len(journals(again)) != 1 || len(journals(again)[0].Views) != 1 { // written, not only in memory
		t.Fatalf("read again: %+v", journals(again))
	}

	// the next passes: the empty journal leaves the account, and the old device has one journal with its days
	pass(sb, tb)
	pass(sa, ta)
	la = open(sa)
	if trashed, err := la.TidyJournals(); err != nil || len(trashed) != 0 {
		t.Fatalf("the old device trashed %v, %v", trashed, err)
	}
	if js := journals(la); len(js) != 1 || len(js[0].All()) != 2 || len(js[0].Views) != 1 {
		t.Fatalf("the old device's journals: %+v", js)
	}
}

// TidyJournals merges pages from duplicate journals (including attachments) into the kept journal, drops
// redundant empty day pages, and leaves a single journal behind.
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
	p1, err := writeDay(c, "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if err := p1.SaveText("from days\n"); err != nil {
		t.Fatal(err)
	}
	d := mkJournal("More days")
	p2, err := writeDay(d, "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if err := p2.SaveText("from more days\n"); err != nil {
		t.Fatal(err)
	}
	// Attachment beside p2 must travel with it into the kept journal.
	if err := d.FS.WriteFile(filepath.Join(p2.Dir, "cover.png"), []byte("png")); err != nil {
		t.Fatal(err)
	}
	// Redundant empty day for 2026-11-30 in duplicate journal should be dropped rather than duplicated.
	if _, err := writeDay(d, "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	trashed, err := lib.TidyJournals()
	if err != nil || len(trashed) != 2 {
		t.Fatalf("with pages: trashed %v, %v", trashed, err)
	}
	var kept []*Collection
	for _, col := range lib.Collections {
		if col.Journal {
			kept = append(kept, col)
		}
	}
	if len(kept) != 1 {
		t.Fatalf("expected 1 journal after merge, got %d", len(kept))
	}
	if n := len(kept[0].All()); n != 2 {
		t.Fatalf("expected 2 merged day pages (11-29 and 11-30), got %d", n)
	}
	// Reload from disk to verify files and attachment survived cleanly.
	again, err := OpenLibrary(lib.Root)
	if err != nil {
		t.Fatal(err)
	}
	var jCount int
	var j *Collection
	for _, col := range again.Collections {
		if col.Journal {
			jCount++
			j = col
		}
	}
	if jCount != 1 || len(j.All()) != 2 {
		t.Fatalf("reloaded journals=%d pages=%d", jCount, len(j.All()))
	}
	foundAttach := false
	for _, p := range j.All() {
		if b, err := p.FS().ReadFile(filepath.Join(p.Dir, "cover.png")); err == nil && string(b) == "png" {
			foundAttach = true
		}
	}
	if !foundAttach {
		t.Fatal("attachment did not move with merged journal page")
	}
}

// writeDay writes the page of a day in journal c, as the app does when the day is today.
func writeDay(c *Collection, day string) (*Page, error) {
	c.Creating = true
	defer func() { c.Creating = false }()
	return c.NewPage(nil, day)
}
