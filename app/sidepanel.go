package main

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The side panel, floating at the window's right while a page is open: its outline,
// the pages that link to it, and what there is to know of it. A small card over the page, not a
// column of the layout; it comes in from the right and stays as it was left.

var (
	iconPanel   = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<rect x="4.7" y="6.2" width="9.3" height="11.6" rx="1.2" fill="#000" stroke="none"/>`))
	iconOutline = icon(`<path d="M5 6.5h14M8 11h11M11 15.5h8M11 20h5"/>`)
	iconInfo    = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M12 11v5.6" stroke-width="2.3"/><circle cx="12" cy="7.6" r="1.5" fill="#000" stroke="none"/>`))
)

func (a *app) togglePanel() {
	a.settings.PanelOpen = !a.settings.PanelOpen
	a.saveSettings()
}

// showPanel opens the side panel, the page's info, and leaves it open if it is: the page menu's "Page info". The
// focus goes into it, as the keys are how it is read (#698).
func (a *app) showPanel() {
	if !a.settings.PanelOpen {
		a.togglePanel()
	}
	panelWantFocus = true
}

// panelKey is the side panel's key (⇧⌘\): it opens the panel with the focus in it, takes the focus into it from the
// page while it is open, and closes it from inside it.
func (a *app) panelKey() {
	if a.settings.PanelOpen && panelHadFocus {
		a.closePanel()
		return
	}
	a.showPanel()
}

// closePanel closes the side panel, Escape's first press while it is open; the focus, if it was in the panel, goes
// back to the page's text.
func (a *app) closePanel() {
	if a.settings.PanelOpen {
		a.togglePanel()
	}
	if panelHadFocus {
		a.pane().refocus = true
	}
	panelHadFocus, panelWantFocus = false, false
}

// panelShown tells that the side panel is drawn beside the page in this frame.
func (a *app) panelShown() bool {
	return !phone && a.settings.PanelOpen && a.pane().page != nil && !a.noPage() && !a.atHome(a.pane())
}

var (
	// panelWantFocus asks the side panel's first line to take the focus as it is built next.
	panelWantFocus bool
	// panelHadFocus tells that the focus was in the side panel when it was last built.
	panelHadFocus bool
)

// heading is a line of the outline: where it is, how deep, what it says.
type heading struct {
	at, level int
	text      string
}

// outline is the headings of the page's text, in order.
func (a *app) outline() []heading {
	if a.pane().doc == nil {
		return nil
	}
	if v := a.pane().doc.Version(); v != a.outlineVer || a.outlineDoc != a.pane().doc {
		a.outlineOf, a.outlineVer, a.outlineDoc = nil, v, a.pane().doc
		t := a.pane().doc.Text()
		pos := 0
		for _, ln := range strings.Split(t.String(), "\n") {
			n := utf8.RuneCountInString(ln)
			if st := t.ParagraphStyleAt(min(pos, max(t.Len()-1, 0))); st.Heading > 0 && strings.TrimSpace(ln) != "" {
				a.outlineOf = append(a.outlineOf, heading{pos, st.Heading, strings.TrimSpace(strings.ReplaceAll(ln, string(richtext.ObjectReplacement), ""))})
			}
			pos += n + 1
		}
	}
	return a.outlineOf
}

// gotoPos puts the caret at at and brings it into view in the active pane.
func (a *app) gotoPos(at int) { a.gotoPosIn(a.pane(), at) }

func (a *app) gotoPosIn(pn *paneState, at int) {
	if pn.doc == nil {
		return
	}
	pn.doc.SetSelection(at, at)
	pn.revealWant, pn.refocus = true, true
}

// panelFloat is the panel's coming and going: in from the right, out the same way.
var panelFloat = ui.ElementTransition{
	Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
	Enter:     &ui.Motion{Opacity: 0, X: 18},
	Exit:      &ui.Motion{Opacity: 0, X: 18},
}

// sidePanel is the panel: a card at the page's right, under the title bar, in room the page keeps for it (screenView),
// as tall as what it holds up to the window's height; over the wave, a band down the window's right.
// sidePanelGlass is how much of the card's color covers the blurred page under the side panel.
const sidePanelGlass = 0.8

func (a *app) sidePanel(c *ui.Context) {
	if !(a.settings.PanelOpen && a.pane().page != nil && !a.noPage()) {
		panelHadFocus = false
		return
	}
	t := ryugo.From(c)
	cl := t.Colors
	p := a.pane().page
	top := a.contentTop(c) + 10
	if a.wframe.on && a.onWave() { // under the frame's top, where the day and the time are (crossTop)
		top = frameTopH + 6
	}
	maxH := float32(560)
	if a.winRect.H > 0 {
		maxH = max(220, a.winRect.H-top-44) // the status bar stays clear
	}
	full := a.panelWidth()
	wave := a.onWave()
	panelOnWave = wave
	var card ui.Element
	if wave { // the PS3's panel of options (crossPanel, #698): a band of dark glass down the window's right, edged on
		// its left with a line of light, coming in from the right; no button closes it, but Escape and the command
		// that opened it
		cl = waveColors(cl)
		card = ui.Column(c.Key("side-panel")).Absolute().Top(top - 6).Right(0).Bottom(max(a.statusH, 0)).Width(full).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.4), At: 0}, {Color: ui.RGBA(0, 0, 0, 0.62), At: 0.3}, {Color: ui.RGBA(0, 0, 0, 0.7), At: 1}}}).
			TextColor(crossInk).Clip().Label(locales.CommonSidePanel()).Role(ui.RoleRegion)
		card.Transition(crossPanelIn)
		card.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.35), At: 0.5},
				{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
		})
		// the arrows go from a line to the next (FocusGroup); ← gives the focus back to the page's text, the panel
		// staying open, and Escape closes it (viewFrame, closePanel)
		card.FocusGroup(ui.Vertical)
		if card.FocusWithin() && card.Shortcut(0, ui.KeyLeft) {
			a.pane().refocus = true
		}
		defer func() { panelHadFocus = card.FocusWithin() }()
	} else { // frosted glass over the page: the page behind it blurred, under a tint of the card, lit from the top
		card = ui.Column(c.Key("side-panel")).Absolute().Top(top).Right(14).Width(full).Material(glass.Blur{Radius: 24}).
			Clip().Label(locales.CommonSidePanel())
		a.frameCard(c, card, cl.Card.Alpha(sidePanelGlass), rad(ryugo.RadiusControl+4), 1.6)
		card.Transition(panelFloat)
	}
	card.Children(func() {
		defer a.edgeGrip(c, "panel-grip", false, full, &a.settings.PanelWidth, &a.edge.panel, card) // over the content
		headH := float32(34)
		if wave { // its name, large and light, as the PS3's panels named what they held
			headH = 64
			ui.Row(c).FillWidth().Height(headH).Padding(14, 22, 0, 26).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.CommonThisPage()).FontSize(24).FontWeight(300).TextColor(crossInk).
					TextShadow(0, 1, 6, crossShadow).Grow(1).MaxLines(1)
			})
		} else {
			ui.Row(c).FillWidth().Height(headH).Padding(0, 8, 0, 14).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.CommonThisPage()).FontSize(11).FontWeight(650).TextColor(cl.Muted).Grow(1)
				if a.iconButton(c, iconClose, locales.CloseThePanel()) {
					a.togglePanel()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(cl.Hairline)
		}
		scroll := ui.Scroll(c.Key("panel-scroll")).FillWidth().MaxHeight(maxH - headH - 2)
		pad := [4]float32{10, 14, 18, 14}
		if wave {
			scroll.Grow(1).MinHeight(0).MaxHeight(100000)
			pad = [4]float32{10, 20, 28, 20}
		}
		a.scrolled(c, "panel-scroll", nil, scroll, func() {
			ui.Column(c).FillWidth().Padding(pad[0], pad[1], pad[2], pad[3]).Gap(22).Children(func() {
				a.panelOutline(c, cl)
				a.panelTags(c, cl)
				a.panelLinks(c, cl, p)
				a.panelInfo(c, cl, p)
			})
		})
	})
}

// panelOnWave tells that the side panel is drawn over the wave, as the PS3's panel (sidePanel sets it as it draws).
var panelOnWave bool

// waveColors are cl as the side panel's words are over the wave: the PS3's white, fainter for what is less.
func waveColors(cl ryugo.Colors) ryugo.Colors {
	cl.Text, cl.Text2, cl.Muted = crossInk, crossInk.Alpha(0.86), crossInk.Alpha(0.55)
	cl.Fill, cl.Hairline = ui.RGBA(255, 255, 255, 0.06), ui.RGBA(255, 255, 255, 0.1)
	return cl
}

// panelTitle is a section's heading; over the wave, the PS3's: quiet words over a line of light.
func panelTitle(c *ui.Context, cl ryugo.Colors, s string) {
	if !panelOnWave {
		ui.Text(c, s).FontSize(11).FontWeight(650).TextColor(cl.Muted).Padding(0, 6, 2, 6)
		return
	}
	ui.Column(c).FillWidth().Gap(6).Padding(0, 6, 6, 6).Children(func() {
		ui.Text(c, sentenceCase(s)).FontSize(13).FontWeight(500).TextColor(cl.Muted)
		ui.Box(c).FillWidth().Height(1).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.28), At: 0}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
	})
}

// panelRow makes row, a line of the side panel that opens something, one the keys reach and press over the wave, lit
// with the bar of light as they reach it or the pointer is on it; else lit by the pointer alone.
func panelRow(c *ui.Context, cl ryugo.Colors, row ui.Element) {
	row.Focusable().FocusRing(false)
	if panelWantFocus {
		panelWantFocus = false
		row.Focus()
	}
	if !panelOnWave {
		if row.Hovered() || row.Focused() {
			row.Background(cl.Fill)
		}
		return
	}
	xmbFocusLit(c, "side-panel", row, row.Focused() || row.Hovered(), rad(7))
}

// panelChosen reports whether row, a line of the side panel, was clicked or pressed with Return/Space while focused.
func panelChosen(row ui.Element) bool {
	return row.Clicked() || row.Focused() && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace))
}

func (a *app) panelOutline(c *ui.Context, cl ryugo.Colors) {
	ui.Column(c.Key("panel-outline")).FillWidth().Gap(1).Children(func() {
		panelTitle(c, cl, locales.PanesContents())
		hs := a.outline()
		if len(hs) == 0 {
			ui.Text(c, locales.PanesThePageHasNo()).FontSize(12.5).TextColor(cl.Muted).Padding(2, 6).Wrap()
			return
		}
		least := 6
		for _, h := range hs {
			least = min(least, h.level)
		}
		for i, h := range hs {
			h := h
			row := ui.Row(c.Key("ol:"+strconv.Itoa(i))).FillWidth().Height(28).Padding(0, 6, 0, 6+float32(h.level-least)*12).AlignItems(ui.Center).
				Radius(7).Label(locales.PanesHeadingLabel(h.text)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			panelRow(c, cl, row)
			row.Children(func() {
				ui.Text(c, h.text).FontSize(13).FontWeight(map[bool]int{true: 620, false: 450}[h.level == least]).
					TextColor(map[bool]ui.Color{true: cl.Text, false: cl.Text2}[h.level == least]).MaxLines(1)
			})
			if panelChosen(row) {
				a.gotoPos(h.at)
			}
		}
	})
}

func (a *app) panelLinks(c *ui.Context, cl ryugo.Colors, p *Page) {
	links := a.linksTo(p, a.clock(), false)
	ui.Column(c.Key("panel-links")).FillWidth().Gap(1).Children(func() {
		panelTitle(c, cl, locales.PanesLinkedFrom())
		if len(links) == 0 {
			ui.Text(c, locales.PanesNothingLinksThisPage()).FontSize(12.5).TextColor(cl.Muted).Padding(2, 6).Wrap()
			return
		}
		for _, q := range links {
			q := q
			row := ui.Column(c.Key("pl:"+q.Dir)).FillWidth().Padding(5, 6).Radius(rad(7)).Label(locales.CommonLinkLabel(q.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			panelRow(c, cl, row)
			a.contextOn(row, func() []menuItem { return a.pageMenu(q, false) })
			row.Children(func() {
				ui.Text(c, q.Title).FontSize(13).TextColor(cl.Text).MaxLines(1)
				if segs := a.linkContext(q, p); len(segs) > 0 {
					ui.RichText(c, contextSpans(segs, 11.5, cl.Muted, cl.Text, cl.Accent.Alpha(0.18))...).MaxLines(3)
				} else {
					ui.Text(c, collDisplayName(q.Coll)).FontSize(11.5).TextColor(cl.Muted).MaxLines(1)
				}
			})
			if row.Focused() && (row.Shortcut(ui.Shift, ui.KeyEnter) || row.Shortcut(0, ui.KeyContextMenu)) {
				b := row.LayoutBounds()
				a.showContext(b.X+14, b.Y+b.H, a.pageMenu(q, false))
			} else if panelChosen(row) {
				a.open(q)
			}
		}
	})
}

func (a *app) panelInfo(c *ui.Context, cl ryugo.Colors, p *Page) {
	words, chars := a.docStats()
	rows := [][2]string{
		{locales.PanesInfoCollection(), collDisplayName(p.Coll)},
		{locales.PanesInfoCreated(), shortDate(p.Created)},
		{locales.PanesInfoModified(), ago(p.Modified, a.clock())},
		{locales.PanesInfoWords(), strconv.Itoa(words)},
		{locales.PanesInfoChars(), strconv.Itoa(chars)},
		{locales.PanesInfoReading(), readingTime(words)},
	}
	if n := len(a.linksTo(p, a.clock(), false)); n > 0 {
		rows = append(rows, [2]string{locales.PanesInfoBacklinks(), strconv.Itoa(n)})
	}
	if n := len(p.Children); n > 0 {
		rows = append(rows, [2]string{locales.PanesInfoChildren(), strconv.Itoa(n)})
	}
	if p.Parent != nil {
		rows = append(rows, [2]string{locales.PanesInfoParent(), p.Parent.Title})
	}
	ui.Column(c.Key("panel-info")).FillWidth().Gap(1).Children(func() {
		panelTitle(c, cl, locales.PanesInfo())
		for _, r := range rows {
			if r[1] == "" {
				continue
			}
			line := ui.Row(c.Key("pi:"+r[0])).FillWidth().Padding(4, 6).Gap(10).AlignItems(ui.Center)
			size, value := float32(12.5), cl.Text2
			if panelOnWave { // the PS3's information: what it is faint at the left, its value white at the right, a faint line under
				size, value = 14, cl.Text
				panelRow(c, cl, line) // the keys go through what is told, as through the rest
				line.Label(r[0]+": "+r[1]).Padding(8, 6).DrawOver(func(p *ui.Painter, b ui.Rect) {
					p.Fill(ui.Rect{X: b.X, Y: b.Y + b.H - 1, W: b.W, H: 1}, cl.Hairline, 0)
				})
			}
			line.Children(func() {
				ui.Text(c, r[0]).FontSize(size).TextColor(cl.Muted).Shrink(0)
				ui.Text(c, r[1]).FontSize(size).TextColor(value).Grow(1).MaxLines(1).TextAlign(ui.End)
			})
		}
	})
}

// readingTime is how long the words take to read, at 200 a minute: a page of few words in seconds.
func readingTime(words int) string {
	if words == 0 {
		return ""
	}
	return duration(max(1, words*60/200)) // in the window's language: "3 min", "3 dk", "45 s"
}

// sentenceCase is s, written in capitals, as a sentence starts: its first letter a capital, the rest small, by the
// rules of the window's language ("İÇİNDEKİLER" is "İçindekiler", not a dotted "i̇çi̇ndeki̇ler").
func sentenceCase(s string) string {
	low, up := strings.ToLower, strings.ToUpper
	if lang == "tr" {
		low = func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
		up = func(s string) string { return strings.ToUpperSpecial(unicode.TurkishCase, s) }
	}
	s = low(s)
	_, n := utf8.DecodeRuneInString(s)
	return up(s[:n]) + s[n:]
}
