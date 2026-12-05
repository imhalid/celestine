// Package caret is the app's carets, apart from the editor and the window (#696): Slime, a caret of jelly
// (slime.go), and the presets after it - the line, Back-man and speedDemon - each told each frame where the caret
// is and what happened to the text since (Frame, Kick), and drawing itself there; the jelly that stretches any of
// them (look.go). The app finds the caret in its editor, picks the caret the settings name, and feeds it.
package caret

import (
	"math"
	"math/rand"
	"time"

	"github.com/egoist/mygo/ui"
)

// Kind is a caret: Slime, or one of the presets after it.
type Kind int

const (
	KindSlime   Kind = iota
	KindFirstFX      // the presets of Presets follow: each a caret that is always as it is, with nothing to set
)

// FX is a caret of the presets: told what happened each frame, it draws itself.
type FX interface {
	Draw(p *ui.Painter, f Frame, k Kick)
	Shift(dy float32) // the page scrolled: what it holds moves with it
	Reset()           // a page was opened: start clean
}

// Preset is a ready caret: its name, and how to make one.
type Preset struct {
	Name string
	Make func() FX
}

// Presets are the carets after Slime.
var Presets []Preset

func init() {
	Presets = []Preset{
		{"line", func() FX { return lineCaret{} }}, // the default (savedCaret)
		{"Back-man", func() FX { return newBackman() }},
		{"speedDemon", func() FX { return newSpeedDemon() }},
		{"PS3", func() FX { return newPS3() }}, // the PS3 look's, the default (#701)
	}
}

// Count is how many carets there are, Slime with the presets.
func Count() Kind { return Kind(int(KindFirstFX) + len(Presets)) }

// Name is what caret k is called.
func Name(k Kind) string {
	switch {
	case k == KindSlime:
		return "Slime"
	case k >= KindFirstFX && int(k)-int(KindFirstFX) < len(Presets):
		return Presets[int(k)-int(KindFirstFX)].Name
	}
	return ""
}

// Kick is what happened to the text since the caret was last drawn.
type Kick struct {
	Wrote  int     // letters written
	Edited bool    // the text changed in another way, too
	Erased int     // letters taken away
	Dir    int     // -1: Backspace, took what was behind the caret; 1: Delete, what was ahead
	Gone   string  // what was erased, as far as it is known
	Typed  string  // what was written: the letters, a space, a "\n" for Enter
	Size   float32 // the size of the letters on the caret's line, when it is known
	Style  Style   // the text under the caret: struck through, in a bracket
}

type spark struct {
	x, y, vx, vy float64
	life, max    float64 // seconds left, and in all
	size         float64
	col          ui.Color
}

type sparks struct{ list []spark }

// burst throws n sparks from (x, y).
func (s *sparks) burst(x, y float64, n int, col ui.Color, power float64) {
	for i := 0; i < n; i++ {
		ang := -math.Pi/2 + (rand.Float64()-0.5)*math.Pi*1.4
		sp := power * (0.4 + rand.Float64())
		life := 0.35 + rand.Float64()*0.45
		s.list = append(s.list, spark{x, y, math.Cos(ang) * sp, math.Sin(ang) * sp, life, life, 1.6 + rand.Float64()*1.8, col})
	}
	if len(s.list) > 160 {
		s.list = s.list[len(s.list)-160:]
	}
}

// step moves them, and drops the spent.
func (s *sparks) step(dt float64) {
	out := s.list[:0]
	for _, sp := range s.list {
		sp.life -= dt
		if sp.life <= 0 {
			continue
		}
		sp.vy += 520 * dt // they fall
		sp.x += sp.vx * dt
		sp.y += sp.vy * dt
		out = append(out, sp)
	}
	s.list = out
}

func (s *sparks) draw(p *ui.Painter) {
	for _, sp := range s.list {
		a := clamp01(sp.life / sp.max)
		p.Fill(ui.Rect{X: float32(sp.x - sp.size/2), Y: float32(sp.y - sp.size/2), W: float32(sp.size), H: float32(sp.size)}, withAlpha(sp.col, a), Rad(2))
	}
}

// KindLine is the plain line, the first of the presets.
func KindLine() Kind { return KindFirstFX }

// lineCaret is a plain line, as thin as a letter's stem, in the accent: no body, no effect.
type lineCaret struct{}

func (lineCaret) Draw(p *ui.Painter, f Frame, k Kick) {
	p.Fill(ui.Rect{X: f.R.X - 1, Y: f.R.Y, W: 2, H: f.R.H}, p.Theme().Accent, 1)
}

func (lineCaret) Shift(dy float32) {}

func (lineCaret) Reset() {}

type Style struct {
	Strike  bool
	Bracket rune // the innermost bracket it is inside: ( [ { or 0
}

const (
	caretGap = 0.2 // of its height, the gap in a struck caret
)

var BracketPairs = map[rune]rune{')': '(', ']': '[', '}': '{'}

// bracketRadius is the corner of a block in the bracket: round, or square.
func bracketRadius(box ui.Rect, bracket rune) float32 {
	switch bracket {
	case '(':
		return min(box.W, box.H) / 2
	case '[':
		return 0.6
	}
	return boxRadius(box.W, box.H)
}

// shapeBody is the path of a block in its bracket: the rounded box, or cut at the corners in { }.
func shapeBody(box ui.Rect, bracket rune) *ui.Path {
	if bracket == '{' {
		c := min(box.W, box.H) * 0.32
		x, y, w, h := box.X, box.Y, box.W, box.H
		p := &ui.Path{}
		return p.MoveTo(x+c, y).LineTo(x+w-c, y).LineTo(x+w, y+c).LineTo(x+w, y+h-c).LineTo(x+w-c, y+h).LineTo(x+c, y+h).LineTo(x, y+h-c).LineTo(x, y+c).Close()
	}
	return rrect(box.X, box.Y, box.W, box.H, bracketRadius(box, bracket))
}

// StyledDraw is draw, cut in two, with the middle left out,
// when it is struck through.
func StyledDraw(p *ui.Painter, f Frame, box ui.Rect, draw func()) {
	st := f.Style
	run := draw
	if st.Strike {
		inner := run
		run = func() {
			gap := box.H * caretGap
			half := (box.H - gap) / 2
			p.Clip(ui.Rect{X: box.X - 30, Y: box.Y - 30, W: box.W + 60, H: half + 30}, 0, inner)
			p.Clip(ui.Rect{X: box.X - 30, Y: box.Y + half + gap, W: box.W + 60, H: half + 30}, 0, inner)
		}
	}
	run()
}

// Frame is what a caret is told each frame.
type Frame struct {
	R      ui.Rect
	CW     float32
	Dark   bool
	Bg     ui.Color // the page's color, behind the caret
	Bounds ui.Rect
	Wrote  int
	Edited bool
	Jelly  *ui.Path            // the caret's body when the jelly stretches it; nil: the plain box
	Size   float32             // the size of the letters on the caret's line; 0: not known
	Style  Style               // the text under the caret
	Near   func(n int) []Glyph // the letters of its line within n of it; nil where there are none (a field, a demo)
	Words  Text                // the text round it: the word just written, its paragraph's words, where a word is; nil as near
	Rest   time.Duration       // how long it has stood still, nothing written (idleFrame)
	Still  bool                // reduce motion: what is written swells the caret a moment, and nothing flies from it
}

// Glyph is a letter on the caret's line, where it is in the window, for a caret that moves letters (the
// magnet): the letter and its box, and how far it is from the caret, in letters (- before it, + after).
type Glyph struct {
	Ch   string
	R    ui.Rect
	Off  int
	Size float32
}

// Text is what a caret may ask of the text round it, while it is painted: the word just written, how
// many words its paragraph has, and where a word is in the text and how many times. The page's text has it
// (caretWords), and the field the settings try a caret in (caretplay.go).
type Text interface {
	Last() string
	ParaWords() int
	Find(word string) (rects []ui.Rect, total int)
}

func f32(v float64) float32 { return float32(v) }

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// dtOf is the time since last, in seconds, at most 50 ms: a frame after a pause is not a leap.
func dtOf(now, last time.Time) float64 {
	if last.IsZero() {
		return 0.016
	}
	return math.Min(0.05, now.Sub(last).Seconds())
}

// Rad is a corner's radius of px as the app's corners are drawn: the app puts its own in its place (radius.go).
var Rad = func(px float32) float32 { return px }
