package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The small math of the app's animations and colors: the eases, a mix of two colors, a color with an alpha, a
// seeded random. The carets (internal/caret) keep their own copies, so neither side reaches into the other (#696).

// withAlpha is c with its alpha taken by a.
func withAlpha(c ui.Color, a float64) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(a*float64(c.A)/255))
}

// mix is the color t of the way from a to b, opaque.
func mix(a, b ui.Color, t float64) ui.Color {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return ui.RGBA(l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 1)
}

// smoothstep eases x, from 0 to 1, in and out.
func smoothstep(x float64) float64 { x = clamp01(x); return x * x * (3 - 2*x) }

// easeOut eases t, from 0 to 1, out: fast, then slow.
func easeOut(t float64) float64 { t = 1 - clamp01(t); return 1 - t*t*t }

// smooth is smoothstep of x between a and b.
func smooth(a, b, x float64) float64 {
	t := math.Min(math.Max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}

// splitmix is a small random of its own seed, the same each time for the same seed.
type splitmix uint64

func (s *splitmix) next() uint64 {
	*s += 0x9e3779b97f4a7c15
	z := uint64(*s)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (s *splitmix) f() float64 { return float64(s.next()>>11) / (1 << 53) }

func (s *splitmix) in(lo, hi float64) float64 { return lo + (hi-lo)*s.f() }

// clampf is v kept between lo and hi.
func clampf(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// f32 is v as a float32.
func f32(v float64) float32 { return float32(v) }

// clamp01 is v kept between 0 and 1.
func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// dtOf is the time since last, in seconds, at most 50 ms: a frame after a pause is not a leap.
func dtOf(now, last time.Time) float64 {
	if last.IsZero() {
		return 0.016
	}
	return math.Min(0.05, now.Sub(last).Seconds())
}
