package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// What had a screen of its own before is in the cross, as on the PS3 (#698): the trash, the tasks and the files are
// columns of rows, and what is done to a row is among its options, on the panel at the right.

// crossTrash is the trash's column: what was thrown away, the last first, the days it has left under it. Its options
// put it back or delete it for good; a collection's put back one of its pages alone. It is read as the category is
// chosen (openTrashIn, crossView), and once here when it was never read.
func (a *app) crossTrash() []crossItem {
	if a.trashItems == nil {
		a.purgeTrash()
		a.loadTrash()
	}
	if len(a.trashItems) == 0 {
		return []crossItem{{key: "trash-empty", label: locales.TheTrashIsEmpty(), sub: locales.ThePagesYouThrowAwayWait(), glyph: iconTrash}}
	}
	now := a.clock()
	out := make([]crossItem, 0, len(a.trashItems))
	for _, item := range a.trashItems {
		out = append(out, crossItem{key: "trash:" + item.Dir, label: item.Title, sub: trashNote(item, now), glyph: trashGlyph(item),
			menu: func() []menuItem { return a.trashOptions(item) }})
	}
	return out
}

// trashGlyph is the picture of what item is: a page, a collection, a page's files or a file.
func trashGlyph(item *TrashItem) *ui.SVG {
	switch item.Kind {
	case "collection":
		return iconStack
	case "files":
		return iconAttach
	case "vault":
		return iconFile
	}
	return iconPage
}

// trashNote is what is said under item: where it was thrown away from, when, and the days it has left.
func trashNote(item *TrashItem, now time.Time) string {
	from := "collection"
	switch {
	case item.Kind == "page":
		from = item.Where
		if from == "" {
			from = "page"
		}
	case item.Kind == "vault": // a file of the vault: Files, and its group
		from = locales.FilesTitle()
		if item.Where != "" {
			from += " › " + item.Where
		}
	case item.Kind == "files" && item.Where != "": // a page's files: the page they were taken from
		from = item.Where
	}
	note := locales.TrashThrownAway(from, ago(item.Trashed, now))
	if !item.Trashed.IsZero() {
		note += "  ·  " + locales.TrashDeletedIn(trashDaysLeft(item, now))
	}
	return note
}

// trashOptions are item's options: put back, a collection's pages each alone (#481), and delete for good.
func (a *app) trashOptions(item *TrashItem) []menuItem {
	out := a.trashMenu(item)
	for _, p := range a.trashPages[item.Dir] {
		out = append(out[:len(out)-1], menuItem{title: locales.TrashRestoreAlone(p.Title), glyph: iconRestore, run: func() { a.restoreOutOf(item, p) }},
			out[len(out)-1])
	}
	return out
}
