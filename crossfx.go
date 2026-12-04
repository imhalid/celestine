package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The chosen row's light, the little things that make the cross feel as the PS3's did (#698): its words and its
// picture bloom, a glow close about their edges (crossRow); a sheen passes over its words as it is chosen, and a star
// glints at its picture's corner as it is chosen and now and then after. These move only with the shader effects on
// and no reduced motion.

const (
	// rowSheen is how long the sheen takes to cross the row's words.
	rowSheen = 750 * time.Millisecond
	// rowGlint is how long a glint of the star lasts, and rowGlintEvery how often it comes again.
	rowGlint      = 650 * time.Millisecond
	rowGlintEvery = 4700 * time.Millisecond
)

// rowLightMoves reports whether the chosen row's light moves: with the shader effects on, no reduced motion, and
// not in the tests, whose CPU renderer is too slow to paint at each frame.
func rowLightMoves() bool { return crossShaders && !fx.noShaders && !fx.still }

// paintRowSheen paints over the chosen row in r what passes over it: the sheen across its words as it is chosen,
// and the star's glints at its picture's corner, its picture glyph DIPs big in the middle of iconW.
func paintRowSheen(p *ui.Painter, r ui.Rect, iconW, glyph float32, since time.Duration) {
	if !rowLightMoves() {
		return
	}
	busy := false
	// the sheen: a slanted band of light, from before the words to past them
	if since < rowSheen {
		busy = true
		u := float32(since) / float32(rowSheen)
		e := 1 - (1-u)*(1-u)*(1-u) // fast, then slowing
		words := ui.Rect{X: r.X + iconW, Y: r.Y + r.H*0.18, W: max(r.W-iconW, 40), H: r.H * 0.64}
		bw := words.H * 1.1
		x := words.X - 1.5*bw + (words.W+3*bw)*e
		// it fades in before the words and out past them, not cut at their ends: the farther its middle is from
		// them, the fainter
		mid, out := x+bw/2, float32(0)
		if mid < words.X {
			out = words.X - mid
		} else if mid > words.X+words.W {
			out = mid - words.X - words.W
		}
		fade := float32(math.Sin(math.Pi*float64(u))) * max(0, 1-out/bw) // in and out at the ends
		if fade > 0.005 {
			p.Clip(ui.Rect{X: words.X - 2*bw, Y: words.Y, W: words.W + 4*bw, H: words.H}, 0, func() {
				p.Transform(ui.Skewing(-18, 0), x+bw/2, words.Y+words.H/2, func() {
					p.FillGradient(ui.Rect{X: x, Y: words.Y, W: bw, H: words.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
						{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.22*fade), At: 0.5},
						{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
				})
			})
		}
	}
	// the star: a glint as the row is chosen, then one now and then, a smaller one after it at the other corner
	cx, cy := r.X+iconW/2, r.Y+r.H/2
	for _, s := range []struct {
		dx, dy, size float32
		after        time.Duration
	}{{0.42, -0.42, 1, 120 * time.Millisecond}, {-0.36, 0.38, 0.6, 420 * time.Millisecond}} {
		t := since - s.after
		if t < 0 {
			busy = true
			continue
		}
		t %= rowGlintEvery
		if t >= rowGlint {
			continue
		}
		busy = true
		u := float64(t) / float64(rowGlint)
		paintGlint(p, cx+s.dx*glyph, cy+s.dy*glyph, glyph*0.34*s.size*float32(math.Sin(math.Pi*u)), float32(45*u))
	}
	if busy {
		p.AnimationFrameRate(60)
	} else { // a frame when the next glint is due
		next := rowGlintEvery - (since-120*time.Millisecond)%rowGlintEvery
		p.After(next)
	}
}

// paintGlint paints a star of light at (x, y), its rays size DIPs long, turned by turn degrees: four rays, thin and
// fading to their tips, about a bright core.
func paintGlint(p *ui.Painter, x, y, size, turn float32) {
	if size < 0.5 {
		return
	}
	ray := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.95), At: 0.5}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}}
	w := max(1.2, size*0.09)
	p.Transform(ui.Rotation(turn), x, y, func() {
		p.FillGradient(ui.Rect{X: x - size, Y: y - w/2, W: 2 * size, H: w}, ray, w/2)
		p.Transform(ui.Rotation(90), x, y, func() {
			p.FillGradient(ui.Rect{X: x - size, Y: y - w/2, W: 2 * size, H: w}, ray, w/2)
		})
		d := size * 0.55 // the diagonal rays, shorter and fainter
		p.Transform(ui.Rotation(45), x, y, func() {
			faint := ray
			faint.Stops = []ui.GradientStop{{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.45), At: 0.5},
				{Color: ui.RGBA(255, 255, 255, 0), At: 1}}
			p.FillGradient(ui.Rect{X: x - d, Y: y - w/2, W: 2 * d, H: w}, faint, w/2)
			p.Transform(ui.Rotation(90), x, y, func() {
				p.FillGradient(ui.Rect{X: x - d, Y: y - w/2, W: 2 * d, H: w}, faint, w/2)
			})
		})
	})
	core := size * 0.35
	p.FillRadialGradient(ui.Rect{X: x - core, Y: y - core, W: 2 * core, H: 2 * core}, ui.RadialGradient{Radius: core,
		Stops: []ui.GradientStop{{Color: ui.RGBA(255, 255, 255, 0.95), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.35), At: 0.35},
			{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, core)
}

// rowFlash is how long a row's flash lasts as its setting takes a new value.
const rowFlash = 650 * time.Millisecond

// paintRowFlash paints the flash of a row whose setting just changed, since ago: a ring of light that grows out of
// its picture and fades, and a wash of light over the row that goes as fast. Not with reduced motion.
func paintRowFlash(p *ui.Painter, r ui.Rect, iconW, glyph float32, since time.Duration) {
	if fx.still || since < 0 || since >= rowFlash {
		return
	}
	p.AnimationFrameRate(60)
	u := float32(since) / float32(rowFlash)
	e := 1 - (1-u)*(1-u)*(1-u)
	cx, cy := r.X+iconW/2, r.Y+r.H/2
	// the ring, from the picture's size to twice it
	rad := glyph * (0.5 + 0.9*e)
	a := 0.55 * (1 - u)
	p.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, ui.RadialGradient{Radius: rad, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0), At: 0.78},
		{Color: ui.RGBA(255, 255, 255, a), At: 0.9}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, rad)
	// the wash over the row, brightest at once
	w := 0.16 * (1 - u) * (1 - u)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H*0.12, W: r.W + iconW, H: r.H * 0.76}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, w), At: 0}, {Color: ui.RGBA(255, 255, 255, w*0.6), At: 0.6}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, r.H*0.38)
}
