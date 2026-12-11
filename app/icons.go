package main

import "github.com/egoist/mygo/ui"

// The app's icons: drawn here on a 24 grid, in the color of the text around them (ui.Icon takes it), as the PS3's
// glyphs are (#698): solid shapes, soft at their corners, what is inside them cut out of them, and the small ones of
// lines (a chevron, a cross, an arrow) bold, with round ends.

// icon is an icon of lines: strokes 2.25 wide with round ends and joins.
func icon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// solidIcon is an icon drawn solid: its shapes filled, and a line among them drawn with fill="none"
// stroke="currentColor", 2.25 wide with round ends unless it says otherwise.
func solidIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// cutOut is a solid icon's shape with holes cut out of it, through to what is behind the icon: the holes are
// drawn in a mask, lines 2 wide unless they say otherwise, and shapes with fill="#000" stroke="none". A hole may
// run past the shape's edge, to part it in two or to clear the way for a line drawn over it. One to an icon: its
// mask has one id.
func cutOut(shape, holes string) string {
	return `<mask id="cut"><rect x="-1" y="-1" width="26" height="26" fill="#fff"/><g fill="none" stroke="#000" stroke-width="2">` + holes + `</g></mask><g mask="url(#cut)">` + shape + `</g>`
}

var (
	iconChevron     = icon(`<path d="M9.5 6.5 15 12l-5.5 5.5"/>`)
	iconBack        = icon(`<path d="M14.5 6.5 9 12l5.5 5.5"/>`)
	iconChevronDown = icon(`<path d="M6.5 9.5 12 15l5.5-5.5"/>`)
	iconChevronUp   = icon(`<path d="M6.5 14.5 12 9l5.5 5.5"/>`)
	iconEdit        = solidIcon(`<path d="M4 20l1.2-4.6 8.2-8.2 3.4 3.4-8.2 8.2Z"/><path d="M14.6 6l1-1a1.4 1.4 0 0 1 2 0l1.4 1.4a1.4 1.4 0 0 1 0 2l-1 1Z"/>`)
	iconFold        = icon(`<path d="m14 7-5 5 5 5M19 5v14"/>`)
	iconCalendar    = solidIcon(cutOut(`<rect x="3" y="4.5" width="18" height="16.5" rx="3"/>`, `<rect x="5" y="1" width="6" height="8.2" rx="3" fill="#000" stroke="none"/><rect x="13" y="1" width="6" height="8.2" rx="3" fill="#000" stroke="none"/><rect x="5.9" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="10.6" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="15.3" y="11.2" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="5.9" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="10.6" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/><rect x="15.3" y="15.6" width="2.8" height="2.8" rx=".7" fill="#000" stroke="none"/>`) + `<rect x="6.6" y="2.5" width="2.8" height="5" rx="1.4"/><rect x="14.6" y="2.5" width="2.8" height="5" rx="1.4"/>`)
	iconClose       = icon(`<path d="M7 7l10 10M17 7 7 17"/>`)
	iconPlus        = icon(`<path d="M12 6v12M6 12h12"/>`)
	iconPage        = solidIcon(cutOut(`<path d="M6.5 2.5h6v5a2.5 2.5 0 0 0 2.5 2.5h4.5v9.5a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2v-15a2 2 0 0 1 2-2Z"/><path d="M14.5 3.2l4.3 4.3h-3.3a1 1 0 0 1-1-1Z"/>`, `<path d="M8 14h8M8 17.5h5"/>`))
	iconStack       = solidIcon(`<path d="M12 3l8.5 4.5L12 12 3.5 7.5Z" stroke="currentColor" stroke-width="1.2"/><path d="M3.5 11.5 12 16l8.5-4.5M3.5 15.5 12 20l8.5-4.5" fill="none" stroke="currentColor"/>`)
	iconSidebar     = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<rect x="10" y="6.2" width="9.3" height="11.6" rx="1.2" fill="#000" stroke="none"/>`))
	iconSignOut     = icon(`<path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4"/><path d="M10 8l-4 4 4 4M6 12h10"/>`)
	iconTrash       = solidIcon(cutOut(`<rect x="3.5" y="5" width="17" height="2.6" rx="1.3"/><path d="M9.5 5V4a1.5 1.5 0 0 1 1.5-1.5h2A1.5 1.5 0 0 1 14.5 4v1Z"/><path d="M5.6 9.5h12.8l-.9 10a2 2 0 0 1-2 1.8H8.5a2 2 0 0 1-2-1.8Z"/>`, `<path d="M10 12.5v5.5M14 12.5v5.5" stroke-width="1.8"/>`))
	iconRestore     = icon(`<path d="M4.5 12a7.5 7.5 0 1 0 2.2-5.3L4.5 9"/><path d="M4.5 4.5V9H9"/>`)
	iconSettings    = solidIcon(cutOut(`<path d="M9.76 5.47 10.17 2.98 13.83 2.98 14.24 5.47 15.03 5.8 17.08 4.33 19.67 6.92 18.2 8.97 18.53 9.76 21.02 10.17 21.02 13.83 18.53 14.24 18.2 15.03 19.67 17.08 17.08 19.67 15.03 18.2 14.24 18.53 13.83 21.02 10.17 21.02 9.76 18.53 8.97 18.2 6.92 19.67 4.33 17.08 5.8 15.03 5.47 14.24 2.98 13.83 2.98 10.17 5.47 9.76 5.8 8.97 4.33 6.92 6.92 4.33 8.97 5.8Z" stroke="currentColor" stroke-width="1"/>`, `<circle cx="12" cy="12" r="3.1" fill="#000" stroke="none"/>`))
	iconBoard       = solidIcon(`<rect x="3.5" y="4" width="4.6" height="16" rx="1.6"/><rect x="9.7" y="4" width="4.6" height="10" rx="1.6"/><rect x="15.9" y="4" width="4.6" height="13" rx="1.6"/>`)
	iconCheck       = icon(`<path d="m5.5 12.5 4.2 4.2 8.8-9.4"/>`)
	iconImage       = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<circle cx="8.5" cy="9.3" r="2" fill="#000" stroke="none"/><path d="M4.8 17.6 9.2 13l3 3.1 2.6-2.6 4.6 4.1Z" fill="#000" stroke="#000" stroke-width="1"/>`))
	iconTag         = solidIcon(cutOut(`<path d="M11.2 3H19a2 2 0 0 1 2 2v7.8a2 2 0 0 1-.6 1.4L13.6 21a2 2 0 0 1-2.8 0L3 13.2a2 2 0 0 1 0-2.8l6.8-6.8A2 2 0 0 1 11.2 3Z"/>`, `<circle cx="16.4" cy="7.6" r="1.9" fill="#000" stroke="none"/>`))
	iconTask        = solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/>`, `<path d="m8 12.2 2.8 2.8 5.4-5.8" stroke-width="2.4"/>`))
	iconSearch      = solidIcon(`<circle cx="10.5" cy="10.5" r="5.8" fill="none" stroke="currentColor" stroke-width="2.8"/><path d="m15.4 15.4 4.8 4.8" fill="none" stroke="currentColor" stroke-width="3.2"/>`)
	iconCopy        = solidIcon(`<path d="M5.5 3h8A2.5 2.5 0 0 1 16 5.5v.7h-5.5a4.3 4.3 0 0 0-4.3 4.3V16h-.7A2.5 2.5 0 0 1 3 13.5v-8A2.5 2.5 0 0 1 5.5 3Z"/><rect x="8" y="8" width="13" height="13" rx="2.5"/>`)
	iconFilter      = solidIcon(`<path d="M4.6 4.5h14.8a1 1 0 0 1 .8 1.6L14.3 13v5.3a1 1 0 0 1-.6.9l-2.6 1.2a.8.8 0 0 1-1.1-.7V13L3.8 6.1a1 1 0 0 1 .8-1.6Z"/>`)
	iconFolder      = solidIcon(cutOut(`<path d="M2.5 6.5a2 2 0 0 1 2-2h4.6a2 2 0 0 1 1.5.7L12.2 7h7.3a2 2 0 0 1 2 2v9.5a2 2 0 0 1-2 2h-15a2 2 0 0 1-2-2Z"/>`, `<path d="M1 10.2h22" stroke-width="1.8"/>`))
	iconFile        = solidIcon(`<path d="M6.5 2.5h6v5a2.5 2.5 0 0 0 2.5 2.5h4.5v9.5a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2v-15a2 2 0 0 1 2-2Z"/><path d="M14.5 3.2l4.3 4.3h-3.3a1 1 0 0 1-1-1Z"/>`)
	iconUser        = solidIcon(`<circle cx="12" cy="7.6" r="4.3"/><path d="M3.8 20.2c0-4 3.7-6.6 8.2-6.6s8.2 2.6 8.2 6.6a1.2 1.2 0 0 1-1.2 1.2H5a1.2 1.2 0 0 1-1.2-1.2Z"/>`)
	iconDevice      = solidIcon(`<rect x="4" y="4.5" width="16" height="11" rx="2"/><rect x="2" y="17.3" width="20" height="2.4" rx="1.2"/>`)
)
