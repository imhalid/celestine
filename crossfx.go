package main

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"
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

// A task ticked from the cross does not go at once (#698): its mark jumps and turns over as a coin in 3D, the open
// mark on one face and the ticked one, green, on the other (the open box again as it is ticked on), lands on its new
// face with a star, and then the row fades and the task is ticked.

const (
	// coinTurn is how long the mark jumps and turns, and coinTime how long until the task is ticked, its row faded.
	coinTurn = 720 * time.Millisecond
	coinTime = 950 * time.Millisecond
	// coinTurns is how far the coin turns, in degrees: one turn and a half, so that it lands on its other face.
	coinTurns = 540
	// coinDepth is how thick the coin is, and coinSight how far it is seen from, in DIPs at the cross's size.
	coinDepth = 8
	coinSight = 150
	// coinEdges is how many copies of a face's mark make up its half of the coin's edge.
	coinEdges = 6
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

// face is the row it with its mark's other face, the one it lands on: ticked and green, or open and white.
func (f coinFrame) face(it crossItem) crossItem {
	if f.done {
		green := ui.Hex("#34D399")
		it.glyph, it.tint = iconTask, &green
	} else {
		it.glyph, it.tint = iconTaskOpen, nil
	}
	return it
}

// crossCoin is the mark of row it turning as a coin, size wide, its bloom k: its two faces back to back, the mark it
// had in front and the one it lands on behind, each seen only while it faces the viewer and dimmer as it turns away,
// and between them the coin's edge, copies of the faces' marks in a darker ink, each face's half of it seen with its
// face only (an open mark would show the other's through it), drawn from the farthest to the nearest as the turn has
// them, since nothing else sorts them.
func (a *app) crossCoin(c *ui.Context, it crossItem, f coinFrame, k, size, z float32) {
	faces := [2]crossItem{it, f.face(it)}
	inks := [2]ui.Color{crossInk, crossInk}
	for i, x := range faces {
		if x.tint != nil {
			inks[i] = *x.tint
		}
	}
	cos := float32(math.Cos(float64(f.angle) * math.Pi / 180))
	turn := func(el ui.Element, side int, dz float32) ui.Element {
		return el.Absolute().Left(0).Top(0).Width(size).Height(size).PassThrough().
			TranslateZ(dz).RotateY(f.angle + 180*float32(side)).Perspective(coinSight * z)
	}
	type slice struct {
		side int
		dz   float32
	}
	var edge []slice
	for side := range 2 {
		for j := range coinEdges {
			edge = append(edge, slice{side, coinDepth * z / 2 * float32(j) / coinEdges})
		}
	}
	near := func(s slice) float32 { return s.dz * cos * float32(1-2*s.side) } // how near it is turned, toward the viewer
	sort.SliceStable(edge, func(i, j int) bool { return near(edge[i]) < near(edge[j]) })
	for i, s := range edge {
		x := faces[s.side]
		dark := ryugo.Mix(inks[s.side], ui.RGB(0, 0, 0), 0.55)
		x.tint = &dark
		turn(ui.Box(c.Key(fmt.Sprintf("coin-edge:%d", i))), s.side, s.dz).BackfaceHidden().Children(func() { a.crossGlyph(c, x, size) })
	}
	for side, x := range faces {
		facing := float32(math.Abs(float64(cos)))
		lit := ryugo.Mix(inks[side], ryugo.Mix(inks[side], ui.RGB(0, 0, 0), 0.55), 0.6*(1-facing))
		x.tint = &lit
		turn(ui.Box(c.Key(fmt.Sprintf("coin-face:%d", side))), side, coinDepth*z/2).BackfaceHidden().Children(func() {
			if k > 0.01 { // the chosen mark's bloom, turning with its face
				ui.Box(c.Key("coin-bloom")).Absolute().Left(0).Top(0).Blur(3.5 * z).Opacity(0.75 * k * facing).
					PassThrough().Children(func() { a.crossGlyph(c, x, size) })
			}
			a.crossGlyph(c, x, size)
		})
	}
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
