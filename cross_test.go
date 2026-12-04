package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// crossApp is a test app on the cross: a collection "Test" of the page "Sayfa", and the journal.
func crossApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt := newTestApp(t, "Metin\n")
	tt.SetSize(1200, 800)
	a.goHome()
	tt.Advance(time.Second)
	if !a.atHome(a.pane()) {
		t.Fatal("not on the cross")
	}
	return a, tt
}

// press presses key and lets the cross settle.
func press(tt *ui.Tester, key ui.Key) {
	tt.Key(0, key)
	tt.Advance(400 * time.Millisecond)
}

// TestCrossCategories: the cross starts on the journal; ← and → go along the bar, which ends at the profile and the
// trash, and each category shows its rows.
func TestCrossCategories(t *testing.T) {
	a, tt := crossApp(t)
	cs := &a.pane().crossState
	if cs.crossCat != "journal" {
		t.Fatalf("the cross starts on %q", cs.crossCat)
	}
	if !tt.HasText(locales.CommonToday()) {
		t.Fatal("the journal's column has no row for today")
	}
	press(tt, ui.KeyRight)
	if cs.crossCat != "collections" || !tt.HasText("Test") {
		t.Fatalf("→ went to %q", cs.crossCat)
	}
	for range 10 {
		press(tt, ui.KeyRight)
	}
	if cs.crossCat != "trash" {
		t.Fatalf("the bar ends at %q", cs.crossCat)
	}
	for range 10 {
		press(tt, ui.KeyLeft)
	}
	if cs.crossCat != "profile" {
		t.Fatalf("the bar starts at %q", cs.crossCat)
	}
	if err := tt.Click(locales.CrossCollections()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if cs.crossCat != "collections" {
		t.Fatalf("a click on a category chose %q", cs.crossCat)
	}
}

// TestCrossFolders: a collection opens in place as a folder, a page with pages under it too; its first row opens the
// page; ⌘\ and Escape come back to the cross where it was left, and ← out of the folders.
func TestCrossFolders(t *testing.T) {
	a, tt := crossApp(t)
	cs := &a.pane().crossState
	page := a.lib.Collections[0].Pages[0]
	if _, err := page.Coll.NewPage(page, "Alt"); err != nil {
		t.Fatal(err)
	}
	press(tt, ui.KeyRight) // the collections
	press(tt, ui.KeyEnter) // into "Test"
	if len(cs.crossFolders) != 1 || !tt.HasText(locales.CrossOpenCollection()) {
		t.Fatalf("the collection did not open in place: %v", cs.crossFolders)
	}
	press(tt, ui.KeyRight) // in a folder, → goes nowhere
	if cs.crossCat != "collections" {
		t.Fatalf("→ left the folder for %q", cs.crossCat)
	}
	for range 2 { // past the collection's own rows, to its page
		press(tt, ui.KeyDown)
	}
	press(tt, ui.KeyEnter) // the page has a page under it: a folder
	if len(cs.crossFolders) != 2 || !tt.HasText("Alt") {
		t.Fatalf("the page did not open as a folder: %v", cs.crossFolders)
	}
	press(tt, ui.KeyEnter) // its first row opens it
	if a.atHome(a.pane()) || a.pane().page != page {
		t.Fatalf("the page did not open: %v", a.pane().page)
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(400 * time.Millisecond)
	if !a.atHome(a.pane()) || len(cs.crossFolders) != 2 {
		t.Fatalf("⌘\\ did not come back to the cross as it was: %v", cs.crossFolders)
	}
	press(tt, ui.KeyLeft)
	press(tt, ui.KeyEscape)
	if len(cs.crossFolders) != 0 {
		t.Fatalf("← and Escape did not leave the folders: %v", cs.crossFolders)
	}
	press(tt, ui.KeyEnter) // the collection, again
	press(tt, ui.KeyUp)
	press(tt, ui.KeyUp) // its first row
	press(tt, ui.KeyEnter)
	if a.pane().screen != screenCollection {
		t.Fatalf("the collection's row opened screen %v", a.pane().screen)
	}
	press(tt, ui.KeyEscape)
	if !a.atHome(a.pane()) {
		t.Fatal("Escape on the collection did not come back to the cross")
	}
}

// TestCrossHistory: a page opened from the cross goes back to it with ⌘[, and the cross is a place of the history.
func TestCrossHistory(t *testing.T) {
	a, tt := crossApp(t)
	page := a.lib.Collections[0].Pages[0]
	a.open(page)
	tt.Advance(300 * time.Millisecond)
	if !a.step(-1) || !a.atHome(a.pane()) {
		t.Fatal("back from the page did not come to the cross")
	}
	if !a.step(1) || a.pane().page != page {
		t.Fatal("forward did not come back to the page")
	}
}

// TestCrossRename: the menu of a page's row renames it in place, in a field on the row.
func TestCrossRename(t *testing.T) {
	a, tt := crossApp(t)
	page := a.lib.Collections[0].Pages[0]
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown) // the page's row
	press(tt, ui.KeySpace)
	if err := tt.ChooseMenuItem(msg("common_rename")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Advance(300 * time.Millisecond)
	if a.renaming != page {
		t.Fatalf("the row is not renamed in place: %v", a.renaming)
	}
	a.renameText = "Yeni ad"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if page.Title != "Yeni ad" || a.renaming != nil {
		t.Fatalf("renamed to %q, still renaming %v", page.Title, a.renaming)
	}
	if !a.atHome(a.pane()) {
		t.Fatal("the Return that kept the name opened the page")
	}
}

// TestCrossWave: the profile's Background is a folder of the wave's colorings; one chosen is kept in the settings.
func TestCrossWave(t *testing.T) {
	a, tt := crossApp(t)
	press(tt, ui.KeyLeft)
	press(tt, ui.KeyLeft) // the profile
	press(tt, ui.KeyDown) // Background
	press(tt, ui.KeyEnter)
	if !tt.HasText(locales.CrossMonthsColor()) || !tt.HasText(waveName(1)) {
		t.Fatal("the colorings are not listed")
	}
	for range 8 {
		press(tt, ui.KeyDown)
	}
	press(tt, ui.KeyEnter)
	if a.settings.Wave != 8 {
		t.Fatalf("the coloring chosen is %d, want 8", a.settings.Wave)
	}
	if got := cross.Ground(a.settings.Wave, a.clock()); got != cross.Ground(8, a.clock()) {
		t.Fatal("the wave is not drawn in the coloring chosen")
	}
}

// TestCrossLongColumn: a column of hundreds of pages builds only the rows around the chosen one, and End goes to the
// last.
func TestCrossLongColumn(t *testing.T) {
	a, tt := crossApp(t)
	c := a.lib.Collections[0]
	for i := range 300 {
		if _, err := c.NewPage(nil, fmt.Sprintf("P%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	if n := a.pane().crossBuilt; n > 15 {
		t.Fatalf("%d rows built of a column of 303", n)
	}
	press(tt, ui.KeyEnd)
	last := c.Pages[len(c.Pages)-1].Title
	if !tt.HasText(last) || tt.HasText(locales.CrossOpenCollection()) {
		t.Fatalf("End did not go to the last row, %s", last)
	}
}

// TestCrossTrashPage: a page sent to the trash from its row's menu leaves the column, and the cross stays.
func TestCrossTrashPage(t *testing.T) {
	a, tt := crossApp(t)
	c := a.lib.Collections[0]
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown)
	press(tt, ui.KeySpace)
	if err := tt.ChooseMenuItem(msg("moveToTrash")); err != nil {
		t.Fatal(err, tt.Menu())
	}
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find("Sayfa"); len(c.Pages) != 0 || ok {
		t.Fatalf("the page is still there: %d pages", len(c.Pages))
	}
}

// TestCrossWavePreview: a coloring of the wave chosen in ⌘P shows as it is passed over, goes back on Escape, and stays
// on Return.
func TestCrossWavePreview(t *testing.T) {
	a, tt := crossApp(t)
	a.openCommands()
	tt.Frame()
	typeEach(tt, "arka plan: siyah")
	tt.Frame()
	tt.Frame()
	if a.settings.Wave != 13 {
		t.Fatalf("the black wave was not shown: %d", a.settings.Wave)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
	if a.settings.Wave != 0 {
		t.Fatalf("Escape did not put the month's wave back: %d", a.settings.Wave)
	}
	a.openCommands()
	tt.Frame()
	typeEach(tt, "arka plan: siyah")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if a.settings.Wave != 13 {
		t.Fatalf("Return did not keep the black wave: %d", a.settings.Wave)
	}
}
