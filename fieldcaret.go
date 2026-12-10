package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	caretfx "github.com/imhalid/celestine/internal/caret"
)

// The caret of the app's text fields (#702): every field hides MyGo's own caret and the PS3's is drawn in its
// place, in a layer over the window as the page's is (caretView), so that the caret is one across the app. MyGo
// does not say where a field's caret is: it is found from the field's text, its caret and its size, and a line too
// long for its box is scrolled as MyGo scrolls it (layoutInput: just enough to keep the caret in view). One field
// has the keys at a time, and so one caret is kept.

// fieldCaret is the caret of the field that has the keys, as the frame found it.
type fieldCaret struct {
	seq    uint64  // the frame that found it (frameSeq): a field gone with the keys leaves no caret
	id     uint64  // the field's element
	r      ui.Rect // the caret, in the window
	cw     float32 // the width of the letter after it
	box    ui.Rect // the field's box, what the caret is clipped to
	sel    bool    // some of the text is selected
	dark   bool    // drawn as on a dark page: white, blooming (the cross's fields)
	n      int     // the field's letters, the frame before: more is a letter written, fewer erased
	wrote  int     // letters written since it was last drawn
	erased int     // and erased
	scroll float32 // how far its line is scrolled, kept as MyGo keeps it
	fx     caretfx.FX
	layKey fieldLayKey
	lay    *ui.TextLayout
}

type fieldLayKey struct {
	text, family, appFont string
	size, cw              float32
	weight                int
	area                  bool
}

// caretLook is how a field lays its text out, what its caret is found by: the size, weight and family of its
// letters, the padding on its sides, and whether it hides them (a password) or wraps them (a text area).
type caretLook struct {
	size       float32
	weight     int    // 0: regular
	family     string // "": the app's
	padL, padR float32
	padT       float32 // a text area's, its lines from the top: a line's input is in the middle of its box
	password   bool
	area       bool
	cross      bool // on the cross's wave, white whatever the theme
}

// caretApp is the app whose frame is being built (viewFrame): the cross's controls, made without the app, give their
// fields its caret through it.
var caretApp *app

// ps3Field is (*app).ps3Field for the app whose frame is being built.
func ps3Field(el ui.Element, text string, o caretLook) {
	if a := caretApp; a != nil {
		a.ps3Field(el, text, o)
	}
}

// ps3Field gives field el, whose text is text, the PS3's caret in place of its own: called as the field is made,
// each frame. With the caret's effects off (light mode) the field keeps MyGo's caret.
func (a *app) ps3Field(el ui.Element, text string, o caretLook) {
	if a.settings.NoCaretFX {
		return
	}
	el.CaretWidth(0)
	fc := &a.fc
	if !el.Focused() {
		if fc.id == el.ID() {
			fc.id, fc.seq = 0, 0
		}
		return
	}
	b := el.LayoutBounds()
	if b.W <= 0 {
		return
	}
	n := utf8.RuneCountInString(text)
	if fc.id != el.ID() { // another field took the keys: its caret starts there, unscrolled, as MyGo's does
		fc.id, fc.n, fc.scroll, fc.wrote, fc.erased = el.ID(), n, 0, 0, 0
		if fc.fx != nil {
			fc.fx.Reset()
		}
	}
	if n > fc.n {
		fc.wrote += n - fc.n
	} else if n < fc.n {
		fc.erased += fc.n - n
	}
	fc.n = n
	shown := text
	if o.password {
		shown = strings.Repeat("•", n)
	}
	anchor, caret := el.TextAnchorCaret()
	cw := b.W - o.padL - o.padR
	r, next, tw := a.fieldCaretAt(shown, caret, o, cw)
	if o.area {
		fc.scroll = 0
		r.Y += b.Y + o.padT
	} else {
		r.Y += b.Y + max(0, (b.H-r.H)/2)
		switch x := r.X; {
		case tw <= cw-1:
			fc.scroll = 0
		case x-fc.scroll < 0:
			fc.scroll = x
		case x-fc.scroll > cw-1:
			fc.scroll = x - cw + 1
		}
		fc.scroll = max(0, min(fc.scroll, max(tw-cw+1, 0)))
	}
	r.X += b.X + o.padL - fc.scroll + 0.5 // MyGo's caret is the pixel after the place: ours is a bar over it
	fc.seq, fc.r, fc.cw, fc.box, fc.sel, fc.dark = a.frameSeq, r, next, b, anchor != caret, o.cross
}

// fieldCaretAt is where the caret at rune caret is in text laid out as o says, in a box cw wide (wrapped there for a
// text area): its place from the text's start, as high as its line's letters, the width of the letter after it,
// and the width of the text.
func (a *app) fieldCaretAt(text string, caret int, o caretLook, cw float32) (ui.Rect, float32, float32) {
	shape := ui.TextShape{}
	if o.area {
		shape.Width = cw
	}
	weight := o.weight
	if weight == 0 {
		weight = 400
	}
	// in the window's typeface, as the field draws its letters: the editor's (a.font) may be another, whose height
	// would put the caret above or below them (#727). Memoize by layout key so idle focused frames avoid re-shaping.
	appFont := a.appFont()
	lk := fieldLayKey{text: text, family: o.family, appFont: appFont, size: o.size, cw: shape.Width, weight: weight, area: o.area}
	l := a.fc.lay
	if l == nil || a.fc.layKey != lk {
		l = ui.ShapeRichTextWith([]ui.Span{{Text: text, Font: o.family, Size: o.size, Weight: weight}}, ui.Font{Family: appFont, Size: o.size}, shape)
		a.fc.layKey, a.fc.lay = lk, l
	}
	u := units(text, caret)
	c := l.CaretAt(ui.TextCaretPosition{Index: u, Affinity: ui.TextDownstream})
	full := c
	mid := c.Y + c.H/2
	for _, ln := range l.Lines() {
		if mid >= ln.Rect.Y && mid <= ln.Rect.Y+ln.Rect.H && ln.Ascent > 0 {
			c.Y, c.H = ln.Baseline-ln.Ascent, ln.Ascent+ln.Descent
			break
		}
	}
	next := c.H * 0.5
	if nx := l.NextBoundary(u); nx > u {
		if nc := l.CaretAt(ui.TextCaretPosition{Index: nx}); nc.X > full.X && nc.Y == full.Y {
			next = nc.X - full.X
		}
	}
	if !o.area { // a line: placed in the middle of its box by the caller
		c.Y = 0
	}
	tw, _ := l.Size()
	return c, next, tw
}

// fieldCaretView draws the caret of the field that has the keys, over the window, clipped to the field's box a
// little widened for its bloom: a plain bar over a selection, as the page's.
func (a *app) fieldCaretView(c *ui.Context) {
	ww, wh := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c.Key("field-caret-layer")).Absolute().Left(0).Top(0).Size(ww, wh).PassThrough().Draw(func(p *ui.Painter, _ ui.Rect) {
			fc := &a.fc
			if fc.seq != a.frameSeq || fc.seq == 0 {
				return
			}
			wrote, erased := fc.wrote, fc.erased
			fc.wrote, fc.erased = 0, 0
			dark := fc.dark || p.Theme().Dark
			room := ui.Rect{X: fc.box.X - 8, Y: fc.box.Y - 4, W: fc.box.W + 16, H: fc.box.H + 8}
			p.Clip(room, 0, func() {
				if fc.sel {
					col := p.Theme().Accent
					if dark {
						col = ui.RGB(255, 255, 255)
					}
					p.Fill(ui.Rect{X: fc.r.X - 1, Y: fc.r.Y, W: 2, H: fc.r.H}, col, rad(1))
					return
				}
				if fc.fx == nil {
					fc.fx = caretfx.Presets[caretfx.KindPS3()-caretfx.KindFirstFX].Make()
				}
				f := caretfx.Frame{R: fc.r, CW: fc.cw, Dark: dark, Bounds: fc.box, Wrote: wrote, Edited: wrote > 0 || erased > 0, Still: fx.still}
				fc.fx.Draw(p, f, caretfx.Kick{Wrote: wrote, Erased: erased, Edited: wrote > 0 || erased > 0})
			})
		})
	})
}
