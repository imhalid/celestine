package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Files: the encrypted file manager kept alongside the library for standalone
// files that do not belong in notes (SSH keys, JKS keystores, certificates,
// scripts, configs). Files live under .files/ in the library so Celestine's
// end-to-end encrypted sync carries them automatically to Cloudflare R2.

const (
	// vaultNone scopes the view to files with no folder.
	vaultNone = "\x00none"
	// vaultKeys scopes the view to keys, keystores, and secret env files.
	vaultKeys = "\x00keys"
	// vaultRailW is the width of the folders rail on desktop screens.
	vaultRailW = 224
)

// vaultState holds the loaded vault data and active dialogs on app.
type vaultState struct {
	entries []VaultEntry
	groups  []VaultGroup
	loaded  bool
	card    vaultCard
	ed      vaultEdit
	ged     vaultGroupEdit
	move    vaultMove
}

// filesState holds the Files screen's per-pane filter, folder scope, view mode,
// sort order, and table selection state (embedded in paneState).
type filesState struct {
	filesQuery string
	filesScope string // "" = all, vaultKeys = keys & secrets, vaultNone = ungrouped, else folder name
	filesKind  int    // 0 = all, else int(vaultKind)+1
	filesView  int    // 0 = grid cards, 1 = table list
	filesSort  int    // 0 = name, 1 = modified, 2 = size, 3 = type
	filesTable ryugo.TableState
}

// vaultEdit is the dialog state for editing a file's metadata.
type vaultEdit struct {
	open bool
	v    VaultEntry
	err  string
}

// vaultGroupEdit is the dialog state for creating (was == "") or editing a folder.
type vaultGroupEdit struct {
	open bool
	was  string
	g    VaultGroup
	err  string
}

// vaultMove is the dialog state for moving one or more files into a folder.
type vaultMove struct {
	open bool
	ids  []string
}

// vaultDrag is the drag payload for moving files onto a folder row.
type vaultDrag struct{ ids []string }

// loadVault reloads entries and groups from the library and cleans stale UI selections.
func (a *app) loadVault() {
	v := &a.vault
	v.entries, v.groups, v.loaded = a.lib.Vault(), a.lib.VaultGroups(), true
	has := func(id string) bool {
		return slices.ContainsFunc(v.entries, func(e VaultEntry) bool { return e.ID == id })
	}
	pn := a.pane()
	if s := pn.filesScope; s != "" && s != vaultNone && s != vaultKeys && !slices.ContainsFunc(v.groups, func(g VaultGroup) bool { return g.Name == s }) {
		pn.filesScope = ""
	}
	for k := range pn.filesTable.Selected {
		if id, _ := k.(string); !has(id) {
			delete(pn.filesTable.Selected, k)
		}
	}
	if v.card.open && !has(v.card.id) {
		v.card = vaultCard{}
	}
}

// vaultEntry returns the loaded entry with id, if present.
func (a *app) vaultEntry(id string) (VaultEntry, bool) {
	i := slices.IndexFunc(a.vault.entries, func(v VaultEntry) bool { return v.ID == id })
	if i < 0 {
		return VaultEntry{}, false
	}
	return a.vault.entries[i], true
}

// openFiles switches the active pane to the Files screen.
func (a *app) openFiles() { a.openFilesIn(a.pane()) }

func (a *app) openFilesIn(pn *paneState) {
	a.flush()
	pn.show(screenFiles)
	a.loadVault()
	a.visitIn(pn)
}

// filesRow renders the Files button at the foot of the sidebar beside Tasks and Trash.
func (a *app) filesRow(c *ui.Context) {
	if !a.vault.loaded {
		a.loadVault()
	}
	n := len(a.vault.entries)
	dot := ui.Color{}
	if n > 0 {
		dot = ryugo.From(c).Colors.Accent
	}
	a.footButton(c, "files", locales.FilesTitle(), iconFolder, a.pane().screen == screenFiles, dot, func() {
		if n > 0 {
			ryugo.Badge(c.Key("files-badge"), strconv.Itoa(n), ryugo.ToneNeutral)
		}
	}, a.openFiles)
}

// vaultScopeGroup returns the target folder name for newly uploaded/dropped files.
func vaultScopeGroup(pn *paneState) string {
	switch pn.filesScope {
	case "", vaultNone, vaultKeys:
		return ""
	default:
		return pn.filesScope
	}
}

// vaultScopeLabel returns the human-readable title of the active scope.
func vaultScopeLabel(pn *paneState) string {
	switch pn.filesScope {
	case "":
		return locales.FilesAllFiles()
	case vaultKeys:
		return locales.FilesKeysAndSecrets()
	case vaultNone:
		return locales.FilesNoGroup()
	default:
		return pn.filesScope
	}
}

// vaultIsKeyEntry reports whether v belongs in the "Keys & secrets" smart view.
func vaultIsKeyEntry(v VaultEntry) bool {
	return vaultKindOf(v.Name) == kindKey || vaultIsSensitive(v.Name)
}

// vaultShown returns the entries matching the active scope, type filter, search query, and sort.
func (a *app) vaultShown(pn *paneState) []VaultEntry {
	q := strings.ToLower(strings.TrimSpace(pn.filesQuery))
	var out []VaultEntry
	for _, v := range a.vault.entries {
		switch s := pn.filesScope; {
		case s == vaultNone && v.Group != "":
			continue
		case s == vaultKeys && !vaultIsKeyEntry(v):
			continue
		case s != "" && s != vaultNone && s != vaultKeys && v.Group != s:
			continue
		}
		if pn.filesScope != vaultKeys && pn.filesKind > 0 && int(vaultKindOf(v.Name))+1 != pn.filesKind {
			continue
		}
		if q == "" || vaultMatches(v, q) {
			out = append(out, v)
		}
	}
	if pn.filesView == 0 { // grid view sorts according to filesSort
		slices.SortFunc(out, func(x, y VaultEntry) int {
			switch pn.filesSort {
			case 1: // newest modified first
				if c := y.Mod.Compare(x.Mod); c != 0 {
					return c
				}
			case 2: // largest first
				if c := cmp.Compare(y.Size, x.Size); c != 0 {
					return c
				}
			case 3: // type
				if c := strings.Compare(strings.ToLower(vaultType(x.Name)), strings.ToLower(vaultType(y.Name))); c != 0 {
					return c
				}
			}
			if c := strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)); c != 0 {
				return c
			}
			return strings.Compare(x.ID, y.ID)
		})
	}
	return out
}

// vaultMatches reports whether entry v matches lowercase query q.
func vaultMatches(v VaultEntry, q string) bool {
	q = strings.TrimPrefix(q, "#")
	for _, s := range append([]string{v.Name, v.Group, v.Note, vaultType(v.Name)}, v.Tags...) {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

// vaultChosen returns the IDs of currently selected vault entries in display order.
func vaultChosen(entries []VaultEntry, pn *paneState) []string {
	if len(pn.filesTable.Selected) == 0 {
		return nil
	}
	var ids []string
	for _, v := range entries {
		if pn.filesTable.Selected[v.ID] {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// vaultTotalBytes sums the sizes of all entries in the vault.
func (a *app) vaultTotalBytes() int64 {
	var total int64
	for _, v := range a.vault.entries {
		total += v.Size
	}
	return total
}

// filesView renders the full-bleed File Manager screen: folders rail on the left,
// header + search/filter toolbar + drag-and-drop zone + grid/list view on the right.
func (a *app) filesView(c *ui.Context, pn *paneState) {
	if !a.vault.loaded {
		a.loadVault()
	}
	t := c.Theme()
	cl := ryugo.From(c).Colors

	ui.Row(c.Key("files-screen")).Fill().AlignItems(ui.Stretch).Children(func() {
		if !phone {
			a.vaultRail(c, pn)
		}
		main := ui.Column(c.Key("files-main")).Grow(1).MinWidth(0).FillHeight()
		if files := main.DroppedFiles(); len(files) > 0 {
			a.dropToVault(files, vaultScopeGroup(pn))
		}
		over := main.FileDragOver()
		if over {
			main.Background(cl.Accent.Alpha(0.05))
		}
		w := main.LayoutBounds().W
		a.vaultFitColumns(pn, max(0, w-56))
		main.Children(func() {
			if pn.topSpace > 0 {
				ui.Box(c.Key("files-top")).FillWidth().Height(pn.topSpace).Shrink(0).DragWindow()
			}
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(18, 28, 20, 28).Gap(14).Children(func() {
				a.vaultHeader(c, pn, w)
				if phone {
					a.vaultPhoneScopes(c, pn)
				}
				if over {
					a.vaultDropBanner(c, pn)
				}
				a.vaultToolbar(c, pn, w)
				a.vaultContent(c, pn, t)
			})
		})
	})
}

// vaultRail renders the left folder rail with smart filters, drop-enabled folders,
// and a vault summary footer.
func (a *app) vaultRail(c *ui.Context, pn *paneState) {
	t := c.Theme()
	cl := ryugo.From(c).Colors

	count := func(scope string) int {
		switch scope {
		case "":
			return len(a.vault.entries)
		case vaultKeys:
			n := 0
			for _, v := range a.vault.entries {
				if vaultIsKeyEntry(v) {
					n++
				}
			}
			return n
		case vaultNone:
			n := 0
			for _, v := range a.vault.entries {
				if v.Group == "" {
					n++
				}
			}
			return n
		default:
			n := 0
			for _, v := range a.vault.entries {
				if v.Group == scope {
					n++
				}
			}
			return n
		}
	}

	rail := ui.Column(c.Key("vault-rail")).Width(vaultRailW).Shrink(0).FillHeight().
		BorderWidth(0, 1, 0, 0).BorderColor(cl.Text.Alpha(0.09))
	rail.Children(func() {
		if pn.topSpace > 0 {
			ui.Box(c.Key("vault-rail-top")).FillWidth().Height(pn.topSpace).Shrink(0).DragWindow()
		}
		ui.Row(c.Key("vault-rail-head")).FillWidth().Padding(18, 14, 12, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.FilesTitle()).FontSize(17).FontWeight(720).TextColor(t.Text).Grow(1)
			if a.iconButton(c, iconPlus, locales.FilesNewGroup()) {
				a.editVaultGroup(VaultGroup{})
			}
		})
		ui.Column(c.Key("vault-rail-smart")).FillWidth().Padding(0, 10).Gap(2).Children(func() {
			a.vaultScopeItem(c, pn, "", locales.FilesAllFiles(), iconStack, cl.Accent, count(""))
			a.vaultScopeItem(c, pn, vaultKeys, locales.FilesKeysAndSecrets(), iconKeyFile, cl.C3, count(vaultKeys))
			a.vaultScopeItem(c, pn, vaultNone, locales.FilesNoGroup(), iconFile, cl.Muted, count(vaultNone))
		})
		ui.Box(c.Key("vault-rail-div")).Height(1).Background(cl.Text.Alpha(0.09)).Margin(10, 14, 6, 14)
		ui.Row(c.Key("vault-rail-folders-head")).FillWidth().Padding(4, 14, 4, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, strings.ToUpper(locales.FilesGroupsTitle())).FontSize(10.5).FontWeight(650).LetterSpacing(0.8).TextColor(t.TextMuted).Grow(1)
		})
		ui.Scroll(c.Key("vault-rail-scroll")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(2, 10, 12, 10).Gap(2).Children(func() {
				for _, g := range a.vault.groups {
					a.vaultScopeItem(c, pn, g.Name, g.Name, iconFolder, cl.C3, count(g.Name))
				}
				if len(a.vault.groups) == 0 {
					if ryugo.Button(c.Key("vault-new-group-rail"), locales.FilesNewGroup(), ryugo.ButtonOptions{Icon: iconPlus, Size: ryugo.Sm, Variant: ryugo.Soft, Color: cl.Accent}).Clicked() {
						a.editVaultGroup(VaultGroup{})
					}
				}
			})
		})
		// Compact vault summary footer at the bottom of the rail.
		ui.Column(c.Key("vault-rail-foot")).FillWidth().Padding(10, 14, 14, 14).Gap(6).
			BorderWidth(1, 0, 0, 0).BorderColor(cl.Text.Alpha(0.09)).Children(func() {
			ui.Text(c, locales.FilesCountSummary(len(a.vault.entries), bytesText(a.vaultTotalBytes()))).
				FontSize(11.5).TextColor(t.TextMuted).FontFeatures("tnum").MaxLines(1)
		})
	})
}

// vaultPhoneScopes renders horizontal scope chips on narrow phone screens.
func (a *app) vaultPhoneScopes(c *ui.Context, pn *paneState) {
	cl := ryugo.From(c).Colors
	ui.Row(c.Key("vault-phone-scopes")).FillWidth().Gap(6).Wrap().Children(func() {
		chip := func(scope, label string) {
			opts := ryugo.ButtonOptions{Size: ryugo.Sm}
			if pn.filesScope == scope {
				opts.Color, opts.Variant = cl.Accent, ryugo.Soft
			}
			if ryugo.Button(c.Key("ps:"+scope), label, opts).Clicked() {
				pn.filesScope = scope
				pn.filesTable.Selected = nil
			}
		}
		chip("", locales.FilesAllFiles())
		chip(vaultKeys, locales.FilesKeysAndSecrets())
		for _, g := range a.vault.groups {
			chip(g.Name, g.Name)
		}
		chip(vaultNone, locales.FilesNoGroup())
	})
}

// vaultScopeItem renders a single clickable, drop-enabled folder/filter row in the rail.
func (a *app) vaultScopeItem(c *ui.Context, pn *paneState, scope, label string, glyph *ui.SVG, color ui.Color, n int) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	r := ui.Row(c.Key("vault-scope:"+scope)).Height(32).Padding(0, 10).Gap(8).Radius(rad(8)).AlignItems(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	group := scope
	if scope == vaultNone || scope == vaultKeys {
		group = ""
	}
	over := false
	if scope != "" && scope != vaultKeys {
		if d, ok := ui.Drop[vaultDrag](r); ok {
			a.moveVaultEntries(d.ids, group)
		}
		_, over = ui.DragOver[vaultDrag](r)
	}
	if files := r.DroppedFiles(); len(files) > 0 {
		a.dropToVault(files, group)
	}
	over = over || r.FileDragOver()
	chosen := pn.filesScope == scope
	switch {
	case over:
		r.Background(cl.Accent.Alpha(0.2)).Border(1, cl.Accent)
	case chosen:
		r.Background(cl.Accent.Alpha(0.14)).Border(1, cl.Accent.Alpha(0.22))
	case r.Hovered():
		r.Background(cl.Text.Alpha(0.06))
	}
	if scope != "" && scope != vaultNone && scope != vaultKeys {
		a.contextOn(r, func() []menuItem { return a.vaultGroupMenu(scope) })
	}
	r.Children(func() {
		ui.Icon(c, glyph).Width(15).Height(15).TextColor(color)
		tx := ui.Text(c, label).FontSize(13.5).MaxLines(1).Grow(1).MinWidth(0)
		if chosen {
			tx.FontWeight(620).TextColor(cl.Accent)
		}
		if n > 0 || chosen {
			ui.Text(c, strconv.Itoa(n)).FontSize(11.5).TextColor(t.TextMuted).FontFeatures("tnum")
		}
	})
	if r.Clicked() && pn.filesScope != scope {
		pn.filesScope = scope
		pn.filesTable.Selected = nil
	}
}

// vaultHeader renders the active folder title, optional folder description,
// Cloudflare E2E sync status pill, Grid/List toggle, and Upload CTA.
func (a *app) vaultHeader(c *ui.Context, pn *paneState, w float32) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	compact := w > 0 && w < 620

	var groupNote string
	isFolder := pn.filesScope != "" && pn.filesScope != vaultNone && pn.filesScope != vaultKeys
	if isFolder {
		for _, g := range a.vault.groups {
			if g.Name == pn.filesScope {
				groupNote = g.Note
				break
			}
		}
	}

	ui.Row(c.Key("vault-header")).FillWidth().AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
		ui.Column(c).Grow(1).MinWidth(160).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, vaultScopeLabel(pn)).FontSize(26).FontWeight(720).TextColor(t.Text).MaxLines(1)
				if isFolder {
					g := VaultGroup{Name: pn.filesScope, Note: groupNote}
					if a.iconButton(c, iconEdit, locales.FilesEditGroup()) {
						a.editVaultGroup(g)
					}
				}
			})
			if groupNote != "" {
				ui.Text(c, groupNote).FontSize(13).TextColor(t.TextMuted).MaxLines(2)
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.vaultSyncPill(c, compact)
			// Flat Grid / List view icons with no background box.
			ui.Row(c.Key("vault-view-switch")).Gap(2).AlignItems(ui.Center).Children(func() {
				modeBtn := func(mode int, key, label string, glyph *ui.SVG) {
					active := pn.filesView == mode
					b := ui.Box(c.Key(key)).Width(28).Height(28).Radius(rad(7)).
						AlignItems(ui.Center).Justify(ui.Center).
						Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					ryugo.Tooltip(c, b, label)
					ink := t.TextMuted
					switch {
					case active:
						ink = cl.Accent
					case b.Hovered():
						ink = t.Text
					}
					if b.Hovered() {
						b.Background(cl.Text.Alpha(0.07))
					}
					b.Children(func() {
						ui.Icon(c, glyph).Width(16).Height(16).TextColor(ink)
					})
					if b.Clicked() {
						pn.filesView = mode
					}
				}
				modeBtn(0, "view-grid", locales.FilesViewGrid(), iconGridView)
				modeBtn(1, "view-list", locales.FilesViewList(), iconListView)
			})
			if ryugo.Button(c.Key("vault-upload"), locales.FilesUpload(), ryugo.ButtonOptions{
				Icon: iconUpload, Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid,
			}).Clicked() {
				a.pickVaultFiles(vaultScopeGroup(pn))
			}
		})
	})
}

// vaultSyncPill shows whether files are end-to-end encrypted and synced to Cloudflare R2.
func (a *app) vaultSyncPill(c *ui.Context, compact bool) {
	cl := ryugo.From(c).Colors
	var label, tip string
	var col ui.Color
	var onClick func()

	switch {
	case a.settings.SyncMode == "":
		label = locales.FilesSyncLocal()
		tip = locales.FilesSyncLocalTip()
		col = cl.Muted
		onClick = func() { a.openSettingsAt(tabSync) }
	case a.sy.busy:
		label = locales.FilesSyncSyncing()
		tip = locales.FilesSyncCloudTip()
		col = cl.Accent
		onClick = func() {}
	case a.sy.err != "" || a.sy.offline:
		label = locales.FilesSyncOffline()
		tip = locales.FilesSyncCloudTip()
		col = cl.Warn
		onClick = func() { a.openSettingsAt(tabSync) }
	default:
		label = locales.FilesSyncCloud()
		tip = locales.FilesSyncCloudTip()
		col = cl.Down
		onClick = a.syncNow
	}

	pill := ui.Row(c.Key("vault-sync-pill")).Height(28).Padding(0, 8).Gap(6).Radius(rad(7)).
		AlignItems(ui.Center).Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
	ryugo.Tooltip(c, pill, tip)
	if pill.Hovered() {
		pill.Background(cl.Text.Alpha(0.07))
	}
	pill.Children(func() {
		ui.Icon(c, iconShield).Width(14).Height(14).TextColor(col)
		if !compact {
			ui.Text(c, label).FontSize(12).FontWeight(560).TextColor(col).NoWrap()
		}
	})
	if pill.Clicked() {
		onClick()
	}
}

// vaultDropBanner highlights the active drop target while OS files hover over the screen.
func (a *app) vaultDropBanner(c *ui.Context, pn *paneState) {
	cl := ryugo.From(c).Colors
	t := c.Theme()
	ui.Row(c.Key("vault-drop-banner")).FillWidth().Padding(14, 18).Gap(12).Radius(rad(12)).
		Background(cl.Accent.Alpha(0.11)).Border(1.5, cl.Accent.Alpha(0.55)).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(cl.Accent.Alpha(0.18)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, iconUpload).Width(18).Height(18).TextColor(cl.Accent)
		})
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, locales.FilesDropHere(vaultScopeLabel(pn))).FontSize(13.5).FontWeight(650).TextColor(t.Text).MaxLines(1)
			ui.Text(c, locales.FilesDropEncrypted()).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
		})
	})
}

// vaultToolbar renders either the bulk selection bar or search + kind filter chips + sort selector.
func (a *app) vaultToolbar(c *ui.Context, pn *paneState, w float32) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	compact := w > 0 && w < 640

	if ids := vaultChosen(a.vault.entries, pn); len(ids) > 0 {
		ui.Row(c.Key("vault-sel-bar")).FillWidth().Padding(6, 10).Radius(rad(10)).
			Background(cl.Accent.Alpha(0.08)).Border(1, cl.Accent.Alpha(0.22)).
			AlignItems(ui.Center).Gap(8).Children(func() {
			act := func(key, label string, glyph *ui.SVG, color ui.Color) bool {
				b := ryugo.Button(c.Key(key), label, ryugo.ButtonOptions{Icon: glyph, IconOnly: compact && glyph != nil, Size: ryugo.Sm, Color: color})
				if compact && glyph != nil {
					ryugo.Tooltip(c, b, label)
				}
				return b.Clicked()
			}
			ui.Text(c, fmt.Sprintf(locales.ViewsSelectedFormat(), len(ids))).FontSize(12.5).FontWeight(620).TextColor(t.Text).FontFeatures("tnum").NoWrap()
			if ryugo.Button(c.Key("sel-clear"), locales.ViewsClear(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				pn.filesTable.Selected = nil
			}
			ui.Spacer(c)
			if act("sel-move", locales.FilesMoveTo(), iconFolder, cl.Accent) {
				a.vault.move = vaultMove{open: true, ids: ids}
			}
			if act("sel-dl", locales.FilesDownloadShort(), iconDownload, cl.Accent) {
				a.downloadVaultFiles(ids)
			}
			if act("sel-trash", msg("moveToTrash"), iconTrash, cl.Up) {
				a.trashVaultEntries(ids)
			}
		})
		return
	}

	ui.Row(c.Key("vault-bar")).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		a.vaultSearchInput(c, pn)

		if pn.filesScope != vaultKeys && len(a.vault.entries) > 0 {
			a.vaultKindChips(c, pn)
		}
		ui.Spacer(c)
		if pn.filesView == 0 && len(a.vault.entries) > 1 {
			opts := []ryugo.Option[int]{
				{Value: 0, Label: locales.FilesColName()},
				{Value: 1, Label: locales.FilesColModified()},
				{Value: 2, Label: locales.FilesColSize()},
				{Value: 3, Label: locales.FilesColType()},
			}
			ui.Box(c.Key("vault-sort-wrap")).Width(136).Children(func() {
				ryugo.Select(c.Key("vault-sort"), &pn.filesSort, opts, ryugo.SelectOptions{Label: locales.FilesSortLabel(), Size: ryugo.Sm})
			})
		}
	})
}

// vaultSurface returns the resting and hover fill for elevated cards and wells
// in the File Manager, staying visibly lifted over both opaque themes and
// translucent Liquid Glass / wallpaper canvases.
func (a *app) vaultSurface(c *ui.Context, cl ryugo.Colors) (bg, hover ui.Color) {
	if ryugo.From(c).Dark || a.glassLive(c) {
		return cl.Text.Alpha(0.055), cl.Text.Alpha(0.095)
	}
	bg = groupBg(cl)
	return bg, ryugo.Mix(bg, cl.Text, 0.04)
}

// vaultSearchInput renders a bordered search box that stays clearly visible in
// both dark and light themes and highlights with the accent border on focus.
func (a *app) vaultSearchInput(c *ui.Context, pn *paneState) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	bg, hoverBg := a.vaultSurface(c, cl)
	box := ui.Row(c.Key("vault-search-box")).Width(260).MinWidth(160).Height(32).Padding(0, 10).Gap(7).
		Radius(rad(8)).AlignItems(ui.Center).Background(bg).Cursor(ui.CursorText)
	var field ui.Element
	box.Children(func() {
		ui.Icon(c, iconSearch).Width(14).Height(14).TextColor(t.TextMuted).Shrink(0)
		field = a.fieldMenu(ui.TextInputBase(c.Key("vault-search"), &pn.filesQuery).
			Grow(1).MinWidth(0).
			Label(locales.ViewsSearch()).
			Placeholder(locales.FilesSearchPlaceholder()).PlaceholderColor(t.TextMuted).
			TextColor(t.Text).FontSize(13).FocusRing(false), &pn.filesQuery, fieldOpts{oneLine: true})
		if pn.filesQuery != "" {
			clr := ui.Box(c.Key("vault-search-clear")).Width(18).Height(18).Radius(9).
				AlignItems(ui.Center).Justify(ui.Center).
				Label(locales.ViewsClearSearch()).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			if clr.Hovered() {
				clr.Background(cl.Text.Alpha(0.1))
			}
			clr.Children(func() {
				ui.Icon(c, iconClose).Width(12).Height(12).TextColor(t.TextMuted)
			})
			if clr.Clicked() {
				pn.filesQuery = ""
			}
		}
	})
	switch {
	case field.Focused():
		box.Background(hoverBg).Border(1, cl.Accent.Alpha(0.85))
	case box.Hovered():
		box.Border(1, cl.Text.Alpha(0.26))
	default:
		box.Border(1, cl.Text.Alpha(0.18))
	}
	if box.Clicked() {
		field.Focus()
	}
}

// vaultKindChips renders compact kind filter buttons for the file types present in the vault.
func (a *app) vaultKindChips(c *ui.Context, pn *paneState) {
	present := map[vaultKind]bool{}
	for _, v := range a.vault.entries {
		present[vaultKindOf(v.Name)] = true
	}
	if len(present) <= 1 {
		return
	}
	cl := ryugo.From(c).Colors
	ui.Row(c.Key("vault-kinds")).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
		chip := func(val int, label string) {
			opts := ryugo.ButtonOptions{Size: ryugo.Sm}
			if pn.filesKind == val {
				opts.Color, opts.Variant = cl.Accent, ryugo.Soft
			}
			if ryugo.Button(c.Key("vk:"+strconv.Itoa(val)), label, opts).Clicked() {
				pn.filesKind = val
			}
		}
		chip(0, locales.FilesKindAll())
		for _, k := range []vaultKind{kindKey, kindConfig, kindScript, kindImage, kindDoc, kindData, kindArchive} {
			if present[k] || pn.filesKind == int(k)+1 {
				chip(int(k)+1, k.name())
			}
		}
	})
}

// vaultContent renders the empty state, grid cards, or table view.
func (a *app) vaultContent(c *ui.Context, pn *paneState, t *ui.Theme) {
	if len(a.vault.entries) == 0 {
		a.vaultEmptyDropZone(c, pn, locales.FilesEmpty(), locales.FilesEmptyHint())
		return
	}
	rows := a.vaultShown(pn)
	if len(rows) == 0 {
		if q := strings.TrimSpace(pn.filesQuery); q != "" {
			a.emptyState(c, iconSearch, locales.FilesNoMatch(q), "", locales.ViewsClearSearch(), func() { pn.filesQuery = "" })
			return
		}
		if pn.filesKind > 0 {
			a.emptyState(c, iconFilter, locales.FilesEmptyGroup(), "", locales.FilesKindAll(), func() { pn.filesKind = 0 })
			return
		}
		a.vaultEmptyDropZone(c, pn, locales.FilesEmptyGroup(), locales.FilesEmptyGroupHint())
		return
	}
	if pn.filesView == 0 {
		a.vaultGrid(c, pn, rows, t)
		return
	}
	a.vaultTable(c, pn, rows)
}

// vaultEmptyDropZone renders an inviting centered drop-zone card when no files are present.
func (a *app) vaultEmptyDropZone(c *ui.Context, pn *paneState, title, hint string) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	emptyBg, _ := a.vaultSurface(c, cl)
	ui.Column(c.Key("vault-empty")).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Padding(24, 16).Children(func() {
		box := ui.Column(c.Key("vault-empty-card")).MaxWidth(440).FillWidth().Padding(32, 28).Gap(12).
			Radius(rad(16)).Background(emptyBg).Border(1, cl.Text.Alpha(0.14)).
			AlignItems(ui.Center)
		box.Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				vaultTile(c, "id_ed25519", 40)
				vaultTile(c, "release.jks", 44)
				vaultTile(c, ".env", 40)
			})
			ui.Text(c, title).FontSize(17).FontWeight(680).TextColor(t.Text).TextAlign(ui.Center).Wrap()
			ui.Text(c, hint).FontSize(13).LineHeight(1.5).TextColor(t.TextMuted).TextAlign(ui.Center).Wrap()
			ui.Box(c).Height(4)
			if ryugo.Button(c.Key("vault-empty-upload"), locales.FilesUploadFiles(), ryugo.ButtonOptions{
				Icon: iconUpload, Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm,
			}).Clicked() {
				a.pickVaultFiles(vaultScopeGroup(pn))
			}
		})
	})
}

// vaultGrid renders files as responsive visual cards with quick hover actions and drag-to-folder.
func (a *app) vaultGrid(c *ui.Context, pn *paneState, rows []VaultEntry, t *ui.Theme) {
	cl := ryugo.From(c).Colors
	now := a.clock()
	showGroup := pn.filesScope == "" || pn.filesScope == vaultKeys

	a.scrolledPane(c, pn, "vault-grid-scroll", nil, ui.Scroll(c.Key("vault-grid-scroll")).Grow(1).MinHeight(0), func() {
		ui.Row(c.Key("vault-grid")).FillWidth().Gap(12).Wrap().Padding(2, 2, 32, 2).Children(func() {
			cardBg, cardHover := a.vaultSurface(c, cl)
			for _, v := range rows {
				v := v
				card := ui.Column(c.Key("vcard:"+v.ID)).Width(232).Padding(14, 14, 12, 14).Gap(10).
					Radius(rad(12)).Background(cardBg).Border(1, cl.Text.Alpha(0.13)).
					Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(v.Name).Transition(rowEnter)
				card.Drag(a.vaultDragOf(pn, v))
				a.contextOn(card, func() []menuItem { return a.vaultMenu(v) })

				hovered := card.Hovered()
				selected := pn.filesTable.Selected[v.ID]
				switch {
				case selected:
					card.Background(cl.Accent.Alpha(0.16)).Border(1, cl.Accent.Alpha(0.6))
				case hovered:
					card.Background(cardHover).Border(1, cl.Text.Alpha(0.24))
				}

				actionHit := false
				card.Children(func() {
					// Top row: kind icon tile, type pill, sensitive lock indicator, and hover Save button.
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						vaultTile(c, v.Name, 36)
						ui.Spacer(c)
						if vaultIsSensitive(v.Name) {
							ui.Icon(c, iconVaultLok).Width(13).Height(13).TextColor(cl.C3)
						}
						vaultTypePill(c, v.Name)
						if hovered {
							dl := ui.Box(c.Key("cdl:" + v.ID)).Width(26).Height(26).Radius(rad(6)).
								AlignItems(ui.Center).Justify(ui.Center).
								Label(locales.FilesDownloadShort()).Role(ui.RoleButton).Cursor(ui.CursorPointer)
							ryugo.Tooltip(c, dl, locales.FilesDownloadShort())
							if dl.Hovered() {
								dl.Background(cl.Accent.Alpha(0.16))
							}
							dl.Children(func() {
								ui.Icon(c, iconDownload).Width(14).Height(14).TextColor(cl.Accent)
							})
							if dl.Clicked() {
								actionHit = true
								a.downloadVaultFile(v)
							}
						}
					})
					// Middle: filename, optional description, and tag pills.
					ui.Column(c).FillWidth().Gap(4).MinHeight(46).Children(func() {
						ui.Text(c, v.Name).FontSize(14).FontWeight(620).TextColor(t.Text).MaxLines(1)
						if v.Note != "" {
							ui.Text(c, v.Note).FontSize(12).LineHeight(1.4).TextColor(t.TextMuted).MaxLines(2)
						}
						if len(v.Tags) > 0 {
							vaultTagPills(c, v.Tags)
						}
					})
					// Footer: folder pill (when viewing all/keys), file size, and relative timestamp.
					ui.Row(c).FillWidth().Padding(8, 0, 0, 0).Gap(6).AlignItems(ui.Center).
						BorderWidth(1, 0, 0, 0).BorderColor(cl.Text.Alpha(0.09)).Children(func() {
						if showGroup && v.Group != "" {
							ui.Row(c).Gap(4).Padding(2, 7).Radius(rad(6)).Background(cl.Text.Alpha(0.07)).
								Border(1, cl.Text.Alpha(0.08)).AlignItems(ui.Center).MinWidth(0).Shrink(1).Children(func() {
								ui.Icon(c, iconFolder).Width(11).Height(11).TextColor(cl.C3)
								ui.Text(c, v.Group).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
							})
						}
						ui.Spacer(c)
						ui.Text(c, bytesText(v.Size)).FontSize(11.5).TextColor(t.TextMuted).FontFeatures("tnum").NoWrap()
						ui.Text(c, "·").FontSize(11).TextColor(t.TextMuted)
						ui.Text(c, ago(v.Mod, now)).FontSize(11.5).TextColor(t.TextMuted).NoWrap()
					})
				})
				if card.Clicked() && !actionHit {
					a.openVaultCard(v)
				}
			}
		})
	})
}

// vaultColumnsW are the minimum column widths for the table view, and vaultDropOrder
// specifies which columns hide first on narrower windows.
var (
	vaultColumnsW  = map[string]float32{"lead": 44, "name": 250, "note": 140, "tags": 110, "type": 92, "size": 80, "mod": 116}
	vaultDropOrder = []string{"mod", "tags", "note", "size", "type"}
)

// vaultFitColumns hides low-priority columns when the viewport is too narrow.
func (a *app) vaultFitColumns(pn *paneState, w float32) {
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
	pn.filesTable.Hidden = hidden
}

// vaultTable renders the compact sortable, multi-selectable table view.
func (a *app) vaultTable(c *ui.Context, pn *paneState, rows []VaultEntry) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	now := a.clock()
	cols := []ryugo.Column[VaultEntry]{
		{ID: "name", Title: locales.FilesColName(), MinWidth: vaultColumnsW["name"], Sortable: true, Value: func(v VaultEntry) any { return strings.ToLower(v.Name) },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Row(c).Gap(9).AlignItems(ui.Center).MinWidth(0).Children(func() {
					vaultTile(c, v.Name, 24)
					ui.Text(c, v.Name).FontSize(13.5).FontWeight(560).MaxLines(1).MinWidth(0)
					if vaultIsSensitive(v.Name) {
						ui.Icon(c, iconVaultLok).Width(12).Height(12).TextColor(cl.C3)
					}
				})
			}},
		{ID: "note", Title: locales.FilesColNote(), MinWidth: vaultColumnsW["note"], Value: func(v VaultEntry) any { return v.Note },
			Cell: func(c *ui.Context, v VaultEntry) {
				ui.Text(c, v.Note).FontSize(13).TextColor(t.TextMuted).MaxLines(1).MinWidth(0)
			}},
		{ID: "tags", Title: locales.FilesColTags(), MinWidth: vaultColumnsW["tags"], Sortable: true, Value: func(v VaultEntry) any { return strings.ToLower(strings.Join(v.Tags, " ")) },
			Cell: func(c *ui.Context, v VaultEntry) { vaultTagPills(c, v.Tags) }},
		{ID: "type", Title: locales.FilesColType(), Width: vaultColumnsW["type"], Sortable: true, Value: func(v VaultEntry) any { return vaultType(v.Name) },
			Cell: func(c *ui.Context, v VaultEntry) { vaultTypePill(c, v.Name) }},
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
		HideSelectionBar: true,
		Size:             ryugo.Sm,
		Open:             func(v VaultEntry) { a.openVaultCard(v) },
		Row: func(row ui.Element, v VaultEntry) {
			row.Drag(a.vaultDragOf(pn, v))
			a.contextOn(row, func() []menuItem { return a.vaultMenu(v) })
		},
		Empty: ryugo.EmptyStateOptions{Icon: iconSearch, Title: locales.FilesNoMatch(strings.TrimSpace(pn.filesQuery))},
	}
	if pn.filesScope == "" {
		o.Group = func(v VaultEntry) string { return v.Group }
		o.GroupLabel = func(key string, _ []VaultEntry) string {
			if key == "" {
				return locales.FilesNoGroup()
			}
			return key
		}
	}
	o.Height = vaultTableH(pn, rows, o.Group != nil)
	ryugo.Table(c.Key("vault-table"), &pn.filesTable, cols, rows, o).Shrink(1).MinHeight(0)
}

// vaultTableH estimates the compact table height so it fits tightly without excess whitespace.
func vaultTableH(pn *paneState, rows []VaultEntry, grouped bool) float32 {
	const head, row = 32, 36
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
		if !pn.filesTable.Collapsed[v.Group] {
			h += row
		}
	}
	return h
}

// vaultTagPills renders compact tinted pills for entry tags.
func vaultTagPills(c *ui.Context, tags []string) {
	cl := ryugo.From(c).Colors
	ui.Row(c.Key("tags")).Gap(4).AlignItems(ui.Center).MinWidth(0).Clip().Children(func() {
		for _, tag := range tags {
			ui.Box(c.Key("tag:"+tag)).Padding(1, 7).Radius(rad(10)).Background(cl.Accent.Alpha(0.12)).Shrink(0).Children(func() {
				ui.Text(c, tag).FontSize(11).FontWeight(580).TextColor(cl.Accent).NoWrap()
			})
		}
	})
}

// vaultDragOf builds the drag payload for entry v (all selected entries if v is selected).
func (a *app) vaultDragOf(pn *paneState, v VaultEntry) vaultDrag {
	if ids := vaultChosen(a.vault.entries, pn); len(ids) > 1 && pn.filesTable.Selected[v.ID] {
		return vaultDrag{ids: ids}
	}
	return vaultDrag{ids: []string{v.ID}}
}

// vaultGroupMenu returns the context menu for a folder row.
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

// vaultMenu returns the context menu for a file card or table row.
func (a *app) vaultMenu(v VaultEntry) []menuItem {
	return []menuItem{
		{title: "files_showInfo", glyph: iconFile, run: func() { a.openVaultCard(v) }},
		{title: "files_downloadShort", glyph: iconDownload, run: func() { a.downloadVaultFile(v) }},
		{title: "files_editShort", glyph: iconEdit, run: func() { a.editVaultEntry(v) }},
		{title: "files_moveTo", glyph: iconFolder, run: func() { a.vault.move = vaultMove{open: true, ids: []string{v.ID}} }},
		{title: "moveToTrash", group: "~", glyph: iconTrash, danger: true, run: func() { a.trashVaultEntries([]string{v.ID}) }},
	}
}

// pickVaultFiles opens the OS or browser file picker (showing dotfiles like ~/.ssh and .env)
// and imports the chosen files into group.
func (a *app) pickVaultFiles(group string) {
	if runtime.GOOS == "js" {
		browserPickFiles("", true, func(files []pickedFile) {
			if len(files) == 0 {
				return
			}
			a.do(func() error { a.addVaultBytes(files, group); return nil })
		})
		return
	}
	go func() {
		defer a.guard()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:           locales.FilesUploadFiles(),
			Multiple:        true,
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.do(func() error { a.dropToVault(paths, group); return nil })
	}()
}

// dropToVault reads the given OS file paths asynchronously (skipping directories)
// and adds them to the vault under group.
func (a *app) dropToVault(paths []string, group string) {
	if len(paths) == 0 {
		return
	}
	go func() {
		defer a.guard()
		var picked []pickedFile
		var firstErr error
		for _, p := range paths {
			fi, err := os.Stat(p)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if fi.IsDir() {
				continue
			}
			data, err := readCapped(p, int64(library.MaxVaultFileBytes))
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			picked = append(picked, pickedFile{Name: filepath.Base(p), Data: data})
		}
		a.do(func() error {
			if len(picked) > 0 {
				a.addVaultBytes(picked, group)
			}
			if firstErr != nil {
				a.say(toastErr, firstErr.Error())
			}
			return nil
		})
	}()
}

// addVaultBytes stores picked files into the vault under group and refreshes the view.
func (a *app) addVaultBytes(files []pickedFile, group string) {
	now := a.clock()
	added := 0
	var firstErr error
	for _, f := range files {
		if int64(len(f.Data)) > int64(library.MaxVaultFileBytes) {
			if firstErr == nil {
				firstErr = tooBig(f.Name, int64(len(f.Data)), int64(library.MaxVaultFileBytes))
			}
			continue
		}
		if _, err := a.lib.AddToVault(f.Name, group, f.Data, now); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		added++
	}
	if added > 0 {
		a.loadVault()
		a.say(toastOK, locales.FilesAddedCount(added))
	}
	if firstErr != nil {
		a.say(toastErr, firstErr.Error())
	}
}

// vaultFilePerm returns 0600 for sensitive keys/keystores/env files and 0644 otherwise.
func vaultFilePerm(name string) os.FileMode {
	if vaultIsSensitive(name) {
		return 0o600
	}
	return 0o644
}

// downloadVaultFile saves a single vault entry to disk (with 0600 permissions for
// private keys and keystores) or triggers a browser download on WASM.
func (a *app) downloadVaultFile(v VaultEntry) {
	if runtime.GOOS == "js" {
		go func() {
			defer a.guard()
			data, err := a.lib.ReadVaultData(v.ID)
			if err != nil {
				a.do(func() error { a.fail(err); return nil })
				return
			}
			if err := browserDownload(v.Name, "application/octet-stream", data); err != nil {
				a.do(func() error { a.fail(err); return nil })
			}
		}()
		return
	}
	data, err := a.lib.ReadVaultData(v.ID)
	if err != nil {
		a.fail(err)
		return
	}
	sensitive := vaultIsSensitive(v.Name)
	perm := vaultFilePerm(v.Name)
	go func() {
		defer a.guard()
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:           locales.FilesChooseSaveFile(),
			DefaultPath:     v.Name,
			ShowHiddenFiles: true,
		})
		if err != nil || dest == "" {
			return
		}
		if err := os.WriteFile(dest, data, perm); err != nil {
			a.do(func() error { a.fail(err); return nil })
			return
		}
		if sensitive {
			_ = os.Chmod(dest, 0o600)
		}
		a.do(func() error {
			if sensitive {
				a.say(toastOK, locales.FilesSavedPrivate(filepath.Base(dest)))
			} else {
				a.say(toastOK, locales.FilesSavedTo(filepath.Base(dest)))
			}
			return nil
		})
	}()
}

// downloadVaultFiles saves multiple selected entries into a user-chosen folder.
func (a *app) downloadVaultFiles(ids []string) {
	if len(ids) == 1 {
		if v, ok := a.vaultEntry(ids[0]); ok {
			a.downloadVaultFile(v)
		}
		return
	}
	type item struct {
		name string
		data []byte
	}
	var items []item
	for _, id := range ids {
		v, ok := a.vaultEntry(id)
		if !ok {
			continue
		}
		b, err := a.lib.ReadVaultData(id)
		if err != nil {
			a.fail(err)
			return
		}
		items = append(items, item{name: v.Name, data: b})
	}
	if len(items) == 0 {
		return
	}
	if runtime.GOOS == "js" {
		for _, it := range items {
			_ = browserDownload(it.name, "application/octet-stream", it.data)
		}
		a.say(toastOK, locales.FilesSavedCount(len(items)))
		return
	}
	go func() {
		defer a.guard()
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:             locales.FilesChooseSaveFolder(),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		dir := dirs[0]
		saved := 0
		var firstErr error
		for _, it := range items {
			target := uniqueDiskName(dir, it.name)
			perm := vaultFilePerm(it.name)
			if err := os.WriteFile(target, it.data, perm); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if perm == 0o600 {
				_ = os.Chmod(target, 0o600)
			}
			saved++
		}
		a.do(func() error {
			if saved > 0 {
				a.say(toastOK, locales.FilesSavedCount(saved))
			}
			if firstErr != nil {
				a.fail(firstErr)
			}
			return nil
		})
	}()
}

// uniqueDiskName finds a non-colliding path inside dir for filename base.
func uniqueDiskName(dir, base string) string {
	p := filepath.Join(dir, base)
	if _, err := os.Stat(p); err != nil {
		return p
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; ; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(cand); err != nil {
			return cand
		}
	}
}

// trashVaultEntries moves the given entry IDs to the library trash.
func (a *app) trashVaultEntries(ids []string) {
	if len(ids) == 0 {
		return
	}
	var last *TrashItem
	trashed := 0
	for _, id := range ids {
		it, err := a.lib.TrashVaultEntry(id)
		if err != nil {
			a.fail(err)
			continue
		}
		last = it
		trashed++
		delete(a.pane().filesTable.Selected, id)
	}
	if trashed == 0 {
		return
	}
	a.loadVault()
	a.loadTrash()
	if trashed == 1 && last != nil {
		a.trashed = last
		return
	}
	a.say(toastOK, locales.FilesTrashedCount(trashed))
}

// moveVaultEntries moves the given entry IDs to group ("" for ungrouped).
func (a *app) moveVaultEntries(ids []string, group string) {
	if len(ids) == 0 {
		return
	}
	if err := a.lib.MoveVaultEntries(ids, group); err != nil {
		a.fail(err)
		return
	}
	for _, id := range ids {
		delete(a.pane().filesTable.Selected, id)
	}
	a.loadVault()
	a.say(toastOK, locales.FilesMovedCount(len(ids)))
}

// vaultDialogs renders all open vault modals (inspector, edit, folder edit, move).
func (a *app) vaultDialogs(c *ui.Context) {
	a.vaultCardView(c)
	a.vaultEditView(c)
	a.vaultGroupEditView(c)
	a.vaultMoveView(c)
}

// editVaultEntry opens the metadata edit dialog for entry v.
func (a *app) editVaultEntry(v VaultEntry) {
	v.Tags = slices.Clone(v.Tags)
	a.vault.ed = vaultEdit{open: true, v: v}
}

// vaultEditView renders the modal for renaming and tagging a vault entry.
func (a *app) vaultEditView(c *ui.Context) {
	e := &a.vault.ed
	if !e.open {
		return
	}
	cl := ryugo.From(c).Colors
	ryugo.Dialog(c.Key("vault-edit"), &e.open, ryugo.DialogOptions{Title: locales.FilesEditTitle(), Width: 460, Footer: func() {
		ui.Spacer(c)
		if ryugo.Button(c.Key("vault-edit-ok"), locales.CommonSave(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyVaultEdit()
		}
	}}, func() {
		ui.Column(c).Gap(12).Children(func() {
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColName()}, func() {
				in := a.fieldMenu(ryugo.Input(c.Key("vault-name"), &e.v.Name, ryugo.InputOptions{
					Label: locales.FilesColName(), Placeholder: locales.FilesNamePlaceholder(),
				}), &e.v.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultEdit()
				}
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesGroupLabel()}, func() {
				in := a.fieldMenu(ryugo.Input(c.Key("vault-group"), &e.v.Group, ryugo.InputOptions{
					Label: locales.FilesGroupLabel(), Placeholder: locales.FilesGroupPlaceholder(), PrefixIcon: iconFolder, Clearable: true,
				}), &e.v.Group, fieldOpts{oneLine: true})
				if in.Submitted() {
					a.applyVaultEdit()
				}
			})
			if len(a.vault.groups) > 0 {
				ui.Row(c.Key("vault-groups-pick")).Gap(4).Wrap().Children(func() {
					for _, g := range a.vault.groups {
						opts := ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconFolder}
						if strings.EqualFold(strings.TrimSpace(e.v.Group), g.Name) {
							opts.Color, opts.Variant = cl.Accent, ryugo.Soft
						}
						if ryugo.Button(c.Key("g:"+g.Name), g.Name, opts).Clicked() {
							e.v.Group = g.Name
						}
					}
				})
			}
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(ryugo.Textarea(c.Key("vault-note"), &e.v.Note, ryugo.TextareaOptions{
					Label: locales.FilesColNote(), Placeholder: locales.FilesNotePlaceholder(), Rows: 2, MaxRows: 6,
				}), &e.v.Note, fieldOpts{})
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColTags()}, func() {
				ryugo.TagInput(c.Key("vault-tags"), &e.v.Tags, ryugo.TagInputOptions{
					Label: locales.FilesColTags(), Placeholder: locales.FilesTagsPlaceholder(),
				})
			})
			if e.err != "" {
				ui.Text(c, e.err).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
		})
	})
}

// applyVaultEdit validates and saves the edited entry metadata.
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

// editVaultGroup opens the folder create/edit dialog.
func (a *app) editVaultGroup(g VaultGroup) {
	a.vault.ged = vaultGroupEdit{open: true, was: g.Name, g: g}
}

// vaultGroupEditView renders the create/edit folder modal.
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
				in := a.fieldMenu(ryugo.Input(c.Key("vault-group-name"), &e.g.Name, ryugo.InputOptions{
					Label: locales.FilesGroupLabel(), Placeholder: locales.FilesGroupPlaceholder(), PrefixIcon: iconFolder,
				}), &e.g.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultGroupEdit()
				}
			})
			ryugo.Field(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(ryugo.Textarea(c.Key("vault-group-note"), &e.g.Note, ryugo.TextareaOptions{
					Label: locales.FilesColNote(), Placeholder: locales.FilesGroupNotePlaceholder(), Rows: 2, MaxRows: 6,
				}), &e.g.Note, fieldOpts{})
			})
			if e.err != "" {
				ui.Text(c, e.err).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
		})
	})
}

// applyVaultGroupEdit persists a new or renamed folder and updates the active scope.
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
	pn := a.pane()
	if e.was != "" && pn.filesScope == e.was {
		pn.filesScope = name
	} else if e.was == "" && pn.screen == screenFiles {
		pn.filesScope = name
	}
	*e = vaultGroupEdit{}
	a.loadVault()
}

// askDeleteVaultGroup confirms folder removal before deleting it.
func (a *app) askDeleteVaultGroup(name string) {
	a.ask(locales.FilesDeleteGroup(), locales.FilesDeleteGroupConfirm(name), locales.FilesDeleteGroup(), func() {
		if err := a.lib.DeleteVaultGroup(name); err != nil {
			a.fail(err)
		}
		a.loadVault()
	})
}

// vaultMoveView renders the folder picker modal for moving selected entries.
func (a *app) vaultMoveView(c *ui.Context) {
	m := &a.vault.move
	if !m.open {
		return
	}
	cl := ryugo.From(c).Colors
	ryugo.Dialog(c.Key("vault-move"), &m.open, ryugo.DialogOptions{Title: locales.FilesMoveTitle(), Width: 380}, func() {
		ui.Column(c).Gap(4).Children(func() {
			row := func(key, label, target string, glyph *ui.SVG, col ui.Color) {
				r := ui.Row(c.Key(key)).Height(36).Padding(0, 10).Gap(10).Radius(rad(8)).AlignItems(ui.Center).
					Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
				if r.Hovered() {
					r.Background(cl.Text.Alpha(0.07))
				}
				r.Children(func() {
					ui.Icon(c, glyph).Width(16).Height(16).TextColor(col)
					ui.Text(c, label).FontSize(13.5).FontWeight(540).MaxLines(1)
				})
				if r.Clicked() {
					ids := m.ids
					*m = vaultMove{}
					a.moveVaultEntries(ids, target)
				}
			}
			for _, g := range a.vault.groups {
				row("mv:"+g.Name, g.Name, g.Name, iconFolder, cl.C3)
			}
			row("mv:none", locales.FilesNoGroup(), "", iconFile, cl.Muted)
		})
	})
}
