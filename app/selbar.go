package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The field that asks for a link's address over the text selected: ⌘K opens it, and a link's card's Edit (#495,
// #509). The editor has no toolbar over a selection (#707): its formats are its keys (⌘B, ⌘I, ⌘U, ⇧⌘X, ⌘E), its
// menu and the palette's. The field is the app's design of its menus, and once the typing rests on a web address it
// shows that page.

type selBar struct {
	link    bool   // asking for a link's address
	url     string // what was typed
	linkSel [2]int // what the link is for
	// what was typed as the last frame had it, and since when: the page is asked for once the typing rests (#495)
	urlWas string
	urlAt  time.Time
	// the link just set, and when, for its text's flourish (linkfx.go, #509)
	wonSel [2]int
	wonAt  time.Time
}

// linkTypeRest is how long the address typed rests before its page is asked for.
const linkTypeRest = 350 * time.Millisecond

var (
	iconBold = icon(`<path d="M8 5h5a3.2 3.2 0 0 1 0 6.4H8zM8 11.4h5.8a3.3 3.3 0 0 1 0 6.6H8z"/>`)
	iconLink = icon(`<path d="M10 14a3.5 3.5 0 0 0 5 0l3-3a3.5 3.5 0 0 0-5-5l-1 1M14 10a3.5 3.5 0 0 0-5 0l-3 3a3.5 3.5 0 0 0 5 5l1-1"/>`)
)

// selectionHere reports whether pn's editor has the focus and text selected in it, outside a code block, which a
// link can be asked for.
func (a *app) selectionHere(pn *paneState) bool {
	if pn.doc == nil || a.noPage() || pn.page == nil || a.pageLocked(pn.page) || !pn.focused {
		return false
	}
	anchor, caret := pn.doc.Selection()
	s, e := min(anchor, caret), max(anchor, caret)
	t := pn.doc.Text()
	return s != e && !t.ParagraphStyleAt(s).CodeBlock && strings.TrimSpace(t.Slice(s, e).String()) != ""
}

// linkKey is ⌘K: over a selection in the editor it asks for the selection's link, the one there in the field to
// be changed, which emptied takes it away (#509); elsewhere it opens the palette.
func (a *app) linkKey() {
	pn := a.pane()
	if !a.selectionHere(pn) || a.slash.open {
		a.openPalette()
		return
	}
	anchor, caret := pn.doc.Selection()
	b := &pn.sel
	b.link, b.url, b.linkSel = true, pn.doc.Formatting().Link, [2]int{min(anchor, caret), max(anchor, caret)}
	if a.invalidate != nil {
		a.invalidate()
	}
}

// selectionBar draws the field asking for a link over the selection, while it is asked for.
func (a *app) selectionBar(c *ui.Context) {
	b := &a.pane().sel
	if !b.link || a.pane().doc == nil || a.noPage() || a.pane().page == nil || a.pageLocked(a.pane().page) || a.slash.open || a.ctx.open || a.pane().grip.menu || a.dateEdit.open || a.modal() {
		b.link = false
		return
	}
	anchor, caret := a.pane().doc.Selection()
	s, e := min(anchor, caret), max(anchor, caret)
	if [2]int{s, e} != b.linkSel || s == e {
		b.link = false
		return
	}
	// where: over the start of the selection, under it when there is no room above
	cb, ok := a.locateRune(a.pane(), s, a.pane().editorR.W)
	if !ok {
		return
	}
	x, y := a.pane().editorR.X+cb.r.X, a.pane().editorR.Y+cb.r.Y
	ww, _ := c.Size()
	w := min(340, ww-16) // as wide as the room: never past the window
	h := float32(38)
	full := h // the field with the preview of the link typed, under it
	var page *linkInfo
	address := strings.TrimSpace(b.url)
	if b.url != b.urlWas {
		b.urlWas, b.urlAt = b.url, c.Now()
	}
	if rest := linkTypeRest - c.Now().Sub(b.urlAt); rest > 0 {
		c.After(rest)
	} else if host := linkHost(address); strings.Contains(host, ".") {
		page = a.linkPage(address, true)
	}
	if page != nil {
		full += 1 + linkPreviewH(page, w)
	}
	left := max(8, min(x-8, ww-w-8))
	top := y - full - 10
	if top < a.pane().scrollR.Y+a.pane().barInset+4 {
		top = y + cb.r.H + 10
	}
	ui.Overlay(c, func() { a.linkField(c, b, page, address, left, top, w, h) })
}

// linkField is the field asking for a link's address (#495), in the look of the app's menus, a key cap that says ↵
// sets it, and under it, once the typing rests on a web address, its page's picture, title and icon as they come,
// the picture as large as the hover's card has it (#509).
func (a *app) linkField(c *ui.Context, b *selBar, page *linkInfo, address string, left, top, w, h float32) {
	tth := ryugo.From(c)
	cl := tth.Colors
	box := ui.Column(c.Key("selbar")).Absolute().Left(left).Top(top).Width(w).Clip().
		Label(locales.SelectionLinkCard()).KeepFocus().Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Size: true})
	if a.onWave() { // the PS3's glass (#698)
		xmbPanel(box)
	} else {
		box.Radius(tth.R(ryugo.RadiusControl)+2).Background(cl.Card).Border(1, cl.Hairline)
		tth.Shadows.ShadowPop.Apply(box)
	}
	box.Children(func() {
		ui.Row(c.Key("selbar-link")).Height(h).Padding(0, 8, 0, 12).Gap(9).AlignItems(ui.Center).Children(func() {
			if page != nil && !page.done { // its page on the way: the PS3's ring
				ink := cl.Muted
				if a.onWave() {
					ink = crossInk
				}
				loadingRing(c.Key("selbar-link-ring"), 15, ink).Transition(ringIn)
			} else {
				ui.Box(c.Key("selbar-link-icon")).Width(15).Height(15).Draw(func(p *ui.Painter, r ui.Rect) {
					if webLink(address) && page != nil {
						a.drawLinkIcon(p, r, address, cl.Muted)
						return
					}
					p.Icon(iconLink, r, cl.Muted)
				})
			}
			field := ui.TextInputBase(c.Key("selbar-url"), &b.url).Grow(1).MinWidth(0).FontSize(13.5).TextColor(cl.Text).
				Placeholder(locales.SelectionPasteAddress()).PlaceholderColor(cl.Muted).FocusRing(false).Label(locales.SelectionLinkAddress())
			a.ps3Field(field, b.url, caretLook{size: 13.5})
			in := a.fieldMenu(field, &b.url, fieldOpts{oneLine: true}).AutoFocus()
			if address != "" { // the key that sets it
				ui.Box(c.Key("selbar-enter")).Height(20).Padding(0, 6).Radius(rad(5)).Background(cl.Fill).Border(1, cl.Hairline).
					AlignItems(ui.Center).Justify(ui.Center).Transition(rowEnter).Children(func() {
					ui.Text(c, "↵").FontSize(12).TextColor(cl.Text2)
				})
			}
			switch {
			case in.Shortcut(0, ui.KeyEscape):
				b.link = false
				a.pane().refocus = true
			case in.Submitted():
				a.pane().doc.SetSelection(b.linkSel[0], b.linkSel[1])
				a.pane().doc.SetLink(address)
				if address != "" {
					b.wonSel, b.wonAt = b.linkSel, c.Now()
				}
				b.link = false
				a.pane().refocus = true
			}
		})
		if page != nil {
			ui.Box(c.Key("selbar-link-line")).Height(1).Background(cl.Hairline)
			ui.Column(c.Key("selbar-link-page")).Transition(rowEnter).Children(func() {
				a.linkPreview(c, address, page, w)
			})
		}
	})
}
