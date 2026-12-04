package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/locales"
)

// What floats over the window and what holds values, as the PS3 drew them (#698): a panel of dark glass with a line
// of light along its top for a popover and a menu, the line under the pointer a bar of light whose words bloom, a tip
// of the same glass, tags and badges of glass with white words, and a table on the same dark glass. They take the
// place of Ryugo's Popover, Menu, Tooltip, Badge, TagInput and EmptyState, and give Ryugo's Table the PS3's colors.

// xmbPanel gives panel the PS3's glass: dark, a faint line around it, a line of light along its top, and a shadow
// that lifts it off the wave.
func xmbPanel(panel ui.Element) ui.Element {
	return panel.Radius(rad(8)).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(20, 26, 48, 0.97), At: 0}, {Color: ui.RGBA(6, 9, 20, 0.97), At: 1}}}).
		Border(1, ui.RGBA(255, 255, 255, 0.16)).Shadow(0, 14, 34, 0, ui.RGBA(0, 0, 0, 0.55)).TextColor(crossInk).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 1}, lightLine(0.5), 0)
		})
}

// xmbLit gives el, a line of a list, the PS3's bar of light while lit: a band of white glass, its edges lines of
// light.
func xmbLit(el ui.Element) ui.Element {
	return el.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.2), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}).
		Shadow(0, 0, 12, 0, ui.RGBA(255, 255, 255, 0.12)).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, lightLine(0.6), 0)
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, lightLine(0.35), 0)
		})
}

// xmbBloom is the glow of lit words.
func xmbBloom(el ui.Element) ui.Element { return el.TextShadow(0, 0, 6, crossBloom(1, 0.55)) }

// xmbRise is how a panel comes and goes: a little from above, fading.
var xmbRise = ui.ElementTransition{Duration: 160 * time.Millisecond,
	Enter: &ui.Motion{Y: -4, Scale: 0.97}, Exit: &ui.Motion{Y: -2, Scale: 0.98}}

// xmbPopover shows a panel of glass under anchor while *open is true, as Ryugo's Popover does: a press outside it
// or Escape closes it. Build anchor before it, in the same frame.
func xmbPopover(c *ui.Context, anchor ui.Element, open *bool, body func()) ui.Element {
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		xmbPanel(panel.Margin(6, 0, 0, 0)).MinWidth(200).MaxWidth(360).Padding(12).Gap(8).FontSize(13.5).
			TransformOrigin(0, 0).Transition(xmbRise).Children(body)
	})
}

// xmbMenuList builds an xmbMenu's lines.
type xmbMenuList struct {
	c     *ui.Context
	open  *bool
	n     int
	first bool
}

// Item adds a line, ticked when checked is, and reports whether it was chosen, which closes the menu.
func (m *xmbMenuList) Item(label string, checked bool) bool {
	c := m.c.Key(m.n)
	m.n++
	e := ui.ButtonBase(c).Label(label).Role(ui.RoleMenuItem).Checked(checked).FillWidth().Row().AlignItems(ui.Center).
		Gap(8).MinHeight(30).Padding(0, 12, 0, 8).Radius(rad(4)).Cursor(ui.CursorPointer).FocusRing(false)
	if m.first {
		e.AutoFocus()
		m.first = false
	}
	lit := e.Hovered() || e.FocusVisible()
	if lit {
		xmbLit(e)
	}
	e.Children(func() {
		ui.Box(c).Size(14, 14).Shrink(0).Center().Children(func() {
			if checked {
				ui.Icon(c, iconCheck).Width(14).Height(14).TextColor(crossInk)
			}
		})
		tx := ui.Text(c, label).FontSize(13.5).TextColor(crossInk.Alpha(0.82)).Grow(1).NoWrap()
		if lit || checked {
			xmbBloom(tx.TextColor(crossInk))
		}
	})
	if e.Clicked() {
		*m.open = false
		return true
	}
	return false
}

// xmbMenu shows a list of lines on glass under anchor while *open is true, as Ryugo's Menu does: the arrows move
// between the lines, Enter or a click chooses one, Escape or a press outside closes it.
func xmbMenu(c *ui.Context, anchor ui.Element, open *bool, build func(m *xmbMenuList)) ui.Element {
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		xmbPanel(panel.Margin(6, 0, 0, 0)).Role(ui.RoleMenu).MinWidth(max(180, anchor.Bounds().W)).Padding(5).Gap(1).
			FocusGroup(ui.Vertical).TransformOrigin(0, 0).Transition(xmbRise).Children(func() {
			ui.Scroll(c.Key("menu-list")).MaxHeight(420).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() { build(&xmbMenuList{c: c, open: open, first: true}) })
			})
		})
	})
}

// xmbTip shows text over anchor while the pointer rests on it or it has the keyboard's focus: a small label of the
// glass, its words white. Give anchor a Description too: assistive technology does not read tips.
func xmbTip(c *ui.Context, anchor ui.Element, text string) ui.Element {
	return ui.TooltipBase(c, anchor, func(tip ui.Element) {
		xmbPanel(tip.Margin(0, 0, 8, 0)).Radius(rad(5)).Padding(5, 9).Transition(xmbRise).Children(func() {
			ui.Text(c, text).FontSize(12).TextColor(crossInk).NoWrap()
		})
	})
}

// xmbBadge is a small plate of glass holding text in ink: a tag, a choice.
func xmbBadge(c *ui.Context, text string, ink ui.Color) ui.Element {
	return ui.Box(c).Height(20).Padding(0, 8).Radius(rad(4)).Shrink(0).Center().
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.14), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.05), At: 1}}}).
		Border(1, ink.Alpha(0.3)).Children(func() {
		ui.Text(c, text).FontSize(12).FontWeight(500).TextColor(ink).NoWrap().FontFeatures("tnum")
	})
}

// xmbTagInput is a box of glass holding tags, each a plate with a cross to take it out, before the words being
// typed, with Ryugo's TagInput's ways: Enter or a comma adds what was typed, unless the tags hold it already (case
// aside), and Backspace with nothing typed takes out the last. It returns the text input.
func xmbTagInput(c *ui.Context, tags *[]string, o ryugo.TagInputOptions) ui.Element {
	box := ui.Row(c).Wrap().AlignItems(ui.Center).Gap(5).MinHeight(xmbFieldH(o.Size)).Padding(4, 10, 4, 5).MinWidth(0).
		Cursor(ui.CursorText)
	text := ui.Local(box, "text", func() string { return "" })
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || o.Max > 0 && len(*tags) >= o.Max {
			return
		}
		for _, have := range *tags {
			if strings.EqualFold(have, s) {
				return
			}
		}
		*tags = append(*tags, s)
	}
	var field ui.Element
	box.Children(func() {
		for i, tag := range *tags {
			ui.Row(c.Key(tag)).Height(22).AlignItems(ui.Center).Gap(2).Padding(0, 2, 0, 8).Radius(rad(4)).Shrink(0).
				LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0.18), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}).
				Border(1, ui.RGBA(255, 255, 255, 0.3)).Children(func() {
				ui.Text(c, tag).FontSize(12.5).FontWeight(500).TextColor(crossInk).NoWrap()
				// not a stop of Tab: Backspace takes tags out from the keyboard
				x := ui.Box(c).Size(18, 18).Center().Radius(rad(3)).Role(ui.RoleButton).Label(locales.TagsRemoveLabel(tag)).
					KeepFocus().Cursor(ui.CursorPointer).Disabled(o.Disabled)
				ink := crossInk.Alpha(0.5)
				if x.Hovered() && !o.Disabled {
					ink = crossInk
				}
				x.Children(func() { ui.Icon(c, iconClose).Width(11).Height(11).TextColor(ink) })
				if x.Clicked() {
					*tags = append((*tags)[:i:i], (*tags)[i+1:]...)
				}
			})
		}
		// the input keeps who it is, whatever tags come before it
		field = ui.TextInputBase(c.Key("input"), text).Grow(1).Basis(64).MinWidth(64).Height(22).Padding(0, 0, 0, 4).
			PlaceholderColor(crossInk.Alpha(0.4)).TextColor(crossInk).CaretColor(crossInk).
			SelectionColor(ui.RGBA(255, 255, 255, 0.28)).FontSize(13.5).Disabled(o.Disabled).FocusRing(false)
		if len(*tags) == 0 {
			field.Placeholder(o.Placeholder)
		}
		if o.Label != "" {
			field.Label(o.Label)
		}
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyBackspace || k.Mods != 0 || k.Text() != "" || len(*tags) == 0 {
				return false
			}
			*tags = (*tags)[:len(*tags)-1]
			k.SetText("")
			return true
		})
		if strings.Contains(*text, ",") {
			parts := strings.Split(*text, ",")
			for _, s := range parts[:len(parts)-1] {
				add(s)
			}
			*text = parts[len(parts)-1]
		}
		if field.Submitted() {
			add(*text)
			*text = ""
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

// xmbTableAccent is the accent of the tables' own scope of Ryugo's: near white, which Ryugo takes at its own
// lightness steps, so that what its Table fills with the accent (a chosen row's box, the focus) is a light gray rather
// than blue, and a key no other scope has, so that xmbTable can give that scope's colors the PS3's and change no
// other's.
var xmbTableAccent = ui.RGB(236, 240, 250)

// xmbTinted are the scopes whose colors xmbTable has made the PS3's, each once.
var xmbTinted = map[*ryugo.Tokens]bool{}

// xmbTable builds body, a Ryugo Table, on the PS3's glass: a scope of its own whose table is dark and see-through a
// little, its lines faint light, its words white. Ryugo has no way to give a scope colors of its own, but its
// components read them only from the scope's tokens, which From gives.
func xmbTable(c *ui.Context, body func()) ui.Element {
	return ryugo.Scope(c, ryugo.Options{Mode: ryugo.Dark, Accent: xmbTableAccent}).FillWidth().Children(func() {
		if t := ryugo.From(c); !xmbTinted[t] {
			xmbTinted[t] = true
			cl := &t.Colors
			cl.TableBg = ui.RGBA(8, 11, 26, 0.9)
			cl.Hairline = ui.RGBA(255, 255, 255, 0.1)
			cl.Fill = ui.RGBA(255, 255, 255, 0.07)
			cl.Text, cl.Text2, cl.Muted = crossInk, crossInk.Alpha(0.85), crossInk.Alpha(0.55)
			cl.ControlTop, cl.ControlBottom = ui.RGBA(255, 255, 255, 0.12), ui.RGBA(255, 255, 255, 0.04)
			cl.ControlBorder = ui.RGBA(255, 255, 255, 0.26)
		}
		body()
	})
}
