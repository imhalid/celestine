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

// TestPS3Blaze: a move along the line blazes, its tail where the caret was, and the blaze fades; a letter written
// does not blaze, nor a move to another line (#701).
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
	at.X = 9 + 20 // a letter written: no blaze
	kick = Kick{Wrote: 1}
	tt.Frame()
	if c.blaze != 0 {
		t.Fatalf("a letter written blazed: %v", c.blaze)
	}
	tt.Advance(time.Second)
	at.X = 200 // → or a click along the line
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	if c.blaze <= 0.5 || c.from >= c.top.x-10 {
		t.Fatalf("a move along the line: blaze %v, its tail at %v and the bar at %v", c.blaze, c.from, c.top.x)
	}
	tt.Advance(2 * time.Second)
	if c.blaze != 0 {
		t.Fatalf("two seconds on the blaze is %v", c.blaze)
	}
	at.Y, at.X = 38, 100 // the next line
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

// TestPS3Pops: a letter written pops the PS3's caret at once, in its own frame, and throws motes of light out from
// it; the pop swells past and settles, the motes fly out and are gone within half a second, and then it asks for no
// frames but its breath's (#701).
func TestPS3Pops(t *testing.T) {
	for _, dark := range []bool{true, false} {
		w := newPS3Writer(dark)
		w.tt.Advance(time.Second)
		w.write()
		c := w.c
		if c.pop.x < ps3PopAt-0.01 || len(c.motes) != ps3Motes {
			t.Fatalf("the frame of a letter: pop %v, %d motes; want %v and %d", c.pop.x, len(c.motes), ps3PopAt, ps3Motes)
		}
		for _, m := range c.motes {
			if m.in || m.vy >= 0 && m.vx <= 0 {
				t.Fatalf("a mote thrown back and down, over the letters written: %+v", m)
			}
		}
		x0, _, _, _ := c.motes[0].at()
		peak := 0.0
		for range 6 {
			w.tt.Advance(10 * time.Millisecond)
			peak = max(peak, c.pop.x)
		}
		if peak <= ps3PopAt {
			t.Fatalf("the pop did not swell on: %v", peak)
		}
		if x1, _, _, _ := c.motes[0].at(); x1 == x0 {
			t.Fatal("the motes did not fly")
		}
		w.tt.Advance(450 * time.Millisecond)
		if c.pop != (spring{}) || c.motes != nil {
			t.Fatalf("half a second on: pop %+v, %d motes", c.pop, len(c.motes))
		}
		w.tt.Advance(ps3Breath*ps3Breaths*time.Second + 2*time.Second)
		w.tt.Frame()
		if w.tt.FramePending() {
			t.Fatal("still after its breaths, it asks for frames")
		}
	}
}

// TestPS3Combo: a run of quick letters builds the combo, and each letter's burst with it, up to its top; the combo
// cools when the writing slows, and letters far apart build none.
func TestPS3Combo(t *testing.T) {
	w := newPS3Writer(true)
	c := w.c
	most, last := 0, 0.0
	for range 30 { // a letter every 70 ms
		before := len(c.motes)
		w.write()
		n := len(c.motes) - before
		if c.heat < last-1e-9 && len(c.motes) < ps3MoteMax {
			t.Fatalf("the combo fell in a quick run: %v after %v", c.heat, last)
		}
		if n < 0 {
			n = ps3Motes + 2 // the list is full: its oldest went
		}
		last, most = c.heat, max(most, n)
		if c.heat > 1 || n > ps3Motes+2 || len(c.motes) > ps3MoteMax {
			t.Fatalf("past the top: combo %v, %d motes a letter, %d in all", c.heat, n, len(c.motes))
		}
		w.tt.Advance(70 * time.Millisecond)
	}
	if c.heat < 0.9 || most != ps3Motes+2 {
		t.Fatalf("a quick run built the combo to %v and a burst to %d motes", c.heat, most)
	}
	if c.pop.x > 2 {
		t.Fatalf("a quick run swelled the pop to %v", c.pop.x)
	}
	w.tt.Advance(2 * time.Second)
	w.write()
	if c.heat > 0.05 || len(c.motes) != ps3Motes {
		t.Fatalf("a letter after a pause: combo %v, %d motes", c.heat, len(c.motes))
	}
	for range 5 { // a letter every 600 ms
		w.tt.Advance(600 * time.Millisecond)
		w.write()
	}
	if c.heat != 0 {
		t.Fatalf("slow letters built a combo of %v", c.heat)
	}
}

// TestPS3Erases: a letter erased does not pop the PS3's caret but pinches it, and its motes are drawn in, not thrown
// out; it does not build the combo. With reduced motion a letter only swells its bloom, and nothing flies.
func TestPS3Erases(t *testing.T) {
	w := newPS3Writer(true)
	c := w.c
	w.write()
	w.tt.Advance(time.Second)
	w.at.X -= 9
	w.kick = Kick{Erased: 1, Dir: -1, Edited: true}
	w.tt.Frame()
	if c.pop.x > -ps3Pinch+0.01 || len(c.motes) == 0 || c.heat != 0 {
		t.Fatalf("a letter erased: pop %v, %d motes, combo %v", c.pop.x, len(c.motes), c.heat)
	}
	for _, m := range c.motes {
		if !m.in || m.x <= float64(w.at.X) {
			t.Fatalf("a mote of a letter erased is not drawn in from ahead of the caret: %+v", m)
		}
	}
	w.tt.Advance(time.Second)
	if c.pop != (spring{}) || c.motes != nil {
		t.Fatalf("a second on: pop %+v, %d motes", c.pop, len(c.motes))
	}
	w.still = true
	w.write()
	if c.pop != (spring{}) || c.motes != nil || c.swell <= 0 {
		t.Fatalf("with reduced motion: pop %+v, %d motes, swell %v", c.pop, len(c.motes), c.swell)
	}
	w.still = false
	w.write()
	c.Shift(30)
	if c.motes[0].y < 50 {
		t.Fatalf("a mote did not move with the page: %+v", c.motes[0])
	}
	c.Reset()
	if c.pop != (spring{}) || c.motes != nil || c.heat != 0 {
		t.Fatal("a reset left the pop or the motes")
	}
}
