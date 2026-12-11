package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// emptyState is what a view with nothing to show shows, as the PS3 told of an empty folder: its picture large and
// white, blooming, what is so in white words, what to do about it fainter, and, when there is one thing to do at
// once, a button of glass for it (action and run; none without).
func (a *app) emptyState(c *ui.Context, icon *ui.SVG, title, desc, action string, run func()) {
	ui.Column(c.Key("empty-state")).FillWidth().Gap(8).Padding(36, 20).AlignItems(ui.Center).Children(func() {
		if icon != nil {
			ui.Box(c).Size(48, 48).Margin(0, 0, 6, 0).Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Blur(4).Opacity(0.6).PassThrough().Children(func() {
					ui.Icon(c, icon).Width(48).Height(48).TextColor(crossInk)
				})
				ui.Icon(c, icon).Width(48).Height(48).TextColor(crossInk)
			})
		}
		if title != "" {
			xmbBloom(ui.Text(c, msg(title)).FontSize(17).FontWeight(500).TextColor(crossInk).TextAlign(ui.Center))
		}
		if desc != "" {
			ui.Text(c, msg(desc)).FontSize(13.5).TextColor(palFaint).Wrap().TextAlign(ui.Center).MaxWidth(340)
		}
		if run != nil {
			ui.Row(c).Margin(10, 0, 0, 0).Children(func() {
				if xmbButton(c.Key("empty-action"), action, ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
					run()
				}
			})
		}
		// a hint that teaches: the one key that leads to all the others
		ui.Text(c.Key("empty-hint"), locales.PagePCommandsKFind()).FontSize(12).TextColor(crossInk.Alpha(0.4)).Margin(4, 0, 0, 0)
	})
}
