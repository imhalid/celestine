package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/internal/updater"
	"github.com/imhalid/celestine/locales"
)

// The check: off, not due, snoozed - nothing is asked; forced - it is; a found release opens the dialog, or waits when quiet.
func TestCheckUpdateSettings(t *testing.T) {
	priv, pub := testKey(t)
	srv, _ := releaseServer(t, priv, "v9.0.0", []byte("x"), nil)
	old := version
	version = "v1.0.0"
	defer func() { version = old }()
	a, tt := newTestApp(t, "x\n")
	a.updKey = pub
	a.settings.UpdateURL = srv.URL + "/update.json"
	wait := func() {
		for i := 0; i < 300 && a.updBusy.Load(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(30 * time.Millisecond)
		tt.Frame()
	}
	a.settings.UpdateOff = true
	a.checkUpdate(false)
	wait()
	if a.updRel != nil {
		t.Fatal("asked with the check off")
	}
	a.settings.UpdateOff = false
	a.settings.UpdateSnooze = time.Now().Add(time.Hour).Unix()
	a.checkUpdate(false)
	wait()
	if a.updRel != nil {
		t.Fatal("asked while snoozed")
	}
	a.settings.UpdateSnooze = 0
	a.settings.UpdateAt = time.Now().Unix()
	a.checkUpdate(false)
	wait()
	if a.updRel != nil {
		t.Fatal("asked again within the day")
	}
	a.settings.UpdateAt = 0
	a.settings.UpdateQuiet = true
	a.checkUpdate(false)
	wait()
	if a.updRel == nil || a.updOpen {
		t.Fatalf("quiet: release %v open %v", a.updRel, a.updOpen)
	}
	a.updRel = nil
	a.settings.UpdateQuiet = false
	a.settings.UpdateAt = 0
	a.checkUpdate(false)
	wait()
	if a.updRel == nil || !a.updOpen {
		t.Fatalf("not found: %v open %v", a.updRel, a.updOpen)
	}
	a.updState = updIdle
	a.settings.UpdateSkip = "v9.0.0" // a version said no to, in the settings (updateui.go)
	a.updRel = nil
	a.settings.UpdateAt = 0
	a.checkUpdate(false)
	wait()
	if a.updRel != nil {
		t.Fatal("a skipped version came again")
	}
	// a forced check says what it found
	a.checkUpdate(true)
	wait()
	if a.updRel == nil {
		t.Fatal("forced, and nothing")
	}
}

func TestNoURLSaysSo(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	a.checkUpdate(true)
	if a.notice != locales.UpdateCannotCheck() {
		t.Fatalf("%q", a.notice)
	}
}

func TestWhatsNew(t *testing.T) {
	old := version
	version = "v3.0.0"
	defer func() { version = old }()
	a, tt := newTestApp(t, "x\n")
	a.settings.UpdateFor, a.settings.UpdateNotes = "v3.0.0", "- yeni şeyler"
	tt.Frame()
	tt.Frame()
	// on the desktop no dialog: a note at the bottom right, with what changed and the changelog, there at once with no
	// wave over the window (updhello.go, #630)
	if !tt.HasText(locales.UpdateWhatsNew("3.0.0")) || !tt.HasText("yeni şeyler") || !a.updOpen {
		t.Fatalf("%v", tt.Texts())
	}
	if err := tt.Click(locales.CommonOk()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if a.settings.UpdateSeen != "v3.0.0" {
		t.Fatal("not marked as seen")
	}
	if tt.HasText(locales.UpdateWhatsNew("3.0.0")) {
		t.Fatal("shown again")
	}
}

// TestPeriodicUpdateCheckClockAndReady checks that non-forced periodic checks follow a.clock() and
// skip once an update is already downloading or installed awaiting restart (#327).
func TestPeriodicUpdateCheckClockAndReady(t *testing.T) {
	priv, pub := testKey(t)
	library.AllowHTTP = true
	t.Cleanup(func() { library.AllowHTTP = false })
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		sum := sha256.Sum256([]byte("x"))
		sha := hex.EncodeToString(sum[:])
		platform := runtime.GOOS + "-" + runtime.GOARCH
		as := updater.Asset{URL: "https://example.com/file", SHA256: sha, Size: 1}
		rel := &updater.Release{Version: "v9.0.0", Date: "2026-11-13"}
		as.Sig3 = updater.SignAsset(priv, rel, platform, as)
		rel.Assets = map[string]updater.Asset{platform: as}
		json.NewEncoder(w).Encode(rel)
	}))
	defer srv.Close()

	old := version
	version = "v1.0.0"
	defer func() { version = old }()

	now := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	a, tt := newTestApp(t, "x\n")
	a.clock = func() time.Time { return now }
	a.updKey = pub
	a.settings.UpdateURL = srv.URL + "/update.json"
	a.settings.UpdateQuiet = true

	runCheck := func() {
		a.do(func() error { a.checkUpdate(false); return nil })
		for i := 0; i < 300 && a.updBusy.Load(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		tt.Frame()
	}

	// Initial check runs because UpdateAt == 0.
	runCheck()
	if hits.Load() != 1 || a.settings.UpdateAt != now.Unix() {
		t.Fatalf("initial check: hits=%d, UpdateAt=%d (want %d)", hits.Load(), a.settings.UpdateAt, now.Unix())
	}

	// One hour later: interval (24h) has not elapsed, so no request is made.
	now = now.Add(time.Hour)
	runCheck()
	if hits.Load() != 1 {
		t.Fatalf("checked too soon: hits=%d", hits.Load())
	}

	// 24 hours after initial check: interval elapsed, so a check runs.
	now = now.Add(23 * time.Hour)
	a.updRel = nil
	runCheck()
	if hits.Load() != 2 || a.settings.UpdateAt != now.Unix() {
		t.Fatalf("due check: hits=%d, UpdateAt=%d (want %d)", hits.Load(), a.settings.UpdateAt, now.Unix())
	}

	// Once an update is installed awaiting restart (updReady) or downloading, non-forced checks stop.
	for _, st := range []updateState{updReady, updDownloading} {
		a.updState = st
		now = now.Add(48 * time.Hour)
		runCheck()
		if hits.Load() != 2 {
			t.Fatalf("state %v triggered non-forced check: hits=%d", st, hits.Load())
		}
	}
}

// TestRelaunchAppImage: from an AppImage, Restart starts the AppImage file, not the program in its old mount, with the
// arguments asked for or the ones it started with, and without the mount's APPIMAGE and APPDIR (#528); elsewhere it is
// MyGo's Relaunch.
func TestRelaunchAppImage(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("AppImages are Linux's")
	}
	tmp := t.TempDir()
	img := filepath.Join(tmp, "Celestine.AppImage")
	os.WriteFile(img, []byte("appimage"), 0o755)
	mount := filepath.Join(tmp, ".mount_Celest")
	os.MkdirAll(filepath.Join(mount, "usr", "bin"), 0o755)
	exe := filepath.Join(mount, "usr", "bin", "celestine")
	os.WriteFile(exe, []byte("program"), 0o755)
	old, oldQuit := updater.Executable, appQuit
	t.Cleanup(func() { updater.Executable, appQuit, relaunchImage.path, relaunchImage.args = old, oldQuit, "", nil })
	updater.Executable = func() (string, error) { return exe, nil }
	quit := 0
	appQuit = func() { quit++ }
	t.Setenv("APPIMAGE", img)
	t.Setenv("APPDIR", mount)
	a := &app{}
	a.relaunch("--update-restarted")
	if quit != 1 || relaunchImage.path != img || !slices.Equal(relaunchImage.args, []string{"--update-restarted"}) {
		t.Fatalf("relaunch from an AppImage: quit %d, %q %v", quit, relaunchImage.path, relaunchImage.args)
	}
	a.relaunch()
	if !slices.Equal(relaunchImage.args, os.Args[1:]) {
		t.Fatalf("no arguments: %v, want the ones it started with", relaunchImage.args)
	}
	cmd := relaunchCmd(img, []string{"x"}, []string{"HOME=/h", "APPIMAGE=" + img, "APPDIR=" + mount})
	if cmd.Path != img || !slices.Equal(cmd.Args, []string{img, "x"}) || !slices.Equal(cmd.Env, []string{"HOME=/h"}) {
		t.Fatalf("the command: %s %v %v", cmd.Path, cmd.Args, cmd.Env)
	}
}

// TestMacBundleRelaunchReusesDockTile checks that relaunching from a macOS .app bundle schedules a detached helper
// that waits for the current PID to exit and opens the bundle without -n so the Dock reuses the existing icon (#673).
func TestMacBundleRelaunchReusesDockTile(t *testing.T) {
	t.Setenv("APPIMAGE", "")
	oldBundle, oldQuit := macBundlePath, appQuit
	defer func() {
		macBundlePath, appQuit = oldBundle, oldQuit
		relaunchCancel()
	}()
	macBundlePath = func() string { return "/Applications/Celestine.app" }
	quitCalled := false
	appQuit = func() { quitCalled = true }

	a, _ := newTestApp(t, "x\n")
	a.relaunch("--library", "/tmp/my notes")
	if !quitCalled {
		t.Fatal("relaunch did not quit the current instance")
	}
	if relaunchBundle.path != "/Applications/Celestine.app" || !slices.Equal(relaunchBundle.args, []string{"--library", "/tmp/my notes"}) {
		t.Fatalf("relaunchBundle = %+v", relaunchBundle)
	}
	relaunchCancel()
	if relaunchBundle.path != "" || relaunchBundle.args != nil {
		t.Fatalf("relaunchCancel did not clear relaunchBundle: %+v", relaunchBundle)
	}

	// Synthetic macOS -psn_* arguments are stripped when inheriting os.Args.
	if got := filterMacRelaunchArgs([]string{"-psn_0_12345", "/tmp/lib"}); !slices.Equal(got, []string{"/tmp/lib"}) {
		t.Fatalf("filterMacRelaunchArgs = %q", got)
	}

	if runtime.GOOS == "windows" {
		return
	}
	// Run the actual helper script with /usr/bin/open replaced by printf against an already-exited PID.
	exited := exec.Command("/bin/sh", "-c", "exit 0")
	if err := exited.Run(); err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(macBundleRelaunchScript, "exec /usr/bin/open", `printf '%s\0'`)
	script = strings.ReplaceAll(script, "sleep 0.1", ":")
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"no args", nil, []string{"/Applications/Celestine.app"}},
		{"with args", []string{"--library", "/tmp/my notes"}, []string{"/Applications/Celestine.app", "--args", "--library", "/tmp/my notes"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argv := append([]string{"-c", script, "celestine-relaunch", strconv.Itoa(exited.Process.Pid), "/Applications/Celestine.app"}, tc.args...)
			out, err := exec.Command("/bin/sh", argv...).Output()
			if err != nil {
				t.Fatal(err)
			}
			parts := strings.Split(string(out), "\x00")
			got := parts[:len(parts)-1]
			if slices.Contains(got, "-n") {
				t.Fatalf("open invoked with -n (would spawn a second Dock icon): %q", got)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("open args = %q, want %q", got, tc.want)
			}
		})
	}
}

func testKey(t *testing.T) (ed25519.PrivateKey, string) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv, base64.StdEncoding.EncodeToString(pub)
}

// releaseServer serves a manifest and a file, signed by priv; mut can change the manifest before it is signed.
func releaseServer(t *testing.T, priv ed25519.PrivateKey, ver string, file []byte, mut func(*updater.Release)) (*httptest.Server, *updater.Release) {
	t.Helper()
	library.AllowHTTP = true
	t.Cleanup(func() { library.AllowHTTP = false })
	sum := sha256.Sum256(file)
	sha := hex.EncodeToString(sum[:])
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	platform := runtime.GOOS + "-" + runtime.GOARCH
	as := updater.Asset{URL: srv.URL + "/file", SHA256: sha, Size: int64(len(file))}
	rel := &updater.Release{Version: ver, Date: "2026-11-07", Notes: "# Yenilikler\n- hızlandı", Assets: map[string]updater.Asset{platform: as}}
	if mut != nil {
		mut(rel)
	}
	for k, a := range rel.Assets { // signed as it is served: a test changes the returned release to tamper with it
		a.Sig3 = updater.SignAsset(priv, rel, k, a)
		rel.Assets[k] = a
	}
	mux.HandleFunc("/update.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(rel) })
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) { w.Write(file) })
	return srv, rel
}
