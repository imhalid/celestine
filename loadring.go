package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The PS3's ring of something on the way: a ring of light whose bright head goes round, its tail fading behind it,
// where the app waits on something slow (a sync pass, a link's page being fetched). It asks for frames only while it
// is drawn.

// loadingRing is the ring, size DIPs across, in ink, in ctx's key.
func loadingRing(c *ui.Context, size float32, ink ui.Color) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		paintRing(p, r, p.Now(), ink)
		p.AnimationFrame()
	})
}

// ringIn is how the ring comes and goes where it stands alone, as beside a link being fetched: faded.
var ringIn = ui.ElementTransition{Duration: 180 * time.Millisecond, Enter: &ui.Motion{Opacity: 0, Scale: 0.6}, Exit: &ui.Motion{Opacity: 0}}

// ringTurn is how long the ring's head takes to go round.
const ringTurn = 900 * time.Millisecond

// paintRing paints the ring in r at t, in ink: a faint track, and over it a tail of light a little more than half
// round, brightest and widest at its head, with a soft glow there.
func paintRing(p *ui.Painter, r ui.Rect, t time.Time, ink ui.Color) {
	d := min(r.W, r.H)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := d/2 - 1.5
	p.Stroke(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, ink.Alpha(0.16), rad, 1.2)
	head := 2 * math.Pi * float64(t.UnixNano()%int64(ringTurn)) / float64(ringTurn)
	const segs, tail = 28, 1.25 * math.Pi
	for i := range segs {
		f := float64(i) / segs // 0 at the tail's end, 1 at the head
		a0 := head - tail*(1-f)
		a1 := head - tail*(1-f-1.0/segs)
		x0, y0 := cx+rad*float32(math.Sin(a0)), cy-rad*float32(math.Cos(a0))
		x1, y1 := cx+rad*float32(math.Sin(a1)), cy-rad*float32(math.Cos(a1))
		p.Line(x0, y0, x1, y1, 1.2+0.9*float32(f), ink.Alpha(float32(f*f)*0.95))
	}
	hx, hy := cx+rad*float32(math.Sin(head)), cy-rad*float32(math.Cos(head))
	p.Fill(ui.Rect{X: hx - 1.3, Y: hy - 1.3, W: 2.6, H: 2.6}, ink, 1.3)
	p.Shadow(ui.Rect{X: hx - 1, Y: hy - 1, W: 2, H: 2}, 1, 0, 0, 5, 0, ink.Alpha(0.55))
}

// paintSyncLine paints the sync's line in r, filled to k (0 to 1): a faint track, and the part done in white with a
// glow at its end.
func paintSyncLine(p *ui.Painter, r ui.Rect, k float32) {
	k = max(0, min(1, k))
	p.Fill(r, ui.RGBA(255, 255, 255, 0.14), r.H/2)
	if k <= 0 {
		return
	}
	done := ui.Rect{X: r.X, Y: r.Y, W: r.W * k, H: r.H}
	p.Shadow(done, r.H/2, 0, 0, 6, 0, ui.RGBA(255, 255, 255, 0.45))
	p.Fill(done, ui.RGBA(255, 255, 255, 0.92), r.H/2)
}

// syncShow is what the clock's pane shows of a sync: whether a pass is going, and how far it is through its files.
type syncShow struct {
	busy        bool
	done, total int
}

// syncShown is the sync as the clock's pane shows it.
func (a *app) syncShown() syncShow {
	return syncShow{busy: a.sy.busy, done: a.sy.progDone, total: a.sy.progTotal}
}
