package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	os.WriteFile(a.settingsFile, []byte(`{"theme": -1, "appTheme": -7, "wave": 20}`), 0o600)
	a.loadSettings()
	if a.settings.Theme < 0 || a.settings.AppTheme < 0 || a.settings.AppTheme >= len(appThemes) || a.settings.Wave != 0 {
		t.Fatalf("out of range: %d %d %d", a.settings.Theme, a.settings.AppTheme, a.settings.Wave)
	}
	a.appTheme()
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
