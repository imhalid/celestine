package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The phone: the web version in a narrow window, as the Android app is (a WebView), laid out for a hand.
// A finger scrolls, taps and long-presses (web/touch.js); here the window is made for it:
//
//	the header      taller, with home, back, the title, and the page search and the commands at its right
//	one pane        no split view, no window of a pane's own, no floating side panel: there is no room
//	touch           rows and buttons a finger can hit; what shows under a pointer (a block's grip, the
//	                gutter) is not drawn; the status bar does not list keys
//	the screens     narrower margins; a setting's control under its name, not beside it; the sections of
//	                the settings a row of chips over them; the tour as wide as the screen
//
// It is the web build at under phoneMax DIPs wide; forcePhone makes any window a phone (the tests).

// phoneMax is the width under which a window in a browser is a phone's.
const phoneMax = 760

// phone reports whether the window of this frame is laid out for a phone. It is set as a frame starts
// (updatePhone): the layout helpers that have no app read it.
var phone bool

// updatePhone sets phone, and the sizes that follow it, for the frame.
func (a *app) updatePhone(c *ui.Context) {
	w, _ := c.Size()
	phone = a.forcePhone || (runtime.GOOS == "js" && w > 0 && w < phoneMax)
	rowH = 30
	if phone {
		rowH = 42
	}
}

// touchSize is a button's side: what a finger hits on a phone, a pointer's size elsewhere.
func touchSize(desk float32) float32 {
	if phone {
		return max(desk, 38)
	}
	return desk
}

// pageMargin is the room either side of a page or a screen: a phone's narrow.
func pageMargin() float32 {
	if phone {
		return 16
	}
	return 32
}

// phoneOff is why a command of the panes or the panel cannot run: a phone has one pane and no panel.
func phoneOff(a *app) string {
	if phone {
		return locales.CommonNotPhone()
	}
	return ""
}

// phoneHeader is the header's row on a phone: home, back, the title, the page search and the commands.
func (a *app) phoneHeader(c *ui.Context) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	if a.iconButton(c, iconHome, locales.CrossHome()) {
		a.goHome()
	}
	ui.Box(c.Key("phone-back")).Opacity(map[bool]float32{true: 1, false: 0.35}[a.canStep(-1)]).Children(func() {
		if a.iconButton(c, iconBack, locales.CommonBack()) {
			a.step(-1)
		}
	})
	if title := a.headerTitle(); title != "" {
		ui.Text(c, title).FontSize(15).FontWeight(620).TextColor(t.Text).MaxLines(1).Grow(1).MinWidth(0)
	} else {
		ui.Box(c).Grow(1)
	}
	_ = cl
	if a.iconButton(c, iconSearch, locales.CommonFindPage()) {
		a.openPalette()
	}
	if a.iconButton(c, iconMore, locales.CommonCommands()) {
		a.openCommands()
	}
}
