package caret

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ps3Caret is the caret of the PS3's text fields (#701): a thin white bar with a soft bloom, as the XMB's words
// are lit. It is a little jelly: its top and its foot go where the caret goes each on a spring of its own, the top
// quick and the foot after it, so that moving it leans into the way it goes and, stopped, sways upright with a small
// give, as a stem of jelly would. It never spreads over the letters: it is a line that bends. A letter written swells
// its bloom a moment; standing still it does not blink on and off but breathes, slowly dimming and brightening,
// until after a while it holds, dim, so that an idle page costs nothing. On a light page it is the theme's accent,
// where white would not show.
type ps3Caret struct {
	top, foot spring  // the x of its top and of its foot
	y, h      float64 // its line and height, gliding toward the caret's
	placed    bool
	swell     float64   // the bloom of letters just written, 0 to 1
	blaze     float64   // the blaze of a move along the line, 1 as it starts, fading
	from      float64   // where the blaze's tail is: where the move began, drawn in after the bar
	to        float64   // where the caret was last told to be
	moved     time.Time // when it last moved or wrote: the breath starts after it
	last      time.Time
}

// spring is a point on a damped spring toward where it is to be.
type spring struct{ x, v float64 }

// step moves s toward to by dt, w its stiffness (rad/s) and z its damping, in steps short enough to stay steady.
func (s *spring) step(to, dt, w, z float64) {
	for left := dt; left > 0; left -= 0.004 {
		h := math.Min(left, 0.004)
		s.v += (w*w*(to-s.x) - 2*z*w*s.v) * h
		s.x += s.v * h
	}
}

// still reports whether s is at to and at rest.
func (s *spring) still(to float64) bool { return math.Abs(to-s.x) < 0.15 && math.Abs(s.v) < 3 }

func newPS3() *ps3Caret { return &ps3Caret{} }

func (c *ps3Caret) Reset() { c.placed, c.swell = false, 0 }

func (c *ps3Caret) Shift(dy float32) { c.y += float64(dy) }

const (
	ps3TopW    = 46   // rad/s: the top's spring, quick
	ps3TopZ    = 0.9  // and nearly without a give
	ps3FootW   = 34   // rad/s: the foot's, after it
	ps3FootZ   = 0.72 // with a small give: it sways a little past and back
	ps3Lean    = 0.16 // of its height: the most it leans, however far it goes, a touch and not a slant
	ps3Line    = 0.05 // seconds: its glide to another line, or height (the time of 63% of the way)
	ps3Jump    = 3    // lines: farther than this it does not go but is there at once (a page's end, a click)
	ps3Swell   = 0.32 // seconds: how long a letter's swell takes to fade
	ps3Still   = 0.5  // seconds still before it breathes
	ps3Breath  = 1.4  // seconds: a breath, dim and back
	ps3Breaths = 20   // breaths, and then it holds
	ps3Width   = 2    // its width, as a letter's stem
	ps3Blaze   = 0.24 // seconds: how quickly a move's blaze fades (the time of 63%)
	ps3BlazeIn = 0.2  // seconds: how slowly its tail is drawn in after the bar
)

func (c *ps3Caret) Draw(p *ui.Painter, f Frame, k Kick) {
	now := p.Now()
	dt := dtOf(now, c.last)
	c.last = now
	tx, ty, th := float64(f.R.X), float64(f.R.Y), float64(f.R.H)
	far := math.Abs(ty-c.y) > ps3Jump*math.Max(th, 1) || math.Abs(tx-c.top.x) > 900
	if !c.placed || far {
		c.top, c.foot = spring{x: tx}, spring{x: tx}
		c.y, c.h, c.placed = ty, th, true
		c.to, c.from, c.blaze = tx, tx, 0
		c.moved = now
	}
	if k.Wrote > 0 || k.Erased > 0 {
		c.swell = math.Min(1, c.swell+0.5)
		c.moved = now
	} else if math.Abs(tx-c.to) > 0.5 && math.Abs(ty-c.y) < 0.5*math.Max(th, 1) && !far {
		// moved along its line by the keys or the pointer, not by a letter: it blazes, its tail where it
		// was, or held where a blaze still burning began, so that holding an arrow draws one long blaze
		if c.blaze < 0.15 {
			c.from = c.top.x
		}
		c.blaze = 1
	}
	if far || math.Abs(ty-c.y) >= 0.5*math.Max(th, 1) { // to another line: no blaze across the lines between
		c.blaze = 0
	}
	c.to = tx
	c.top.step(tx, dt, ps3TopW, ps3TopZ)
	c.foot.step(tx, dt, ps3FootW, ps3FootZ)
	// it bends, but does not lie down: the foot is kept within a lean of the top
	if most := ps3Lean * c.h; math.Abs(c.foot.x-c.top.x) > most {
		c.foot.x = c.top.x + math.Copysign(most, c.foot.x-c.top.x)
	}
	if math.Abs(ty-c.y) > 0.25 || math.Abs(th-c.h) > 0.25 {
		e := 1 - math.Exp(-dt/ps3Line)
		c.y += (ty - c.y) * e
		c.h += (th - c.h) * e
	} else {
		c.y, c.h = ty, th
	}
	settled := c.top.still(tx) && c.foot.still(tx) && c.y == ty && c.h == th
	if settled {
		c.top, c.foot = spring{x: tx}, spring{x: tx}
	} else {
		c.moved = now
	}
	c.blaze *= math.Exp(-dt / ps3Blaze)
	c.from += (c.top.x - c.from) * (1 - math.Exp(-dt/ps3BlazeIn))
	if c.blaze < 0.02 {
		c.blaze, c.from = 0, c.top.x
	}
	c.swell *= math.Exp(-dt / ps3Swell)
	if c.swell < 0.01 {
		c.swell = 0
	}
	// the breath: full while it moves, then slowly down and up, then held at its dimmest but one
	alpha, breathing := 1.0, false
	if still := now.Sub(c.moved).Seconds() - ps3Still; still > 0 {
		if still < ps3Breath*ps3Breaths {
			alpha = 0.62 + 0.38*(0.5+0.5*math.Cos(2*math.Pi*still/ps3Breath))
			breathing = true
		} else {
			alpha = 0.7
		}
	}
	col := ui.RGB(255, 255, 255)
	if !f.Dark {
		col = p.Theme().Accent
	}
	// the bar from its top to its foot, a band of its width; leaning, its height is given a little to the lean, as
	// jelly keeps its size
	lean := c.foot.x - c.top.x
	shrink := 1 - 0.08*math.Min(1, math.Abs(lean)/(ps3Lean*math.Max(c.h, 1)))
	y0, y1 := c.y+c.h*(1-shrink)/2, c.y+c.h*(1+shrink)/2
	band := func(grow float64) *ui.Path {
		hw, g := ps3Width/2+grow, grow*0.35
		return (&ui.Path{}).MoveTo(f32(c.top.x-hw), f32(y0-g)).LineTo(f32(c.top.x+hw), f32(y0-g)).
			LineTo(f32(c.foot.x+hw), f32(y1+g)).LineTo(f32(c.foot.x-hw), f32(y1+g)).Close()
	}
	box := ui.Rect{X: f32(math.Min(c.top.x, c.foot.x) - ps3Width/2), Y: f32(c.y), W: max(f.CW, 6), H: f32(c.h)}
	StyledDraw(p, f, box, func() {
		if c.blaze > 0 {
			c.drawBlaze(p, col, f.Dark)
		}
		if f.Dark { // the bloom: wider and fainter passes, swelling with the letters written
			glow := (0.5 + 0.9*c.swell) * alpha
			for _, s := range []float64{6, 4, 2.2} {
				p.FillPath(band(s), withAlpha(col, glow*0.1*(1-s/8)))
			}
		}
		p.FillPath(band(0), withAlpha(col, alpha))
	})
	switch {
	case !settled || c.swell > 0 || c.blaze > 0:
		p.AnimationFrame()
	case breathing: // an idle caret at a third of the frames: its breath is slow
		p.After(33 * time.Millisecond)
	}
}

// KindPS3 is the PS3's caret, the one when none is chosen (#701).
func KindPS3() Kind {
	for i, p := range Presets {
		if p.Name == "PS3" {
			return KindFirstFX + Kind(i)
		}
	}
	return KindLine()
}

// drawBlaze draws the blaze of a move along the line, as a tongue of light: a soft glow, blurred light along its
// way growing taller and brighter toward the bar, and in it a core, full and bright at the bar and thinning to a
// point at its tail; all of it fading as the blaze does.
func (c *ps3Caret) drawBlaze(p *ui.Painter, col ui.Color, dark bool) {
	span := c.top.x - c.from
	if math.Abs(span) < 1 {
		return
	}
	k := c.blaze * c.blaze * (3 - 2*c.blaze) // eased: it holds, then goes
	mid := c.y + c.h/2
	if dark { // the glow, light blurred rather than edged
		const n = 14
		seg := math.Abs(span) / n
		for i := 1; i <= n; i++ {
			t := float64(i) / n
			x := c.from + span*(t-0.5/n)
			hh := c.h * (0.12 + 0.36*t)
			r := ui.Rect{X: f32(x - seg), Y: f32(mid - hh), W: f32(2 * seg), H: f32(2 * hh)} // overlapping, so that it is one light
			p.Shadow(r, f32(math.Min(seg, hh)), 0, 0, f32(5+5*t), 0, withAlpha(col, 0.2*math.Pow(t, 1.2)*k))
		}
	}
	hb, ht := c.h*0.36, 0.35 // the core's half height at the bar, and at its tail, a point
	x0, x1 := c.from, c.top.x
	path := (&ui.Path{}).MoveTo(f32(x1), f32(mid-hb)).
		CubeTo(f32(x1-span*0.35), f32(mid-hb), f32(x0+span*0.3), f32(mid-ht), f32(x0), f32(mid-ht)).
		LineTo(f32(x0), f32(mid+ht)).
		CubeTo(f32(x0+span*0.3), f32(mid+ht), f32(x1-span*0.35), f32(mid+hb), f32(x1), f32(mid+hb)).Close()
	head, tail, glow := withAlpha(col, 0.9*k), withAlpha(col, 0), withAlpha(col, 0.34*k)
	stops := []ui.GradientStop{{Color: tail, At: 0}, {Color: glow, At: 0.6}, {Color: head, At: 1}}
	if span < 0 { // the bar at the left
		stops = []ui.GradientStop{{Color: head, At: 0}, {Color: glow, At: 0.4}, {Color: tail, At: 1}}
	}
	p.FillPathGradient(path, ui.LinearGradient{Angle: 90, Stops: stops})
}
