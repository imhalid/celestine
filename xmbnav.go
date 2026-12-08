package main

import "github.com/egoist/mygo/ui"

// xmbUIState holds a window's arrow-key stops (xmbNavState), keyboard-focus flag, dialog band state (bandKeys) and
// pending table-cell focus. Owned by app (a.xmb) and attached to c.Root() each frame (a.bindXMB) so controls read it
// from c without package globals.
type xmbUIState struct {
	nav         *xmbNavState // current stops: &screenNav, or a dialog's, popover's or page head's while built
	screenNav   xmbNavState  // the screen's own stops
	keyed       bool         // the keys moved the focus where it is, and no pointer press came since
	band        bandKeys     // the dialog band open (crossdialog.go)
	rowCellWant string       // table cell key to focus as it is built (pagerows.go)
}

func (u *xmbUIState) current() *xmbNavState {
	if u.nav == nil {
		u.nav = &u.screenNav
	}
	return u.nav
}

type xmbUIKey struct{}

// bindXMB attaches a's XMB navigation and dialog-band state to c's window root.
func (a *app) bindXMB(c *ui.Context) {
	a.xmb.current()
	*ui.Local(c.Root(), xmbUIKey{}, func() *xmbUIState { return &a.xmb }) = &a.xmb
}

// xmbOf returns the XMB UI state of c's window.
func xmbOf(c *ui.Context) *xmbUIState {
	u := *ui.Local(c.Root(), xmbUIKey{}, func() *xmbUIState {
		st := &xmbUIState{}
		st.nav = &st.screenNav
		return st
	})
	u.current()
	return u
}

// xmbNavState is where the arrows' stops are: a screen's, or a dialog's of its own (bandKeys), kept apart from the
// screen's under it. MyGo has no call to move the focus as Tab does, so the stops are counted here and the one the
// arrows go to takes the focus as it is built.
type xmbNavState struct {
	on    bool
	n     int        // the stops built in this frame
	at    int        // the stop with the focus in this frame, -1 for none
	want  int        // the stop to take the focus as it is built, when wants
	wants bool       // a stop is to take the focus
	enter bool       // the screen has just come: its entry (xmbNavEntry) takes the focus
	sound func(bool) // the cross's sound of a move, or of its end where the keys went nowhere
}

// xmbShowsFocus reports whether e has the focus and should show it: brought by the keyboard, MyGo's own keys or the
// app's arrows.
func xmbShowsFocus(c *ui.Context, e ui.Element) bool {
	return e.FocusVisible() || xmbOf(c).keyed && e.Focused()
}

// xmbNavBegin starts the stops of a screen, root, in each of its frames before its controls are built; entered tells
// that the screen has just come, and sound is the cross's sound of a move. A press of the pointer in it ends
// xmbUIState.keyed.
func xmbNavBegin(c *ui.Context, root ui.Element, entered bool, sound func(bool)) {
	u := xmbOf(c)
	if root.PressedInside() {
		u.keyed = false
	}
	nav := u.current()
	nav.on, nav.n, nav.at, nav.sound = true, 0, -1, sound
	if entered {
		nav.enter, nav.wants = true, false
	}
}

// xmbNavEnd ends them, its controls built. While none of them has the focus (the one that had it gone, or the focus
// given elsewhere), ↓ takes it to the first.
func xmbNavEnd(c *ui.Context) {
	nav := xmbOf(c).current()
	nav.on, nav.enter = false, false
	if nav.wants && nav.want >= nav.n { // past the last: it stays
		nav.wants = false
	}
	if nav.at < 0 && nav.n > 0 && !c.FocusTakesText() && c.Shortcut(0, ui.KeyDown) {
		xmbNavTo(c, 0)
	}
}

// xmbNavEntry makes the next stop built the one that takes the focus as the screen comes: a collection's first row,
// the account's first control.
func xmbNavEntry(c *ui.Context) {
	nav := xmbOf(c).current()
	if nav.on && nav.enter {
		nav.enter, nav.want, nav.wants = false, nav.n, true
	}
}

// xmbNavTo makes stop i the one that takes the focus, in the next frame if it was built already.
func xmbNavTo(c *ui.Context, i int) {
	nav := xmbOf(c).current()
	nav.want, nav.wants = max(0, i), true
	c.Invalidate()
}

// xmbNavMove takes the focus from stop from by stops on, back for a negative by; at the first it stays. It reports
// whether the focus moves, with the cross's sound.
func xmbNavMove(c *ui.Context, from, by int) bool { return xmbOf(c).current().move(from, by) }

// move takes the focus from stop from by stops on among st's, as xmbNavMove does.
func (st *xmbNavState) move(from, by int) bool {
	to := from + by
	moved := to >= 0
	if moved {
		st.want, st.wants = to, true
	}
	if st.sound != nil {
		st.sound(moved)
	}
	return moved
}

// xmbStop makes e, a control built while xmbNav is on, one of its stops: focused as it is built when the arrows came
// to it, and taking ↓ and ↑ while it has the focus. It returns its place among them, -1 when xmbNav is off.
func xmbStop(c *ui.Context, e ui.Element) int {
	i := xmbStopKeys(c, e)
	if i < 0 {
		return -1
	}
	switch {
	case e.Shortcut(0, ui.KeyDown):
		xmbNavMove(c, i, 1)
		c.Invalidate()
	case e.Shortcut(0, ui.KeyUp):
		if xmbNavMove(c, i, -1) {
			c.Invalidate() // built already: it takes the focus in the next frame
		}
	}
	return i
}

// xmbStopKeys makes e one of xmbNav's stops as xmbStop does, but leaves the arrows to e, which goes on to the stops
// around it itself (xmbNavMove): a calendar's day goes to the next week with ↓. It returns its place, -1 when
// xmbNav is off.
func xmbStopKeys(c *ui.Context, e ui.Element) int {
	u := xmbOf(c)
	nav := u.current()
	if !nav.on {
		return -1
	}
	i := nav.n
	nav.n++
	if nav.wants && nav.want == i {
		e.Focus()
		nav.wants, u.keyed = false, true
	}
	if e.FocusWithin() {
		nav.at = i
	}
	return i
}

// xmbNavKeyIn takes ↑ and ↓ in a box one types into that is stop i among the stops of st: those the box was built
// among, as its keys come between frames, when the active nav may be another's.
func xmbNavKeyIn(st *xmbNavState, i int, k ui.TextKey) bool {
	if i < 0 || k.Mods != 0 || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
		return false
	}
	return st.move(i, map[bool]int{true: -1, false: 1}[k.Key == ui.KeyUp])
}

// xmbNavOff builds what is in it with xmbNav off: the cells of a row, whose controls are not stops of their own.
func xmbNavOff(c *ui.Context, build func()) {
	nav := xmbOf(c).current()
	was := nav.on
	nav.on = false
	build()
	nav.on = was
}
