package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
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

// iconTaskOpen is an open task's box, empty.
var iconTaskOpen = icon(`<rect x="4.6" y="4.6" width="14.8" height="14.8" rx="3.4"/>`)

// crossTasks is the tasks' column: folders of the open ones by their day, all the open ones, the done ones, and the
// open ones by collection and by kind, each folder of a task's rows. A task's row ticks it off with Return, or on
// again; its options go to it in its page or complete all of its page's. The tasks are read as allTasks keeps them,
// sorted again as the category is chosen (openTasksIn).
func (a *app) crossTasks() []crossItem {
	all := a.allTasks(a.links.stale) // a tick shows at once
	if len(all) == 0 {
		return []crossItem{{key: "no-tasks", label: locales.TasksEmptyTitle(), sub: locales.TasksEmptyHelp(), glyph: iconTaskOpen}}
	}
	now := a.clock()
	var open, done []taskItem
	for _, k := range all {
		if k.done {
			done = append(done, k)
		} else {
			open = append(open, k)
		}
	}
	due := func(group int) []taskItem {
		var out []taskItem
		for _, k := range open {
			if dueMatches(k, group, now) {
				out = append(out, k)
			}
		}
		return out
	}
	folder := func(key, label string, glyph *ui.SVG, list []taskItem, none string) crossItem {
		return crossItem{key: "tasks:" + key, label: label, sub: locales.CrossTaskCount(len(list)), glyph: glyph,
			kids: func() []crossItem { return a.crossTaskRows(list, none) }}
	}
	// what is past its day is no folder of its own: its row has a red mark, wherever it is (crossTaskRows)
	out := []crossItem{
		folder("today", locales.TasksDueToday(), iconCalendar, due(1), locales.TasksNoneOpen()),
		folder("week", locales.TasksDueWeek(), iconCalendar, due(2), locales.TasksNoneOpen()),
		withCoin(folder("open", locales.TasksOpen(), iconTaskOpen, open, locales.TasksNoneOpen()), 1),
		withCoin(folder("done", locales.TasksDone(), iconTask, done, locales.TasksNoneDoneHelp()), 2),
	}
	// the open ones by collection and by kind, each that has some
	byColl := map[*Collection][]taskItem{}
	byKind := map[string][]taskItem{}
	for _, k := range open {
		byColl[k.page.Coll] = append(byColl[k.page.Coll], k)
		byKind[taskKindKey(k)] = append(byKind[taskKindKey(k)], k)
	}
	out = append(out, crossItem{key: "tasks:by-coll", label: locales.CrossByCollection(), glyph: iconStack, kids: func() []crossItem {
		var kids []crossItem
		for _, co := range a.lib.Collections {
			if list := byColl[co]; len(list) > 0 {
				kids = append(kids, folder("coll:"+co.Dir, collDisplayName(co), collGlyph(co), list, ""))
			}
		}
		if len(kids) == 0 {
			return a.crossTaskRows(nil, locales.TasksNoneOpen())
		}
		return kids
	}})
	out = append(out, crossItem{key: "tasks:by-kind", label: locales.CrossByKind(), glyph: iconFilter, kids: func() []crossItem {
		var kids []crossItem
		if list := byKind["plain"]; len(list) > 0 {
			kids = append(kids, folder("kind:plain", locales.TasksPlainTask(), iconTaskOpen, list, ""))
		}
		for _, tk := range taskKinds {
			if list := byKind[tk.id]; len(list) > 0 {
				f := folder("kind:"+tk.id, msg(tk.name), tk.icon, list, "")
				col := ui.Hex(tk.color)
				f.tint = &col
				kids = append(kids, f)
			}
		}
		if len(kids) == 0 {
			return a.crossTaskRows(nil, locales.TasksNoneOpen())
		}
		return kids
	}})
	return out
}

// crossTaskRows are the rows of the tasks list, a task's page, day and how it comes again under it; none is the one
// row there is with none.
func (a *app) crossTaskRows(list []taskItem, none string) []crossItem {
	if len(list) == 0 {
		return []crossItem{{key: "tasks-none", label: none, glyph: iconTaskOpen}}
	}
	today := startOfDay(a.clock())
	out := make([]crossItem, 0, len(list))
	for _, k := range list {
		sub := k.page.Title
		if !k.due.IsZero() {
			sub += "  ·  " + shortDate(k.due)
		}
		if k.every != "" {
			sub += "  ·  ↻ " + k.every
		}
		it := crossItem{key: "task:" + taskKey(k), label: k.text, sub: sub, glyph: iconTaskOpen, coin: 1,
			act: func() { a.crossTick(k) }, menu: func() []menuItem { return a.taskOptions(k) }}
		switch {
		case k.done:
			it.glyph, it.coin = iconTask, 2
		case k.kind != "": // a task of a kind keeps its kind's picture, until it is ticked
			it.coin = 0
			for _, tk := range taskKinds {
				if tk.id == k.kind {
					col := ui.Hex(tk.color)
					it.glyph, it.tint = tk.icon, &col
				}
			}
		}
		it.late = !k.done && (!k.due.IsZero() && k.due.Before(today) || a.pastDay(k.page, today))
		out = append(out, it)
	}
	return out
}

// pastDay reports whether p is a day of the journal before today: a task on it, not done, is past its day.
func (a *app) pastDay(p *Page, today time.Time) bool {
	j := a.journalColl()
	if j == nil || p == nil || p.Coll != j {
		return false
	}
	d := dayOf(p)
	return !d.IsZero() && d.Before(today)
}

// crossTick ticks task k off, or on again, from the cross, with its sound; a past day's is not.
func (a *app) crossTick(k taskItem) {
	if a.pageLocked(k.page) {
		a.sound(cross.CueLimit)
		a.sayLocked()
		return
	}
	if k.done {
		a.sound(cross.CueOff)
	} else {
		a.sound(cross.CueOn)
	}
	a.tickFlush(true) // one ticked before, still turning: done at once
	if !crossShaders || fx.still {
		a.toggleTaskSoon(k)
		return
	}
	// its mark turns as a coin first, then it is ticked (coinFlip, tickFlush)
	a.coin = coinFlip{key: "task:" + taskKey(k), at: a.frameNow, k: k, done: !k.done}
}

// taskOptions are task k's options: tick it off or on again, go to it in its page, and complete every open task of
// its page, after asking, when it has more than one (#505).
func (a *app) taskOptions(k taskItem) []menuItem {
	tick := locales.CrossTickOff()
	if k.done {
		tick = locales.CrossTickOn()
	}
	out := []menuItem{
		{title: tick, glyph: iconCheck, run: func() { a.crossTick(k) }},
		{title: locales.CrossGoToTask(), glyph: iconPage, run: func() { a.openTask(k) }},
	}
	var open []taskItem
	for _, x := range a.allTasks(false) {
		if x.page == k.page && !x.done {
			open = append(open, x)
		}
	}
	if p := k.page; len(open) > 1 && !a.pageLocked(p) {
		out = append(out, menuItem{title: locales.TasksCloseAllLabel(p.Title), glyph: iconTask, run: func() {
			a.ask(locales.TasksCloseAllTitle(), locales.TasksCloseAllBody(len(open), p.Title), locales.TasksCloseAll(), func() { a.closeTasks(p, open) })
		}})
	}
	return out
}

// crossFiles is the files' column: putting files in and making a folder, then all the files, the keys and secrets,
// each folder, those in none and the files by type, each a folder of a file's rows, how many and how big under it. A
// file's row shows its card with Return; its options show it, save it, edit it, move it or throw it away. A folder's
// options edit it or delete it. The vault is read as the category is chosen.
func (a *app) crossFiles() []crossItem {
	if !a.vault.loaded {
		a.loadVault()
	}
	all := slices.Clone(a.vault.entries)
	slices.SortFunc(all, func(x, y VaultEntry) int {
		if c := strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	pick := func(keep func(VaultEntry) bool) []VaultEntry {
		var out []VaultEntry
		for _, v := range all {
			if keep(v) {
				out = append(out, v)
			}
		}
		return out
	}
	folder := func(key, label string, glyph *ui.SVG, list []VaultEntry, group string, grouped bool) crossItem {
		var size int64
		for _, v := range list {
			size += v.Size
		}
		return crossItem{key: "files:" + key, label: label, sub: locales.FilesCountSummary(len(list), bytesText(size)), glyph: glyph,
			kids: func() []crossItem { return a.crossFileRows(list, group, grouped) }}
	}
	out := []crossItem{
		{key: "files:upload", label: locales.FilesUploadFiles(), sub: locales.FilesDropEncrypted(), glyph: iconUpload, act: func() { a.pickVaultFiles("") }},
		{key: "files:new-group", label: locales.FilesNewGroup(), glyph: iconPlus, act: func() { a.editVaultGroup(VaultGroup{}) }},
	}
	out = append(out, a.filesSyncRow())
	if len(all) == 0 {
		out = append(out, crossItem{key: "files:empty", label: locales.FilesEmpty(), sub: locales.FilesEmptyHint(), glyph: iconVaultLok})
	} else {
		out = append(out, folder("all", locales.FilesAllFiles(), iconVaultLok, all, "", true))
	}
	if keys := pick(vaultIsKeyEntry); len(keys) > 0 {
		out = append(out, folder("keys", locales.FilesKeysAndSecrets(), iconKeyFile, keys, "", true))
	}
	for _, g := range a.vault.groups {
		f := folder("group:"+g.Name, g.Name, iconFolder, pick(func(v VaultEntry) bool { return v.Group == g.Name }), g.Name, false)
		if g.Note != "" {
			f.sub = g.Note + "  ·  " + f.sub
		}
		f.menu = func() []menuItem { return a.vaultGroupMenu(g.Name) }
		out = append(out, f)
	}
	if none := pick(func(v VaultEntry) bool { return v.Group == "" }); len(none) > 0 && len(a.vault.groups) > 0 {
		out = append(out, folder("none", locales.FilesNoGroup(), iconFolder, none, "", false))
	}
	// by type, each that has some
	for k := kindOther; k <= kindArchive; k++ {
		if list := pick(func(v VaultEntry) bool { return vaultKindOf(v.Name) == k }); len(list) > 0 {
			glyph, col := k.look(a.ryugoOwn)
			f := folder(fmt.Sprintf("kind:%d", k), k.name(), glyph, list, "", true)
			f.tint = &col
			out = append(out, f)
		}
	}
	return out
}

// crossFileRows are the rows of the files of list, a file's type and size under it, its folder too when grouped (the
// list is of more than one); in a folder, group, the first row puts files in it.
func (a *app) crossFileRows(list []VaultEntry, group string, grouped bool) []crossItem {
	var out []crossItem
	if group != "" {
		out = append(out, crossItem{key: "files:upload:" + group, label: locales.FilesUploadFiles(), sub: group, glyph: iconUpload,
			act: func() { a.pickVaultFiles(group) }})
	}
	if len(list) == 0 {
		return append(out, crossItem{key: "files:none-here", label: locales.FilesEmptyGroup(), glyph: iconFolder})
	}
	for _, v := range list {
		kind := vaultKindOf(v.Name)
		glyph, col := kind.look(a.ryugoOwn)
		if kind == kindImage { // a picture: its own color, once it is found (vaulthue.go)
			if own, ok := a.pictureTint(v); ok {
				col = own
			}
		}
		sub := vaultType(v.Name) + "  ·  " + bytesText(v.Size)
		if grouped && v.Group != "" {
			sub += "  ·  " + v.Group
		}
		out = append(out, crossItem{key: "file:" + v.ID, label: v.Name, sub: sub, glyph: glyph, tint: &col,
			act: func() { a.openVaultCard(v) }, menu: func() []menuItem { return a.vaultMenu(v) }})
	}
	return out
}

// filesGroupHere is the folder of the files the cross is in, where what is dropped on the window goes: "" for none.
func filesGroupHere(pn *paneState) string {
	if pn.screen != screenHome || pn.crossCat != "files" {
		return ""
	}
	for i := len(pn.crossFolders) - 1; i >= 0; i-- {
		if g, ok := strings.CutPrefix(pn.crossFolders[i], "files:group:"); ok {
			return g
		}
	}
	return ""
}

// filesSyncRow says whether the files are encrypted and synced to Cloudflare: Return syncs now, or opens the sync's
// settings when it is off or cannot reach the server.
func (a *app) filesSyncRow() crossItem {
	it := crossItem{key: "files:sync", label: locales.FilesSyncCloud(), sub: locales.FilesSyncCloudTip(), glyph: iconShield, act: a.syncNow}
	toSettings := a.openAccount // the account's screen
	switch {
	case a.settings.SyncMode == "":
		it.label, it.sub, it.act = locales.FilesSyncLocal(), locales.FilesSyncLocalTip(), toSettings
	case a.sy.busy:
		it.label, it.act = locales.FilesSyncSyncing(), func() {}
	case a.sy.err != "" || a.sy.offline:
		it.label, it.act = locales.FilesSyncOffline(), toSettings
	}
	return it
}

// withCoin is row it with the task's coin for its picture: 1 open, 2 done.
func withCoin(it crossItem, coin int) crossItem {
	it.coin = coin
	return it
}
