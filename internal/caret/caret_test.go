package caret

import (
	"math"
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

// TestPS3LeansAndRests: the PS3's caret goes to where the caret went with its top first and its foot after it, so
// that it leans the way it goes, no more than ps3Lean of its height; its foot sways a little past and back; it is
// there at once for a jump of lines; and left alone it breathes for a while and then holds, asking for no more
// frames (#701).
func TestPS3LeansAndRests(t *testing.T) {
	c := newPS3()
	at := ui.Rect{X: 20, Y: 20, W: 2, H: 18}
	tt := ui.NewTester(func(cx *ui.Context) {
		ui.Box(cx).Size(400, 100).Draw(func(p *ui.Painter, _ ui.Rect) { c.Draw(p, Frame{R: at, CW: 8, Dark: true}, Kick{}) })
	}, 400, 100)
	tt.Frame()
	if c.top.x != 20 || c.foot.x != 20 {
		t.Fatalf("placed at %v and %v, want 20", c.top.x, c.foot.x)
	}
	at.X = 120 // along the line
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	if c.top.x <= 20 || c.top.x >= 120 || c.foot.x >= c.top.x {
		t.Fatalf("on its way its top is at %v and its foot at %v: it should lean forward", c.top.x, c.foot.x)
	}
	lean, past := 0.0, 0.0
	for range 40 {
		tt.Advance(17 * time.Millisecond)
		lean = max(lean, math.Abs(c.foot.x-c.top.x))
		past = max(past, c.foot.x-120)
	}
	if lean > ps3Lean*18+0.01 {
		t.Fatalf("it leaned %v, more than %v", lean, ps3Lean*18)
	}
	if past < 0.3 || past > 10 {
		t.Fatalf("its foot went %v past the caret: want a small give", past)
	}
	if c.top.x != 120 || c.foot.x != 120 {
		t.Fatalf("settled at %v and %v, want 120", c.top.x, c.foot.x)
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

// TestPS3WhileWriting: as letters are written the PS3's caret only bends a little after each one and stands up
// again before the next, never spreading over them (#701).
func TestPS3WhileWriting(t *testing.T) {
	c := newPS3()
	at := ui.Rect{X: 20, Y: 20, W: 2, H: 18}
	kick := Kick{}
	tt := ui.NewTester(func(cx *ui.Context) {
		ui.Box(cx).Size(400, 100).Draw(func(p *ui.Painter, _ ui.Rect) {
			c.Draw(p, Frame{R: at, CW: 9, Dark: true}, kick)
			kick = Kick{}
		})
	}, 400, 100)
	tt.Frame()
	for range 6 { // a letter every 150 ms
		at.X += 9
		kick = Kick{Wrote: 1}
		tt.Frame()
		most := 0.0
		for range 8 {
			tt.Advance(18 * time.Millisecond)
			most = max(most, math.Abs(c.foot.x-c.top.x))
		}
		if most < 0.5 || most > 9 {
			t.Fatalf("a letter written bent it %v: want a little, under a letter", most)
		}
		if math.Abs(c.foot.x-c.top.x) > 1 {
			t.Fatalf("150 ms after a letter it still leans %v", c.foot.x-c.top.x)
		}
	}
}

// TestPS3Blaze: both moving along a line and typing leave a visible PS3 light ribbon behind the caret, fading
// smoothly when still; moving to another line clears the trail (#701).
func TestPS3Blaze(t *testing.T) {
	c := newPS3()
	at := ui.Rect{X: 20, Y: 20, W: 2, H: 18}
	kick := Kick{}
	tt := ui.NewTester(func(cx *ui.Context) {
		ui.Box(cx).Size(400, 100).Draw(func(p *ui.Painter, _ ui.Rect) {
			c.Draw(p, Frame{R: at, CW: 9, Dark: true}, kick)
			kick = Kick{}
		})
	}, 400, 100)
	tt.Frame()
	at.X = 29 // a letter written leaves a short luminous typing trail
	kick = Kick{Wrote: 1}
	tt.Frame()
	if c.blaze <= 0.5 || !c.typing {
		t.Fatalf("a letter written did not leave a typing trail: blaze %v, typing %v", c.blaze, c.typing)
	}
	tt.Advance(2 * time.Second)
	if c.blaze != 0 {
		t.Fatalf("two seconds on the typing trail is %v", c.blaze)
	}
	at.X = 200 // → or a click along the line: longer luminous sweep
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	if c.blaze <= 0.6 || c.typing || c.from >= c.top.x-10 {
		t.Fatalf("a move along the line: blaze %v, typing %v, tail %v, bar %v", c.blaze, c.typing, c.from, c.top.x)
	}
	tt.Advance(80 * time.Millisecond)
	at.X = 120 // reversing direction flips the trail behind the new heading immediately
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	if c.blaze <= 0.6 || c.from <= c.top.x+10 {
		t.Fatalf("a reversed move did not flip the trail: blaze %v, tail %v, bar %v", c.blaze, c.from, c.top.x)
	}
	tt.Advance(2500 * time.Millisecond)
	if c.blaze != 0 {
		t.Fatalf("two and a half seconds on the blaze is %v", c.blaze)
	}
	at.Y, at.X = 38, 100 // the next line clears the trail
	tt.Frame()
	if c.blaze != 0 {
		t.Fatalf("a move to the next line blazed: %v", c.blaze)
	}
}

// ps3Writer is a PS3 caret drawn in a tester, with a letter written or erased at a time.
type ps3Writer struct {
	c     *ps3Caret
	tt    *ui.Tester
	at    ui.Rect
	kick  Kick
	still bool
}

func newPS3Writer(dark bool) *ps3Writer {
	w := &ps3Writer{c: newPS3(), at: ui.Rect{X: 20, Y: 20, W: 2, H: 18}}
	w.tt = ui.NewTester(func(cx *ui.Context) {
		ui.Box(cx).Size(400, 100).Draw(func(p *ui.Painter, _ ui.Rect) {
			w.c.Draw(p, Frame{R: w.at, CW: 9, Dark: dark, Still: w.still}, w.kick)
			w.kick = Kick{}
		})
	}, 400, 100)
	w.tt.Frame()
	return w
}

// write writes a letter, and draws the frame that tells it.
func (w *ps3Writer) write() {
	w.at.X += 9
	w.kick = Kick{Wrote: 1, Edited: true}
	w.tt.Frame()
}

// TestPS3Bloom: a letter written pulses the PS3 caret's bloom and full-height wake smoothly without changing its
// geometry, settles cleanly, and after breathing stops asking for frames (#701).
func TestPS3Bloom(t *testing.T) {
	for _, dark := range []bool{true, false} {
		w := newPS3Writer(dark)
		w.tt.Advance(time.Second)
		w.write()
		c := w.c
		if c.swell < 0.3 || c.blaze <= 0.5 {
			t.Fatalf("the frame of a letter: swell %v, blaze %v", c.swell, c.blaze)
		}
		w.tt.Advance(2 * time.Second)
		if c.swell != 0 || c.blaze != 0 {
			t.Fatalf("two seconds on: swell %v, blaze %v", c.swell, c.blaze)
		}
		w.tt.Advance(ps3Breath*ps3Breaths*time.Second + 2*time.Second)
		w.tt.Frame()
		if w.tt.FramePending() {
			t.Fatal("still after its breaths, it asks for frames")
		}
	}
}

// TestPS3Combo: a run of quick letters warms the bloom rhythm up to its cap; pausing cools it back down.
func TestPS3Combo(t *testing.T) {
	w := newPS3Writer(true)
	c := w.c
	last := 0.0
	for range 30 { // a letter every 70 ms
		w.write()
		if c.heat < last-1e-9 {
			t.Fatalf("the rhythm fell in a quick run: %v after %v", c.heat, last)
		}
		last = c.heat
		if c.heat > 1 {
			t.Fatalf("past the top: heat %v", c.heat)
		}
		w.tt.Advance(70 * time.Millisecond)
	}
	if c.heat < 0.9 {
		t.Fatalf("a quick run built heat to %v", c.heat)
	}
	w.tt.Advance(2 * time.Second)
	w.write()
	if c.heat > 0.05 {
		t.Fatalf("a letter after a pause: heat %v", c.heat)
	}
	for range 5 { // a letter every 600 ms
		w.tt.Advance(600 * time.Millisecond)
		w.write()
	}
	if c.heat != 0 {
		t.Fatalf("slow letters built heat of %v", c.heat)
	}
}

// TestPS3Erases: erasing softens the bloom and clears heat while still leaving a smooth leftward wake; reduced motion
// disables the wake and keeps only the gentle bloom pulse.
func TestPS3Erases(t *testing.T) {
	w := newPS3Writer(true)
	c := w.c
	w.write()
	w.tt.Advance(50 * time.Millisecond)
	w.write()
	w.at.X -= 9
	w.kick = Kick{Erased: 1, Dir: -1, Edited: true}
	w.tt.Frame()
	if c.blaze <= 0.5 || c.heat != 0 {
		t.Fatalf("a letter erased: blaze %v, heat %v", c.blaze, c.heat)
	}
	w.tt.Advance(2 * time.Second)
	if c.swell != 0 || c.blaze != 0 {
		t.Fatalf("two seconds on: swell %v, blaze %v", c.swell, c.blaze)
	}
	w.still = true
	w.write()
	if c.blaze != 0 || c.swell <= 0 {
		t.Fatalf("with reduced motion: blaze %v, swell %v", c.blaze, c.swell)
	}
	w.still = false
	w.write()
	c.Shift(30)
	c.Reset()
	if c.swell != 0 || c.blaze != 0 || c.heat != 0 {
		t.Fatal("a reset left swell, blaze, or heat")
	}
}
