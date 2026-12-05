package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// TestStrandShape: the chosen tile is at the strand's front, square on; the tiles after it go right and away, and
// those before it left and away, each turned and twisted further the further along it is, never past edge on.
func TestStrandShape(t *testing.T) {
	g := strandGeomAt(1)
	at := strandAt(0, g)
	if at.x != 0 || at.y != 0 || at.z != 0 || at.yaw != 0 || at.twist != 0 || at.face != 1 {
		t.Fatalf("the chosen tile is at %+v, not square on at the front", at)
	}
	prev := at
	for s := float32(0.5); s <= 12; s += 0.5 {
		p := strandAt(s, g)
		if p.x <= prev.x || p.z >= prev.z || p.y > prev.y {
			t.Fatalf("tile %v at %+v is not further right, up and away than %+v", s, p, prev)
		}
		if p.yaw <= prev.yaw || p.twist <= prev.twist || p.face >= prev.face {
			t.Fatalf("tile %v at %+v does not turn further than %+v", s, p, prev)
		}
		if p.twist >= 90 || p.yaw >= 90 || p.face <= 0 {
			t.Fatalf("tile %v at %+v is turned past edge on", s, p)
		}
		prev = p
	}
	prev = at
	for s := float32(-0.5); s >= -6; s -= 0.5 {
		p := strandAt(s, g)
		if p.x >= prev.x || p.z >= prev.z || p.y < prev.y {
			t.Fatalf("tile %v at %+v is not further left, down and away than %+v", s, p, prev)
		}
		if p.twist >= prev.twist || p.twist <= -90 || p.face >= prev.face || p.face <= 0 {
			t.Fatalf("tile %v at %+v does not turn as it should, after %+v", s, p, prev)
		}
		prev = p
	}
	// the tiles are a tile's length and a little apart along the strand, wherever it heads
	a, b := strandAt(3, g), strandAt(4, g)
	if d := float32(dist3(a, b)); d < g.tile || d > g.tile*g.gap*1.05 {
		t.Fatalf("tiles 3 and 4 are %v apart, a tile being %v", d, g.tile)
	}
}

// dist3 is how far apart the middles of two tiles are.
func dist3(a, b strandPose) float64 {
	dx, dy, dz := float64(a.x-b.x), float64(a.y-b.y), float64(a.z-b.z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// TestStrandProject: the chosen tile shows where it is put, at its size; a tile along the strand shows smaller,
// nearer the camera's point, and its corners squeezed as it twists.
func TestStrandProject(t *testing.T) {
	g := strandGeomAt(1)
	dx, dy := float32(-500), float32(80)
	x, y, ok := strandProject(strandAt(0, g), 0, 0, dx, dy, g.dist)
	if !ok || abs32(x-dx) > 1e-3 || abs32(y-dy) > 1e-3 {
		t.Fatalf("the chosen tile's middle shows at %v, %v, not %v, %v", x, y, dx, dy)
	}
	if x, _, _ := strandProject(strandAt(0, g), g.tile/2, 0, dx, dy, g.dist); abs32(x-dx-g.tile/2) > 1e-3 {
		t.Fatalf("the chosen tile's right edge shows at %v, not %v", x, dx+g.tile/2)
	}
	height := func(s float32) float32 {
		p := strandAt(s, g)
		_, top, _ := strandProject(p, 0, -g.tile/2, dx, dy, g.dist)
		_, bottom, _ := strandProject(p, 0, g.tile/2, dx, dy, g.dist)
		return bottom - top
	}
	if h0, h3 := height(0), height(3); abs32(h0-g.tile) > 1e-3 || h3 <= 0 || h3 > h0*0.5 {
		t.Fatalf("a tile shows %v high at the front and %v three along", h0, h3)
	}
	x6, y6, _ := strandProject(strandAt(6, g), 0, 0, dx, dy, g.dist)
	if x6 <= dx || abs32(x6) > abs32(dx)+6*g.tile || y6 >= dy {
		t.Fatalf("the sixth tile shows at %v, %v: not right of and above the chosen one, toward the camera's point", x6, y6)
	}
}

// TestStrandWindow: only the tiles near the chosen one are built, however many there are, and those built are drawn
// from the farthest to the nearest.
func TestStrandWindow(t *testing.T) {
	for _, c := range []struct {
		at        float32
		total     int
		from, to  int
		mostBuilt int
	}{{0, 3, 0, 3, 3}, {0, 500, 0, 11, 11}, {250, 500, 248, 261, 13}, {250.5, 500, 248, 261, 13}, {499, 500, 497, 500, 3}} {
		from, to := strandWindow(c.at, c.total)
		if from != c.from || to != c.to || to-from > c.mostBuilt {
			t.Errorf("strandWindow(%v, %d) = %d, %d; want %d, %d", c.at, c.total, from, to, c.from, c.to)
		}
		if f := strandFade(float32(from-1) - c.at); from > 0 && f > 0.01 {
			t.Errorf("at %v, the tile before the window shows %v", c.at, f)
		}
		if f := strandFade(float32(to) - c.at); to < c.total && f > 0.01 {
			t.Errorf("at %v, the tile after the window shows %v", c.at, f)
		}
	}
	g := strandGeomAt(1)
	var poses []strandPose
	for s := float32(-3); s <= 8; s++ {
		poses = append(poses, strandAt(s, g))
	}
	order := strandOrder(poses)
	if last := order[len(order)-1]; last != 3 {
		t.Fatalf("the tile drawn last is %d, not the chosen one", last)
	}
	for i := 1; i < len(order); i++ {
		if poses[order[i]].z < poses[order[i-1]].z {
			t.Fatalf("tile %d is drawn after the nearer %d", order[i], order[i-1])
		}
	}
}

// strandApp is an app on the cross's files, in All files, with n files in the vault; still, with reduced motion,
// unless it glides: the CPU renderer of the tests draws the tiles in perspective slowly, frame after frame.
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
// file's card, and Escape comes out of the folder, as on the column. A vault of hundreds builds a few tiles.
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

// TestFilesStrandClicks: a click on a tile chooses it, a click on it chosen opens it, a folder opens in place and ←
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
