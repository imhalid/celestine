package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/internal/wallpaper"
)

// The toasts' light and the cross's wave are off in the tests: the CPU renderer would run their shaders on every
// frame (toast.go, crosswave.go).
func init() { toastShaders, crossShaders, soundsMuted = false, false, true }

// pageMarkdown is the text as plain lines, as the tests compare it.
func (a *app) pageMarkdown(p *Page, t richtext.Text) string { return bodyMarkdown(t) }

// writePageFile writes a page file by hand, as another process would.
func writePageFile(t testing.TB, path string, meta map[string]string, md string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, JoinPage(meta, encodeBody(importMarkdown(md))), 0o644); err != nil {
		t.Fatal(err)
	}
}

// crossTo shows the cross's column of category cat, in the folders named by folders, each a row's label opened in
// turn: the way to a collection or a page, as a hand would go, now that the cross is the app's only tree (#698).
func crossTo(t *testing.T, a *app, tt *ui.Tester, cat string, folders ...string) {
	t.Helper()
	a.goHome()
	cs := &a.pane().crossState
	cs.crossCat, cs.crossFolders = cat, nil
	tt.Frame() // what changed outside a frame is drawn only once a frame is asked for
	tt.Advance(300 * time.Millisecond)
	for _, name := range folders {
		crossOpen(t, a, tt, name)
	}
}

// crossOpen opens the cross's row named name: a click chooses it, and a click on it chosen opens it.
func crossOpen(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	n := len(a.pane().crossFolders)
	for range 2 {
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(800 * time.Millisecond) // the rows settled: a row going over the bar rides a spring of 620 ms (crossRowCross)
		if !a.atHome(a.pane()) || len(a.pane().crossFolders) != n {
			return
		}
	}
	t.Fatalf("the row %q did not open", name)
}

// offWave chooses the desktop's wallpaper as the window's ground in place of the wave, none of it to be found: the
// look then follows the theme chosen and the screens have their cards, what a test of those looks at (#698).
func offWave(t *testing.T, a *app) {
	t.Helper()
	find := wallFind
	wallFind = func(bool) (wallpaper.Source, error) { return wallpaper.Source{}, errors.New("no wallpaper in a test") }
	t.Cleanup(func() { wallFind = find })
	a.settings.WallpaperFrame = true
	if a.onWave() {
		t.Fatal("still on the wave: the window has no frame")
	}
}

// crossOptions are the words of the options open on the cross's panel at the right, nil with none (#698).
func crossOptions(a *app) []string {
	pk := a.pane().crossPick
	if pk == nil {
		return nil
	}
	var out []string
	for _, o := range pk.opts {
		out = append(out, o.label)
	}
	return out
}

// crossChoose chooses the cross's row named name, by a click unless it is chosen already: a click on a chosen row
// does what it does.
func crossChoose(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	for range 2 {
		if a.pane().crossChosen == name {
			return
		}
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
	}
	t.Fatalf("the row %q was not chosen: %q is", name, a.pane().crossChosen)
}

// crossAct does what the cross's row named name does in place (a task ticked off): chosen, then a click on it.
func crossAct(t *testing.T, a *app, tt *ui.Tester, name string) {
	t.Helper()
	crossChoose(t, a, tt, name)
	if err := tt.Click(name); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
}

// crossChooseKey chooses the row of key among rows, the column open on the cross, as ↓ would come to it: a row far
// down a column is drawn only once it is near the one chosen, where a click can reach it.
func crossChooseKey(t *testing.T, a *app, tt *ui.Tester, rows []crossItem, key string) {
	t.Helper()
	cs := &a.pane().crossState
	if cs.crossRows == nil {
		cs.crossRows = map[string]int{}
	}
	for i, it := range rows {
		if it.key == key {
			cs.crossRows[strings.Join(append([]string{cs.crossCat}, cs.crossFolders...), "/")] = i
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			return
		}
	}
	t.Fatalf("no row %q", key)
}

// settingBands are the keys of the settings' bands over the cross (settingBandOf), what a setting's row cannot hold,
// and "account", the account's screen (accountscreen.go).
var settingBands = []string{"typefaces", "taskTags", "spell", "account", "mcp"}

// showBand opens the band of key over the settings on the cross, or the account's screen for "account", and draws
// it: what changed outside a frame is drawn only once a frame is asked for.
func showBand(a *app, tt *ui.Tester, key string) {
	if key == "account" {
		a.openAccount()
	} else {
		a.toggleSettings()
		a.openBand(key)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
}
