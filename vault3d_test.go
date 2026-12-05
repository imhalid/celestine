package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestStrandShape: the strand comes from the lower left, near, and runs to the upper right, away; the chosen file's
// middle blade faces the viewer, and within a few files the twist shows the strand's back.
func TestStrandShape(t *testing.T) {
	g := strandGeomAt(1, 600)
	prevX, prevY, prevF := float32(-1e9), float32(1e9), float32(1e9)
	for l := float32(-300); l <= 1200; l += 50 {
		x, y, z := strandCenter(l, g)
		px, py, f, ok := strandProject([3]float32{x, y, z}, g)
		if !ok {
			t.Fatalf("the strand at %v is behind the viewer", l)
		}
		if px <= prevX || py >= prevY+g.half || f >= prevF {
			t.Fatalf("at %v the strand shows at %v, %v (%v as large): not right of, over and smaller than before", l, px, py, f)
		}
		prevX, prevY, prevF = px, py, f
	}
	if b := strandBladeAt(0, g.half, 0, 0, g); b.face < 0.9 {
		t.Fatalf("the chosen file's middle blade faces the viewer %v", b.face)
	}
	back := false
	for l := float32(0); l < 4*g.fileLen(); l += g.pitch {
		back = back || strandBladeAt(l, g.half, 0, 0, g).face < -0.5
	}
	if !back {
		t.Fatal("the strand never shows its back: it does not twist")
	}
}

// TestStrandProject: the chosen file's middle shows where it is put, at its size; a point away shows smaller, toward
// the vanishing point, and one at the viewer does not show.
func TestStrandProject(t *testing.T) {
	g := strandGeomAt(1, 600)
	if x, y, f, ok := strandProject([3]float32{0, 0, 0}, g); !ok || x != 0 || y != 0 || f != 1 {
		t.Fatalf("the middle shows at %v, %v, %v as large", x, y, f)
	}
	if x, _, f, _ := strandProject([3]float32{100, 0, -g.dist}, g); f != 0.5 || x != 50 {
		t.Fatalf("a point as far again shows at %v, %v as large", x, f)
	}
	if _, _, _, ok := strandProject([3]float32{0, 0, g.dist}, g); ok {
		t.Fatal("a point at the viewer shows")
	}
	if strandFog(1) != 1 || strandFog(strandNear) != 0 || strandFog(strandFar) != 0 {
		t.Fatalf("the fog is %v, %v, %v", strandFog(1), strandFog(strandNear), strandFog(strandFar))
	}
	if strandLift(0) != 1 || strandLift(1) != 0 {
		t.Fatalf("the chosen file swells %v and its neighbour %v", strandLift(0), strandLift(1))
	}
}

// TestStrandWindow: only the files near the chosen one have posts and boxes, however many there are.
func TestStrandWindow(t *testing.T) {
	for _, c := range []struct {
		at       float32
		total    int
		from, to int
	}{
		{0, 3, 0, 3},
		{0, 200, 0, strandAhead + 1},
		{50, 200, 50 - strandBehind, 50 + strandAhead + 1},
		{50.5, 200, 50 - strandBehind, 51 + strandAhead + 1},
		{199, 200, 199 - strandBehind, 200},
	} {
		if from, to := strandWindow(c.at, c.total); from != c.from || to != c.to {
			t.Errorf("strandWindow(%v, %d) = %d, %d; want %d, %d", c.at, c.total, from, to, c.from, c.to)
		}
	}
}

// strandApp is an app on the cross's files, in All files, with n files in the vault; still, with reduced motion,
// unless it glides: the CPU renderer of the tests paints the strand slowly, frame after frame.
func strandApp(t *testing.T, n int, glides bool) (*app, *ui.Tester) {
	t.Helper()
	a, tt := crossApp(t)
	withLang(t, "en")
	// a still clock: the window's top asks for a frame as its minute turns, not in the test (crossTop)
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)
	a.clock = func() time.Time { return now }
	a.settings.ReduceMotion = !glides
	if err := a.lib.SaveVaultGroup("", VaultGroup{Name: "Servers"}); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		group := ""
		if i == 0 {
			group = "Servers"
		}
		if _, err := a.lib.AddToVault(fmt.Sprintf("file%03d.txt", i), group, []byte("hello"), a.clock()); err != nil {
			t.Fatal(err)
		}
	}
	a.openFiles()
	tt.Frame()
	tt.Advance(time.Second)
	crossOpen(t, a, tt, locales.FilesAllFiles())
	tt.Advance(time.Second)
	return a, tt
}

// strandRow is the tile chosen in the column open on the cross.
func strandRow(a *app) int {
	cs := &a.pane().crossState
	return cs.crossRows[strings.Join(append([]string{cs.crossCat}, cs.crossFolders...), "/")]
}

// TestFilesStrandKeys: the files lie along the strand; ↓ and ↑ move the choice, the wheel steps it, Return shows the
// file's card, and Escape comes out of the folder, as on the column. A vault of hundreds builds boxes for a few files.
func TestFilesStrandKeys(t *testing.T) {
	a, tt := strandApp(t, 200, false)
	if len(a.pane().crossFolders) != 1 || !tt.HasText("file000.txt") || !tt.HasText("file005.txt") {
		t.Fatalf("not in All files on the strand: %v, %v", a.pane().crossFolders, tt.Texts())
	}
	if n := a.pane().crossBuilt; n == 0 || n > 16 {
		t.Fatalf("%d tiles built of 200", n)
	}
	if tt.HasText("file020.txt") {
		t.Fatal("a tile far along the strand is built")
	}
	press(tt, ui.KeyDown)
	press(tt, ui.KeyDown)
	if r := strandRow(a); r != 2 {
		t.Fatalf("↓ twice chose tile %d", r)
	}
	press(tt, ui.KeyUp)
	if r := strandRow(a); r != 1 {
		t.Fatalf("↑ chose tile %d", r)
	}
	// the wheel steps along the strand, a notch a tile
	tt.Wheel(600, 400, 0, 120)
	tt.Advance(400 * time.Millisecond)
	tt.Wheel(600, 400, 0, 120)
	tt.Advance(400 * time.Millisecond)
	if r := strandRow(a); r != 3 {
		t.Fatalf("two notches of the wheel chose tile %d, not 3", r)
	}
	press(tt, ui.KeyEnd)
	if r := strandRow(a); r != 199 || !tt.HasText("file199.txt") || a.pane().crossBuilt > 16 {
		t.Fatalf("End chose tile %d, %d built", r, a.pane().crossBuilt)
	}
	press(tt, ui.KeyHome)
	press(tt, ui.KeyDown)
	press(tt, ui.KeyEnter)
	if !a.vault.card.open {
		t.Fatal("Return did not show the file's card")
	}
	if v, _ := a.vaultEntry(a.vault.card.id); v.Name != "file001.txt" {
		t.Fatalf("Return showed the card of %q", v.Name)
	}
	press(tt, ui.KeyEscape)
	if a.vault.card.open {
		t.Fatal("Escape did not close the card")
	}
	press(tt, ui.KeyEscape)
	if len(a.pane().crossFolders) != 0 || a.pane().crossCat != "files" {
		t.Fatalf("Escape did not come out of the folder: %v", a.pane().crossFolders)
	}
}

// TestFilesStrandClicks: a click on a file chooses it, a click on it chosen opens it, a folder opens in place and ←
// comes out of it, and a right click shows the tile's options.
func TestFilesStrandClicks(t *testing.T) {
	a, tt := strandApp(t, 6, false)
	if err := tt.Click("file002.txt"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	if r := strandRow(a); r != 2 || a.vault.card.open {
		t.Fatalf("a click chose tile %d, the card open: %v", r, a.vault.card.open)
	}
	if !tt.HasText(locales.FilesAddedAgo(ago(a.clock(), a.clock()))) {
		t.Fatalf("the panel does not say when the file was put in: %v", tt.Texts())
	}
	if err := tt.Click("file002.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if v, _ := a.vaultEntry(a.vault.card.id); !a.vault.card.open || v.Name != "file002.txt" {
		t.Fatalf("a click on the tile chosen did not show its card: %+v", a.vault.card)
	}
	press(tt, ui.KeyEscape)
	if err := tt.RightClick("file003.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if r := strandRow(a); r != 3 || !strings.Contains(strings.Join(crossOptions(a), "|"), msg("files_downloadShort")) {
		t.Fatalf("a right click chose tile %d, options %v", r, crossOptions(a))
	}
	// the wheel leaves the choice while the options are open, as the keys do, and while the card is
	tt.Wheel(900, 330, 0, 120)
	tt.Advance(300 * time.Millisecond)
	if r := strandRow(a); r != 3 {
		t.Fatalf("the wheel moved the choice to %d under the options", r)
	}
	press(tt, ui.KeyEscape)
	press(tt, ui.KeyEnter)
	if !a.vault.card.open {
		t.Fatal("Return did not show the card")
	}
	tt.Wheel(900, 330, 0, 120)
	tt.Advance(300 * time.Millisecond)
	if r := strandRow(a); r != 3 {
		t.Fatalf("the wheel moved the choice to %d under the card", r)
	}
	press(tt, ui.KeyEscape)
	tt.Wheel(900, 330, 0, 120)
	tt.Advance(300 * time.Millisecond)
	if r := strandRow(a); r != 4 {
		t.Fatalf("the wheel chose tile %d after the card, not 4", r)
	}
	press(tt, ui.KeyLeft)
	if len(a.pane().crossFolders) != 0 {
		t.Fatalf("← did not come out of All files: %v", a.pane().crossFolders)
	}
	crossOpen(t, a, tt, "Servers")
	if filesGroupHere(a.pane()) != "Servers" || !tt.HasText("file000.txt") || tt.HasText("file001.txt") {
		t.Fatalf("the folder did not open on the strand: %v, %v", a.pane().crossFolders, tt.Texts())
	}
	press(tt, ui.KeyEscape)
	if len(a.pane().crossFolders) != 0 {
		t.Fatalf("Escape did not come out of the folder: %v", a.pane().crossFolders)
	}
}

// TestFilesStrandGlides: the strand glides to the tile chosen, asking for frames until it is there, and then asks for
// none; with reduced motion it is there at once.
func TestFilesStrandGlides(t *testing.T) {
	a, tt := strandApp(t, 12, true)
	tt.Advance(5 * time.Second)
	v := a.frameSeq
	tt.Advance(5 * time.Second)
	if a.frameSeq != v {
		t.Fatalf("%d views in five seconds at rest on the strand", a.frameSeq-v)
	}
	tt.Key(0, ui.KeyDown)
	tt.Advance(80 * time.Millisecond)
	if a.frameSeq-v < 3 {
		t.Fatalf("%d views in the strand's glide's first moment", a.frameSeq-v)
	}
	tt.Advance(2 * time.Second)
	v = a.frameSeq
	tt.Advance(5 * time.Second)
	if a.frameSeq != v {
		t.Fatalf("%d views in five seconds after the glide", a.frameSeq-v)
	}
	a.settings.ReduceMotion = true
	tt.Key(0, ui.KeyDown)
	tt.Advance(100 * time.Millisecond)
	v = a.frameSeq
	tt.Advance(5 * time.Second)
	if a.frameSeq != v || strandRow(a) != 2 {
		t.Fatalf("with reduced motion, %d views after a step, at tile %d", a.frameSeq-v, strandRow(a))
	}
}
