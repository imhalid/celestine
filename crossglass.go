package main

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The cross's pictures are glass, as the PS3's were and iOS's are again (#698): not a flat white glyph but a pane
// of it cut to the glyph's shape, the wave showing through it, dimmer at its top and lighter toward its bottom, where
// the light gathers in it; a thin edge of light along its upper edges, and a fainter one along its lower. A picture is
// made once, from its glyph's shape, at glassPx pixels, and drawn smaller from it at any size.

// glassPx is the size, in pixels, a glass picture is made at: larger than the cross ever shows one, on a screen of
// three pixels to the DIP.
const glassPx = 192

// glassKey is a glass picture's glyph and tint, which make it.
type glassKey struct {
	svg  *ui.SVG
	tint [4]uint8
}

var (
	glassMu    sync.Mutex
	glassCache = map[glassKey]*ui.Bitmap{}
)

// glassIcon is glyph in glass, size DIPs square, tinted with tint (white, crossInk, for none).
func glassIcon(c *ui.Context, glyph *ui.SVG, tint ui.Color, size float32) ui.Element {
	return ui.Image(c, glassBitmap(glyph, tint)).Width(size).Height(size).Shrink(0)
}

// glassBitmap is glyph's glass picture in tint, made the first time it is asked for.
func glassBitmap(glyph *ui.SVG, tint ui.Color) *ui.Bitmap {
	k := glassKey{glyph, [4]uint8{tint.R, tint.G, tint.B, tint.A}}
	glassMu.Lock()
	defer glassMu.Unlock()
	if b, ok := glassCache[k]; ok {
		return b
	}
	b := ui.NewBitmap(glassImage(glyph, tint, glassPx))
	glassCache[k] = b
	return b
}

// glassImage paints glyph in glass, n pixels square. Everything comes from the glyph's shape, its alpha: how far a
// pixel is inside it gives the slope of its edge, whose direction says whether the light falls on it.
func glassImage(glyph *ui.SVG, tint ui.Color, n int) *image.RGBA {
	shape := glyph.Image(n, n, color.White)
	cover := make([]float32, n*n)
	for i := range cover {
		cover[i] = float32(shape.Pix[4*i+3]) / 255
	}
	// the glyph's height, top to bottom, over which its body goes from dim to light
	top, bottom := n, 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if cover[y*n+x] > 0.05 {
				top, bottom = min(top, y), max(bottom, y)
				break
			}
		}
	}
	if bottom <= top {
		return shape
	}
	// the glyph's edge softened, its coverage blurred over r pixels: across the edge it climbs from 0 outside to 1
	// within, its gradient pointing in, steepest at the edge itself
	rimR, wideR := n/64, n/18
	rim := blurred(cover, n, rimR)   // the edge of light: about a pixel where the picture is 44 DIPs
	wide := blurred(cover, n, wideR) // the glass's thickness at its edges, where the light gathers
	// the light comes from above, a little from the left
	lx, ly := float32(-0.35), float32(-1)
	ll := float32(math.Hypot(float64(lx), float64(ly)))
	lx, ly = lx/ll, ly/ll

	// the glass's color: its tint, lightened (white stays white)
	body := ui.Color{R: glassMix(tint.R, 255, 0.3), G: glassMix(tint.G, 255, 0.3), B: glassMix(tint.B, 255, 0.3)}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	span := float32(bottom - top)
	for y := 0; y < n; y++ {
		t := min(max(float32(y-top)/span, 0), 1) // 0 at the glyph's top, 1 at its bottom
		for x := 0; x < n; x++ {
			i := y*n + x
			a := cover[i]
			if a <= 0 {
				continue
			}
			// the edge's way out, and how steep it is: outward against the light, its edge lit
			gx, gy := glassGrad(rim, n, x, y)
			lit, under := float32(0), float32(0)
			if g := float32(math.Hypot(float64(gx), float64(gy))); g > 1e-4 {
				ox, oy := -gx/g, -gy/g // outward
				steep := min(g*float32(rimR)*2.5, 1)
				facing := ox*lx + oy*ly // 1 facing the light
				lit = steep * max(facing, 0)
				under = steep * max(-facing, 0)
			}
			wx, wy := glassGrad(wide, n, x, y)
			gather := float32(0) // the light gathered at the glass's lower edges
			if g := float32(math.Hypot(float64(wx), float64(wy))); g > 1e-4 {
				gather = min(g*float32(wideR)*2.5, 1) * max(-wy/g, 0) // the slope's way in is up at a lower edge
			}
			// the body: dim at the top, lighter at the bottom, and the light gathered at its lower edges
			bodyA := 0.5 + 0.3*t + 0.14*gather
			// over it, the edges of light: bright along the upper, faint along the lower
			edgeA := min(0.95*lit*lit+0.25*under*under, 1)
			outA := edgeA + bodyA*(1-edgeA)
			r := (255*edgeA + float32(body.R)*bodyA*(1-edgeA)) / outA
			g := (255*edgeA + float32(body.G)*bodyA*(1-edgeA)) / outA
			b := (255*edgeA + float32(body.B)*bodyA*(1-edgeA)) / outA
			al := outA * a
			// image.RGBA is premultiplied
			out.Pix[4*i] = uint8(r*al + 0.5)
			out.Pix[4*i+1] = uint8(g*al + 0.5)
			out.Pix[4*i+2] = uint8(b*al + 0.5)
			out.Pix[4*i+3] = uint8(255*al + 0.5)
		}
	}
	return out
}

// blurred is cover, n pixels square, blurred r pixels around: three passes of a box each way, which is near a
// Gaussian's blur.
func blurred(cover []float32, n, r int) []float32 {
	h := append([]float32(nil), cover...)
	tmp := make([]float32, n*n)
	for range 3 {
		boxPass(h, tmp, n, r, 1, n) // along the rows
		boxPass(tmp, h, n, r, n, 1) // down the columns
	}
	return h
}

// boxPass averages src into dst over 2r+1 pixels along lines step apart, lines apart from each other: the rows
// with step 1 and lines n, the columns with step n and lines 1. Past the ends it is 0, as outside the glyph.
func boxPass(src, dst []float32, n, r, step, lines int) {
	w := float32(2*r + 1)
	for l := 0; l < n; l++ {
		base := l * lines
		var sum float32
		for k := 0; k <= r && k < n; k++ {
			sum += src[base+k*step]
		}
		for k := 0; k < n; k++ {
			dst[base+k*step] = sum / w
			if in := k + r + 1; in < n {
				sum += src[base+in*step]
			}
			if out := k - r; out >= 0 {
				sum -= src[base+out*step]
			}
		}
	}
}

// glassGrad is h's gradient at x, y, by its neighbors.
func glassGrad(h []float32, n, x, y int) (float32, float32) {
	at := func(x, y int) float32 {
		x, y = min(max(x, 0), n-1), min(max(y, 0), n-1)
		return h[y*n+x]
	}
	return (at(x+1, y) - at(x-1, y)) / 2, (at(x, y+1) - at(x, y-1)) / 2
}

// glassEase is t eased in and out, 0 to 1.
func glassEase(t float32) float32 { return t * t * (3 - 2*t) }

// glassMix is a toward b by k.
func glassMix(a, b uint8, k float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*k + 0.5)
}

// iconSettingMark is the disk of glass at the corner of a setting's picture, a wrench cut out of it, as the PS3 marked
// each of its settings.
var iconSettingMark = solidIcon(cutOut(`<circle cx="12" cy="12" r="11"/>`, `<path d="M6.4 17.6 12.4 11.6" stroke-width="3.6"/><circle cx="15" cy="9" r="4.9" fill="#000" stroke="none"/><path d="M15 9 19.4 4.6" stroke="#fff" stroke-width="3.4" stroke-linecap="butt"/>`))
