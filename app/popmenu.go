package main

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
)

// The context menus (ctxmenu.go) and a block's menu (blockui.go) are MyGo's menus drawn in the window: a thing's
// right-click menu is its own (PopoverMenu), and a menu the app opens from a button or a key is drawn from an anchor
// (PopoverMenuButton). Their keys, submenus, focus, placement inside the window and what assistive technology sees
// are MyGo's. The app keeps its lists as menuItems, as the / menu, which stays its own (menupanel.go: a field and a
// calendar inside it), has them; fillMenu writes them into a MyGo menu (#305).

// fillMenu writes items into m, in the window's language, and runs the one chosen; chosen is told of it first.
// A line with items of its own (into) is a submenu; a group other than the one before is a separator over it.
func fillMenu(m *ui.Menu, items []menuItem, chosen func()) {
	group := ""
	for i, it := range items {
		if it.back { // MyGo's submenus have their own way back
			continue
		}
		if it.group != group {
			if i > 0 {
				m.Separator()
			}
			group = it.group
		}
		if it.items != nil {
			sub := it.items
			mi := m.Submenu(msg(it.title), func(sm *ui.Menu) { fillMenu(sm, sub(), chosen) })
			mi.Icon(menuIcon(it.glyph, it.colored))
			continue
		}
		mi := m.Item(msg(it.title))
		if it.sub != "" {
			mi.Subtitle(msg(it.sub))
		}
		if it.hint != "" {
			mi.Trailing(it.hint)
		}
		if it.danger {
			mi.Danger()
		}
		if it.dot != nil {
			mi.Icon(menuIcon(iconDot, false)).IconColor(*it.dot)
		} else {
			mi.Icon(menuIcon(it.glyph, it.colored))
		}
		if mi.Chosen() && it.run != nil {
			chosen()
			it.run()
		}
	}
}

// iconDot is a group's dot in a menu, taking the group's color (IconColor).
var iconDot = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><rect x="7" y="7" width="10" height="10" rx="3.5"/></svg>`))

// menuIcons are the menu icons made of the app's glyphs, each made once.
var menuIcons sync.Map // *ui.SVG → ui.MenuIcon

// menuIcon is glyph as a menu item's icon, in the color of the item's text, or in its own colors when colored is set;
// nil for none. A glyph is always one or the other.
func menuIcon(glyph *ui.SVG, colored bool) ui.MenuIcon {
	if glyph == nil {
		return nil
	}
	if ic, ok := menuIcons.Load(glyph); ok {
		m, _ := ic.(ui.MenuIcon)
		return m
	}
	ic, err := mygo.NewMenuIconSVG(glyph, !colored)
	if err != nil {
		menuIcons.Store(glyph, ui.MenuIcon(nil))
		return nil
	}
	menuIcons.Store(glyph, ui.MenuIcon(ic))
	return ic
}

// menuPanelLook gives MyGo's menu panels, and their submenus', the PS3's glass (xmbPanel): dark, a faint line around
// them and a line of light along their top (#394, #698). A panel comes in from the left, as a submenu out of the line
// that opens it, clearing in, and goes back the way it came (menuPanelIn).
func menuPanelLook(c *ui.Context) func(ui.Element) {
	return func(panel ui.Element) { xmbPanel(panel).Padding(5).TransformOrigin(0, 0).Transition(menuPanelIn) }
}

// menuPanelIn is how a menu's panel comes and goes.
var menuPanelIn = ui.ElementTransition{Duration: 170 * time.Millisecond, ExitDuration: 120 * time.Millisecond,
	Enter: &ui.Motion{X: -12, Opacity: 0, Scale: 0.98}, Exit: &ui.Motion{X: -8, Opacity: 0, Scale: 0.99}}

// menuRowLookIn is menuRowLook in the frame of c.
func menuRowLookIn(c *ui.Context) func(ui.Element) {
	return func(row ui.Element) { menuRowLook(c, row) }
}

// menuRowLook makes the rows of MyGo's menus slimmer than the theme's (#394), and the one lit the PS3's bar of light
// in place of the theme's accent, which glides from a line to the next (xmbFocusLit, #698).
func menuRowLook(c *ui.Context, row ui.Element) {
	row.Padding(4, 8).Radius(rad(4))
	on := row.Highlighted()
	if on {
		row.Background(ui.Transparent)
	}
	xmbFocusLit(c, "menu", row, on, rad(4))
}

// popMenu gives el its right-click menu: items, drawn by MyGo in the window with the app's look (#575). It opens
// where el was clicked with the secondary button, and below el for the menu key or Shift+F10 while el or one inside
// it has the focus. A menu with no lines does not open.
//
// MyGo builds a drawn menu in every frame it shows; the lines are asked for once, as it opens, and kept with el
// until it closes, as the menu taking the focus changes what some of them would be (a field's lines are its text's
// while it is being edited).
func (a *app) popMenu(el ui.Element, items func() []menuItem) ui.Element {
	kept := ui.Local(el, "pop-menu", func() []menuItem { return nil })
	shown := false
	el.PopoverMenu(func(m *ui.Menu) {
		shown = true
		if *kept == nil {
			*kept = phoneItems(items())
			if len(*kept) > 0 {
				a.sound(cross.CueOpen)
			}
		}
		m.MaxWidth(menuW + 40)
		fillMenu(m, *kept, func() { a.sound(cross.CueConfirm) })
	}, ui.PopoverMenuOptions{Panel: a.menuPanel, Item: a.menuRow})
	if !shown {
		*kept = nil
	}
	return el
}

// menuAt draws MyGo's menu of items at the box at in the window, below it (above where the window has no room),
// while *open: an anchor of its own, so the menu opens from anywhere the app asks, not only from a click on it.
// It reports whether an item was chosen in this frame.
func menuAt(c *ui.Context, key, label string, at ui.Rect, open *bool, items []menuItem) (chosen bool) {
	ui.Overlay(c, func() {
		anchor := ui.Box(c.Key(key)).Absolute().Left(at.X).Top(at.Y).Size(max(at.W, 1), max(at.H, 1)).Label(msg(label)).PassThrough()
		anchor.PopoverMenuButton(func(m *ui.Menu) {
			m.MaxWidth(menuW + 40)
			fillMenu(m, items, func() { chosen = true })
		}, ui.PopoverMenuButtonOptions{Open: open, Panel: menuPanelLook(c), Item: menuRowLookIn(c)})
	})
	return chosen
}
