package main

import (
	"image"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// With no tabs, the pane card rises to frameW on macOS while keeping initial page
// content and a screen's clear of traffic lights and top-left buttons, and a second pane opened
// keeps the cards at the top.
func TestNoTabsCardClearTopLeftButtons(t *testing.T) {
	a, tt := newTestApp(t, "Birinci paragraf\n")
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(680, 620)
	tt.Advance(1200 * time.Millisecond)
	if frameW != 8 || frameR != 8 {
		t.Fatalf("frame constants = (%d, %d), want (8, 8)", frameW, frameR)
	}
	if !ownWindowControls && (a.panesR.Y != frameW || a.pane().scrollR.Y != frameTopH+cardEdge(a)) {
		t.Fatalf("single-pane card = (%v, %v), want (%d, %v)", a.panesR.Y, a.pane().scrollR.Y, frameW, frameTopH+cardEdge(a))
	}
	crumb, ok := tt.Find(locales.CrossHome()) // where the screen is, which goes back to the cross (#698)
	if !ok {
		t.Fatal("the window's top does not say where the screen is")
	}
	if !ownWindowControls && crumb.X < 84+barLead { // room after the window's buttons, as macOS's own apps leave
		t.Fatalf("what the top says starts at %v, before %v: barLead after the window's buttons", crumb.X, 84+barLead)
	}
	topLeft := ui.Rect{X: 0, Y: 0, W: 84 + barLead, H: frameTopH}
	if len(a.pane().boxes) == 0 {
		t.Fatal("missing editor paragraph box")
	}
	firstPara := ui.Rect{X: a.pane().editorR.X, Y: a.pane().editorR.Y + a.pane().boxes[0].Top, W: a.pane().editorR.W, H: a.pane().boxes[0].Height}
	if rectsOverlap(topLeft, firstPara) {
		t.Fatalf("top-left chrome %+v overlaps first paragraph %+v", topLeft, firstPara)
	}
	if titleR, ok := tt.Find(locales.CommonTitle()); !ok {
		t.Fatal("page title input not found")
	} else if rectsOverlap(topLeft, titleR) {
		t.Fatalf("top-left chrome %+v overlaps page title %+v", topLeft, titleR)
	}

	a.openSearch("Birinci")
	tt.Frame() // set from outside a frame: a window at rest draws none of its own
	tt.Advance(200 * time.Millisecond)
	hit, ok := tt.Find("Birinci paragraf")
	if !ok {
		t.Fatalf("the search's result not found: %v", tt.Texts())
	}
	if rectsOverlap(topLeft, hit) {
		t.Fatalf("top-left chrome %+v overlaps the search's result %+v", topLeft, hit)
	}
	a.pane().show(screenPage)
	tt.Advance(200 * time.Millisecond)
}

func regionDiffPixels(a, b *image.RGBA, r image.Rectangle) int {
	bnds := a.Bounds().Intersect(b.Bounds()).Intersect(r)
	diff := 0
	for y := bnds.Min.Y; y < bnds.Max.Y; y++ {
		for x := bnds.Min.X; x < bnds.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				diff++
			}
		}
	}
	return diff
}

// Scrolled pages and screens must never render text behind macOS traffic lights or top-left buttons (#450),
// and a screen keeps a non-scrolling DragWindow strip at the top while scrolled.
func TestScrolledContentClearsTopLeftButtons(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		b.WriteString(strings.Repeat("MMMMMM ", 14))
		b.WriteString("\n\n")
	}
	a, tt := newTestApp(t, b.String())
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(680, 620)
	tt.Advance(1200 * time.Millisecond)
	topLeft := ui.Rect{X: 0, Y: 0, W: 84 + barLead, H: frameTopH}
	trafficZone := image.Rect(int(frameW+4), int(frameW+2), int(84+barLead-2), int(frameTopH-2))

	chrome := map[string]bool{
		locales.SidebarTopBar(): true,
		locales.CrossHome():     true,
	}
	checkNoTextOverlap := func(phase string) {
		t.Helper()
		for _, acc := range tt.AccessAll() {
			if chrome[acc.Name] || acc.Offscreen || acc.Bounds.W == 0 || acc.Bounds.H == 0 {
				continue
			}
			if acc.Role == ui.RoleButton || acc.Role == ui.RoleText || acc.Role == ui.RoleHeading {
				if rectsOverlap(topLeft, acc.Bounds) && acc.Bounds.H < 200 {
					t.Fatalf("%s: element %q (%+v) overlaps topLeft %+v", phase, acc.Name, acc.Bounds, topLeft)
				}
			}
		}
	}

	beforePage := tt.Image()
	tt.Wheel(a.pane().editorR.X+100, 300, 0, 500)
	tt.Advance(300 * time.Millisecond)
	if a.pane().pageScroll.Y < 200 {
		t.Fatalf("page did not scroll enough: %v", a.pane().pageScroll.Y)
	}
	if a.pane().scrollR.Y < frameTopH {
		t.Fatalf("scroll viewport enters top-left chrome: scrollR.Y=%v < frameTopH=%d", a.pane().scrollR.Y, frameTopH)
	}
	afterPage := tt.Image()
	if diff := regionDiffPixels(beforePage, afterPage, trafficZone); diff != 0 {
		t.Fatalf("scrolled page painted %d pixels inside traffic-light zone %v", diff, trafficZone)
	}
	checkNoTextOverlap("scrolled page")

	// a screen, a collection's of many pages, also clears topLeft, keeps a non-scrolling top DragWindow strip, and
	// stays clean when scrolled
	coll := a.lib.Collections[0]
	for i := range 40 {
		if _, err := coll.NewPage(nil, "Sayfa "+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	a.openCollection(coll)
	tt.Frame() // set from outside a frame: a window at rest draws none of its own
	tt.Advance(300 * time.Millisecond)
	if !ownWindowControls && (a.pane().headDragR.Y != frameW+cardEdge(a) || a.pane().headDragR.H != frameTopH-frameW || a.pane().headDragR.W < 300) {
		t.Fatalf("the collection's top DragWindow strip = %+v, want Y=%v H=%d W>300", a.pane().headDragR, frameW+cardEdge(a), frameTopH-frameW)
	}
	beforeSet := tt.Image()
	tt.Wheel(420, 300, 0, 400)
	tt.Advance(300 * time.Millisecond)
	if !ownWindowControls && (a.pane().headDragR.Y != frameW+cardEdge(a) || a.pane().headDragR.H != frameTopH-frameW) {
		t.Fatalf("the collection's top DragWindow strip moved while scrolling: %+v", a.pane().headDragR)
	}
	afterSet := tt.Image()
	if s := a.scrolls["main/coll-scroll:"+coll.Dir]; s == nil || s.Y < 100 {
		t.Fatalf("the collection did not scroll: %+v", s)
	}
	if diff := regionDiffPixels(beforeSet, afterSet, trafficZone); diff != 0 {
		t.Fatalf("the scrolled collection painted %d pixels inside traffic-light zone %v", diff, trafficZone)
	}
	checkNoTextOverlap("scrolled collection")
}

// cardEdge is the line around a screen's card, which what is in it starts under: none on the wave, which has no
// cards (#698).
func cardEdge(a *app) float32 {
	if a.onWave() {
		return 0
	}
	return 1
}

// The cards' corners follow the window's: its radius less the frame's width, concentric with it, or frameR at the
// Corners measure where its corners are square or not told (#517). The window opens with the card's corner at that
// measure and the frame around it, so the two stay concentric at every measure (#600).
func TestCardRadiusFollowsTheWindow(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	a.wframe.on = true
	defer func(s float32) { radiusScale = s }(radiusScale)
	radiusScale = 1
	for _, c := range []struct{ win, want float64 }{{26, 18}, {16, 8}, {0, frameR}, {6, frameR}} {
		a.winRadius = c.win
		if got := a.cardR(); float64(got) != c.want {
			t.Errorf("a window of %v: cards of %v, want %v", c.win, got, c.want)
		}
	}
	for _, p := range []int{0, 50, 100, 150, 200} {
		radiusScale = float32(p) / 100
		a.winRadius = float64(winCorner(p))
		if got, want := a.cardR(), rad(frameR); a.winRadius > frameW && got != want {
			t.Errorf("Corners at %d%%: a window of %v, cards of %v, want %v", p, a.winRadius, got, want)
		}
		if got := float32(a.winRadius) - a.cardR(); a.winRadius > frameW && got != frameW {
			t.Errorf("Corners at %d%%: window %v and cards %v are not concentric", p, a.winRadius, a.cardR())
		}
	}
	if winCorner(100) != 16 {
		t.Errorf("the window's corner at 100%% is %d, want 16", winCorner(100))
	}
	radiusScale = 1
	a.winRadius = 26
	tt.Frame() // drawn with it: the sidebar's card, the page's, and the pane's (cardRadius) take cardR
}

// macOS's window buttons and top-left chrome are centered on chromeMid.
func TestTopLeftChromeSharesTheBarsMiddle(t *testing.T) {
	if p := trafficLights(); p.Y+14/2 != chromeMid || p.X <= frameW+8 {
		t.Fatalf("window buttons at %+v: middle %v, want %v, and further in than %v", *p, p.Y+7, chromeMid, frameW+8)
	}
	if ownWindowControls {
		t.Skip("the window draws its own controls here: the top-left buttons are in a strip of their own")
	}
	_, tt := newTestApp(t, "x\n")
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(900, 600)
	tt.Advance(1200 * time.Millisecond)
	btn, ok := tt.Find(locales.CrossHome()) // where the screen is (#698)
	if !ok {
		t.Fatal("the window's top does not say where the screen is")
	}
	if mid := btn.Y + btn.H/2; math.Abs(float64(mid-chromeMid)) > 0.5 {
		t.Fatalf("button middle %v, want %v", mid, chromeMid)
	}
}

// TestDefaultThemeGroundIsFlat (#679): in the default theme the frame's ground is one color, a step off the page's
// lightness, darker in light and lighter in dark; another theme keeps its gradient.
func TestDefaultThemeGroundIsFlat(t *testing.T) {
	for _, dark := range []bool{false, true} {
		page := ui.Hex("#ffffff")
		if dark {
			page = ui.Hex("#151517")
		}
		g := frameGroundFlat(dark, page)
		if g.top != g.bottom || g.mid != g.low || g.top != g.mid || g.tint.A != 0 {
			t.Errorf("dark %v: the flat ground is not one color: %+v", dark, g)
		}
		if l, l0 := luma(g.top), luma(page); dark && l <= l0 || !dark && l >= l0 {
			t.Errorf("dark %v: the ground %v is not a step off the page %v", dark, g.top, page)
		}
	}
	a, tt := newTestApp(t, "x\n")
	a.settings.Wave = 13 // a wave of one color under the card, which lets it show through (#698)
	tt.Frame()
	if g := a.wframe.ground; !a.wframe.key.flat || g.top != g.bottom {
		t.Errorf("the default theme's ground is not flat: %+v", g)
	}
	// and the editor's card has no sheen: its color at the top is the one further down
	img := tt.Image()
	if top, low := img.At(850, 80), img.At(850, 900); top != low {
		t.Errorf("the default theme's editor card is not flat: %v at the top, %v below", top, low)
	}
	a.settings.AppTheme = 1
	tt.Frame()
	if g := a.wframe.ground; a.wframe.key.flat || g.top == g.bottom {
		t.Errorf("another theme's ground lost its gradient: %+v", g)
	}
}
