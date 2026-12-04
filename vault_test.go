package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imhalid/celestine/locales"
)

func TestVaultScreenDragDropViewsAndInspector(t *testing.T) {
	a, tt := newTestApp(t, "hello\n")
	withLang(t, "en")
	tt.SetSize(1200, 820)
	tt.Frame()

	// Open Files from the sidebar footer button.
	a.openFiles()
	tt.Frame()
	if a.pane().screen != screenFiles {
		t.Fatalf("screen = %v, want screenFiles", a.pane().screen)
	}
	if !tt.HasText(locales.FilesEmpty()) {
		t.Fatalf("expected empty vault state, texts: %v", tt.Texts())
	}

	// Create a folder and ensure it becomes active.
	if err := a.lib.SaveVaultGroup("", VaultGroup{Name: "Android Keys", Note: "Release signing keystores"}); err != nil {
		t.Fatal(err)
	}
	a.loadVault()
	a.pane().filesScope = "Android Keys"
	tt.Frame()

	// Drop an SSH private key, a public key, a binary JKS keystore, and a Markdown file while on screenFiles.
	tmp := t.TempDir()
	sshPriv := filepath.Join(tmp, "id_ed25519")
	sshPub := filepath.Join(tmp, "id_ed25519.pub")
	jksFile := filepath.Join(tmp, "release.jks")
	mdFile := filepath.Join(tmp, "README.md")
	os.WriteFile(sshPriv, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nsecret-key-bytes\n-----END OPENSSH PRIVATE KEY-----\n"), 0o600)
	os.WriteFile(sshPub, []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@mac\n"), 0o644)
	os.WriteFile(jksFile, []byte{0xFE, 0xED, 0xFE, 0xED, 0x00, 0x00, 0x00, 0x02, 0x11, 0x22, 0x33}, 0o600)
	os.WriteFile(mdFile, []byte("# Server runbook\n"), 0o644)

	// Window-level drop on screenFiles routes even .md files to the File Manager (not as notes).
	a.dropFile(mdFile, false)
	a.dropToVault([]string{sshPriv, sshPub, jksFile}, "Android Keys")

	// Wait for background file reads to finish.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		n := len(a.vault.entries)
		a.mu.Unlock()
		if n == 4 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	tt.Frame()
	if len(a.vault.entries) != 4 {
		t.Fatalf("vault entries = %d, want 4", len(a.vault.entries))
	}
	if !tt.HasText("release.jks") || !tt.HasText("id_ed25519") || !tt.HasText("README.md") {
		t.Fatalf("grid view missing dropped files: %v", tt.Texts())
	}

	// Switch to List (Table) view and verify it renders cleanly.
	a.pane().filesView = 1
	tt.Frame()
	if !tt.HasText("release.jks") || !tt.HasText("JKS") {
		t.Fatalf("table view missing entries: %v", tt.Texts())
	}

	// Switch to Keys & secrets smart filter: README.md should be filtered out.
	a.pane().filesScope = vaultKeys
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if tt.HasText("README.md") {
		t.Fatalf("Keys & secrets view should not show README.md: %v", tt.Texts())
	}
	if !tt.HasText("release.jks") || !tt.HasText("id_ed25519") {
		t.Fatalf("Keys & secrets view missing key files: %v", tt.Texts())
	}

	// Inspect private key: contents must stay hidden behind reveal veil until revealed.
	var privEntry, pubEntry, jksEntry VaultEntry
	for _, e := range a.vault.entries {
		switch e.Name {
		case "id_ed25519":
			privEntry = e
		case "id_ed25519.pub":
			pubEntry = e
		case "release.jks":
			jksEntry = e
		}
	}
	a.openVaultCard(privEntry)
	tt.Frame()
	if !tt.HasText(locales.FilesSecretHidden()) {
		t.Fatalf("private key preview was not hidden behind secret veil")
	}
	if tt.HasText("secret-key-bytes") {
		t.Fatalf("private key contents leaked before reveal")
	}
	a.vault.card.reveal = true
	tt.Frame()
	if !tt.HasText("secret-key-bytes") {
		t.Fatalf("private key contents not shown after reveal")
	}

	// Inspect public key: visible immediately and supports copying text.
	var copied string
	a.clipText = func(s string) { copied = s }
	a.openVaultCard(pubEntry)
	tt.Frame()
	if !tt.HasText("ssh-ed25519") {
		t.Fatalf("public key preview not visible")
	}
	a.copyVaultEntryContent(pubEntry)
	if !strings.HasPrefix(copied, "ssh-ed25519 ") {
		t.Fatalf("copied public key = %q", copied)
	}

	// Inspect binary JKS: shows binary fallback and SHA-256 checksum.
	a.openVaultCard(jksEntry)
	tt.Frame()
	if !tt.HasText(locales.FilesNoPreview()) {
		t.Fatalf("binary JKS did not show no-preview state")
	}
	if !tt.HasText(shortHash(jksEntry.SHA256)) {
		t.Fatalf("inspector did not display SHA-256 fingerprint")
	}
	a.vault.card = vaultCard{}

	// Verify 0600 permissions for sensitive keys vs 0644 for public/regular files.
	for _, sensitive := range []string{"id_ed25519", "id_rsa", "release.jks", "prod.pem", ".env", ".env.local"} {
		if got := vaultFilePerm(sensitive); got != 0o600 {
			t.Errorf("vaultFilePerm(%q) = %o, want 0600", sensitive, got)
		}
	}
	for _, normal := range []string{"id_ed25519.pub", "README.md", "config.yaml"} {
		if got := vaultFilePerm(normal); got != 0o644 {
			t.Errorf("vaultFilePerm(%q) = %o, want 0644", normal, got)
		}
	}

	// Verify Cloudflare E2E Sync pill updates when server sync is configured.
	a.settings.SyncMode = ""
	tt.Frame()
	if !tt.HasText(locales.FilesSyncLocal()) {
		t.Fatalf("expected local-only sync pill when sync is off")
	}
	a.settings.SyncMode = "server"
	a.sy.tried = a.clock()
	a.sy.askedAt = a.clock()
	a.sy.err = ""
	a.sy.busy = false
	a.sy.offline = false
	tt.Frame()
	if !tt.HasText(locales.FilesSyncCloud()) {
		t.Fatalf("expected Cloudflare E2E Sync pill when server sync is on, got: %v", tt.Texts())
	}

	// Trash and restore a vault entry.
	a.trashVaultEntries([]string{jksEntry.ID})
	tt.Frame()
	if len(a.vault.entries) != 3 {
		t.Fatalf("entries after trash = %d, want 3", len(a.vault.entries))
	}
	if len(a.trashItems) == 0 || a.trashItems[0].Kind != "vault" {
		t.Fatalf("trash item missing vault entry: %+v", a.trashItems)
	}
	a.restore(a.trashItems[0])
	tt.Frame()
	if len(a.vault.entries) != 4 {
		t.Fatalf("entries after restore = %d, want 4", len(a.vault.entries))
	}

	// Reload library (as happens after a Cloudflare sync pull) reloads vault entries too.
	a.reloadLibrary()
	if len(a.vault.entries) != 4 {
		t.Fatalf("entries after reloadLibrary = %d, want 4", len(a.vault.entries))
	}
}
