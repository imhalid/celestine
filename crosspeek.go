package main

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/locales"
)

// The page's preview on the cross (#718), as the PS3 opened one beside an item that stayed chosen a moment (the
// PlayStation Store's tiles): a panel of glass right of the chosen row, the page's title at its top where the row's
// words were, its collection and when it changed under it, and the start of its text, its headings, lists and tasks as
// they are. The words of the rows under the bar give way to it; a move to another row takes it away at once, and it
// comes again once the new row has stayed chosen as long. It only shows: a click on it opens the page.

const (
	crossPeekWait  = 650 * time.Millisecond // how long a page's row stays chosen before its preview comes
	crossPeekLines = 24                     // the paragraphs read for it, more than it has room for
	crossPeekLeast = 260                    // the narrowest it is, in DIPs: in a narrower room it does not come
)

var (
	// crossPeekIn is the preview coming: a soft spring, with no give, as glass would.
	crossPeekIn = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond}}
	// crossPeekOut is it going, quicker than it came, so that the next row's words come back with the move.
	crossPeekOut = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
)

// crossPeekOf is the page the chosen row it previews, nil for none: a page's row chosen crossPeekWait ago or more,
// nothing open over it (the panel, a menu, its name being changed), and room for the panel at the row's right. One
// chosen too lately asks for a frame when its wait is over.
func (a *app) crossPeekOf(c *ui.Context, cs *crossState, it *crossItem, pw float32) *Page {
	if it == nil || pw < crossPeekLeast || cs.crossPick != nil || a.renaming != nil || a.ctx.open || a.modal() ||
		a.trashAsk == "cross:"+it.key {
		return nil
	}
	p, ok := it.rename.(*Page)
	if !ok || cs.crossLit != it.key {
		return nil
	}
	if wait := crossPeekWait - c.Now().Sub(cs.crossLitAt); wait > 0 {
		c.After(wait)
		return nil
	}
	return p
}

// crossPeekRoom is where the preview goes for the cross's fixed point ox, oy, in a room w by h at zoom z: from a
// little left of where the rows' words start, down from the chosen row's top.
func crossPeekRoom(ox, oy, w, h, z float32) (x, y, pw, ph float32) {
	x = ox - cross.ItemLead*z + cross.IconBox*z - 6*z
	y = oy + cross.ItemTop*z
	return x, y, min(w-x-40*z, 720*z), min(h-y-36*z, 460*z)
}

// crossPeek draws page p's preview, title its row's words, shown pv of the way (0 gone, 1 whole) at x, y, pw by ph;
// it returns the panel, for its click.
func (a *app) crossPeek(c *ui.Context, p *Page, title string, pv, x, y, pw, ph, z float32) ui.Element {
	tz := cross.TextZoom(z)
	panel := ui.Column(c.Key("cross-peek")).Absolute().Left(x).Top(y).Width(pw).Height(ph).ZIndex(1).Clip().
		Padding(0, 28*z, 0, 24*z).Role(ui.RoleButton).Label(title).Cursor(ui.CursorPointer).
		Opacity(pv).Translate(16*z*(1-pv), 0).Radius(3).
		LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{ // glass, its sides fading into the wave
			{Color: ui.RGBA(12, 20, 44, 0.22), At: 0}, {Color: ui.RGBA(12, 20, 44, 0.58), At: 0.07},
			{Color: ui.RGBA(12, 20, 44, 0.58), At: 0.93}, {Color: ui.RGBA(12, 20, 44, 0.22), At: 1}}})
	if p == nil {
		return panel
	}
	in := max(0, min(1, (pv-0.25)/0.75)) // the text comes after the glass
	panel.Children(func() {
		// its light: the top a little brighter, and a line of light along its top and its bottom, as the PS3's had
		ui.Box(c).Absolute().Left(0).Right(0).Top(0).Height(ph * 0.4).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0.07), At: 0}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
		for _, top := range []bool{true, false} {
			edge := ui.Box(c).Absolute().Left(0).Right(0).Height(1).PassThrough().
				LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.6), At: 0.12},
					{Color: ui.RGBA(255, 255, 255, 0.6), At: 0.88}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
			if top {
				edge.Top(0)
			} else {
				edge.Bottom(0)
			}
		}
		// the title, where the row's words were, in their bloom: the one goes as the other comes
		ui.Row(c).Height(cross.Row * z).Shrink(0).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Text(c, title).FontSize(25.6*tz).LineHeight(1.35).TextColor(crossInk).MaxLines(1).MinWidth(0).Shrink(1).
				TextShadow(0, 0, 4.5, crossBloom(1, 0.7))
		})
		// its collection, and when it changed
		ui.Row(c).Gap(8*z).AlignItems(ui.Center).MinWidth(0).Translate(0, -18*z).Opacity(in * 0.7).Children(func() {
			if p.Coll != nil {
				ui.Text(c, collDisplayName(p.Coll)).FontSize(14*tz).TextColor(crossInk).MaxLines(1).MinWidth(0).Shrink(1).
					TextShadow(0, 1, 4, crossShadow)
				ui.Text(c, "·").FontSize(14 * tz).TextColor(crossInk)
			}
			ui.Text(c, ago(p.Modified, a.clock())).FontSize(14*tz).TextColor(crossInk).MaxLines(1).Shrink(0).
				TextShadow(0, 1, 4, crossShadow)
		})
		body := ui.Column(c.Key("cross-peek-text")).Gap(9*z).MinWidth(0).Opacity(in).Translate(0, 8*z*(1-in)-6*z)
		body.Children(func() { a.crossPeekText(c, p, pw-52*z, ph-cross.Row*z, tz, z) })
	})
	return panel
}

// crossPeekText is the start of p's text in the preview, w wide in a room room tall: as many paragraphs as it has
// room for by a guess of their lines, the last ones fading out rather than cut, or a word that it is empty.
func (a *app) crossPeekText(c *ui.Context, p *Page, w, room, tz, z float32) {
	lines := p.Preview(crossPeekLines)
	if len(lines) == 0 {
		ui.Text(c, locales.CommonEmpty()).FontSize(15.5 * tz).TextColor(crossInk.Alpha(0.5)).Italic()
		return
	}
	// how tall each is, by a guess of how many lines its words take at w; those past the room are not built
	type shown struct {
		line   library.PreviewLine
		size   float32
		height float32
	}
	var out []shown
	used := float32(0)
	for _, l := range lines {
		size, most := 15.5*tz, 3
		switch {
		case l.Heading == 1:
			size, most = 21*tz, 2
		case l.Heading == 2:
			size, most = 19*tz, 2
		case l.Heading > 2:
			size, most = 17*tz, 2
		}
		per := max(1, int((w-float32(l.Indent)*18*z-20*z)/(size*0.52)))
		rows := min(most, (len([]rune(l.Text))+per-1)/per)
		height := float32(rows)*size*1.45 + 9*z
		if l.Heading > 0 && len(out) > 0 {
			height += 6 * z
		}
		if used+height > room && len(out) > 0 {
			break
		}
		used += height
		out = append(out, shown{l, size, height})
	}
	number := 0
	for i, s := range out {
		l := s.line
		fade := float32(1)
		if len(out) < len(lines) { // more than it has room for: the last three fade out
			fade = min(1, float32(len(out)-i)/3)
			fade *= fade
		}
		if l.List == library.ListNumbers {
			number++
		} else {
			number = 0
		}
		top := float32(0)
		if l.Heading > 0 && i > 0 {
			top = 6 * z
		}
		row := ui.Row(c).Gap(10*z).AlignItems(ui.Start).MinWidth(0).Opacity(fade).Margin(top, 0, 0, float32(l.Indent)*18*z)
		row.Children(func() {
			ink := crossInk.Alpha(0.84)
			switch {
			case l.List == library.ListBullets:
				ui.Text(c, "•").FontSize(s.size).LineHeight(1.45).TextColor(ink).Shrink(0)
			case l.List == library.ListNumbers:
				ui.Text(c, strconv.Itoa(number)+".").FontSize(s.size).LineHeight(1.45).TextColor(ink).Shrink(0)
			case l.List == library.ListTasks: // its box, ticked when it is done
				box := ui.Box(c).Width(13*tz).Height(13*tz).Radius(3*tz).Shrink(0).Margin((s.size*1.45-13*tz)/2, 0, 0, 0).
					Border(1.5, crossInk.Alpha(0.75)).AlignItems(ui.Center).Justify(ui.Center)
				if l.Checked {
					box.Background(crossInk.Alpha(0.85))
				}
			case l.Quote:
				ui.Box(c).Width(2).AlignSelf(ui.Stretch).Background(crossInk.Alpha(0.4)).Shrink(0)
			}
			t := ui.Text(c, l.Text).FontSize(s.size).LineHeight(1.45).TextColor(ink).MinWidth(0).Shrink(1).Wrap().
				MaxLines(map[bool]int{true: 2, false: 3}[l.Heading > 0]).TextShadow(0, 1, 4, crossShadow)
			switch {
			case l.Heading > 0:
				t.FontWeight(600).TextColor(crossInk)
			case l.Checked:
				t.Strikethrough().TextColor(crossInk.Alpha(0.5))
			case l.Quote:
				t.Italic()
			case l.Code:
				t.Font(monoStack).FontSize(s.size * 0.9)
			}
		})
	}
}
