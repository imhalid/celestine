package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imhalid/celestine/locales"
)

// Settings that cannot be read are kept aside and not written over with the defaults, and a list index out of range
// from a file is brought into it (#133).
func TestDamagedSettingsKept(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	a.settingsStore = nil
	a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	bad := []byte(`{"theme": 2, "syncMode": "server", "macros": [`)
	os.WriteFile(a.settingsFile, bad, 0o600)
	a.loadSettings()
	if b, _ := os.ReadFile(a.settingsFile); string(b) != string(bad) {
		t.Fatalf("written over: %s", b)
	}
	kept, _ := filepath.Glob(a.settingsFile + ".damaged-*")
	if len(kept) != 1 || !strings.Contains(a.notice, kept[0]) {
		t.Fatalf("kept %v, notice %q", kept, a.notice)
	}
	os.WriteFile(a.settingsFile, []byte(`{"theme": -1, "appTheme": -7}`), 0o600)
	a.loadSettings()
	if a.settings.Theme < 0 || a.settings.AppTheme < 0 || a.settings.AppTheme >= len(appThemes) {
		t.Fatalf("out of range: %d %d", a.settings.Theme, a.settings.AppTheme)
	}
	a.appTheme()
}

// The press waves are on until the Appearance settings' switch turns them
// off; the setting is what Ryugo's Root is given (frameTheme).
func TestPressWavesSetting(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	// the content 1000 wide inside the window's frame and its gap (windowframe.go); tall enough for the whole Appearance
	// page, the row clicked included, which the app icon's tiles took further down (#601)
	tt.SetSize(1000+2*frameW+frameGap, 3000)
	if a.settings.NoWaves {
		t.Fatal("the waves start off")
	}
	a.sidebarClosed = true // room for the rows' switches beside their titles, past the settings' own sidebar (#605)
	a.pane().show(screenSettings)
	a.pane().settingsTab = tabAppearance
	tt.Advance(900 * time.Millisecond)
	title, ok := tt.Find(msg("common_pressWaves"))
	if !ok {
		t.Fatal("no Press waves row")
	}
	// the switch is at the row's end, level with the middle of its title and help
	flip := func() bool {
		was := a.settings.NoWaves
		for dy := float32(0); dy <= 40; dy += 8 {
			for x := float32(1000+2*frameW+frameGap) - 4; x > title.X+title.W; x -= 6 {
				tt.ClickAt(x, title.Y+title.H/2+dy)
				tt.Advance(50 * time.Millisecond)
				if a.settings.NoWaves != was {
					return true
				}
			}
		}
		return false
	}
	if !flip() || !a.settings.NoWaves {
		t.Fatal("the switch did not turn the waves off")
	}
	if !flip() || a.settings.NoWaves {
		t.Fatal("the switch did not turn the waves back on")
	}
}

// TestSidebarOnGround: in the window's frame the sidebar lies on the frame's ground, and the settings have no switch
// that gives it a background of its own (#381, #489, #629).
func TestSidebarOnGround(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	tt.SetSize(1000+2*frameW+frameGap, 3000) // the whole Appearance page
	tt.Advance(100 * time.Millisecond)
	if !a.wframe.on || !a.sideOnGround() {
		t.Fatalf("framed %v, on the ground %v", a.wframe.on, a.sideOnGround())
	}
	a.sidebarClosed = true
	a.pane().show(screenSettings)
	a.pane().settingsTab = tabAppearance
	tt.Advance(900 * time.Millisecond)
	if _, ok := tt.Find("Sidebar background"); ok {
		t.Fatal("a Sidebar background row")
	}
	if _, ok := tt.Find(locales.SettingsSidebarName()); !ok {
		t.Fatal("not the Appearance page")
	}
}

// TestLegacySyncURLMigrated: settings carrying the pre-rename ryudit.halid.dev server address are migrated to
// defaultServer on load and saved; custom servers are preserved, and signing out clears the default URL.
func TestLegacySyncURLMigrated(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	a.settingsStore = nil
	a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(a.settingsFile, []byte(`{"syncMode":"server","syncUrl":"https://ryudit.halid.dev/"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.loadSettings()
	if a.settings.SyncURL != defaultServer {
		t.Fatalf("SyncURL = %q, want %q", a.settings.SyncURL, defaultServer)
	}
	saved, err := os.ReadFile(a.settingsFile)
	if err != nil || !strings.Contains(string(saved), defaultServer) || strings.Contains(string(saved), legacySyncServer) {
		t.Fatalf("migrated SyncURL not persisted: %v %s", err, saved)
	}
	a.acctForget()
	if a.settings.SyncURL != "" {
		t.Fatalf("acctForget kept default SyncURL: %q", a.settings.SyncURL)
	}

	// Custom self-hosted servers stay untouched on load and sign-out.
	custom := "https://sync.example.com"
	if err := os.WriteFile(a.settingsFile, []byte(`{"syncMode":"server","syncUrl":"`+custom+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.loadSettings()
	if a.settings.SyncURL != custom {
		t.Fatalf("custom SyncURL changed to %q", a.settings.SyncURL)
	}
	a.acctForget()
	if a.settings.SyncURL != custom {
		t.Fatalf("acctForget dropped custom SyncURL: %q", a.settings.SyncURL)
	}
}
