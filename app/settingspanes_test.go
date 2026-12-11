package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/backup"
	"github.com/imhalid/celestine/locales"
)

// TestSyncFolderPicker: the folder mode of the sync has a button that opens the system's folder picker (#406).
func TestSyncFolderPicker(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	a.settings.SyncMode = "dir"
	showBand(a, tt, "account")
	if !tt.HasText(locales.BackupChooseFolder()) {
		t.Fatalf("no picker: %v", tt.Texts())
	}
}

// TestBackupNowRests: Back up now, a row of the settings' Library on the cross, rests after a backup (#409); the
// backups' delete is TestCrossBackups'.
func TestBackupNowRests(t *testing.T) {
	st := testStore(t)
	lib, _ := OpenLibraryIn(st, StoreRoot)
	a := newApp(lib)
	a.backupDir = filepath.Join(t.TempDir(), "b")
	tt := ui.NewTester(a.view, 1200, 800)
	a.openSettingsAt(tabLibrary)
	crossChooseKey(t, a, tt, a.crossSettingRows(tabLibrary), "backup-now")
	crossAct(t, a, tt, locales.CommonBackUpNow())
	at := a.bk.handAt
	for i := 0; i < 200 && a.backupBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	tt.Click(locales.CommonBackUpNow()) // resting: nothing
	tt.Advance(300 * time.Millisecond)
	if at.IsZero() || a.bk.handAt != at {
		t.Fatalf("the row did not rest: %v %v", at, a.bk.handAt)
	}
	if n := len(backup.List(a.backupDir)); n != 1 {
		t.Fatalf("%d backups", n)
	}
}
