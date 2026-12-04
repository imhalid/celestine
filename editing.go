package main

import (
	"time"

	"github.com/imhalid/celestine/locales"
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
