package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/backup"
	"github.com/imhalid/celestine/internal/updater"
	"github.com/imhalid/celestine/locales"
)

// What a setting's row cannot hold is on the cross too, as on the PS3 (#698): a button is a row that does it in
// place, a list is a folder, and what is typed, a server, a typeface searched for, is on a band of glass opened from
// its row (crossdialog.go), the cross waiting under it. There is no screen of the settings apart; the account has its
// own (accountscreen.go).

// settingBand is the band open over the cross, or closing: its key (settingBandOf), and whether it is open.
type settingBand struct {
	open bool
	key  string
}

// settingBandOf is the band key's title, its words' width, and what is in it. ok is false for a key there is none of.
func (a *app) settingBandOf(key string) (title string, width float32, body func(c *ui.Context), ok bool) {
	switch key {
	case "typefaces":
		return locales.FontsSearchTypefaces(), 640, a.settingsFonts, true
	case "taskTags":
		return msg("tasks_tagStatuses"), 620, a.settingsTaskTags, true
	case "spell":
		return locales.CrossSpellModel(), 560, a.settingsSpell, true
	case "mcp":
		return locales.CrossConnectAgent(), 640, a.settingsMCP, true
	}
	return "", 0, nil, false
}

// openBand opens the band of key over the cross.
func (a *app) openBand(key string) {
	if _, _, _, ok := a.settingBandOf(key); ok {
		a.sband = settingBand{open: true, key: key}
	}
}

// bandRow is the row of the cross that opens the band of key.
func (a *app) bandRow(key, sub string, glyph *ui.SVG) crossItem {
	title, _, _, _ := a.settingBandOf(key)
	return crossItem{key: "band:" + key, label: title, sub: sub, glyph: glyph, open: func() { a.openBand(key) }}
}

// settingBandView is the band open over the cross, its controls in the dark as the band is.
func (a *app) settingBandView(c *ui.Context) {
	title, width, body, ok := a.settingBandOf(a.sband.key)
	if !ok {
		return
	}
	a.xmbDialog(c, &a.sband.open, ryugo.DialogOptions{Title: title, Width: width}, func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() { body(c) })
	})
}

// crossSettingMore are the rows after section tab's settings: what a setting's row cannot hold.
func (a *app) crossSettingMore(tab int) []crossItem {
	has := func(name string) bool {
		for _, d := range settingDefs() {
			if d.name == name {
				return true
			}
		}
		return false
	}
	switch tab {
	case tabGeneral:
		return []crossItem{{key: "welcome-again", label: locales.SettingsWelcomeScreen(), sub: locales.CrossWelcomeAgain(),
			glyph: iconSparkle, act: a.welcomeAgain}}
	case tabAppearance:
		return []crossItem{a.bandRow("typefaces", "", iconType)}
	case tabEditor:
		out := []crossItem{a.bandRow("taskTags", "", iconTask)}
		if runtime.GOOS != "js" && has("spell_title") {
			out = append(out, a.bandRow("spell", "", iconSpell))
		}
		return out
	case tabLibrary:
		return a.crossLibraryRows()
	case tabSync:
		sub := a.settings.AccountUser
		if sub == "" {
			sub = locales.CrossSignedOut()
		}
		return []crossItem{{key: "account", label: locales.AccountAccount(), sub: sub, glyph: iconUser, act: a.openAccount}}
	case tabAdvanced:
		var out []crossItem
		if has("common_mcpServer") && (a.settings.MCP || a.mcpServer != nil) {
			out = append(out, a.bandRow("mcp", a.mcpURL(), iconPlug))
		}
		return append(out, a.crossUpdateRow())
	}
	return nil
}

// crossUpdateRow is the version's row: how it stands under it, and Return asks for a new one, shows the one found,
// or, in a build made by hand, opens the releases' page.
func (a *app) crossUpdateRow() crossItem {
	it := crossItem{key: "update-check", label: locales.UpdateCheckNow(), glyph: iconUpdate, act: func() { a.checkUpdate(true) }}
	switch {
	case a.updateURLOf() == "":
		it.label, it.sub, it.act = locales.UpdateReleases(), locales.UpdateLocalBuild(shownVersion(version)), func() { a.shellOpenSoon(updater.ReleasesPage, false) }
	case a.updRel != nil:
		it.label, it.sub = locales.UpdateShowNew(), locales.UpdateStatusAvailable(shownVersion(version), shownVersion(a.updRel.Version))
		it.act = func() { a.updNotes, a.updOpen = false, true }
	case a.updErr != "":
		it.sub = locales.UpdateStatusFailed(shownVersion(version), a.updErr)
	case a.settings.UpdateAt > 0:
		it.sub = locales.UpdateStatusChecked(shownVersion(version), dateTime(time.Unix(a.settings.UpdateAt, 0), false))
	default:
		it.sub = locales.UpdateStatus(shownVersion(version))
	}
	return it
}

// crossLibraryRows are the library's rows after its settings: where it is, an import, the exports, and the backups,
// a backup by hand, their folder, and the backups themselves in a folder, each to restore or to delete.
func (a *app) crossLibraryRows() []crossItem {
	copyMenu := func(path string) func() []menuItem {
		return func() []menuItem {
			return []menuItem{{title: locales.CommonCopy(), glyph: iconCopy, run: func() { a.copyText(path) }}}
		}
	}
	store, inFile := a.lib.FS.(*Store)
	if !inFile { // a folder of plain files: where it is, and the settings' file
		return []crossItem{{key: "library-folder", label: msg("libraryFolder"), sub: a.lib.Root, glyph: iconLibrary,
			act: func() { a.shellOpenSoon(a.lib.Root, false) }, menu: copyMenu(a.lib.Root)},
			{key: "settings-file", label: msg("settingsFile"), sub: a.settingsFile, glyph: iconFile,
				act: func() { a.shellOpenSoon(a.settingsFile, true) }, menu: copyMenu(a.settingsFile)}}
	}
	note := func(n *string, def string) string {
		if *n != "" {
			return *n
		}
		return def
	}
	importRow := crossItem{key: "import-md", label: locales.BackupImportMarkdownFolder(), sub: note(&a.importNote, msg("anObsidianVaultOrAFolder")),
		glyph: iconDownload, act: a.pickImportFolder}
	zipRow := crossItem{key: "export-zip", label: locales.SettingsMarkdownAsZip(), sub: locales.SettingsTheSameAsSingle(), glyph: iconArchive,
		act: func() {
			n, ok := a.exportZip(store)
			a.exportNote = n
			a.say(map[bool]toastKind{true: toastOK, false: toastErr}[ok], n)
		}}
	if runtime.GOOS == "js" {
		return []crossItem{importRow, zipRow}
	}
	dir := a.backupDirOf()
	out := []crossItem{
		// where it is, not its file's name, which says nothing to a user (#408)
		{key: "library-folder", label: msg("libraryFolder"), sub: filepath.Dir(store.File), glyph: iconLibrary,
			act: func() { a.shellOpenSoon(store.File, true) }, menu: copyMenu(filepath.Dir(store.File))},
		importRow,
		{key: "export-md", label: locales.SettingsExportAsMarkdown(), sub: note(&a.exportNote, msg("asAFolderOfPlainMd")), glyph: iconExport,
			act: func() {
				a.exportNote = locales.CommonExporting()
				a.exportLibrarySoon(store, func(n string, ok bool) {
					a.exportNote = n
					a.say(map[bool]toastKind{true: toastOK, false: toastErr}[ok], n)
				})
			}},
		zipRow,
		{key: "backup-now", label: locales.CommonBackUpNow(), glyph: iconBackupDay, act: func() {
			if a.backupBusy.Load() || a.clock().Before(a.bk.handAt.Add(backupRest)) {
				return
			}
			a.bk.handAt = a.clock()
			a.backupNow("elle", false)
		}},
		{key: "backup-folder", label: locales.BackupBackupFolder(), sub: dir, glyph: iconFolder,
			act: func() { os.MkdirAll(dir, 0o700); a.shellOpenSoon(dir, false) }, menu: copyMenu(dir)},
	}
	if list := backup.List(dir); len(list) > 0 {
		out = append(out, crossItem{key: "backups", label: locales.BackupBackups(), sub: locales.CrossBackupCount(len(list)), glyph: iconArchive,
			kids: func() []crossItem { return a.crossBackups(list) }})
	}
	return out
}

// crossBackups are the backups' rows, the last first: when, what it was taken for and how big it is, and its
// options, to restore it or to delete it.
func (a *app) crossBackups(list []backup.Backup) []crossItem {
	out := make([]crossItem, 0, len(list))
	for _, b := range list {
		what := locales.CommonDaily()
		if b.Label != "" {
			what = backupKind(b.Label)
		}
		out = append(out, crossItem{key: "backup:" + b.Path, label: dateTime(b.At, true), sub: what + " · " + fmt.Sprintf("%.1f MB", float64(b.Size)/1e6),
			glyph: iconArchive, menu: func() []menuItem {
				return []menuItem{
					{title: locales.CommonRestore(), glyph: iconRestore, run: func() { a.restoreFrom(b) }},
					{title: locales.CommonDelete(), glyph: iconTrash, danger: true, run: func() {
						a.ask(locales.CrossDeleteBackup(dateTime(b.At, false)), "", locales.CommonDelete(), func() { a.deleteBackup(b) })
					}},
				}
			}})
	}
	return out
}
