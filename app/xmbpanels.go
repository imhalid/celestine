package main

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/locales"
)

// What floats over the window and what holds values, as the PS3 drew them (#698): a panel of dark glass with a line
// of light along its top for a popover and a menu, the line under the pointer a bar of light whose words bloom, a tip
// of the same glass, tags and badges of glass with white words. They take the place of Ryugo's Popover, Menu,
// Tooltip, Badge, TagInput and EmptyState; a collection's pages are rows of the PS3's own (pagerows.go).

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

// xmbLitSlide and xmbLitSheen are how the bar of light goes from a line of a list to the next, as the PS5's focus
// does: it slides from the line left to the line reached, and then a soft band of light crosses that one, once.
const (
	xmbLitSlide = 190 * time.Millisecond
	xmbLitSheen = 700 * time.Millisecond
)

// litSlide is where the bar of light of a list last was, in the window: the line reached next takes it from there.
type litSlide struct {
	y, h float32
	at   time.Time // the frame it was there
}

// litSlides are the lists' bars of light, by the list's name (xmbFocusLit).
var litSlides = map[string]*litSlide{}

// litLine is a line's own part of the bar: when it was reached, and from how far above or below (dy) and how much
// taller or shorter (dh) the bar came to it.
type litLine struct {
	on     bool
	at     time.Time
	dy, dh float32
}

// xmbFocusLit gives el, a line of list the arrows go through, the PS3's bar of light while on (xmbLit), its corners
// radius round: as the line is reached, the bar slides to it from the line of the same list that had it, rather than
// leaving one and lighting the other at once, and a sheen then crosses it. Nothing moves when motion is reduced.
func xmbFocusLit(c *ui.Context, list string, el ui.Element, on bool, radius float32) ui.Element {
	st := ui.Local(el, "lit-line", func() litLine { return litLine{} })
	if !on {
		st.on = false
		return el
	}
	now, b := c.Now(), el.LayoutBounds()
	list += ":" + strconv.Itoa(int(b.X)) // a list beside it (a submenu open beside its menu) has its own bar
	g := litSlides[list]
	if !st.on {
		*st = litLine{on: true, at: now}
		// from the bar's last place, if it was in this list a moment ago
		if g != nil && b.H > 0 && now.Sub(g.at) < 400*time.Millisecond && !fx.still {
			st.dy, st.dh = g.y-b.Y, g.h-b.H
		}
	}
	if b.H > 0 {
		if g == nil {
			g = &litSlide{}
			litSlides[list] = g
		}
		*g = litSlide{y: b.Y, h: b.H, at: now}
	}
	age := now.Sub(st.at)
	e := float32(1)
	if age < xmbLitSlide && (st.dy != 0 || st.dh != 0) {
		e = float32(easeOut(float64(age) / float64(xmbLitSlide)))
	}
	slid := min(xmbLitSlide, age) // the sheen comes once the bar is there
	s := float32(age-slid) / float32(xmbLitSheen)
	if fx.still {
		s = 1
	}
	if e < 1 || s < 1 {
		c.AnimationFrame()
	}
	dy, dh := st.dy*(1-e), st.dh*(1-e)
	return el.Draw(func(p *ui.Painter, r ui.Rect) {
		bar := ui.Rect{X: r.X, Y: r.Y + dy, W: r.W, H: r.H + dh}
		p.Fill(ui.Rect{X: bar.X - 1, Y: bar.Y - 1, W: bar.W + 2, H: bar.H + 2}, ui.RGBA(255, 255, 255, 0.035), radius+1)
		p.FillGradient(bar, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.2), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}, radius)
		p.FillGradient(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W, H: 1}, lightLine(0.6), 0)
		p.FillGradient(ui.Rect{X: bar.X, Y: bar.Y + bar.H - 1, W: bar.W, H: 1}, lightLine(0.35), 0)
		if s <= 0 || s >= 1 {
			return
		}
		// the sheen: a soft slanted band from before the line's left to past its right, brightest midway
		u := 1 - (1-s)*(1-s)*(1-s)
		bw := max(bar.H*1.6, 40)
		x := bar.X - bw + u*(bar.W+2*bw)
		f := float32(math.Sin(math.Pi * float64(s)))
		p.Clip(bar, radius, func() {
			p.Transform(ui.Skewing(-18, 0), x+bw/2, bar.Y+bar.H/2, func() {
				p.FillGradient(ui.Rect{X: x, Y: bar.Y, W: bw, H: bar.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.13*f), At: 0.5},
					{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
			})
		})
	})
}

// xmbBloom is the glow of lit words.
func xmbBloom(el ui.Element) ui.Element { return el.TextShadow(0, 0, 6, crossBloom(1, 0.55)) }

// xmbRise is how a panel comes and goes: a little from above, fading.
var xmbRise = ui.ElementTransition{Duration: 160 * time.Millisecond,
	Enter: &ui.Motion{Y: -4, Scale: 0.97}, Exit: &ui.Motion{Y: -2, Scale: 0.98}}

// xmbPopover shows a panel of glass under anchor while *open is true, as Ryugo's Popover does: a press outside it
// or Escape closes it, Escape giving the focus back to anchor. Build anchor before it, in the same frame.
func xmbPopover(c *ui.Context, anchor ui.Element, open *bool, body func()) ui.Element {
	// its controls are the arrows' stops of its own (xmbNav), apart from those of the screen or the head it is over;
	// the first takes the focus as it opens
	nav := ui.Local(anchor, "pop-nav", func() xmbNavState { return xmbNavState{at: -1} })
	was := ui.Local(anchor, "pop-was", func() bool { return false })
	if *open && !*was {
		*nav = xmbNavState{at: -1, want: 0, wants: true}
	}
	*was = *open
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		xmbEscape(c, panel, anchor, open)
		u := xmbOf(c)
		outer := u.current()
		u.nav = nav
		nav.on, nav.n, nav.at, nav.sound = true, 0, -1, nil
		xmbPanel(panel.Margin(6, 0, 0, 0)).MinWidth(200).MaxWidth(360).Padding(12).Gap(8).FontSize(13.5).
			TransformOrigin(0, 0).Transition(xmbRise).Children(body)
		if nav.wants && nav.want >= nav.n {
			nav.wants = false
		}
		nav.on = false
		u.nav = outer
	})
}

// xmbEscape closes panel, open over anchor, with Escape while the focus is in it, and gives anchor the focus again,
// so that the keys go on from where the panel was opened rather than from nowhere.
func xmbEscape(c *ui.Context, panel, anchor ui.Element, open *bool) {
	if panel.Shortcut(0, ui.KeyEscape) {
		*open = false
		anchor.Focus()
		xmbOf(c).keyed = true
	}
}

// xmbCard gives el, a card that stays on a screen or a dialog (a property of a collection), the PS3's quiet glass: a
// faint white over the wave, edged with a fainter line.
func xmbCard(el ui.Element) ui.Element {
	return el.Background(ui.RGBA(255, 255, 255, 0.05)).Border(1, ui.RGBA(255, 255, 255, 0.13))
}

// xmbPick gives el, one of a row of choices (an icon, a color, a format), its look: chosen, a brighter glass edged
// with light and glowing; under the pointer or the keys, a faint glass.
func xmbPick(c *ui.Context, el ui.Element, chosen bool) ui.Element {
	switch {
	case chosen:
		el.Background(ui.RGBA(255, 255, 255, 0.16)).Border(1.5, crossInk.Alpha(0.9)).Shadow(0, 0, 12, 0, crossBloom(1, 0.4))
	case el.Hovered() || xmbShowsFocus(c, el):
		el.Background(ui.RGBA(255, 255, 255, 0.09)).Border(1, ui.RGBA(255, 255, 255, 0.3))
	default:
		el.Border(1, ui.RGBA(255, 255, 255, 0.1))
	}
	return el
}

// xmbMenuList builds an xmbMenu's lines.
type xmbMenuList struct {
	c      *ui.Context
	open   *bool
	anchor ui.Element // what opened it, which has the focus again as a line is chosen
	n      int
	first  bool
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
	lit := e.Hovered() || xmbShowsFocus(c, e)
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
		m.anchor.Focus()
		return true
	}
	return false
}

// xmbMenu shows a list of lines on glass under anchor while *open is true, as Ryugo's Menu does: the arrows move
// between the lines, Enter or a click chooses one, Escape or a press outside closes it; anchor has the focus again
// as a line is chosen or Escape is pressed.
func xmbMenu(c *ui.Context, anchor ui.Element, open *bool, build func(m *xmbMenuList)) ui.Element {
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		xmbEscape(c, panel, anchor, open)
		xmbPanel(panel.Margin(6, 0, 0, 0)).Role(ui.RoleMenu).MinWidth(max(180, anchor.Bounds().W)).Padding(5).Gap(1).
			FocusGroup(ui.Vertical).TransformOrigin(0, 0).Transition(xmbRise).Children(func() {
			ui.Scroll(c.Key("menu-list")).MaxHeight(420).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() { build(&xmbMenuList{c: c, open: open, anchor: anchor, first: true}) })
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
			tint := choiceInk(c, tag) // each in its own color, as a choice's badge is (#723)
			ui.Row(c.Key(tag)).Height(22).AlignItems(ui.Center).Gap(2).Padding(0, 2, 0, 8).Radius(rad(4)).Shrink(0).
				LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0.18), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}).
				Border(1, tint.Alpha(0.35)).Children(func() {
				ui.Text(c, tag).FontSize(12.5).FontWeight(500).TextColor(tint).NoWrap()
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
		ps3Field(field, *text, caretLook{size: 13.5, padL: 4, cross: true})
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
