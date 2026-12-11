package main

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/locales"
)

// The controls of the app as the PS3's were (#698), in place of Ryugo's: what is typed is a box of glass whose
// border lights white and blooms as it takes the keys; a choice of two, a switch's on and off, is the words
// themselves, the chosen one white and blooming (xmbChoice); a list is its value between ‹ and ›, changed a step at a
// time as the PS3's settings were; a share done is a line of light. They take Ryugo's options, so that a call changes
// only its name.

var (
	// iconEye and iconEyeOff show and hide a password.
	iconEye    = solidIcon(cutOut(`<path d="M12 5c5.4 0 9 4.6 10 7-1 2.4-4.6 7-10 7S3 14.4 2 12c1-2.4 4.6-7 10-7Z"/>`, `<circle cx="12" cy="12" r="3.9" stroke-width="1.9"/>`))
	iconEyeOff = solidIcon(cutOut(`<path d="M12 5c5.4 0 9 4.6 10 7-1 2.4-4.6 7-10 7S3 14.4 2 12c1-2.4 4.6-7 10-7Z"/>`, `<circle cx="12" cy="12" r="3.9" stroke-width="1.9"/><path d="M2.5 2.5l19 19" stroke-width="5.6"/>`) + `<path d="M4 4l16 16" fill="none" stroke="currentColor"/>`)
)

// xmbFieldH is the height of a box one types into, at Ryugo's sizes: Lg is the PS3's sign-in, a field one reads from
// the sofa.
func xmbFieldH(s ryugo.Size) float32 {
	switch s {
	case ryugo.Sm:
		return 30
	case ryugo.Lg:
		return 44
	}
	return 34
}

// xmbFieldFont is the size of the words typed in a box of size s.
func xmbFieldFont(s ryugo.Size) float32 {
	if s == ryugo.Lg {
		return 16.5
	}
	return 13.5
}

// xmbWell gives el the look of a box one types into: glass, lit and blooming while focused, red when what it holds
// is wrong.
func xmbWell(el ui.Element, focused, invalid bool) {
	el.Radius(rad(6))
	switch {
	case invalid:
		el.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 120, 130, 0.14), At: 0}, {Color: ui.RGBA(255, 120, 130, 0.05), At: 1}}}).
			Border(1, lateRed).Shadow(0, 0, 10, 0, lateRed.Alpha(0.45))
	case focused:
		el.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.16), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}).
			Border(1, ui.RGBA(255, 255, 255, 0.95)).Shadow(0, 0, 14, 0, ui.RGBA(255, 255, 255, 0.4))
	default:
		el.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.09), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.03), At: 1}}}).
			Border(1, ui.RGBA(255, 255, 255, 0.26))
	}
}

// xmbInput is a box of glass to type a line in, with Ryugo's Input's options: an icon or words in front, words
// behind, a cross that clears it, an eye that shows a password. It returns the text input itself (for Changed,
// Submitted, Focus).
func xmbInput(c *ui.Context, value *string, o ryugo.InputOptions) ui.Element {
	box := ui.Row(c).AlignItems(ui.Center).Height(xmbFieldH(o.Size)).Gap(8).Padding(0, map[bool]float32{true: 15, false: 11}[o.Size == ryugo.Lg]).MinWidth(0).Cursor(ui.CursorText)
	reveal := ui.Local(box, "reveal", func() bool { return false })
	faint := crossInk.Alpha(0.45)
	var field ui.Element
	box.Children(func() {
		if o.PrefixIcon != nil {
			ui.Icon(c, o.PrefixIcon).Width(15).Height(15).TextColor(faint)
		} else if o.Prefix != "" {
			ui.Text(c, o.Prefix).FontSize(13.5).TextColor(faint).NoWrap()
		}
		field = ui.TextInputBase(c, value).Grow(1).MinWidth(0).Placeholder(o.Placeholder).PlaceholderColor(crossInk.Alpha(0.4)).
			TextColor(crossInk).CaretColor(crossInk).SelectionColor(ui.RGBA(255, 255, 255, 0.28)).FontSize(xmbFieldFont(o.Size)).
			Disabled(o.Disabled).FocusRing(false)
		if o.Label != "" {
			field.Label(o.Label)
		}
		if o.Password && !*reveal {
			field.Password()
		}
		ps3Field(field, *value, caretLook{size: xmbFieldFont(o.Size), password: o.Password && !*reveal, cross: true})
		if band := &xmbOf(c).band; band.in { // a dialog's: the focus is its own as the dialog opens (dialogBand)
			band.fields++
		}
		i := xmbStop(c, field)
		*ui.Local(field, "xmb-stop", func() int { return -1 }) = i
		if i >= 0 { // ↑ and ↓ go on to the control before or after it
			st := xmbOf(c).current()
			field.OnTextKey(func(k ui.TextKey) bool { return xmbNavKeyIn(st, i, k) })
		}
		if o.Suffix != "" {
			ui.Text(c, o.Suffix).FontSize(13.5).TextColor(faint).NoWrap()
		}
		if o.Clearable && *value != "" && !o.Disabled && xmbInBox(c.Key("clear"), iconClose, locales.ViewsClear()).Clicked() {
			*value = ""
			field.Focus()
		}
		if o.Password {
			glyph, label := iconEye, locales.CommonShow()
			if *reveal {
				glyph, label = iconEyeOff, locales.CommonHide()
			}
			if xmbInBox(c.Key("reveal"), glyph, label).Clicked() {
				*reveal = !*reveal
			}
		}
	})
	xmbWell(box, field.Focused(), o.Invalid)
	if o.Disabled {
		box.Opacity(0.4).Cursor(ui.CursorDefault)
	} else if box.Clicked() {
		field.Focus()
	}
	return field
}

// xmbInputStop is the place among xmbNav's stops of field, a box of xmbInput's, -1 for none: a field that has keys
// of its own (OnTextKey, which takes the place of xmbInput's) gives the arrows to xmbNavKey with it.
func xmbInputStop(field ui.Element) int {
	return *ui.Local(field, "xmb-stop", func() int { return -1 })
}

// xmbInBox is a small button inside a box one types into: a picture, white under the pointer.
func xmbInBox(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase(c).Label(label).Center().Size(22, 22).Radius(rad(4)).Margin(0, -5, 0, 0).Cursor(ui.CursorPointer).FocusRing(false)
	ink := crossInk.Alpha(0.5)
	if b.Hovered() || xmbShowsFocus(c, b) {
		ink = crossInk
	}
	b.Children(func() { ui.Icon(c, glyph).Width(14).Height(14).TextColor(ink) })
	return b
}

// xmbTextarea is a box of glass to type lines in, with Ryugo's Textarea's options: as high as its words from Rows
// lines up to MaxRows, the count of its characters in its corner with MaxLength or Count. It returns the text area
// itself.
func xmbTextarea(c *ui.Context, value *string, o ryugo.TextareaOptions) ui.Element {
	rows := max(o.Rows, 0)
	if rows == 0 {
		rows = 3
	}
	maxRows := max(o.MaxRows, rows)
	if o.MaxRows == 0 {
		maxRows = max(8, rows)
	}
	n := len([]rune(*value))
	over := o.MaxLength > 0 && n > o.MaxLength
	box := ui.Column(c).Padding(8, 11).Gap(2).MinWidth(0).Cursor(ui.CursorText)
	var area ui.Element
	box.Children(func() {
		area = ui.TextAreaBase(c, value).FillWidth().Lines(rows, maxRows).Placeholder(o.Placeholder).
			PlaceholderColor(crossInk.Alpha(0.4)).TextColor(crossInk).CaretColor(crossInk).
			SelectionColor(ui.RGBA(255, 255, 255, 0.28)).FontSize(13.5).Disabled(o.Disabled).FocusRing(false)
		if o.Label != "" {
			area.Label(o.Label)
		}
		ps3Field(area, *value, caretLook{size: 13.5, area: true, cross: true})
		if o.MaxLength > 0 || o.Count {
			s := itoa(n)
			if o.MaxLength > 0 {
				s += " / " + itoa(o.MaxLength)
			}
			col := crossInk.Alpha(0.45)
			if over {
				col = lateRed
			}
			ui.Text(c, s).AlignSelf(ui.End).FontSize(11).TextColor(col).FontFeatures("tnum").NoWrap().Unselectable()
		}
	})
	xmbWell(box, area.Focused(), o.Invalid || over)
	if o.Disabled {
		box.Opacity(0.4).Cursor(ui.CursorDefault)
	} else if box.Clicked() {
		area.Focus()
	}
	return area
}

// xmbField is a control under its name, with Ryugo's Field's options: the name white, blooming while the control has
// the keys, red with what is wrong under it, else what it says more of.
func xmbField(c *ui.Context, o ryugo.FieldOptions, control func()) ui.Element {
	f := ui.Column(c).Gap(6).MinWidth(0)
	in := f.FocusWithin()
	f.Children(func() {
		ui.Row(c).Gap(3).Children(func() {
			t := ui.Text(c, o.Label).FontSize(13).FontWeight(500)
			switch {
			case o.Error != "":
				t.TextColor(lateRed)
			case in:
				t.TextColor(crossInk).TextShadow(0, 0, 5, crossBloom(1, 0.55))
			default:
				t.TextColor(crossInk.Alpha(0.75))
			}
			if o.Required {
				ui.Text(c, "*").FontSize(13).TextColor(crossInk.Alpha(0.5))
			}
		})
		control()
		switch {
		case o.Error != "":
			ui.Text(c, o.Error).FontSize(12).TextColor(lateRed)
		case o.Help != "":
			ui.Text(c, o.Help).FontSize(12).TextColor(crossInk.Alpha(0.55))
		}
	})
	return f
}

// xmbSwitch is a switch as the PS3's settings had them, with Ryugo's Switch's options: On | Off, the one it is
// white and blooming, a click or Space turning it the other way, after its name and what it says more of when it
// has them. It returns the switch, for its name.
func xmbSwitch(c *ui.Context, on *bool, o ryugo.SwitchOptions) ui.Element {
	var sw ui.Element
	words := func() {
		sw = ui.ButtonBase(c).Role(ui.RoleSwitch).Checked(*on).Label(o.Label).Disabled(o.Disabled).Cursor(ui.CursorPointer).
			Row().AlignItems(ui.Center).Gap(12).Padding(2, 0).Shrink(0)
		if !o.Disabled && sw.Clicked() {
			*on = !*on
		}
		xmbStop(c, sw)
		lit := sw.Hovered() || xmbShowsFocus(c, sw)
		sw.Children(func() {
			for i, w := range []string{locales.SettingsOn(), "|", locales.SettingsOff()} {
				t := ui.Text(c, w).FontSize(15).MaxLines(1)
				switch {
				case i == 1:
					t.TextColor(crossInk.Alpha(0.3))
				case (i == 0) == *on:
					t.TextColor(crossInk).FontWeight(600).TextShadow(0, 0, 5, crossBloom(1, 0.6))
				case lit:
					t.TextColor(crossInk.Alpha(0.7))
				default:
					t.TextColor(crossInk.Alpha(0.38))
				}
			}
		})
		if o.Disabled {
			sw.Opacity(0.4)
		}
	}
	if o.Label == "" && o.Description == "" {
		words()
		return sw
	}
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			settingTitle(c, ryugo.Colors{}, o.Label)
			if o.Description != "" {
				settingHelp(c, o.Description)
			}
		})
		words()
	})
	return sw
}

// xmbSelect is a list as the PS3's settings had them, with Ryugo's Select's options: its value on glass between ‹
// and ›, each a step back or on among the options that can be chosen, as are ← and → while it has the keys, and a
// click on the value a step on. It returns its box.
func xmbSelect[T comparable](c *ui.Context, value *T, options []ryugo.Option[T], o ryugo.SelectOptions) ui.Element {
	at := -1
	for i, op := range options {
		if op.Value == *value {
			at = i
		}
	}
	shown := o.Placeholder
	if at >= 0 {
		shown = options[at].Label
	}
	box := ui.Row(c).Height(xmbFieldH(o.Size)).AlignItems(ui.Center).Gap(2).Padding(0, 4).MinWidth(0).
		Role(ui.RoleComboBox).Label(o.Label).Value(shown)
	// a change slides: the word left goes out to the side it was stepped from, the new one comes in from the other
	roll := ui.Local(box, "roll", func() *selectRoll { return &selectRoll{} })
	step := func(d int) {
		if o.Disabled || len(options) == 0 {
			return
		}
		i := at
		for range options {
			i = (i + d + len(options)) % len(options)
			if !options[i].Disabled {
				if i != at {
					(*roll).from, (*roll).dir = shown, d
					(*roll).n++
				}
				*value = options[i].Value
				return
			}
		}
	}
	if !o.Disabled { // its well lights as it has the focus: no ring of the system's around it (#723)
		box.Focusable().FocusRing(false)
		xmbStop(c, box)
	}
	xmbWell(box, box.Focused(), o.Invalid)
	if box.Focused() {
		switch {
		case c.Shortcut(0, ui.KeyLeft):
			step(-1)
		case c.Shortcut(0, ui.KeyRight), c.Shortcut(0, ui.KeySpace), c.Shortcut(0, ui.KeyEnter):
			step(1)
		}
	}
	box.Children(func() {
		if xmbInBox(c.Key("prev"), iconChevronBack, locales.CommonPrevious()).Margin(0).Clicked() {
			step(-1)
		}
		mid := ui.ButtonBase(c.Key("value")).Grow(1).MinWidth(0).Center().Label(shown).Cursor(ui.CursorPointer).Clip().FocusRing(false)
		r := *roll
		k := float32(1)
		if !fx.still {
			k = clamp01f(1 - (float32(r.n) - mid.AnimateTo("n", float32(r.n), selectSlide)))
		}
		dx := float32(r.dir) * 64
		mid.Children(func() {
			if k < 1 && r.from != "" { // the word left, going
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Translate(-dx*k, 0).Opacity(1 - k).Children(func() {
					ui.Text(c, r.from).FontSize(13.5).MaxLines(1).TruncateMiddle().TextColor(crossInk).FontWeight(500)
				})
			}
			t := ui.Text(c, shown).FontSize(13.5).MaxLines(1).TruncateMiddle().Translate(dx*(1-k), 0).Opacity(clamp01f(1.6*k - 0.25))
			if at >= 0 {
				t.TextColor(crossInk).FontWeight(500)
			} else {
				t.TextColor(crossInk.Alpha(0.45))
			}
		})
		if mid.Clicked() {
			step(1)
		}
		if xmbInBox(c.Key("next"), iconChevron, locales.CommonNext()).Margin(0).Clicked() {
			step(1)
		}
	})
	if o.Disabled {
		box.Opacity(0.4)
	}
	return box
}

// selectRoll is the last change of an xmbSelect: the word it left, the way it was stepped (-1 or 1) and how many
// changes there were, the slide following the count.
type selectRoll struct {
	from string
	dir  int
	n    int
}

// selectSlide is how a choice's word slides out as the next slides in.
var selectSlide = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1)}

// xmbProgress is how much of something is done as a line of light, done the white of the PS3's bars, blooming,
// what is left a fainter line.
func xmbProgress(c *ui.Context, done float64, label string) ui.Element {
	done = max(0, min(1, done))
	return ui.Box(c).FillWidth().Height(4).Radius(2).Role(ui.RoleProgress).Label(label).Value(itoa(int(done*100)) + "%").
		Background(ui.RGBA(255, 255, 255, 0.14)).Draw(func(p *ui.Painter, r ui.Rect) {
		w := r.W * float32(done)
		if w <= 0 {
			return
		}
		p.Shadow(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, 2, 0, 0, 8, 0, ui.RGBA(255, 255, 255, 0.55))
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, ui.RGB(255, 255, 255), 2)
	})
}

// xmbCheck is a box to tick as the PS3's were, with label beside it when it has one: glass, and white with a dark
// tick when ticked, blooming. It returns the box.
func xmbCheck(c *ui.Context, on *bool, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleCheckBox).Checked(*on).Label(label).Disabled(disabled).Cursor(ui.CursorPointer).
		Row().AlignItems(ui.Center).Gap(8)
	if b.Clicked() {
		*on = !*on
	}
	if !disabled {
		xmbStop(c, b)
	}
	lit := b.Hovered() || xmbShowsFocus(c, b)
	b.Children(func() {
		box := ui.Box(c).Size(18, 18).Radius(rad(4)).Center()
		if *on {
			box.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGB(255, 255, 255), At: 0}, {Color: ui.RGB(214, 220, 232), At: 1}}}).
				Border(1, ui.RGB(255, 255, 255)).Shadow(0, 0, 10, 0, ui.RGBA(255, 255, 255, 0.5))
		} else {
			xmbWell(box, lit, false)
		}
		box.Children(func() {
			if *on {
				ui.Icon(c, iconCheck).Width(14).Height(14).TextColor(ui.RGB(10, 14, 28))
			}
		})
		if label != "" {
			ui.Text(c, label).FontSize(13.5).TextColor(crossInk)
		}
	})
	if disabled {
		b.Opacity(0.4)
	}
	return b
}

// xmbCopyButton is a button that copies, as the PS3's boxes of glass are: its picture the copy's, a tick for a while
// once copy has copied, said aloud.
func xmbCopyButton(c *ui.Context, label string, copy func() bool) ui.Element {
	const copiedFor = 1500 * time.Millisecond
	if label == "" {
		label = locales.CommonCopy()
	}
	box := ui.Box(c).Shrink(0)
	at := ui.Local(box, "copied", func() time.Time { return time.Time{} })
	copied := !at.IsZero() && c.Now().Sub(*at) < copiedFor
	glyph := iconCopy
	if copied {
		label, glyph = locales.CommonCopied(), iconCheck
		c.After(copiedFor - c.Now().Sub(*at))
	}
	var b xmbBtn
	box.Children(func() { b = xmbButton(c, label, ryugo.ButtonOptions{Icon: glyph, IconOnly: true, Size: ryugo.Sm}) })
	if b.Clicked() && copy() {
		*at = c.Now()
		c.Announce(locales.CommonCopied())
	}
	return box
}

// xmbTabs is a choice among a few ways as tabs across the width, as the PS3's sign-in had them: each word centered
// over a line, the chosen one white and blooming over a line of light, the others dim over a faint one. The row is
// one stop of the arrows (xmbNav): while it has the keys ← and → choose the way before or after at once, with the
// cross's sound of a move or of its end, and ‹ and › at its ends show that they can; ↓ goes on down the screen. A
// click on a word chooses it too. It reports whether the choice changed.
func xmbTabs(c *ui.Context, key, label string, sel *int, words []string, sound func(bool)) bool {
	was := *sel
	row := ui.Row(c.Key(key)).FillWidth().AlignItems(ui.Center).Gap(4).Role(ui.RoleTabList).Label(label).Focusable().
		Cursor(ui.CursorPointer).Radius(rad(8)).Padding(4, 2)
	xmbStop(c, row)
	keyed := xmbShowsFocus(c, row)
	if row.FocusWithin() { // a click on a word gives the row the keys (below), as may MyGo the word itself
		step := func(d int) {
			to := *sel + d
			moved := to >= 0 && to < len(words)
			if moved {
				*sel = to
			}
			if sound != nil {
				sound(moved)
			}
		}
		switch {
		case c.Shortcut(0, ui.KeyLeft):
			step(-1)
		case c.Shortcut(0, ui.KeyRight):
			step(1)
		}
	}
	if keyed { // the row lit as a field is while it has the keys, so that it shows where the arrows are
		row.Background(ui.RGBA(255, 255, 255, 0.06)).Shadow(0, 0, 14, 0, ui.RGBA(255, 255, 255, 0.12))
	}
	edge := func(k string, glyph *ui.SVG, can bool) {
		ic := ui.Icon(c.Key(key+"-"+k), glyph).Width(14).Height(14).Shrink(0)
		switch {
		case keyed && can:
			ic.TextColor(crossInk.Alpha(0.85))
		case keyed:
			ic.TextColor(crossInk.Alpha(0.2))
		default:
			ic.TextColor(crossInk.Alpha(0))
		}
	}
	row.Children(func() {
		edge("prev", iconChevronBack, *sel > 0)
		for i, w := range words {
			on := i == *sel
			b := ui.ButtonBase(c.Key(key+":"+strconv.Itoa(i))).Label(w).Role(ui.RoleTab).AccessSelected(on).TabStop(false).
				Grow(1).Basis(0).MinWidth(0).Column().AlignItems(ui.Center).Gap(9).Padding(6, 0, 0, 0)
			b.Children(func() {
				t := ui.Text(c, w).FontSize(16).MaxLines(1)
				switch {
				case on:
					t.TextColor(crossInk).FontWeight(600).TextShadow(0, 0, 6, crossBloom(1, 0.6))
				case b.Hovered():
					t.TextColor(crossInk.Alpha(0.75))
				default:
					t.TextColor(crossInk.Alpha(0.4))
				}
				bar := ui.Box(c).Height(2).AlignSelf(ui.Stretch)
				switch {
				case on:
					bar.Background(crossInk).Shadow(0, 0, 8, 0, crossBloom(1, 0.55))
				case b.Hovered():
					bar.Background(crossInk.Alpha(0.35))
				default:
					bar.Background(crossInk.Alpha(0.12))
				}
			})
			if b.Clicked() {
				*sel = i
				row.Focus()
			}
		}
		edge("next", iconChevron, *sel < len(words)-1)
	})
	if row.Clicked() {
		row.Focus()
	}
	return *sel != was
}
