package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// vaultNames is the vault's entries as "group/name", in their order.
func vaultNames(l *Library) []string {
	var out []string
	for _, v := range l.Vault() {
		out = append(out, v.Group+"/"+v.Name)
	}
	return out
}

var vaultNow = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// The vault keeps files with their group, note and tags, lists them by group and name, takes two of a name, and
// refuses a name that is not one file's (#674). It works the same in a folder library and in the one-file store.
func TestVault(t *testing.T) {
	st, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for name, open := range map[string]func() (*Library, error){
		"folder": func() (*Library, error) { return OpenLibrary(t.TempDir()) },
		"store":  func() (*Library, error) { return OpenLibraryIn(st, StoreRoot) },
	} {
		t.Run(name, func(t *testing.T) {
			lib, err := open()
			if err != nil {
				t.Fatal(err)
			}
			if got := lib.Vault(); got != nil {
				t.Fatalf("a new library's vault: %v", got)
			}
			key := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n")
			add := func(name, group string) VaultEntry {
				t.Helper()
				v, err := lib.AddToVault(name, group, key, vaultNow)
				if err != nil {
					t.Fatalf("add %q: %v", name, err)
				}
				return v
			}
			prod := add("id_ed25519", "Servers")
			add("id_ed25519", " Servers ")
			add("deploy.sh", "")
			add(".env", "Android")
			add("Release.jks", "Android")
			if got, want := vaultNames(lib), []string{"Android/.env", "Android/Release.jks", "Servers/id_ed25519", "Servers/id_ed25519", "/deploy.sh"}; !slices.Equal(got, want) {
				t.Fatalf("listed %q, want %q", got, want)
			}
			if prod.Size != int64(len(key)) || !prod.Added.Equal(vaultNow) || prod.ID == "" {
				t.Fatalf("the entry: %+v", prod)
			}
			if b, err := lib.ReadVaultData(prod.ID); err != nil || !bytes.Equal(b, key) {
				t.Fatalf("read back %q, %v", b, err)
			}
			// what it is for, its tags (trimmed, without "#", none twice) and another group are kept; its bytes are not touched
			prod.Note, prod.Tags, prod.Group, prod.Name = "  prod deploy key  ", []string{"ssh", " #Prod", "SSH", ""}, "Servers (prod)", "prod_ed25519"
			if err := lib.SaveVaultEntry(prod); err != nil {
				t.Fatal(err)
			}
			got := lib.Vault()
			i := slices.IndexFunc(got, func(v VaultEntry) bool { return v.ID == prod.ID })
			if i < 0 || got[i].Note != "prod deploy key" || !slices.Equal(got[i].Tags, []string{"ssh", "Prod"}) || got[i].Group != "Servers (prod)" || got[i].Name != "prod_ed25519" {
				t.Fatalf("saved: %+v", got[i])
			}
			if b, _ := lib.ReadVaultData(prod.ID); !bytes.Equal(b, key) {
				t.Fatal("saving the entry touched its bytes")
			}
			for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "../x", " lead", "trail "} {
				if _, err := lib.AddToVault(bad, "", key, vaultNow); !errors.Is(err, ErrVaultName) {
					t.Fatalf("add %q: %v", bad, err)
				}
				if err := lib.SaveVaultEntry(VaultEntry{ID: prod.ID, Name: bad}); !errors.Is(err, ErrVaultName) {
					t.Fatalf("rename to %q: %v", bad, err)
				}
			}
			for _, bad := range []string{"", "..", "../x", ".hidden", "a/b"} {
				if _, err := lib.ReadVaultData(bad); err == nil {
					t.Fatalf("read the entry %q", bad)
				}
			}
			if _, err := lib.AddToVault("big.bin", "", make([]byte, MaxFileBytes+1), vaultNow); !errors.Is(err, ErrTooLarge) {
				t.Fatalf("a file over the server's size: %v", err)
			}
			// the vault is no collection
			again, err := open()
			if err != nil {
				t.Fatal(err)
			}
			if len(again.Collections) != 0 || len(again.Damaged) != 0 {
				t.Fatalf("the vault read as a collection: %v %v", again.Collections, again.Damaged)
			}
		})
	}
}

// A folder of the vault that is not an entry - no entry.json, no bytes, a conflict's copy beside it - is passed over,
// and an entry whose name cannot be saved is named by its folder.
func TestVaultReadsWhatItCan(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v, _ := lib.AddToVault("a.pem", "", []byte("a"), vaultNow)
	root := filepath.Join(lib.Root, VaultDir)
	os.MkdirAll(filepath.Join(root, "empty"), 0o755)
	os.MkdirAll(filepath.Join(root, "nodata"), 0o755)
	os.WriteFile(filepath.Join(root, "nodata", VaultEntryFile), []byte(`{"name":"x"}`), 0o644)
	os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(root, "badname"), 0o755)
	os.WriteFile(filepath.Join(root, "badname", VaultEntryFile), []byte(`{"name":"../../etc/passwd"}`), 0o644)
	os.WriteFile(filepath.Join(root, "badname", VaultData), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, v.ID, "entry (çakışma 2026-11-29).json"), []byte(`{"name":"other"}`), 0o644)
	if got := vaultNames(lib); !slices.Equal(got, []string{"/a.pem", "/badname"}) {
		t.Fatalf("listed %q", got)
	}
}

// A file of the vault thrown away waits in the trash with its note and tags, and comes back to the vault (#674).
func TestVaultTrash(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v, _ := lib.AddToVault("a.pem", "Certs", []byte("a"), vaultNow)
	v.Note, v.Tags = "the CA's key", []string{"tls"}
	lib.SaveVaultEntry(v)
	item, err := lib.TrashVaultEntry(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := lib.Vault(); len(got) != 0 {
		t.Fatalf("still in the vault: %v", got)
	}
	items := lib.Trash()
	if len(items) != 1 || items[0].Kind != "vault" || items[0].Title != "a.pem" || items[0].Where != "Certs" {
		t.Fatalf("the trash: %+v", items)
	}
	if _, _, err := lib.Restore(item); err != nil {
		t.Fatal(err)
	}
	got := lib.Vault()
	if len(got) != 1 || got[0].Note != "the CA's key" || !slices.Equal(got[0].Tags, []string{"tls"}) || got[0].Group != "Certs" {
		t.Fatalf("restored %+v", got)
	}
	if b, _ := lib.ReadVaultData(got[0].ID); string(b) != "a" {
		t.Fatalf("restored bytes %q", b)
	}
	if len(lib.Trash()) != 0 {
		t.Fatal("still in the trash")
	}
}

// The vault goes to another device through a sealed remote, with what is known of each file, and the remote holds
// nothing of it that can be read: not its folder's name, a file's name, its note, nor its bytes (#674).
func TestVaultSyncs(t *testing.T) {
	dir := t.TempDir()
	open := func() *EncRemote {
		e, err := OpenEnc(DirRemote{Root: dir}, "parola")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	a, b := newDevice(t), newDevice(t)
	la, err := OpenLibrary(a.root)
	if err != nil {
		t.Fatal(err)
	}
	v, err := la.AddToVault("id_ed25519", "Servers", []byte("PRIVATE KEY 4242"), vaultNow)
	if err != nil {
		t.Fatal(err)
	}
	v.Note = "hetzner box"
	la.SaveVaultEntry(v)
	a.sync(open())
	names, all := allRemoteBytes(t, dir)
	for _, n := range names {
		if strings.Contains(n, "files") || strings.Contains(n, "ed25519") || strings.Contains(n, "entry") {
			t.Fatalf("a readable name on the remote: %q", n)
		}
	}
	for _, s := range []string{"PRIVATE", "4242", "hetzner", "Servers"} {
		if bytes.Contains(all, []byte(s)) {
			t.Fatalf("%q is readable on the remote", s)
		}
	}
	b.sync(open())
	lb, err := OpenLibrary(b.root)
	if err != nil {
		t.Fatal(err)
	}
	got := lb.Vault()
	if len(got) != 1 || got[0].Note != "hetzner box" || got[0].Group != "Servers" {
		t.Fatalf("on the other device: %+v", got)
	}
	if d, err := lb.ReadVaultData(got[0].ID); err != nil || string(d) != "PRIVATE KEY 4242" {
		t.Fatalf("its bytes there: %q, %v", d, err)
	}
}

// vaultGroupNames are the vault's groups as "name: note".
func vaultGroupNames(l *Library) []string {
	var out []string
	for _, g := range l.VaultGroups() {
		out = append(out, g.Name+": "+g.Note)
	}
	return out
}

// A group of the vault has a description, and stays while it holds no file; renamed, its files go with it; taken
// away, its files stay in no group; files move between groups (#674).
func TestVaultGroups(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveVaultGroup("", VaultGroup{Name: "Servers", Note: " SSH keys of the boxes "}); err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveVaultGroup("", VaultGroup{Name: "servers"}); !errors.Is(err, ErrVaultGroupExists) {
		t.Fatalf("a second group of a name: %v", err)
	}
	if err := lib.SaveVaultGroup("", VaultGroup{Name: "  "}); !errors.Is(err, ErrVaultGroupName) {
		t.Fatalf("a group with no name: %v", err)
	}
	a, _ := lib.AddToVault("id_ed25519", "SERVERS", []byte("k"), vaultNow) // named as the group is
	b, _ := lib.AddToVault("release.jks", "Android", []byte("j"), vaultNow)
	c, _ := lib.AddToVault("deploy.sh", "", []byte("s"), vaultNow)
	if got, want := vaultGroupNames(lib), []string{"Android: ", "Servers: SSH keys of the boxes"}; !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
	if got := vaultNames(lib); !slices.Contains(got, "Servers/id_ed25519") {
		t.Fatalf("the file did not take the group's name: %q", got)
	}
	// renamed: its description and its files go with it; onto another group's name, refused
	if err := lib.SaveVaultGroup("Servers", VaultGroup{Name: "Android"}); !errors.Is(err, ErrVaultGroupExists) {
		t.Fatalf("renamed onto another: %v", err)
	}
	if err := lib.SaveVaultGroup("Servers", VaultGroup{Name: "Boxes", Note: "SSH keys"}); err != nil {
		t.Fatal(err)
	}
	if got, want := vaultGroupNames(lib), []string{"Android: ", "Boxes: SSH keys"}; !slices.Equal(got, want) {
		t.Fatalf("after the rename %q, want %q", got, want)
	}
	// a group only its files named gets a description, and keeps it
	if err := lib.SaveVaultGroup("Android", VaultGroup{Name: "Android", Note: "Play Store signing"}); err != nil {
		t.Fatal(err)
	}
	// files move between groups, and out of any
	if err := lib.MoveVaultEntries([]string{a.ID, c.ID}, "android"); err != nil {
		t.Fatal(err)
	}
	if err := lib.MoveVaultEntries([]string{b.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := vaultNames(lib), []string{"Android/deploy.sh", "Android/id_ed25519", "/release.jks"}; !slices.Equal(got, want) {
		t.Fatalf("after the moves %q, want %q", got, want)
	}
	// an empty group stays, with its description
	if got, want := vaultGroupNames(lib), []string{"Android: Play Store signing", "Boxes: SSH keys"}; !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
	// taken away: its files stay, in no group
	if err := lib.DeleteVaultGroup("Android"); err != nil {
		t.Fatal(err)
	}
	if got, want := vaultNames(lib), []string{"/deploy.sh", "/id_ed25519", "/release.jks"}; !slices.Equal(got, want) {
		t.Fatalf("after the group went %q, want %q", got, want)
	}
	if got, want := vaultGroupNames(lib), []string{"Boxes: SSH keys"}; !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
}
