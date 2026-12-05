package caret

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestKinds: every caret has a name, Slime first and the line after it, and a kind past the last has none.
func TestKinds(t *testing.T) {
	if Name(KindSlime) != "Slime" || Name(KindLine()) != "line" {
		t.Fatalf("Slime %q, the line %q", Name(KindSlime), Name(KindLine()))
	}
	if Count() != KindFirstFX+Kind(len(Presets)) {
		t.Fatalf("%d carets for %d presets", Count(), len(Presets))
	}
	for k := Kind(0); k < Count(); k++ {
		if Name(k) == "" {
			t.Fatalf("caret %d has no name", k)
		}
	}
	if Name(Count()) != "" || Name(-1) != "" {
		t.Fatal("an out-of-range caret has a name")
	}
}

// TestPresetsAreTheirOwn: each preset makes a caret of its own, which moves with the page and starts clean when
// asked, without being drawn first.
func TestPresetsAreTheirOwn(t *testing.T) {
	for _, p := range Presets {
		a, b := p.Make(), p.Make()
		if a == nil || b == nil {
			t.Fatalf("%s made nothing", p.Name)
		}
		a.Shift(12)
		a.Reset()
	}
}

// TestSlimeRests: the jelly, left alone, breathes and then stands still: what it holds settles, as the window that
// stops asking for frames needs (#188).
func TestSlimeRests(t *testing.T) {
	s := NewSlime()
	r := ui.Rect{X: 10, Y: 20, W: 8, H: 18}
	s.moved(r, ui.Rect{X: 40, Y: 20, W: 8, H: 18})
	now := time.Unix(0, 0)
	for i := 0; i < 600; i++ {
		now = now.Add(16 * time.Millisecond)
		s.step(now, 0.016, float64(i)*0.016, 8)
	}
	if s.flying {
		t.Fatal("the jelly is still flying after ten seconds")
	}
	if Breathes <= 0 {
		t.Fatal("the jelly does not breathe")
	}
}

// TestPS3GlidesAndRests: the PS3's caret glides to where the caret went, its streak's end after it, and left alone
// it breathes for a while and then holds, asking for no more frames (#701).
func TestPS3GlidesAndRests(t *testing.T) {
	c := newPS3()
	at := ui.Rect{X: 20, Y: 20, W: 2, H: 18}
	tt := ui.NewTester(func(cx *ui.Context) {
		ui.Box(cx).Size(400, 100).Draw(func(p *ui.Painter, _ ui.Rect) { c.Draw(p, Frame{R: at, CW: 8, Dark: true}, Kick{}) })
	}, 400, 100)
	tt.Frame()
	if c.x != 20 {
		t.Fatalf("placed at %v, want 20", c.x)
	}
	at.X = 120 // along the line
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	if c.x <= 20 || c.x >= 120 {
		t.Fatalf("a frame after the caret moved it is at %v: it should be on its way", c.x)
	}
	if c.tail >= c.x {
		t.Fatalf("its streak's end %v is not behind it at %v", c.tail, c.x)
	}
	tt.Advance(time.Second)
	if c.x != 120 || c.tail != 120 {
		t.Fatalf("after a second at %v, its streak's end at %v: want 120", c.x, c.tail)
	}
	at.Y = 400 // many lines down: there at once
	tt.Frame()
	if c.y != 400 {
		t.Fatalf("a jump of lines glided: y %v", c.y)
	}
	tt.Advance(ps3Breath*ps3Breaths*time.Second + 2*time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("still after its breaths, it asks for frames")
	}
}
