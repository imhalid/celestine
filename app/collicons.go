package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// A collection's icon and color: chosen in its settings, shown on the
// cross, on its page and in the palette.

// collIcons are the icons a collection can have, in the picker's order.
var collIcons = []struct {
	Name  string
	Glyph *ui.SVG
}{
	{"", iconStack},
	{"book", solidIcon(`<path d="M5 5.5a2.7 2.7 0 0 1 2.7-2.7h10.8a1 1 0 0 1 1 1v13.4H7.7A2.7 2.7 0 0 0 5 19.9Z"/><path d="M7.7 19h11.8v1.2a1 1 0 0 1-1 1H7.7a1.1 1.1 0 0 1 0-2.2Z"/>`)},
	{"note", iconPage},
	{"folder", solidIcon(cutOut(`<path d="M2.5 6.5a2 2 0 0 1 2-2h4.6a2 2 0 0 1 1.5.7L12.2 7h7.3a2 2 0 0 1 2 2v9.5a2 2 0 0 1-2 2h-15a2 2 0 0 1-2-2Z"/>`, `<path d="M1 10.2h22" stroke-width="1.8"/>`))},
	{"check", solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/>`, `<path d="m8 12.2 2.8 2.8 5.4-5.8" stroke-width="2.4"/>`))},
	{"calendar", solidIcon(cutOut(`<rect x="3" y="4.5" width="18" height="16.5" rx="3"/>`, `<rect x="5" y="1" width="6" height="8.2" rx="3" fill="#000" stroke="none"/><rect x="13" y="1" width="6" height="8.2" rx="3" fill="#000" stroke="none"/><rect x="5.9" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="10.6" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="15.3" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="5.9" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="10.6" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="15.3" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/>`) + `<rect x="6.6" y="2.5" width="2.8" height="5" rx="1.4"/><rect x="14.6" y="2.5" width="2.8" height="5" rx="1.4"/>`)},
	{"star", solidIcon(`<path d="m12 3.6 2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8Z" stroke="currentColor" stroke-width="1.4"/>`)},
	{"heart", solidIcon(`<path d="M12 19.5s-7.5-4.6-7.5-10A4.1 4.1 0 0 1 12 7a4.1 4.1 0 0 1 7.5 2.5c0 5.4-7.5 10-7.5 10Z" stroke="currentColor" stroke-width="1.2"/>`)},
	{"flag", solidIcon(`<path d="M6 21V4.5" fill="none" stroke="currentColor" stroke-width="2.4"/><path d="M6 3.8h12.6a.8.8 0 0 1 .7 1.2L17.5 8.8l1.8 3.8a.8.8 0 0 1-.7 1.2H6Z"/>`)},
	{"bulb", solidIcon(`<path d="M12 2.5a6.3 6.3 0 0 0-3.8 11.3V15.5a.8.8 0 0 0 .8.8h6a.8.8 0 0 0 .8-.8v-1.7A6.3 6.3 0 0 0 12 2.5Z"/><rect x="9" y="17.8" width="6" height="1.8" rx=".9"/><rect x="10.2" y="20.4" width="3.6" height="1.6" rx=".8"/>`)},
	{"search", iconSearch},
	{"code", icon(`<path d="m9 8-4 4 4 4M15 8l4 4-4 4"/>`)},
	{"briefcase", solidIcon(cutOut(`<rect x="2.5" y="7" width="19" height="13" rx="2.5"/><path d="M8.8 7.5V5.5A1.5 1.5 0 0 1 10.3 4h3.4a1.5 1.5 0 0 1 1.5 1.5v2" fill="none" stroke="currentColor" stroke-width="2"/>`, `<path d="M1 12.6h22" stroke-width="1.6"/>`))},
	{"home", solidIcon(cutOut(`<path d="M3.6 10.6 11.3 4a1 1 0 0 1 1.4 0l7.7 6.6a1 1 0 0 1 .3.8v8.1a1.5 1.5 0 0 1-1.5 1.5H4.8a1.5 1.5 0 0 1-1.5-1.5v-8.1a1 1 0 0 1 .3-.8Z"/>`, `<rect x="9.8" y="14" width="4.4" height="8" rx="1.2" fill="#000" stroke="none"/>`))},
	{"people", solidIcon(`<circle cx="9" cy="8.2" r="3.6"/><path d="M2.5 19.5c0-3.6 2.9-5.8 6.5-5.8s6.5 2.2 6.5 5.8a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1Z"/><circle cx="17" cy="7.4" r="2.7"/><path d="M16.4 13.1c.4-.1.8-.1 1.2-.1 2.3 0 3.9 2.1 3.9 5v1.5a1 1 0 0 1-1 1h-2.8V18c0-1.9-.5-3.6-1.3-4.9Z"/>`)},
	{"music", solidIcon(`<path d="M8 5.6 19.8 3.2v3.3L8 8.9Z"/><path d="M9 7v11M18.8 4.5v11.1" fill="none" stroke="currentColor" stroke-width="2.2"/><ellipse cx="6.5" cy="18" rx="3" ry="2.6"/><ellipse cx="16.3" cy="15.6" rx="3" ry="2.6"/>`)},
	{"globe", solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M2 12h20M12 2.8c2.4 2.4 3.6 5.5 3.6 9.2s-1.2 6.8-3.6 9.2c-2.4-2.4-3.6-5.5-3.6-9.2s1.2-6.8 3.6-9.2Z" stroke-width="1.7"/>`))},
}

// collGlyph is the icon of collection c.
func collGlyph(c *Collection) *ui.SVG {
	for _, ic := range collIcons {
		if ic.Name == c.Icon {
			return ic.Glyph
		}
	}
	return iconStack
}

// collColors are the colors a collection can have: Ryugo's chart colors.
var collColors = []string{"", "c1", "c2", "c3", "c4", "c5", "c6", "c7", "c8"}

// colorOf is the color named name in Ryugo's tokens, and whether it is one.
func colorOf(t *ryugo.Tokens, name string) (ui.Color, bool) {
	cl := t.Colors
	switch name {
	case "c1":
		return cl.C1, true
	case "c2":
		return cl.C2, true
	case "c3":
		return cl.C3, true
	case "c4":
		return cl.C4, true
	case "c5":
		return cl.C5, true
	case "c6":
		return cl.C6, true
	case "c7":
		return cl.C7, true
	case "c8":
		return cl.C8, true
	}
	return ui.Color{}, false
}

// collTint is the color of collection c's icon: its own, else muted.
func collTint(c *ui.Context, coll *Collection) ui.Color {
	if col, ok := colorOf(ryugo.From(c), coll.Color); ok {
		return col
	}
	return c.Theme().TextMuted
}

// newPageLabel is "New page", or "New Recipe" when the collection's pages are called so, in the window's language.
func newPageLabel(c *Collection) string {
	if c == nil || c.PageNoun == "" {
		return locales.CommonNewPage()
	}
	return locales.CommonNewNoun(c.PageNoun)
}

// addToDayLabel is the calendar's button that makes a page on a day, by what the collection's pages are called.
func addToDayLabel(c *Collection) string {
	if c == nil || c.PageNoun == "" {
		return locales.CollectionAddPageThisDay()
	}
	return locales.CalendarAddNounToDay(c.PageNoun)
}

// pageNoun is what a page of c is called: "sayfa" unless it says.
func pageNoun(c *Collection) string {
	if c != nil && c.PageNoun != "" {
		return c.PageNoun
	}
	return msg("common_pages")
}
