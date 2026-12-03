package main

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// How the text is set and kept, as the settings say (Ayarlar ▸ Editör): the room between paragraphs,
// the first line's indent, when it is saved, and the white space shown.

const (
	defaultParaGap = 0.55 // ems between two paragraphs
	defaultSaveAt  = 0.7  // seconds from the last edit to the save
	minFont        = 12
	maxFont        = 28
)

// saveAfter is how long the text is still before it is saved, when it is saved by itself.
func (a *app) saveAfter() time.Duration {
	if s := a.settings.SaveAfter; s >= 0.2 && s <= 30 {
		return time.Duration(s * float64(time.Second))
	}
	return time.Duration(defaultSaveAt * float64(time.Second))
}

// paraGap is the room between two paragraphs, in ems.
func (a *app) paraGap() float32 {
	if g := a.settings.ParaGap; g != nil && *g >= 0 && *g <= 2 {
		return float32(*g)
	}
	return defaultParaGap
}

// setFontSize puts the text's size at s, as far as it can go, and keeps it.
func (a *app) setFontSize(s float64) {
	s = min(max(s, minFont), maxFont)
	a.settings.FontSize = s
	a.saveSettingsSoon()
}

// stepFont makes the text bigger by d.
func (a *app) stepFont(d float64) { a.setFontSize(float64(a.fontSize()) + d) }

// resetFont puts the text back to its size.
func (a *app) resetFont() {
	a.settings.FontSize = 0
	a.saveSettingsSoon()
}

// saveNow writes the page, whether it saves by itself or not.
func (a *app) saveNow() {
	pn := a.pane()
	if pn.page != nil && pn.doc != nil && pn.dirty {
		a.save()
	}
}

// savedAt is the time of the last save, shown in the status bar.
func (a *app) savedText() string {
	pn := a.pane()
	switch {
	case a.saveErr != "":
		return locales.EditorCouldNotSave(a.saveErr)
	case pn.dirty && a.settings.NoAutoSave:
		return locales.EditorNotSaved()
	case pn.dirty:
		return locales.EditorSaving()
	case !a.savedAt.IsZero():
		return locales.EditorSavedAt(clockTime(a.savedAt))
	}
	return locales.EditorSaved()
}

// whiteMarks reports whether any white space is shown.
func (a *app) whiteMarks() bool {
	s := &a.settings
	return s.ShowSpaces || s.ShowTabs || s.ShowBreaks
}

// maxMarked is the longest paragraph that is marked: a line of a megabyte is not laid out for a dot.
const maxMarked = 4000

// settingsText is the editor's settings of how the text is set and kept: the room between paragraphs,
// when the page is saved, and the white space shown.
func (a *app) settingsText(c *ui.Context) {
	gap := float64(a.paraGap())
	settingGroup(c, "set-space",
		func() {
			settingRow(c, locales.CommonParagraphSpacing(), locales.EditorTheRoomBetweenTwo(), func() {
				ui.Box(c).Width(260).Children(func() {
					ryugo.Slider(c.Key("set-gap"), &gap, 0, 1.5, ryugo.SliderOptions{Label: locales.CommonParagraphSpacing(), Step: 0.05, Format: func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) + " em" }})
				})
			})
		})
	if g := float32(gap); g != a.paraGap() {
		v := gap
		a.settings.ParaGap = &v
		a.saveSettingsSoon()
	}

	auto := !a.settings.NoAutoSave
	after := a.saveAfter().Seconds()
	settingGroup(c, "set-save",
		func() {
			settingRow(c, locales.CommonAutosave(), locales.EditorWhenOffPageSaved(), func() {
				ryugo.Switch(c.Key("set-autosave"), &auto, ryugo.SwitchOptions{}).Label(locales.CommonAutosave())
			})
		},
		func() {
			if !auto {
				ui.Text(c, locales.EditorSavingByHandUnsaved()).FontSize(ryugo.FsSm).TextColor(ryugo.From(c).Colors.Muted)
				return
			}
			settingRow(c, locales.CommonSaveDelay(), locales.EditorItSavedThisLong(), func() {
				ui.Box(c).Width(260).Children(func() {
					ryugo.Slider(c.Key("set-after"), &after, 0.5, 10, ryugo.SliderOptions{Label: locales.CommonSaveDelay(), Step: 0.5, Format: func(v float64) string { return locales.DatesSeconds(strconv.FormatFloat(v, 'f', 1, 64)) }})
				})
			})
		})
	if auto != !a.settings.NoAutoSave {
		a.settings.NoAutoSave = !auto
		a.saveSettings()
	}
	if after != a.saveAfter().Seconds() {
		a.settings.SaveAfter = after
		a.saveSettingsSoon()
	}

	tabs := float64(a.settings.TabSpaces)
	lite := a.settings.NoCaretFX
	settingGroup(c, "set-focus",
		func() {
			settingRow(c, locales.CommonTabWidth(), locales.EditorHowManySpacesTab(), func() {
				ui.Box(c).Width(260).Children(func() {
					ryugo.Slider(c.Key("set-tabs"), &tabs, 0, 8, ryugo.SliderOptions{Label: locales.CommonTabWidth(), Step: 1, Format: func(v float64) string {
						if v == 0 {
							return locales.EditorTab()
						}
						return locales.EditorSpacesN(int(v))
					}})
				})
			})
		},
		func() {
			settingRow(c, locales.CommonLightMode(), locales.EditorAPlainLineDrawn(), func() { ryugo.Switch(c.Key("set-lite"), &lite, ryugo.SwitchOptions{}).Label(locales.CommonLightMode()) })
		})
	if int(tabs) != a.settings.TabSpaces {
		a.settings.TabSpaces = int(tabs)
		a.saveSettingsSoon()
	}
	if lite != a.settings.NoCaretFX {
		a.settings.NoCaretFX = lite
		a.saveSettings()
	}
	previews := !a.settings.NoLinkPreviews
	settingGroup(c, "set-link-previews", func() {
		settingRow(c, locales.SettingsLinkPreviews(), locales.SettingsLinkPreviewsHelp(), func() {
			ryugo.Switch(c.Key("set-link-previews-sw"), &previews, ryugo.SwitchOptions{}).Label(locales.SettingsLinkPreviews())
		})
	})
	if previews == a.settings.NoLinkPreviews {
		a.settings.NoLinkPreviews = !previews
		a.saveSettings()
	}
	if previews { // the site icons in the text, which only previews can have (#509)
		icons := !a.settings.NoLinkIcons
		settingGroup(c, "set-link-icons", func() {
			settingRow(c, locales.SettingsLinkIcons(), locales.SettingsLinkIconsHelp(), func() {
				ryugo.Switch(c.Key("set-link-icons-sw"), &icons, ryugo.SwitchOptions{}).Label(locales.SettingsLinkIcons())
			})
		})
		if icons == a.settings.NoLinkIcons {
			a.settings.NoLinkIcons = !icons
			a.saveSettings()
		}
	}
}

