package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestCrossBackspaceAsks: Backspace on a page's row on the cross asks first, beside it; a move lets the question be,
// and Backspace twice trashes the page, the cross staying (#704).
func TestCrossBackspaceAsks(t *testing.T) {
	a, tt := crossApp(t)
	c := a.lib.Collections[0]
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown)
	if !tt.HasText("Sayfa") {
		t.Fatalf("not on the page: %v", tt.Texts())
	}
	press(tt, ui.KeyBackspace)
	if len(c.Pages) != 1 || !tt.HasText(locales.TrashAreYouSure()) {
		t.Fatalf("the first Backspace: %d pages, asked %v", len(c.Pages), tt.HasText(locales.TrashAreYouSure()))
	}
	if len(a.pane().crossFolders) != 1 {
		t.Fatalf("Backspace on a page went back: %v", a.pane().crossFolders)
	}
	press(tt, ui.KeyUp)
	if a.trashAsk != "" || tt.HasText(locales.TrashAreYouSure()) {
		t.Fatal("a move did not let the question be")
	}
	press(tt, ui.KeyDown)
	press(tt, ui.KeyBackspace)
	press(tt, ui.KeyBackspace)
	if len(c.Pages) != 0 {
		t.Fatalf("Backspace twice: %d pages", len(c.Pages))
	}
	if !a.atHome(a.pane()) {
		t.Fatal("trashing left the cross")
	}
}

// TestCollectionTrashAsks: a collection is trashed only after it is asked: Backspace on its row on the cross asks
// beside it, and again trashes it; its menu's Move to trash opens a menu of one line, Are you sure?, which trashes it
// (#709).
func TestCollectionTrashAsks(t *testing.T) {
	a, tt := crossApp(t)
	has := func(dir string) bool {
		for _, c := range a.lib.Collections {
			if c.Dir == dir {
				return true
			}
		}
		return false
	}
	c := a.lib.Collections[0]
	if c.Journal {
		c = a.lib.Collections[1]
	}
	press(tt, ui.KeyRight)
	press(tt, ui.KeyBackspace)
	if !has(c.Dir) || !tt.HasText(locales.TrashAreYouSure()) {
		t.Fatalf("the first Backspace: there %v, asked %v", has(c.Dir), tt.HasText(locales.TrashAreYouSure()))
	}
	press(tt, ui.KeyBackspace)
	if has(c.Dir) {
		t.Fatal("Backspace twice left the collection")
	}

	d, err := a.lib.NewCollection("Ikinci")
	if err != nil {
		t.Fatal(err)
	}
	var trash menuItem
	for _, it := range a.collectionMenu(d) {
		if it.title == "moveToTrash" {
			trash = it
		}
	}
	if trash.run != nil || trash.items == nil {
		t.Fatal("Move to trash trashes without asking")
	}
	sure := trash.items()
	if len(sure) != 1 || sure[0].title != locales.TrashAreYouSure() || !has(d.Dir) {
		t.Fatalf("Move to trash asks %v", sure)
	}
	sure[0].run()
	if has(d.Dir) {
		t.Fatal("Are you sure? left the collection")
	}
}

// tableApp is a test app on its collection's table, of three pages, the keys on the first row.
func tableApp(t *testing.T) (*app, *ui.Tester, *Collection) {
	t.Helper()
	a, tt := newTestApp(t, "Metin\n")
	tt.SetSize(1200, 800)
	c := a.lib.Collections[0]
	for _, ti := range []string{"Bir", "Iki"} {
		if _, err := c.NewPage(nil, ti); err != nil {
			t.Fatal(err)
		}
	}
	a.openCollection(c)
	tt.Advance(time.Second)
	return a, tt, c
}

// TestTableBackspaceAsks: Backspace on a row of the table asks beside its title, a move lets it be, and twice trashes
// the page (#703).
func TestTableBackspaceAsks(t *testing.T) {
	a, tt, c := tableApp(t)
	n := len(c.Pages)
	first := a.pane().coll.Pages
	_ = first
	press(tt, ui.KeyBackspace)
	if len(c.Pages) != n || !tt.HasText(locales.TrashAreYouSure()) {
		t.Fatalf("the first Backspace: %d pages of %d, asked %v", len(c.Pages), n, tt.HasText(locales.TrashAreYouSure()))
	}
	press(tt, ui.KeyDown)
	if tt.HasText(locales.TrashAreYouSure()) {
		t.Fatal("a move did not let the question be")
	}
	press(tt, ui.KeyBackspace)
	press(tt, ui.KeyBackspace)
	if len(c.Pages) != n-1 {
		t.Fatalf("Backspace twice: %d pages of %d", len(c.Pages), n)
	}
}

// TestTableSelectTrashMove: the Select button over the rows chooses pages; the chosen are moved to another collection
// from the bar, and trashed by Backspace twice; Escape ends the choosing before it goes home (#703).
func TestTableSelectTrashMove(t *testing.T) {
	a, tt, c := tableApp(t)
	other, err := a.lib.NewCollection("Arsiv")
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(locales.ViewsSelect()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !a.pane().bulk.on {
		t.Fatal("Select did not start the choosing")
	}
	for _, ti := range []string{"Bir", "Iki"} {
		if err := tt.Click(ti); err != nil {
			t.Fatal(err)
		}
		tt.Advance(100 * time.Millisecond)
	}
	if len(a.pane().bulk.sel) != 2 {
		t.Fatalf("%d chosen", len(a.pane().bulk.sel))
	}
	if err := tt.Click(locales.BlocksMove()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(collDisplayName(other)); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	if len(other.Pages) != 2 {
		t.Fatalf("moved %d pages, %d left", len(other.Pages), len(c.Pages))
	}
	// the one left, chosen, trashed by Backspace twice
	if err := tt.Click(locales.ViewsSelect()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	press(tt, ui.KeyEnter) // the keys on the row: ↵ chooses it
	if len(a.pane().bulk.sel) != 1 {
		t.Fatalf("↵ chose %d", len(a.pane().bulk.sel))
	}
	press(tt, ui.KeyBackspace)
	press(tt, ui.KeyBackspace)
	if len(c.Pages) != 0 {
		t.Fatalf("Backspace twice on the chosen: %d pages left", len(c.Pages))
	}
	a.pane().bulk.on = true
	press(tt, ui.KeyEscape)
	if a.pane().bulk.on || a.atHome(a.pane()) {
		t.Fatalf("Escape while choosing: choosing %v, home %v", a.pane().bulk.on, a.atHome(a.pane()))
	}
}

// TestTrashAskShots draws the question on the cross and on the table, and the table choosing: run with TRASHASK=dir.
func TestTrashAskShots(t *testing.T) {
	dir := os.Getenv("TRASHASK")
	if dir == "" {
		t.Skip()
	}
	save := func(tt *ui.Tester, name string) {
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	a, tt := crossApp(t)
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyBackspace)
	save(tt, "cross-ask")
	_ = a
	a, tt, _ = tableApp(t)
	save(tt, "table")
	press(tt, ui.KeyBackspace)
	save(tt, "table-ask")
	press(tt, ui.KeyDown)
	tt.Click(locales.ViewsSelect())
	tt.Advance(300 * time.Millisecond)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyEnter)
	save(tt, "table-choosing")
	tt.Click(locales.BlocksMove())
	save(tt, "table-move")
}
