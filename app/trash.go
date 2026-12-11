package main

import (
	"time"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The trash: what was thrown away, the last first, each to put back where
// it was or to delete for good. It is the last category of the cross; a
// page or collection just thrown away is also offered back by a toast.

// loadTrash reads what is in the trash.
func (a *app) loadTrash() {
	a.trashItems = a.lib.Trash()
	if a.trashItems == nil { // read, and empty: not read again at each frame (crossTrash)
		a.trashItems = []*TrashItem{}
	}
	// what each collection took with it, read once here and not in every frame
	a.trashPages = map[string][]*Page{}
	for _, it := range a.trashItems {
		if ps := a.lib.TrashedPages(it); len(ps) > 0 {
			a.trashPages[it.Dir] = ps
		}
	}
}

// purgeTrash deletes what has been in the trash for trashDays: at the start, after a sync, when the trash is opened.
func (a *app) purgeTrash() {
	if a.lib.PurgeTrash(a.clock()) > 0 && a.trashItems != nil {
		a.loadTrash()
	}
}

// trashDaysLeft is the whole days an item has left in the trash.
func trashDaysLeft(item *TrashItem, now time.Time) int {
	left := item.Trashed.Add(TrashDays * 24 * time.Hour).Sub(now)
	return max(0, int((left+24*time.Hour-1)/(24*time.Hour)))
}

// openTrash shows the trash in the active pane: the cross, at its category (crosslists.go).
func (a *app) openTrash() { a.openTrashIn(a.pane()) }

func (a *app) openTrashIn(pn *paneState) { a.crossShow(pn, "trash") }

// restore puts item back, and opens it unless it was put back from the cross.
func (a *app) restore(item *TrashItem) {
	coll, p, err := a.lib.Restore(item)
	if err != nil {
		a.fail(err)
		return
	}
	a.loadTrash()
	a.loadVault()
	if a.atHome(a.pane()) { // from the cross: it stays there
		a.say(toastOK, locales.TrashRestored(item.Title))
		return
	}
	switch {
	case p != nil:
		a.open(p)
	case coll != nil:
		a.openCollection(coll)
	default: // files of the library's top: nothing to open
		a.say(toastOK, locales.TrashRestored(item.Title))
	}
}

// restoreOutOf puts page p of collection item back without the collection, and says so.
func (a *app) restoreOutOf(item *TrashItem, p *Page) {
	if _, _, err := a.lib.RestoreOutOf(item, p); err != nil {
		a.fail(err)
		return
	}
	a.loadTrash()
	a.say(toastOK, locales.TrashRestored(p.Title))
}

// deleteForever asks, then deletes item from the trash for good: a page and its sub-pages, or a collection, with no
// way back.
func (a *app) deleteForever(item *TrashItem) {
	a.ask(locales.TrashDeleteForGood2(), locales.TrashDeleteForGoodConfirm(item.Title), locales.TrashDeleteForGood3(), func() {
		if err := a.lib.DeleteForever(item); err != nil {
			a.fail(err)
		}
		a.loadTrash()
	})
}

// trashPage moves p to the library's trash; when it, or a page under it, is
// open, the page above it opens, or the collection. A day of the journal is not moved, and the writer is told.
func (a *app) trashPage(p *Page) {
	if a.journalDay(p) { // a day of the journal stays (#631)
		a.say(toastWarn, locales.JournalDayCannotBeTrashed())
		return
	}
	a.sound(cross.CueDelete)
	wasHome := a.atHome(a.pane()) // capture before dropFromView clears pn.page
	open := pageUnder(a.pane().page, p)
	if open {
		a.flush()
	}
	item, err := a.lib.TrashPage(p)
	if err != nil {
		a.fail(err)
		return
	}
	a.trashed = item
	a.dropFromView(func(q *Page) bool { return pageUnder(q, p) }, func(*Collection) bool { return false })
	if open {
		a.pane().page, a.pane().doc = nil, nil
		if wasHome {
			return
		}
		if p.Parent != nil {
			a.open(p.Parent)
		} else {
			a.openCollection(p.Coll)
		}
	}
}

// pageUnder says whether q is p, or a page below it.
func pageUnder(q, p *Page) bool {
	for ; q != nil; q = q.Parent {
		if q == p {
			return true
		}
	}
	return false
}

// trashCollection moves c to the library's trash, and shows another one's first page.
func (a *app) trashCollection(c *Collection) {
	if c.Journal {
		a.say(toastWarn, locales.TheJournalCannotBeMovedTo())
		return
	}
	a.sound(cross.CueDelete)
	wasHome := a.atHome(a.pane())
	if a.pane().page != nil && a.pane().page.Coll == c {
		a.flush()
		a.pane().page, a.pane().doc = nil, nil
	}
	item, err := a.lib.TrashCollection(c)
	if err != nil {
		a.fail(err)
		return
	}
	a.trashed = item
	a.dropFromView(func(*Page) bool { return false }, func(x *Collection) bool { return x == c })
	if a.pane().coll == c {
		a.pane().coll = nil
	}
	if wasHome { // trashed from the cross: stay on the cross
		return
	}
	if a.pane().page == nil && a.pane().coll == nil {
		for _, o := range a.lib.Collections {
			a.openCollection(o)
			break
		}
	}
}
