package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The app's toasts, as the PS3's notices were (#698): over the wave, the pane of the day and the time at the window's
// top right opens downward with a soft sound, and the notice is in it under the time, its words alone (no mark, no
// button: a pad has nothing to reach one with) coming in one after another, a sheen passing over it once it is there;
// it shuts again as the notice goes. Notices come one at a time, each in its turn, as the PS3's did; one that could be
// undone comes at once, the one up giving way. Off the wave (a wallpaper behind the window), a toast is a box of dark
// glass of its own at the top right, coming in from the right and going back the way it came, and those that come
// while one is up stand under it. A toast's mark has the color of what it says: done, a warning, an error, or only
// news.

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

// flushNotices turns any pending notice or trashed item into a toast before crossTop or toastView draws so the clock
// pane never double-draws on the first frame of a notice.
func (a *app) flushNotices() {
	if a.notice != "" {
		kind := toastInfo // a notice tells its kind (a.say); one that does not is news
		if a.noticeTone != nil {
			kind = *a.noticeTone
		}
		if undo := a.noticeUndo; undo != nil { // a setting changed: it is one key from taken back
			a.toastOf(kind, msg(a.notice), locales.CommonUndo2(), undo)
		} else if pg := a.noticePage; pg != nil { // a note put away: the page it went to is one key away
			a.toastOf(kind, msg(a.notice), locales.CommonOpen(), func() { a.open(pg) })
		} else {
			a.toastOf(kind, msg(a.notice), "", nil)
		}
		a.notice, a.noticePage, a.noticeUndo, a.noticeTone = "", nil, nil, nil
	}
	if item := a.trashed; item != nil {
		a.trashed = nil
		a.toastAction(locales.TrashMoved(item.Title), locales.CommonUndo2(), func() { a.restore(item) })
		a.loadTrash()
	}
}

// A toastItem is a toast up.
type toastItem struct {
	id       int
	kind     toastKind
	text     string
	action   string // the button's label, or none
	fn       func()
	stay     float64   // seconds it stays
	closing  bool      // it is to go now
	refresh  bool      // identical toast arrived while live: extend until on the next frame
	at       time.Time // when it came, on the window's clock: zero until it is first drawn
	until    time.Time // when it starts to go
	goneAt   time.Time // when it started to go; zero while it stays
	measured bool      // cached text measurements for clockPane (avoid per-frame shaping at 60 FPS)
	wordsW   float32
	spaceW   float32
	wordCnt  int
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
				cur.refresh = true
				return
			}
		}
	}
	if fn != nil { // a notice with a button comes at once, in the pane: the one up gives way (toastInPane)
		for _, cur := range a.toasts.items {
			if !cur.at.IsZero() {
				cur.closing = true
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

// noticeInClock reports whether a notice will be in the pane of the day and the time this frame, at now on the
// window's clock: the pane drawn over the window then has the time's line, and the one in its place keeps only its
// room. It is asked before the toasts are drawn (crossTop comes first), so it says what toastView will find, not what
// it found the frame before: had the pane waited a frame for it, the time would be gone a frame as a notice ended,
// with nothing to draw it again until the next frame came of itself.
func (a *app) noticeInClock(now time.Time) bool {
	if !a.clockShown() {
		return false
	}
	out := toastOut
	if !toastMoves() {
		out = 0
	}
	for _, t := range a.toasts.items {
		if t.at.IsZero() && t.closing { // told to go before its turn: never seen
			continue
		}
		if t.goneAt.IsZero() || now.Sub(t.goneAt).Seconds() < out {
			return true
		}
	}
	return false
}

// toastView draws the toasts and lets go of those gone.
func (a *app) toastView(c *ui.Context) {
	if len(a.toasts.items) == 0 {
		a.clockBusy = false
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
	// Keyboard trigger for the latest live toast action (e.g. Undo after trashing): ⌘Z outside text inputs, or ⌥⌘Z anywhere.
	if !a.modal() && ((!c.FocusTakesText() && c.Shortcut(ui.Cmd, ui.KeyZ)) || c.Shortcut(ui.Alt|ui.Cmd, ui.KeyZ)) {
		for i := len(live) - 1; i >= 0; i-- {
			t := live[i]
			if t.fn != nil && t.goneAt.IsZero() && !t.closing {
				t.closing = true
				a.sound(cross.CueConfirm)
				t.fn()
				break
			}
		}
	}
	if a.clockShown() {
		a.toastInPane(c, live)
		return
	}
	a.clockBusy = false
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
			t.at, t.until, t.refresh = now, now.Add(time.Duration(t.stay*float64(time.Second))), false
			a.sound(cross.CueMenu)
		} else if t.refresh && t.goneAt.IsZero() && !t.closing {
			t.until, t.refresh = now.Add(time.Duration(t.stay*float64(time.Second))), false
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
	card.Children(func() { a.toastBody(c, t, id, cl, 22, 13.5) })
}

// toastBody is what a toast says: its mark in the color of what it says, mark DIPs wide, its words and its button.
func (a *app) toastBody(c *ui.Context, t *toastItem, id string, cl ryugo.Colors, mark, size float32) {
	tone, glyph := toastTone(cl, t.kind)
	// its mark, in its color lightened, blooming as the cross's chosen picture does
	ink := ryugo.Mix(tone, ui.RGB(255, 255, 255), 0.35)
	ui.Box(c.Key("toast-mark:" + id)).Width(mark).Height(mark).Shrink(0).Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Blur(3).Opacity(0.8).PassThrough().Children(func() {
			ui.Icon(c, glyph).Width(mark).Height(mark).TextColor(ink)
		})
		ui.Icon(c, glyph).Width(mark).Height(mark).TextColor(ink)
	})
	ui.Text(c, t.text).FontSize(size).TextColor(crossInk).TextShadow(0, 1, 4, crossShadow).Grow(1).MinWidth(0).MaxLines(3)
	if t.fn != nil {
		// a button, which the keys reach and press as the pointer does
		b := ui.ButtonBase(c.Key("toast-act:"+id)).Row().Padding(5, 12).Radius(rad(6)).Border(1, ui.RGBA(255, 255, 255, 0.35)).
			Background(ui.RGBA(255, 255, 255, 0.08)).Label(t.action).Cursor(ui.CursorPointer).Shrink(0).FocusRing(false)
		if b.Hovered() || xmbShowsFocus(c, b) {
			b.Background(ui.RGBA(255, 255, 255, 0.2)).Border(1, ui.RGBA(255, 255, 255, 0.8))
		}
		b.Children(func() { ui.Text(c, t.action).FontSize(12.5).FontWeight(600).TextColor(crossInk) })
		if b.Clicked() && t.goneAt.IsZero() {
			t.closing = true
			t.fn()
		}
	}
}

// clockShown reports whether the pane of the day and the time is at the window's top, laid out this frame or the
// last: the notices go into it.
func (a *app) clockShown() bool {
	return a.onWave() && a.clockAt.W > 0 && a.clockSeq+1 >= a.frameSeq
}

// toastInPane shows the notices in the pane of the day and the time, the first of them: the others wait their turn,
// their time not started, and one told to go before its turn goes unseen.
func (a *app) toastInPane(c *ui.Context, live []*toastItem) {
	kept := live[:0]
	for _, t := range live {
		if !t.at.IsZero() || !t.closing {
			kept = append(kept, t)
		}
	}
	a.toasts.items = kept
	a.clockBusy = len(kept) > 0
	if len(kept) == 0 {
		return
	}
	now := c.Now()
	t := kept[0]
	if t.at.IsZero() {
		t.at, t.until, t.refresh = now, now.Add(time.Duration(t.stay*float64(time.Second))), false
		a.sound(cross.CueMenu)
	} else if t.refresh && t.goneAt.IsZero() && !t.closing {
		t.until, t.refresh = now.Add(time.Duration(t.stay*float64(time.Second))), false
	}
	if t.goneAt.IsZero() && (t.closing || !now.Before(t.until)) {
		t.goneAt = now
	}
	age := now.Sub(t.at).Seconds()
	in, sheen, out := 1.0, 1.0, 0.0
	if toastMoves() {
		in, sheen = toastEase(age/toastIn), min(1, max(0, (age-toastIn)/toastSheen))
	}
	wordCount := len(strings.Fields(t.text))
	if t.fn != nil {
		wordCount++
	}
	switch {
	case !t.goneAt.IsZero() && toastMoves():
		out = toastEase(now.Sub(t.goneAt).Seconds() / toastOut)
		c.AnimationFrame()
	case !t.goneAt.IsZero(): // not moving: it is gone at the next frame, and the next notice comes
		out = 1
		c.After(16 * time.Millisecond)
	case (in < 1 || sheen < 1 || age < wordsDone(wordCount)) && toastMoves():
		c.AnimationFrame()
	default:
		c.After(t.until.Sub(now))
	}
	words := wordsDone(wordCount) // all words (and action badge) fully visible immediately when reduced motion is on
	if toastMoves() {
		words = age
	}
	ui.Overlay(c, func() { a.clockPane(c, t, in, sheen, out, words) })
}

const (
	wordsAt   = 0.2   // seconds after a notice comes that its first word starts in, the pane half open
	wordsStep = 0.035 // and each word after the one before it
	wordsIn   = 0.34  // seconds a word takes to come in
)

// wordsDone is the age at which the last of n words is in.
func wordsDone(n int) float64 { return wordsAt + float64(max(n-1, 0))*wordsStep + wordsIn }

// wordIn is how far word i is in at age seconds: each rises and clears in after the one before it.
func wordIn(age float64, i int) float32 {
	return float32(toastEase(max(0, (age-wordsAt-float64(i)*wordsStep)/wordsIn)))
}

// lineWidth is how wide text is drawn on one line at size and weight, as the font measures it.
func (a *app) lineWidth(text string, size float32, weight int) float32 {
	l := ui.ShapeRichTextWith([]ui.Span{{Text: text, Size: size, Weight: weight}}, a.font, ui.TextShape{})
	w, _ := l.Size()
	return float32(math.Ceil(float64(w)))
}

// clockPane is the pane of the day and the time opened by a notice, over the window where the pane is: its line of
// the time as ever, a thin PS3 light divider, and under it the notice with a subtle tone accent bar and (when an
// action is bound) a keyboard prompt badge (⌘Z / ⌥⌘Z). The room grows in width and height together as in (0..1) comes
// and shrinks as out (0..1) goes; sheen (0..1) passes a light over it once it is in, and its words come in one after
// another as words (seconds since it came) goes by.
func (a *app) clockPane(c *ui.Context, t *toastItem, in, sheen, out, words float64) {
	r := a.clockAt
	w, _ := c.Size()
	cl := ryugo.From(c).Colors
	tone, _ := toastTone(cl, t.kind)
	ink := ryugo.Mix(tone, ui.RGB(255, 255, 255), 0.35)
	id := strconv.Itoa(t.id)
	open := float32(in * (1 - out))
	actionKey := ""
	if t.fn != nil {
		actionKey = "⌘Z"
		if c.FocusTakesText() {
			actionKey = "⌥⌘Z"
		}
	}
	// the width the notice takes when open, its words on one line if they fit: measured once per toast and cached so
	// 60 FPS toast animation never re-shapes text every frame
	const padL, padR, gap, barW = 12, 10, 9, 3
	if !t.measured {
		t.spaceW = a.lineWidth(" ", 13.5, 400)
		fields := strings.Fields(t.text)
		t.wordCnt = len(fields)
		var tw float32
		for i, word := range fields {
			if i > 0 {
				tw += t.spaceW
			}
			tw += a.lineWidth(word, 13.5, 400)
		}
		t.wordsW, t.measured = tw, true
	}
	full := float32(padL+padR+barW+gap+1) + t.wordsW
	if actionKey != "" {
		full += float32(len(actionKey)*7+18) + gap
	}
	full = max(r.W, min(full, 460, r.X+r.W-16))
	pane := ui.Column(c.Key("clock-pane")).Absolute().Right(w - (r.X + r.W)).Top(r.Y).
		Width(r.W + (full-r.W)*open).Clip()
	xmbClockLook(pane)
	pane.DrawOver(func(p *ui.Painter, b ui.Rect) {
		p.Clip(b, clockRadius, func() {
			// subtle tone-colored PS3 light divider between the clock line and the notice body
			if open > 0.02 {
				divY := b.Y + clockLineH
				p.FillGradient(ui.Rect{X: b.X + 8, Y: divY, W: max(0, b.W-16), H: 1}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ink.Alpha(0), At: 0},
					{Color: ink.Alpha(0.55 * open), At: 0.25},
					{Color: ui.RGBA(255, 255, 255, 0.32*open), At: 0.65},
					{Color: ui.RGBA(255, 255, 255, 0), At: 1},
				}}, 0)
			}
			// sheen sweep once the pane opens
			if sheen > 0 && sheen < 1 {
				e := 1 - (1-sheen)*(1-sheen)*(1-sheen)
				bw := b.H * 1.2
				x := b.X - bw + float32(e)*(b.W+2*bw)
				f := float32(math.Sin(math.Pi * sheen))
				p.Transform(ui.Skewing(-18, 0), x+bw/2, b.Y+b.H/2, func() {
					p.FillGradient(ui.Rect{X: x, Y: b.Y, W: bw, H: b.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
						{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.14*f), At: 0.5},
						{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
				})
			}
		})
	})
	if pane.Hovered() && t.goneAt.IsZero() { // the time stops under the pointer
		if keep := c.Now().Add(1500 * time.Millisecond); keep.After(t.until) {
			t.until = keep
		}
	}
	pane.Children(func() {
		clockLine(c, a.clock())
		// the notice's room, keyed per notice so a queued notice never inherits the previous notice's height; laid
		// out at its full width at the pane's right so its words do not re-wrap as the pane grows
		room := ui.Row(c.Key("clock-room:" + id)).FillWidth().Justify(ui.End).Clip()
		h := ui.Local(room, "h", func() float32 { return 30 })
		room.Height(*h * open)
		room.Children(func() {
			notice := ui.Row(c.Key("clock-notice:"+id)).Width(full).Shrink(0).AlignItems(ui.Center).Gap(gap).
				Padding(6, padR, 9, padL).Opacity(float32(1 - out)).Role(ui.RoleStatus).Label(t.text)
			if b := notice.LayoutBounds(); b.H > 0 && math.Abs(float64(b.H-*h)) > 0.5 {
				*h = b.H
				c.Invalidate()
			}
			notice.Children(func() {
				// luminous PS3 semantic tone bar (OK / Warn / Err / Info)
				ui.Box(c.Key("clock-tone:"+id)).Width(barW).Height(14).Radius(barW/2).Shrink(0).
					Background(ink.Alpha(0.92)).Shadow(0, 0, 7, 0, ink.Alpha(0.55))
				a.clockWords(c, id, t.text, t.spaceW, words)
				if actionKey != "" {
					k := wordIn(words, t.wordCnt)
					ui.Box(c.Key("clock-key:" + id)).Shrink(0).Opacity(k).Children(func() {
						keyPrompt(c, actionKey)
					})
				}
			})
		})
	})
}

// clockWords is a notice's words in the pane, each rising a little and clearing in after the one before it. The pane
// has no button, not even for an undo: it is said, not reached, as the PS3's were, a pad having nothing to press it
// with.
func (a *app) clockWords(c *ui.Context, id string, text string, spaceW float32, age float64) {
	fields := strings.Fields(text)
	ui.Row(c.Key("clock-words:" + id)).Wrap().GapX(spaceW).GapY(2).Grow(1).MinWidth(0).
		Children(func() {
			for i, word := range fields {
				k := wordIn(age, i)
				ui.Text(c, word).FontSize(13.5).TextColor(crossInk).TextShadow(0, 1, 4, crossShadow).NoWrap().
					Opacity(k).Translate(0, 5*(1-k))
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
