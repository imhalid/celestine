package caret

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ps3Caret is the caret of the PS3's text fields (#701): a thin white bar with a soft bloom, as the XMB's words
// are lit. It glides to where it goes, as the XMB's bar of light slides between rows, a faint streak behind it on
// the way; a letter written swells its bloom a moment; and standing still it does not blink on and off but breathes,
// slowly dimming and brightening, until after a while it holds, dim, so that an idle page costs nothing. On a light
// page it is the theme's accent, where white would not show.
type ps3Caret struct {
	x, y, h float64 // where it is drawn, gliding toward the caret
	tail    float64 // where its streak ends: x, followed more slowly, on its line
	placed  bool
	swell   float64   // the bloom of letters just written, 0 to 1
	moved   time.Time // when it last moved or wrote: the breath starts after it
	last    time.Time
}

func newPS3() *ps3Caret { return &ps3Caret{} }

func (c *ps3Caret) Reset() { c.placed, c.swell = false, 0 }

func (c *ps3Caret) Shift(dy float32) { c.y += float64(dy) }

const (
	ps3Glide   = 0.055 // seconds: how quickly it closes on the caret (the time of 63% of the way)
	ps3Tail    = 0.11  // seconds: how slowly its streak's end follows it
	ps3Type    = 0.025 // seconds: its glide as letters are written
	ps3Jump    = 3     // lines: farther than this it does not glide but is there at once (a page's end, a click)
	ps3Swell   = 0.32  // seconds: how long a letter's swell takes to fade
	ps3Still   = 0.5   // seconds still before it breathes
	ps3Breath  = 1.4   // seconds: a breath, dim and back
	ps3Breaths = 20    // breaths, and then it holds
	ps3Width   = 2     // its width, as a letter's stem
)

func (c *ps3Caret) Draw(p *ui.Painter, f Frame, k Kick) {
	now := p.Now()
	dt := dtOf(now, c.last)
	c.last = now
	tx, ty, th := float64(f.R.X), float64(f.R.Y), float64(f.R.H)
	far := math.Abs(ty-c.y) > ps3Jump*math.Max(th, 1) || math.Abs(tx-c.x) > 900
	if !c.placed || far {
		c.x, c.y, c.h, c.tail, c.placed = tx, ty, th, tx, true
		c.moved = now
	}
	line := c.y
	if d := math.Hypot(tx-c.x, ty-c.y); d > 0.25 || math.Abs(th-c.h) > 0.25 {
		glide := ps3Glide
		if k.Wrote > 0 || k.Erased > 0 { // a letter written: it keeps up, not left over the letter
			glide = ps3Type
		}
		k := 1 - math.Exp(-dt/glide)
		c.x += (tx - c.x) * k
		c.y += (ty - c.y) * k
		c.h += (th - c.h) * k
		c.moved = now
	} else {
		c.x, c.y, c.h = tx, ty, th
	}
	if math.Abs(ty-line) > 0.5*math.Max(th, 1) { // to another line: no streak across the lines between
		c.tail = c.x
	}
	c.tail += (c.x - c.tail) * (1 - math.Exp(-dt/ps3Tail))
	if math.Abs(c.x-c.tail) < 0.5 {
		c.tail = c.x
	}
	if k.Wrote > 0 || k.Erased > 0 {
		c.swell = math.Min(1, c.swell+0.55)
		c.moved = now
	}
	c.swell *= math.Exp(-dt / ps3Swell)
	if c.swell < 0.01 {
		c.swell = 0
	}
	// the breath: full while it moves, then slowly down and up, then held at its dimmest but one
	alpha, breathing := 1.0, false
	if still := now.Sub(c.moved).Seconds() - ps3Still; still > 0 {
		if still < ps3Breath*ps3Breaths {
			alpha = 0.62 + 0.38*(0.5+0.5*math.Cos(2*math.Pi*still/ps3Breath))
			breathing = true
		} else {
			alpha = 0.7
		}
	}
	col := ui.RGB(255, 255, 255)
	if !f.Dark {
		col = p.Theme().Accent
	}
	bar := ui.Rect{X: f32(c.x) - ps3Width/2, Y: f32(c.y), W: ps3Width, H: f32(c.h)}
	box := ui.Rect{X: bar.X, Y: bar.Y, W: max(f.CW, 6), H: bar.H}
	StyledDraw(p, f, box, func() {
		// the streak of its glide: from the bar back to its tail, fading toward it
		if w := math.Abs(c.x - c.tail); w > 1.5 {
			r := ui.Rect{X: f32(math.Min(c.x, c.tail)), Y: bar.Y + bar.H*0.18, W: f32(w), H: bar.H * 0.64}
			a := float32(0.42 * alpha)
			from, to := withAlpha(col, 0), withAlpha(col, float64(a))
			if c.tail > c.x {
				from, to = to, from
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: from, At: 0}, {Color: to, At: 1}}}, Rad(2))
		}
		// the bloom: wider and fainter passes, swelling with the letters written
		glow := (0.5 + 0.9*c.swell) * alpha
		if f.Dark {
			for _, s := range []float32{7, 4.5, 2.5} {
				r := ui.Rect{X: bar.X - s, Y: bar.Y - s*0.35, W: bar.W + 2*s, H: bar.H + s*0.7}
				p.Fill(r, withAlpha(col, glow*0.11*float64(1-s/9)), Rad(s+1))
			}
		}
		p.Fill(bar, withAlpha(col, alpha), Rad(1))
	})
	switch {
	case c.swell > 0 || c.x != tx || c.y != ty || c.h != th || c.tail != c.x:
		p.AnimationFrame()
	case breathing: // an idle caret at a third of the frames: its breath is slow
		p.After(33 * time.Millisecond)
	}
}

// KindPS3 is the PS3's caret, the one when none is chosen (#701).
func KindPS3() Kind {
	for i, p := range Presets {
		if p.Name == "PS3" {
			return KindFirstFX + Kind(i)
		}
	}
	return KindLine()
}
