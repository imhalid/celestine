package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The vault: small files kept for themselves, not in a page (an SSH key, a keystore, a script, a config file, #674).
// It is a folder of the library's top, which the loader passes over as it passes over any folder without a
// collection.json, and which the sync carries as it carries every file of the library: sealed on the device before
// it goes, so the server holds no name and no byte of it that it can read.
//
// Each file is an entry, a folder of the vault of its own: its bytes in VaultData, and in VaultEntryFile what is
// known of it - the name it is downloaded under, its group, what it is for, its tags. One entry changed on two
// devices is one folder's conflict; two entries changed on two devices are none.

// VaultDir is the vault's folder, at the library's top. The dot keeps it from ever being taken for a collection,
// whose folders never start with one.
const VaultDir = ".files"

const (
	// VaultEntryFile is the file of an entry that says what it is.
	VaultEntryFile = "entry.json"
	// VaultData is the file of an entry that holds its bytes.
	VaultData = "data"
)

// VaultEntry is a file of the vault and what is known of it.
type VaultEntry struct {
	ID    string    `json:"-"` // its folder's name in the vault
	Name  string    `json:"name"`
	Group string    `json:"group,omitempty"`
	Note  string    `json:"note,omitempty"` // what it is for
	Tags  []string  `json:"tags,omitempty"`
	Added time.Time `json:"added"`
	Size  int64     `json:"-"` // of its bytes
	Mod   time.Time `json:"-"` // when its bytes were written
}

// ErrVaultName is a name that cannot be a file's name: empty, "." or "..", with a path in it, or with spaces
// around it.
var ErrVaultName = errors.New("not a file name")

// ValidVaultName says whether name can be the name a file of the vault is downloaded under: one file, no folder,
// nothing that leaves the folder it is saved in.
func ValidVaultName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || !SafeName(name) {
		return false
	}
	return name == strings.TrimSpace(name)
}

// validVaultID says whether id can be an entry's folder: one folder of the vault, not hidden.
func validVaultID(id string) bool {
	return id != "" && !strings.HasPrefix(id, ".") && !strings.ContainsAny(id, `/\`) && SafeName(id)
}

// vaultDir is the folder of the entry id.
func (l *Library) vaultDir(id string) string { return filepath.Join(l.Root, VaultDir, id) }

// Vault is the vault's entries: by group, the ones of no group last, and by name in each (case aside). A folder
// whose entry cannot be read, or that holds no bytes, is passed over.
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

// readVaultEntry is the entry in the folder id.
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
	if !ValidVaultName(v.Name) { // written by hand, or by a newer app: a name that can be saved
		v.Name = id
	}
	v.ID, v.Size, v.Mod = id, fi.Size(), fi.ModTime()
	v.Group, v.Tags = cleanGroup(v.Group), cleanTags(v.Tags)
	return v, nil
}

// cleanGroup is a group's name as it is kept: its spaces around it gone.
func cleanGroup(g string) string { return strings.TrimSpace(g) }

// cleanTags are tags as they are kept: each without its spaces around it or a "#" before it, none empty, and none
// twice (case aside).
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

// AddToVault keeps data in the vault as a new entry named name, in group. A file over MaxFileBytes is refused, as
// the server would refuse it. Two entries may have the same name: two servers' keys are both "id_ed25519".
func (l *Library) AddToVault(name, group string, data []byte, now time.Time) (VaultEntry, error) {
	if !ValidVaultName(name) {
		return VaultEntry{}, fmt.Errorf("%q: %w", name, ErrVaultName)
	}
	if len(data) > MaxFileBytes {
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
	if g, ok := l.vaultGroup(group); ok { // named as the group is
		group = g.Name
	}
	v := VaultEntry{ID: filepath.Base(dir), Name: name, Group: group, Added: now.UTC().Truncate(time.Second)}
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

// writeVaultEntry writes what is known of v into its folder.
func (l *Library) writeVaultEntry(v VaultEntry) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return l.FS.WriteFile(filepath.Join(l.vaultDir(v.ID), VaultEntryFile), append(b, '\n'))
}

// SaveVaultEntry keeps v's name, group, note and tags as its entry's; its bytes are not touched.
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
	was.Name, was.Group, was.Note, was.Tags = v.Name, cleanGroup(v.Group), strings.TrimSpace(v.Note), cleanTags(v.Tags)
	return l.writeVaultEntry(was)
}

// ReadVaultData is the bytes of the entry id.
func (l *Library) ReadVaultData(id string) ([]byte, error) {
	if !validVaultID(id) {
		return nil, fmt.Errorf("%q: %w", id, ErrVaultName)
	}
	return l.FS.ReadFile(filepath.Join(l.vaultDir(id), VaultData))
}

// TrashVaultEntry moves the entry id, its bytes and what is known of it, to the trash, from which it comes back to
// the vault (Restore) for TrashDays.
func (l *Library) TrashVaultEntry(id string) (*TrashItem, error) {
	v, err := l.readVaultEntry(id)
	if err != nil || !validVaultID(id) {
		return nil, fmt.Errorf("%q: %w", id, errors.Join(ErrVaultName, err))
	}
	return l.MoveToTrash(l.vaultDir(id), TrashItem{Kind: "vault", Title: v.Name, Where: v.Group})
}

// restoreVault puts an entry of the vault back in it, under a folder of its own name or a free one beside it.
func (l *Library) restoreVault(item *TrashItem) error {
	root := filepath.Join(l.Root, VaultDir)
	if err := l.FS.MkdirAll(root); err != nil {
		return err
	}
	_, err := l.putBack(item, root, filepath.Base(item.From))
	return err
}

// VaultGroupsDir is the vault's folder of its groups: a file a group, with its name and what it is for. A group is
// named by its entries too; a file gives it a description, and keeps it while it holds no file.
const VaultGroupsDir = ".groups"

// VaultGroup is a group of the vault's files.
type VaultGroup struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"` // what it is for
	file string // its file in VaultGroupsDir, "" for a group only its entries name
}

var (
	// ErrVaultGroupName is a group with no name.
	ErrVaultGroupName = errors.New("a group needs a name")
	// ErrVaultGroupExists is a group made, or renamed, with the name another group has.
	ErrVaultGroupExists = errors.New("a group of that name is there already")
)

// VaultGroups are the vault's groups, by name (case aside): those with a file, and those only entries name.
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

// vaultGroup is the group named name (case aside), and whether there is one.
func (l *Library) vaultGroup(name string) (VaultGroup, bool) {
	for _, g := range l.VaultGroups() {
		if strings.EqualFold(g.Name, name) {
			return g, true
		}
	}
	return VaultGroup{}, false
}

// SaveVaultGroup keeps g: a new group when was is "", else the group named was, renamed to g's name (its files
// with it) and given g's note.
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
	if hadOld && old.Name != g.Name { // its files follow it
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

// DeleteVaultGroup takes the group name away: its files stay in the vault, in no group.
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

// MoveVaultEntries puts the entries ids into group ("" for none), named as the group is when there is one.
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
