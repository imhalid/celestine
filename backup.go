package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/backup"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The app's side of the backups of the library's file (internal/backup, #696): taking them when they are due and
// before the big operations, saying what they did in the app's words, the restore planned from the palette, and
// their section of the settings. A backup can be looked at in a window of its own (backupview.go), and deleted.

// store is the library's file, or nil for a library of plain files.
func (a *app) store() *Store {
	s, _ := a.lib.FS.(*Store)
	return s
}

// backupDirOf is where this app's backups are: the config folder's, unless a test has its own.
func (a *app) backupDirOf() string {
	if a.backupDir != "" {
		return a.backupDir
	}
	return backup.Dir()
}

// backupNow takes a backup in the background and says it did; label says what it is for.
func (a *app) backupNow(label string, quiet bool) {
	s := a.store()
	dir := a.backupDirOf()
	if s == nil || dir == "" {
		if !quiet {
			a.say(toastInfo, locales.ThisLibraryIsMadeOfPlain())
		}
		return
	}
	a.flush()
	if a.backupBusy.Swap(true) {
		return
	}
	go func() {
		defer a.guard()
		defer a.backupBusy.Store(false)
		path, err := backup.Take(s, dir, label, time.Now())
		backup.Prune(dir, time.Now())
		a.do(func() error {
			switch {
			case err != nil:
				a.say(toastErr, locales.BackupBackupFailed(err.Error()))
			case !quiet:
				a.say(toastOK, locales.BackupBackedUp(filepath.Base(path)))
			}
			return nil
		})
	}()
}

// backupDaily takes the backup of the schedule - the day's, the week's or the month's - if none was, a moment after
// the start.
func (a *app) backupDaily() {
	if a.settings.NoBackup || a.store() == nil {
		return
	}
	if backup.Due(a.backupDirOf(), time.Now(), a.settings.BackupEvery) {
		a.backupNow("", true)
	}
}

// backupBefore takes a backup before an operation that changes much, and waits for it: the operation
// comes after.
func (a *app) backupBefore(what string) {
	s := a.store()
	dir := a.backupDirOf()
	if s == nil || dir == "" || a.settings.NoBackup {
		return
	}
	a.flush()
	if _, err := backup.Take(s, dir, what, time.Now()); err == nil {
		backup.Prune(dir, time.Now())
	}
}

// restoreFrom plans the restore of a backup, and says what will happen.
func (a *app) restoreFrom(b backup.Backup) {
	if err := backup.PlanRestore(a.backupDirOf(), b.Path); err != nil {
		a.say(toastErr, locales.BackupRestoreFailed(backupErrText(err)))
		return
	}
	a.say(toastInfo, locales.BackupRestoreOnRestart(dateTime(b.At, false)))
}

// applyRestore, before the library is opened, puts the backup planned in the place of the library's file
// (backup.ApplyRestore) and says what it did in the app's words, or "" when nothing was planned.
func applyRestore(dir, file string, now time.Time) (string, error) {
	r, err := backup.ApplyRestore(dir, file, now)
	if err != nil {
		return "", errors.New(backupErrText(err))
	}
	if r == nil {
		return "", nil
	}
	kept := r.Kept
	if kept == "" {
		kept = locales.CommonNone()
	}
	return locales.BackupRestored(r.From, kept), nil
}

// backupErrText says an error of the backups in the app's words: why a backup could not be put in place, then what
// the system said, if it said anything.
func backupErrText(err error) string {
	var re *backup.RestoreError
	if !errors.As(err, &re) {
		return err.Error()
	}
	msg := locales.BackupErrOpen()
	if re.Kind == backup.ErrNotLibrary {
		msg = locales.BackupErrNotLibrary()
	}
	if re.Err != nil {
		msg += ": " + re.Err.Error()
	}
	return msg
}

// exportZip writes the library as Markdown files and zips them, next to its file (or downloads the zip in a browser).
func (a *app) exportZip(store *Store) (string, bool) {
	a.flush()
	if runtime.GOOS == "js" {
		var buf bytes.Buffer
		if err := a.lib.PlanExport().WriteZip(&buf); err != nil {
			return locales.CommonDidntWork(err.Error()), false
		}
		name := "celestine-" + a.clock().Format("20060102-150405") + ".zip"
		if err := browserDownload(name, "application/zip", buf.Bytes()); err != nil {
			return locales.CommonDidntWork(err.Error()), false
		}
		return locales.CommonSavedTo(name), true
	}
	dir := filepath.Join(filepath.Dir(store.File), "kitaplik-md-"+time.Now().Format("20060102-150405"))
	if err := a.lib.ExportMarkdown(dir); err != nil {
		os.RemoveAll(dir)
		return locales.CommonDidntWork(err.Error()), false
	}
	zipPath := dir + ".zip"
	err := backup.ZipDir(dir, zipPath)
	os.RemoveAll(dir)
	if err != nil {
		os.Remove(zipPath)
		return locales.CommonDidntWork(err.Error()), false
	}
	return locales.CommonSavedTo(zipPath), true
}

// backupUI is the backups' settings as they are used: when the last one by hand was taken, and the one whose delete was
// asked, for a moment.
type backupUI struct {
	handAt time.Time
	del    string
	delAt  time.Time
}

// backupRest is how long Back up now rests after a backup: one a second is no use (#409).
const backupRest = 60 * time.Second

// backupConfirm is how long a delete asked waits for its second click.
const backupConfirm = 4 * time.Second

// settingsBackup is the settings' group of the backups: on or off and how often, the folder and a backup by hand,
// and the list, each to look at, restore or delete.
func (a *app) settingsBackup(c *ui.Context) {
	cl := ryugo.From(c).Colors
	dir := a.backupDirOf()
	on := !a.settings.NoBackup
	every := a.settings.BackupEvery
	list := backup.List(dir)
	now := c.Now()
	settingGroup(c, "set-backup",
		func() {
			settingRow(c, locales.CommonDailyBackup(), locales.BackupACompressedCopyLibrary(), func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					if on {
						opts := []ryugo.Option[string]{{Value: "", Label: locales.BackupEveryDay()}, {Value: "week", Label: locales.BackupEveryWeek()},
							{Value: "month", Label: locales.BackupEveryMonth()}}
						ryugo.Select(c.Key("set-backup-every"), &every, opts, ryugo.SelectOptions{Label: locales.BackupEvery(), Size: ryugo.Sm}).Width(140)
					}
					ryugo.Switch(c.Key("set-backup-on"), &on, ryugo.SwitchOptions{}).Label(locales.CommonDailyBackup())
				})
			})
		},
		func() {
			settingRow(c, locales.BackupBackupFolder(), dir, func() {
				// the folder, to open or to copy where it is (#497)
				if ryugo.Button(c.Key("backup-open"), locales.CommonOpen(), ryugo.ButtonOptions{Size: ryugo.Sm, Variant: ryugo.Soft}).Clicked() {
					os.MkdirAll(dir, 0o700)
					a.shellOpenSoon(dir, false)
				}
				ryugo.CopyButton(c.Key("backup-copy"), dir, ryugo.CopyOptions{Label: locales.CommonCopyLabel(locales.BackupBackupFolder())})
				rest := a.bk.handAt.Add(backupRest).Sub(now)
				b := ryugo.Button(c.Key("backup-now"), locales.CommonBackUpNow(), ryugo.ButtonOptions{Size: ryugo.Sm})
				if rest > 0 || a.backupBusy.Load() { // resting after one: it comes back by itself
					b.Disabled(true)
					c.After(max(rest, 100*time.Millisecond))
				} else if b.Clicked() {
					a.bk.handAt = now
					a.backupNow("elle", false)
				}
			})
		})
	if on != !a.settings.NoBackup {
		a.settings.NoBackup = !on
		a.saveSettings()
	}
	if every != a.settings.BackupEvery {
		a.settings.BackupEvery = every
		a.saveSettings()
	}
	if len(list) == 0 {
		return
	}
	if a.bk.del != "" && now.Sub(a.bk.delAt) >= backupConfirm { // not clicked again: not deleted
		a.bk.del = ""
	}
	rows := []func(){}
	for i, b := range list {
		if i >= 12 {
			break
		}
		rows = append(rows, func() {
			what := locales.CommonDaily()
			if b.Label != "" {
				what = backupKind(b.Label) // what it was taken for, as the file names it: elle, içe-aktarma
			}
			settingRow(c, dateTime(b.At, true), what+" · "+fmt.Sprintf("%.1f MB", float64(b.Size)/1e6), func() {
				ui.Row(c).Gap(6).Children(func() {
					if ryugo.Button(c.Key("restore:"+b.Path), locales.CommonRestore(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
						a.restoreFrom(b)
					}
					asked := a.bk.del == b.Path
					label, opts := locales.CommonDelete(), ryugo.ButtonOptions{Size: ryugo.Sm}
					if asked { // the second click deletes: a file gone is gone
						label, opts.Color, opts.Variant = locales.BackupDeleteSure(), cl.Up, ryugo.Solid
						c.After(a.bk.delAt.Add(backupConfirm).Sub(now))
					}
					if ryugo.Button(c.Key("delete:"+b.Path), label, opts).Clicked() {
						if asked {
							a.deleteBackup(b)
						} else {
							a.bk.del, a.bk.delAt = b.Path, now
						}
					}
				})
			})
		})
	}
	ui.Text(c, locales.BackupBackups()).FontSize(13).FontWeight(620).TextColor(cl.Muted)
	settingGroup(c, "set-backups", rows...)
}

// deleteBackup removes a backup's file, and says so.
func (a *app) deleteBackup(b backup.Backup) {
	a.bk.del = ""
	if err := os.Remove(b.Path); err != nil {
		a.say(toastErr, locales.CommonDidntWork(err.Error()))
		return
	}
	a.say(toastOK, locales.BackupDeleted(dateTime(b.At, false)))
}

// backupKind is what a backup was taken for, as its file's name says it (backupNow, backupBefore: elle,
// içe-aktarma, güncelleme, senkron), in the window's language; a backup taken each day has none.
func backupKind(label string) string {
	switch strings.ReplaceAll(label, "-", " ") {
	case "", "günlük":
		return locales.BackupKindDaily()
	case "elle":
		return msg("byHand")
	case "içe aktarma":
		return msg("beforeAnImport")
	case "güncelleme":
		return msg("beforeAnUpdate")
	case "geri yükleme":
		return msg("beforeARestore")
	case "senkron":
		return locales.BackupKindSync()
	}
	return label
}
