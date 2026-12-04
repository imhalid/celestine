package library

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVaultCRUDAndGroups(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

	// Invalid names are rejected.
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, " spaced.key "} {
		if _, err := lib.AddToVault(bad, "", []byte("x"), now); !errors.Is(err, ErrVaultName) {
			t.Errorf("AddToVault(%q) = %v, want ErrVaultName", bad, err)
		}
	}

	// Oversized file is rejected before writing.
	if _, err := lib.AddToVault("huge.bin", "", make([]byte, MaxVaultFileBytes+1), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized file err = %v, want ErrTooLarge", err)
	}

	// Create a group, add binary JKS keystore and two identically named SSH keys.
	if err := lib.SaveVaultGroup("", VaultGroup{Name: "Servers", Note: "Production SSH & signing keys"}); err != nil {
		t.Fatal(err)
	}
	jksBytes := []byte{0xFE, 0xED, 0xFE, 0xED, 0x00, 0x00, 0x00, 0x02, 0x01, 0x02, 0x03}
	jks, err := lib.AddToVault("release.jks", "servers", jksBytes, now)
	if err != nil {
		t.Fatal(err)
	}
	if jks.Group != "Servers" {
		t.Fatalf("group casing = %q, want Servers", jks.Group)
	}
	if jks.SHA256 != HashOf(jksBytes) {
		t.Fatalf("sha256 = %q, want %q", jks.SHA256, HashOf(jksBytes))
	}

	ssh1, err := lib.AddToVault("id_ed25519", "Servers", []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nkey1\n"), now)
	if err != nil {
		t.Fatal(err)
	}
	ssh2, err := lib.AddToVault("id_ed25519", "", []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nkey2\n"), now)
	if err != nil {
		t.Fatal(err)
	}
	if ssh1.ID == ssh2.ID {
		t.Fatalf("duplicate filenames collided on ID %q", ssh1.ID)
	}

	// Edit metadata without altering raw bytes.
	jks.Note = "Android Play Store release keystore"
	jks.Tags = []string{"#android", "signing", "ANDROID"}
	if err := lib.SaveVaultEntry(jks); err != nil {
		t.Fatal(err)
	}
	gotBytes, err := lib.ReadVaultData(jks.ID)
	if err != nil || !bytes.Equal(gotBytes, jksBytes) {
		t.Fatalf("ReadVaultData mismatch: err=%v len=%d", err, len(gotBytes))
	}

	entries := lib.Vault()
	if len(entries) != 3 {
		t.Fatalf("len(Vault()) = %d, want 3", len(entries))
	}
	// Grouped entries come before ungrouped.
	if entries[2].ID != ssh2.ID {
		t.Fatalf("ungrouped entry not sorted last: %+v", entries)
	}
	if len(entries[1].Tags) != 2 || entries[1].Tags[0] != "android" || entries[1].Tags[1] != "signing" {
		t.Fatalf("cleaned tags = %v", entries[1].Tags)
	}

	// Rename group updates entries.
	if err := lib.SaveVaultGroup("Servers", VaultGroup{Name: "Infra", Note: "Updated note"}); err != nil {
		t.Fatal(err)
	}
	for _, e := range lib.Vault() {
		if e.ID == jks.ID && e.Group != "Infra" {
			t.Fatalf("entry group after rename = %q, want Infra", e.Group)
		}
	}

	// Move ungrouped entry into Infra.
	if err := lib.MoveVaultEntries([]string{ssh2.ID}, "infra"); err != nil {
		t.Fatal(err)
	}
	for _, e := range lib.Vault() {
		if e.ID == ssh2.ID && e.Group != "Infra" {
			t.Fatalf("entry group after move = %q, want Infra", e.Group)
		}
	}

	// Trash & restore.
	item, err := lib.TrashVaultEntry(jks.ID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != "vault" || item.Title != "release.jks" || item.Where != "Infra" {
		t.Fatalf("trash item = %+v", item)
	}
	if len(lib.Vault()) != 2 {
		t.Fatalf("len after trash = %d, want 2", len(lib.Vault()))
	}
	if _, _, err := lib.Restore(item); err != nil {
		t.Fatal(err)
	}
	if len(lib.Vault()) != 3 {
		t.Fatalf("len after restore = %d, want 3", len(lib.Vault()))
	}
	restoredBytes, err := lib.ReadVaultData(jks.ID)
	if err != nil || !bytes.Equal(restoredBytes, jksBytes) {
		t.Fatalf("restored bytes mismatch: err=%v", err)
	}

	// Delete group leaves files intact as ungrouped.
	if err := lib.DeleteVaultGroup("Infra"); err != nil {
		t.Fatal(err)
	}
	if len(lib.VaultGroups()) != 0 {
		t.Fatalf("groups after delete = %+v", lib.VaultGroups())
	}
	for _, e := range lib.Vault() {
		if e.Group != "" {
			t.Fatalf("entry %s still in group %q", e.Name, e.Group)
		}
	}

	// Vault folder must never appear as a collection.
	reopened, err := OpenLibrary(lib.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Collections) != 0 {
		t.Fatalf("vault created collections: %+v", reopened.Collections)
	}
}

// TestVaultEncryptedSyncToCloudflareProtocol verifies that vault files (binary
// JKS keystores, SSH private keys, and groups) sync cleanly between two devices
// over the Cloudflare Worker HTTP protocol with end-to-end encryption so the
// remote server never sees plaintext filenames or contents.
func TestVaultEncryptedSyncToCloudflareProtocol(t *testing.T) {
	oldAllowHTTP := AllowHTTP
	AllowHTTP = true
	t.Cleanup(func() { AllowHTTP = oldAllowHTTP })

	type storedObj struct {
		data    []byte
		hash    string
		deleted bool
	}
	var mu sync.Mutex
	objs := map[string]storedObj{}
	var changes int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/changes" {
			json.NewEncoder(w).Encode(map[string]any{"changes": changes, "exact": true})
			return
		}
		if r.URL.Path == "/files" {
			out := map[string]RemoteEntry{}
			for k, v := range objs {
				if v.deleted {
					out[k] = RemoteEntry{Deleted: true}
				} else {
					out[k] = RemoteEntry{Hash: v.hash}
				}
			}
			json.NewEncoder(w).Encode(out)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/files/")
		switch r.Method {
		case "GET":
			o, ok := objs[name]
			if !ok || o.deleted {
				http.NotFound(w, r)
				return
			}
			w.Write(o.data)
		case "PUT":
			ifMatch := strings.Trim(r.Header.Get("If-Match"), `"`)
			cur := ""
			if o, ok := objs[name]; ok && !o.deleted {
				cur = o.hash
			}
			if ifMatch != cur {
				http.Error(w, "stale", http.StatusPreconditionFailed)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if len(body) > MaxFileBytes {
				http.Error(w, "too large", http.StatusRequestEntityTooLarge)
				return
			}
			objs[name] = storedObj{data: body, hash: HashOf(body)}
			changes++
			w.Write([]byte("ok"))
		case "DELETE":
			ifMatch := strings.Trim(r.Header.Get("If-Match"), `"`)
			cur := ""
			if o, ok := objs[name]; ok && !o.deleted {
				cur = o.hash
			}
			if ifMatch != cur {
				http.Error(w, "stale", http.StatusPreconditionFailed)
				return
			}
			objs[name] = storedObj{deleted: true}
			changes++
			w.Write([]byte("ok"))
		}
	}))
	defer srv.Close()

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	// Device A adds a group, a binary JKS keystore, and an SSH key.
	libA, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := libA.SaveVaultGroup("", VaultGroup{Name: "Keys", Note: "Dev credentials"}); err != nil {
		t.Fatal(err)
	}
	jksData := []byte{0xFE, 0xED, 0xFE, 0xED, 0x00, 0x00, 0x00, 0x02, 0xDE, 0xAD, 0xBE, 0xEF}
	sshSecret := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nsuper-secret-material\n-----END OPENSSH PRIVATE KEY-----\n")
	if _, err := libA.AddToVault("android-release.jks", "Keys", jksData, now); err != nil {
		t.Fatal(err)
	}
	if _, err := libA.AddToVault("id_ed25519", "Keys", sshSecret, now); err != nil {
		t.Fatal(err)
	}

	remA, err := NewEncRemote(NewHTTPRemote(srv.URL, "test-token"), key)
	if err != nil {
		t.Fatal(err)
	}
	stA := &SyncState{}
	resA, err := SyncOnce(libA.FS, libA.Root, remA, stA, nil, now)
	if err != nil {
		t.Fatalf("Device A sync failed: %v", err)
	}
	if resA.Pushed == 0 {
		t.Fatalf("expected Device A to push vault files, got %+v", resA)
	}

	// Verify server holds ONLY opaque names and encrypted bytes (no plaintext leaks).
	mu.Lock()
	for k, v := range objs {
		if strings.Contains(k, "id_ed25519") || strings.Contains(k, "android-release") || strings.Contains(k, ".files") {
			t.Errorf("server received plaintext key name %q", k)
		}
		if bytes.Contains(v.data, []byte("super-secret-material")) || bytes.Contains(v.data, jksData) {
			t.Errorf("server received unencrypted bytes for object %q", k)
		}
	}
	mu.Unlock()

	// Device B syncs from the same server and receives identical vault files.
	libB, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	remB, err := NewEncRemote(NewHTTPRemote(srv.URL, "test-token"), key)
	if err != nil {
		t.Fatal(err)
	}
	stB := &SyncState{}
	resB, err := SyncOnce(libB.FS, libB.Root, remB, stB, nil, now)
	if err != nil {
		t.Fatalf("Device B sync failed: %v", err)
	}
	if resB.Pulled == 0 {
		t.Fatalf("expected Device B to pull vault files, got %+v", resB)
	}

	gotGroups := libB.VaultGroups()
	if len(gotGroups) != 1 || gotGroups[0].Name != "Keys" || gotGroups[0].Note != "Dev credentials" {
		t.Fatalf("Device B groups = %+v", gotGroups)
	}
	gotEntries := libB.Vault()
	if len(gotEntries) != 2 {
		t.Fatalf("Device B entries = %+v", gotEntries)
	}
	for _, e := range gotEntries {
		b, err := libB.ReadVaultData(e.ID)
		if err != nil {
			t.Fatalf("Device B read %s: %v", e.Name, err)
		}
		switch e.Name {
		case "android-release.jks":
			if !bytes.Equal(b, jksData) {
				t.Fatalf("Device B JKS bytes mismatch")
			}
		case "id_ed25519":
			if !bytes.Equal(b, sshSecret) {
				t.Fatalf("Device B SSH bytes mismatch")
			}
		default:
			t.Fatalf("unexpected entry %q", e.Name)
		}
	}
}
