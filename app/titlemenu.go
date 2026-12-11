package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// A right click on the page's title opens the page's menu, the same as its row's on the cross (pageMenu); while
// the title is being edited, the title's text to cut, copy, paste or select comes first.

var (
	iconCut       = solidIcon(cutOut(`<circle cx="6.8" cy="17.3" r="3.3"/><circle cx="17.2" cy="17.3" r="3.3"/><path d="M8.6 14.8 16.6 4M15.4 14.8 7.4 4" fill="none" stroke="currentColor" stroke-width="2.25"/>`, `<circle cx="6.8" cy="17.3" r="1.3" fill="#000" stroke="none"/><circle cx="17.2" cy="17.3" r="1.3" fill="#000" stroke="none"/>`))
	iconPaste     = solidIcon(cutOut(`<rect x="4.5" y="4.5" width="15" height="17" rx="2.5"/>`, `<rect x="7.6" y="1" width="8.8" height="6.8" rx="2" fill="#000" stroke="none"/><path d="M8.5 12.5h7M8.5 16.5h4.5" stroke-width="1.8"/>`) + `<rect x="9.4" y="2.4" width="5.2" height="3.6" rx="1.2"/>`)
	iconSelectAll = icon(`<rect x="4.5" y="4.5" width="15" height="15" rx="2.5" stroke-dasharray="1.6 4"/><path d="M8.5 12h7"/>`)
)

// readClip is the clipboard's text: the tests' when they set one.
func (a *app) readClip() string {
	if a.clipRead != nil {
		return a.clipRead()
	}
	return mygo.Clipboard.ReadText()
}

// titleMenu gives the page's title (a text input, or the journal's text) the page's menu, and the input its text's
// lines while it is being edited.
func (a *app) titleMenu(pn *paneState, title ui.Element, p *Page, editable bool) {
	more := func() []menuItem { return a.pageMenu(p, false) }
	if !editable { // a day's title is not typed: only the page's menu
		a.popMenu(title, more)
		return
	}
	a.fieldMenu(title, &pn.title, fieldOpts{oneLine: true, editing: func() bool { return pn.titleFocused }, more: more, changed: func() {
		name := strings.TrimSpace(pn.title)
		if name == "" {
			name = locales.CommonUntitled()
		}
		a.titleTyped(pn, p, name)
	}})
}
