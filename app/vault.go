package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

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

// vaultState holds the loaded vault data and active dialogs on app.
type vaultState struct {
	entries []VaultEntry
	groups  []VaultGroup
	loaded  bool
	card    vaultCard
	ed      vaultEdit
	ged     vaultGroupEdit
	move    vaultMove
	strand  strandWheel // the wheel over the files' strand (vault3d.go)
	look    strandLook  // the strand's motions between frames (vault3d.go)
	// the pictures' own colors, by their ids, and those asked for, as their files were (vaulthue.go)
	hues     map[string]pictureHue
	hueAsked map[string]time.Time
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

// loadVault reloads entries and groups from the library, and closes the card of a file no longer there.
func (a *app) loadVault() {
	v := &a.vault
	v.entries, v.groups, v.loaded = a.lib.Vault(), a.lib.VaultGroups(), true
	has := func(id string) bool {
		return slices.ContainsFunc(v.entries, func(e VaultEntry) bool { return e.ID == id })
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

// openFiles shows the files in the active pane: the cross, at their category (crosslists.go).
func (a *app) openFiles() { a.openFilesIn(a.pane()) }

func (a *app) openFilesIn(pn *paneState) { a.crossShow(pn, "files") }

// vaultIsKeyEntry reports whether v belongs in the "Keys & secrets" smart view.
func vaultIsKeyEntry(v VaultEntry) bool {
	return vaultKindOf(v.Name) == kindKey || vaultIsSensitive(v.Name)
}

// vaultTagPills renders an entry's tags as small badges of the PS3's glass (#698).
func vaultTagPills(c *ui.Context, tags []string) {
	ui.Row(c.Key("tags")).Gap(4).AlignItems(ui.Center).MinWidth(0).Clip().Children(func() {
		for _, tag := range tags {
			xmbBadge(c.Key("tag:"+tag), tag, crossInk).Shrink(0)
		}
	})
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
	a.xmbDialog(c.Key("vault-edit"), &e.open, ryugo.DialogOptions{Title: locales.FilesEditTitle(), Width: 460, Footer: func() {
		ui.Spacer(c)
		if xmbButton(c.Key("vault-edit-ok"), locales.CommonSave(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyVaultEdit()
		}
	}}, func() {
		ui.Column(c).Gap(12).Children(func() {
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesColName()}, func() {
				in := a.fieldMenu(xmbInput(c.Key("vault-name"), &e.v.Name, ryugo.InputOptions{
					Label: locales.FilesColName(), Placeholder: locales.FilesNamePlaceholder(),
				}), &e.v.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultEdit()
				}
			})
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesGroupLabel()}, func() {
				in := a.fieldMenu(xmbInput(c.Key("vault-group"), &e.v.Group, ryugo.InputOptions{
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
						if xmbButton(c.Key("g:"+g.Name), g.Name, opts).Clicked() {
							e.v.Group = g.Name
						}
					}
				})
			}
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(xmbTextarea(c.Key("vault-note"), &e.v.Note, ryugo.TextareaOptions{
					Label: locales.FilesColNote(), Placeholder: locales.FilesNotePlaceholder(), Rows: 2, MaxRows: 6,
				}), &e.v.Note, fieldOpts{})
			})
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesColTags()}, func() {
				xmbTagInput(c.Key("vault-tags"), &e.v.Tags, ryugo.TagInputOptions{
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
	a.xmbDialog(c.Key("vault-group-edit"), &e.open, ryugo.DialogOptions{Title: title, Width: 440, Footer: func() {
		if e.was != "" && xmbButton(c.Key("vault-group-delete"), locales.FilesDeleteGroup(), ryugo.ButtonOptions{Icon: iconTrash, Size: ryugo.Sm, Color: cl.Up}).Clicked() {
			was := e.was
			*e = vaultGroupEdit{}
			a.askDeleteVaultGroup(was)
			return
		}
		ui.Spacer(c)
		if xmbButton(c.Key("vault-group-ok"), locales.CommonSave(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyVaultGroupEdit()
		}
	}}, func() {
		ui.Column(c).Gap(12).Children(func() {
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesColName()}, func() {
				in := a.fieldMenu(xmbInput(c.Key("vault-group-name"), &e.g.Name, ryugo.InputOptions{
					Label: locales.FilesGroupLabel(), Placeholder: locales.FilesGroupPlaceholder(), PrefixIcon: iconFolder,
				}), &e.g.Name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyVaultGroupEdit()
				}
			})
			xmbField(c, ryugo.FieldOptions{Label: locales.FilesColNote()}, func() {
				a.fieldMenu(xmbTextarea(c.Key("vault-group-note"), &e.g.Note, ryugo.TextareaOptions{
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
	if pn := a.pane(); e.was != "" { // a folder renamed stays open on the cross
		for i, k := range pn.crossFolders {
			if k == "files:group:"+e.was {
				pn.crossFolders[i] = "files:group:" + name
			}
		}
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
	a.xmbDialog(c.Key("vault-move"), &m.open, ryugo.DialogOptions{Title: locales.FilesMoveTitle(), Width: 380}, func() {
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
