package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// Backspace trashes what the keys are on, asking first (#703, #704): the first press shows "Are you sure?" beside
// it, with the key that answers, and a second trashes it; moving on lets it be. A gamepad has no pointer to reach a
// menu's last line with, and a key that trashes at once would be one slip away from losing a page.

// askTrash is a press of Backspace on the thing key names: the question, or, asked already, trash.
func (a *app) askTrash(key string, trash func()) {
	if a.trashAsk == key {
		a.trashAsk = ""
		trash()
		return
	}
	a.trashAsk = key
	a.sound(cross.CueLimit)
}

// trashAskLabel is the question beside what Backspace would trash: reddish words glowing, and the key's prompt.
func trashAskLabel(c *ui.Context, size float32) {
	ui.Row(c.Key("trash-ask")).Gap(8).AlignItems(ui.Center).Shrink(0).Transition(rowEnter).
		Role(ui.RoleAlert).Label(locales.TrashAreYouSure()).Children(func() {
		ui.Text(c, locales.TrashAreYouSure()).FontSize(size).FontWeight(560).TextColor(ui.RGB(255, 168, 172)).NoWrap().
			TextShadow(0, 0, 8, lateRed.Alpha(0.75))
		keyPrompt(c, "⌫")
	})
}
