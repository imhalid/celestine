package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The context menu, the one for the whole app: a right click on a row of the tree, a page in a list or on a board,
// a field, or a page in the trash opens that thing's own menu where the pointer is (contextOn, popMenu), and the "…"
// of the bar, a few buttons and a block's margin open one where they are (showContext), from an anchor at that point.
// Both are MyGo's menu drawn in the window (popmenu.go): its keys (↑↓ ← → ↵ Esc, the first letters of a line), its
// submenus (a line made by into, with ›) and its placement are MyGo's. Its lines are the ones that thing offers.

type ctxMenu struct {
	open  bool
	inSet bool // opened in the settings' window, and drawn there (setwin.go)
	x, y  float32
	items []menuItem // what the menu offers; nil when none is open
}

// showContext opens the menu at x, y in the window.
func (a *app) showContext(x, y float32, items []menuItem) {
	a.ctx = ctxMenu{open: true, x: x, y: y, items: phoneItems(items)}
	if len(a.ctx.items) > 0 {
		a.sound(cross.CueOpen)
	}
	if a.frame != nil { // asked for after the menu's anchor was built in this frame: it opens in the next
		a.frame()
	}
}

// rightClick reports a click of the secondary button on el, where in the
// window it was.
func rightClick(el ui.Element) (x, y float32, ok bool) {
	if !el.RightClicked() {
		return 0, 0, false
	}
	px, py, _ := el.PointerPosition()
	b := el.LayoutBounds()
	return b.X + px, b.Y + py, true
}

// phoneItems are items as a phone offers them: it has one pane, so what opens beside is not offered.
func phoneItems(items []menuItem) []menuItem {
	if !phone {
		return items
	}
	kept := items[:0:0]
	for _, it := range items {
		if it.title != "openInASidePane" {
			kept = append(kept, it)
		}
	}
	return kept
}

// contextOn gives el its right-click menu, built by menu as it opens.
func (a *app) contextOn(el ui.Element, menu func() []menuItem) {
	if menu != nil {
		a.popMenu(el, menu)
	}
}

// into is a line that opens another list beside the menu: a submenu.
func (a *app) into(title string, glyph *ui.SVG, items func() []menuItem) menuItem {
	return menuItem{title: title, glyph: glyph, items: items}
}

// contextView draws the menu, over the window, while it is open, and in the frame after a line of it was chosen,
// when the line runs. A line that opens another menu (showContext) leaves it open with the new lines.
func (a *app) contextView(c *ui.Context) {
	m := &a.ctx
	if m.items == nil || !a.overlayHere(m.inSet) {
		return
	}
	items := m.items
	if menuAt(c, "ctx-at", locales.CtxContextMenu(), ui.Rect{X: m.x, Y: m.y}, &m.open, items) {
		a.sound(cross.CueConfirm)
	}
	if !m.open {
		m.items = nil
	}
}

// ---- what each thing offers ----

// pageMenu is what a page offers, the same wherever it is opened: its row in the tree, a list, a table, a board, its
// title and the "…" of the bar (#267). inPlace is a row that turns into a field to rename the page; elsewhere the
// page is opened and the caret put in its title.
func (a *app) pageMenu(p *Page, inPlace bool) []menuItem {
	out := []menuItem{{title: "common_open", glyph: iconPage, run: func() { a.open(p) }}}
	if !phone { // a phone has no side panel
		out = append(out, menuItem{title: "page_info", glyph: iconInfo, run: func() { a.open(p); a.showPanel() }})
	}
	if !p.Coll.Journal {
		rename := func() { a.open(p); a.pane().fresh = true }
		if inPlace {
			rename = func() { a.startRename(p, p.Title) }
		}
		out = append(out, menuItem{title: "common_rename", glyph: iconEdit, run: rename})
	}
	if p.Coll.SubPages {
		out = append(out, menuItem{title: "addASubPage", glyph: iconPlus, run: func() { a.newPage(p.Coll, p) }})
	}
	coverTitle := "page_addCover"
	if p.ImageCover() {
		coverTitle = "page_changeCover"
	}
	out = append(out, menuItem{title: coverTitle, group: "~", glyph: iconCover, run: func() { a.pickCover(p) }})
	if a.coverKind(p) != coverKindNone {
		out = append(out, menuItem{title: "common_removeCover", glyph: iconTrash, danger: true, run: func() { a.removeCover(p) }})
	}
	if !p.Coll.Journal {
		out = append(out, menuItem{title: "duplicate2", glyph: iconDuplicate, run: func() { a.duplicatePage(p) }})
	}
	out = append(out,
		menuItem{title: "page_copyLink", sub: "[[" + p.Title + "]]", group: "~", glyph: iconLink, run: func() { a.copyText("[[" + p.Title + "]]") }},
		menuItem{title: "page_copyMarkdown", glyph: iconPage, run: func() { a.copyText(a.currentMarkdown(p)) }},
		menuItem{title: "page_exportFile", glyph: iconExport, run: func() { a.exportPage(p) }})
	if !a.journalDay(p) { // a day of the journal is not deleted (#631)
		out = append(out, menuItem{title: "moveToTrash", group: "~", glyph: iconTrash, danger: true, run: func() { a.trashPage(p) }})
	}
	return out
}

// collectionMenu is what a collection offers.
func (a *app) collectionMenu(coll *Collection) []menuItem {
	out := []menuItem{
		{title: "common_open", glyph: iconStack, run: func() { a.openCollection(coll) }},
	}
	if !coll.Journal { // the journal has no inline rename field on the cross or collection head
		out = append(out, menuItem{title: "common_rename", glyph: iconEdit, run: func() { a.startRename(coll, collDisplayName(coll)) }})
	}
	out = append(out,
		menuItem{title: newPageLabel(coll), glyph: iconPlus, run: func() { a.newPage(coll, nil) }},
		menuItem{title: "settings2", glyph: iconSettings, run: func() { a.openCollSettings(coll, 0) }},
		menuItem{title: map[bool]string{true: locales.CommandsChangeBanner(), false: locales.CommandsAddBanner()}[coll.Banner != ""], glyph: iconCover, run: func() { a.pickBanner(coll) }},
		menuItem{title: map[bool]string{true: "unpin", false: "pin"}[coll.Pinned], group: "~", glyph: iconPin, run: func() { a.pinCollection(coll, !coll.Pinned) }},
		menuItem{title: "moveUp", glyph: iconMoveUp, run: func() { a.moveCollection(coll, -1) }},
		menuItem{title: "moveDown", glyph: iconMoveDown, run: func() { a.moveCollection(coll, 1) }},
	)
	if coll.Banner != "" {
		out = append(out, menuItem{title: locales.CommandsRemoveBanner(), glyph: iconTrash, danger: true, run: func() { a.removeBanner(coll) }})
	}
	if !coll.Journal { // the journal is not thrown away
		// asked first, wherever the menu is: a menu of its own of one line, Are you sure?, which trashes it (#709)
		out = append(out, menuItem{title: "moveToTrash", group: "~", glyph: iconTrash, danger: true, items: func() []menuItem {
			return []menuItem{{title: locales.TrashAreYouSure(), glyph: iconTrash, danger: true, run: func() { a.trashCollection(coll) }}}
		}})
	}
	return out
}

// trashMenu is what a page in the trash offers.
func (a *app) trashMenu(item *TrashItem) []menuItem {
	return []menuItem{
		{title: "common_restore", glyph: iconRestore, run: func() { a.restore(item) }},
		{title: "deleteForGood3", group: "~", glyph: iconTrash, danger: true, run: func() {
			a.deleteForever(item)
		}},
	}
}

var iconPin = solidIcon(`<path d="M9 2.5h6a1.5 1.5 0 0 1 0 3h-.4v4.4l2.7 2.4a1.7 1.7 0 0 1 .6 1.3v.4a1 1 0 0 1-1 1H7.1a1 1 0 0 1-1-1v-.4a1.7 1.7 0 0 1 .6-1.3l2.7-2.4V5.5H9a1.5 1.5 0 0 1 0-3Z"/><rect x="11" y="14" width="2" height="7.5" rx="1"/>`)

// pinCollection pins a collection to the top of the cross's collections, or lets it go.
func (a *app) pinCollection(c *Collection, pin bool) {
	if err := a.lib.PinCollection(c, pin); err != nil {
		a.fail(err)
	}
}

// moveCollection moves a collection up or down among the cross's collections.
func (a *app) moveCollection(c *Collection, delta int) {
	if err := a.lib.MoveCollection(c, delta); err != nil {
		a.fail(err)
	}
}
