package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// A page opens from the cross as a CSS view transition goes (#721): the one element both screens share, the page's
// title, flies from the chosen row's words to the page's title, growing to its size (MyGo's Match with Fly), while
// the cross fades out and the page fades in under it; Escape back to the cross runs it the other way, the title
// flying back to its row.

// titleMatch is the identity a page's title shares between its row on the cross and its page.
type titleMatch struct{ p *Page }

// tagMatch is the identity a tag's name shares between its row on the cross and its screen's title (#725).
type tagMatch struct{ key string }

// collMatch and collIconMatch are the identities a collection's name and glass icon share with its screen's head.
type collMatch struct{ dir string }
type collIconMatch struct{ dir string }

// acctMatch and acctIconMatch are the identities the account's title and glass icon share with its screen's head.
type acctMatch struct{}
type acctIconMatch struct{}

// tagFly is the transition of the tag key's name, on the cross and on its screen.
func tagFly(key string) ui.ElementTransition {
	return ui.ElementTransition{Match: tagMatch{key}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

// collFly is the transition of a collection's name between the cross and its screen head.
func collFly(dir string) ui.ElementTransition {
	return ui.ElementTransition{Match: collMatch{dir}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

// collIconFly is the transition of a collection's glass icon between the cross and its screen head.
func collIconFly(dir string) ui.ElementTransition {
	return ui.ElementTransition{Match: collIconMatch{dir}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

// acctFly and acctIconFly are the transitions of the account's title and icon between the cross and its screen head.
func acctFly() ui.ElementTransition {
	return ui.ElementTransition{Match: acctMatch{}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

func acctIconFly() ui.ElementTransition {
	return ui.ElementTransition{Match: acctIconMatch{}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

// rowFly is the transition of a row's words of the cross into the title of the screen it opens: a page's, a tag's,
// a collection's, or the account's; false for a row that opens none.
func rowFly(it crossItem) (ui.ElementTransition, bool) {
	if it.flyPage != nil {
		return titleFly(it.flyPage), true
	}
	if p, ok := it.rename.(*Page); ok {
		return titleFly(p), true
	}
	if key, ok := strings.CutPrefix(it.key, "tag:"); ok {
		return tagFly(key), true
	}
	if dir, ok := strings.CutPrefix(it.key, "open-coll:"); ok {
		return collFly(dir), true
	}
	if it.key == "account" {
		return acctFly(), true
	}
	return ui.ElementTransition{}, false
}

// rowIconFly is the transition of a row's glass icon into its screen's head icon.
func rowIconFly(it crossItem) (ui.ElementTransition, bool) {
	if dir, ok := strings.CutPrefix(it.key, "open-coll:"); ok {
		return collIconFly(dir), true
	}
	if it.key == "account" {
		return acctIconFly(), true
	}
	return ui.ElementTransition{}, false
}

// viewFlyTime is how long the title's flight takes, and the screens' crossfade under it.
const viewFlyTime = 460 * time.Millisecond

// viewFlyGlide is the flight: a spring with no give, the PS3's calm.
var viewFlyGlide = ui.Animation{Spring: ui.SpringOptions{Duration: viewFlyTime}}

// titleFly is the transition of page p's title, on the cross and on its page.
func titleFly(p *Page) ui.ElementTransition {
	return ui.ElementTransition{Match: titleMatch{p}, Fly: true, ScaleContent: true, Animation: &viewFlyGlide}
}

// screenFade is a screen coming over the cross, and going back to it: faded, from a little smaller.
var screenFade = ui.ElementTransition{Duration: viewFlyTime, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1),
	Enter: &ui.Motion{Opacity: 0, Scale: 0.985}, Exit: &ui.Motion{Opacity: 0, Scale: 0.985}}

// crossFade is the cross going as a screen comes over it: faded, growing a little toward the one looking at it.
var crossFade = ui.ElementTransition{Duration: viewFlyTime, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1),
	Exit: &ui.Motion{Opacity: 0, Scale: 1.03}}

// titleWidth is how wide the widest line of a title laid out as l is.
func titleWidth(l *ui.TextLayout) float32 {
	w := float32(0)
	for _, line := range l.Lines() {
		w = max(w, line.Rect.X+line.Rect.W)
	}
	return w
}
