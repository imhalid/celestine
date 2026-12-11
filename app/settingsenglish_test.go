package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/backup"
	"github.com/imhalid/celestine/locales"
)

// In English the settings' Library on the cross, of a one-file library with backups of each kind, has no Turkish
// left: its rows, their notes and options, the backups' kinds; and the cross's own words are English too (#285).
func TestLibrarySettingsInEnglish(t *testing.T) {
	withLang(t, "en")
	tmp := t.TempDir()
	prevCfg := backup.UserConfigDir
	backup.UserConfigDir = func() (string, error) { return tmp, nil }
	t.Cleanup(func() { backup.UserConfigDir = prevCfg }) // the backups are written here, not among the computer's
	st, _ := storeAt(t)
	lib, _ := OpenLibraryIn(st, StoreRoot)
	seed(lib)
	for i, label := range []string{"", "elle", "içe aktarma"} {
		if _, err := backup.Take(st, backup.Dir(), label, time.Date(2026, 11, 9, 10, i, 0, 0, time.Local)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(backup.List(backup.Dir())); n != 3 || filepath.Dir(backup.List(backup.Dir())[0].Path) != backup.Dir() {
		t.Fatalf("%d backups", n)
	}
	a := newApp(lib)
	tt := ui.NewTester(a.view, 1200, 1100)
	tt.Advance(300 * time.Millisecond)
	a.openSettingsAt(tabLibrary)
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	if !tt.HasText(locales.CommonBackUpNow()) {
		t.Fatalf("not the Library's folder: %q", tt.Texts())
	}
	// what the Library's rows say, its backups' folder's and their options too
	var texts []string
	var add func(items []crossItem)
	add = func(items []crossItem) {
		for _, it := range items {
			texts = append(texts, it.label, it.sub)
			if it.menu != nil {
				for _, m := range it.menu() {
					texts = append(texts, m.title)
				}
			}
			if it.kids != nil {
				add(it.kids())
			}
		}
	}
	add(a.crossSettingRows(tabLibrary))
	turkish := regexp.MustCompile(`[çğıöşüÇĞİÖŞÜ]`)
	for _, s := range texts {
		if turkish.MatchString(s) {
			t.Errorf("Turkish in the Library: %q", s)
		}
	}
	for _, want := range []string{locales.SettingsMarkdownAsZip(), locales.CommonBackUpNow(), locales.CommonRestore(), locales.BackupBackups(), backupKind("elle") + " · ", backupKind("içe-aktarma") + " · ", backupKind("") + " · "} {
		found := false
		for _, s := range texts {
			found = found || s == want || len(s) > len(want) && s[:len(want)] == want
		}
		if !found {
			t.Errorf("no %q in the Library", want)
		}
	}
	if !slices.Contains(tt.Texts(), "Settings") {
		t.Errorf("no %q on the cross", "Settings")
	}
}
