package main

import "github.com/egoist/mygo/ui"

// xmbNav is the arrows' way among the controls of a screen that has no rows of the cross's (the account's, a
// collection's, #698), as the PS3 went down its settings: ↓ and ↑ take the focus to the control after or before the
// one that has it, in the order they are built, as Tab does, and out of a box one types into too. A control built
// while it is on is one of its stops (xmbStop), and takes the arrows only while it has the focus itself, so that a
// menu or a calendar opened over the screen keeps its own. MyGo has no call to move the focus as Tab does, so the
// stops are counted here and the one the arrows go to takes the focus as it is built. A screen starts it for its
// active pane alone, as two panes would count over each other.
var xmbNav = &xmbScreenNav

// xmbScreenNav is the screen's stops; a dialog, a popover and the page's head point xmbNav at their own while they
// are built, and a box one types into keeps the one it was built in for its keys (xmbNavKeyIn).
var xmbScreenNav xmbNavState

// xmbNavState is where xmbNav is: a screen's, or a dialog's of its own (bandKeys), kept apart from the screen's under it.
type xmbNavState struct {
	on    bool
	n     int        // the stops built in this frame
	at    int        // the stop with the focus in this frame, -1 for none
	want  int        // the stop to take the focus as it is built, when wants
	wants bool       // a stop is to take the focus
	enter bool       // the screen has just come: its entry (xmbNavEntry) takes the focus
	sound func(bool) // the cross's sound of a move, or of its end where the keys went nowhere
}

// xmbKeyed tells that the keys moved the focus where it is, as the arrows do (xmbNav), into a row's values and back
// from a menu, and no press of the pointer came since. MyGo shows a focus as it came from the keyboard only when its
// own keys moved it (FocusVisible): a focus the app gives does not show, though the arrows brought it.
var xmbKeyed bool

// xmbShowsFocus reports whether e has the focus and should show it: brought by the keyboard, MyGo's own keys or the
// app's arrows.
func xmbShowsFocus(e ui.Element) bool { return e.FocusVisible() || xmbKeyed && e.Focused() }

// xmbNavBegin starts the stops of a screen, root, in each of its frames before its controls are built; entered tells
// that the screen has just come, and sound is the cross's sound of a move. A press of the pointer in it ends
// xmbKeyed.
func xmbNavBegin(root ui.Element, entered bool, sound func(bool)) {
	if root.PressedInside() {
		xmbKeyed = false
	}
	xmbNav.on, xmbNav.n, xmbNav.at, xmbNav.sound = true, 0, -1, sound
	if entered {
		xmbNav.enter, xmbNav.wants = true, false
	}
}

// xmbNavEnd ends them, its controls built. While none of them has the focus (the one that had it gone, or the focus
// given elsewhere), ↓ takes it to the first.
func xmbNavEnd(c *ui.Context) {
	xmbNav.on, xmbNav.enter = false, false
	if xmbNav.wants && xmbNav.want >= xmbNav.n { // past the last: it stays
		xmbNav.wants = false
	}
	if xmbNav.at < 0 && xmbNav.n > 0 && !c.FocusTakesText() && c.Shortcut(0, ui.KeyDown) {
		xmbNavTo(c, 0)
	}
}

// xmbNavEntry makes the next stop built the one that takes the focus as the screen comes: a collection's first row,
// the account's first control.
func xmbNavEntry() {
	if xmbNav.on && xmbNav.enter {
		xmbNav.enter, xmbNav.want, xmbNav.wants = false, xmbNav.n, true
	}
}

// xmbNavTo makes stop i the one that takes the focus, in the next frame if it was built already.
func xmbNavTo(c *ui.Context, i int) {
	xmbNav.want, xmbNav.wants = max(0, i), true
	c.Invalidate()
}

// xmbNavMove takes the focus from stop from by stops on, back for a negative by; at the first it stays. It reports
// whether the focus moves, with the cross's sound.
func xmbNavMove(from, by int) bool { return xmbNav.move(from, by) }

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
	i := xmbStopKeys(e)
	if i < 0 {
		return -1
	}
	switch {
	case e.Shortcut(0, ui.KeyDown):
		xmbNavMove(i, 1)
		c.Invalidate()
	case e.Shortcut(0, ui.KeyUp):
		if xmbNavMove(i, -1) {
			c.Invalidate() // built already: it takes the focus in the next frame
		}
	}
	return i
}

// xmbStopKeys makes e one of xmbNav's stops as xmbStop does, but leaves the arrows to e, which goes on to the stops
// around it itself (xmbNavMove): a calendar's day goes to the next week with ↓. It returns its place, -1 when
// xmbNav is off.
func xmbStopKeys(e ui.Element) int {
	if !xmbNav.on {
		return -1
	}
	i := xmbNav.n
	xmbNav.n++
	if xmbNav.wants && xmbNav.want == i {
		e.Focus()
		xmbNav.wants, xmbKeyed = false, true
	}
	if e.FocusWithin() {
		xmbNav.at = i
	}
	return i
}

// xmbNavKey takes ↑ and ↓ in a box one types into that is stop i, to the stop before or after it; it reports
// whether it took the key (an OnTextKey's answer).
func xmbNavKey(i int, k ui.TextKey) bool { return xmbNavKeyIn(xmbNav, i, k) }

// xmbNavKeyIn is xmbNavKey among the stops of st: those the box was built among, as its keys come between frames,
// when xmbNav may be another's.
func xmbNavKeyIn(st *xmbNavState, i int, k ui.TextKey) bool {
	if i < 0 || k.Mods != 0 || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
		return false
	}
	return st.move(i, map[bool]int{true: -1, false: 1}[k.Key == ui.KeyUp])
}

// xmbNavOff builds what is in it with xmbNav off: the cells of a row, whose controls are not stops of their own.
func xmbNavOff(build func()) {
	was := xmbNav.on
	xmbNav.on = false
	build()
	xmbNav.on = was
}
