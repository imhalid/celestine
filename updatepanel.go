package main

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// A new version comes as a notice hanging from the middle of the window's top edge, coming down as a notch and
// opening into a panel (#681): the new version, a line, and update now or later (#379). Later closes it, and a second later
// a chip opens from the left in its place in the header's right end: glossy, in the accent's gradient as a button is, a light running
// over it now and then. A click on the chip updates where it is: it turns green, and a light runs along it while the
// version comes in. The dialog of "what's new", after an update, stays a dialog (updateui.go).

// white and black are the lights and shades the chip and the card are drawn with.
var (
	white = ui.RGB(255, 255, 255)
	black = ui.RGB(0, 0, 0)
)

// updShaders is false in tests: the tester draws on the CPU, where a shader over a panel takes seconds a frame.
var updShaders = !testing.Testing()

// The chip's light: one pass of updSweep, then updRest before the next.
const (
	updSweep = 1400 * time.Millisecond
	updRest  = 2600 * time.Millisecond
)

// updPanelOpen reports whether the panel is asked for: a version waits, or is on its way in, and it was not closed.
func (a *app) updPanelOpen() bool {
	return a.updOpen && !a.updNotes && (a.updRel != nil || a.updState != updIdle)
}

// updChipShown reports whether the chip is shown: a version waits, or is on its way in, and its card is closed.
func (a *app) updChipShown() bool {
	return !phone && (a.updRel != nil || a.updState != updIdle) && !a.updPanelOpen() && !a.updNotes
}

// The chip's green while the version comes in: its own, for white words on it in light and in dark. Once the
// version is in place the chip is soft, as a soft button is: a step off the header toward the text.
var (
	updGreen400 = ui.RGB(74, 205, 112)
	updGreen600 = ui.RGB(30, 146, 72)
)

// updateChip is the chip of a waiting version, in the header's right end, by the side panel's button. A second after
// the card is closed it opens from the left, growing to its width behind a lit edge, and a second after that a light
// first runs over it. A click updates where it is: it turns green, a ring in place of its mark fills as the version
// comes in and the chip fills with it, smoothly; once the version is in place it is soft and says restart, and a
// click restarts.
func (a *app) updateChip(c *ui.Context) {
	if !a.updChipShown() {
		a.updChipAt = time.Time{}
		return
	}
	if a.updChipAt.IsZero() {
		a.updChipAt = c.Now()
	}
	// it takes its place in the header as the card closes, unseen, and a moment later opens there from the left
	since := c.Now().Sub(a.updChipAt) - updChipDelay
	k := float32(0)
	if fx.still { // reduced motion: it is there at once, and its light does not run
		since, k = updChipUnfold, 1
	} else if since < 0 {
		c.After(-since)
	} else {
		k = float32(min(since.Seconds()/updChipUnfold.Seconds(), 1))
		k = 1 - (1-k)*(1-k)*(1-k)
	}
	if since >= 0 && k < 1 {
		c.AnimationFrame()
	}
	const h = 22
	busy, ready := a.updState == updDownloading, a.updState == updReady
	label := locales.UpdateBadge()
	switch {
	case busy:
		label = locales.UpdateDownloading()
	case ready:
		label = locales.UpdateRestart()
	}
	b := ui.Row(c.Key("upd-chip")).Height(h).Padding(0, 10, 0, 6).Gap(5).AlignItems(ui.Center).Radius(h/2).
		Role(ui.RoleButton).Label(label).Shrink(0).Shadow(0, 1, 2, 0, black.Alpha(0.16))
	if !busy {
		b.Cursor(ui.CursorPointer)
	}
	// g is how green it is and q how gray, each turning on a spring as the update goes on
	g := b.AnimateTo("green", map[bool]float32{true: 1}[busy], springSheet)
	q := b.AnimateTo("gray", map[bool]float32{true: 1}[ready], springSheet)
	cl := ryugo.From(c).Colors
	t := c.Theme()
	soft := ryugo.Mix(t.Surface, t.Text, 0.09)
	top := cl.ColorAccent400.Mix(updGreen400, g).Mix(soft, q)
	bottom := cl.ColorAccent600.Mix(updGreen600, g).Mix(soft, q)
	ink := white.Mix(cl.Text2, q) // its words: white on the color, the text's on the soft
	hover := b.Hovered() && !busy
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		top, bottom := top, bottom
		// read as it is painted (the frames of the download paint and do not build the view), and followed smoothly: the
		// bytes come in steps
		f := a.updEase.follow(a.updProg.frac(), p.Now())
		if hover {
			top, bottom = top.Mix(white, 0.12), bottom.Mix(white, 0.08)
		}
		if busy { // the track: the green, dimmed; what has come in fills it from the left
			p.FillGradient(r, ryugo.InOklch(ui.LinearGradient{From: top.Mix(black, 0.32), To: bottom.Mix(black, 0.32), Angle: 180}), h/2)
			// a pill of its own, not a rectangle clipped to the track, so its ends are as smooth as the chip's
			part := ui.Rect{X: r.X, Y: r.Y, W: max(r.W*f, h), H: r.H}
			if f < 0 { // the size is not told: a part of it runs along, inside the track
				t := float32(p.Now().Sub(a.updChipAt).Seconds()) / 1.2
				t -= float32(int(t))
				part = ui.Rect{X: r.X + (r.W-r.W*0.4)*t, Y: r.Y, W: r.W * 0.4, H: r.H}
			}
			if f != 0 {
				p.FillGradient(part, ryugo.InOklch(ui.LinearGradient{From: top, To: bottom, Angle: 180}), h/2)
			}
			p.AnimationFrame() // the fill follows the download whatever is drawn with shaders
		} else { // the body: lighter at the top, as a button's face
			p.FillGradient(r, ryugo.InOklch(ui.LinearGradient{From: top, To: bottom, Angle: 180}), h/2)
		}
		// the gloss: a light on its upper half, as on glass, following the pill and fading out with no edge of its own
		lit := 1 - q // the soft chip has no gloss, and a hairline for its edge
		p.Clip(r, h/2, func() {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * 0.55}, ui.LinearGradient{From: white.Alpha(0.3 * lit), To: white.Alpha(0), Angle: 180}, 0)
		})
		p.Stroke(r, bottom.Mix(black, 0.25).Alpha(0.55).Mix(cl.Hairline, q), h/2, 1)
	})
	switch {
	case k < 1 && updShaders && shadersOn(): // it opens from the left, behind a lit edge with a glow trailing it
		b.Disabled(true).DimDisabled(false)
		b.Effect(updChipShader.Effect(shader.Options{Uniforms: map[string]any{"Open": k}}))
	case k < 1:
		b.Disabled(true).DimDisabled(false).Opacity(k)
	case updShaders && shadersOn() && !busy && !ready:
		// the light runs while it waits. Its place is a uniform of the effect, set as the view is built, so a pass asks
		// for frames that build it (a painter's frame would paint the light where it was); between two passes the chip
		// asks for none.
		t := since - updChipUnfold - updShimmerDelay
		if t < 0 { // the first pass comes a moment after the chip opened
			c.After(-t)
			break
		}
		t %= updSweep + updRest
		if t < updSweep {
			c.AnimationFrame()
		} else {
			c.After(updSweep + updRest - t)
		}
		b.Effect(updBadgeShader.Effect(shader.Options{Uniforms: map[string]any{
			"Head": float32(t.Seconds() / updSweep.Seconds()), "Radius": float32(h / 2)}}))
	}
	b.Children(func() {
		// its top edge catches the light, and its bottom a shade, as soft shadows inside it rather than a drawn line;
		// on a layer of its own over what the chip draws
		ui.Box(c.Key("upd-chip-lit")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Radius(h/2).PassThrough().
			InsetShadow(0, 1.5, 2, 0, white.Alpha(0.42*(1-q))).InsetShadow(0, -1, 2, 0, black.Alpha(0.12*(1-q)))
		if busy {
			a.updRing(c)
		} else {
			ic := iconUpdate
			if ready {
				ic = iconRestart
			}
			ui.Icon(c, ic).Width(13).Height(13).TextColor(ink)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(680).TextColor(ink).NoWrap()
	})
	if !busy {
		a.updEase = updEase{} // the next download's fill starts from nothing
	}
	if b.Clicked() {
		switch a.updState {
		case updIdle:
			a.updErr = ""
			a.updProg.got.Store(0)
			a.updProg.size.Store(0)
			a.startUpdate()
		case updReady:
			a.restartApp()
		}
	}
}

// An updEase is the chip's fill as it is drawn: it follows how far the download is, closing most of the way in a
// fifth of a second, so that the bytes coming in steps fill it smoothly.
type updEase struct {
	v  float32
	at time.Time
}

// follow moves the fill toward f, as it is at now, and gives it; f < 0 (the size is not told) is given as it is.
func (e *updEase) follow(f float32, now time.Time) float32 {
	if f < 0 {
		return f
	}
	if !e.at.IsZero() {
		dt := float32(now.Sub(e.at).Seconds())
		e.v += (f - e.v) * (1 - float32(math.Exp(float64(-dt/0.08))))
	}
	e.at = now
	return e.v
}

// updRing is the chip's mark while the version comes in: a small ring that fills from the top as the download goes
// to its end, or a part of it turning while the size is not told. How far it is is read as it is painted, as the
// chip's fill is.
func (a *app) updRing(c *ui.Context) {
	ring := ui.Box(c.Key("upd-ring")).Width(13).Height(13).Shrink(0)
	ring.Draw(func(p *ui.Painter, r ui.Rect) {
		f := a.updEase.v // as the chip's fill is drawn, a moment before
		if a.updProg.frac() < 0 {
			f = -1
		}
		cx, cy, rr := r.X+r.W/2, r.Y+r.H/2, r.W/2-1.5
		p.StrokePath((&ui.Path{}).Circle(cx, cy, rr), 2, white.Alpha(0.3))
		from, to := float32(0), f
		if f < 0 {
			t := float32(p.Now().Sub(a.updChipAt).Seconds()) * 1.4
			from = t - float32(int(t))
			to = from + 0.3
		}
		arc := ringFromTop(cx, cy, rr)
		if to > 1 { // past the top: the part from the start too
			p.StrokePath(ringFromTop(cx, cy, rr).Trim(0, to-1), 2, white)
			to = 1
		}
		if to > from {
			p.StrokePath(arc.Trim(from, to), 2, white)
		}
	})
}

// ringFromTop is a circle that starts at its top and goes clockwise, so a trim of it fills as a clock's hand goes.
func ringFromTop(cx, cy, r float32) *ui.Path {
	const k = 0.5522847498
	p := &ui.Path{}
	p.MoveTo(cx, cy-r)
	p.CubeTo(cx+r*k, cy-r, cx+r, cy-r*k, cx+r, cy)
	p.CubeTo(cx+r, cy+r*k, cx+r*k, cy+r, cx, cy+r)
	p.CubeTo(cx-r*k, cy+r, cx-r, cy+r*k, cx-r, cy)
	p.CubeTo(cx-r, cy-r*k, cx-r*k, cy-r, cx, cy-r)
	return p
}

// updChipShader opens the chip from the left as Open goes from 0 to 1: left of a thin white edge it is there, with a
// glow of the edge's light trailing it; right of it, nothing. Nothing is drawn past the chip itself.
var updChipShader = shader.MustCompile(`package main

var Open float

func LayerEffect(pos vec2) vec4 {
	sz := rectSize()
	col := layerSample(pos)
	edge := -6 + (sz.x+12)*Open
	shown := smoothstep(edge+2, edge-2, pos.x)
	end := 1 - smoothstep(0.8, 1.0, Open) // the light goes as it settles
	d := (pos.x - edge) / 1.8
	line := exp(-d*d) * 0.9 * end * col.a
	glow := exp(-max(edge-pos.x, 0)/16) * 0.4 * end * shown * col.a
	out := col * shown
	return vec4(out.rgb+vec3(line+glow), max(out.a, line))
}
`)

// updChipDelay is how long after the card closes the chip comes, updChipUnfold how long it takes to open (a little
// quicker than the card, as it is smaller), and updShimmerDelay how long after it opened its light first runs.
var (
	updChipDelay    = time.Second
	updChipUnfold   = 700 * time.Millisecond
	updShimmerDelay = time.Second
)

// updBadgeShader runs a light over the chip: a slanted band of white from its left to past its right as Head goes
// from 0 to 1, brightest at its middle, and nothing past 1.
var updBadgeShader = shader.MustCompile(`package main

var Head float
var Radius float

func LayerEffect(pos vec2) vec4 {
	sz := rectSize()
	col := layerSample(pos)
	if Head >= 1 {
		return col
	}
	u := pos.x - (pos.y-sz.y*0.5)*0.9 // slanted
	head := -40 + (sz.x+80)*Head
	d := (u - head) / 15
	band := exp(-d*d) * 0.55
	tail := exp(-max(head-u, 0)/36) * step(u, head) * 0.12 // a little light left behind it
	light := (band + tail) * col.a
	return vec4(mix(col.rgb, vec3(col.a), light), col.a)
}
`)

// updateCard is the notice of a waiting version (#681): one dark surface hanging from the middle of the window's top
// edge, its shoulders curving into the edge. It comes down out of the edge as a small notch with the update's mark and
// its title, then opens on a spring into a panel with a line and what to do; put away, it closes back into the notch
// and goes up into the edge, as it came. While the version comes in, a bar fills with it and says how far; once it is
// in place, the mark is green, and restart.
func (a *app) updateCard(c *ui.Context) {
	open := a.updPanelOpen()
	if !open && (a.updPanelAt.IsZero() || a.updDrop < 0.005) {
		a.updPanelAt, a.updDrop = time.Time{}, 0
		return
	}
	start := open && a.updPanelAt.IsZero() // it was not drawn: it starts up in the edge, closed
	if start {
		a.updPanelAt = c.Now()
	}
	st := a.updState
	ui.Overlay(c, func() {
		n := ui.Column(c.Key("upd-notice")).Absolute().Top(0).Left(0).Right(0).AlignItems(ui.Center).PassThrough()
		// it comes down, then opens; it closes, then goes up: each waits for the other to be nearly done
		if start {
			n.Jump("drop", 0)
			n.Jump("open", 0)
		}
		e := n.AnimateTo("open", b2f(open && a.updDrop > 0.85), updSpringOpen)
		drop := n.AnimateTo("drop", b2f(open || e > 0.12), updSpringDrop)
		if fx.still {
			e, drop = b2f(open), b2f(open)
		}
		a.updDrop = max(drop, 0)
		if open || drop > 0.005 {
			c.AnimationFrame()
		}
		n.Children(func() { a.updNotice(c, st, drop, max(e, 0)) })
	})
}

// The notice's springs: down out of the edge with a little give, and open slower, settling softly.
var (
	updSpringDrop = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.18}}
	updSpringOpen = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.1}}
)

// The notice's measures: closed, a notch updNotchW by updNotchH; open, a panel updCardW wide; its shoulders' width
// (the curve from the window's edge into its sides) and its foot's corners' radius, closed and open.
const (
	updNotchW        = 232
	updNotchH        = 38
	updNotchShoulder = 12
	updNotchR        = 16
	updOpenR         = 22
)

// updInk is the notice's surface, the same in light and in dark: near black, a little blue.
var updInk = ui.Hex("#0d0f16")

// updNotice is the notice as it is drawn: drop is how far down out of the window's edge it is, e how far open, from
// the notch (0) to the panel (1).
func (a *app) updNotice(c *ui.Context, st updateState, drop, e float32) {
	cl := ryugo.From(c).Colors
	s := float32(updNotchShoulder)
	w := updNotchW + (updCardW-updNotchW)*min(e, 1.04)
	rr := updNotchR + (updOpenR-updNotchR)*min(e, 1)
	n := ui.Column(c.Key("upd-card")).Width(w+2*s).Padding(0, s, 0, s).Role(ui.RoleDialog).Label(a.updTitle(st)).
		Translate(0, -(1-drop)*(updNotchH+12))
	glow := ryugo.Mix(updInk, cl.Accent, 0.5)
	n.Draw(func(p *ui.Painter, b ui.Rect) {
		body := ui.Rect{X: b.X + s, Y: b.Y, W: b.W - 2*s, H: b.H}
		for i, al := range []float32{0.05, 0.05, 0.04, 0.03} { // a soft shadow under it, in layers widening down
			d := float32(i+1) * 3
			p.Fill(ui.Rect{X: body.X - d/2, Y: body.Y + d, W: body.W + d, H: body.H}, black.Alpha(al*drop), rr+d/2)
		}
		path := updNotchPath(b, s, rr)
		p.FillPath(path, updInk)
		// the accent, faintly, as a light from under the window's edge at its middle
		p.Clip(body, rr, func() {
			p.FillRadialGradient(ui.Rect{X: body.X, Y: body.Y - body.H*0.4, W: body.W, H: body.H * 1.2}, ryugo.RadialInOklch(ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.2}, Radius: body.W * 0.55,
				Stops: []ui.GradientStop{{Color: glow.Alpha(0.55), At: 0}, {Color: glow.Alpha(0), At: 1}}}), 0)
		})
		p.StrokePath(path, 1, white.Alpha(0.09)) // a faint rim, so it stands off a dark ground too
	})
	n.Children(func() {
		ui.Row(c).FillWidth().Height(updNotchH).Gap(9).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.updMark(c, cl, st, "upd-notch")
			ui.Text(c, a.updTitle(st)).FontSize(13.5).FontWeight(600).TextColor(white).NoWrap()
		})
		if e <= 0.01 {
			return
		}
		// what it says and what can be done, its height and its sight opening with it
		in := min(max((e-0.25)/0.75, 0), 1)
		ui.Column(c.Key("upd-body")).FillWidth().MaxHeight(130*min(e, 1)).Clip().Opacity(in).Translate(0, (1-in)*-6).
			Disabled(e < 0.9).DimDisabled(false).Children(func() { a.updCardBody(c, cl, st, "upd-card") })
	})
	a.updCardStay(c, n, e)
}

// updNotchPath is the notice's outline in b: along the window's edge at its top, down into its sides through concave
// shoulders s wide, and round at its foot's corners, of radius rr.
func updNotchPath(b ui.Rect, s, rr float32) *ui.Path {
	x0, x1, y0, y1 := b.X, b.X+b.W, b.Y, b.Y+b.H
	k := float32(0.5523) // a quarter circle's handles
	return (&ui.Path{}).MoveTo(x0, y0).
		CubeTo(x0+s*k, y0, x0+s, y0+s*(1-k), x0+s, y0+s).
		LineTo(x0+s, y1-rr).
		CubeTo(x0+s, y1-rr*(1-k), x0+s+rr*(1-k), y1, x0+s+rr, y1).
		LineTo(x1-s-rr, y1).
		CubeTo(x1-s-rr*(1-k), y1, x1-s, y1-rr*(1-k), x1-s, y1-rr).
		LineTo(x1-s, y0+s).
		CubeTo(x1-s, y0+s*(1-k), x1-s*k, y0, x1, y0).
		Close()
}

// updStay is how long the card of a waiting version stays once open, with the pointer off it, before it goes to the
// header as Later puts it (#400).
var updStay = 4 * time.Second

// updCardStay puts the open card away by itself, as Later does, when it has stayed updStay with the pointer off it: a
// notice, it does not keep its place on the screen. Only the card of a waiting version goes; once it downloads or is
// ready, it stays.
func (a *app) updCardStay(c *ui.Context, card ui.Element, k float32) {
	if card.Hovered() {
		a.updHeldAt = c.Now()
	}
	if k < 0.98 || a.updState != updIdle {
		return
	}
	from := a.updPanelAt.Add(updUnfold)
	if a.updHeldAt.After(from) {
		from = a.updHeldAt
	}
	if left := updStay - c.Now().Sub(from); left > 0 {
		c.After(left)
		return
	}
	a.updOpen = false // the chip opens in its place
	c.AnimationFrame()
}

// updCardW is the card's width: a notice, small.
const updCardW = 264

// updCardBody is what the notice holds open, under its title, as it is in state st: a line (that the library is safe,
// or why it failed) and what can be done, in white on its dark surface; the mark and the title are the notch's
// (#681), with no version or date (#400). Later is how it is put away. key names its elements.
func (a *app) updCardBody(c *ui.Context, cl ryugo.Colors, st updateState, key string) {
	line := locales.UpdateSafety()
	if a.updErr != "" && st != updDownloading && st != updReady {
		line = a.updErr
	}
	ui.Row(c).FillWidth().Padding(0, 14).Children(func() { ui.Box(c).Grow(1).Height(1).Background(white.Alpha(0.08)) })
	ui.Text(c, line).FontSize(12.5).LineHeight(1.45).TextColor(white.Alpha(0.66)).Wrap().Padding(10, 16, 0, 16)
	// the bar's well and its words in the surface's colors
	dark := cl
	dark.Well, dark.Text2 = white.Alpha(0.12), white.Alpha(0.75)
	ui.Row(c).FillWidth().Padding(12, 12, 12, 12).Children(func() {
		ui.Row(c).Grow(1).Height(30).Gap(6).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			a.updCardActions(c, dark, st, key) // as tall in each state, so the notice does not move
		})
	})
}

// updUnfold is about how long the notice takes to come down and open: its stay (updStay) counts from then.
var updUnfold = 900 * time.Millisecond

// updMark is the card's mark: a round badge, glossy as the chip, with the update's sign; green with the restart's once
// the version is in place.
func (a *app) updMark(c *ui.Context, cl ryugo.Colors, st updateState, key string) {
	from, to, ic := cl.ColorAccent400, cl.ColorAccent600, iconUpdate
	if st == updReady {
		from, to, ic = updGreen400, updGreen600, iconRestart
	}
	updBadge(c, from, to, ic, key)
}

// updBadge is a notice's round mark, from at its top to to at its bottom, with a gloss on its upper half and the icon
// ic in white.
func updBadge(c *ui.Context, from, to ui.Color, ic *ui.SVG, key string) {
	const d = 24
	m := ui.Box(c.Key(key + "-mark")).Width(d).Height(d).Radius(d / 2).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	m.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ryugo.InOklch(ui.LinearGradient{From: from, To: to, Angle: 180}), d/2)
		p.Clip(r, d/2, func() { // the gloss on its upper half follows the circle and fades out, with no edge of its own
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * 0.55}, ui.LinearGradient{From: white.Alpha(0.3), To: white.Alpha(0), Angle: 180}, 0)
		})
	})
	m.Children(func() { ui.Icon(c, ic).Width(13).Height(13).TextColor(white) })
}

// updTitle is the card's title in state st: that there is an update, that it comes in, or that it is ready.
func (a *app) updTitle(st updateState) string {
	switch st {
	case updDownloading:
		return locales.UpdateDownloading()
	case updReady:
		return locales.UpdateBadgeReady()
	}
	return locales.UpdateNewUpdate()
}

// updCardActions are what can be done in state st: update now or later; while it downloads, how far; once in place,
// restart.
func (a *app) updCardActions(c *ui.Context, cl ryugo.Colors, st updateState, key string) {
	switch st {
	case updDownloading:
		a.updBar(c, cl, key)
	case updReady:
		if updButton(c, key+"-later2", locales.UpdateLater(), ui.Color{}) {
			a.updOpen = false
		}
		if updButton(c, key+"-restart", locales.UpdateRestart(), updGreen600) {
			a.restartApp()
		}
	default:
		if updButton(c, key+"-later", locales.UpdateLater(), ui.Color{}) {
			a.updOpen = false // the chip opens in its place
		}
		if updButton(c, key+"-now", locales.UpdateUpdateNow(), cl.Accent) {
			a.startUpdate()
		}
	}
}

// updButton is a button of the notice, a pill on its dark surface: filled with fill, lit faintly at its top, or,
// with no fill, a glassy white; its label in white. It reports whether it was clicked.
func updButton(c *ui.Context, key, label string, fill ui.Color) bool {
	b := ui.Row(c.Key(key)).Height(30).Padding(0, 14).Radius(15).AlignItems(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	hot := b.AnimateTo("hot", b2f(b.Hovered())*(1-0.5*b2f(b.Pressed())), ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true})
	if fill.A == 0 {
		b.Background(white.Alpha(0.08+0.06*hot)).Border(1, white.Alpha(0.1))
	} else {
		top := fill.Mix(white, 0.16+0.08*hot)
		b.LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: top, To: fill})).Border(1, white.Alpha(0.14)).
			Shadow(0, 2, 8, -2, fill.Alpha(0.5))
	}
	b.Children(func() { ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(white).NoWrap() })
	return b.Clicked()
}

// updBar is the card's bar while the version comes in: a well, as Ryugo's Progress has, filling on a spring, deep in
// the accent at its start and lighter toward its end, and how far it is beside it. Its size not told yet, the well is
// full and pale. It asks for frames while it shows: the percentage and the fill are built each frame.
func (a *app) updBar(c *ui.Context, cl ryugo.Colors, key string) {
	f := a.updProg.frac()
	if a.updState == updReady { // the card's download at its end, outside the wave
		f = 1
	}
	c.AnimationFrame()
	const h = 6
	well := ui.Box(c.Key(key + "-bar")).Grow(1).Height(h).Radius(h / 2).Background(cl.Well).Clip().Role(ui.RoleProgress).
		Label(locales.UpdateDownloading())
	if f >= 0 {
		well.Range(0, 1, float64(f))
	}
	light := cl.ColorAccent400.Mix(white, 0.7) // the fill's color at its end
	well.Children(func() {
		fill := ui.Box(c.Key(key + "-fill")).Absolute().Top(0).Bottom(0).Left(0).Radius(h / 2)
		v := float32(1)
		if f < 0 {
			fill.Background(light.Alpha(0.5))
		} else {
			v = fill.AnimateTo("v", f, springSheet)
			fill.LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 90,
				Stops: []ui.GradientStop{{Color: cl.ColorAccent600, At: 0}, {Color: cl.ColorAccent400, At: 0.55}, {Color: light, At: 1}}}))
		}
		fill.WidthPercent(100 * min(max(v, 0), 1))
		if v > 0.001 {
			fill.MinWidth(h)
		}

	})
	pct := ""
	if f >= 0 {
		pct = strconv.Itoa(int(f*100)) + "%"
	}
	ui.Text(c, pct).FontSize(12).FontWeight(600).TextColor(cl.Text2).FontFeatures("tnum").Width(36).TextAlign(ui.End).NoWrap()
}
