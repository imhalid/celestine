package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestSearchByKeys checks that the library search screen can be operated completely from the keyboard:
// typing narrows results, ↓ moves focus into the first result, ⇧↵ opens its page menu, and ↵ opens the page.
func TestSearchByKeys(t *testing.T) {
	a, tt := newTestApp(t, "alfa merhaba\n")
	coll := a.lib.Collections[0]
	p2, err := coll.NewPage(nil, "İkinci")
	if err != nil {
		t.Fatal(err)
	}
	if err := p2.SaveText("beta benzersizkelime"); err != nil {
		t.Fatal(err)
	}
	a.openSearch("benzersizkelime")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !tt.Focused(locales.SearchResultLabel("İkinci")) {
		t.Fatalf("↓ did not focus the first search result")
	}

	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if !a.ctx.open {
		t.Fatal("⇧↵ on a search result did not open its page menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)

	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if a.pane().page != p2 {
		t.Fatalf("↵ on the search result did not open İkinci (screen=%v, page=%v)", a.pane().screen, a.pane().page)
	}
}

// TestCollectionSortByKeys checks that the collection head's options menu exposes keyboard-accessible sorting.
func TestCollectionSortByKeys(t *testing.T) {
	a, _, coll := viewsLibrary(t)
	v := coll.View()
	menu := a.collScreenMenu(a.pane(), coll, v)
	var sortSub func() []menuItem
	for _, it := range menu {
		if it.title == locales.ViewsSort() {
			sortSub = it.items
			break
		}
	}
	if sortSub == nil {
		t.Fatal("Sort submenu missing from collScreenMenu")
	}
	items := sortSub()
	if len(items) == 0 {
		t.Fatal("Sort submenu has no sortable columns")
	}
	wasDesc := v.Desc
	items[0].run() // Title is default sort; running it again flips direction
	if v.Desc == wasDesc {
		t.Fatalf("running sort item did not flip sort direction (desc=%v)", v.Desc)
	}
}

// TestEditorMenusByKeys checks ⌘↵ task toggle, ⌘. block menu (with task kinds), and ⇧⌘. page menu.
func TestEditorMenusByKeys(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] görev deneme\n")
	tt.SetSize(1100, 720)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	pn := a.pane()
	pn.doc.SetSelection(0, 0)
	pn.refocus = true
	tt.Frame()

	// ⌘↵ toggles task checkbox
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if !pn.doc.Text().ParagraphStyleAt(0).Checked {
		t.Fatal("⌘↵ did not toggle the task checkbox")
	}

	// ⌘. opens block menu with task kind submenu
	tt.Key(ui.Cmd, ui.KeyPeriod)
	tt.Advance(200 * time.Millisecond)
	if !a.ctx.open {
		t.Fatal("⌘. did not open the block menu")
	}
	hasTaskKind := false
	for _, it := range a.ctx.items {
		if it.title == "common_task" && it.items != nil {
			hasTaskKind = true
			break
		}
	}
	if !hasTaskKind {
		t.Fatal("block menu on a task paragraph is missing the task kind submenu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)

	// ⇧⌘. opens page menu
	tt.Key(ui.Cmd|ui.Shift, ui.KeyPeriod)
	tt.Advance(200 * time.Millisecond)
	if !a.ctx.open {
		t.Fatal("⇧⌘. did not open the page menu")
	}
}

// TestPageFooterByKeys checks ↓ at the end of a page moves into backlinks and ↵ opens the linking page.
func TestPageFooterByKeys(t *testing.T) {
	a, tt := newTestApp(t, "hedef metin")
	tt.SetSize(1100, 720)
	target := a.pane().page
	linker, err := target.Coll.NewPage(nil, "Kaynak")
	if err != nil {
		t.Fatal(err)
	}
	if err := linker.SaveText("bak [[" + target.Title + "]]"); err != nil {
		t.Fatal(err)
	}
	a.linksStale()
	a.linksTo(target, a.clock(), true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	pn := a.pane()
	end := pn.doc.Text().Len()
	pn.doc.SetSelection(end, end)
	pn.refocus = true
	tt.Frame()
	tt.Frame()

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !tt.Focused(locales.CommonLinkLabel("Kaynak")) {
		t.Fatalf("↓ at end of page did not focus backlink (foot stops=%d)", pn.foot.n)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if a.pane().page != linker {
		t.Fatalf("↵ on focused backlink did not open Kaynak (got %v)", a.pane().page)
	}
}

// TestKeyboardPickersHintsAndToastUndo checks collection settings arrow pickers, dynamic Cross/Page hints, and ⌘Z toast action.
func TestKeyboardPickersHintsAndToastUndo(t *testing.T) {
	a, tt := crossApp(t)

	// Home screen hints exist
	if hs := a.hints(); len(hs) < 3 {
		t.Fatalf("home screen hints missing: %v", hs)
	}

	// Toast action triggered by ⌘Z outside text input
	undone := 0
	a.toastAction("Silindi", locales.CommonUndo(), func() { undone++ })
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if undone != 1 {
		t.Fatalf("⌘Z did not trigger active toast action (undone=%d)", undone)
	}

	// Collection settings tabs switch with →
	coll := a.lib.Collections[0]
	a.openCollSettings(coll, 0)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.Focused(locales.CollectionSettings()) {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if tt.Focused(locales.CollectionSettings()) {
		tt.Key(0, ui.KeyRight)
		tt.Frame()
		if a.cs.tab != 1 {
			t.Fatalf("→ on collection settings tabs gave tab=%d, want 1", a.cs.tab)
		}
	}
}

// TestEditorChipOpenAndBlockGlow checks ⌘↵ opening a [[Page]] chip under the caret, ⌥↓ landing glow, and reactive wave kick/fly helpers.
func TestEditorChipOpenAndBlockGlow(t *testing.T) {
	a, tt := newTestApp(t, "ilk satır\n\nikinci satır\n")
	tt.SetSize(1100, 720)
	coll := a.lib.Collections[0]
	dest, err := coll.NewPage(nil, "Hedef")
	if err != nil {
		t.Fatal(err)
	}
	pn := a.pane()
	pn.doc.SetSelection(0, 0)
	pn.refocus = true
	tt.Frame()

	// ⌥↓ moves block and triggers landing glow
	if !a.blockKey(1) {
		t.Fatal("blockKey(1) did not move block down")
	}
	if pn.grip.landAt.IsZero() {
		t.Fatal("blockKey did not trigger landing glow")
	}

	// Insert [[Hedef]] chip and open it via ⌘↵ without mouse
	a.insertChip(0, &chip{kind: "page", target: "Hedef"})
	pn.doc.SetSelection(1, 1)
	pn.refocus = true
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if a.pane().page != dest {
		t.Fatalf("⌘↵ on [[Hedef]] chip did not open Hedef (got %v)", a.pane().page)
	}

	// Wave impulse and collection/account viewfly matchers
	a.waveKick(1)
	if a.wave.vel <= 0 {
		t.Fatalf("waveKick(1) did not set positive velocity: %v", a.wave.vel)
	}
	if _, ok := rowFly(crossItem{key: "open-coll:kitaplar"}); !ok {
		t.Fatal("rowFly missing for open-coll:")
	}
	if _, ok := rowIconFly(crossItem{key: "account"}); !ok {
		t.Fatal("rowIconFly missing for account")
	}
}
