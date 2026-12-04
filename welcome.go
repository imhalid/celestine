package main

import (
	"math"
	"os"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The first opening, as the PS3 started (#698), in the app's own window on every system (a first run, the settings'
// button, or CELESTINE_WELCOME=1): the window's ground darkens to black, and out of the dark the wave comes up, slowly,
// the one the cross lies on (crosswave.go); the app's name rises into it in white, blooming, and when it is there a box
// of glass says "Başla". Pressed, the app opens out of the button on the cross, a ring of light running over it (a
// shader on the whole window, reveal below), and the wave goes. It was once a layer of its own over the desktop, a
// window without a frame over the whole display: it is the app's now, as the PS3's start was the console's.

// welcomeShaders is false in the tests, whose CPU renderer runs a shader far too slowly to step through a
// few seconds of frames: they check where the welcome is, not how it looks (that is looked at in the app).
var welcomeShaders = true

// welcomeState is where the welcome is.
type welcomeState struct {
	on       bool      // it is up: the intro or the opening
	start    time.Time // the first frame of it
	goAt     time.Time // when Başla was pressed; zero until then
	origin   ui.Point  // where the opening runs out from: the button
	win      *mygo.Window
	chosen   bool      // the welcome has started: the ground comes, and then the opening, by itself
	chosenAt time.Time // when
	sounded  bool      // soundWelcome has already played for this welcome session
	wave     waveState // the wave it comes up on, its own: the cross under it, hidden, draws the cross's
}

const (
	welVeil   = 0.8  // the window darkens over this long
	welMeshAt = 0.25 // and the ground's colors come in from here, over welMesh
	welMesh   = 1.2
	welPause  = 0.0  // the ground starts at once
	welHead   = 0.60 // then the words rise in, and Başla
	welButton = 0.90
	welOpen   = 2.1 // the opening takes this long, in seconds, unless its look says otherwise
)

// wantWelcome: the first run of a library that keeps its settings, or when asked (CELESTINE_WELCOME=1, or 0 for never).
func (a *app) wantWelcome() bool {
	switch os.Getenv("CELESTINE_WELCOME") {
	case "1":
		return true
	case "0": // a run without it, whatever the settings say
		return false
	}
	return !a.settings.WelcomeDone && (a.settingsFile != "" || a.settingsStore != nil)
}

// welcomeAgain is the command, and the button of the settings: the welcome, once more, in the window.
func (a *app) welcomeAgain() {
	a.wel = welcomeState{on: true, win: a.wel.win}
	a.settings.WelcomeDone = false
}

// welcomeUp: the welcome has the window.
func (a *app) welcomeUp() bool { return a.wel.on }

// ---- the shaders ----

// ---- the frames ----

// welcomeClock is how far the intro is, in seconds; the first frame starts it.
func (a *app) welcomeClock(c *ui.Context) float64 {
	if a.wel.start.IsZero() {
		a.wel.start = c.Now()
	}
	return c.Now().Sub(a.wel.start).Seconds()
}

// welcomeProgress is how far the opening is, 0 until Başla, then to 1.
func (a *app) welcomeProgress(c *ui.Context) float64 { return a.welcomeProgressAt(c.Now()) }

// welcomeProgressAt is how far the opening is at now: what a paint asks, with the time of its own frame.
func (a *app) welcomeProgressAt(now time.Time) float64 {
	if a.wel.goAt.IsZero() {
		return 0
	}
	if fx.still { // reduced motion: the window is there at once
		return 1
	}
	return easeOut(now.Sub(a.wel.goAt).Seconds() / 2.3)
}

// welcomeContinue starts the welcome: the ground comes, and then the opening, by itself (welcomeView).
func (a *app) welcomeContinue(c *ui.Context) {
	if a.wel.chosen {
		return
	}
	a.wel.chosen, a.wel.chosenAt = true, c.Now()
	a.wel.start = c.Now().Add(time.Duration(welPause * float64(time.Second))) // the ground's clock
	c.AnimationFrame()
}

// welcomeSkip is Esc: no welcome, the app at once.
func (a *app) welcomeSkip(c *ui.Context) {
	a.wel.on = false
	a.welcomeSeen()
	c.Invalidate()
}

// welcomeSeen keeps that the welcome was seen, so that it is not shown again; one asked for by the variable is a
// look, not a first run.
func (a *app) welcomeSeen() {
	if os.Getenv("CELESTINE_WELCOME") != "1" {
		a.settings.WelcomeDone = true
		a.saveSettings()
	}
}

// fadeWindow takes the opacity of w from one value to another, eased, after delay seconds, over dur, and then does
// then (if any): a window's material, and a window as a whole, cannot fade by themselves.
func (a *app) fadeWindow(w *mygo.Window, from, to, delay, dur float64, then ...func()) {
	go func() {
		defer a.guard()
		time.Sleep(time.Duration(delay * float64(time.Second)))
		start := time.Now()
		for {
			t := time.Since(start).Seconds() / dur
			if w.IsDestroyed() {
				return
			}
			w.SetOpacity(from + (to-from)*smoothstep(t))
			if t >= 1 {
				for _, f := range then {
					f()
				}
				return
			}
			time.Sleep(16 * time.Millisecond)
		}
	}()
}

// onlyOnce is fn for the first call and nothing for the later ones. Unlike sync.Once, a later call does not wait for
// the first to finish: fn may wait for the main thread (showing a window does), and a call made on the main thread
// meanwhile would hold it, each waiting on the other (#567).
func onlyOnce(fn func()) func() {
	var called atomic.Bool
	return func() {
		if called.CompareAndSwap(false, true) {
			fn()
		}
	}
}

// welcomeBackdrop draws the ground (the veil and the wave on it), built before the app's own root, so that it is under it.
func (a *app) welcomeBackdrop(c *ui.Context) {
	if !a.wel.on {
		return
	}
	a.welcomeClock(c) // its first frame starts the clock
	tok := ryugo.From(c)
	if !a.wel.chosen { // the window asks first: the ground comes with Devam
		return
	}
	base := tok.Colors.Card // the veil darkens the app's own ground
	dark := float32(0)
	if tok.Dark {
		dark = 1
	}
	// while the app opens, the ground keeps to outside the ring that shows it
	open, radius, prog := float32(0), float32(0), float32(0)
	if !a.wel.goAt.IsZero() {
		p := a.welcomeProgress(c)
		open, radius, prog = 1, float32(a.welcomeRadius(c, p)), float32(p)
	}
	ui.Box(c.Key("welcome-ground")).Absolute().Fill().Draw(func(p *ui.Painter, r ui.Rect) {
		if !welcomeShaders || !shadersOn() {
			return
		}
		// the steps are timed by the paint's own frame: the view is built again only now and then (welcomeView)
		t := p.Now().Sub(a.wel.start).Seconds()
		welcomeDefaultGround.Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": float32(t), "Fade": float32(1), "Veil": float32(smoothstep(t / welVeil)), "Mesh": float32(0), "Dark": dark,
			"InWin": float32(1), "Open": open, "Origin": []float32{a.wel.origin.X, a.wel.origin.Y}, "Radius": radius, "Prog": prog,
			"Base": []float32{float32(base.R) / 255, float32(base.G) / 255, float32(base.B) / 255, 1},
			"Win":  []float32{0, 0, r.W, r.H},
		}})
		p.AnimationFrame()
	})
	// the wave, coming up out of the dark as the veil comes; the app, opening in the ring, covers it
	if welcomeShaders && shadersOn() {
		shown := smoothstep(c.Now().Sub(a.wel.start).Seconds() / welVeil)
		ui.Box(c.Key("welcome-wave")).Absolute().Fill().PassThrough().Opacity(float32(shown)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				light := smoothstep((p.Now().Sub(a.wel.start).Seconds() - welMeshAt) / welMesh)
				a.paintWaveOf(&a.wel.wave, p, r, a.settings.Wave, !fx.still, float32(light))
				p.AnimationFrame()
			})
	}
}

// welcomeRoot hides the app until Başla, and then opens it with the shader.
func (a *app) welcomeRoot(c *ui.Context, root ui.Element) {
	if !a.wel.on {
		return
	}
	if a.wel.goAt.IsZero() {
		root.Hidden(true)
		return
	}
	prog := a.welcomeProgress(c)
	if prog >= 1 {
		a.welcomeEnd(c)
		return
	}
	o := a.wel.origin
	radius := a.welcomeRadius(c, prog)
	if welcomeShaders && shadersOn() {
		w, h := c.Size()
		root.Effect(welcomeDefaultOpening.Effect(shader.Options{
			Uniforms: map[string]any{"Origin": []float32{o.X, o.Y}, "Radius": float32(radius), "Prog": float32(prog), "Size": []float32{w, h},
				"Time": float32(c.Now().Sub(a.wel.goAt).Seconds())},
			MaxSampleOffset: ui.Point{X: 40, Y: 40},
		}))
	}
	c.AnimationFrame()
}

// welcomeRadius is how far the ring has run: past the farthest corner at the end, with the width of the edge.
func (a *app) welcomeRadius(c *ui.Context, prog float64) float64 {
	w, h := c.Size()
	o := a.wel.origin
	far := math.Hypot(math.Max(float64(o.X), float64(w)-float64(o.X)), math.Max(float64(o.Y), float64(h)-float64(o.Y)))
	return prog * (far + 160)
}

// welcomeEnd: the app is all there. The welcome is done and not shown again.
func (a *app) welcomeEnd(c *ui.Context) {
	a.wel.on = false
	a.welcomeSeen()
	c.Invalidate()
}

// welcomeStart: Başla (or Enter), from where the button is.
func (a *app) welcomeStart(c *ui.Context, from ui.Rect) {
	if !a.wel.goAt.IsZero() {
		return
	}
	w, h := c.Size()
	if from.W == 0 { // the button has not been laid out: the middle, low
		from = ui.Rect{X: w/2 - 1, Y: h*0.72 - 1, W: 2, H: 2}
	}
	a.wel.origin = ui.Point{X: from.X + from.W/2, Y: from.Y + from.H/2}
	a.wel.goAt = c.Now()
	c.AnimationFrame()
}

// welcomeView is the app's logo and its name (the same in every language) and Başla, over the ground, and nothing
// else, which keeps the welcome quiet (#507): the ground starts on the first frame, and the words and the button rise in one after another as it
// comes. Başla (or Enter) starts the opening from the button; Esc goes straight to the app. They lift off as the
// app opens.
func (a *app) welcomeView(c *ui.Context) {
	if !a.wel.on {
		return
	}
	a.welcomeClock(c)
	if !a.wel.chosen {
		a.welcomeContinue(c)
	}
	el := c.Now().Sub(a.wel.chosenAt).Seconds()
	prog := a.welcomeProgress(c)
	going := !a.wel.goAt.IsZero()
	if going { // lifting off: a frame each frame, the app's window has its own
		c.AnimationFrame()
	} else if el < welButton+1.0 {
		c.After(16 * time.Millisecond)
	}
	rise := ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.12}}
	rises := func(e ui.Element, at float64) ui.Element {
		pose := ui.Pose{Y: 36, Fade: 1}
		if el >= at {
			pose = ui.Pose{}
		}
		return e.AnimatePose(pose, rise)
	}
	w, h := c.Size()
	var button ui.Element
	start := func() {
		if !going && button.Bounds().W > 0 {
			a.welcomeStart(c, button.Bounds())
		}
	}
	ui.Overlay(c, func() {
		stage := ui.Column(c.Key("welcome")).Absolute().Left(0).Top(0).Width(w).Height(h).AlignItems(ui.Center).Justify(ui.Center)
		stage.Opacity(float32(1-min(1, prog*3))).Translate(0, float32(-24*prog))
		stage.Children(func() {
			if logo := welcomeLogoImage(); logo != nil {
				rises(ui.Image(c.Key("w-logo"), logo).Size(112, 112), welHead)
				ui.Box(c.Key("w-gap1")).Height(4)
			}
			// the name as the cross writes its words: white, a glow close about its letters, the PS3's bloom
			rises(ui.Text(c.Key("w-head"), "Celestine").FontSize(44).FontWeight(500).LetterSpacing(1).TextColor(crossInk).
				TextShadow(0, 0, 10, crossBloom(1, 0.55)).TextAlign(ui.Center), welHead+0.08)
			ui.Box(c.Key("w-gap2")).Height(18)
			glow, b := a.welcomeButton(c)
			rises(glow, welButton)
			button = b
		})
	})
	if going {
		return
	}
	if el >= welButton && c.Shortcut(0, ui.KeyEnter) {
		start()
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.welcomeSkip(c)
	}
	if button.Clicked() {
		start()
	}
}

// welcomeButton is Başla as the PS3's chosen button was: a box of white glass, lighter at its top and edged with
// white, its words dark, and a soft light about it that breathes once the box has risen; brighter under the pointer,
// pressed in when pressed. glow is the box with the room its light takes round it, which rises; button is the box,
// what is pressed and has the pointer.
func (a *app) welcomeButton(c *ui.Context) (glow, button ui.Element) {
	const pad = 28 // the light's room round the box
	bw, bh := float32(176), float32(46)
	var hover bool
	glow = ui.Box(c.Key("w-go-glow")).Width(bw + 2*pad).Height(bh + 2*pad).AlignItems(ui.Center).Justify(ui.Center)
	glow.Draw(func(p *ui.Painter, r ui.Rect) {
		in := smoothstep((p.Now().Sub(a.wel.chosenAt).Seconds() - welButton - 0.2) / 1.1) // the light, after the box
		if in <= 0 {
			p.AnimationFrameRate(30)
			return
		}
		breath := 0.5 + 0.5*math.Sin(p.Now().Sub(a.wel.start).Seconds()*2*math.Pi/2.8)
		light := float32(in * (0.22 + 0.18*breath))
		if hover {
			light += 0.12
		}
		box := ui.Rect{X: r.X + pad, Y: r.Y + pad, W: bw, H: bh}
		p.Shadow(box, 10, 0, 0, 22, 2, ui.RGBA(255, 255, 255, light))
		if !fx.still {
			p.AnimationFrameRate(30)
		}
	})
	glow.Children(func() {
		button = ui.Box(c.Key("w-go")).Width(bw).Height(bh).Radius(10).AlignItems(ui.Center).Justify(ui.Center).
			Role(ui.RoleButton).Label(locales.WelcomeStart()).Cursor(ui.CursorPointer).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGB(255, 255, 255), At: 0}, {Color: ui.RGB(212, 218, 230), At: 1}}}).
			Border(1, ui.RGB(255, 255, 255))
		hover = button.Hovered()
		if button.Pressed() {
			button.Scale(0.97, 0.97)
		}
		ink := ui.RGB(10, 14, 28)
		button.Children(func() {
			ui.Row(c.Key("w-go-label")).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, locales.WelcomeStart()).FontSize(16.5).FontWeight(600).TextColor(ink)
				ui.Icon(c, iconArrowRight).Width(16).Height(16).TextColor(ink)
			})
		})
	})
	return glow, button
}

var iconArrowRight = icon(`<path d="M5 12h14M13 6l6 6-6 6"/>`)

var welcomeLogoCached ui.ImageSource

func welcomeLogoImage() ui.ImageSource {
	if welcomeLogoCached == nil {
		welcomeLogoCached, _ = decodePicture("icon.png", appIcon)
	}
	return welcomeLogoCached
}

const welcomeRingShared = `
func hash(p vec2) float { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453) }
func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), u.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), u.x), u.y)
}
func ringEdge(pos vec2, origin vec2, radius float, prog float) float {
	dir := normalize(pos - origin + vec2(0.0001, 0))
	wob := (noise(dir*1.3+vec2(prog*1.8, 3.1))*0.75 + noise(dir*3.1+vec2(7.3, prog*2.6))*0.25 - 0.5) * 70 * sin(prog*3.14159)
	return radius + wob
}
`

const welcomeFBM = `
func fbm(p vec2) float {
	v := 0.0
	a := 0.5
	for i := 0; i < 5; i++ {
		v += a * noise(p)
		p = p*2.03 + vec2(1.7, 9.2)
		a *= 0.5
	}
	return v
}
`

var welcomeDefaultGround = shader.MustCompile(`package main
var Origin vec2
var Radius float
var Prog float
var Open float
var Time float
var Fade float
var Veil float
var Mesh float
var Dark float
var Base vec4
var Win vec4
var InWin float
func tint(i int) vec3 {
	a := vec3(0.10, 0.56, 0.62)
	b := vec3(0.20, 0.20, 0.62)
	if i == 0 || i == 4 { return mix(a, vec3(0.30, 0.80, 0.74), float(i)/8) }
	if i == 2 { return mix(a, b, 0.35) }
	if i == 5 { return mix(b, vec3(0.42, 0.28, 0.80), 0.5) }
	return b
}
func node(i int, t float) vec2 {
	fi := float(i)
	ph := fi*2.1 + 0.7
	at := vec2(cos(fi*1.0472+0.4), sin(fi*1.0472+0.4)) * vec2(0.46, 0.32)
	return at + vec2(0.20*sin(t*0.09+ph)+0.06*sin(t*0.21+ph*1.7), 0.15*cos(t*0.07+ph*1.3)+0.05*cos(t*0.17+ph))
}
func layer(p vec2, e float, pos vec2) vec4 {
	q := p + vec2(0.07*sin(p.y*2.6+Time*0.12), 0.06*cos(p.x*2.2-Time*0.10))
	col := vec3(0)
	ws := 0.0
	for i := 0; i < 6; i++ {
		d := distance(q, node(i, Time))
		w := 1.0 / (pow(d, 2.4) + 0.004)
		col += tint(i) * w
		ws += w
	}
	col = col / ws * mix(1.0, 0.84, Dark)
	a := 0.86 * (1 - smoothstep(0.30, 1.20, e))
	return vec4(col*a, a)
}
func hash21(p vec2) float {
	q := fract(p * vec2(123.34, 456.21))
	q += dot(q, q+45.32)
	return fract(q.x * q.y)
}
func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	p := (pos - sz*0.5) / sz.y
	e := length((pos - sz*0.5) / (sz * 0.5))
	va := Veil * mix(0.34, 0.80, smoothstep(0.0, 1.3, e))
	le := e
	if InWin > 0.5 {
		va = Veil * mix(0.0, 0.22, smoothstep(0.2, 1.4, e))
		le = e * 0.55
	}
	out := vec4(0, 0, 0, va) + Base*(1-va)
	lay := layer(p, le, pos) * Mesh
	out = lay + out*(1-lay.a)
	g := (hash21(dst.xy) - 0.5) * 0.05
	out.rgb += vec3(g) * out.a
	if Open > 0.5 {
		d := distance(pos, Origin)
		edge := ringEdge(pos, Origin, Radius, Prog)
		out *= smoothstep(edge-40, edge, d)
	}
	return out * Fade
}
` + welcomeRingShared)

var welcomeDefaultOpening = shader.MustCompile(`package main
var Origin vec2
var Radius float
var Prog float
var Time float
func line(d float, at float, w float) float {
	t := (d - at) / w
	return exp(-t * t)
}
func curled(p vec2, r float, life float, t float) float {
	l := length(p)
	near := exp(-((l-r)/260)*((l-r)/260))
	tw := 1.1 * near * life * (0.6 + 0.4*sin(atan2(p.y, p.x)*3+t*0.7))
	c := cos(tw)
	s := sin(tw)
	p = vec2(c*p.x-s*p.y, s*p.x+c*p.y)
	q := p / 170
	w1 := vec2(fbm(q+vec2(0, t*0.35)), fbm(q+vec2(5.2, 1.3)-t*0.25)) - 0.5
	w2 := vec2(fbm(q*2.1+w1*2.6+vec2(1.7, 9.2)), fbm(q*2.1+w1*2.6+vec2(8.3, 2.8))) - 0.5
	w3 := vec2(noise(q*6+w2*4+vec2(t*0.5, 0)), noise(q*6+w2*4+vec2(3.3, -t*0.5))) - 0.5
	warp := (w1 + w2*0.8 + w3*0.35) * 210 * life * (0.35 + 0.65*near)
	return length(p + warp)
}
func LayerEffect(pos vec2) vec4 {
	rel := pos - Origin
	d0 := length(rel)
	dir := rel / max(d0, 0.001)
	live := 1 - smoothstep(0.6, 1.0, Prog)
	curl := sin(min(Prog*1.3, 1)*3.14159*0.5+0.6) * live
	d := curled(rel, Radius, curl, Time)
	edge := Radius
	inside := 1 - smoothstep(edge-28, edge, d)
	x := clamp((edge-d)/150, 0, 1)
	bulge := (1 - x) * (1 - x) * live
	off := dir * bulge * 22
	split := dir * bulge * 6
	r := layerSample(pos - off - split)
	g := layerSample(pos - off)
	b := layerSample(pos - off + split)
	col := vec4(r.r, g.g, b.b, g.a) * inside
	col.rgb += col.rgb * bulge * 0.22
	at := edge - 10
	rim := vec3(line(d, at+2.4, 3.0), line(d, at, 2.8), line(d, at-2.4, 3.0))
	ang := atan2(dir.y, dir.x)
	tint := mix(vec3(0.68, 0.80, 1.0), vec3(1.0, 0.76, 0.94), 0.5+0.5*sin(ang*1.5+Time*1.6))
	glow := tint * line(d, at, 24) * 0.30
	smoke := fbm(rel/90 + vec2(Time*0.4, 0))
	trail := tint * line(d, at-60, 55) * smoothstep(0.45, 0.75, smoke) * 0.22
	pop := vec3(0.85, 0.90, 1.0) * exp(-d0/(16+Radius*0.35)) * (1 - smoothstep(0.0, 0.2, Prog)) * 0.9
	light := (rim*1.05 + glow + trail)*live + pop
	shadow := exp(-max(d-edge, 0)/36) * step(edge, d) * 0.26 * live
	out := col
	out.rgb += light
	a := max(out.a, min(max(max(light.r, light.g), light.b), 1))
	return vec4(out.rgb, max(a, shadow))
}
` + welcomeFBM + welcomeRingShared)
