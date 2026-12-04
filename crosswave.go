package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/imhalid/celestine/internal/cross"
)

// The wave under the cross (#698): the window's ground, five colors blended (four corners and the center) - a blue
// nearly black until another coloring is chosen - a veil of silk seen edge on that folds slowly across it, and specks
// of light drifting with the veil. It moves thirty times a second, under the cross and under the screens, whose cards
// let it show through (screenView), as the PS3's went on under what it opened. With reduced motion it stands still,
// and with the shader effects off it is a gradient of its colors. iBox's PS3 theme drew it
// first (src/components/home/xmbWave.ts, MIT: internal/cross/LICENSE-ibox); its mesh and its points, which MyGo's
// fragment shaders do not draw, are here a veil found pixel by pixel and the specks drawn as instances.

// crossShaders is false in the tests, whose CPU renderer runs a shader far too slowly: the wave is its gradient there.
var crossShaders = true

// waveState is the wave as the paints keep it, between them: its clock and the colors it shows, which glide to a
// coloring newly chosen. Only the paint reads and writes it.
type waveState struct {
	clock   cross.Clock
	shown   [15]float32
	shownAt time.Time
	has     bool
	light   float32 // how lit the wave is now, gliding to 1 under the cross and to waveDim under a screen
	specks  shader.Instances
}

// waveDim is how lit the wave is under a screen: dimmed, as the PS3's was under what it opened, for the words over it.
const waveDim = 0.55

// waveFade is how long the wave takes to dim and to light up again.
const waveFade = 300 * time.Millisecond

// paintWave paints the wave in r, in coloring n (cross.Of), moving or still, lit to light (1 whole, waveDim under a
// screen).
func (a *app) paintWave(p *ui.Painter, r ui.Rect, n int, moving bool, light float32) {
	a.paintWaveOf(&a.wave, p, r, n, moving, light)
}

// paintWaveOf is paintWave from the wave w: the cross's, or the welcome's, which comes out of the dark on its own
// while the app's window, hidden, draws the cross's.
func (a *app) paintWaveOf(w *waveState, p *ui.Painter, r ui.Rect, n int, moving bool, light float32) {
	now := p.Now()
	target := cross.Ground(n, a.clock())
	flat := !crossShaders || fx.noShaders
	if !w.has || !moving || flat { // a gradient asks for no frames to glide in: it takes the coloring at once
		w.shown, w.light = target, light
	} else {
		w.shown = cross.Glide(w.shown, target, now.Sub(w.shownAt))
		step := float32(now.Sub(w.shownAt)) / float32(waveFade)
		w.light += max(-step, min(step, light-w.light))
	}
	w.shownAt, w.has = now, true
	if flat {
		paintWaveFlat(p, r, w.shown, w.light)
		return
	}
	var at time.Duration
	if moving {
		at = w.clock.Tick(now)
		p.AnimationFrameRate(30)
	} else {
		at = w.clock.Now()
	}
	t := float32(at.Seconds())
	waveGround.Draw(p, r, shader.Options{Uniforms: map[string]any{"Ground": w.shown[:], "Time": t, "Light": w.light}})
	paintSpecks(w, p, r, float64(t), w.light, n == cross.Shimmer)
}

// paintSpecks draws the specks of light over the veil, each a soft dot added to what is under it, lit to light. Over
// Twilight (shimmer) they are its light: more of them, larger and brighter, violet, and a cross of light glints
// through each as it turns to the light.
func paintSpecks(w *waveState, p *ui.Painter, r ui.Rect, t float64, light float32, shimmer bool) {
	in := &w.specks
	in.Rects, in.Data, in.Stride = in.Rects[:0], in.Data[:0], 1
	px := r.H / 640 // a speck's size is in pixels of a window 640 high
	count, grow, lift, square := cross.Specks, float32(1), float32(1), float32(1)
	uniforms := speckWhite
	if shimmer {
		// the square is larger than the dot, to hold the glint's arms: the dot keeps to its middle (Dot)
		count, grow, lift, square = cross.ShimmerSpecks, 1.3, 2.2, 3
		uniforms = speckViolet
	}
	for i := range count {
		s := cross.SpeckAt(i, t)
		size := s.Size * grow * px * 2 * square // the dot fades out well inside its square
		x := r.X + (s.X+1)/2*r.W
		y := r.Y + (1-s.Y)/2*r.H
		in.Rects = append(in.Rects, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size})
		in.Data = append(in.Data, s.Light*lift*light)
	}
	waveSpeck.DrawInstances(p, *in, shader.Options{Uniforms: uniforms})
}

// speckWhite and speckViolet are the specks' looks: white dots filling their squares over the wave's colorings, and
// over Twilight violet ones in the middle of theirs, which glint.
var (
	speckWhite  = map[string]any{"Tint": []float32{1, 1, 1}, "Dot": float32(1), "Glint": float32(0)}
	speckViolet = map[string]any{"Tint": speckTint[:], "Dot": float32(1) / 3, "Glint": float32(1.4)}
)

// paintWaveFlat is the wave without shaders: its colors in a gradient from the top left corner through the center to
// the bottom right, as dim as the shader's, lit to light.
func paintWaveFlat(p *ui.Painter, r ui.Rect, g [15]float32, light float32) {
	k := 0.8 * light * 255
	col := func(i int) ui.Color {
		return ui.RGB(uint8(g[i*3]*k), uint8(g[i*3+1]*k), uint8(g[i*3+2]*k))
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: col(0), At: 0}, {Color: col(4), At: 0.5}, {Color: col(3), At: 1}}}, 0)
}

// waveGround draws the ground and the veil. The veil is a sheet whose rows (v, from -1 to 1 across it) lie along the
// window, each displaced up and down as it goes across (x): a pixel is lit by every row the sheet's folds put over
// it, and the more, the closer together the rows are there (where dy, how fast a row moves away from the next, is
// small). It is found row by row in steps, the waves of each step turned from the last's rather than computed again.
var waveGround = shader.MustCompile(`package main
var Ground [5]vec3
var Time float
var Light float

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	u := vec2(pos.x/sz.x, 1-pos.y/sz.y)
	k := mix(mix(Ground[2], Ground[3], u.x), mix(Ground[0], Ground[1], u.x), u.y)
	d := u - 0.5
	k = mix(k, Ground[4], exp(-dot(d, d)*7))
	// white words over it: the light colorings a little darker
	k *= 0.8
	// grain: without it, the blend shows in bands
	k += (fract(sin(dot(dst.xy, vec2(12.99, 78.23)))*43758.5) - 0.5) / 200
	k += vec3(veil(u.x*2-1, u.y*2-1, 1/(sz.y*pixelScale())))
	return vec4(k*Light, 1)
}

func veil(xs float, ys float, hp float) float {
	t := Time
	x := xs / 1.02
	mid := -0.08 + 0.17*sin(x*1.5+t*0.21) + 0.06*sin(x*3.7-t*0.17)
	wide := 0.1 + 0.05*sin(x*1.1-t*0.13)
	dv := 2.0 / 48.0
	a1 := -2.6 + x*2.1 + t*0.27
	a2 := -5.2 - x*2.9 + t*0.19
	a3 := x*2.3 + t*0.31 - 1
	s1 := vec2(cos(a1), sin(a1))
	s2 := vec2(cos(a2), sin(a2))
	s3 := vec2(cos(a3), sin(a3))
	r1 := vec2(cos(2.6*dv), sin(2.6*dv))
	r2 := vec2(cos(5.2*dv), sin(5.2*dv))
	r3 := vec2(cos(dv), sin(dv))
	v := -1.0
	py := mid + wide*v + 0.11*s1.y + 0.028*s2.y
	pa := 0.0
	sum := 0.0
	for i := 0; i < 48; i++ {
		s1 = vec2(s1.x*r1.x-s1.y*r1.y, s1.x*r1.y+s1.y*r1.x)
		s2 = vec2(s2.x*r2.x-s2.y*r2.y, s2.x*r2.y+s2.y*r2.x)
		s3 = vec2(s3.x*r3.x-s3.y*r3.y, s3.x*r3.y+s3.y*r3.x)
		v += dv
		y := mid + wide*v + 0.11*s1.y + 0.028*s2.y
		dy := wide + 0.286*s1.x + 0.1456*s2.x
		lit := 0.016 / (abs(dy) + 0.035) * (0.75 + 0.45*s3.y) * (1 - smoothstep(0.75, 1, abs(v)))
		lo := min(py, y)
		hi := max(py, y)
		cover := clamp(min(hi, ys+hp)-max(lo, ys-hp), 0, 2*hp) / (2 * hp)
		sum += cover * 0.5 * (pa + lit)
		py = y
		pa = lit
	}
	return sum
}
`)

// waveSpeck is a speck of light: a soft dot of its brightness in Tint, Dot of its square wide, added to what is under
// it (alpha 0); with Glint, as it is bright, a cross of white light through it, its arms thin and fading out to the
// square's edges.
var waveSpeck = shader.MustCompile(`package main
var Tint vec3
var Dot float
var Glint float

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos/rectSize() - 0.5
	d := length(q) * 2
	b := instanceData(0)
	l := b * (1 - smoothstep(0.1*Dot, Dot, d))
	arms := exp(-abs(q.y)*70) + exp(-abs(q.x)*70)
	g := Glint * max(b-0.45, 0) * arms * (1 - smoothstep(0, 1, d))
	k := Tint*l + vec3(g, g, g)
	return vec4(k, 0)
}
`)

// waveGround makes the wave el's ground: moving, and still with reduced motion; lit under the cross (home), dimmed
// under a screen.
func (a *app) waveGround(el ui.Element, home bool) {
	n, moving, light := a.settings.Wave, !fx.still, float32(waveDim)
	if home {
		light = 1
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) { a.paintWave(p, r, n, moving, light) })
}

// onWave reports whether the screens are drawn straight on the wave, dark, with no card: always, but for the
// wallpaper chosen in its place (Settings.WallpaperFrame), whose screens keep their cards and the theme chosen while it
// is still looked for: the PS3's ground was its wave (#698).
func (a *app) onWave() bool {
	return !a.settings.WallpaperFrame || !a.wallActive()
}

// wallChosen reports whether the desktop's wallpaper, chosen in the settings and read, is the ground in place of the
// wave.
func (a *app) wallChosen() bool {
	return a.settings.WallpaperFrame && a.wallActive() && a.wall.ok
}
