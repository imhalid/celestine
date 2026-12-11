package main

import (
	"fmt"
	"os"
	"strings"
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

// TestCrossRowsIn: a category chosen along the bar, its rows come in from the side the cross moved to, the chosen one
// first, and settle where they rest, the column left going to the other side (#708).
func TestCrossRowsIn(t *testing.T) {
	a, tt := crossApp(t)
	cs := &a.pane().crossState
	press(tt, ui.KeyRight) // the collections, from the right
	tt.Advance(2 * time.Second)
	rest, _ := tt.Find("Test")
	for _, k := range []ui.Key{ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, k)
		tt.Advance(16 * time.Millisecond)
		if k == ui.KeyLeft {
			continue // the journal, from the left
		}
		if cs.crossIn != "collections" || cs.crossInDir != 1 {
			t.Fatalf("→ came in as %q from %v", cs.crossIn, cs.crossInDir)
		}
		r, ok := tt.Find("Test")
		if !ok || r.X <= rest.X {
			t.Fatalf("a row coming from the right is at %v, at rest %v", r.X, rest.X)
		}
		tt.Advance(2 * time.Second)
		if r, _ := tt.Find("Test"); r.X != rest.X || cs.crossIn != "" {
			t.Fatalf("the rows settled at %v, not %v (%q)", r.X, rest.X, cs.crossIn)
		}
	}
	press(tt, ui.KeyLeft)
	if cs.crossInDir != -1 {
		t.Fatalf("← came in from %v", cs.crossInDir)
	}
	// the column left goes the way the new one's rows slide: → sends the journal's off to the left, and then it is gone
	tt.Advance(2 * time.Second)
	today, _ := tt.Find(locales.CommonToday())
	tt.Key(0, ui.KeyRight)
	tt.Advance(100 * time.Millisecond)
	if r, ok := tt.Find(locales.CommonToday()); !ok || r.X >= today.X {
		t.Fatalf("the journal's row going is at %v (%v), at rest %v", r.X, ok, today.X)
	}
	tt.Advance(time.Second)
	if tt.HasText(locales.CommonToday()) || len(cs.crossLeft) != 0 {
		t.Fatalf("the journal's column stayed (%v)", cs.crossLeft)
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
	if err := tt.Click(msg("common_rename")); err != nil {
		t.Fatal(err, crossOptions(a))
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

// TestCrossWave: the profile's Background is a folder of the wave's colorings: Midnight, Twilight, the scenes and the
// month's first, the others in a folder of their own; one chosen is kept in the settings.
func TestCrossWave(t *testing.T) {
	a, tt := crossApp(t)
	press(tt, ui.KeyLeft)
	press(tt, ui.KeyLeft) // the profile
	press(tt, ui.KeyDown) // Background
	press(tt, ui.KeyEnter)
	if !tt.HasText(locales.CrossMidnight()) || !tt.HasText(locales.CrossShimmer()) || !tt.HasText(locales.CrossSilk()) || !tt.HasText(locales.CrossMoreColors()) {
		t.Fatalf("the colorings are not listed: %v", tt.Texts())
	}
	press(tt, ui.KeyDown) // Twilight
	press(tt, ui.KeyEnter)
	if a.settings.Wave != cross.Shimmer {
		t.Fatalf("the coloring chosen is %d, want Twilight's", a.settings.Wave)
	}
	press(tt, ui.KeyDown) // Silk, the first scene
	press(tt, ui.KeyEnter)
	if a.settings.Wave != cross.Silk || waveScene(a.settings.Wave) == nil {
		t.Fatalf("the coloring chosen is %d, want Silk's, a scene", a.settings.Wave)
	}
	for range len(waveFirst) - 2 { // the other scenes and the month's, to More colors
		press(tt, ui.KeyDown)
	}
	press(tt, ui.KeyEnter)
	if !tt.HasText(waveName(1)) {
		t.Fatalf("the other colorings are not in their folder: %v", tt.Texts())
	}
	for range 7 {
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
	if err := tt.Click(msg("moveToTrash")); err != nil {
		t.Fatal(err, crossOptions(a))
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

// TestCrossSettingsPlaced: every setting is a row of a section's folder on the cross, and none is placed that is not a
// setting.
func TestCrossSettingsPlaced(t *testing.T) {
	names, placed := map[string]bool{}, map[string]int{}
	for _, d := range settingDefsFor(true) {
		names[d.name] = true
	}
	for _, rows := range settingRows {
		for _, n := range rows {
			placed[n]++
			if !names[n] {
				t.Errorf("%q is placed but is not a setting", n)
			}
		}
	}
	for n := range names {
		if placed[n] != 1 {
			t.Errorf("the setting %q is in %d sections of the cross", n, placed[n])
		}
	}
}

// TestCrossSettingPanel: a setting's row opens its values on the panel at the one it has; ↓ and Return keep another,
// and Escape leaves it as it was, a coloring of the wave shown while it was passed over put back too.
func TestCrossSettingPanel(t *testing.T) {
	a, tt := crossApp(t)
	cs := &a.pane().crossState
	press(tt, ui.KeyLeft) // the settings
	for range tabEditor {
		press(tt, ui.KeyDown)
	}
	press(tt, ui.KeyEnter) // the editor's folder
	rows := a.crossSettingRows(tabEditor)
	if len(cs.crossFolders) != 1 || !tt.HasText(msg("common_fontSize")) || !strings.HasPrefix(rows[len(rows)-1].key, "band:") {
		t.Fatalf("the editor's settings are not its folder: %v", cs.crossFolders)
	}
	for i, it := range a.crossSettingRows(tabEditor) {
		if it.key == "setting:common_fontSize" {
			cs.crossRows[cs.crossCat+"/"+cs.crossFolders[0]] = i
		}
	}
	tt.Frame()
	size := a.settings.FontSize
	press(tt, ui.KeyEnter)
	if cs.crossPick == nil || cs.crossPick.def.name != "common_fontSize" {
		t.Fatal("the font size's panel did not open")
	}
	press(tt, ui.KeyDown)
	press(tt, ui.KeyEnter)
	if cs.crossPick != nil || a.settings.FontSize <= size {
		t.Fatalf("↓ and Return kept %v, it was %v", a.settings.FontSize, size)
	}

	press(tt, ui.KeyEscape) // out of the folder
	press(tt, ui.KeyUp)     // to the appearance
	for range tabEditor - tabAppearance - 1 {
		press(tt, ui.KeyUp)
	}
	press(tt, ui.KeyEnter)
	press(tt, ui.KeyEnter) // its first row, the background
	if cs.crossPick == nil || cs.crossPick.def.name != "cross_background" {
		t.Fatalf("the background's panel did not open: %v", cs.crossPick)
	}
	press(tt, ui.KeyDown) // the coloring after Midnight in the order they are offered: Twilight
	if a.settings.Wave != cross.Shimmer {
		t.Fatalf("the coloring passed over is not shown: %d", a.settings.Wave)
	}
	press(tt, ui.KeyEscape)
	if cs.crossPick != nil || a.settings.Wave != 0 || !a.atHome(a.pane()) || len(cs.crossFolders) != 1 {
		t.Fatalf("Escape did not leave the wave as it was: %d, folders %v", a.settings.Wave, cs.crossFolders)
	}
}

// TestCrossCrumb: the window's top says where a page opened from the cross is, and a click on it comes back to the
// cross; the day and the time are at its right.
func TestCrossCrumb(t *testing.T) {
	a, tt := crossApp(t)
	press(tt, ui.KeyRight) // the collections
	press(tt, ui.KeyEnter)
	for range 2 {
		press(tt, ui.KeyDown)
	}
	press(tt, ui.KeyEnter) // the page
	if a.atHome(a.pane()) || !tt.HasText(locales.CrossCollections()+"  ›  Sayfa") || !tt.HasText(clockAt(a)) {
		t.Fatalf("the top does not say where the page is: %v", tt.Texts())
	}
	if err := tt.Click(locales.CrossHome()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !a.atHome(a.pane()) {
		t.Fatal("a click on where the page is did not come back to the cross")
	}
}

// TestCrossSettingBands: what a setting's row cannot hold is on the cross, no "More settings" left: the task tags' band
// opens over the editor's section, its keys its own, the cross's Space, Backspace and ← doing nothing under it; Escape
// closes it to the section's folder. The welcome, the library's and the account's rows are there too.
func TestCrossSettingBands(t *testing.T) {
	a, tt := crossApp(t)
	pn := a.pane()
	for tab := range settingsSections {
		for _, it := range a.crossSettingRows(tab) {
			if it.label == locales.CommonSettings() || it.key == "settings-screen:"+settingsSections[tab].name {
				t.Fatalf("section %d still has its screen", tab)
			}
		}
	}
	a.openSettingsAt(tabEditor)
	a.openBand("taskTags")
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	folder := "settings:" + settingsSections[tabEditor].name
	if !a.sband.open || a.sband.key != "taskTags" || len(pn.crossFolders) != 1 || pn.crossFolders[0] != folder {
		t.Fatalf("the editor's section did not open with the tags' band: %+v %v", a.sband, pn.crossFolders)
	}
	if !tt.HasText(msg("tasks_tagStatuses")) {
		t.Fatal("the band is not drawn")
	}
	for _, k := range []ui.Key{ui.KeySpace, ui.KeyBackspace, ui.KeyLeft} {
		press(tt, k)
	}
	if !a.sband.open || pn.crossCat != "settings" || len(pn.crossFolders) != 1 || pn.crossPick != nil {
		t.Fatalf("the cross took the band's keys: band %v, %s %v", a.sband.open, pn.crossCat, pn.crossFolders)
	}
	press(tt, ui.KeyEscape)
	if a.sband.open || len(pn.crossFolders) != 1 || pn.crossFolders[0] != folder {
		t.Fatalf("Escape did not close the band to the folder: %v %v", a.sband.open, pn.crossFolders)
	}
	has := func(tab int, key string) bool {
		for _, it := range a.crossSettingRows(tab) {
			if it.key == key {
				return true
			}
		}
		return false
	}
	if !has(tabGeneral, "welcome-again") || !has(tabAppearance, "band:typefaces") || !has(tabEditor, "band:taskTags") ||
		!has(tabLibrary, "library-folder") || !has(tabSync, "account") || !has(tabAdvanced, "update-check") {
		t.Fatal("a section's rows are missing")
	}
}

// TestAccountScreen: the account is a screen of its own, opened from the sync's section, in the history as a screen is;
// Escape goes back to the cross.
func TestAccountScreen(t *testing.T) {
	a, tt := crossApp(t)
	pn := a.pane()
	a.openSettingsAt(tabSync)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if pn.screen != screenAccount || a.sband.open || a.hereOf(pn).kind != "account" {
		t.Fatalf("the sync's section did not open the account's screen: %v %+v", pn.screen, a.sband)
	}
	if !tt.HasText(locales.AccountAccount()) || !tt.HasText(locales.CrossSignedOut()) {
		t.Fatal("the account's screen is not drawn")
	}
	press(tt, ui.KeyEscape)
	if !a.atHome(pn) {
		t.Fatalf("Escape did not go back to the cross: %v", pn.screen)
	}
	a.goTo(place{kind: "account"})
	if pn.screen != screenAccount {
		t.Fatal("the history did not come back to the account")
	}
}

// TestAccountArrows: on the account's screen ↓ and ↑ go among its controls, as the PS3 went down its settings, from
// the first as the screen comes, staying at the ends, and out of a box one types into too.
func TestAccountArrows(t *testing.T) {
	a, tt := crossApp(t)
	a.openAccount()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	nav := a.xmb.current()
	if nav.n < 3 || nav.at != 0 {
		t.Fatalf("the screen's stops: %d, focused %d", nav.n, nav.at)
	}
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown)
	if nav.at != 2 {
		t.Fatalf("↓ twice went to %d", nav.at)
	}
	press(tt, ui.KeyUp)
	if nav.at != 1 {
		t.Fatalf("↑ went to %d", nav.at)
	}
	press(tt, ui.KeyUp)
	press(tt, ui.KeyUp)
	if nav.at != 0 {
		t.Fatalf("↑ past the first went to %d", nav.at)
	}
	for range nav.n + 2 {
		press(tt, ui.KeyDown)
	}
	if nav.at != nav.n-1 {
		t.Fatalf("↓ past the last went to %d of %d", nav.at, nav.n)
	}
	// down to a box one types into, and on out of it
	a.settings.SyncMode = "dir"
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	for i := 0; i < nav.n && !tt.Focused(msg("folder")); i++ {
		press(tt, ui.KeyDown)
	}
	if !tt.Focused(msg("folder")) {
		t.Fatalf("↓ never came to the folder's box: at %d of %d", nav.at, nav.n)
	}
	in := nav.at
	press(tt, ui.KeyDown)
	if nav.at != in+1 {
		t.Fatalf("↓ in the box stayed at %d (of %d)", nav.at, nav.n)
	}
	press(tt, ui.KeyUp)
	if nav.at != in || !tt.Focused(msg("folder")) {
		t.Fatalf("↑ did not come back to the box: %d", nav.at)
	}
}

// TestCrossBackups: the library's backups are a folder of the cross, the last first, each with its options: delete
// asks first, and deletes its file once asked.
func TestCrossBackups(t *testing.T) {
	st := testStore(t)
	lib, _ := OpenLibraryIn(st, StoreRoot)
	a := newApp(lib)
	a.backupDir = t.TempDir()
	path := touchBackup(t, a.backupDir, a.clock().Add(-time.Hour), "elle")
	var folder *crossItem
	for _, it := range a.crossSettingRows(tabLibrary) {
		if it.key == "backups" {
			folder = &it
		}
	}
	if folder == nil || folder.kids == nil {
		t.Fatal("no folder of the backups")
	}
	kids := folder.kids()
	if len(kids) != 1 || kids[0].key != "backup:"+path || kids[0].menu == nil {
		t.Fatalf("the backups: %+v", kids)
	}
	var del *menuItem
	for _, m := range kids[0].menu() {
		if m.danger {
			del = &m
		}
	}
	if del == nil {
		t.Fatal("no delete among the options")
	}
	del.run()
	if !a.asking.open {
		t.Fatal("delete did not ask first")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("deleted before it was asked")
	}
	a.asking.run()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the backup is still there")
	}
}

// TestBandButtonKeys: a dialog's buttons go with ← and →, and Return presses the chosen one: its own answer is chosen
// as it opens, ← chooses Cancel before it, and Return there runs nothing.
func TestBandButtonKeys(t *testing.T) {
	a, tt := crossApp(t)
	ran := 0
	a.ask("Sil?", "", "Sil", func() { ran++ })
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if a.xmb.band.at != a.xmb.band.was-1 {
		t.Fatalf("the answer is not chosen: %+v", a.xmb.band)
	}
	press(tt, ui.KeyLeft)
	press(tt, ui.KeyEnter)
	if a.asking.open || ran != 0 {
		t.Fatalf("Return on Cancel: open %v, ran %d", a.asking.open, ran)
	}
	a.ask("Sil?", "", "Sil", func() { ran++ })
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	press(tt, ui.KeyLeft)
	press(tt, ui.KeyRight)
	press(tt, ui.KeyEnter)
	if ran != 1 {
		t.Fatalf("Return on the answer ran %d", ran)
	}
}

// TestCrossLateTasks: a task past its day has a red mark on its row, in whatever folder it is, and no folder of its
// own; its words are read as written, a space the Markdown kept as "&#32;" not shown as such.
func TestCrossLateTasks(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] &#32;yaz [[2020-01-01]]\n- [ ] sonra [[2999-01-01]]\n")
	tt.Frame()
	var open *crossItem
	for _, it := range a.crossTasks() {
		if it.key == "tasks:late" {
			t.Fatal("a folder of the late tasks")
		}
		if it.key == "tasks:open" {
			open = &it
		}
	}
	if open == nil {
		t.Fatal("no folder of the open tasks")
	}
	late := map[string]bool{}
	for _, it := range open.kids() {
		late[it.label] = it.late
	}
	if v, ok := late["yaz"]; !ok || !v || late["sonra"] {
		t.Fatalf("the rows' marks: %v", late)
	}
}

// clockAt is the time the window's top shows, without its day.
func clockAt(a *app) string {
	_, at := crossDay(a.clock())
	return at
}

// TestCrossFolderMoves: into a folder the column left goes on its way to the left, the folder's coming from the right;
// out of it the other way, and each is no longer built once it has gone (#724).
func TestCrossFolderMoves(t *testing.T) {
	a, tt := crossApp(t)
	cs := &a.pane().crossState
	press(tt, ui.KeyRight) // the collections
	tt.Advance(time.Second)
	coll := "collections/coll:" + a.lib.Collections[0].Dir
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if out, ok := cs.crossOut["collections"]; !ok || out.along >= 0 || cs.crossIn != coll || cs.crossInDir != 1 {
		t.Fatalf("into the folder: out %+v, in %q from %v", cs.crossOut, cs.crossIn, cs.crossInDir)
	}
	if !tt.HasText(locales.NewCollection()) || !tt.HasText(locales.CrossOpenCollection()) {
		t.Fatal("the column left is not seen going as the folder's comes")
	}
	tt.Advance(2 * time.Second)
	if len(cs.crossOut) != 0 || tt.HasText(locales.NewCollection()) {
		t.Fatalf("the column left stayed: %+v", cs.crossOut)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if out, ok := cs.crossOut[coll]; !ok || out.along <= 0 || cs.crossIn != "collections" || cs.crossInDir >= 0 {
		t.Fatalf("out of the folder: out %+v, in %q from %v", cs.crossOut, cs.crossIn, cs.crossInDir)
	}
	tt.Advance(2 * time.Second)
	if len(cs.crossOut) != 0 || tt.HasText(locales.CrossOpenCollection()) {
		t.Fatalf("the folder's column stayed: %+v", cs.crossOut)
	}
}

// TestGlassQuant verifies that channel quantization never overflows uint8 (e.g., white 255 stays 255).
func TestGlassQuant(t *testing.T) {
	cases := [][2]uint8{{0, 0}, {8, 0}, {9, 17}, {127, 119}, {247, 255}, {255, 255}}
	for _, tc := range cases {
		if got := glassQuant(tc[0]); got != tc[1] {
			t.Fatalf("glassQuant(%d) = %d, want %d", tc[0], got, tc[1])
		}
	}
}
