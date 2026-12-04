package main

import (
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/cross"
)

// The app's toasts, as the PS3's notices were (#698): a box of dark glass at the window's top right, under the day
// and the time, its mark and its words white, a thin line of light along its top. It comes in from the right with a
// soft sound, and a sheen passes over it once it is there; it goes back the way it came, fading. A toast's mark has
// the color of what it says: done, a warning, an error, or only news. Toasts that come while one is up stand under it.

const (
	toastIn    = 0.34 // seconds a toast takes to come in
	toastSheen = 0.8  // and the sheen to pass over it after
	toastOut   = 0.3  // and to go
	toastStay  = 4.0  // seconds a toast stays, the pointer not on it
	toastStayA = 6.5  // one with a button, which takes longer to reach
	toastMax   = 3    // at most this many at once: the oldest goes first
)

// toastShaders is false in the tests, whose CPU renderer is too slow to paint every frame of every toast of every
// test (helpers_test.go); without it, or with reduced motion, a toast comes and goes at once.
var toastShaders = true

// toastKind is what a toast says, which gives it its color and its mark.
type toastKind int

const (
	toastInfo toastKind = iota // news: the accent
	toastOK                    // done
	toastWarn                  // something is missing or off, nothing lost
	toastErr                   // it did not work
)

// say puts up text, a message already in the window's language, as a notice of kind: the kind is told, never read
// from the words.
func (a *app) say(kind toastKind, text string) {
	a.notice, a.noticeTone = text, &kind
}

// sayDone puts up text as done, or as an error when ok is false: for what reports both in one message.
func (a *app) sayDone(text string, ok bool) {
	a.say(map[bool]toastKind{true: toastOK, false: toastErr}[ok], text)
}

// A toastItem is a toast up.
type toastItem struct {
	id      int
	kind    toastKind
	text    string
	action  string // the button's label, or none
	fn      func()
	stay    float64   // seconds it stays
	closing bool      // it is to go now
	at      time.Time // when it came, on the window's clock: zero until it is first drawn
	until   time.Time // when it starts to go
	goneAt  time.Time // when it started to go; zero while it stays
}

// toastState is the toasts up, oldest first.
type toastState struct {
	items []*toastItem
	next  int
}

// toast puts up a toast that says text: news.
func (a *app) toast(text string) { a.toastOf(toastInfo, text, "", nil) }

// fail says that something did not work, in an error toast. The open page's own save keeps its error in saveErr,
// shown in the status bar; nothing else does, so another failure neither shows as "could not save" nor holds the
// page's autosave back (#216).
func (a *app) fail(err error) {
	if errors.Is(err, ErrLocked) { // a past day of the journal (#622): said as what it is, not as a fault
		a.sayLocked()
		return
	}
	a.toastOf(toastErr, err.Error(), "", nil)
}

// toastAction puts up a toast that says text, with a button labelled action that runs fn and closes it.
func (a *app) toastAction(text, action string, fn func()) { a.toastOf(toastInfo, text, action, fn) }

// toastOf puts up a toast of a kind; action and fn are its button, or none.
func (a *app) toastOf(kind toastKind, text, action string, fn func()) {
	stay := toastStay
	if fn != nil {
		stay = toastStayA
	}
	// Deduplicate identical active toasts without a custom action callback so repeated warnings refresh instead of flooding.
	if fn == nil {
		for _, cur := range a.toasts.items {
			if !cur.closing && cur.goneAt.IsZero() && cur.kind == kind && cur.text == text && cur.action == action && cur.fn == nil {
				if !cur.at.IsZero() {
					cur.until = cur.at.Add(time.Duration(stay * float64(time.Second)))
				}
				return
			}
		}
	}
	a.toasts.next++
	a.toasts.items = append(a.toasts.items, &toastItem{id: a.toasts.next, kind: kind, text: text, action: action, fn: fn, stay: stay})
	for n, i := len(a.toasts.items), 0; n-i > toastMax; i++ { // too many: the oldest go
		a.toasts.items[i].closing = true
	}
}

// toastTone is the color of a kind of toast, and its mark.
func toastTone(cl ryugo.Colors, k toastKind) (ui.Color, *ui.SVG) {
	switch k {
	case toastOK:
		return cl.Down, iconToastOK
	case toastWarn:
		return cl.Warn, iconToastWarn
	case toastErr:
		return cl.Up, iconToastErr
	}
	return cl.Accent, iconToastInfo
}

var (
	iconToastOK   = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="m7.8 12.3 2.9 2.9 5.5-5.8" stroke-width="2.4"/>`))
	iconToastWarn = solidIcon(cutOut(`<path d="M10.3 4.2a2 2 0 0 1 3.4 0l7.6 13.2a2 2 0 0 1-1.7 3H4.4a2 2 0 0 1-1.7-3Z"/>`, `<path d="M12 9.3v4.4" stroke-width="2.3"/><circle cx="12" cy="16.9" r="1.4" fill="#000" stroke="none"/>`))
	iconToastErr  = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="m8.8 8.8 6.4 6.4M15.2 8.8l-6.4 6.4" stroke-width="2.4"/>`))
	iconToastInfo = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M12 11v5.6" stroke-width="2.3"/><circle cx="12" cy="7.6" r="1.5" fill="#000" stroke="none"/>`))
)

// toastMoves reports whether the toasts move as they come and go.
func toastMoves() bool { return toastShaders && !fx.still }

// toastView draws the toasts and lets go of those gone.
func (a *app) toastView(c *ui.Context) {
	if len(a.toasts.items) == 0 {
		return
	}
	now := c.Now()
	out := toastOut
	if !toastMoves() {
		out = 0
	}
	live := a.toasts.items[:0]
	for _, t := range a.toasts.items {
		if t.goneAt.IsZero() || now.Sub(t.goneAt).Seconds() < out {
			live = append(live, t)
		}
	}
	a.toasts.items = live
	if len(live) == 0 {
		return
	}
	cl := ryugo.From(c).Colors
	w, _ := c.Size()
	// Where each toast is in its coming and going is worked out here, as the frame starts: what Overlay is given is
	// built after the view, too late to ask for the frames.
	type step struct{ in, sheen, out float64 }
	steps := make([]step, len(live))
	moving, going := false, false
	next := time.Duration(-1) // when the first toast's time runs out
	for i, t := range live {
		if t.at.IsZero() {
			t.at, t.until = now, now.Add(time.Duration(t.stay*float64(time.Second)))
			a.sound(cross.CueMenu)
		}
		if t.goneAt.IsZero() && (t.closing || !now.Before(t.until)) {
			t.goneAt = now
		}
		age := now.Sub(t.at).Seconds()
		st := step{in: 1, sheen: 1}
		if toastMoves() {
			st = step{in: toastEase(age / toastIn), sheen: min(1, max(0, (age-toastIn)/toastSheen))}
		}
		if !t.goneAt.IsZero() {
			st.out = 1
			if out > 0 {
				st.out = toastEase(now.Sub(t.goneAt).Seconds() / out)
			}
			going = true
		} else if d := t.until.Sub(now); next < 0 || d < next {
			next = d
		}
		if st.in < 1 || st.sheen < 1 {
			moving = true
		}
		steps[i] = st
	}
	switch {
	case (moving || going) && toastMoves():
		c.AnimationFrame()
	case going: // not moving: a toast going is gone at the next frame
		c.After(16 * time.Millisecond)
	case next >= 0:
		c.After(next)
	}
	ui.Overlay(c, func() {
		stack := ui.Column(c.Key("toasts")).Absolute().Right(16).Top(54).Gap(8).AlignItems(ui.End).MaxWidth(min(380, w-32))
		stack.Children(func() {
			for i, t := range live {
				a.toastOne(c, t, steps[i].in, steps[i].sheen, steps[i].out, cl)
			}
		})
	})
}

// toastOne is one toast: the box of glass, its mark in the color of what it says, its words and its button; in (0..1)
// brings it from the right, sheen (0..1) passes a light over it, and out (0..1) takes it back, fading.
func (a *app) toastOne(c *ui.Context, t *toastItem, in, sheen, out float64, cl ryugo.Colors) {
	id := strconv.Itoa(t.id)
	tone, mark := toastTone(cl, t.kind)
	r := rad(8)
	shift := float32(1-in)*40 + float32(out)*40
	card := ui.Row(c.Key("toast:"+id)).AlignItems(ui.Center).Gap(11).Padding(10, 14, 10, 12).MinHeight(46).Radius(r).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(30, 34, 48, 0.86), At: 0}, {Color: ui.RGBA(8, 10, 18, 0.9), At: 1}}}).
		Border(1, ui.RGBA(255, 255, 255, 0.22)).Shadow(0, 6, 22, -4, ui.RGBA(0, 0, 0, 0.4)).
		Translate(shift, 0).Opacity(float32(min(1, in*1.6) * (1 - out))).Role(ui.RoleStatus).Label(t.text)
	card.DrawOver(func(p *ui.Painter, b ui.Rect) {
		// the line of light along its top
		p.FillGradient(ui.Rect{X: b.X + r, Y: b.Y + 1, W: b.W - 2*r, H: 1}, lightLine(0.45), 0)
		// the sheen, once, from its left to past its right
		if sheen > 0 && sheen < 1 {
			e := 1 - (1-sheen)*(1-sheen)*(1-sheen)
			bw := b.H * 1.2
			x := b.X - bw + float32(e)*(b.W+2*bw)
			f := float32(math.Sin(math.Pi * sheen))
			p.Clip(b, r, func() {
				p.Transform(ui.Skewing(-18, 0), x+bw/2, b.Y+b.H/2, func() {
					p.FillGradient(ui.Rect{X: x, Y: b.Y, W: bw, H: b.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
						{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.16*f), At: 0.5},
						{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
				})
			})
		}
	})
	if card.Hovered() && t.goneAt.IsZero() { // the time stops under the pointer
		if keep := c.Now().Add(1500 * time.Millisecond); keep.After(t.until) {
			t.until = keep
		}
	}
	card.Children(func() {
		// its mark, in its color lightened, blooming as the cross's chosen picture does
		ink := ryugo.Mix(tone, ui.RGB(255, 255, 255), 0.35)
		ui.Box(c.Key("toast-mark:" + id)).Width(22).Height(22).Shrink(0).Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).Blur(3).Opacity(0.8).PassThrough().Children(func() {
				ui.Icon(c, mark).Width(22).Height(22).TextColor(ink)
			})
			ui.Icon(c, mark).Width(22).Height(22).TextColor(ink)
		})
		ui.Text(c, t.text).FontSize(13.5).TextColor(crossInk).TextShadow(0, 1, 4, crossShadow).Grow(1).MinWidth(0).MaxLines(3)
		if t.fn != nil {
			// a button, which the keys reach and press as the pointer does
			b := ui.ButtonBase(c.Key("toast-act:"+id)).Row().Padding(5, 12).Radius(rad(6)).Border(1, ui.RGBA(255, 255, 255, 0.35)).
				Background(ui.RGBA(255, 255, 255, 0.08)).Label(t.action).Cursor(ui.CursorPointer).Shrink(0).FocusRing(false)
			if b.Hovered() || xmbShowsFocus(b) {
				b.Background(ui.RGBA(255, 255, 255, 0.2)).Border(1, ui.RGBA(255, 255, 255, 0.8))
			}
			b.Children(func() { ui.Text(c, t.action).FontSize(12.5).FontWeight(600).TextColor(crossInk) })
			if b.Clicked() && t.goneAt.IsZero() {
				t.closing = true
				t.fn()
			}
		}
	})
}

// toastEase is how far a toast has come at t of 0..1: quick off, settling in.
func toastEase(t float64) float64 {
	if t >= 1 {
		return 1
	}
	return easeOut(t)
}
