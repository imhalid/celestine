package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The dialog of an update: "a new version is out" with its notes.

// restartApp starts the program again and quits this one.
func (a *app) restartApp() {
	a.flush()
	a.relaunch()
}

// updateView is the dialog of a new version, or of the notes of the one that was installed.
func (a *app) updateView(c *ui.Context) {
	cl := ryugo.From(c).Colors
	if a.updAuto && !a.updBusy.Load() {
		a.updAuto = false
		a.startUpdate()
	}
	if a.whatsNew() && !a.updOpen && !a.modal() {
		a.updNotes = true
		a.updOpen = true
	}
	if !a.updOpen {
		return
	}
	title, notes := locales.UpdateNewVersion(), ""
	if a.updRel != nil {
		title, notes = locales.UpdateVersionAvailable(shownVersion(a.updRel.Version)), a.updRel.Notes
	}
	if a.updNotes {
		title, notes = locales.UpdateWhatsNew(shownVersion(version)), a.settings.UpdateNotes
	}
	open := a.updOpen
	a.xmbDialog(c.Key("update"), &open, ryugo.DialogOptions{Title: title, Width: 560}, func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			if a.updRel != nil && !a.updNotes {
				ui.Text(c, releasedLine(a.updRel.Date)).FontSize(12.5).TextColor(cl.Muted)
			}
			if strings.TrimSpace(notes) != "" {
				a.scrolled(c, "upd-notes", nil, ui.Scroll(c.Key("upd-notes")).MaxHeight(240), func() {
					s := plainText(notes)
					a.textMenu(ui.Text(c, s).FontSize(13).TextColor(cl.Text2).Wrap().Selectable(), func() string { return s }, nil)
				})
			} else {
				ui.Text(c, locales.UpdateNoNotes()).FontSize(13).TextColor(cl.Muted)
			}
			if a.updErr != "" {
				ui.Text(c, a.updErr).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
			ui.Text(c, locales.UpdateSafety()).FontSize(12).TextColor(cl.Muted).Wrap()
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				switch {
				case a.updNotes:
					if xmbButton(c.Key("upd-ok"), locales.CommonOk(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Clicked() {
						open = false
					}
				case a.updState == updReady:
					if xmbButton(c.Key("upd-restart"), locales.UpdateRestart(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Clicked() {
						a.restartApp()
					}
					if xmbButton(c.Key("upd-later2"), locales.UpdateLater(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
						open = false
					}
				case a.updState == updDownloading:
					ui.Text(c, locales.UpdateDownloading()).FontSize(13).TextColor(cl.Muted)
				default:
					if xmbButton(c.Key("upd-skip"), locales.UpdateSkip(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() && a.updRel != nil {
						a.settings.UpdateSkip = a.updRel.Version
						a.saveSettings()
						open = false
					}
					if xmbButton(c.Key("upd-snooze"), locales.UpdateRemindLater(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
						a.settings.UpdateSnooze = a.clock().Add(72 * time.Hour).Unix()
						a.saveSettings()
						open = false
					}
					if xmbButton(c.Key("upd-now"), locales.UpdateUpdateNow(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Clicked() {
						a.startUpdate()
					}
				}
			})
		})
	})
	if !open {
		if a.updNotes {
			a.settings.UpdateSeen = version
			a.saveSettings()
			a.updNotes = false
		}
		a.updOpen = false
	}
}

// releasedLine is the line under the title of the dialog of a new version: when it came out, as the window writes a
// date, and the version in use.
func releasedLine(date string) string {
	if d, err := time.Parse("2006-01-02", date); err == nil {
		return locales.UpdateReleasedYouHave(shortDate(d), shownVersion(version))
	}
	return locales.UpdateYouHave(shownVersion(version))
}

// shownVersion is a version as a sentence says it, after "Version": its number, without the tag's "v".
func shownVersion(v string) string { return strings.TrimPrefix(v, "v") }
