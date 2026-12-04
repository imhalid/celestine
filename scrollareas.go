package main

import "github.com/egoist/mygo/ui"

// The scroll areas of the app show no scroll bar, MyGo's or one of their own: over the wave, as the PS3's screens
// did, what is in them scrolls under the wheel, the trackpad and the keys, and nothing at their edge says how far
// (#698). Each area is named, for the scroll the app keeps for it when the view keeps none.

// scrollOf is the scroll of the area named key, the view's st or one kept for it, made the first time.
func (a *app) scrollOf(pn *paneState, key string, st *ui.ScrollState) *ui.ScrollState {
	if st != nil {
		return st
	}
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	if pn == nil {
		key = "app/" + key
	} else {
		key = "main/" + key
	}
	s := a.scrolls[key]
	if s == nil {
		s = &ui.ScrollState{}
		a.scrolls[key] = s
	}
	return s
}

// scrolled builds the scroll area el (ui.Scroll, sized as the view wants it) with children, under the name key. st
// is the scroll the view keeps, or nil.
func (a *app) scrolled(c *ui.Context, key string, st *ui.ScrollState, el ui.Element, children func()) ui.Element {
	return a.scrolledOn(nil, key, st, el, children)
}

func (a *app) scrolledPane(c *ui.Context, pn *paneState, key string, st *ui.ScrollState, el ui.Element, children func()) ui.Element {
	return a.scrolledOn(pn, key, st, el, children)
}

// scrolledSideways is scrolled for an area that scrolls sideways (ui.ScrollHorizontal).
func (a *app) scrolledSideways(c *ui.Context, key string, st *ui.ScrollState, el ui.Element, children func()) ui.Element {
	return a.scrolledOn(nil, key, st, el, children)
}

func (a *app) scrolledSidewaysPane(c *ui.Context, pn *paneState, key string, st *ui.ScrollState, el ui.Element, children func()) ui.Element {
	return a.scrolledOn(pn, key, st, el, children)
}

// scrolledList is scrolled for a ui.List, whose rows are its children: list builds the list in wrap, a box it fills.
func (a *app) scrolledList(c *ui.Context, key string, st *ui.ScrollState, wrap ui.Element, list func() ui.Element) ui.Element {
	return a.scrolledListPane(c, nil, key, st, wrap, list)
}

func (a *app) scrolledListPane(c *ui.Context, pn *paneState, key string, st *ui.ScrollState, wrap ui.Element, list func() ui.Element) ui.Element {
	s := a.scrollOf(pn, key, st)
	wrap.Children(func() { list().TrackScroll(s).Scrollbars(false) })
	return wrap
}

func (a *app) scrolledOn(pn *paneState, key string, st *ui.ScrollState, el ui.Element, children func()) ui.Element {
	el.TrackScroll(a.scrollOf(pn, key, st)).Scrollbars(false)
	el.Children(children)
	return el
}

// cardRadius is the radius of the corners of the pane's card: the window's frame makes the panes cards, a lone pane
// one of the frame's and the Dock's areas its own.
func (a *app) cardRadius(c *ui.Context) float32 {
	if !a.wframe.on {
		return 0
	}
	return a.cardR()
}
