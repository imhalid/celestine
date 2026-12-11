package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A page's text over the wave as the PS3 would have set it (#698): white words, the faint ones a white that lets the
// wave through rather than a gray, links a pale blue that reads on the dark blue, code on a plate of dark glass edged with
// light, a quotation's bar and a divider lines of light, a page's chip a plate of glass. Off the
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

// xmbBlockCard edges a block of code, a table or a callout in box, its plate of dark glass the editor's, with a line of
// light and a top specular highlight; a callout is tinted with its kind's color, a glowing bar of it along its left side.
func xmbBlockCard(p *ui.Painter, box ui.Rect, radius float32, tint ui.Color, callout bool) {
	if callout {
		p.Clip(box, radius, func() {
			p.FillGradient(box, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: tint.Alpha(0.14), At: 0}, {Color: tint.Alpha(0.06), At: 1}}}, 0)
			p.Fill(ui.Rect{X: box.X, Y: box.Y, W: 3, H: box.H}, tint.Alpha(0.9), 0)
			p.FillGradient(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: 1}, lightLine(0.32), 0)
		})
		p.Stroke(box, tint.Alpha(0.34), radius, 1)
		return
	}
	p.Clip(box, radius, func() {
		p.FillGradient(box, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.04), At: 0}, {Color: ui.RGBA(0, 0, 0, 0.14), At: 1}}}, 0)
		p.FillGradient(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: 1}, lightLine(0.38), 0)
	})
	p.Stroke(box, ui.RGBA(255, 255, 255, 0.15), radius, 1)
}

// xmbHeadingLine draws a subtle fading PS3 light filament beneath an H1 heading.
func xmbHeadingLine(p *ui.Painter, r ui.Rect, y float32) {
	p.FillGradient(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.28), At: 0},
		{Color: ui.RGBA(255, 255, 255, 0.12), At: 0.55},
		{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 0)
}

// xmbActiveRail draws a vertical fading filament of light beside the active paragraph in the editor.
func xmbActiveRail(p *ui.Painter, x, y, h float32) {
	if h < 4 {
		return
	}
	p.FillGradient(ui.Rect{X: x - 1, Y: y, W: 4, H: h}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0), At: 0},
		{Color: ui.RGBA(255, 255, 255, 0.16), At: 0.25},
		{Color: ui.RGBA(255, 255, 255, 0.16), At: 0.75},
		{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 2)
	p.FillGradient(ui.Rect{X: x, Y: y, W: 2, H: h}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0), At: 0},
		{Color: ui.RGBA(255, 255, 255, 0.65), At: 0.25},
		{Color: ui.RGBA(255, 255, 255, 0.65), At: 0.75},
		{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, 1)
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
