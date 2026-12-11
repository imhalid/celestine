package main

import (
	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"
)

var (
	iconSun  = solidIcon(`<circle cx="12" cy="12" r="4.6"/><path d="M12 2.8v1.6M12 19.6v1.6M2.8 12h1.6M19.6 12h1.6M5.5 5.5l1.1 1.1M17.4 17.4l1.1 1.1M18.5 5.5l-1.1 1.1M6.6 17.4l-1.1 1.1" fill="none" stroke="currentColor"/>`)
	iconMoon = solidIcon(`<path d="M19.5 14.2A7.8 7.8 0 0 1 9.8 4.5a7.8 7.8 0 1 0 9.7 9.7Z" stroke="currentColor" stroke-width="1"/>`)
)

// themeButton is the status bar's button between the light and the dark
// look: it shows the one it goes to.
func (a *app) themeButton(c *ui.Context) {
	dark := ryugo.From(c).Dark
	glyph, label := iconMoon, "switchToTheDarkTheme"
	if dark {
		glyph, label = iconSun, "switchToTheLightTheme"
	}
	if a.barButton(c, glyph, label) {
		a.settings.Theme = map[bool]int{true: 1, false: 2}[dark] // 1 light, 2 dark
		a.saveSettings()
	}
}
