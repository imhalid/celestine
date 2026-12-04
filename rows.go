package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The small buttons and the chevrons the screens share, the field a row of the cross is renamed in, and what is left
// for after the view: what was the sidebar's before the cross took its place (#698). Motion
// follows mizan-go's rules: arrivals on a spring, sizes and places without a bounce past where they are going.

// barH is the height of the bar over a page, which its cover and its top keep clear of.
const barH = 24

// rowH is a row of a list: taller on a phone, for a finger (updatePhone).
var rowH float32 = 30

var (
	// springTurn turns a chevron: a little life.
	springTurn = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.12}}
	// springShift moves a block or an edge making room, settling without a wobble; springTilt tilts what is carried.
	springShift = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.06}}
	springTilt  = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond}}
	fadeQuick   = ui.Animation{Duration: 140 * time.Millisecond}
)

// sidePalette is the chevrons' colors, made once a frame (viewFrame) rather than mixed in OKLCH for each of them.
type sidePalette struct {
	accent         ui.Color
	chevRest       ui.Color
	chevActive     ui.Color
	revealHoverBg  ui.Color
	revealHoverRim ui.Color
	revealClear    ui.Color
}

func makeSidePalette(t *ui.Theme, accent ui.Color) sidePalette {
	p := sidePalette{
		accent:      accent,
		chevRest:    t.TextMuted.Alpha(0.75),
		chevActive:  ryugo.Mix(t.TextMuted, t.Text, 0.72),
		revealClear: accent.Alpha(0),
	}
	if t.Dark {
		p.revealHoverBg, p.revealHoverRim = accent.Alpha(0.18), accent.Alpha(0.22)
	} else {
		p.revealHoverBg, p.revealHoverRim = accent.Alpha(0.13), accent.Alpha(0.18)
	}
	return p
}

// startRename turns item's row into a field holding its name.
func (a *app) startRename(item any, name string) {
	if p, ok := item.(*Page); ok && p.Coll.Journal { // a day is titled by the journal's format
		return
	}
	a.renaming, a.renameText, a.renameFocused = item, name, false
}

// renameField is the field of a row being renamed: Enter or leaving it
// keeps the new name, Escape the old one.
func (a *app) renameField(c *ui.Context) {
	in := a.fieldMenu(ryugo.Input(c, &a.renameText, ryugo.InputOptions{Label: locales.SidebarNewName(), Size: ryugo.Sm}), &a.renameText, fieldOpts{oneLine: true}).Grow(1).AutoFocus()
	switch {
	case in.Shortcut(0, ui.KeyEscape):
		a.renaming = nil
	case in.Submitted():
		a.commitRename()
	case in.Focused():
		a.renameFocused = true
	case a.renameFocused: // the focus went elsewhere
		a.commitRename()
	}
}

func (a *app) commitRename() {
	name := strings.TrimSpace(a.renameText)
	item := a.renaming
	a.renaming = nil
	if name == "" {
		return
	}
	var err error
	switch x := item.(type) {
	case *Page:
		from := x.Title
		if err = x.SetTitle(name); err == nil {
			a.later(func() { a.relinkRenamed(x, from, false) }) // its links follow (relink.go)
			if x == a.pane().page {
				a.pane().title = name
			}
		}
	case *Collection:
		err = x.Rename(name)
		if x == a.pane().coll {
			a.pane().collName = collDisplayName(x)
		}
	}
	if err != nil {
		a.fail(err)
	}
}

// chevron opens and closes a row, turning a quarter on a spring; it keeps
// its room when there is nothing below the row.
func (a *app) chevron(c *ui.Context, has, open, active bool) bool {
	p := &a.sidePal
	b := ui.Box(c).Width(16).Height(16).Radius(rad(5)).AlignItems(ui.Center).Justify(ui.Center).
		Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
	turn := float32(0)
	if open {
		turn = 90
	}
	angle := b.AnimateTo("turn", turn, springTurn)
	ink := p.chevRest
	if active {
		ink = p.chevActive
	}
	if has {
		b.Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(p.revealHoverBg).Border(1, p.revealHoverRim)
			ink = p.accent
		} else {
			b.Background(p.revealClear).Border(1, p.revealClear)
		}
	}
	b.Children(func() {
		if has {
			ui.Icon(c, iconChevron).Width(13).Height(13).TextColor(ink).Rotate(angle)
		}
	})
	return has && b.Clicked()
}

// iconButton is a small square button of an icon, named for assistive technology.
func (a *app) iconButton(c *ui.Context, glyph *ui.SVG, label string) bool {
	t := c.Theme()
	b := ui.Box(c).Width(touchSize(26)).Height(touchSize(26)).Radius(rad(7)).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
	if !phone { // a finger has no hover to show a tooltip with
		ryugo.Tooltip(c, b, label)
	}
	ink := t.TextMuted
	if b.Hovered() {
		b.Background(t.SurfaceHover)
		ink = t.Text
	} else {
		b.Background(t.SurfaceHover.Alpha(0))
	}
	b.Children(func() { ui.Icon(c, glyph).Width(17).Height(17).TextColor(ink) })
	return b.Clicked()
}

// barBtn is the height of a button in the top bar, and barBtnW its width; barGlyph is its icon's size, as large
// as the toolbar icons of macOS's own apps beside the window's buttons. barLead is the room left after those
// buttons before the first of ours, as those apps leave it: closer, the two rows read as one.
const (
	barBtn   = 28
	barBtnW  = 30
	barGlyph = 19
	barLead  = 10 // #458
)

// barIcon is an icon button of the top bar: small, as the bar is.
func (a *app) barIcon(c *ui.Context, glyph *ui.SVG, label string) bool {
	label = msg(label) // its tip, in the window's language
	t := c.Theme()
	b := ui.Box(c).Width(barBtnW).Height(barBtn).Radius(rad(6)).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
	ryugo.Tooltip(c, b, label)
	ink := t.TextMuted
	if b.Hovered() {
		b.Background(t.SurfaceHover)
		ink = t.Text
	} else {
		b.Background(t.SurfaceHover.Alpha(0))
	}
	b.Children(func() { ui.Icon(c, glyph).Width(barGlyph).Height(barGlyph).TextColor(ink) })
	return b.Clicked()
}

// later has fn done once the view is built: what changes the lists the view is made from is not done while it is
// being made from them.
func (a *app) later(fn func()) { a.afterView = append(a.afterView, fn) }

// runLater does what was left for after the view.
func (a *app) runLater() {
	fns := a.afterView
	a.afterView = nil
	for _, fn := range fns {
		fn()
	}
}

// abs32 is the size of v, whatever its sign.
func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// b2f is 1 for true and 0 for false, a target to animate toward.
func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
