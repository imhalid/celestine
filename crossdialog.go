package main

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The dialogs, as the PS3's were (#698): no card, but a band of dark glass across the whole window, a thin line of
// light along its top and its bottom that fades out to the window's sides, its words in white, its buttons the
// PS3's plain boxes of glass, the chosen one lit, and "Esc Back" at its corner. It opens from a line in the middle,
// as the PS3's did, and closes back into it.

var (
	// dialogIn opens the band, dialogOut closes it.
	dialogIn  = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}
	dialogOut = ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut}
)

// xmbDialog shows a dialog while *open is true, as ryugo.Dialog does and with its options: Title, Description,
// Width (the words' width, 480 if none), Footer and NoClose (no "Esc Back"); Fixed and Bare are not used, the band
// staying where it is. Escape, a click outside the band or "Esc Back" set *open to false. It returns the band, or
// an empty element while closed.
func (a *app) xmbDialog(c *ui.Context, open *bool, o ryugo.DialogOptions, body func()) ui.Element {
	host := ui.Box(c).Absolute().Size(0, 0).PassThrough()
	shown := ui.Local(host, "shown", func() bool { return false })
	if *open && !*shown {
		*shown = true
		host.Jump("p", 0)
		a.sound(cross.CueOpen)
		band = bandKeys{at: -1, press: -1}
	}
	anim, to := dialogIn, float32(1)
	if !*open {
		anim, to = dialogOut, 0
	}
	if fx.still {
		anim = ui.Animation{}
	}
	p := host.AnimateTo("p", to, anim)
	if !*open && host.Settled("p") {
		*shown = false
	}
	if !*shown {
		return ui.Element{}
	}
	// while it closes, it is still drawn, but the pointer goes through it to what is under it
	vis, closing := true, !*open
	band := ui.DialogBase(c, &vis, func(backdrop, panel ui.Element) {
		backdrop.Padding(24, 0).Background(ui.RGBA(0, 0, 6, 0.5*clamp01f(p)))
		a.dialogBand(c, panel, open, o, body, p)
		if closing {
			backdrop.PassThrough().IgnoreInput(true)
			panel.PassThrough().IgnoreInput(true)
		}
	})
	if !vis {
		*open = false
	}
	if closed := ui.Local(host, "closed", func() bool { return false }); closing && !*closed {
		*closed = true
		a.sound(cross.CueClose)
	} else if !closing {
		*closed = false
	}
	return band
}

// dialogBand builds the band in panel, p of the way open: its glass and its lines, then the words, the body and
// the footer in a column o.Width wide in its middle.
func (a *app) dialogBand(c *ui.Context, panel ui.Element, open *bool, o ryugo.DialogOptions, body func(), p float32) {
	q := clamp01f(p)
	// the buttons' keys, as the PS3's: ← and → go along them, Return presses the chosen one; not while a field has the
	// keys, whose arrows and Return are its own
	if band.seq+1 < a.frameSeq { // no band in the last frame: another dialog, chosen anew
		band = bandKeys{at: -1}
	}
	band.seq = a.frameSeq
	band.was, band.n, band.press = band.n, 0, -1
	if *open && band.was > 0 && !c.FocusTakesText() {
		switch {
		case c.Shortcut(0, ui.KeyLeft), c.Shortcut(ui.Shift, ui.KeyTab):
			a.bandMove(-1)
		case c.Shortcut(0, ui.KeyRight), c.Shortcut(0, ui.KeyTab):
			a.bandMove(1)
		case c.Shortcut(0, ui.KeyEnter), c.Shortcut(0, ui.KeySpace):
			if band.at >= 0 {
				band.press = band.at
				a.sound(cross.CueConfirm)
			}
		}
	}
	if o.Title != "" { // the dialog told of by its title
		panel.Label(o.Title)
	}
	bandGlass(panel.FillWidth().MaxHeight(760).Scale(1, 0.04+0.96*q).Opacity(min(1, 2*q)))
	words := clamp01f((p - 0.45) / 0.55) // the words come once the band is open
	inner := ui.Element{}
	build := func() {
		inner = ui.Column(c).Width(or32(o.Width, 480)).MaxWidthPercent(100).Grow(1).MinHeight(0).Padding(26, 24, 22, 24).
			Opacity(words).TextColor(crossInk)
		inner.Children(func() {
			if o.Bare != nil { // a dialog that builds itself: its own words, in the band
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
					o.Bare(func(ui.Element) {}, func() { *open = false })
				})
				return
			}
			if o.Title != "" || o.Description != "" {
				ui.Column(c).FillWidth().Gap(6).Padding(0, 0, 14, 0).Children(func() {
					if o.Title != "" {
						ui.Text(c, o.Title).FontSize(19).FontWeight(500).Wrap().TextColor(crossInk).
							TextShadow(0, 0, 5, crossBloom(1, 0.55)).Role(ui.RoleHeading).Level(2)
					}
					if o.Description != "" {
						ui.Text(c, o.Description).FontSize(13).TextColor(ui.RGBA(255, 255, 255, 0.66)).Wrap()
					}
				})
			}
			ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Scroll(c.Key("band-body")).Fill().Scrollbars(false).Children(func() {
					ui.Column(c).FillWidth().FontSize(13.5).TextColor(ui.RGBA(255, 255, 255, 0.86)).Children(body)
				})
			})
			if o.Footer != nil {
				ui.Row(c).FillWidth().Gap(10).Padding(18, 0, 0, 0).Justify(ui.End).AlignItems(ui.Center).Wrap().Children(o.Footer)
			}
		})
	}
	band.in = true // the buttons built now are the band's, its keys theirs
	defer func() { band.in = false }()
	panel.Children(func() {
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Center).Children(func() {
			// the body's controls in the dark, whatever the window's appearance
			if ryugo.From(c).Dark {
				build()
			} else {
				ryugo.Scope(c, ryugo.Options{Mode: ryugo.Dark}).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Center).Children(build)
			}
		})
		if !o.NoClose {
			back := ui.Row(c.Key("band-back")).Absolute().Right(22).Bottom(10).Gap(6).AlignItems(ui.Center).
				Role(ui.RoleButton).Label(locales.CommonBack()).Cursor(ui.CursorPointer).Opacity(0.55 * words)
			if back.Hovered() {
				back.Opacity(words)
			}
			back.Children(func() {
				ui.Box(c).Padding(1, 5).Radius(rad(4)).Border(1, ui.RGBA(255, 255, 255, 0.6)).Children(func() {
					ui.Text(c, "esc").FontSize(10).FontWeight(600).TextColor(crossInk)
				})
				ui.Text(c, locales.CommonBack()).FontSize(12).TextColor(crossInk)
			})
			if back.Clicked() {
				*open = false
			}
		}
	})
	if band.at < 0 && band.n > 0 { // none its own answer: the last, as the PS3's dialogs had one chosen
		band.at, band.focus = band.n-1, true
	}
}

// bandGlass makes el a band of dark glass across the window, a line of light along its top and its bottom that
// fades out to the window's sides: a dialog's, the palette's.
func bandGlass(el ui.Element) ui.Element {
	return el.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(4, 6, 14, 0.92), At: 0}, {Color: ui.RGBA(12, 16, 30, 0.86), At: 0.5}, {Color: ui.RGBA(4, 6, 14, 0.92), At: 1}}}).
		DrawOver(func(pt *ui.Painter, r ui.Rect) {
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, lightLine(0.55), 0)
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, lightLine(0.55), 0)
		})
}

// lightLine is a line of light, alpha at its brightest, fading out to its ends.
func lightLine(alpha float32) ui.LinearGradient {
	return ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, alpha), At: 0.3},
		{Color: ui.RGBA(255, 255, 255, alpha), At: 0.7}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}}
}

// bandKeys is where the keys are among the buttons of the band open: how many it built in this frame (n) and the
// last (was), the chosen one (at, -1 until one is: the dialog's own answer, else its last), and the one Return
// pressed in this frame (press, -1 for none). The chosen one has the window's focus too, unless a field has it, so
// that Return and Space are the same on it whoever takes them.
type bandKeys struct {
	n, was, at, press int
	focus             bool   // the chosen one is to have the keys' focus, as it was chosen by them or by default
	seq               uint64 // the frame the band was last built in
	in                bool   // the band is being built: a button built now is one of its
}

var band bandKeys

// bandMove chooses the button by of the chosen one, staying at the row's ends.
func (a *app) bandMove(by int) {
	at := band.at
	if at < 0 {
		at = band.was - 1
	}
	to := max(0, min(band.was-1, at+by))
	if to == at && band.at >= 0 {
		a.sound(cross.CueLimit)
		return
	}
	band.at, band.focus = to, true
	a.sound(cross.CueMove)
}

// xmbBtn is a button of the band: Clicked is true as it is clicked, or as Return presses it chosen.
type xmbBtn struct {
	ui.Element
	pressed bool
}

// Clicked reports whether the button was pressed, by the pointer or by the keys.
func (b xmbBtn) Clicked() bool { return b.Element.Clicked() || b.pressed }

// xmbButton is a dialog's button as the PS3's were, in ryugo.Button's place and with its options: a box of glass
// with a thin edge, white and blooming when chosen, by the pointer, by the keys (bandKeys), or at first as the
// dialog's own answer (a Solid one with a Color); a destructive one's words are reddish, and dark red chosen.
func xmbButton(c *ui.Context, label string, o ryugo.ButtonOptions) xmbBtn {
	e := ui.ButtonBase(c).Label(label).Center().Height(30).Gap(6).Radius(rad(6)).Cursor(ui.CursorPointer).Shrink(0)
	if o.IconOnly {
		e.Width(30)
	} else {
		e.Padding(0, 18).MinWidth(96)
	}
	if o.Block {
		e.FillWidth()
	}
	off := o.Disabled || o.Loading
	e.Disabled(off)
	if i := -1; !off {
		// a stop of the arrows (xmbNav); out of a band, whose own keys go along its buttons, ← and → go to the stop
		// before or after it too, as buttons stand side by side in a toolbar
		if i = xmbStop(c, e); i >= 0 && !band.in {
			switch {
			case e.Shortcut(0, ui.KeyRight):
				xmbNavMove(i, 1)
				c.Invalidate()
			case e.Shortcut(0, ui.KeyLeft):
				if xmbNavMove(i, -1) {
					c.Invalidate()
				}
			}
		}
	}
	idx, lit := -1, !off && (e.Hovered() || xmbShowsFocus(e)) // out of a band: lit under the pointer or the keys
	if band.in {
		idx = band.n
		band.n++
		if !off && e.Hovered() {
			band.at = idx // the pointer chooses it, as the keys do
		}
		if band.at < 0 && !off && o.Variant == ryugo.Solid && o.Color != (ui.Color{}) {
			band.at, band.focus = idx, true // the dialog's own answer, chosen as it opens
		}
		if band.focus && band.at == idx && !c.FocusTakesText() {
			e.Focus()
			band.focus = false
		}
		lit = !off && band.at == idx
	}
	// out of a band, a solid one is the choice made among its row's, or the form's own answer: brighter glass, its
	// words blooming
	chosen := !band.in && !lit && !off && o.Variant == ryugo.Solid
	danger := o.Danger || o.Color != (ui.Color{}) && o.Color == ryugo.From(c).Colors.Up
	ink := crossInk
	switch {
	case lit && danger:
		ink = ui.RGB(150, 24, 16)
	case lit:
		ink = ui.RGB(10, 14, 28)
	case danger:
		ink = ui.RGBA(255, 178, 168, 1)
	}
	if lit { // white, its light blooming round it
		e.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGB(255, 255, 255), At: 0}, {Color: ui.RGB(214, 220, 232), At: 1}}}).
			Border(1, ui.RGB(255, 255, 255)).Shadow(0, 0, 16, 1, ui.RGBA(255, 255, 255, 0.55))
	} else if chosen {
		e.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.28), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.12), At: 1}}}).
			Border(1, ui.RGBA(255, 255, 255, 0.75)).Shadow(0, 0, 10, 0, ui.RGBA(255, 255, 255, 0.25))
	} else {
		e.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.1), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.03), At: 1}}}).
			Border(1, ui.RGBA(255, 255, 255, 0.3))
	}
	if off {
		e.Opacity(0.4)
	}
	pressed := !off && idx >= 0 && band.press == idx
	if e.Pressed() || pressed {
		e.Scale(0.97, 0.97)
	}
	e.Children(func() {
		if o.Icon != nil {
			ui.Icon(c, o.Icon).Width(14).Height(14).TextColor(ink)
		}
		if !o.IconOnly {
			t := ui.Text(c, label).FontSize(13).FontWeight(map[bool]int{true: 600, false: 500}[lit || chosen]).TextColor(ink).MaxLines(1)
			if chosen {
				t.TextShadow(0, 0, 6, crossBloom(1, 0.6))
			}
		}
	})
	return xmbBtn{Element: e, pressed: pressed}
}

// xmbChoice is a choice among words, as the PS3 showed On | Off: the words in a row parted by bars, the chosen one
// white and blooming, the others dim; a click chooses one. It reports whether the choice changed.
func xmbChoice(c *ui.Context, key, label string, sel *int, words []string) bool {
	was := *sel
	ui.Row(c.Key(key)).Gap(12).AlignItems(ui.Center).Role(ui.RoleRadioGroup).Label(label).Children(func() {
		for i, w := range words {
			if i > 0 {
				ui.Text(c, "|").FontSize(15).TextColor(crossInk.Alpha(0.3))
			}
			on := i == *sel
			b := ui.ButtonBase(c.Key(key+":"+strconv.Itoa(i))).Label(w).Role(ui.RoleRadio).Checked(on).Cursor(ui.CursorPointer).Padding(2, 0)
			b.Children(func() {
				t := ui.Text(c, w).FontSize(15).MaxLines(1)
				switch {
				case on:
					t.TextColor(crossInk).FontWeight(600).TextShadow(0, 0, 5, crossBloom(1, 0.6))
				case b.Hovered() || xmbShowsFocus(b):
					t.TextColor(crossInk.Alpha(0.75))
				default:
					t.TextColor(crossInk.Alpha(0.4))
				}
			})
			if b.Clicked() {
				*sel = i
			}
			xmbStop(c, b)
		}
	})
	return *sel != was
}

// clamp01f is v held between 0 and 1.
func clamp01f(v float32) float32 { return max(0, min(1, v)) }

// or32 is v, or d when v is zero.
func or32(v, d float32) float32 {
	if v == 0 {
		return d
	}
	return v
}
