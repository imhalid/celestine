package main

import "github.com/egoist/mygo/ui"

// xmbNav is the arrows' way among the controls of a screen that has no rows of the cross's (the account's, #698), as
// the PS3 went down its settings: ↓ and ↑ take the focus to the control after or before the one that has it, in the
// order they are built, as Tab does, and out of a box one types into too. A control built while it is on is one of
// its stops (xmbStop); MyGo has no call to move the focus as Tab does, so the stops are counted here and the one the
// arrows go to takes the focus as it is built.
var xmbNav struct {
	on        bool
	n, now    int  // the stops built in this frame, and the one of them with the focus (-1 for none)
	count, at int  // the stops of the last frame built whole, and the one of them with the focus (-1 for none)
	want      int  // the stop to take the focus as it is built, when wants
	wants     bool // a stop is to take the focus
}

// xmbNavBegin starts the stops of a screen, in each of its frames before its controls are built.
func xmbNavBegin() { xmbNav.on, xmbNav.n, xmbNav.now = true, 0, -1 }

// xmbNavEnd ends them, its controls built: they are where the arrows go until its next frame.
func xmbNavEnd() {
	xmbNav.on, xmbNav.count, xmbNav.at = false, xmbNav.n, xmbNav.now
	if xmbNav.want >= xmbNav.n { // gone as the screen changed
		xmbNav.wants = false
	}
}

// xmbNavMove takes the focus by stops on, back for a negative by, staying at the first and the last; with none
// focused, ↓ goes to the first and ↑ to the last. It reports whether the focus moves.
func xmbNavMove(by int) bool {
	if xmbNav.count == 0 {
		return false
	}
	from := xmbNav.at
	if from < 0 {
		from = map[bool]int{true: -1, false: xmbNav.count}[by > 0]
	}
	to := max(0, min(xmbNav.count-1, from+by))
	if to == xmbNav.at {
		return false
	}
	xmbNav.want, xmbNav.wants = to, true
	return true
}

// xmbStop makes e, a control built while xmbNav is on, one of its stops, focused now when the arrows came to it.
func xmbStop(e ui.Element) {
	if !xmbNav.on {
		return
	}
	i := xmbNav.n
	xmbNav.n++
	if xmbNav.wants && xmbNav.want == i {
		e.Focus()
		xmbNav.wants = false
	}
	if e.Focused() {
		xmbNav.now = i
	}
}

// xmbNavKey takes ↑ and ↓ in a box one types into that is one of xmbNav's stops, to the stop before or after it; it
// reports whether it took the key (an OnTextKey's answer).
func xmbNavKey(k ui.TextKey) bool {
	if k.Mods != 0 || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
		return false
	}
	return xmbNavMove(map[bool]int{true: -1, false: 1}[k.Key == ui.KeyUp])
}
