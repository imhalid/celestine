package caret

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ps3Caret is the caret of the PS3's text fields (#701): a steady, crisp white bar of light with a smooth XMB bloom
// and a full-height optical phosphor wake trailing seamlessly behind it as it glides, types, or erases along a line.
// Its top and foot ride separate damped springs so horizontal motion leans gently forward and settles with a subtle
// give. Typing only pulses its optical bloom — never inflating the bar's size — with no sparks or particles. With
// reduced motion it only swells its bloom. Standing still it breathes slowly, then holds steady so an idle page costs
// zero frames. On a light page it takes the theme's accent where white would not show.
type ps3Caret struct {
	top, foot spring  // the x of its top and of its foot
	y, h      float64 // its line and height, gliding toward the caret's
	placed    bool
	swell     float64   // optical bloom pulse from typing, 0 to 1
	blaze     float64   // wake brightness along the line, 0 to 1
	from      float64   // where the wake's tail is: smoothly drawn in after the bar
	typing    bool      // whether the current wake came from typing/erasing (shorter tail) vs arrow/pointer moves
	to        float64   // where the caret was last told to be
	moved     time.Time // when it last moved or wrote: the breath starts after it
	last      time.Time
	heat      float64   // typing rhythm, 0 to 1: gently deepens bloom in a fast run
	wrote     time.Time // when the last letter was written: heat cools from it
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

func (c *ps3Caret) Reset() {
	c.placed, c.swell, c.blaze, c.typing, c.heat, c.wrote = false, 0, 0, false, 0, time.Time{}
}

func (c *ps3Caret) Shift(dy float32) {
	c.y += float64(dy)
}

const (
	ps3TopW     = 46   // rad/s: the top's spring, quick
	ps3TopZ     = 0.9  // nearly without a give
	ps3FootW    = 34   // rad/s: the foot's, trailing it
	ps3FootZ    = 0.72 // subtle sway past and back
	ps3Lean     = 0.16 // of its height: maximum lean
	ps3Line     = 0.05 // seconds: glide to another line or height
	ps3Jump     = 3    // lines: farther than this snaps immediately
	ps3Swell    = 0.30 // seconds: bloom decay after typing
	ps3Still    = 0.5  // seconds still before breathing starts
	ps3Breath   = 1.4  // seconds: one slow breath cycle
	ps3Breaths  = 20   // breaths before holding steady (0 idle frames)
	ps3Width    = 2.0  // steady bar width in DIPs
	ps3Blaze    = 0.30 // seconds: wake visibility decay on arrow/click moves
	ps3TypeFade = 0.24 // seconds: wake visibility decay while typing/erasing
	ps3BlazeIn  = 0.22 // seconds: tail catch-up for arrow/click moves (sleek luminous sweep)
	ps3TypeTail = 0.13 // seconds: tail catch-up while typing/erasing (subtle motion-blur wake)

	ps3Quick = 0.3  // seconds: quick-typing threshold for rhythm glow
	ps3Heat  = 0.25 // max rhythm boost per letter
	ps3Cool  = 0.45 // seconds: rhythm cooldown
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
		c.to, c.from, c.blaze, c.typing = tx, tx, 0, false
		c.moved = now
	}
	sameLine := math.Abs(ty-c.y) < 0.5*math.Max(th, 1) && !far
	movedX := math.Abs(tx-c.to) > 0.5
	if k.Wrote > 0 || k.Erased > 0 {
		switch {
		case f.Still: // reduced motion: gentle bloom swell only
			c.swell = math.Min(1, c.swell+0.45)
		case k.Wrote > 0:
			c.write(now)
		default:
			c.erase()
		}
		if !f.Still && sameLine && movedX {
			if c.blaze < 0.12 || (tx-c.to)*(c.top.x-c.from) < 0 {
				c.from = c.top.x
			}
			c.blaze = math.Max(c.blaze, 0.78+0.15*c.heat)
			c.typing = true
		}
		c.moved = now
	} else if !f.Still && sameLine && movedX {
		// moved along its line by arrows or pointer: smooth full-height phosphor wake
		if c.blaze < 0.12 || (tx-c.to)*(c.top.x-c.from) < 0 {
			c.from = c.top.x
		}
		c.blaze = 1
		c.typing = false
	}
	if !sameLine || f.Still { // to another line or reduced motion: no cross-line wake
		c.blaze, c.from, c.typing = 0, tx, false
	}
	c.to = tx
	if f.Still {
		c.top, c.foot = spring{x: tx}, spring{x: tx}
		c.y, c.h = ty, th
	} else {
		c.top.step(tx, dt, ps3TopW, ps3TopZ)
		c.foot.step(tx, dt, ps3FootW, ps3FootZ)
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
	}
	settled := c.top.still(tx) && c.foot.still(tx) && c.y == ty && c.h == th
	if settled {
		c.top, c.foot = spring{x: tx}, spring{x: tx}
	} else {
		c.moved = now
	}
	fade, tailIn := ps3Blaze, ps3BlazeIn
	if c.typing {
		fade, tailIn = ps3TypeFade, ps3TypeTail
	}
	c.blaze *= math.Exp(-dt / fade)
	c.from += (c.top.x - c.from) * (1 - math.Exp(-dt/tailIn))
	if c.blaze < 0.02 || math.Abs(c.top.x-c.from) < 0.5 && c.blaze < 0.15 {
		c.blaze, c.from, c.typing = 0, c.top.x, false
	}
	c.swell *= math.Exp(-dt / ps3Swell)
	if c.swell < 0.01 {
		c.swell = 0
	}
	// slow PS3 idle breath, then steady hold so idle pages cost zero frames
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
	lean := c.foot.x - c.top.x
	shrink := 1 - 0.05*math.Min(1, math.Abs(lean)/(ps3Lean*math.Max(c.h, 1)))
	y0, y1 := c.y+c.h*(1-shrink)/2, c.y+c.h*(1+shrink)/2
	band := func(grow float64) *ui.Path {
		hw, g := ps3Width/2+grow, grow*0.45
		return (&ui.Path{}).MoveTo(f32(c.top.x-hw), f32(y0-g)).LineTo(f32(c.top.x+hw), f32(y0-g)).
			LineTo(f32(c.foot.x+hw), f32(y1+g)).LineTo(f32(c.foot.x-hw), f32(y1+g)).Close()
	}
	box := ui.Rect{X: f32(math.Min(c.top.x, c.foot.x) - ps3Width/2), Y: f32(c.y), W: max(f.CW, 6), H: f32(c.h)}
	StyledDraw(p, f, box, func() {
		if c.blaze > 0 {
			c.drawBlaze(p, col, f.Dark, y0, y1)
		}
		glow := (0.60 + 0.65*c.swell + 0.25*c.heat) * alpha
		if !f.Dark {
			glow = (0.26 + 0.30*c.swell) * alpha
		}
		if glow > 0 { // smooth layered PS3 optical bloom around the steady bar
			for _, s := range []float64{9.0, 5.0, 2.4} {
				p.FillPath(band(s), withAlpha(col, math.Min(0.42, glow*0.12*(1-s/11.0))))
			}
		}
		p.FillPath(band(0), withAlpha(col, alpha))
	})
	switch {
	case !settled || c.swell > 0 || c.blaze > 0:
		p.AnimationFrame()
	case breathing:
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

// drawBlaze draws a full-height optical phosphor wake flowing seamlessly out of the leaning bar, never tapering to a
// point. Three softly feathered full-height gradient sheets mirror the bar's own bloom so it reads as light persistence
// rather than an attached shape.
func (c *ps3Caret) drawBlaze(p *ui.Painter, col ui.Color, dark bool, y0, y1 float64) {
	span := c.top.x - c.from
	if math.Abs(span) < 1.5 {
		return
	}
	k := math.Pow(c.blaze, 0.8)
	// Clamp tail endpoints so the quad never crosses itself when the bar leans.
	tailTop, tailFoot := c.from, c.from
	if span > 0 {
		tailTop = math.Min(c.from, c.top.x)
		tailFoot = math.Min(c.from, c.foot.x)
	} else {
		tailTop = math.Max(c.from, c.top.x)
		tailFoot = math.Max(c.from, c.foot.x)
	}
	sheet := func(padY float64) *ui.Path {
		return (&ui.Path{}).MoveTo(f32(tailTop), f32(y0-padY)).
			LineTo(f32(c.top.x), f32(y0-padY)).
			LineTo(f32(c.foot.x), f32(y1+padY)).
			LineTo(f32(tailFoot), f32(y1+padY)).Close()
	}
	grad := func(base ui.Color, peak float64) ui.LinearGradient {
		// Smooth exponential-feeling phosphor decay from the bar to transparent at the tail.
		s0, s1, s2, s3 := withAlpha(base, 0), withAlpha(base, peak*0.10), withAlpha(base, peak*0.38), withAlpha(base, peak)
		if span < 0 {
			return ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: s3, At: 0}, {Color: s2, At: 0.28}, {Color: s1, At: 0.65}, {Color: s0, At: 1},
			}}
		}
		return ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: s0, At: 0}, {Color: s1, At: 0.35}, {Color: s2, At: 0.72}, {Color: s3, At: 1},
		}}
	}
	if dark {
		// 1. Wide soft atmospheric halo matching the bar's outer bloom
		p.FillPathGradient(sheet(4.5), grad(ui.RGB(210, 232, 255), 0.11*k))
		// 2. Mid feathered light wake softening top and bottom edges
		p.FillPathGradient(sheet(1.8), grad(col, 0.18*k))
		// 3. Full-height core phosphor afterglow flush with the bar
		p.FillPathGradient(sheet(0), grad(col, 0.38*k))
	} else {
		p.FillPathGradient(sheet(2.0), grad(col, 0.10*k))
		p.FillPathGradient(sheet(0), grad(col, 0.26*k))
	}
}

// write pulses the caret's optical bloom for a letter written and warms the typing rhythm without changing its size.
func (c *ps3Caret) write(now time.Time) {
	if !c.wrote.IsZero() {
		gap := now.Sub(c.wrote).Seconds()
		if c.heat *= math.Exp(-gap / ps3Cool); c.heat < 0.01 {
			c.heat = 0
		}
		if gap < ps3Quick {
			c.heat = math.Min(1, c.heat+ps3Heat*(1-gap/ps3Quick))
		}
	}
	c.wrote = now
	c.swell = math.Min(1, c.swell+0.45+0.2*c.heat)
}

// erase softens the bloom cleanly for a letter erased.
func (c *ps3Caret) erase() {
	c.heat = 0
	c.swell *= 0.4
}
