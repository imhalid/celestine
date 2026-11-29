package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Files: the vault of small files kept with the library, not in a page (an SSH key, a keystore, a script, #674). Its
// button is at the foot of the sidebar, over the tasks and the trash. Its screen is the groups on the left - every
// file, each group, the files of none, and a new one - and a table of the files on the right: name, description,
// tags, type, size, when it was written, sorted by a column's header, chosen by their boxes for what the selection
// bar does to them (move to a group, download, move to the trash). A click on a file opens its info card
// (vaultcard.go), with a preview where one can be made. Files come from the Upload button or are dropped on the
// screen, on the desktop and on the web alike (MyGo gives the web's dropped files paths of its own); dropped on a
// group, they go into it, and the table's files dragged onto a group move into it. The library keeps them
// (internal/library/vault.go), and the sync carries them sealed, as it carries every file of the library.

var (
	iconFolder   = icon(`<path d="M3.5 7.5a2 2 0 0 1 2-2h4l2 2.5h7a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2Z"/>`)
	iconFile     = icon(`<path d="M7 3.5h6.5L18 8v11.5a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1v-15a1 1 0 0 1 1-1Z"/><path d="M13.5 3.5V8H18"/>`)
	iconDownload = icon(`<path d="M12 4.5v10M7.5 10.5 12 15l4.5-4.5"/><path d="M5 19.5h14"/>`)
	iconUpload   = icon(`<path d="M12 15V5M7.5 9.5 12 5l4.5 4.5"/><path d="M5 19.5h14"/>`)
)

// vaultNone is the scope of the files of no group; "" is every file's, and a group's name its own.
const vaultNone = "\x00none"

// vaultGroupsW is the width of the column of groups.
const vaultGroupsW = 210

// vaultState is what the Files screen keeps: the vault as last read, and the info card and the dialogs. What a
// pane shows of it is the pane's own (vaultView).
type vaultState struct {
	entries []VaultEntry
	groups  []VaultGroup
	loaded  bool
	card    vaultCard
	ed      vaultEdit
	ged     vaultGroupEdit
	move    vaultMove
}

// vaultView is what a pane showing the Files screen shows of it: the filter typed, the group shown, and its table's
// sort, columns, files chosen and scroll. Each pane has its own, so that two panes side by side show two groups, and
// a table is never bound to two panes' controls.
type vaultView struct {
	query string
	scope string // the group shown: "" every file, vaultNone those of no group, else a group's name
	table ryugo.TableState
}

// vaultViews are the views of the panes, whether they show the Files screen or not.
func (a *app) vaultViews() []*vaultView {
	out := make([]*vaultView, 0, len(a.ps.states))
	for _, pn := range a.ps.states {
		out = append(out, &pn.files)
	}
	return out
}

// unchooseVault lets go of the files ids in every pane's table.
func (a *app) unchooseVault(ids []string) {
	for _, fv := range a.vaultViews() {
		for _, id := range ids {
			delete(fv.table.Selected, id)
		}
	}
}

// vaultEdit is the dialog that edits a file of the vault: its name, group, description and tags.
type vaultEdit struct {
	open bool
	v    VaultEntry
	err  string
}

// vaultGroupEdit is the dialog that makes a group (was "") or edits the group was: its name and description.
type vaultGroupEdit struct {
	open bool
	was  string
	g    VaultGroup
	err  string
	from *vaultView // the pane's view it was opened from, which shows a group made new
}

// vaultMove is the dialog that moves the files ids into a group.
type vaultMove struct {
	open bool
	ids  []string
}

// vaultDrag is files of the vault dragged within the window, which a group takes.
type vaultDrag struct{ ids []string }

// loadVault reads the vault again: when its screen opens, after a change made here, and after the library was read
// again (a sync brought something, the folder changed). A group shown that is gone shows every file again; files
// chosen that are gone are let go, and the card of one closes.
func (a *app) loadVault() {
	v := &a.vault
	v.entries, v.groups, v.loaded = a.lib.Vault(), a.lib.VaultGroups(), true
	has := func(id string) bool {
		return slices.ContainsFunc(v.entries, func(e VaultEntry) bool { return e.ID == id })
	}
	for _, fv := range a.vaultViews() {
		if s := fv.scope; s != "" && s != vaultNone && !slices.ContainsFunc(v.groups, func(g VaultGroup) bool { return g.Name == s }) {
			fv.scope = ""
		}
		for k := range fv.table.Selected {
			if id, _ := k.(string); !has(id) {
				delete(fv.table.Selected, k)
			}
		}
	}
	if v.card.open && !has(v.card.id) {
		v.card = vaultCard{}
	}
}

// vaultEntry is the entry id, and whether the vault has it.
func (a *app) vaultEntry(id string) (VaultEntry, bool) {
	i := slices.IndexFunc(a.vault.entries, func(v VaultEntry) bool { return v.ID == id })
	if i < 0 {
		return VaultEntry{}, false
	}
	return a.vault.entries[i], true
}

// openFiles shows the vault instead of a page in the active pane.
func (a *app) openFiles() { a.openFilesIn(a.pane()) }

func (a *app) openFilesIn(pn *paneState) {
	if pn == a.pane() {
		a.flush()
	}
	pn.filesOpen, pn.trashOpen, pn.coll, pn.tag, pn.tasksOpen, pn.searchOpen, pn.settingsOpen = true, false, nil, "", false, false, false
	pn.statsScreen, pn.profileScreen = false, false
	a.loadVault()
	a.visitIn(pn)
}

// filesRow is the vault's button at the foot of the sidebar, on a line of its own over the tasks' and the trash's.
func (a *app) filesRow(c *ui.Context) {
	if !a.vault.loaded {
		a.loadVault()
	}
	r := ui.Row(c.Key("files-row")).Grow(1).Basis(0).MinWidth(0).Height(rowH).Padding(0, 8).Gap(7).Radius(rad(8)).AlignItems(ui.Center).
		Label(locales.FilesTitle()).Role(ui.RoleButton).Cursor(ui.CursorPointer).Transition(rowMove)
	open := a.pane().filesOpen
	st := navRowState(open, r.Hovered(), r.Pressed())
	textC, iconC := a.sideRowLook(r, st)
	r.Children(func() {
		a.selIndicator(c, "nav-files", open)
		ui.Icon(c, iconFolder).Width(15).Height(15).TextColor(iconC)
		tx := ui.Text(c, locales.FilesTitle()).FontSize(14).TextColor(textC).MaxLines(1).Grow(1).MinWidth(0)
		if open {
			tx.FontWeight(560)
		}
	})
	a.kbMark(r, "nav:files", false, a.openFiles)
	if r.Clicked() {
		a.openFiles()
	}
}

// vaultScopeGroup is the group new files go into on the screen of fv: the group shown, or none.
func vaultScopeGroup(fv *vaultView) string {
	if s := fv.scope; s != vaultNone {
		return s
	}
	return ""
}

// vaultShown are the files the table of fv shows: those of the group shown that match the filter.
func (a *app) vaultShown(fv *vaultView) []VaultEntry {
	q := strings.ToLower(strings.TrimSpace(fv.query))
	var out []VaultEntry
	for _, v := range a.vault.entries {
		switch s := fv.scope; {
		case s == vaultNone && v.Group != "", s != "" && s != vaultNone && v.Group != s:
			continue
		}
		if q == "" || vaultMatches(v, q) {
			out = append(out, v)
		}
	}
	return out
}

// vaultMatches says whether the entry v has q, lowercase, in its name, group, description or one of its tags.
func vaultMatches(v VaultEntry, q string) bool {
	q = strings.TrimPrefix(q, "#")
	for _, s := range append([]string{v.Name, v.Group, v.Note}, v.Tags...) {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

// filesView is the vault's screen: the groups, and the files of the one shown with the filter and the Upload button
// over them. Files dropped on the files' side go into the group shown.
func (a *app) filesView(c *ui.Context, pn *paneState) {
	t := c.Theme()
	fv := &pn.files
	ui.Row(c.Key("files-screen")).Fill().Gap(14).AlignItems(ui.Start).Children(func() {
		a.vaultGroupsList(c, fv)
		main := ui.Column(c.Key("files-main")).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Gap(10).Radius(rad(10))
		if files := main.DroppedFiles(); len(files) > 0 {
			a.dropToVault(files, vaultScopeGroup(fv))
		}
		over := main.FileDragOver()
		if over {
			main.Background(t.Accent.Alpha(0.06)).Border(1, t.Accent.Alpha(0.4))
		}
		w := main.LayoutBounds().W
		a.vaultFitColumns(fv, w)
		main.Children(func() {
			a.vaultToolbar(c, fv, over, w)
			if s := fv.scope; s != "" && s != vaultNone {
				a.vaultGroupHead(c, s)
			}
			if len(a.vault.entries) == 0 {
				a.emptyState(c, iconFolder, locales.FilesEmpty(), locales.FilesEmptyHint(), locales.FilesUploadFiles(), func() { a.pickVaultFiles(vaultScopeGroup(fv)) })
				return
			}
			a.vaultTable(c, fv)
		})
	})
}

// vaultToolbar is the line over the table, w wide (0 before it is laid out): the filter, and the Upload button;
// while files are dragged over the screen, what dropping them does. While files are chosen, the line is theirs: how
// many, Clear, and their actions, which are their icons alone (named by a tooltip) on a narrow line.
func (a *app) vaultToolbar(c *ui.Context, fv *vaultView, over bool, w float32) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	compact := w > 0 && w < 640
	// a line of one height, whatever it holds, so that nothing under it moves as files are chosen
	ui.Row(c.Key("vault-bar")).Height(32).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
		act := func(key, label string, glyph *ui.SVG, color ui.Color) bool {
			b := ryugo.Button(c.Key(key), label, ryugo.ButtonOptions{Icon: glyph, IconOnly: compact && glyph != nil, Size: ryugo.Sm, Color: color})
			if compact && glyph != nil {
				ryugo.Tooltip(c, b, label)
			}
			return b.Clicked()
		}
		if ids := vaultChosen(a.vault.entries, fv); len(ids) > 0 {
			ui.Text(c, fmt.Sprintf(locales.ViewsSelectedFormat(), len(ids))).FontSize(12.5).FontWeight(600).TextColor(t.Text).FontFeatures("tnum").NoWrap().Shrink(0)
			if ryugo.Button(c.Key("sel-clear"), locales.ViewsClear(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				fv.table.Selected = nil
			}
			ui.Spacer(c)
			if act("sel-move", locales.FilesMoveTo(), iconFolder, cl.C3) {
				a.vault.move = vaultMove{open: true, ids: ids}
			}
			if act("sel-dl", locales.FilesDownloadShort(), iconDownload, cl.Accent) {
				a.downloadVaultFiles(ids)
			}
			if act("sel-trash", msg("moveToTrash"), iconTrash, cl.Up) {
				a.trashVaultEntries(ids)
			}
			return
		}
		ui.Box(c.Key("vault-filter")).Width(280).MinWidth(120).Shrink(1).Radius(rad(9)).Border(1, t.Border).Children(func() {
			a.fieldMenu(ryugo.Input(c.Key("files-filter"), &fv.query, ryugo.InputOptions{Label: locales.FilesFilter(), Placeholder: locales.FilesFilter(), PrefixIcon: iconSearch, Clearable: true, Size: ryugo.Sm}), &fv.query, fieldOpts{oneLine: true})
		})
		ui.Spacer(c)
		if over && !compact {
			ui.Text(c, locales.FilesDropHere()).FontSize(12.5).FontWeight(600).TextColor(cl.Accent).MaxLines(1)
		}
		if ryugo.Button(c.Key("files-upload"), locales.FilesUpload(), ryugo.ButtonOptions{Icon: iconUpload, Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Shrink(0).Clicked() {
			a.pickVaultFiles(vaultScopeGroup(fv))
		}
	})
}

// vaultChosen are the files chosen in the table of fv, in the order of entries, the vault's.
func vaultChosen(entries []VaultEntry, fv *vaultView) []string {
	sel := fv.table.Selected
	if len(sel) == 0 {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if sel[e.ID] {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// vaultGroupHead is the group shown, over its files: its name, its description (or a button that adds one), and
// the button that edits it.
func (a *app) vaultGroupHead(c *ui.Context, name string) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	g := VaultGroup{Name: name}
	if i := slices.IndexFunc(a.vault.groups, func(x VaultGroup) bool { return x.Name == name }); i >= 0 {
		g = a.vault.groups[i]
	}
	ui.Row(c.Key("vault-group-head")).AlignItems(ui.Start).Gap(10).Padding(2, 2, 0, 2).Children(func() {
		ui.Box(c).Width(34).Height(34).Radius(rad(9)).Background(cl.C3.Alpha(0.16)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, iconFolder).Width(18).Height(18).TextColor(cl.C3)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, g.Name).FontSize(17).FontWeight(700).MaxLines(1)
			if g.Note != "" {
				ui.Text(c, g.Note).FontSize(13).TextColor(t.TextMuted).Wrap()
			} else {
				add := ui.Text(c.Key("vault-add-note"), locales.FilesAddGroupNote()).FontSize(13).TextColor(cl.Accent).Cursor(ui.CursorPointer).Role(ui.RoleButton)
				if add.Clicked() {
					a.editVaultGroup(g)
				}
			}
		})
		if ryugo.Button(c.Key("vault-edit-group"), locales.FilesEditGroup(), ryugo.ButtonOptions{Icon: iconEdit, Size: ryugo.Sm, Color: cl.Accent}).Clicked() {
			a.editVaultGroup(g)
		}
	})
}

// vaultGroupsList is the column of groups: every file, each group, the files of none, and the button that makes a
// group.
func (a *app) vaultGroupsList(c *ui.Context, fv *vaultView) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	count := func(group string) int {
		n := 0
		for _, v := range a.vault.entries {
			if group == "" || group == vaultNone && v.Group == "" || v.Group == group {
				n++
			}
		}
		return n
	}
	ui.Column(c.Key("vault-groups")).Width(vaultGroupsW).Shrink(0).Gap(2).Children(func() {
		ui.Text(c, locales.FilesGroupsTitle()).FontSize(11.5).FontWeight(650).TextColor(t.TextMuted).Padding(6, 8, 6, 8)
		a.vaultGroupItem(c, fv, "", locales.FilesAllFiles(), iconStack, cl.Accent, count(""))
		for _, g := range a.vault.groups {
			a.vaultGroupItem(c, fv, g.Name, g.Name, iconFolder, cl.C3, count(g.Name))
		}
		a.vaultGroupItem(c, fv, vaultNone, locales.FilesNoGroup(), iconFile, cl.Muted, count(vaultNone))
		ui.Box(c).Height(6)
		if ryugo.Button(c.Key("vault-new-group"), locales.FilesNewGroup(), ryugo.ButtonOptions{Icon: iconPlus, Size: ryugo.Sm, Color: cl.Accent}).Clicked() {
			a.editVaultGroup(VaultGroup{})
			a.vault.ged.from = fv
		}
	})
}

// vaultGroupItem is a line of the groups' column: scope, named label, with its glyph in color and its count. A click
// shows its files. A group, and the files of none, take files dragged from the table, and files dropped from
// outside; every file's line takes those into no group.
func (a *app) vaultGroupItem(c *ui.Context, fv *vaultView, scope, label string, glyph *ui.SVG, color ui.Color, n int) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	r := ui.Row(c.Key("vault-scope:"+scope)).Height(30).Padding(0, 8).Gap(8).Radius(rad(7)).AlignItems(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	group := scope
	if scope == vaultNone {
		group = ""
	}
	over := false
	if scope != "" { // the table's files, moved into it
		if d, ok := ui.Drop[vaultDrag](r); ok {
			a.moveVaultEntries(d.ids, group)
		}
		_, over = ui.DragOver[vaultDrag](r)
	}
	if files := r.DroppedFiles(); len(files) > 0 {
		a.dropToVault(files, group)
	}
	over = over || r.FileDragOver()
	chosen := fv.scope == scope
	switch {
	case over:
		r.Background(cl.Accent.Alpha(0.22)).Border(1, cl.Accent)
	case chosen:
		r.Background(cl.Accent.Alpha(0.13))
	case r.Hovered():
		r.Background(t.SurfaceHover)
	}
	if scope != "" && scope != vaultNone {
		a.contextOn(r, func() []menuItem { return a.vaultGroupMenu(scope) })
	}
	r.Children(func() {
		ui.Icon(c, glyph).Width(15).Height(15).TextColor(color)
		tx := ui.Text(c, label).FontSize(13.5).MaxLines(1).Grow(1).MinWidth(0)
		if chosen {
			tx.FontWeight(620).TextColor(cl.Accent)
		}
		ui.Text(c, fmt.Sprint(n)).FontSize(12).TextColor(t.TextMuted).FontFeatures("tnum")
	})
	if r.Clicked() && fv.scope != scope {
		fv.scope = scope
		fv.table.Selected = nil // what was chosen is out of sight
	}
}

// vaultGroupMenu is the right-click menu of a group.
func (a *app) vaultGroupMenu(name string) []menuItem {
	g := VaultGroup{Name: name}
	if i := slices.IndexFunc(a.vault.groups, func(x VaultGroup) bool { return x.Name == name }); i >= 0 {
		g = a.vault.groups[i]
	}
	return []menuItem{
		{title: "files_editGroup", glyph: iconEdit, run: func() { a.editVaultGroup(g) }},
		{title: "files_deleteGroup", group: "~", glyph: iconTrash, danger: true, run: func() { a.askDeleteVaultGroup(name) }},
	}
}

// vaultColumnsW are the widths the table's columns ask for at the least, by ID, and vaultDropOrder the order they
// are left out in as the table narrows: the name and the description stay.
var (
	vaultColumnsW  = map[string]float32{"lead": 44, "name": 180, "note": 150, "tags": 120, "type": 104, "size": 84, "mod": 124}
	vaultDropOrder = []string{"type", "mod", "tags", "size", "note"}
)

// vaultFitColumns leaves out of the table, for a width w (0 for one not laid out yet), the columns it has no room
// for, so that it never scrolls sideways: a table scrolled sideways moves its groups' headings off their start.
func (a *app) vaultFitColumns(fv *vaultView, w float32) {
	hidden := map[string]bool{}
	if w > 0 {
		need := float32(0)
		for _, cw := range vaultColumnsW {
			need += cw
		}
		for _, id := range vaultDropOrder {
			if need <= w {
				break
			}
			hidden[id] = true
			need -= vaultColumnsW[id]
		}
	}
	fv.table.Hidden = hidden
}

// vaultTable is the table of the files shown: grouped by group when every file is shown, sorted by a header, chosen
// by their boxes; a click opens a file's card, and a file dragged onto a group moves into it (the files chosen with
// it, when it is one of them).
func (a *app) vaultTable(c *ui.Context, fv *vaultView) {
	t := c.Theme()
	now := a.clock()
	rows := a.vaultShown(fv)
	cols := []ryugo.Column[VaultEntry]{
		{ID: "name", Title: locales.FilesColName(), MinWidth: vaultColumnsW["name"], Sortable: true, Value: func(v VaultEntry) any { return strings.ToLower(v.Name) },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Row(c).Gap(9).AlignItems(ui.Center).MinWidth(0).Children(func() {
					vaultTile(c, v.Name, 22)
					ui.Text(c, v.Name).FontSize(13.5).FontWeight(560).MaxLines(1).MinWidth(0)
				})
			}},
		{ID: "note", Title: locales.FilesColNote(), MinWidth: vaultColumnsW["note"], Value: func(v VaultEntry) any { return v.Note },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Text(c, v.Note).FontSize(13).TextColor(t.TextMuted).MaxLines(1).MinWidth(0)
			}},
		{ID: "tags", Title: locales.FilesColTags(), MinWidth: vaultColumnsW["tags"], Sortable: true, Value: func(v VaultEntry) any { return strings.ToLower(strings.Join(v.Tags, " ")) },
			Cell: func(c *ui.Context, v VaultEntry) { vaultTagPills(c, v.Tags) }},
		{ID: "type", Title: locales.FilesColType(), Width: vaultColumnsW["type"], Sortable: true, Value: func(v VaultEntry) any { return vaultType(v.Name) }},
		{ID: "size", Title: locales.FilesColSize(), Width: vaultColumnsW["size"], Sortable: true, Align: ui.End, Value: func(v VaultEntry) any { return float64(v.Size) },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Text(c, bytesText(v.Size)).FontSize(12.5).TextColor(t.TextMuted).MaxLines(1).FontFeatures("tnum")
			}},
		{ID: "mod", Title: locales.FilesColModified(), Width: vaultColumnsW["mod"], Sortable: true, Value: func(v VaultEntry) any { return v.Mod },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Text(c, ago(v.Mod, now)).FontSize(12.5).TextColor(t.TextMuted).MaxLines(1)
			}},
	}
	o := ryugo.TableOptions[VaultEntry]{
		Key: func(v VaultEntry) any { return v.ID }, Label: locales.FilesTitle(), Selectable: true, Striped: true, Labels: tableLabels(),
		HideSelectionBar: true,     // the toolbar's line has the actions of the files chosen
		Size:             ryugo.Sm, // the compact rows, whose height vaultTableH counts with
		Open:             func(v VaultEntry) { a.openVaultCard(v) },
		Row: func(row ui.Element, v VaultEntry) {
			row.Drag(a.vaultDragOf(fv, v))
			a.contextOn(row, func() []menuItem { return a.vaultMenu(v) })
			a.kbMark(row, "v:"+v.ID, true, func() { a.openVaultCard(v) })
		},
		Empty: ryugo.EmptyStateOptions{Icon: iconSearch, Title: locales.FilesNoMatch(strings.TrimSpace(fv.query))},
	}
	if fv.scope == "" { // every file: by group, the files of none last
		o.Group = func(v VaultEntry) string { return v.Group }
		o.GroupLabel = func(key string, _ []VaultEntry) string {
			if key == "" {
				return locales.FilesNoGroup()
			}
			return key
		}
	}
	o.Height = vaultTableH(fv, rows, o.Group != nil)
	ryugo.Table(c.Key("vault-table"), &fv.table, cols, rows, o).Shrink(1).MinHeight(0)
}

// vaultTableH is the height of the table of rows: its header, its groups' headings when grouped, and the rows of the
// groups open, so that it ends under its last row rather than at the window's foot; a taller one than the room
// there shrinks to it, and scrolls. With no row, it has the room of its empty state.
func vaultTableH(fv *vaultView, rows []VaultEntry, grouped bool) float32 {
	const head, row = 32, 34 // ryugo's table at its small size
	if len(rows) == 0 {
		return head + 220
	}
	h := float32(head + 2)
	if !grouped {
		return h + float32(len(rows))*row
	}
	seen := map[string]bool{}
	for _, v := range rows {
		if !seen[v.Group] {
			seen[v.Group] = true
			h += head
		}
		if !fv.table.Collapsed[v.Group] {
			h += row
		}
	}
	return h
}

// vaultTagPills are tags as small tinted pills on a line, cut where the line ends.
func vaultTagPills(c *ui.Context, tags []string) {
	cl := ryugo.From(c).Colors
	ui.Row(c.Key("tags")).Gap(4).AlignItems(ui.Center).MinWidth(0).Clip().Children(func() {
		for _, tag := range tags {
			ui.Box(c.Key("tag:"+tag)).Padding(1, 7).Radius(rad(10)).Background(cl.Accent.Alpha(0.12)).Shrink(0).Children(func() {
				ui.Text(c, tag).FontSize(11.5).FontWeight(580).TextColor(cl.Accent).NoWrap()
			})
		}
	})
}

// vaultDragOf is what dragging the file v from the table of fv moves: the files chosen, when it is one of them, else
// it alone.
func (a *app) vaultDragOf(fv *vaultView, v VaultEntry) vaultDrag {
	if ids := vaultChosen(a.vault.entries, fv); len(ids) > 1 && fv.table.Selected[v.ID] {
		return vaultDrag{ids: ids}
	}
	return vaultDrag{ids: []string{v.ID}}
}

// vaultMenu is the right-click menu of a file of the vault.
func (a *app) vaultMenu(v VaultEntry) []menuItem {
	return []menuItem{
		{title: "files_showInfo", glyph: iconFile, run: func() { a.openVaultCard(v) }},
		{title: "files_downloadShort", glyph: iconDownload, run: func() { a.downloadVaultFile(v) }},
		{title: "files_editShort", glyph: iconEdit, run: func() { a.editVaultEntry(v) }},
		{title: "files_moveTo", glyph: iconFolder, run: func() { a.vault.move = vaultMove{open: true, ids: []string{v.ID}} }},
		{title: "moveToTrash", group: "~", glyph: iconTrash, danger: true, run: func() { a.trashVaultEntries([]string{v.ID}) }},
	}
}

// pickVaultFiles asks for files in the system's dialog (the browser's picker on the web) and keeps them in the
// vault, in group.
func (a *app) pickVaultFiles(group string) {
	if runtime.GOOS == "js" {
		browserPickFiles("", true, func(files []pickedFile) {
			a.do(func() error {
				var names []string
				for _, f := range files {
					if n, ok := a.addVaultFile(f.Name, group, f.Data); ok {
						names = append(names, n)
					}
				}
				a.saidVaultAdded(names)
				return nil
			})
		})
		return
	}
	go func() {
		defer a.guard()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.FilesUploadFiles(), Multiple: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.readIntoVault(paths, group)
	}()
}

// dropToVault keeps files dropped on the Files screen in the vault, in group: read away from the window, the frame
// that took them holding its lock.
func (a *app) dropToVault(paths []string, group string) {
	go func() {
		defer a.guard()
		a.readIntoVault(paths, group)
	}()
}

// readIntoVault reads the files at paths and keeps them in the vault, in group, under the window's lock. A folder,
// or a file larger than the sync takes, is said and left out.
func (a *app) readIntoVault(paths []string, group string) {
	type read struct {
		name string
		data []byte
		err  error
	}
	got := make([]read, 0, len(paths))
	for _, p := range paths {
		data, err := readCapped(p, library.MaxFileBytes)
		got = append(got, read{filepath.Base(p), data, err})
	}
	a.do(func() error {
		var names []string
		for _, r := range got {
			if r.err != nil {
				a.say(toastErr, r.err.Error())
				continue
			}
			if n, ok := a.addVaultFile(r.name, group, r.data); ok {
				names = append(names, n)
			}
		}
		a.saidVaultAdded(names)
		return nil
	})
}

// addVaultFile keeps data in the vault as name, in group, and says what went wrong if it could not: the name it
// was kept under, and whether it was.
func (a *app) addVaultFile(name, group string, data []byte) (string, bool) {
	v, err := a.lib.AddToVault(name, group, data, a.clock())
	switch {
	case errors.Is(err, library.ErrVaultName):
		a.say(toastErr, locales.FilesBadName(name))
	case errors.Is(err, library.ErrTooLarge):
		a.say(toastErr, tooBig(name, int64(len(data)), library.MaxFileBytes).Error())
	case err != nil:
		a.fail(err)
	default:
		return v.Name, true
	}
	return "", false
}

// saidVaultAdded reads the vault again and says what was added to it, when anything was.
func (a *app) saidVaultAdded(names []string) {
	a.loadVault()
	if len(names) > 0 {
		a.say(toastOK, locales.FilesAdded(len(names), names[0]))
	}
}

// downloadVaultFile asks where to save the vault's file v and writes it there for its owner alone, as a private key
// must be for ssh to take it; on the web the browser downloads it.
func (a *app) downloadVaultFile(v VaultEntry) {
	data, err := a.lib.ReadVaultData(v.ID)
	if err != nil {
		a.fail(err)
		return
	}
	if runtime.GOOS == "js" {
		if err := browserDownload(v.Name, "application/octet-stream", data); err != nil {
			a.fail(err)
		}
		return
	}
	go func() {
		defer a.guard()
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: locales.FilesDownload(v.Name), DefaultPath: v.Name})
		if err != nil || path == "" {
			return
		}
		err = library.WriteFilePrivate(path, data)
		a.do(func() error {
			if err != nil {
				a.say(toastErr, locales.CommonDidntWork(err.Error()))
			} else {
				a.say(toastOK, locales.CommonSavedTo(path))
			}
			return nil
		})
	}()
}

// fileThere says whether there is a file, or a folder, at p.
func fileThere(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// downloadVaultFiles downloads the files ids: one as downloadVaultFile does; several into a folder asked for, each
// for its owner alone, a name the folder has already taken by "name 2"; on the web, each by the browser.
func (a *app) downloadVaultFiles(ids []string) {
	if len(ids) == 1 {
		if v, ok := a.vaultEntry(ids[0]); ok {
			a.downloadVaultFile(v)
		}
		return
	}
	type file struct {
		name string
		data []byte
	}
	var files []file
	for _, id := range ids {
		v, ok := a.vaultEntry(id)
		if !ok {
			continue
		}
		data, err := a.lib.ReadVaultData(id)
		if err != nil {
			a.fail(err)
			return
		}
		files = append(files, file{v.Name, data})
	}
	if len(files) == 0 {
		return
	}
	if runtime.GOOS == "js" {
		for _, f := range files {
			if err := browserDownload(f.name, "application/octet-stream", f.data); err != nil {
				a.fail(err)
				return
			}
		}
		return
	}
	go func() {
		defer a.guard()
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.FilesDownloadShort(), Directory: true})
		if err != nil || len(dirs) == 0 {
			return
		}
		dir := dirs[0]
		taken := map[string]bool{}
		for _, f := range files {
			name := f.name
			for i := 2; taken[strings.ToLower(name)] || fileThere(filepath.Join(dir, name)); i++ {
				ext := filepath.Ext(f.name)
				if ext == f.name {
					ext = ""
				}
				name = fmt.Sprintf("%s %d%s", strings.TrimSuffix(f.name, ext), i, ext)
			}
			taken[strings.ToLower(name)] = true
			if err = library.WriteFilePrivate(filepath.Join(dir, name), f.data); err != nil {
				break
			}
		}
		a.do(func() error {
			if err != nil {
				a.say(toastErr, locales.CommonDidntWork(err.Error()))
			} else {
				a.say(toastOK, locales.CommonSavedTo(dir))
			}
			return nil
		})
	}()
}

// moveVaultEntries moves the files ids into group ("" for none), and says so.
func (a *app) moveVaultEntries(ids []string, group string) {
	if len(ids) == 0 {
		return
	}
	first, _ := a.vaultEntry(ids[0])
	if err := a.lib.MoveVaultEntries(ids, group); err != nil {
		a.fail(err)
		return
	}
	a.unchooseVault(ids)
	a.loadVault()
	to := group
	if to == "" {
		to = locales.FilesNoGroup()
	}
	a.say(toastOK, locales.FilesMoved(len(ids), first.Name, to))
}

// vaultMoveView is the dialog that moves files into a group: a button for each group, and for none.
func (a *app) vaultMoveView(c *ui.Context) {
	m := &a.vault.move
	if !m.open {
		return
	}
	ryugo.Dialog(c.Key("vault-move"), &m.open, ryugo.DialogOptions{Title: locales.FilesMoveTo(), Width: 380}, func() {
		cl := ryugo.From(c).Colors
		ui.Column(c).Gap(6).Children(func() {
			pick := func(key, label string, glyph *ui.SVG, color ui.Color, group string) {
				if ryugo.Button(c.Key("move:"+key), label, ryugo.ButtonOptions{Icon: glyph, Color: color}).Clicked() {
					ids := m.ids
					*m = vaultMove{}
					a.moveVaultEntries(ids, group)
				}
			}
			for _, g := range a.vault.groups {
				pick(g.Name, g.Name, iconFolder, cl.C3, g.Name)
			}
			pick(vaultNone, locales.FilesNoGroup(), iconFile, cl.Muted, "")
		})
	})
}

// trashVaultEntries moves the files ids to the trash: one with a toast that offers it back, several with a toast
// that says how many went.
func (a *app) trashVaultEntries(ids []string) {
	var last *TrashItem
	n := 0
	first := ""
	for _, id := range ids {
		item, err := a.lib.TrashVaultEntry(id)
		if err != nil {
			a.fail(err)
			break
		}
		if first == "" {
			first = item.Title
		}
		last, n = item, n+1
	}
	a.unchooseVault(ids)
	a.loadVault()
	a.loadTrash()
	switch {
	case n == 1:
		a.trashed = last
	case n > 1:
		a.say(toastOK, locales.FilesTrashed(n, first))
	}
}

// editVaultEntry opens the dialog that edits the vault's file v.
func (a *app) editVaultEntry(v VaultEntry) {
	v.Tags = slices.Clone(v.Tags)
	a.vault.ed = vaultEdit{open: true, v: v}
}

// vaultEditView is the dialog, while it is open: the file's name, its group (with the groups there are, to choose
// from), its description and its tags.
func (a *app) vaultEditView(c *ui.Context) {
	e := &a.vault.ed
	if !e.open {
		return
	}
	ryugo.Dialog(c.Key("vault-edit"), &e.open, ryugo.DialogOptions{Title: locales.FilesEditTitle(), Width: 460, Footer: func() {
		ui.Spacer(c)
		if ryugo.Button(c.Key("vault-edit-ok"), locales.CommonSave(), ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyVaultEdit()
		}
	}}, func() {
		cl := ryugo.From(c).Colors
		ui.Column(c).Gap(12).Children(func() {
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColName()}, func() {
				in := a.fieldMenu(ryugo.Input(c.Key("vault-name"), &e.v.Name, ryugo.InputOptions{Label: locales.FilesColName(), PrefixIcon: iconFile}), &e.v.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultEdit()
				}
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesGroupLabel()}, func() {
				in := a.fieldMenu(ryugo.Input(c.Key("vault-group"), &e.v.Group, ryugo.InputOptions{Label: locales.FilesGroupLabel(), Placeholder: locales.FilesGroupPlaceholder(), PrefixIcon: iconFolder, Clearable: true}), &e.v.Group, fieldOpts{oneLine: true})
				if in.Submitted() {
					a.applyVaultEdit()
				}
			})
			if len(a.vault.groups) > 0 {
				ui.Row(c.Key("vault-groups-pick")).Gap(4).Wrap().Children(func() {
					for _, g := range a.vault.groups {
						opts := ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconFolder}
						if strings.EqualFold(strings.TrimSpace(e.v.Group), g.Name) {
							opts.Color, opts.Variant = cl.Accent, ryugo.Solid
						}
						if ryugo.Button(c.Key("g:"+g.Name), g.Name, opts).Clicked() {
							e.v.Group = g.Name
						}
					}
				})
			}
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(ryugo.Textarea(c.Key("vault-note"), &e.v.Note, ryugo.TextareaOptions{Label: locales.FilesColNote(), Placeholder: locales.FilesNotePlaceholder(), Rows: 2, MaxRows: 6}), &e.v.Note, fieldOpts{})
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColTags()}, func() {
				ryugo.TagInput(c.Key("vault-tags"), &e.v.Tags, ryugo.TagInputOptions{Label: locales.FilesColTags(), Placeholder: locales.FilesTagsPlaceholder()})
			})
			if e.err != "" {
				ui.Text(c, e.err).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
		})
	})
}

// applyVaultEdit keeps what the dialog holds as the file's, or says in it why it cannot.
func (a *app) applyVaultEdit() {
	e := &a.vault.ed
	e.v.Name = strings.TrimSpace(e.v.Name)
	err := a.lib.SaveVaultEntry(e.v)
	switch {
	case errors.Is(err, library.ErrVaultName):
		e.err = locales.FilesBadName(e.v.Name)
		return
	case err != nil:
		e.err = err.Error()
		return
	}
	*e = vaultEdit{}
	a.loadVault()
}

// editVaultGroup opens the dialog that edits the group g, or makes one when g has no name.
func (a *app) editVaultGroup(g VaultGroup) {
	a.vault.ged = vaultGroupEdit{open: true, was: g.Name, g: g}
}

// vaultGroupEditView is the dialog of a group, while it is open: its name and description, and for a group that is
// there, the button that takes it away.
func (a *app) vaultGroupEditView(c *ui.Context) {
	e := &a.vault.ged
	if !e.open {
		return
	}
	title := locales.FilesNewGroup()
	if e.was != "" {
		title = locales.FilesEditGroup()
	}
	cl := ryugo.From(c).Colors
	ryugo.Dialog(c.Key("vault-group-edit"), &e.open, ryugo.DialogOptions{Title: title, Width: 440, Footer: func() {
		if e.was != "" && ryugo.Button(c.Key("vault-group-delete"), locales.FilesDeleteGroup(), ryugo.ButtonOptions{Icon: iconTrash, Size: ryugo.Sm, Color: cl.Up}).Clicked() {
			was := e.was
			*e = vaultGroupEdit{}
			a.askDeleteVaultGroup(was)
			return
		}
		ui.Spacer(c)
		if ryugo.Button(c.Key("vault-group-ok"), locales.CommonSave(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyVaultGroupEdit()
		}
	}}, func() {
		ui.Column(c).Gap(12).Children(func() {
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColName()}, func() {
				in := a.fieldMenu(ryugo.Input(c.Key("vault-group-name"), &e.g.Name, ryugo.InputOptions{Label: locales.FilesGroupLabel(), Placeholder: locales.FilesGroupPlaceholder(), PrefixIcon: iconFolder}), &e.g.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultGroupEdit()
				}
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(ryugo.Textarea(c.Key("vault-group-note"), &e.g.Note, ryugo.TextareaOptions{Label: locales.FilesColNote(), Placeholder: locales.FilesGroupNotePlaceholder(), Rows: 2, MaxRows: 6}), &e.g.Note, fieldOpts{})
			})
			if e.err != "" {
				ui.Text(c, e.err).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
		})
	})
}

// applyVaultGroupEdit keeps the group as the dialog holds it, or says in it why it cannot. The group shown follows
// a rename; a new group is shown.
func (a *app) applyVaultGroupEdit() {
	e := &a.vault.ged
	name := strings.TrimSpace(e.g.Name)
	err := a.lib.SaveVaultGroup(e.was, e.g)
	switch {
	case errors.Is(err, library.ErrVaultGroupName):
		e.err = locales.FilesGroupNeedsName()
		return
	case errors.Is(err, library.ErrVaultGroupExists):
		e.err = locales.FilesGroupExists(name)
		return
	case err != nil:
		e.err = err.Error()
		return
	}
	for _, fv := range a.vaultViews() { // a group renamed goes on being shown where it was
		if e.was != "" && fv.scope == e.was {
			fv.scope = name
		}
	}
	if e.was == "" && e.from != nil { // a group made new is shown where it was made
		e.from.scope = name
	}
	*e = vaultGroupEdit{}
	a.loadVault()
}

// askDeleteVaultGroup asks, then takes the group name away; its files stay, in no group.
func (a *app) askDeleteVaultGroup(name string) {
	a.ask(locales.FilesDeleteGroup(), locales.FilesDeleteGroupConfirm(name), locales.FilesDeleteGroup(), func() {
		if err := a.lib.DeleteVaultGroup(name); err != nil {
			a.fail(err)
		}
		a.loadVault()
	})
}
