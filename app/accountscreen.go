package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The account, a screen of its own over the wave, as the PS3's account was (#698), made for the keys and a gamepad
// (#700): one column in the middle of the window, the account's picture large and blooming over its name and who is
// signed in, and under it what is done with it. Signed out that is the sign-in alone, its two ways tabs that ← and →
// switch; signed in, the sync's settings, rows of white words parted by lines of light (settingGroup). ↓ and ↑ go
// down the column in order (xmbNav), and Escape goes back to the cross.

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

// acctSignedOut tells that the account's screen is the sign-in: no account, and no sync of a folder or a server of
// one's own, whose settings it shows instead so that it can be turned off.
func (a *app) acctSignedOut() bool {
	return a.settings.AccountUser == "" && a.settings.SyncMode == ""
}

// accountScreen is the account's screen: its head and what is done with the account under it, in one column that
// scrolls, its controls gone through with ↓ and ↑ from the first as the screen comes.
func (a *app) accountScreen(c *ui.Context, pn *paneState) {
	root := ui.Column(c.Key("account-screen"))
	entered := ui.Local(root, "entered", func() bool { return false })
	out := a.acctSignedOut()
	// signing in or out changes what the screen holds: it comes anew, its first control taking the keys, as the
	// control that had them (the sign-in's button, Sign out) is gone and a gamepad has no pointer to go on with
	wasOut := ui.Local(root, "out", func() bool { return out })
	fresh := !*entered || *wasOut != out
	*wasOut = out
	if pn == a.pane() {
		xmbNavBegin(c, root, fresh, a.navSound)
		defer xmbNavEnd(c)
		xmbNavEntry(c)
	}
	*entered = true
	root.Fill().Children(func() {
		a.scrolledPane(c, pn, "account-scroll", nil, ui.Scroll(c.Key("account-scroll")).Grow(1).MinHeight(0), func() {
			body := func() {
				w := float32(620)
				if out {
					w = acctFormW
				}
				ui.Column(c.Key("account-body")).FillWidth().MaxWidth(w).AlignSelf(ui.Center).Gap(28).
					Padding(map[bool]float32{true: 56, false: 28}[out], 4, 64, 4).TextColor(crossInk).Children(func() {
					a.accountHead(c)
					if out {
						a.acctForm(c)
						return
					}
					settingCtlW = accountCtlW // the controls in one column, their buttons as wide as it (settingRowIn)
					defer func() { settingCtlW = 0 }()
					ui.Column(c).FillWidth().Gap(18).Children(func() {
						a.settingsSync(c)
						if a.settings.AccountUser != "" && a.settings.SyncToken != "" {
							a.acctManage(c)
						}
					})
				})
			}
			if ryugo.From(c).Dark {
				body()
			} else {
				ryugo.Scope(c, ryugo.Options{Mode: ryugo.Dark}).FillWidth().Children(body)
			}
		})
	})
}

// accountHead is the head of the account's screen: its picture, large and blooming, the word Account, and who is
// signed in, or that no one is.
func (a *app) accountHead(c *ui.Context) {
	who := a.settings.AccountUser
	if who == "" {
		who = locales.CrossSignedOut()
	}
	ui.Column(c.Key("account-head")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(84).Height(84).Margin(0, 0, 6, 0).Transition(acctIconFly()).Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).Blur(6).Opacity(0.7).PassThrough().Children(func() {
				ui.Icon(c, iconUser).Width(84).Height(84).TextColor(crossInk)
			})
			ui.Icon(c, iconUser).Width(84).Height(84).TextColor(crossInk)
		})
		ui.Text(c, locales.AccountAccount()).FontSize(28).FontWeight(500).TextColor(crossInk).
			TextShadow(0, 0, 6, crossBloom(1, 0.6)).Role(ui.RoleHeading).Level(1).Transition(acctFly())
		ui.Text(c, who).FontSize(13.5).TextColor(palFaint).MaxLines(1).TruncateMiddle()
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
