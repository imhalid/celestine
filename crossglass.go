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

// A coloring of the wave is shown as a tile of glass with the wave under it: the coloring's ground, its corners'
// colors and the light in its middle, as the wave's shader mixes them, the veil's folds across it as lines of light,
// and over them the glass, a sheen on its upper half and a thin edge of light, brightest along its top.

// waveTilePx is the size, in pixels, a coloring's tile is made at.
const waveTilePx = 144

// waveTileKey is a tile's ground, its colors to the 255th, and whether it sparkles.
type waveTileKey struct {
	ground  [15]uint8
	sparkle bool
}

var waveTiles = map[waveTileKey]*ui.Bitmap{}

// waveTileBitmap is the tile of ground g (cross.Ground), with Twilight's sparkles in it when sparkle, made the first
// time it is asked for. The ground of a coloring moves with the hour, slowly: the tiles are kept by its colors to the
// 255th, and let go of when there are many, the day having gone on.
func waveTileBitmap(g [15]float32, sparkle bool) *ui.Bitmap {
	k := waveTileKey{sparkle: sparkle}
	for i, v := range g {
		k.ground[i] = uint8(min(max(v, 0), 1)*255 + 0.5)
	}
	glassMu.Lock()
	defer glassMu.Unlock()
	if b, ok := waveTiles[k]; ok {
		return b
	}
	if len(waveTiles) >= 64 {
		clear(waveTiles)
	}
	b := ui.NewBitmap(waveTileImage(g, sparkle, waveTilePx))
	waveTiles[k] = b
	return b
}

// waveTileImage paints the tile of ground g, n pixels square, with Twilight's sparkles when sparkle.
func waveTileImage(g [15]float32, sparkle bool, n int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	ground := func(i int) [3]float32 { return [3]float32{g[i*3], g[i*3+1], g[i*3+2]} }
	mix := func(a, b [3]float32, k float32) [3]float32 {
		return [3]float32{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
	}
	radius := float32(n) * 0.22
	half := float32(n) / 2
	for y := 0; y < n; y++ {
		v := (float32(y) + 0.5) / float32(n) // 0 at the top
		for x := 0; x < n; x++ {
			u := (float32(x) + 0.5) / float32(n)
			// how far the pixel is out of the rounded square, in pixels: below 0 within it
			qx := max(abs32(float32(x)+0.5-half)-(half-radius), 0)
			qy := max(abs32(float32(y)+0.5-half)-(half-radius), 0)
			qi := min(max(abs32(float32(x)+0.5-half), abs32(float32(y)+0.5-half))-(half-radius), 0)
			d := float32(math.Hypot(float64(qx), float64(qy))) + qi - radius
			cover := min(max(0.5-d, 0), 1)
			if cover <= 0 {
				continue
			}
			// the ground: its top corners' colors along the top, its bottom's along the bottom, its middle's light
			k := mix(mix(ground(2), ground(3), u), mix(ground(0), ground(1), u), 1-v)
			du, dv := u-0.5, v-0.5
			k = mix(k, ground(4), float32(math.Exp(float64(-(du*du+dv*dv)*7))))
			// the veil's folds: two lines of light across it, each in a soft band of its own
			light := float32(0)
			for _, f := range [2][3]float32{{0.58, 0.11, 0.6}, {0.66, 0.08, 2.3}} {
				mid := f[0] + f[1]*float32(math.Sin(float64(u*5.2+f[2])))
				w := (v - mid) / 0.022
				b := (v - mid) / 0.11
				light += 0.55*float32(math.Exp(float64(-w*w))) + 0.12*float32(math.Exp(float64(-b*b)))
			}
			// the glass: a sheen over its upper half, and its edge lit, the most along its top
			sheen := 0.14 * max(1-v/0.5, 0)
			e := (d + 1.2) / 1.1
			edge := float32(math.Exp(float64(-e*e))) * (0.18 + 0.6*(1-v)*(1-v))
			white := min(light+sheen+edge, 1)
			var violet, glint float32
			if sparkle {
				violet, glint = tileSparkles(u, v, float32(n))
			}
			for c := 0; c < 3; c++ {
				ch := k[c]*0.92*(1-white) + white + violet*speckTint[c] + glint
				out.Pix[4*(y*n+x)+c] = uint8(min(ch, 1)*255*cover + 0.5)
			}
			out.Pix[4*(y*n+x)+3] = uint8(255*cover + 0.5)
		}
	}
	return out
}

// tileSparkles are Twilight's sparkles in its tile at u, v (0 to 1 across and down), n pixels wide: violet dots along
// the veil, and through the largest a cross of white light, as its specks glint on the wave. It returns the violet
// dots' light and the white glints'.
func tileSparkles(u, v, n float32) (violet, glint float32) {
	for _, s := range tileSparks {
		dx, dy := (u-s[0])*n, (v-s[1])*n
		r := s[2] * n
		violet += s[3] * float32(math.Exp(float64(-(dx*dx+dy*dy)/(r*r))))
		if s[2] >= 0.03 { // the large ones glint: two thin arms, fading out
			ax, ay := float64(dx), float64(dy)
			thin, reach := 0.9, float64(r*2.6)
			arms := math.Exp(-ay*ay/(thin*thin)-ax*ax/(reach*reach)) + math.Exp(-ax*ax/(thin*thin)-ay*ay/(reach*reach))
			glint += s[3] * 0.8 * float32(arms)
		}
	}
	return violet, glint
}

// tileSparks are the sparkles of Twilight's tile: where (across, down), how large and how bright.
var tileSparks = [...][4]float32{
	{0.24, 0.52, 0.034, 0.9}, {0.7, 0.6, 0.04, 1}, {0.46, 0.66, 0.018, 0.7}, {0.86, 0.48, 0.016, 0.6},
	{0.14, 0.7, 0.014, 0.5}, {0.56, 0.44, 0.012, 0.55}, {0.36, 0.78, 0.012, 0.45},
}

// speckTint is the color of Twilight's specks, red, green and blue from 0 to 1: speckViolet's Tint.
var speckTint = [3]float32{0.86, 0.6, 1}
