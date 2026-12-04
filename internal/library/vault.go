package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The vault: standalone files kept with the library outside of notes (SSH keys,
// JKS keystores, certificates, scripts, configs). It lives under VaultDir at
// the library's top, which the collection loader passes over and which the sync
// engine carries end-to-end encrypted to Cloudflare R2 (or a folder remote), so
// the server never sees filenames or plaintext bytes.
//
// Each file is a folder of its own under VaultDir: its raw bytes in VaultData
// and its metadata in VaultEntryFile (download filename, group, note, tags,
// creation time, SHA-256 digest). Per-entry folders keep concurrent additions
// on two devices conflict-free.

// VaultDir is the vault's folder at the library's root. The leading dot keeps
// it from ever being treated as a collection.
const VaultDir = ".files"

const (
	// VaultEntryFile holds an entry's metadata JSON.
	VaultEntryFile = "entry.json"
	// VaultData holds an entry's raw bytes.
	VaultData = "data"
	// MaxVaultFileBytes is the largest file kept in the vault: MaxFileBytes
	// minus encryption framing headroom so every accepted file uploads cleanly
	// to the Cloudflare R2 sync Worker.
	MaxVaultFileBytes = MaxFileBytes - 1024
)

// VaultEntry is a file stored in the vault and its metadata.
type VaultEntry struct {
	ID     string    `json:"-"` // folder name inside VaultDir
	Name   string    `json:"name"`
	Group  string    `json:"group,omitempty"`
	Note   string    `json:"note,omitempty"`
	Tags   []string  `json:"tags,omitempty"`
	Added  time.Time `json:"added"`
	SHA256 string    `json:"sha256,omitempty"` // lowercase hex digest of raw bytes
	Size   int64     `json:"-"`
	Mod    time.Time `json:"-"`
}

// ErrVaultName is a filename that cannot be saved safely: empty, "." or "..",
// containing path separators, or surrounded by whitespace.
var ErrVaultName = errors.New("not a file name")

// ValidVaultName reports whether name is a safe single-file name for download.
func ValidVaultName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || !SafeName(name) {
		return false
	}
	return name == strings.TrimSpace(name)
}

// validVaultID reports whether id is a safe entry folder name inside VaultDir.
func validVaultID(id string) bool {
	return id != "" && !strings.HasPrefix(id, ".") && !strings.ContainsAny(id, `/\`) && SafeName(id)
}

// vaultDir is the folder of entry id.
func (l *Library) vaultDir(id string) string { return filepath.Join(l.Root, VaultDir, id) }

// Vault returns all readable entries in the vault sorted by group (ungrouped
// last) and then by filename (case-insensitive).
func (l *Library) Vault() []VaultEntry {
	ents, err := l.FS.ReadDir(filepath.Join(l.Root, VaultDir))
	if err != nil {
		return nil
	}
	var out []VaultEntry
	for _, e := range ents {
		if !e.IsDir() || !validVaultID(e.Name()) {
			continue
		}
		if v, err := l.readVaultEntry(e.Name()); err == nil {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b VaultEntry) int {
		if (a.Group == "") != (b.Group == "") {
			if a.Group == "" {
				return 1
			}
			return -1
		}
		for _, c := range []int{
			strings.Compare(strings.ToLower(a.Group), strings.ToLower(b.Group)),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Name, b.Name),
		} {
			if c != 0 {
				return c
			}
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// readVaultEntry reads the metadata and file stats for entry id.
func (l *Library) readVaultEntry(id string) (VaultEntry, error) {
	var v VaultEntry
	b, err := l.FS.ReadFile(filepath.Join(l.vaultDir(id), VaultEntryFile))
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return v, err
	}
	fi, err := l.FS.Stat(filepath.Join(l.vaultDir(id), VaultData))
	if err != nil {
		return v, err
	}
	if !ValidVaultName(v.Name) {
		v.Name = id
	}
	v.ID, v.Size, v.Mod = id, fi.Size(), fi.ModTime()
	v.Group, v.Tags = cleanGroup(v.Group), cleanTags(v.Tags)
	return v, nil
}

// cleanGroup trims whitespace around a group name.
func cleanGroup(g string) string { return strings.TrimSpace(g) }

// cleanTags trims whitespace and leading "#", dropping empties and case-insensitive duplicates.
func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, t) }) {
			out = append(out, t)
		}
	}
	return out
}

// AddToVault stores data as a new entry named name inside group. Files larger
// than MaxVaultFileBytes are rejected so they always fit the sync server limit.
// Duplicate filenames are allowed (for instance, two servers' id_ed25519 keys).
func (l *Library) AddToVault(name, group string, data []byte, now time.Time) (VaultEntry, error) {
	if !ValidVaultName(name) {
		return VaultEntry{}, fmt.Errorf("%q: %w", name, ErrVaultName)
	}
	if len(data) > MaxVaultFileBytes {
		return VaultEntry{}, fmt.Errorf("%s: %w", name, ErrTooLarge)
	}
	root := filepath.Join(l.Root, VaultDir)
	if err := l.FS.MkdirAll(root); err != nil {
		return VaultEntry{}, err
	}
	slug := strings.TrimLeft(Slug(name), ".-")
	if slug == "" {
		slug = "file"
	}
	dir, err := UniqueDir(l.FS, root, slug)
	if err != nil {
		return VaultEntry{}, err
	}
	group = cleanGroup(group)
	if g, ok := l.vaultGroup(group); ok {
		group = g.Name
	}
	sum := sha256.Sum256(data)
	v := VaultEntry{
		ID:     filepath.Base(dir),
		Name:   name,
		Group:  group,
		Added:  now.UTC().Truncate(time.Second),
		SHA256: hex.EncodeToString(sum[:]),
	}
	if err := l.FS.WriteFile(filepath.Join(dir, VaultData), data); err != nil {
		l.FS.RemoveAll(dir)
		return VaultEntry{}, err
	}
	if err := l.writeVaultEntry(v); err != nil {
		l.FS.RemoveAll(dir)
		return VaultEntry{}, err
	}
	return l.readVaultEntry(v.ID)
}

// writeVaultEntry persists v's metadata JSON into its entry folder.
func (l *Library) writeVaultEntry(v VaultEntry) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return l.FS.WriteFile(filepath.Join(l.vaultDir(v.ID), VaultEntryFile), append(b, '\n'))
}

// SaveVaultEntry updates v's name, group, note, and tags without rewriting its raw bytes.
func (l *Library) SaveVaultEntry(v VaultEntry) error {
	if !validVaultID(v.ID) {
		return fmt.Errorf("%q: %w", v.ID, ErrVaultName)
	}
	if !ValidVaultName(v.Name) {
		return fmt.Errorf("%q: %w", v.Name, ErrVaultName)
	}
	was, err := l.readVaultEntry(v.ID)
	if err != nil {
		return err
	}
	group := cleanGroup(v.Group)
	if g, ok := l.vaultGroup(group); ok {
		group = g.Name
	}
	was.Name, was.Group, was.Note, was.Tags = v.Name, group, strings.TrimSpace(v.Note), cleanTags(v.Tags)
	return l.writeVaultEntry(was)
}

// ReadVaultData returns the raw bytes of entry id.
func (l *Library) ReadVaultData(id string) ([]byte, error) {
	if !validVaultID(id) {
		return nil, fmt.Errorf("%q: %w", id, ErrVaultName)
	}
	return l.FS.ReadFile(filepath.Join(l.vaultDir(id), VaultData))
}

// TrashVaultEntry moves entry id to the library trash, where it can be restored for TrashDays.
func (l *Library) TrashVaultEntry(id string) (*TrashItem, error) {
	v, err := l.readVaultEntry(id)
	if err != nil || !validVaultID(id) {
		return nil, fmt.Errorf("%q: %w", id, errors.Join(ErrVaultName, err))
	}
	return l.MoveToTrash(l.vaultDir(id), TrashItem{Kind: "vault", Title: v.Name, Where: v.Group})
}

// restoreVault puts a trashed vault entry back under VaultDir.
func (l *Library) restoreVault(item *TrashItem) error {
	root := filepath.Join(l.Root, VaultDir)
	if err := l.FS.MkdirAll(root); err != nil {
		return err
	}
	_, err := l.putBack(item, root, filepath.Base(item.From))
	return err
}

// VaultGroupsDir stores group metadata files inside VaultDir so empty groups
// persist and carry descriptions across devices.
const VaultGroupsDir = ".groups"

// VaultGroup is a named folder/group for organizing vault files.
type VaultGroup struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
	file string // filename in VaultGroupsDir; "" if inferred only from entries
}

var (
	// ErrVaultGroupName indicates a group with an empty name.
	ErrVaultGroupName = errors.New("a group needs a name")
	// ErrVaultGroupExists indicates another group already uses the requested name.
	ErrVaultGroupExists = errors.New("a group of that name is there already")
)

// VaultGroups returns all groups sorted case-insensitively by name, combining
// explicit group files and groups referenced by entries.
func (l *Library) VaultGroups() []VaultGroup {
	var out []VaultGroup
	has := func(name string) int {
		return slices.IndexFunc(out, func(g VaultGroup) bool { return strings.EqualFold(g.Name, name) })
	}
	dir := filepath.Join(l.Root, VaultDir, VaultGroupsDir)
	ents, _ := l.FS.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var g VaultGroup
		b, err := l.FS.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || json.Unmarshal(b, &g) != nil {
			continue
		}
		if g.Name = cleanGroup(g.Name); g.Name == "" || has(g.Name) >= 0 {
			continue
		}
		g.file = e.Name()
		out = append(out, g)
	}
	for _, v := range l.Vault() {
		if v.Group != "" && has(v.Group) < 0 {
			out = append(out, VaultGroup{Name: v.Group})
		}
	}
	slices.SortFunc(out, func(a, b VaultGroup) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// vaultGroup looks up a group by name (case-insensitive).
func (l *Library) vaultGroup(name string) (VaultGroup, bool) {
	for _, g := range l.VaultGroups() {
		if strings.EqualFold(g.Name, name) {
			return g, true
		}
	}
	return VaultGroup{}, false
}

// SaveVaultGroup creates a new group when was is "", or renames/updates the
// group named was (updating its entries' group field to match).
func (l *Library) SaveVaultGroup(was string, g VaultGroup) error {
	g.Name, g.Note = cleanGroup(g.Name), strings.TrimSpace(g.Note)
	if g.Name == "" {
		return ErrVaultGroupName
	}
	old, hadOld := l.vaultGroup(was)
	if was == "" {
		hadOld = false
	}
	if other, ok := l.vaultGroup(g.Name); ok && (!hadOld || !strings.EqualFold(other.Name, old.Name)) {
		return fmt.Errorf("%s: %w", g.Name, ErrVaultGroupExists)
	}
	dir := filepath.Join(l.Root, VaultDir, VaultGroupsDir)
	if err := l.FS.MkdirAll(dir); err != nil {
		return err
	}
	file := old.file
	if file == "" || !strings.EqualFold(old.Name, g.Name) {
		slug := strings.TrimLeft(Slug(g.Name), ".-")
		if slug == "" {
			slug = "group"
		}
		file = slug + ".json"
		for i := 2; ; i++ {
			if _, err := l.FS.Stat(filepath.Join(dir, file)); err != nil {
				break
			}
			file = fmt.Sprintf("%s-%d.json", slug, i)
		}
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	if err := l.FS.WriteFile(filepath.Join(dir, file), append(b, '\n')); err != nil {
		return err
	}
	if hadOld && old.file != "" && old.file != file {
		if err := l.FS.Remove(filepath.Join(dir, old.file)); err != nil {
			return err
		}
	}
	if hadOld && old.Name != g.Name {
		for _, v := range l.Vault() {
			if strings.EqualFold(v.Group, old.Name) {
				v.Group = g.Name
				if err := l.writeVaultEntry(v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// DeleteVaultGroup removes the group named name while keeping its entries ungrouped.
func (l *Library) DeleteVaultGroup(name string) error {
	g, ok := l.vaultGroup(name)
	if !ok {
		return nil
	}
	for _, v := range l.Vault() {
		if strings.EqualFold(v.Group, g.Name) {
			v.Group = ""
			if err := l.writeVaultEntry(v); err != nil {
				return err
			}
		}
	}
	if g.file != "" {
		return l.FS.Remove(filepath.Join(l.Root, VaultDir, VaultGroupsDir, g.file))
	}
	return nil
}

// MoveVaultEntries assigns each entry in ids to group ("" for ungrouped).
func (l *Library) MoveVaultEntries(ids []string, group string) error {
	group = cleanGroup(group)
	if g, ok := l.vaultGroup(group); ok {
		group = g.Name
	}
	for _, id := range ids {
		if !validVaultID(id) {
			return fmt.Errorf("%q: %w", id, ErrVaultName)
		}
		v, err := l.readVaultEntry(id)
		if err != nil {
			return err
		}
		v.Group = group
		if err := l.writeVaultEntry(v); err != nil {
			return err
		}
	}
	return nil
}
