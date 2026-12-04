package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The chosen row's light, the little things that make the cross feel as the PS3's did (#698): its words bloom, a glow
// close about their letters, its picture of glass none (crossRow); a sheen passes over its words as it is chosen, and a star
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
			paintSoftBand(p, x+bw/2, words.Y+words.H/2, bw, words.H, 0.22*fade)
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

// rowFlash is how long a row's flash lasts as its setting takes a new value, and rowSwitch how long the light takes
// to pass from Off to On, or back, under a switch's row.
const (
	rowFlash  = 700 * time.Millisecond
	rowSwitch = 260 * time.Millisecond
)

// paintSoftBand paints a slanted band of white light at its brightest light, w wide and h high, about cx, cy: an
// ellipse whose light fades out to every side of it, with no edge, as a band clipped to the words' box had at its top
// and bottom.
func paintSoftBand(p *ui.Painter, cx, cy, w, h, light float32) {
	rad := h * 0.62 // a circle a little taller than the words, squeezed to the band's width and slanted
	p.Transform(ui.Scaling(w/(2*rad)*1.4, 1).Then(ui.Skewing(-18, 0)), cx, cy, func() {
		p.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, ui.RadialGradient{Radius: rad, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, light), At: 0}, {Color: ui.RGBA(255, 255, 255, light*0.55), At: 0.4},
			{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, rad)
	})
}

// paintRowFlash paints the flash of a row whose setting just changed, since ago, its picture glyph DIPs big in the
// middle of iconW: two thin rings of light, crisp, the second fainter and a moment after the first, that grow out of
// the picture, thinning and fading as they go, as a drop's on still water. Not with reduced motion.
func paintRowFlash(p *ui.Painter, r ui.Rect, iconW, glyph float32, since time.Duration) {
	if fx.still || since < 0 || since >= rowFlash {
		return
	}
	p.AnimationFrameRate(60)
	cx, cy := r.X+iconW/2, r.Y+r.H/2
	ring := func(delay, last time.Duration, reach, width, light float32) {
		t := since - delay
		if t < 0 || t >= last {
			return
		}
		u := float32(t) / float32(last)
		e := 1 - (1-u)*(1-u)*(1-u) // quick, then slowing
		rad := glyph * (0.46 + reach*e)
		fade := (1 - u) * (1 - u)
		box := ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}
		w := width * (1 - 0.6*e)
		// a soft breadth of light about the ring, then the ring itself, sharp
		halo := ui.Rect{X: box.X - w, Y: box.Y - w, W: box.W + 2*w, H: box.H + 2*w}
		p.Stroke(halo, ui.RGBA(255, 255, 255, 0.14*light*fade), rad+w, 3*w)
		p.Stroke(box, ui.RGBA(255, 255, 255, light*fade), rad, w)
	}
	ring(0, rowFlash-60*time.Millisecond, 0.62, 2.2, 0.85)
	ring(110*time.Millisecond, rowFlash-110*time.Millisecond, 0.42, 1.5, 0.45)
}

// crossBootTime is how long the cross takes to come as the app starts, as the PS3's did after its own start: the
// wave out of the dark, then the bar of the categories, then the column.
const crossBootTime = 1800 * time.Millisecond

// crossBootStep is where the cross is in its coming: the dark over the wave (1 at first, 0 when it is gone), the bar
// and the column (0 not there, 1 there).
type crossBootStep struct{ dark, bar, col float32 }

// crossBoot is where the cross is in its coming as the app starts, counted from the first frame it was shown: at
// once there with reduced motion, without the shaders (the tests), after the first-run welcome, and when the app
// started on a page and the cross is shown later. While it comes, it
// asks for the frames, and the dark over the wave is laid over the window.
func (a *app) crossBoot(c *ui.Context) crossBootStep {
	done := crossBootStep{0, 1, 1}
	if a.bootAt.IsZero() {
		a.bootAt = c.Now()
		if !crossShaders || fx.still || a.wel.on || a.frameSeq > 2 { // not as the app starts: a page was first
			a.bootAt = c.Now().Add(-crossBootTime)
		}
	}
	t := float32(c.Now().Sub(a.bootAt)) / float32(crossBootTime)
	if t >= 1 {
		return done
	}
	c.AnimationFrame()
	ease := func(from, to float32) float32 {
		u := clamp01f((t - from) / (to - from))
		return 1 - (1-u)*(1-u)*(1-u)
	}
	st := crossBootStep{dark: 1 - ease(0, 0.42), bar: ease(0.3, 0.62), col: ease(0.48, 0.85)}
	if st.dark > 0 {
		ui.Overlay(c, func() {
			ui.Box(c.Key("cross-boot")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(ui.RGBA(0, 0, 0, st.dark)).PassThrough()
		})
	}
	return st
}

// lateRed is the red of what is past its day.
var lateRed = ui.Hex("#FB7185")

// A task's mark on the cross is a coin of two flat faces, its front the open task and its back the done one (#698):
// a model of it made in forma (internal/cross/coin.forma) looked worse than a flat picture, as the cross's other
// pictures are flat. Ticked from the cross, a task does not go at once: its coin jumps and turns over,
// lands on its other face with a star, and then the row fades and the task is ticked.

const (
	// coinTurn is how long the mark jumps and turns, and coinTime how long until the task is ticked, its row faded.
	coinTurn = 720 * time.Millisecond
	coinTime = 950 * time.Millisecond
	// coinTurns is how far the coin turns, in degrees: one turn and a half, so that it lands on its other face.
	coinTurns = 540
)

// coinFlip is a task's mark turning: its row's key, when it began, the task, and whether it is being done.
type coinFlip struct {
	key  string
	at   time.Time
	k    taskItem
	done bool
}

// coinFrame is where a turning mark is: how high it is (rise, 0..1), how far it has turned (angle, in degrees), how
// big it is as it lands (pop), the star's light (burst), how much of its row is left (stay), and whether the task is
// being done.
type coinFrame struct {
	rise, angle, pop, burst, stay float32
	done                          bool
}

// coinStep is where the mark of the row key is in its turn, and whether it is turning; it asks for the frames while
// it is.
func (a *app) coinStep(c *ui.Context, key string) (coinFrame, bool) {
	if a.coin.key == "" || a.coin.key != key {
		return coinFrame{}, false
	}
	c.AnimationFrame()
	t := float32(c.Now().Sub(a.coin.at)) / float32(coinTurn)
	f := coinFrame{pop: 1, stay: 1, angle: coinTurns, done: a.coin.done}
	if t < 1 {
		f.rise = float32(math.Sin(math.Pi * float64(t))) // up and down again
		e := 1 - (1-t)*(1-t)                             // fast, then slowing
		f.angle = coinTurns * e
	} else {
		u := float32(c.Now().Sub(a.coin.at)-coinTurn) / float32(coinTime-coinTurn) // landed: a pop, a star, the row fading
		f.pop = 1 + 0.18*float32(math.Sin(math.Pi*float64(min(1, u*2))))
		f.burst = float32(math.Sin(math.Pi * float64(min(1, u))))
		f.stay = 1 - clamp01f((u-0.35)/0.65)
	}
	return f, true
}

// coinTick is the tick on a done task's coin: bold, so that it reads on the small tile.
var coinTick = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6.2 12.6 10.3 16.6 17.8 7.8"/></svg>`))

// coinSize is how much of its picture's box a task's coin fills, as wide as the cross's other pictures look.
const coinSize = 0.74

// coinFace is a task's coin seen flat, a tile of two colors size DIPs wide in a box size wide: open, frosted white
// holding a well of navy; done, emerald with a white tick. flip is how wide it shows as it turns over (1 facing,
// 0 edge on), a picture squeezed from its sides, as a coin turning shows.
func coinFace(c *ui.Context, done bool, size, flip float32) {
	n := size * coinSize
	ui.Box(c).Width(size).Height(size).Center().Children(func() {
		tile := ui.Box(c).Width(n).Height(n).Radius(n*0.27).Center().Scale(max(flip, 0.02), 1)
		if done {
			tile.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGB(84, 226, 170), At: 0}, {Color: ui.RGB(16, 156, 108), At: 1}}}).
				Border(1, ui.RGBA(255, 255, 255, 0.4)).Children(func() {
				ui.Icon(c, coinTick).Width(n * 0.66).Height(n * 0.66).TextColor(crossInk)
			})
			return
		}
		tile.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGB(252, 253, 255), At: 0}, {Color: ui.RGB(204, 212, 230), At: 1}}}).Children(func() {
			ui.Box(c).Width(n * 0.56).Height(n * 0.56).Radius(n * 0.16).LinearGradient(ui.LinearGradient{Angle: 180,
				Stops: []ui.GradientStop{{Color: ui.RGB(48, 62, 116), At: 0}, {Color: ui.RGB(20, 28, 64), At: 1}}})
		})
	})
}

// coinSide is which face a coin turning over shows, and how wide: from the face it rested on (done, the done one), as
// far as angle degrees.
func coinSide(fromDone bool, angle float32) (done bool, flip float32) {
	rad := float64(angle) * math.Pi / 180
	cos := math.Cos(rad)
	return fromDone != (cos < 0), float32(math.Abs(cos))
}

// tickFlush ticks the task whose mark has turned, its row faded; now ticks it whatever its turn.
func (a *app) tickFlush(now bool) {
	if a.coin.key == "" || !now && a.frameNow.Sub(a.coin.at) < coinTime {
		return
	}
	k := a.coin.k
	a.coin = coinFlip{}
	a.toggleTaskSoon(k)
}

// crossBackTime is how long the cross takes to come back from a screen.
const crossBackTime = 280 * time.Millisecond

// crossBack brings the cross back from a screen as one, the bar and the column together: faded in from a little
// larger, as the PS3's came back from what it had opened, where the page went in a frame and the bar was there at
// once while the column slid in. Not with reduced motion.
func (a *app) crossBack(c *ui.Context, box ui.Element, cs *crossState) {
	if cs.crossBackAt.IsZero() || fx.still {
		return
	}
	t := float32(c.Now().Sub(cs.crossBackAt)) / float32(crossBackTime)
	if t >= 1 || t < 0 {
		cs.crossBackAt = time.Time{}
		return
	}
	c.AnimationFrame()
	e := 1 - (1-t)*(1-t)*(1-t)
	box.Opacity(e).Scale(1.04-0.04*e, 1.04-0.04*e)
}
