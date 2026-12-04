package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The account, a screen of its own over the wave, as the PS3's account was (#698): at its left the account's
// picture, large and blooming, its name and who is signed in; at its right what is set, rows of white words parted by
// lines of light (settingGroup), its buttons the PS3's boxes of glass. Escape goes back to the cross.

// openAccount shows the account's screen in the active pane, in the history as a screen is.
func (a *app) openAccount() {
	pn := a.pane()
	if pn.screen == screenAccount {
		return
	}
	a.flush()
	pn.show(screenAccount)
	a.visitIn(pn)
}

// accountScreen is the account's screen: the account at the left, what is set at the right, scrolling alone, its
// controls gone through with ↓ and ↑.
func (a *app) accountScreen(c *ui.Context, pn *paneState) {
	who := a.settings.AccountUser
	if who == "" {
		who = locales.CrossSignedOut()
	}
	// ↓ and ↑ go among what is set, as the PS3 went down its settings, from its first as the screen comes (xmbNav)
	root := ui.Row(c.Key("account-screen"))
	entered := ui.Local(root, "entered", func() bool { return false })
	if pn == a.pane() {
		xmbNavBegin(root, !*entered, a.navSound)
		defer xmbNavEnd(c)
		xmbNavEntry()
	}
	*entered = true
	root.Fill().MaxWidth(980).Gap(48).Padding(24, 8, 0, 8).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(220).Shrink(0).AlignSelf(ui.Start).Gap(10).AlignItems(ui.Center).Padding(24, 0, 0, 0).Children(func() {
			ui.Box(c).Width(96).Height(96).Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Blur(5).Opacity(0.7).PassThrough().Children(func() {
					ui.Icon(c, iconUser).Width(96).Height(96).TextColor(crossInk)
				})
				ui.Icon(c, iconUser).Width(96).Height(96).TextColor(crossInk)
			})
			ui.Text(c, locales.AccountAccount()).FontSize(26).FontWeight(500).TextColor(crossInk).
				TextShadow(0, 0, 6, crossBloom(1, 0.6)).Role(ui.RoleHeading).Level(1)
			ui.Text(c, who).FontSize(13).TextColor(palFaint).MaxLines(1).TruncateMiddle()
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.scrolledPane(c, pn, "account-scroll", nil, ui.Scroll(c.Key("account-scroll")).Grow(1).MinHeight(0), func() {
				body := func() {
					settingCtlW = accountCtlW // the controls in one column, their buttons as wide as it (settingRowIn)
					defer func() { settingCtlW = 0 }()
					ui.Column(c.Key("account-body")).FillWidth().MaxWidth(620).Gap(18).Padding(0, 4, 48, 0).
						TextColor(crossInk).Children(func() {
						// the settings' name over them, quiet and light, as the PS3 named a column of settings
						ui.Text(c, locales.Sync4()).FontSize(15).FontWeight(500).TextColor(palFaint).LetterSpacing(0.3).
							Padding(6, 0, 0, 0).Role(ui.RoleHeading).Level(2)
						a.settingsSync(c)
					})
				}
				if ryugo.From(c).Dark {
					body()
				} else {
					ryugo.Scope(c, ryugo.Options{Mode: ryugo.Dark}).FillWidth().Children(body)
				}
			})
		})
	})
}

// accountCtlW is the width of the column of the account's controls: each row's at the same place, its buttons
// filling it, so that they stand one under another as the PS3's did rather than ragged at the rows' ends.
const accountCtlW = 320

// navSound is the cross's sound of a move, or of its end when the keys went nowhere.
func (a *app) navSound(moved bool) {
	if moved {
		a.sound(cross.CueMove)
	} else {
		a.sound(cross.CueLimit)
	}
}
