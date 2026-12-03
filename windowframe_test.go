package main

import (
	"image"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// With no tabs and the sidebar folded, the pane card rises to frameW on macOS while keeping initial page
// content and the Settings nav list clear of traffic lights and top-left buttons, and a second pane opened
// keeps the cards at the top.
func TestNoTabsCardClearTopLeftButtons(t *testing.T) {
	a, tt := newTestApp(t, "Birinci paragraf\n")
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(680, 620)
	a.toggleSidebar()
	tt.Advance(1200 * time.Millisecond)
	if a.sidebarShown > 0.1 {
		t.Fatalf("sidebar did not close: %v", a.sidebarShown)
	}
	if frameW != 8 || frameR != 8 {
		t.Fatalf("frame constants = (%d, %d), want (8, 8)", frameW, frameR)
	}
	if !ownWindowControls && (a.panesR.Y != frameW || a.pane().scrollR.Y != frameTopH+1) {
		t.Fatalf("single-pane card = (%v, %v), want (%d, %d)", a.panesR.Y, a.pane().scrollR.Y, frameW, frameTopH+1)
	}
	sbBtn, ok := tt.Find(locales.SidebarSidebar())
	if !ok {
		t.Fatal("sidebar button in top-left chrome not found")
	}
	if !ownWindowControls && sbBtn.X != 84+barLead { // room after the window's buttons, as macOS's own apps leave
		t.Fatalf("the first of the top-left buttons is at %v, want %v: barLead after the window's buttons", sbBtn.X, 84+barLead)
	}
	setBtn, ok := tt.Find(locales.CommonSettings())
	if !ok {
		t.Fatal("settings button in top-left chrome not found")
	}
	topLeft := ui.Rect{X: 0, Y: 0, W: max(84, setBtn.X+setBtn.W), H: frameTopH}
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

	a.pane().show(screenSettings)
	tt.Frame() // set from outside a frame: a window at rest draws none of its own
	tt.Advance(200 * time.Millisecond)
	navApp, ok := tt.Find(locales.CommonAppearance())
	if !ok {
		t.Fatal("Settings Appearance nav item not found")
	}
	if rectsOverlap(topLeft, navApp) {
		t.Fatalf("top-left chrome %+v overlaps Settings nav item %+v", topLeft, navApp)
	}
	a.pane().show(screenPage)
	tt.Advance(200 * time.Millisecond)

	// Open the sidebar again: both cards must share the exact same top edge and keep sidebar rows below buttons.
	a.toggleSidebar()
	tt.Advance(1200 * time.Millisecond)
	if !ownWindowControls && a.sidebarR.Y != a.panesR.Y {
		t.Fatalf("sidebar card top (%v) != pane card top (%v)", a.sidebarR.Y, a.panesR.Y)
	}
	if collHdr, ok := tt.Find(locales.SidebarCollapseAll()); ok && rectsOverlap(topLeft, collHdr) {
		t.Fatalf("top-left chrome %+v overlaps the sidebar's head %+v", topLeft, collHdr)
	}
	a.toggleSidebar()
	tt.Advance(1200 * time.Millisecond)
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

// Scrolled pages and Settings must never render text behind macOS traffic lights or top-left buttons (#450),
// and Settings keeps a non-scrolling DragWindow strip at the top while scrolled.
func TestScrolledContentClearsTopLeftButtons(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		b.WriteString(strings.Repeat("MMMMMM ", 14))
		b.WriteString("\n\n")
	}
	a, tt := newTestApp(t, b.String())
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(680, 620)
	a.toggleSidebar()
	tt.Advance(1200 * time.Millisecond)
	setBtn, ok := tt.Find(locales.CommonSettings())
	if !ok {
		t.Fatal("settings button in top-left chrome not found")
	}
	topLeft := ui.Rect{X: 0, Y: 0, W: max(84, setBtn.X+setBtn.W), H: frameTopH}
	trafficZone := image.Rect(int(frameW+4), int(frameW+2), int(setBtn.X-2), int(frameTopH-2))

	chrome := map[string]bool{
		locales.SidebarTopBar():  true,
		locales.SidebarSidebar(): true,
		msg("back2"):             true,
		msg("forward2"):          true,
		locales.CommonSettings(): true,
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

	// Settings also clears topLeft, keeps a non-scrolling top DragWindow strip, and stays clean when scrolled.
	a.pane().show(screenSettings)
	tt.Advance(300 * time.Millisecond)
	if !ownWindowControls && (a.pane().headDragR.Y != frameW+1 || a.pane().headDragR.H != frameTopH-frameW || a.pane().headDragR.W < 300) {
		t.Fatalf("Settings top DragWindow strip = %+v, want Y=%d H=%d W>300", a.pane().headDragR, frameW+1, frameTopH-frameW)
	}
	beforeSet := tt.Image()
	tt.Wheel(420, 300, 0, 400)
	tt.Advance(300 * time.Millisecond)
	if !ownWindowControls && (a.pane().headDragR.Y != frameW+1 || a.pane().headDragR.H != frameTopH-frameW) {
		t.Fatalf("Settings top DragWindow strip moved while scrolling: %+v", a.pane().headDragR)
	}
	afterSet := tt.Image()
	if diff := regionDiffPixels(beforeSet, afterSet, trafficZone); diff != 0 {
		t.Fatalf("scrolled Settings painted %d pixels inside traffic-light zone %v", diff, trafficZone)
	}
	checkNoTextOverlap("scrolled Settings")
}

// Liquid Glass updates glassTint only when theme/dark changes, shows its restart note in Settings, applies
// glass.Glass to the palette only on darwin with Vibrancy enabled, and clears glassTint when turned off.
func TestGlassSyncAndToggle(t *testing.T) {
	a, tt := newTestApp(t, "hello\n")
	tt.SetSize(900, 620)
	tt.SetVibrancy(true)
	a.setGlass(true)
	tt.Frame()
	if runtime.GOOS == "darwin" {
		lightTint := a.glassTint
		if lightTint == "" {
			t.Fatal("expected glassTint to be set when Glass is enabled on darwin")
		}
		runsAfterInit := a.glassTintRuns
		if runsAfterInit != 1 {
			t.Fatalf("expected 1 initial glassTint computation, got %d", runsAfterInit)
		}
		// Static frames with unchanged theme/dark must not recompute glassTint.
		tt.Frame()
		tt.Frame()
		tt.Frame()
		if a.glassTintRuns != runsAfterInit {
			t.Fatalf("glassTint recomputed on unchanged frames: %d -> %d", runsAfterInit, a.glassTintRuns)
		}
		// Changing dark appearance recomputes glassTint once.
		tt.SetDark(true)
		tt.Frame()
		darkTint := a.glassTint
		if darkTint == "" || darkTint == lightTint || a.glassTintRuns != runsAfterInit+1 {
			t.Fatalf("expected single recompute on dark change: light=%q dark=%q runs=%d", lightTint, darkTint, a.glassTintRuns)
		}
		// Changing AppTheme recomputes glassTint once.
		a.settings.AppTheme = 1
		tt.Frame()
		themeTint := a.glassTint
		if themeTint == "" || themeTint == darkTint || a.glassTintRuns != runsAfterInit+2 {
			t.Fatalf("expected single recompute on theme change: dark=%q theme1=%q runs=%d", darkTint, themeTint, a.glassTintRuns)
		}
		tt.Frame()
		if a.glassTintRuns != runsAfterInit+2 {
			t.Fatalf("glassTint recomputed after theme change settled: %d != %d", a.glassTintRuns, runsAfterInit+2)
		}
		a.settings.AppTheme = 0
		tt.SetDark(false)
		tt.Frame()
	} else if a.glassTint != "" {
		t.Fatalf("expected empty glassTint outside darwin, got %q", a.glassTint)
	}

	// Settings shows the Liquid Glass restart badge only on darwin, Glass turned on since the window was made (#497).
	a.settings.Glass, a.glassAtLaunch = true, false
	a.pane().settingsTab = tabAppearance
	a.openSettings()
	tt.SetSize(900, 1400)
	tt.Advance(200 * time.Millisecond)
	if hasNote := tt.HasText(locales.SettingsNeedsRestart()); runtime.GOOS == "darwin" && !hasNote {
		t.Fatalf("missing Liquid Glass restart note in Settings (has glass=%v)", tt.HasText(locales.SettingsGlass()))
	} else if runtime.GOOS != "darwin" && hasNote {
		t.Fatal("unexpected Liquid Glass restart note outside darwin")
	}
	tt.SetSize(900, 620)
	a.closeSettings()
	tt.Frame()

	// Palette uses glass.Glass only when darwin && Vibrancy && Glass.
	a.openPalette()
	tt.Frame()
	if !a.pal.open {
		t.Fatal("palette did not open under vibrancy")
	}
	palR, ok := tt.Find(a.palLabel())
	if !ok {
		t.Fatal("palette panel bounds not found")
	}
	palRect := image.Rect(int(palR.X)+4, int(palR.Y)+4, int(palR.X+palR.W)-4, int(palR.Y+palR.H)-4)
	imgGlassOnVibOn := tt.Image()

	tt.SetVibrancy(false)
	tt.Frame()
	imgGlassOnVibOff := tt.Image()

	tt.SetVibrancy(true)
	a.setGlass(false)
	tt.Frame()
	imgGlassOffVibOn := tt.Image()

	if diff := regionDiffPixels(imgGlassOnVibOff, imgGlassOffVibOn, palRect); diff != 0 {
		t.Fatalf("expected identical opaque palette when vibrancy=false or glass=false, got %d differing pixels", diff)
	}
	if runtime.GOOS == "darwin" {
		if diff := regionDiffPixels(imgGlassOnVibOn, imgGlassOnVibOff, palRect); diff == 0 {
			t.Fatal("expected palette glass.Glass material to alter rendered panel pixels on darwin with vibrancy=true")
		}
		if diff := regionDiffPixels(imgGlassOnVibOn, imgGlassOffVibOn, palRect); diff == 0 {
			t.Fatal("expected Glass=true vs Glass=false palette pixels to differ on darwin with vibrancy=true")
		}
	}
	if a.settings.Glass || a.glassTint != "" {
		t.Fatalf("expected Glass disabled and glassTint cleared, got glass=%v tint=%q", a.settings.Glass, a.glassTint)
	}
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
	a, tt := newTestApp(t, "x\n")
	tt.SetTitleBar(ui.TitleBar{Left: 84, Height: frameTopH})
	tt.SetSize(900, 600)
	a.toggleSidebar()
	tt.Advance(1200 * time.Millisecond)
	btn, ok := tt.Find(locales.SidebarSidebar())
	if !ok {
		t.Fatal("sidebar button not found")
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
	tt.Frame()
	if g := a.wframe.ground; !a.wframe.key.flat || g.top != g.bottom {
		t.Errorf("the default theme's ground is not flat: %+v", g)
	}
	// and the editor's card has no sheen: its color at the top is the one further down
	img := tt.Image()
	if top, low := img.At(850, 80), img.At(850, 900); top != low {
		t.Errorf("the default theme's editor card is not flat: %v at the top, %v below", top, low)
	}
	a.setAppTheme(1)
	tt.Frame()
	if g := a.wframe.ground; a.wframe.key.flat || g.top == g.bottom {
		t.Errorf("another theme's ground lost its gradient: %+v", g)
	}
}

// TestSidebarFootIcons (#680): the sidebar's foot is a line of icons, Files, Tasks and Trash, none with its name;
// the one that is open shows its name and takes the room left.
func TestSidebarFootIcons(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	tt.Frame()
	for _, s := range []string{locales.CommonTasks(), locales.CommonTrash()} {
		if r, ok := tt.Find(s); !ok || r.W != rowH {
			t.Errorf("%s's button is %v, not an icon %v wide", s, r, rowH)
		}
	}
	a.openTasks()
	tt.Frame()
	tt.Advance(time.Second)
	if r, ok := tt.Find(locales.CommonTasks()); !ok || r.W <= 2*rowH {
		t.Errorf("the open Tasks button is %v, not wide with its name", r)
	}
	if r, ok := tt.Find(locales.CommonTrash()); !ok || r.W != rowH {
		t.Errorf("Trash beside the open Tasks is %v, not an icon", r)
	}
}
