package main

import (
	"bytes"
	"image"
	_ "image/gif"  // pictures of the vault are read for their color
	_ "image/jpeg" // pictures of the vault are read for their color
	_ "image/png"  // pictures of the vault are read for their color
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp" // pictures of the vault are read for their color
)

// A picture in the vault takes its own color, not its kind's: the strand's blades and its glyph on the cross are of
// the color most of it is, so that one picture is told from another as a key is from a script. The color is found
// once for each picture as it is, by a goroutine that reads and decodes it, a few at a time, and kept.

// pictureHue is a picture's color as it was found, for its file as it was then (mod); ok is false for one that has
// none of its own (gray, or not read), which keeps its kind's.
type pictureHue struct {
	mod time.Time
	col ui.Color
	ok  bool
}

// hueSlots is how many pictures are read for their colors at once.
var hueSlots = make(chan struct{}, 2)

// pictureTint is the color of the picture v, and whether it has been found: the first time it is asked for, a
// goroutine reads it, and the frame after it has it.
func (a *app) pictureTint(v VaultEntry) (ui.Color, bool) {
	if h, ok := a.vault.hues[v.ID]; ok && h.mod.Equal(v.Mod) {
		return h.col, h.ok
	}
	if a.vault.hueAsked == nil {
		a.vault.hueAsked = map[string]time.Time{}
	}
	if at, ok := a.vault.hueAsked[v.ID]; ok && at.Equal(v.Mod) {
		return ui.Color{}, false
	}
	a.vault.hueAsked[v.ID] = v.Mod
	go func() {
		defer a.guard()
		hueSlots <- struct{}{}
		defer func() { <-hueSlots }()
		var h pictureHue
		if data, err := a.lib.ReadVaultData(v.ID); err == nil {
			h.col, h.ok = pictureColor(data)
		}
		h.mod = v.Mod
		a.do(func() error {
			if a.vault.hues == nil {
				a.vault.hues = map[string]pictureHue{}
			}
			a.vault.hues[v.ID] = h
			return nil
		})
	}()
	return ui.Color{}, false
}

// pictureColor is the color most of the picture data is, made bright and full enough to show on the wave; ok is
// false for a picture that cannot be read, is too large, or is gray.
func pictureColor(data []byte) (ui.Color, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return ui.Color{}, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ui.Color{}, false
	}
	// a grid of the picture's points, each counted as much as it is colored and bright
	b := img.Bounds()
	const grid = 48
	var r, g, bl, weight, full float64
	for j := range grid {
		for i := range grid {
			x := b.Min.X + (2*i+1)*b.Dx()/(2*grid)
			y := b.Min.Y + (2*j+1)*b.Dy()/(2*grid)
			pr, pg, pb, pa := img.At(x, y).RGBA()
			if pa == 0 {
				continue
			}
			fr, fg, fb := float64(pr)/65535, float64(pg)/65535, float64(pb)/65535
			_, s, v := hsv(fr, fg, fb)
			w := s*v + 0.02
			r, g, bl, weight, full = r+fr*w, g+fg*w, bl+fb*w, weight+w, full+s*v
		}
	}
	if weight == 0 || full/(grid*grid) < 0.04 {
		return ui.Color{}, false
	}
	h, s, _ := hsv(r/weight, g/weight, bl/weight)
	s = max(0.45, min(0.9, s*1.35))
	cr, cg, cb := fromHSV(h, s, 0.94)
	return ui.RGB(uint8(math.Round(cr*255)), uint8(math.Round(cg*255)), uint8(math.Round(cb*255))), true
}

// hsv is the hue (0 to 6), saturation and value of the color r, g, b, each from 0 to 1.
func hsv(r, g, b float64) (h, s, v float64) {
	v = max(r, g, b)
	d := v - min(r, g, b)
	if v > 0 {
		s = d / v
	}
	switch {
	case d == 0:
	case v == r:
		h = math.Mod((g-b)/d+6, 6)
	case v == g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h, s, v
}

// fromHSV is the color of hue h (0 to 6), saturation s and value v.
func fromHSV(h, s, v float64) (r, g, b float64) {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	switch int(h) % 6 {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	return r + m, g + m, b + m
}
