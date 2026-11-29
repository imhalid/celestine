package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// newWideTestApp is newTestApp in a window wide enough for the Files screen's table to show every column.
func newWideTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(testLibrary(t, "metin"))
	a.noSound = true
	t.Cleanup(a.stamping.Wait)
	tt := ui.NewTester(a.view, 1500, 1000)
	a.clipRead = tt.Clipboard
	tt.Advance(50 * time.Millisecond)
	return a, tt
}

// waitVault advances the window until the vault holds n entries, as files dropped on it are read away from the
// window and kept through a.do.
func waitVault(t *testing.T, a *app, tt *ui.Tester, n int) []VaultEntry {
	t.Helper()
	for i := 0; i < 200; i++ {
		if got := a.lib.Vault(); len(got) == n {
			tt.Advance(100 * time.Millisecond)
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the vault holds %d entries, want %d", len(a.lib.Vault()), n)
	return nil
}

// tempFile writes a file named name holding text into a folder of its own, and gives its path.
func tempFile(t *testing.T, name, text string) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// center is the middle of the first element showing, or labeled, s.
func center(t *testing.T, tt *ui.Tester, s string) (float32, float32) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q on the screen: %v", s, tt.Texts())
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// dragPointer drags what is at (x, y) to (x2, y2) with the pointer, in steps, as a hand does.
func dragPointer(tt *ui.Tester, x, y, x2, y2 float32) {
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		f := float32(i) / 8
		tt.Move(x+(x2-x)*f, y+(y2-y)*f)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(x2, y2)
	tt.Advance(100 * time.Millisecond)
}

// vaultGroupOf is the group of the vault's file named name.
func vaultGroupOf(a *app, name string) string {
	for _, v := range a.lib.Vault() {
		if v.Name == name {
			return v.Group
		}
	}
	return "<none>"
}

// The Files screen (#674): its button at the foot of the sidebar opens it; files dropped on it are kept in the
// vault; a group is made with its description and shown; the table's files dragged onto a group move into it, the
// files chosen with them; a header sorts the table; a click on a file opens its card, with its text shown, or a
// secret's hidden until asked for; a file moved to the trash from its card comes back by the toast's Undo; agents
// cannot open the screen.
func TestVaultScreen(t *testing.T) {
	a, tt := newWideTestApp(t)
	if err := tt.Click(locales.FilesTitle()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !a.pane().filesOpen || !tt.HasText(locales.FilesEmpty()) {
		t.Fatalf("the Files screen: %v", tt.Texts())
	}
	if a.paneTitleOf(a.pane()) != locales.FilesTitle() || a.here() != (place{kind: "files"}) {
		t.Fatalf("the pane's title %q, its place %+v", a.paneTitleOf(a.pane()), a.here())
	}

	// files dropped on the screen go into the vault, in no group
	x, y := center(t, tt, locales.FilesEmpty())
	if !tt.DragFiles(x, y) || !tt.HasText(locales.FilesDropHere()) {
		t.Fatalf("dragging files over the screen does not show it takes them: %v", tt.Texts())
	}
	tt.DropFiles(x, y, tempFile(t, "id_ed25519", "-----BEGIN OPENSSH PRIVATE KEY-----\nabc"), tempFile(t, "deploy.sh", "#!/bin/sh\necho deploying"))
	got := waitVault(t, a, tt, 2)
	if got[0].Name != "deploy.sh" || got[1].Name != "id_ed25519" || got[0].Group != "" {
		t.Fatalf("dropped: %+v", got)
	}

	// a group with its description, made from the groups' column, and shown
	if err := tt.Click(locales.FilesNewGroup()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	a.vault.ged.g.Name, a.vault.ged.g.Note = "Servers", "SSH keys of the boxes"
	tt.Frame()
	if err := tt.Click(locales.CommonSave()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.vault.ged.open || a.pane().files.scope != "Servers" || !tt.HasText("SSH keys of the boxes") {
		t.Fatalf("the new group: scope %q, %v", a.pane().files.scope, tt.Texts())
	}

	// every file again; the key dragged from the table onto the group moves into it
	if err := tt.Click(locales.FilesAllFiles()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	x, y = center(t, tt, "id_ed25519")
	gx, gy := center(t, tt, "Servers")
	dragPointer(tt, x, y, gx, gy)
	tt.Advance(200 * time.Millisecond)
	if g := vaultGroupOf(a, "id_ed25519"); g != "Servers" {
		t.Fatalf("dragged onto the group: in %q", g)
	}

	// the files chosen go together: both dragged onto the files of no group
	ids := map[any]bool{}
	for _, v := range a.lib.Vault() {
		ids[v.ID] = true
	}
	// the toolbar's line swaps Upload for the actions of the files chosen, at its own height, the table staying put
	tx, ty := center(t, tt, locales.FilesColName())
	a.pane().files.table.Selected = ids
	tt.Advance(400 * time.Millisecond)
	if _, ok := tt.Find(locales.FilesUpload()); ok || !tt.HasText(locales.FilesMoveTo()) {
		t.Fatalf("the files chosen: %v", tt.Texts())
	}
	if x2, y2 := center(t, tt, locales.FilesColName()); x2 != tx || y2 != ty {
		t.Fatalf("the table moved as files were chosen: (%v, %v) to (%v, %v)", tx, ty, x2, y2)
	}
	// and the table ends under its rows: two groups' headings and two rows, not the window's foot
	if tb, ok := tt.AccessByRole(ui.RoleTable, locales.FilesTitle()); !ok || tb.Bounds.H > 250 {
		t.Fatalf("the table's height: %+v", tb.Bounds)
	}
	x, y = center(t, tt, "deploy.sh")
	gx, gy = center(t, tt, locales.FilesNoGroup())
	dragPointer(tt, x, y, gx, gy)
	tt.Advance(200 * time.Millisecond)
	if vaultGroupOf(a, "id_ed25519") != "" || vaultGroupOf(a, "deploy.sh") != "" {
		t.Fatalf("the chosen files did not move together: %+v", a.lib.Vault())
	}

	// a header sorts the table
	if err := tt.Click(locales.FilesColSize()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if s := a.pane().files.table.Sort; len(s) == 0 || s[0].Column != "size" {
		t.Fatalf("the sort: %+v", s)
	}

	// a click on a file opens its card: a script's text is shown, a private key's hidden until asked for
	if err := tt.Click("deploy.sh"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !a.vault.card.open || !tt.HasText("echo deploying") {
		t.Fatalf("the script's card: %v", tt.Texts())
	}
	a.vault.card = vaultCard{}
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click("id_ed25519"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !a.vault.card.open || tt.HasText("OPENSSH") || !tt.HasText(locales.FilesSecretHidden()) {
		t.Fatalf("the key's card shows it: %v", tt.Texts())
	}
	if err := tt.Click(locales.FilesShow()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("OPENSSH") {
		t.Fatalf("the key is not shown when asked for: %v", tt.Texts())
	}

	// its Edit opens the edit dialog over the card, and Escape closes that alone
	if err := tt.Click(locales.FilesEditShort()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if !a.vault.ed.open || !a.vault.card.open || !tt.HasText(locales.FilesEditTitle()) {
		t.Fatalf("the edit dialog over the card: edit %v, card %v", a.vault.ed.open, a.vault.card.open)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(400 * time.Millisecond)
	if a.vault.ed.open || !a.vault.card.open {
		t.Fatalf("Escape: edit %v, card %v", a.vault.ed.open, a.vault.card.open)
	}

	// moved to the trash from its card, and back by the toast's Undo
	if err := tt.Click(msg("moveToTrash")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	if len(a.lib.Vault()) != 1 || a.vault.card.open {
		t.Fatalf("not moved to the trash: %d files, card %v", len(a.lib.Vault()), a.vault.card.open)
	}
	if err := tt.Click(locales.CommonUndo2()); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if got := a.lib.Vault(); len(got) != 2 || !slices.ContainsFunc(got, func(v VaultEntry) bool { return v.Name == "id_ed25519" }) {
		t.Fatalf("not back: %+v", got)
	}

	// an agent may not open it
	for _, it := range a.commands() {
		if (it.id == "files_title" || it.id == "panes_filesBeside") && mcpMayRun(it) {
			t.Errorf("an agent may run %q", it.id)
		}
	}

	// another screen closes it
	a.openTrash()
	tt.Advance(100 * time.Millisecond)
	if a.pane().filesOpen {
		t.Fatal("the Files screen stayed open under the trash")
	}
}

// A file's kind is read from its name: its glyph and color, and the table's Type (#674).
func TestVaultKinds(t *testing.T) {
	for name, want := range map[string]vaultKind{
		"id_ed25519": kindKey, "id_rsa.pub": kindKey, "release.jks": kindKey, "known_hosts": kindKey,
		"deploy.sh": kindScript, ".env": kindConfig, ".env.production": kindConfig, "app.yaml": kindConfig,
		"logo.PNG": kindImage, "notes.md": kindDoc, "dump.sql": kindData, "backup.tar.gz": kindArchive, "blob": kindOther,
	} {
		if got := vaultKindOf(name); got != want {
			t.Errorf("%s: kind %d, want %d", name, got, want)
		}
	}
	if got := vaultType("release.jks"); got != "JKS" {
		t.Errorf("the type of release.jks: %q", got)
	}
	if got := vaultType("id_ed25519"); got != locales.FilesKindKey() {
		t.Errorf("the type of id_ed25519: %q", got)
	}
	// what the card hides until it is asked for
	for name, text := range map[string]string{"id_ed25519": "", ".env.local": "", "keys.txt": "Store password : 7bea", "notes.md": "Şifre yöneticisi", "ci.yaml": "TOKEN: abc"} {
		if !vaultSecret(name, vaultKindOf(name), text) {
			t.Errorf("%s is shown", name)
		}
	}
	for name, text := range map[string]string{"id_rsa.pub": "ssh-ed25519 AAAA", "deploy.sh": "echo deploying", "notes.md": "a list"} {
		if vaultSecret(name, vaultKindOf(name), text) {
			t.Errorf("%s is hidden", name)
		}
	}
}

// In a small window (#674): the line of the files chosen keeps its actions inside the window, as their icons, and
// a file's card is no taller than the window, its buttons on it.
func TestVaultSmallWindow(t *testing.T) {
	a := newApp(testLibrary(t, "metin"))
	a.noSound = true
	t.Cleanup(a.stamping.Wait)
	const w, h = 820, 560
	tt := ui.NewTester(a.view, w, h)
	tt.Advance(50 * time.Millisecond)
	a.openFiles()
	tt.Advance(300 * time.Millisecond)
	text := "line\n"
	for i := 0; i < 6; i++ {
		text += text
	}
	x, y := center(t, tt, locales.FilesEmpty())
	tt.DropFiles(x, y, tempFile(t, "notes.txt", text), tempFile(t, "release.jks", "\x00bin"))
	got := waitVault(t, a, tt, 2)
	a.pane().files.table.Selected = map[any]bool{got[0].ID: true, got[1].ID: true}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	for _, s := range []string{locales.FilesMoveTo(), locales.FilesDownloadShort(), msg("moveToTrash")} {
		if r, ok := tt.Find(s); !ok || r.X+r.W > w {
			t.Fatalf("%q off the window: %+v %v", s, r, ok)
		}
	}
	a.pane().files.table.Selected = nil
	a.openVaultCard(got[0])
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if !a.vault.card.open || !tt.HasText(locales.FilesPreview()) {
		t.Fatalf("the card is not open: %v", tt.Texts())
	}
	if r, ok := tt.Find(locales.FilesEditShort()); !ok || r.Y+r.H > h {
		t.Fatalf("the card's Edit off the window: %+v %v", r, ok)
	}
}

// The Files screen beside itself (#674): each pane has its own table, group and files chosen, so that a second
// pane opened beside the first builds (one table bound to two panes broke the window) and shows a group of its own.
func TestVaultBesideItself(t *testing.T) {
	a, tt := newWideTestApp(t)
	a.openFiles()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	x, y := center(t, tt, locales.FilesEmpty())
	tt.DropFiles(x, y, tempFile(t, "a.txt", "hi"), tempFile(t, "b.sh", "echo"))
	got := waitVault(t, a, tt, 2)
	first := a.pane()
	first.files.table.Selected = map[any]bool{got[0].ID: true}
	a.openInSide(place{kind: "files"})
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if a.crashOpen || tt.HasText("Handle bound to two controls") {
		t.Fatalf("the second Files pane broke the window: %v", tt.Texts())
	}
	second := a.pane()
	if second == first || !second.filesOpen || len(second.files.table.Selected) != 0 {
		t.Fatalf("the second pane: %+v", second.files)
	}
	n := 0
	for _, s := range tt.Texts() {
		if s == locales.FilesAllFiles() {
			n++
		}
	}
	if n < 4 { // each pane's item, as its label and its text
		t.Fatalf("both panes show the screen: %v", tt.Texts())
	}
}
