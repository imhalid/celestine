package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imhalid/celestine/internal/backup"
	"github.com/imhalid/celestine/locales"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lib, err := OpenLibraryIn(st, StoreRoot)
	if err != nil {
		t.Fatal(err)
	}
	c, err := lib.NewCollection("Not")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.NewPage(nil, "Birinci")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SaveText("yedeklenecek metin\n"); err != nil {
		t.Fatal(err)
	}
	return st
}

func touchBackup(t *testing.T, dir string, at time.Time, label string) string {
	t.Helper()
	name := "kitaplik-" + at.Format("20060102-150405")
	if label != "" {
		name += "-" + label
	}
	p := filepath.Join(dir, name+backup.Ext)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// The app: a backup by hand, the daily one once, one before an import, and the notice that says so.
func TestAppBackup(t *testing.T) {
	st := testStore(t)
	lib, _ := OpenLibraryIn(st, StoreRoot)
	a := newApp(lib)
	a.backupDir = filepath.Join(t.TempDir(), "b")
	a.backupBefore("içe aktarma")
	l := backup.List(a.backupDir)
	if len(l) != 1 || l[0].Label != "içe-aktarma" {
		t.Fatalf("before an import: %+v", l)
	}
	a.settings.NoBackup = true
	a.backupBefore("x")
	if len(backup.List(a.backupDir)) != 1 {
		t.Fatal("a backup taken with them off")
	}
	a.settings.NoBackup = false
	a.backupDaily()
	for i := 0; i < 200 && a.backupBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	daily := 0
	for _, b := range backup.List(a.backupDir) {
		if b.Label == "" {
			daily++
		}
	}
	if daily != 1 {
		t.Fatalf("%d daily backups", daily)
	}
	a.backupDaily() // the day's is taken
	time.Sleep(100 * time.Millisecond)
	if n := len(backup.List(a.backupDir)); n != 2 {
		t.Fatalf("a second daily: %d backups", n)
	}
	// the palette: restore lines, naming the backups
	n := 0
	for _, it := range a.commands() {
		if strings.HasPrefix(it.title, "Yedekten geri yükle: ") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d restore commands", n)
	}
}

func TestExportZip(t *testing.T) {
	st := testStore(t)
	lib, _ := OpenLibraryIn(st, StoreRoot)
	a := newApp(lib)
	msg, ok := a.exportZip(st)
	if !ok {
		t.Fatal(msg)
	}
	zp := strings.TrimPrefix(msg, locales.CommonSavedTo(""))
	defer os.Remove(zp)
	fi, err := os.Stat(zp)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("zip: %v", err)
	}
	if left, _ := filepath.Glob(strings.TrimSuffix(zp, ".zip")); len(left) != 0 {
		t.Fatal("the folder is left")
	}
}

// TestRestoreSaid: what a restore did, or why it could not, is said in the app's words: the backup put in place and
// the file kept, a backup that does not open, one that is not a library.
func TestRestoreSaid(t *testing.T) {
	st := testStore(t)
	cfg := filepath.Join(t.TempDir(), "backups")
	path, err := backup.Take(st, cfg, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	file := st.File
	st.Close()
	if msg, err := applyRestore(cfg, file, time.Now()); msg != "" || err != nil {
		t.Fatalf("nothing planned: %q %v", msg, err)
	}
	if err := backup.PlanRestore(cfg, path); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	msg, err := applyRestore(cfg, file, now)
	if want := locales.BackupRestored(filepath.Base(path), filepath.Base(file)+".onceki-20261107-100000"); err != nil || msg != want {
		t.Fatalf("%q %v, want %q", msg, err, want)
	}
	fresh := filepath.Join(t.TempDir(), "fresh.db")
	if err := backup.PlanRestore(cfg, path); err != nil {
		t.Fatal(err)
	}
	if msg, err := applyRestore(cfg, fresh, now); err != nil || msg != locales.BackupRestored(filepath.Base(path), locales.CommonNone()) {
		t.Fatalf("fresh restore msg: %q %v", msg, err)
	}

	cause := errors.New("why")
	for _, c := range []struct {
		err  error
		want string
	}{
		{&backup.RestoreError{Kind: backup.ErrOpen}, locales.BackupErrOpen()},
		{&backup.RestoreError{Kind: backup.ErrOpen, Err: cause}, locales.BackupErrOpen() + ": why"},
		{&backup.RestoreError{Kind: backup.ErrNotLibrary, Err: cause}, locales.BackupErrNotLibrary() + ": why"},
		{cause, "why"},
	} {
		if got := backupErrText(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
