package caret

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ps3Caret is the caret of the PS3's text fields (#701): a thin white bar with a soft bloom, as the XMB's words
// are lit. It is a little jelly: its top and its foot go where the caret goes each on a spring of its own, the top
// quick and the foot after it, so that moving it leans into the way it goes and, stopped, sways upright with a small
// give, as a stem of jelly would. It never spreads over the letters: it is a line that bends. A letter written pops
// it: the bar and its bloom swell at once, past and back, and a few motes of light shoot from it, slow and fade, more
// and brighter in a run of quick letters, as a combo builds, and fewer again when the writing slows; a letter erased
// pinches it instead, and motes are drawn into it. With reduced motion a letter only swells its bloom. Standing
// still it does not blink on and off but breathes, slowly dimming and brightening, until after a while it holds, dim,
// so that an idle page costs nothing. On a light page it is the theme's accent, where white would not show.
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
	pop       spring    // the pop of a letter: above 0 the bar and its bloom swollen, below pinched; at rest 0
	heat      float64   // the combo: how quick a run of letters was, 0 to 1, as it stood at the last letter
	wrote     time.Time // when the last letter was written: the combo cools from it
	motes     []ps3Mote // the motes of light a letter threw, or that an erased one draws in
	seed      splitmix  // the motes' chance
}

// ps3Mote is a mote of light of the PS3's caret: thrown out from (x, y) at (vx, vy) px/s and slowed by drag, or, in,
// drawn from (x, y) into the bar, (vx, vy) its way there in a second.
type ps3Mote struct {
	x, y, vx, vy float64
	age, life    float64 // seconds
	size         float64
	in           bool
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
	c.placed, c.swell, c.pop, c.heat, c.wrote, c.motes = false, 0, spring{}, 0, time.Time{}, nil
}

func (c *ps3Caret) Shift(dy float32) {
	c.y += float64(dy)
	for i := range c.motes {
		c.motes[i].y += float64(dy)
	}
}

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

	ps3PopW    = 30   // rad/s: the pop's spring
	ps3PopZ    = 0.4  // with a give: it swells past and settles
	ps3PopAt   = 0.6  // of a pop: how swollen the bar is at once, in the frame of the letter
	ps3PopKick = 38   // and how fast it swells on from there
	ps3Pinch   = 0.4  // of a pop: how pinched a letter erased leaves it at once
	ps3Quick   = 0.3  // seconds: a letter sooner than this after the last runs the combo up, the sooner the more
	ps3Heat    = 0.25 // the most a letter adds to the combo
	ps3Cool    = 0.45 // seconds: how quickly the combo cools (the time of 63%)
	ps3Motes   = 4    // motes a letter throws, and two more at the top of a combo
	ps3Drag    = 0.09 // seconds: how quickly a mote slows (the time of 63%)
	ps3MoteMax = 48   // the most motes at once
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
	// the pop and the motes go on before a letter is told, so that its frame shows them as they begin
	c.pop.step(0, dt, ps3PopW, ps3PopZ)
	if math.Abs(c.pop.x) < 0.004 && math.Abs(c.pop.v) < 0.05 {
		c.pop = spring{}
	}
	c.ageMotes(dt)
	if k.Wrote > 0 || k.Erased > 0 {
		switch {
		case f.Still: // reduced motion: a gentle swell, nothing more
			c.swell = math.Min(1, c.swell+0.5)
		case k.Wrote > 0:
			c.write(now, tx, ty, th)
		default:
			c.erase(tx, ty, th)
		}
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
	// a pop makes it taller and a little wider, and its bloom taller and narrower, flaring up and down from its ends:
	// where its light washes no letters, not to its sides, where they are. A pinch makes it shorter, thinner and dim.
	swollen, pinched := math.Max(c.pop.x, 0), math.Min(math.Max(-c.pop.x, 0), 1)
	shrink *= 1 + 0.2*c.pop.x
	y0, y1 := c.y+c.h*(1-shrink)/2, c.y+c.h*(1+shrink)/2
	width := ps3Width * (1 + 0.45*math.Min(swollen, 1.2) - 0.35*pinched)
	band := func(grow float64) *ui.Path {
		hw, g := width/2+grow*(1-0.3*math.Min(swollen, 1)), grow*(0.35+0.6*swollen)
		return (&ui.Path{}).MoveTo(f32(c.top.x-hw), f32(y0-g)).LineTo(f32(c.top.x+hw), f32(y0-g)).
			LineTo(f32(c.foot.x+hw), f32(y1+g)).LineTo(f32(c.foot.x-hw), f32(y1+g)).Close()
	}
	box := ui.Rect{X: f32(math.Min(c.top.x, c.foot.x) - ps3Width/2), Y: f32(c.y), W: max(f.CW, 6), H: f32(c.h)}
	StyledDraw(p, f, box, func() {
		if c.blaze > 0 {
			c.drawBlaze(p, col, f.Dark)
		}
		glow := (0.5 + 0.9*c.swell + 0.5*swollen) * (1 - 0.6*pinched) * alpha
		if !f.Dark { // on a light page only a pop blooms, faintly
			glow = 0.4 * swollen * alpha
		}
		if glow > 0 { // the bloom: wider and fainter passes, swelling with the letters written
			for _, s := range []float64{6, 4, 2.2} {
				p.FillPath(band(s), withAlpha(col, glow*0.1*(1-s/8)))
			}
		}
		if swollen > 0.05 { // the flare: a spike of light up from its top and down from its foot
			l, hw, a := c.h*0.3*math.Min(swollen, 1.5), width/2, math.Min(1, swollen)*alpha
			up := (&ui.Path{}).MoveTo(f32(c.top.x-hw), f32(y0)).LineTo(f32(c.top.x), f32(y0-l)).LineTo(f32(c.top.x+hw), f32(y0)).Close()
			down := (&ui.Path{}).MoveTo(f32(c.foot.x-hw), f32(y1)).LineTo(f32(c.foot.x), f32(y1+l)).LineTo(f32(c.foot.x+hw), f32(y1)).Close()
			p.FillPathGradient(up, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: withAlpha(col, 0), At: 0}, {Color: withAlpha(col, 0.8*a), At: 1}}})
			p.FillPathGradient(down, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: withAlpha(col, 0.8*a), At: 0}, {Color: withAlpha(col, 0), At: 1}}})
		}
		p.FillPath(band(0), withAlpha(col, alpha))
	})
	c.drawMotes(p, col, f.Dark)
	switch {
	case !settled || c.swell > 0 || c.blaze > 0 || c.pop != (spring{}) || len(c.motes) > 0:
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

// write pops the caret for a letter written with it at x, on the line at y, h high: the bar and its bloom swell at once and spring past and back, and
// motes of light shoot from it. A letter soon after the last runs the combo up, and the pop and its motes grow with
// it; the combo cools from the last letter, so that it is counted only when a letter comes and an idle caret asks
// for nothing. One kick is one burst, however many letters it wrote (a paste).
func (c *ps3Caret) write(now time.Time, x, y, h float64) {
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
	amp := 1 + 0.5*c.heat
	c.pop.x = math.Min(2, math.Max(c.pop.x, ps3PopAt*amp))
	c.pop.v = math.Min(120, math.Max(c.pop.v, 0)+ps3PopKick*amp)
	c.swell = math.Min(1, c.swell+0.5)
	sc := clampf(h/18, 0.6, 1.6)
	n := ps3Motes + int(math.Round(2*c.heat))
	for i := range n {
		// spread evenly over a fan from up and a little back to forward and a little down, where no letters are
		// yet, each from a point along the bar
		ang := (-130 + 160*(float64(i)+c.seed.f())/float64(n)) * math.Pi / 180
		sp := c.seed.in(150, 250) * (1 + 0.4*c.heat) * sc
		c.motes = append(c.motes, ps3Mote{
			x: x, y: y + h*c.seed.in(0.15, 0.75), vx: math.Cos(ang) * sp, vy: math.Sin(ang) * sp,
			life: c.seed.in(0.3, 0.38) + 0.06*c.heat, size: c.seed.in(1.9, 2.7) * (1 + 0.15*c.heat) * sc,
		})
	}
	c.trimMotes()
}

// erase pinches the caret for a letter erased with it at x, on the line at y, h high: the bar narrows and dims at once and springs back, and a
// few motes are drawn into it from where the letters were, ahead of it. The combo is writing's, and does not grow.
func (c *ps3Caret) erase(x, y, h float64) {
	c.pop.x = math.Max(-1, math.Min(c.pop.x, -ps3Pinch))
	c.pop.v = math.Max(-120, math.Min(c.pop.v, 0)-ps3PopKick*0.6)
	c.swell *= 0.5
	sc := clampf(h/18, 0.6, 1.6)
	for range 3 {
		d, life := c.seed.in(7, 13)*sc, c.seed.in(0.22, 0.3)
		at := y + h*c.seed.in(0.2, 0.8)
		c.motes = append(c.motes, ps3Mote{x: x + d, y: at, vx: -d / life, vy: (y + h/2 - at) * 0.4 / life,
			life: life, size: c.seed.in(1.7, 2.3) * sc, in: true})
	}
	c.trimMotes()
}

// trimMotes keeps the newest ps3MoteMax motes.
func (c *ps3Caret) trimMotes() {
	if len(c.motes) > ps3MoteMax {
		c.motes = append(c.motes[:0], c.motes[len(c.motes)-ps3MoteMax:]...)
	}
}

// ageMotes moves the motes on by dt, and drops the spent.
func (c *ps3Caret) ageMotes(dt float64) {
	out := c.motes[:0]
	for _, m := range c.motes {
		if m.age += dt; m.age < m.life {
			out = append(out, m)
		}
	}
	c.motes = out
	if len(c.motes) == 0 {
		c.motes = nil
	}
}

// at is where m is, and its velocity there: thrown out, slowed by drag; drawn in, quicker as it nears the bar.
func (m ps3Mote) at() (x, y, vx, vy float64) {
	if m.in {
		t := m.age / m.life
		k := t * t * m.life
		return m.x + m.vx*k, m.y + m.vy*k, m.vx * 2 * t, m.vy * 2 * t
	}
	d := math.Exp(-m.age / ps3Drag)
	return m.x + m.vx*ps3Drag*(1-d), m.y + m.vy*ps3Drag*(1-d), m.vx * d, m.vy * d
}

// drawMotes draws the motes, each a short streak along its way, fading as it slows; on a dark page with a faint
// glow round it.
func (c *ps3Caret) drawMotes(p *ui.Painter, col ui.Color, dark bool) {
	for _, m := range c.motes {
		t := m.age / m.life
		a := math.Pow(1-t, 1.5)
		if m.in { // it comes out of nothing, and goes into the bar
			a = math.Min(1, t*5) * (1 - t*t)
		}
		x, y, vx, vy := m.at()
		gone := math.Hypot(x-m.x, y-m.y) // its streak is no longer than its way, so as not to start behind the bar
		r := m.size / 2 * (1 - 0.35*t)
		if dark {
			p.Shadow(ui.Rect{X: f32(x - r), Y: f32(y - r), W: f32(2 * r), H: f32(2 * r)}, f32(r), 0, 0, f32(4*r), 0, withAlpha(col, 0.45*a))
		}
		if v, l := math.Hypot(vx, vy), math.Min(math.Hypot(vx, vy)*0.03, gone); l > r {
			path := (&ui.Path{}).MoveTo(f32(x-vx/v*l), f32(y-vy/v*l)).LineTo(f32(x), f32(y))
			p.StrokePath(path, f32(1.4*r), withAlpha(col, 0.55*a))
		}
		p.Fill(ui.Rect{X: f32(x - r), Y: f32(y - r), W: f32(2 * r), H: f32(2 * r)}, withAlpha(col, a), f32(r))
	}
}
