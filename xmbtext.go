package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A page's text over the wave as the PS3 would have set it (#698): white words, the faint ones a white that lets the
// wave through rather than a gray, links a pale blue that reads on the dark blue, code on a plate of dark glass with a
// line of light along its top, a quotation's bar and a divider lines of light, a page's chip a plate of glass. Off the
// wave (a wallpaper behind the window) the text keeps the theme's colors.

// xmbTextTheme gives th, the editor's theme, the PS3's colors.
func xmbTextTheme(th *richtext.Theme) {
	th.Text, th.Muted = crossInk, crossInk.Alpha(0.45)
	th.Link = ui.RGB(156, 204, 255)
	th.Selection = ui.RGBA(255, 255, 255, 0.2)
	th.Code, th.CodeBackground = ui.RGB(232, 238, 252), ui.RGBA(255, 255, 255, 0.1)
	th.CodeBlockBackground, th.CodeBlockRadius = ui.RGBA(4, 7, 20, 0.5), 0.5
	th.Marker = crossInk.Alpha(0.55)
	th.Checkbox, th.Checkmark = ui.RGB(22, 170, 118), ui.RGB(255, 255, 255)
	th.QuoteBar, th.QuoteText, th.QuoteBarWidth = crossInk.Alpha(0.5), crossInk.Alpha(0.72), 2
	for i := range th.Headings {
		th.Headings[i].Color = crossInk
	}
}

// xmbCalloutNote is a callout's color for a note, an information and the kinds with no color of their own: the white
// of the PS3's light rather than a blue.
var xmbCalloutNote = crossInk

// xmbDivider draws a divider of the text, across r at y: a line of light, fading at its ends.
func xmbDivider(p *ui.Painter, r ui.Rect, y float32) {
	p.FillGradient(ui.Rect{X: r.X, Y: y - 0.5, W: r.W, H: 1}, lightLine(0.4), 0)
}

// xmbCodeTop draws the line of light along the top of a block of code whose first line's box starts at top, across
// r, as along the top of a panel of glass.
func xmbCodeTop(p *ui.Painter, r ui.Rect, top float32) {
	p.FillGradient(ui.Rect{X: r.X + 8, Y: top, W: r.W - 16, H: 1}, lightLine(0.32), 0)
}

// xmbChipLook is a chip's plate of glass in the text: a link to a page, filled and edged with light, lit under the
// pointer; its words are white.
func xmbChipLook(p *ui.Painter, r ui.Rect, hover bool) ui.Color {
	fill := ui.RGBA(255, 255, 255, 0.1)
	if hover {
		fill = ui.RGBA(255, 255, 255, 0.18)
	}
	p.Fill(r, fill, rad(r.H/2))
	p.Stroke(r, ui.RGBA(255, 255, 255, 0.24), rad(r.H/2), 1)
	return crossInk
}
