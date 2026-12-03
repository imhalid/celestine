package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Carets after Cursor-Smith (https://github.com/Sadsnake1/cursor-smith, MIT, see
// NOTICE.md), each fixed as it ships, with nothing to set: the phosphor ghosts of the CRT,
// drawn by this app's painter, and the jelly that can be put on any caret.

// cursorColor is the color of the carets: the theme's accent, as the plain line's, whatever the look (#213). The
// looks after Cursor-Smith shipped in its green.
func cursorColor(p *ui.Painter) ui.Color { return p.Theme().Accent }

// rrect is a rounded rectangle as a path.
func rrect(x, y, w, h, r float32) *ui.Path {
	r = max(0, min(r, min(w, h)/2))
	if r < 0.1 {
		pt := &ui.Path{}
		return pt.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close()
	}
	const k = 0.5523
	pt := &ui.Path{}
	pt.MoveTo(x+r, y).LineTo(x+w-r, y)
	pt.CubeTo(x+w-r+r*k, y, x+w, y+r-r*k, x+w, y+r)
	pt.LineTo(x+w, y+h-r)
	pt.CubeTo(x+w, y+h-r+r*k, x+w-r+r*k, y+h, x+w-r, y+h)
	pt.LineTo(x+r, y+h)
	pt.CubeTo(x+r-r*k, y+h, x, y+h-r+r*k, x, y+h-r)
	pt.LineTo(x, y+r)
	pt.CubeTo(x, y+r-r*k, x+r-r*k, y, x+r, y)
	return pt.Close()
}

// boxRadius is the corner of a box caret: a quarter of its short side.
func boxRadius(w, h float32) float32 { return min(w, h) * 0.25 }

// glowAround paints the soft halo of a box: wider and fainter passes under it.
func glowAround(p *ui.Painter, r ui.Rect, col ui.Color, alpha float64) {
	for _, k := range []float32{10, 7.5, 5, 2.5} {
		p.Fill(ui.Rect{X: r.X - k, Y: r.Y - k, W: r.W + 2*k, H: r.H + 2*k}, withAlpha(col, alpha*0.12*(1-float64(k)/12)), boxRadius(r.W, r.H)+k)
	}
}

// ---- Jelly ----

// smear is the jelly: the box's two faces follow where the caret goes on springs, the leading one
// quick and the trailing one slow, so the box stretches toward where it came from and snaps back.
// body gives it, for whatever caret is chosen.
type smear struct {
	lx, ly, lvx, lvy float64 // the leading face
	tx, ty           float64 // the trailing face
	dx, dy           float64 // the way it moves, held when it stops
	pcx, pcy         float64
	placed           bool
	last             time.Time
}

func (s *smear) reset() { s.placed = false }

func (s *smear) shift(dy float32) {
	s.ly += float64(dy)
	s.ty += float64(dy)
	s.pcy += float64(dy)
}

// faces moves the springs to now, and gives the four corners of the stretched box, and
// whether it is at rest (then the box is the caret's own).
func (s *smear) faces(now time.Time, f caretFrame) (c [4][2]float64, settled bool) {
	dt := dtOf(now, s.last)
	s.last = now
	T := f.r
	w, h := float64(max(f.cw, 6)), float64(T.H)
	tx, ty := float64(T.X), float64(T.Y)
	cx, cy := tx+w/2, ty+h/2
	if !s.placed {
		s.lx, s.ly, s.tx, s.ty, s.pcx, s.pcy, s.placed = tx, ty, tx, ty, cx, cy, true
	}
	if d := math.Hypot(cx-s.pcx, cy-s.pcy); d > 0.01 {
		s.dx, s.dy = (cx-s.pcx)/d, (cy-s.pcy)/d
		s.pcx, s.pcy = cx, cy
	}
	const stiff, trailStiff, damp = 0.65, 0.15, 0.4
	wL := 2 + stiff*38
	wT := 2 + trailStiff*38
	zeta := 0.15 + damp*1.15
	steps := int(math.Min(16, math.Max(1, math.Ceil(dt*240))))
	hh := dt / float64(steps)
	for i := 0; i < steps; i++ {
		s.lvx += (wL*wL*(tx-s.lx) - 2*zeta*wL*s.lvx) * hh
		s.lx += s.lvx * hh
		s.lvy += (wL*wL*(ty-s.ly) - 2*zeta*wL*s.lvy) * hh
		s.ly += s.lvy * hh
		f := 1 - math.Exp(-wT*hh)
		s.tx += (s.lx - s.tx) * f
		s.ty += (s.ly - s.ty) * f
	}
	for _, v := range []*float64{&s.lx, &s.ly, &s.tx, &s.ty, &s.lvx, &s.lvy} { // a stray value is a reset
		if math.IsNaN(*v) || math.IsInf(*v, 0) {
			s.lx, s.ly, s.tx, s.ty, s.lvx, s.lvy = tx, ty, tx, ty, 0, 0
		}
	}
	capLen := 150.0 // how far a face may stray
	for _, q := range [][2]*float64{{&s.lx, &s.ly}, {&s.tx, &s.ty}} {
		if d := math.Hypot(*q[0]-tx, *q[1]-ty); d > capLen {
			*q[0], *q[1] = tx+(*q[0]-tx)*capLen/d, ty+(*q[1]-ty)*capLen/d
		}
	}
	offs := [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}}
	maxLag := 0.0
	var lag [4]float64
	for i, o := range offs {
		sx, sy := -1.0, -1.0
		if o[0] > 0 {
			sx = 1
		}
		if o[1] > 0 {
			sy = 1
		}
		ax, ay := math.Abs(s.dx), math.Abs(s.dy)
		hx, wy := math.Pow(h*ax, 4), math.Pow(w*ay, 4)
		u := 0.5
		if hx+wy > 0 {
			u = hx / (hx + wy)
		}
		front := sx*sgn(s.dx)*u + sy*sgn(s.dy)*(1-u)
		fr := (1 - front) / 2
		c[i] = [2]float64{s.lx + (s.tx-s.lx)*fr + o[0], s.ly + (s.ty-s.ly)*fr + o[1]}
		lag[i] = math.Hypot(c[i][0]-(tx+o[0]), c[i][1]-(ty+o[1]))
		maxLag = math.Max(maxLag, lag[i])
	}
	if maxLag < 0.5 && math.Hypot(s.lvx, s.lvy) < 8 { // settled: the plain box
		s.lx, s.ly, s.tx, s.ty, s.lvx, s.lvy = tx, ty, tx, ty, 0, 0
		return c, true
	}
	// the tail thins toward the line it travels
	reach := clamp01((maxLag - 4) / 20)
	for i := range offs {
		offx, offy := c[i][0]-cx, c[i][1]-cy
		along := offx*s.dx + offy*s.dy
		px, py := offx-along*s.dx, offy-along*s.dy
		k := 0.0
		if maxLag > 0 {
			k = lag[i] / maxLag * reach * 0.7
		}
		c[i][0] -= px * k
		c[i][1] -= py * k
	}
	return c, false
}

// body is the caret's own body as the jelly makes it: the box stretched toward where it was, its
// corners rounded; nil when it is at rest, and the caret is the plain box. The carets draw
// their body with it (glassBody), so the jelly is the caret, not a layer under it.
func (s *smear) body(p *ui.Painter, f caretFrame) *ui.Path {
	c, settled := s.faces(p.Now(), f)
	if settled {
		return nil
	}
	p.AnimationFrame()
	r := float64(boxRadius(max(f.cw, 6), f.r.H))
	dist := func(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
	toward := func(a, b [2]float64, d float64) (float32, float32) { // d from a toward b
		l := dist(a, b)
		if l == 0 {
			return f32(a[0]), f32(a[1])
		}
		return f32(a[0] + (b[0]-a[0])*d/l), f32(a[1] + (b[1]-a[1])*d/l)
	}
	path := &ui.Path{}
	for i := 0; i < 4; i++ {
		prev, cur, next := c[(i+3)%4], c[i], c[(i+1)%4]
		d := math.Min(r, math.Min(dist(prev, cur), dist(cur, next))/2)
		x0, y0 := toward(cur, prev, d)
		x1, y1 := toward(cur, next, d)
		if i == 0 {
			path.MoveTo(x0, y0)
		} else {
			path.LineTo(x0, y0)
		}
		path.QuadTo(f32(cur[0]), f32(cur[1]), x1, y1)
	}
	return path.Close()
}

func sgn(v float64) float64 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func clampf(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

