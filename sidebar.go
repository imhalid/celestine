package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The window's chrome: our own title bar (the system's is hidden, its window
// controls kept) and the sidebar of collections and pages, which folds away
// and comes back on a spring. Motion follows mizan-go's rules: arrivals on a
// spring, sizes and places without a bounce past where they are going.

const (
	barH    = 24
	indentW = 14
	// rowBtn is a button at a row's end (its pin, its +), and rowBtnGap the room between two of them, the row's own gap.
	rowBtn    = 22
	rowBtnGap = 5
	// rowFadeW is how far a row's title fades out before the buttons that come over its end.
	rowFadeW = 14
)

// rowH is a row of the tree: taller on a phone, for a finger (updatePhone).
var rowH float32 = 30

var (
	// springSheet is the sidebar folding and unfolding: no bounce, a width.
	springSheet = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond}}
	// springTurn turns a chevron: a little life.
	springTurn = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.12}}
	// rowMove slides the rows below a branch that opens or closes, and fades hovers.
	rowMove = ui.ElementTransition{Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond}}, Position: true, Colors: true}
	// branch is a page's children coming and going: unfolding from nothing, fading.
	branch = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond}},
		Position:  true, Size: true,
		Enter: &ui.Motion{Collapse: true, Opacity: 0},
		Exit:  &ui.Motion{Collapse: true, Opacity: 0},
	}
	fadeQuick = ui.Animation{Duration: 140 * time.Millisecond}
	// rowStill and branchStill are the rows and branches in the frame a drop
	// applies: they are already shown where the drop puts them.
	rowStill    = ui.ElementTransition{Animation: rowMove.Animation, Colors: true}
	branchStill = ui.ElementTransition{Animation: branch.Animation, Enter: branch.Enter, Exit: branch.Exit}
)

// branch is the column of a collection's or a page's children: clipped as
// it unfolds and folds, but not while rows are dragged out of it and in. The
// clip reaches a little past its sides and its foot, so that the open row's
// shadow is not cut off at them, and only its square corners left showing. A
// fine vertical guide under the parent's chevron ties nested rows together.
func (a *app) branch(c *ui.Context, depth int) ui.Element {
	e := ui.Column(c)
	if a.drag.settle {
		e.Transition(branchStill)
	} else {
		e.Transition(branch)
	}
	if !a.moving() {
		e.ClipInset(-2, -12, -10, -12, 0)
	}
	lineX := 4 + float32(depth)*indentW + 7.5
	guide := a.sidePal.guideLine
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.H > 8 {
			p.Fill(ui.Rect{X: r.X + lineX, Y: r.Y + 2, W: 1, H: r.H - 6}, guide, 0.5)
		}
	})
	return e
}

// sidebarButton is the sidebar's button, in the same place whether the
// sidebar is shown or not: right of the window's controls.
func (a *app) sidebarButton(c *ui.Context) {
	h := a.headerHeight(c) // in a line with the header, as high as it
	left := a.titleBar(c).Left + barLead
	ui.Row(c.Key("sidebar-button")).Absolute().Left(left).Top((h - barBtn) / 2).Children(func() {
		a.sidebarButtons(c, left+3*barBtnW, h-4)
	})
}

// sidebarButtons are the sidebar's buttons: fold, back, forward, and the settings, whose menu opens at menuX,
// menuY in the window. Without the window's frame they sit over the sidebar's top (sidebarButton); in it, in the
// frame's top edge (windowframe.go).
func (a *app) sidebarButtons(c *ui.Context, menuX, menuY float32) {
	if a.barIcon(c, iconSidebar, locales.SidebarSidebar()) {
		a.toggleSidebar()
	}
	// back and forward, faint when there is nowhere to go
	for _, d := range []struct {
		dir   int
		glyph *ui.SVG
		label string
	}{{-1, iconBack, "back2"}, {1, iconChevron, "forward2"}} {
		ui.Box(c.Key(d.label)).Opacity(map[bool]float32{true: 1, false: 0.35}[a.canStep(d.dir)]).Children(func() {
			if a.barIcon(c, d.glyph, d.label) {
				a.step(d.dir)
			}
		})
	}
	// the settings: a short menu, with the dialog of all of them at its end
	if a.barIcon(c, iconSettings, locales.CommonSettings()) {
		a.gearMenu(menuX, menuY)
	}
}

// sideOnGround reports whether the sidebar lies on the window frame's ground without a card of its own: always in the
// frame, as a card behind it looked heavy (#489), and no setting gives it one (#629).
func (a *app) sideOnGround() bool { return a.wframe.on }

func (a *app) toggleSidebar() {
	a.sidebarClosed = !a.sidebarClosed
	a.settings.SidebarClosed = a.sidebarClosed
	a.saveSettings()
}

// sidebar lists the collections and their pages as a tree: a collection's +
// makes a page in it, a page's + a page under it. Folded, it is as wide as
// nothing; its content keeps its width and slides out under the clip.
func (a *app) sidebar(c *ui.Context) float32 {
	t := c.Theme()
	a.sidePal = makeSidePalette(t, ryugo.From(c).Colors.Accent)
	full := a.sidebarWidth()
	target := full
	history := a.tm.open && !a.tm.closing && !phone // the page's history is open: its timeline is here, the tree faded out
	closed := a.sidebarClosed && !history           // and a folded sidebar opens for it
	if closed {
		target = 0
	}
	sb := ui.Column(c).Clip()
	useGlass := a.glassLive(c)
	sideAlpha := float32(sidebarGlass)
	if useGlass {
		sideAlpha = glassOpacity(c, 0.42)
	}
	switch {
	case a.sideOnGround(): // no card: it lies on the frame's ground
	case a.wframe.on: // in the window's frame, a card of its own, the ground's tint coming through (windowframe.go)
		a.frameCard(c, sb, t.Surface.Alpha(sideAlpha), a.cardR(), 1)
	default:
		if useGlass {
			sb.Background(t.Surface.Alpha(sideAlpha))
		} else {
			sb.Background(t.Surface)
		}
	}
	if history {
		a.tmSide = tmSideState{days: a.tm.days, n: len(a.tm.vers), sel: a.tm.sel, title: a.tm.page.Title}
	}
	fade := sb.AnimateTo("history", map[bool]float32{true: 1}[history], fadeOver) // how far the timeline is in
	var w float32
	switch {
	case phone: // a drawer over the page: it slides in, as wide as it is (mobile.go)
		full = a.drawerWidth()
		in := float32(0)
		if a.drawerOpen {
			in = 1
		}
		k := sb.AnimateTo("in", in, springSheet)
		sb.Absolute().Left(0).Top(0).Bottom(0).Width(full).Translate(-full*(1-k), 0).Shadow(0, 0, 24, 0, ui.RGBA(0, 0, 0, 0.3*k))
		w = full * k
	case a.edge.sidebar: // dragged: it is where the pointer is, not on its way there
		w = sb.Jump("width", target)
		sb.Width(w)
	default:
		w = sb.AnimateTo("width", target, springSheet)
		sb.Width(w)
	}
	if w < 0.5 && closed && !phone {
		sb.Hidden(true)
	}
	sb.Children(func() {
		if !closed && !phone { // over the content, which is built first
			defer a.edgeGrip(c, "sidebar-grip", true, full, &a.settings.SidebarWidth, &a.edge.sidebar, sb)
		}
		ui.Column(c).Width(full).Grow(1).Children(func() {
			// The room of the window's controls: it moves the window too. On a phone, the drawer's head:
			// the app's name, and a cross that closes it.
			if phone {
				ui.Row(c.Key("drawer-head")).FillWidth().Height(a.headerHeight(c)).Padding(0, 8, 0, 18).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "celestine").FontSize(17).FontWeight(720).TextColor(t.Text).Grow(1)
					if a.iconButton(c, iconClose, locales.CommonCloseDrawer()) {
						a.drawerOpen = false
					}
				})
			} else {
				ui.Box(c.Key("sidebar-head-drag")).Height(a.contentTop(c) + a.noTabHeaderHeight()).DragWindow()
			}
			// the tree, and over it, while the page's history is open, the history's timeline: one fades as the other comes
			under := ui.Column(c.Key("sidebar-tree")).FillWidth().Grow(1).MinHeight(0)
			if fade > 0.005 {
				under.Opacity(1 - fade).Disabled(history).DimDisabled(false)
				defer a.tmTimeline(c, a.contentTop(c)+a.noTabHeaderHeight(), full, fade) // after the tree, over it
			}
			under.Children(func() {
				ui.Row(c).Padding(4, 10, 6, 18).AlignItems(ui.Center).Children(func() {
					// no COLLECTIONS over the list: a name of the user's own, if they gave one (#489)
					if name := strings.TrimSpace(a.settings.SidebarName); name != "" {
						ui.Text(c, name).FontSize(11).FontWeight(600).LetterSpacing(0.7).TextColor(t.TextMuted).MaxLines(1).Grow(1)
					} else {
						ui.Spacer(c)
					}
					if a.iconButton(c, iconCollapseAll, locales.SidebarCollapseAll()) {
						a.collapseAll()
					}
					if a.iconButton(c, iconPlus, locales.NewCollection()) {
						if coll, err := a.lib.NewCollection(msg("newCollection")); err == nil {
							a.newPage(coll, nil)
						} else {
							a.fail(err)
						}
					}
				})
				a.scrolled(c, "sidebar:133", nil, ui.Scroll(c).Grow(1), func() {
					if a.drag.dropped > 0 {
						a.drag.dropped--
					}
					a.settleDrop()
					tree := ui.Column(c).Padding(0, 8, 16, 8)
					a.drag.x, a.drag.y, a.drag.over = tree.PointerPosition()
					a.drag.x -= 8 // the rows start inside the padding
					a.well(c, tree)
					a.treeVirtual = a.treeCensus().rows >= treeVirtualFrom && !a.moving()
					a.rowsLast = append(a.rowsLast[:0], a.rows...)
					a.treeStepped = false
					a.treeStepNav(c)
					if b := a.bars[a.ps.paneKey(nil)+"/sidebar:133"]; b != nil { // where the tree is scrolled, after any step
						a.treeTop, a.treeView = b.st.Y, b.view
					}
					a.rows = a.rows[:0]
					a.rowsBuilt = 0
					tree.Children(func() { a.collectionRows(c) })
					a.aim()
					a.ghost(c)
				})
				a.trashRow(c) // the tasks and the trash, side by side, at the bottom whatever the list's length (#489)
			})
		})
	})
	a.sidebarR = sb.LayoutBounds()
	return w
}

// rowSpec is what a row of the tree shows and does.
type rowSpec struct {
	key, label string
	depth      int
	glyph      *ui.SVG
	tint       *ui.Color // the icon's color, when not muted
	name       string
	strong     bool
	selected   bool
	has, open  bool   // children, and whether they show
	plus       bool   // a + for a new page in it or under it
	pin        func() // a collection's pin, shown as the row is hovered
	pinned     bool
	item       any               // the page or collection, to rename it in place
	menu       func() []menuItem // what a right click offers
	sticky     bool              // a collection's row, which stays at the top while its pages scroll under it
	stuck      bool              // and it is held there now, over its pages
	today      bool              // the journal's page of today, which stands out (#685)
}

// rowState is how a row of the sidebar stands: at rest, under the pointer, pressed, or the one open.
type rowState int

const (
	rowRest rowState = iota
	rowHover
	rowPress
	rowOpen
	rowOpenHover
)

// sidePalette caches sidebar row colors and OKLCH gradients once per sidebar frame so treeRow, chevron and
// revealButton do not run OKLCH color mixing on every row of every frame.
type sidePalette struct {
	dark            bool
	text, accent    ui.Color
	none            ui.Color
	restText        ui.Color
	restCollText    ui.Color
	restIcon        ui.Color
	chevRest        ui.Color
	chevActive      ui.Color
	hoverBg         ui.Color
	hoverBorder     ui.Color
	hoverIcon       ui.Color
	pressBg         ui.Color
	pressBorder     ui.Color
	openBg          ui.Color
	openGrad        ui.LinearGradient
	openHoverGrad   ui.LinearGradient
	openBorder      ui.LinearGradient
	openHoverBorder ui.LinearGradient
	openInset       ui.Color
	openGlow        ui.Color
	guideLine       ui.Color
	stuckBg         ui.Color
	stuckHoverBg    ui.Color
	stuckBorder     ui.Color
	stuckShade      float32
	revealInk       ui.Color
	revealHoverBg   ui.Color
	revealHoverRim  ui.Color
	revealClear     ui.Color
	todayBg         ui.Color
	todayBorder     ui.Color
	todayText       ui.Color
	todayGlow       ui.Color
}

func makeSidePalette(t *ui.Theme, accent ui.Color) sidePalette {
	p := sidePalette{
		dark:         t.Dark,
		text:         t.Text,
		accent:       accent,
		none:         t.Text.Alpha(0),
		restText:     ryugo.Mix(t.TextMuted, t.Text, 0.56),
		restCollText: ryugo.Mix(t.TextMuted, t.Text, 0.76),
		restIcon:     ryugo.Mix(t.TextMuted, t.Text, 0.58),
		chevRest:     t.TextMuted.Alpha(0.75),
		chevActive:   ryugo.Mix(t.TextMuted, t.Text, 0.72),
		revealInk:    ryugo.Mix(t.TextMuted, t.Text, 0.72),
		revealClear:  accent.Alpha(0),
	}
	if t.Dark {
		base := ryugo.Mix(t.Surface.Alpha(1), t.Text, 0.09)
		openTop := ryugo.Mix(base, accent, 0.24)
		openBot := ryugo.Mix(t.Surface.Alpha(1), accent, 0.13)
		rimTop := ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.38)
		p.hoverIcon = ryugo.Mix(t.Text, accent, 0.48)
		p.hoverBg = ryugo.Mix(t.Text, accent, 0.34).Alpha(0.08)
		p.hoverBorder = ui.RGBA(255, 255, 255, 0.05)
		p.pressBg = ryugo.Mix(t.Text, accent, 0.45).Alpha(0.14)
		p.pressBorder = accent.Alpha(0.24)
		p.openBg = openTop
		p.openGrad = ryugo.InOklch(ui.LinearGradient{Angle: 180, From: openTop, To: openBot})
		p.openHoverGrad = ryugo.InOklch(ui.LinearGradient{Angle: 180, From: ryugo.Mix(openTop, t.Text, 0.05), To: ryugo.Mix(openBot, accent, 0.06)})
		p.openBorder = ui.LinearGradient{From: rimTop.Alpha(0.26), To: ui.RGBA(255, 255, 255, 0.055), Angle: 180}
		p.openHoverBorder = ui.LinearGradient{From: rimTop.Alpha(0.36), To: ui.RGBA(255, 255, 255, 0.09), Angle: 180}
		p.openInset = ui.RGBA(255, 255, 255, 0.10)
		p.openGlow = accent.Alpha(0.24)
		p.guideLine = t.Text.Alpha(0.08)
		p.stuckBg = ryugo.Mix(t.Surface.Alpha(1), t.Text, 0.06)
		p.stuckHoverBg = ryugo.Mix(p.stuckBg, accent, 0.14)
		p.stuckBorder = ui.RGBA(255, 255, 255, 0.08)
		p.stuckShade = 0.26
		p.revealHoverBg = accent.Alpha(0.18)
		p.revealHoverRim = accent.Alpha(0.22)
		p.todayBg = accent.Alpha(0.11)
		p.todayBorder = accent.Alpha(0.22)
		p.todayText = ryugo.Mix(t.Text, accent, 0.32)
		p.todayGlow = accent.Alpha(0.20)
	} else {
		openTop := ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.025)
		openBot := ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.09)
		p.hoverIcon = ryugo.Mix(t.Text, accent, 0.42)
		p.hoverBg = ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.10).Alpha(0.46)
		p.hoverBorder = accent.Alpha(0.09)
		p.pressBg = ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.16).Alpha(0.72)
		p.pressBorder = accent.Alpha(0.20)
		p.openBg = openTop
		p.openGrad = ryugo.InOklch(ui.LinearGradient{Angle: 180, From: openTop, To: openBot})
		p.openHoverGrad = ryugo.InOklch(ui.LinearGradient{Angle: 180, From: ui.RGB(255, 255, 255), To: ryugo.Mix(ui.RGB(255, 255, 255), accent, 0.125)})
		p.openBorder = ui.LinearGradient{From: accent.Alpha(0.16), To: accent.Alpha(0.28), Angle: 180}
		p.openHoverBorder = ui.LinearGradient{From: accent.Alpha(0.24), To: accent.Alpha(0.38), Angle: 180}
		p.openInset = ui.RGBA(255, 255, 255, 0.85)
		p.openGlow = accent.Alpha(0.10)
		p.guideLine = t.Text.Alpha(0.07)
		p.stuckBg = ryugo.Mix(t.Surface.Alpha(1), ui.RGB(255, 255, 255), 0.65)
		p.stuckHoverBg = ryugo.Mix(p.stuckBg, accent, 0.09)
		p.stuckBorder = accent.Alpha(0.14)
		p.stuckShade = 0.07
		p.revealHoverBg = accent.Alpha(0.13)
		p.revealHoverRim = accent.Alpha(0.18)
		p.todayBg = accent.Alpha(0.08)
		p.todayBorder = accent.Alpha(0.20)
		p.todayText = ryugo.Mix(t.Text, accent, 0.48)
		p.todayGlow = accent.Alpha(0.12)
	}
	return p
}

// sideRowLook gives a row of the sidebar the look of its state, and returns its words' and its icon's colors.
func (a *app) sideRowLook(r ui.Element, st rowState) (text, icon ui.Color) {
	p := &a.sidePal
	switch st {
	case rowOpen, rowOpenHover:
		grad, rim := p.openGrad, p.openBorder
		if st == rowOpenHover {
			grad, rim = p.openHoverGrad, p.openHoverBorder
		}
		r.Background(p.openBg).LinearGradient(grad).
			Border(1, p.none).BorderLinearGradient(rim).
			InsetShadow(0, 1, 0, 0, p.openInset)
		if p.dark {
			r.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.22)).Shadow(0, 4, 12, -2, ui.RGBA(0, 0, 0, 0.18))
		} else {
			r.Shadow(0, 1, 2, 0, p.openGlow).Shadow(0, 3, 10, -2, ui.RGBA(0, 0, 0, 0.055))
		}
		return p.text, p.accent
	case rowPress:
		r.Background(p.pressBg).Border(1, p.pressBorder)
		return p.text, p.accent
	case rowHover:
		r.Background(p.hoverBg).Border(1, p.hoverBorder)
		if !p.dark {
			r.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.025))
		}
		return p.text, p.hoverIcon
	}
	r.Background(p.none).Border(1, p.none)
	return p.restText, p.restIcon
}

// sidebarLabelCache avoids allocating a map[string]any and parsing ICU templates on every visible sidebar row on every
// frame (locales.CommonPageLabel / SidebarAddLabel / etc. are hot in treeRow). Templates are re-derived if the active
// locale changes.
type labelTemplate struct {
	locale         string
	prefix, suffix string
}

func (t *labelTemplate) format(build func(string) string, arg string) string {
	loc := i18n.Locale()
	if t.locale != loc {
		const sep = "\x00"
		s := build(sep)
		if before, after, ok := strings.Cut(s, sep); ok {
			t.prefix, t.suffix = before, after
		} else {
			t.prefix, t.suffix = s, ""
		}
		t.locale = loc
	}
	if t.suffix == "" {
		return t.prefix + arg
	}
	return t.prefix + arg + t.suffix
}

var (
	lblPage  labelTemplate
	lblColl  labelTemplate
	lblAdd   labelTemplate
	lblPin   labelTemplate
	lblUnpin labelTemplate
)

// selIndicator draws the leading accent pill on the selected sidebar row, springing in and out as selection moves.
func (a *app) selIndicator(c *ui.Context, key string, selected bool) {
	bar := ui.Box(c.Key("sel:" + key)).Absolute().Left(3).Top(0).Bottom(0).Width(3).
		AlignItems(ui.Center).Justify(ui.Center).PassThrough()
	k := bar.AnimateTo("on", b2f(selected), springTurn)
	if k <= 0.01 {
		return
	}
	bar.Children(func() {
		ui.Box(c).Width(3).Height(13 * k).Radius(2).Background(a.sidePal.accent.Alpha(k))
	})
}

// todayRowLook gives the journal's page of today, at rest, a soft accent ground and glow, so the day stands out among
// the others while it is not the one open (#685), and returns its words' and its icon's colors.
func (a *app) todayRowLook(r ui.Element) (text, icon ui.Color) {
	p := &a.sidePal
	r.Background(p.todayBg).Border(1, p.todayBorder).Shadow(0, 0, 10, -3, p.todayGlow)
	return p.todayText, p.accent
}

// stuckRowLook gives a collection's row held at the top of the tree, over its pages, a ground of its own, so that
// the rows scrolling under it do not show through: a chip a step off the sidebar with a soft shadow under it. The
// open row keeps its own chip, which is opaque already.
func (a *app) stuckRowLook(r ui.Element, st rowState) {
	if st == rowOpen || st == rowOpenHover {
		return
	}
	p := &a.sidePal
	ground := p.stuckBg
	if st == rowHover || st == rowPress {
		ground = p.stuckHoverBg
	}
	r.Background(ground).Border(1, p.stuckBorder).Shadow(0, 2, 8, -1, ui.RGBA(0, 0, 0, p.stuckShade))
}

// treeRow is a row of the tree: its chevron, icon and name - a field when
// it is being renamed - and a + that shows over its end while the row is hovered. A right
// click opens its menu. It reports a click on the row, the chevron and the +.
func (a *app) treeRow(c *ui.Context, s rowSpec) (row, chev, add bool) {
	t := c.Theme()
	c.Key(s.key)
	r := ui.Row(c).Height(rowH-2).Margin(1, 0).Padding(0, 6, 0, 4+float32(s.depth)*indentW).Gap(5).Radius(rad(8)).AlignItems(ui.Center).
		Label(s.label).Role(ui.RoleButton).Cursor(ui.CursorPointer).Focusable().FocusRing(false)
	a.contextOn(r, s.menu)
	if a.treeFocus != nil && a.treeFocus == s.item { // the arrow keys came here
		r.Focus()
		a.treeFocus = nil
		a.treeHeld = true
	}
	if r.Focused() && s.item != nil && !(a.renaming == s.item) {
		a.treeHeld = true
		a.treeKeys(r, s.item)
	}
	if a.drag.settle { // the drop: the rows are where they were shown
		r.Transition(rowStill)
	} else {
		r.Transition(rowMove)
	}
	pinHit := false
	hover := r.Hovered() && !a.moving()
	renaming := s.item != nil && a.renaming == s.item
	a.placeRow(c, r, len(a.rows), s.item)
	a.rowsBuilt++
	switch x := s.item.(type) {
	case *Page:
		a.rows = append(a.rows, treeEntry{page: x})
		if !renaming {
			a.dragRow(c, r, x)
		}
	case *Collection:
		a.rows = append(a.rows, treeEntry{coll: x})
		if !renaming {
			a.collDrag(r, x)
		}
	}
	st := rowRest
	switch {
	case s.selected && hover:
		st = rowOpenHover
	case s.selected:
		st = rowOpen
	case hover && r.Pressed():
		st = rowPress
	case hover:
		st = rowHover
	}
	textC, iconC := a.sideRowLook(r, st)
	if st == rowRest && s.strong {
		textC = a.sidePal.restCollText
	}
	switch {
	case s.today && st == rowRest:
		textC, iconC = a.todayRowLook(r)
	case s.today && (st == rowHover || st == rowPress):
		iconC = a.sidePal.accent
	}
	if s.sticky {
		r.Sticky().Top(0)
	}
	if s.stuck {
		a.stuckRowLook(r, st)
	}
	if renaming {
		r.Background(a.pageBg).Border(1, t.Accent)
	}
	r.Children(func() {
		a.selIndicator(c, s.key, s.selected && !renaming)
		chev = a.chevron(c, s.has, s.open, st != rowRest)
		if s.tint != nil { // a collection's own color
			iconC = *s.tint
		}
		ui.Icon(c, s.glyph).Width(15).Height(15).TextColor(iconC)
		if renaming {
			a.renameField(c)
			return
		}
		tx := ui.Text(c, s.name).FontSize(14).MaxLines(1).TruncateMiddle().Grow(1).MinWidth(0).TextColor(textC)
		switch {
		case s.strong && s.selected:
			tx.FontWeight(640)
		case s.strong: // a collection: a heading of the tree
			tx.FontWeight(600)
		case s.selected, s.today:
			tx.FontWeight(560)
		}
		n := 0 // the buttons at the row's end
		if s.pin != nil {
			n++
		}
		if s.plus {
			n++
		}
		if n == 0 {
			return
		}
		endW := float32(n)*rowBtn + float32(n-1)*rowBtnGap
		if s.pinned { // a pin that always shows keeps its room, and the + beside it
			ui.Box(c).Width(endW).Height(rowBtn)
		} else { // the title runs under the buttons and fades out as they come in
			k := tx.AnimateTo("reveal", map[bool]float32{true: 1}[hover], fadeQuick)
			if w := tx.Bounds().W; k > 0.005 && w > endW {
				end := 1 - (endW-5)/w // the buttons' left edge, less the row's gap
				from := max(end-rowFadeW/w, 0)
				black := ui.RGB(0, 0, 0)
				tx.MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: black, At: from}, {Color: black.Alpha(1 - k), At: end}, {Color: black.Alpha(1 - k), At: 1}}})
			}
		}
		// The buttons lie over the row's end rather than in its line, so they keep no room from the title.
		ui.Row(c.Key("end:" + s.key)).Absolute().Top(0).Bottom(0).Right(6).Gap(rowBtnGap).AlignItems(ui.Center).Children(func() {
			if s.pin != nil { // pinned: its pin shows and takes it off; not: it shows as the row is hovered
				c.Key("pin:" + s.key)
				if s.pinned {
					b := ui.Box(c).Width(rowBtn).Height(rowBtn).Radius(rad(6)).AlignItems(ui.Center).Justify(ui.Center).Label(lblUnpin.format(locales.SidebarUnpinLabel, s.name)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					if b.Hovered() {
						b.Background(t.SurfacePressed)
					}
					b.Children(func() { ui.Icon(c, iconPinned).Width(15).Height(15).TextColor(ryugo.From(c).Colors.Accent) })
					if b.Clicked() {
						pinHit = true
						a.later(s.pin)
					}
				} else if a.revealButton(c, iconPin, lblPin.format(locales.SidebarPinLabel, s.name), hover) {
					pinHit = true
					a.later(s.pin)
				}
			}
			if s.plus {
				add = a.revealButton(c, iconPlus, lblAdd.format(locales.SidebarAddLabel, s.name), hover)
			}
		})
	})
	switch x := s.item.(type) { // the keys' letters can press it
	case *Page:
		a.kbMark(r, "tree:"+x.Dir, false, func() { a.open(x) })
	case *Collection:
		a.kbMark(r, "tree:"+x.Dir, false, func() { a.openCollection(x) })
	}
	clicked := r.Clicked()
	if clicked && a.drag.dropped > 0 { // the press was a drag, not a click
		clicked = false
	}
	if clicked && s.item != nil && a.cdrag.dropped == s.item {
		clicked = false
		a.cdrag.dropped = nil
	}
	if r.Hovered() == false && a.cdrag.dropped == s.item {
		a.cdrag.dropped = nil
	}
	if !renaming && a.drag.dropped == 0 && r.DoubleClicked() { // a double click renames, as in a file manager (#266)
		switch x := s.item.(type) {
		case *Page:
			a.startRename(x, x.Title)
		case *Collection:
			a.startRename(x, collDisplayName(x))
		}
	}
	return clicked && !chev && !add && !renaming && !pinHit, chev, add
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

func (a *app) collectionRow(c *ui.Context, coll *Collection) {
	var tint *ui.Color
	if col, ok := colorOf(ryugo.From(c), coll.Color); ok {
		tint = &col
	}
	name := collDisplayName(coll)
	sticky := coll.Open && len(coll.Pages) > 0 && !a.moving() && !a.cdrag.active
	top, n := float32(len(a.rows))*rowH, float32(collRows(coll))*rowH // where its rows lie in the tree
	row, chev, add := a.treeRow(c, rowSpec{key: "coll:" + coll.Dir, sticky: sticky, stuck: sticky && a.treeTop > top+0.5 && a.treeTop < top+n, label: lblColl.format(locales.CommonCollectionLabel, name), glyph: collGlyph(coll), tint: tint, name: name,
		strong: true, selected: coll == a.pane().coll, has: len(coll.Pages) > 0, open: coll.Open, plus: !coll.Dynamic(), item: coll,
		pin: func() { a.pinCollection(coll, !coll.Pinned) }, pinned: coll.Pinned,
		menu: func() []menuItem { return a.collectionMenu(coll) }})
	switch {
	case add:
		a.newPage(coll, nil)
	case chev:
		coll.Open = !coll.Open
	case row:
		a.treeNav, a.treeHeld, a.treeFocus = true, true, any(coll)
		a.openCollection(coll)
	}
}

func (a *app) pageRow(c *ui.Context, p *Page) {
	row, chev, add := a.treeRow(c, rowSpec{key: "page:" + p.Dir, label: lblPage.format(locales.CommonPageLabel, p.Title), depth: p.Depth() + 1, glyph: iconPage, name: p.Title,
		selected: p == a.pane().page && !a.noPage(), has: len(p.Children) > 0, open: p.Open, plus: p.Coll.SubPages, item: p,
		today: p.Coll.Journal && p.Parent == nil && sameDay(dayOf(p), a.treeToday),
		menu:  func() []menuItem { return a.pageMenu(p, true) }})
	switch {
	case add:
		a.newPage(p.Coll, p)
	case chev:
		p.Open = !p.Open
	case row:
		a.treeNav, a.treeHeld, a.treeFocus = true, true, any(p)
		a.open(p)
	}
	c.Key("kids:" + p.Dir)
	if p.Open && len(p.Children) > 0 {
		a.branch(c, p.Depth()+1).Children(func() { a.pageRows(c, p.Children) })
	}
}

// The tree is virtual: a row far from what the sidebar shows is not built, a gap as tall as the rows
// it stands for is, one for each run of them. The rows are of one height (rowH), so where a row is
// is its place in the list; the list (a.rows) still has every row, for the arrow keys and the drag.
// A small tree, a drag, a row being renamed or given the focus are built as they are.

const (
	treeVirtualFrom = 100 // rows: virtualize early so medium libraries keep 60 FPS
	treeMargin      = 0.6 // views of room built above and below what shows
)

// collectionRows builds the rows of the collections, with their open pages, and gaps for those far from view: a
// library of thousands of collections built a row for each at every frame, most of a frame's time (#581).
func (a *app) collectionRows(c *ui.Context) {
	a.sortJournals()
	now := a.clock().In(time.Local)
	a.treeToday = startOfDay(now)
	for _, coll := range a.lib.Collections {
		if coll.Journal && coll.Open {
			// drawn again as the date changes, so the highlight moves to the new day in a window left alone (#685)
			c.After(a.treeToday.AddDate(0, 0, 1).Sub(now) + time.Second)
			break
		}
	}
	gap, gapKey := 0, ""
	flush := func() {
		if gap > 0 {
			ui.Box(c.Key("coll-gap:" + gapKey)).FillWidth().Height(float32(gap) * rowH)
			gap = 0
		}
	}
	for _, coll := range a.lib.Collections {
		n := collRows(coll)
		if a.treeVirtual && a.rowsAway(len(a.rows), n) && !a.mustBuildColl(coll) {
			if gap == 0 {
				gapKey = coll.Dir
			}
			a.rows = append(a.rows, treeEntry{coll: coll})
			if coll.Open {
				for _, p := range coll.Pages {
					a.noteRows(p)
				}
			}
			gap += n
			continue
		}
		flush()
		// A collection and its pages in a column of their own, so that its row stays at the top while its pages
		// scroll under it, and goes as the next collection comes up (#354).
		// The column moves as a row does, so that the rows below a collection folded slide up as they did.
		group := ui.Column(c.Key("coll-group:" + coll.Dir)).FillWidth()
		if a.drag.settle {
			group.Transition(rowStill)
		} else {
			group.Transition(rowMove)
		}
		group.Children(func() {
			a.collectionRow(c, coll)
			c.Key("coll-kids:" + coll.Dir)
			if coll.Open && len(coll.Pages) > 0 {
				a.branch(c, 0).Children(func() { a.pageRows(c, coll.Pages) })
			}
		})
	}
	flush()
}

// collRows is how many rows collection c and its open pages take.
func collRows(c *Collection) int {
	n := 1
	if c.Open {
		for _, p := range c.Pages {
			n += openRows(p)
		}
	}
	return n
}

// mustBuildColl reports whether the rows of collection c are built wherever they are: it, or a page in it, is being
// renamed or is to have the focus.
func (a *app) mustBuildColl(c *Collection) bool {
	if a.renaming == nil && a.treeFocus == nil {
		return false
	}
	if a.renaming == any(c) || a.treeFocus == any(c) {
		return true
	}
	if c.Open {
		for _, p := range c.Pages {
			if a.mustBuild(p) {
				return true
			}
		}
	}
	return false
}

// pageRows builds the rows of pages, and their open children's, and gaps for those far from view.
func (a *app) pageRows(c *ui.Context, pages []*Page) {
	gap, gapKey := 0, ""
	flush := func() {
		if gap > 0 {
			ui.Box(c.Key("gap:" + gapKey)).FillWidth().Height(float32(gap) * rowH)
			gap = 0
		}
	}
	for _, p := range pages {
		n := openRows(p)
		if a.treeVirtual && a.rowsAway(len(a.rows), n) && !a.mustBuild(p) {
			if gap == 0 {
				gapKey = p.Dir
			}
			a.noteRows(p)
			gap += n
			continue
		}
		flush()
		a.pageRow(c, p)
	}
	flush()
}

// openRows is how many rows p and its open children take.
func openRows(p *Page) int {
	n := 1
	if p.Open {
		for _, ch := range p.Children {
			n += openRows(ch)
		}
	}
	return n
}

// noteRows puts p and its open children in the list of rows, without building them.
func (a *app) noteRows(p *Page) {
	a.rows = append(a.rows, treeEntry{page: p})
	if p.Open {
		for _, ch := range p.Children {
			a.noteRows(ch)
		}
	}
}

// rowsAway reports whether the n rows from the i-th are all far from what the sidebar shows.
func (a *app) rowsAway(i, n int) bool {
	top, view := a.treeTop, a.treeView
	if view <= 0 {
		view = 1200
	}
	from, to := float32(i)*rowH, float32(i+n)*rowH
	return to < top-treeMargin*view || from > top+view+treeMargin*view
}

// mustBuild reports whether the rows of p are built wherever they are: it, or a page under it, is being
// renamed or is to have the focus.
func (a *app) mustBuild(p *Page) bool {
	if a.renaming == nil && a.treeFocus == nil { // nothing is: asked of every page at every frame, it walked them all (#204)
		return false
	}
	var has func(q *Page) bool
	has = func(q *Page) bool {
		if a.renaming == any(q) || a.treeFocus == any(q) {
			return true
		}
		if q.Open {
			for _, ch := range q.Children {
				if has(ch) {
					return true
				}
			}
		}
		return false
	}
	return has(p)
}

// trashPage moves p to the library's trash; when it, or a page under it, is
// open, the page above it opens, or the collection. A day of the journal is not moved, and the writer is told.
func (a *app) trashPage(p *Page) {
	if a.journalDay(p) { // a day of the journal stays (#631)
		a.say(toastWarn, locales.JournalDayCannotBeTrashed())
		return
	}
	a.noteDeleted()
	open := pageUnder(a.pane().page, p)
	a.flushPanes()
	if open {
		a.flush()
	}
	item, err := a.lib.TrashPage(p)
	if err != nil {
		a.fail(err)
		return
	}
	a.trashed = item
	a.dropFromPanes(func(q *Page) bool { return pageUnder(q, p) }, func(*Collection) bool { return false })
	if open {
		a.pane().page, a.pane().doc = nil, nil
		if p.Parent != nil {
			a.open(p.Parent)
		} else {
			a.openCollection(p.Coll)
		}
	}
}

// pageUnder says whether q is p, or a page below it.
func pageUnder(q, p *Page) bool {
	for ; q != nil; q = q.Parent {
		if q == p {
			return true
		}
	}
	return false
}

// trashCollection moves c to the library's trash, and shows another one's first page.
func (a *app) trashCollection(c *Collection) {
	if c.Journal {
		a.say(toastWarn, locales.TheJournalCannotBeMovedTo())
		return
	}
	if a.pane().page != nil && a.pane().page.Coll == c {
		a.flush()
		a.pane().page, a.pane().doc = nil, nil
	}
	item, err := a.lib.TrashCollection(c)
	if err != nil {
		a.fail(err)
		return
	}
	a.trashed = item
	a.dropFromPanes(func(*Page) bool { return false }, func(x *Collection) bool { return x == c })
	if a.pane().coll == c {
		a.pane().coll = nil
	}
	if a.pane().page == nil && a.pane().coll == nil {
		for _, o := range a.lib.Collections {
			a.openCollection(o)
			break
		}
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

// sidebarButtonsW is the room of the sidebar's buttons: four of them, side by side, and the room before them.
const sidebarButtonsW = 4*barBtnW + barLead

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

// revealButton is an icon button that fades in while its row is hovered. Its icon is a step from the muted toward
// the text, to be seen over the row's words; under the pointer it gets a light ground of the theme's accent, and
// its icon the accent itself, the same on a row at rest, hovered or open.
func (a *app) revealButton(c *ui.Context, glyph *ui.SVG, label string, shown bool) bool {
	p := &a.sidePal
	b := ui.Box(c).Width(rowBtn).Height(rowBtn).Radius(rad(6)).AlignItems(ui.Center).Justify(ui.Center).Label(label).Role(ui.RoleButton).
		Cursor(ui.CursorPointer)
	op := b.AnimateTo("shown", map[bool]float32{true: 1, false: 0}[shown], fadeQuick)
	b.Opacity(op)
	if op > 0.005 || shown {
		b.Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
		ink := p.revealInk
		if b.Hovered() {
			b.Background(p.revealHoverBg).Border(1, p.revealHoverRim)
			ink = p.accent
		} else {
			b.Background(p.revealClear).Border(1, p.revealClear)
		}
		b.Children(func() { ui.Icon(c, glyph).Width(16).Height(16).TextColor(ink) })
	}
	return b.Clicked()
}

var iconCollapseAll = icon(`<path d="m7.5 11.5 4.5-4.5 4.5 4.5M7.5 17.5l4.5-4.5 4.5 4.5"/>`)

// collapseAll folds every collection and page of the tree (not closing
// anything: what is open stays open).
func (a *app) collapseAll() {
	var fold func(p *Page)
	fold = func(p *Page) {
		p.Open = false
		for _, ch := range p.Children {
			fold(ch)
		}
	}
	for _, c := range a.lib.Collections {
		c.Open = false
		for _, p := range c.Pages {
			fold(p)
		}
	}
}

var iconPinned = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` +
	`<path d="M12 16.5V21"/><path d="M9.2 10.3a2 2 0 0 1-1.1 1.8l-1.7.9a2 2 0 0 0-1.1 1.8v.2a1 1 0 0 0 1 1h11.4a1 1 0 0 0 1-1v-.2a2 2 0 0 0-1.1-1.8l-1.7-.9a2 2 0 0 1-1.1-1.8V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H9a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`))

// ---- sorting collections by hand

// collDragState is a collection row being dragged to another place.
type collDragState struct {
	coll    *Collection
	moved   float32
	active  bool
	before  *Collection // it goes before this one; nil: last of its kind
	dropped any         // the row just let go: the click that ends the drag is not one
	pos     ui.Point    // the pointer, in the window
	dock    bool        // over the panes: let go, it opens there, in the Dock
}

// collDrag follows the press on a collection's row: dragged, the line shows
// where it would go among those pinned as it is, or among the others; let go
// it goes there.
func (a *app) collDrag(r ui.Element, coll *Collection) {
	cd := &a.cdrag
	if a.collRects == nil {
		a.collRects = map[*Collection]ui.Rect{}
	}
	a.collRects[coll] = r.LayoutBounds()
	dx, dy, pressed := r.Dragged()
	switch {
	case pressed && a.drag.page == nil && (cd.coll == nil || cd.coll == coll):
		if cd.coll != coll {
			*cd = collDragState{coll: coll}
		}
		if cd.moved += abs32(dx) + abs32(dy); cd.moved > 6 {
			cd.active = true
		}
		if cd.active {
			px, py, _ := r.PointerPosition()
			b := r.LayoutBounds()
			y := b.Y + py
			cd.pos = ui.Point{X: b.X + px, Y: y}
			cd.before = nil
			if cd.dock = a.carryDock(place{"coll", coll.Dir}, collDisplayName(coll), collGlyph(coll), cd.pos); cd.dock {
				break // over the panes: the Dock's, not the list's
			}
			for _, g := range a.lib.Collections {
				if g == coll || g.Pinned != coll.Pinned {
					continue
				}
				if rc, ok := a.collRects[g]; ok && y < rc.Y+rc.H/2 {
					cd.before = g
					break
				}
			}
		}
	case !pressed && cd.coll == coll:
		if cd.active && a.letCarry() { // let go over the panes: the Dock places it
			cd.dropped = coll
		} else if cd.active {
			before := cd.before
			a.later(func() { // not while the tree is being built from the list it changes
				if err := a.lib.MoveCollectionBefore(coll, before); err != nil {
					a.fail(err)
				}
			})
			cd.dropped = coll
		}
		cd.coll, cd.active, cd.moved, cd.before, cd.dock = nil, false, 0, nil, false
	}
}

// collDragView draws the line where the collection dragged would go.
func (a *app) collDragView(c *ui.Context) {
	cd := &a.cdrag
	if !cd.active || cd.coll == nil {
		return
	}
	if cd.dock { // over the panes: its name by the pointer, the Dock showing where it would go
		a.carryChip(c, cd.pos)
		return
	}
	var y float32
	var group []*Collection
	for _, g := range a.lib.Collections {
		if g.Pinned == cd.coll.Pinned && g != cd.coll {
			group = append(group, g)
		}
	}
	switch {
	case cd.before != nil:
		y = a.collRects[cd.before].Y - 2
	case len(group) > 0:
		last := a.collRects[group[len(group)-1]]
		y = last.Y + last.H + 2
		if group[len(group)-1].Open {
			return // under its pages: no line
		}
	default:
		return
	}
	cl := ryugo.From(c).Colors
	ui.Overlay(c, func() {
		ui.Box(c.Key("coll-drop")).Absolute().Left(14).Top(y).Size(a.sidebarWidth()-28, 2).Radius(rad(1)).Background(cl.Accent)
	})
}

// ---- the keys in the tree

// treeStepNav handles ↑ / ↓ / Enter before the sidebar rows are built so stepping across notes (never collections)
// opens the target note, scrolls it into view, and moves focus in the same frame with zero lag (#672).
func (a *app) treeStepNav(c *ui.Context) {
	pn := a.pane()
	if !a.treeNav || a.sidebarClosed || a.renaming != nil || a.modal() || a.ctx.open || a.tm.open || a.kb.normal || c.FocusTakesText() {
		return
	}
	if pn.tasksOpen || pn.trashOpen || pn.filesOpen || pn.searchOpen || pn.settingsOpen || pn.statsScreen || pn.profileScreen {
		return
	}
	switch {
	case c.Shortcut(0, ui.KeyDown):
		a.treeStepped = true
		a.stepNote(1)
	case c.Shortcut(0, ui.KeyUp):
		a.treeStepped = true
		a.stepNote(-1)
	case c.Shortcut(0, ui.KeyEnter):
		if pn.page != nil && !a.noPage() {
			a.treeStepped = true
			a.treeNav, a.treeHeld, a.treeFocus = false, false, nil
			pn.refocus = true
		}
	}
}

// treeCurrent returns the currently focused or open tree item for arrow navigation.
func (a *app) treeCurrent() any {
	if a.treeFocus != nil {
		return a.treeFocus
	}
	pn := a.pane()
	if pn.page != nil && !a.noPage() {
		return any(pn.page)
	}
	if pn.coll != nil {
		return any(pn.coll)
	}
	return nil
}

// stepNote moves to the next (dir > 0) or previous (dir < 0) visible page in the sidebar, skipping collections,
// opens it immediately, keeps sidebar focus, and scrolls it into view.
func (a *app) stepNote(dir int) {
	a.stepNoteFrom(a.treeCurrent(), dir)
}

func (a *app) stepNoteFrom(item any, dir int) {
	if len(a.rowsLast) == 0 || dir == 0 {
		return
	}
	idx := -1
	if item != nil {
		for i, e := range a.rowsLast {
			if (e.page != nil && any(e.page) == item) || (e.coll != nil && any(e.coll) == item) {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		if dir > 0 {
			idx = -1
		} else {
			idx = len(a.rowsLast)
		}
	}
	for j := idx + dir; j >= 0 && j < len(a.rowsLast); j += dir {
		if p := a.rowsLast[j].page; p != nil {
			a.treeNav, a.treeHeld, a.treeFocus = true, true, any(p)
			a.scrollTreeRowIntoView(j)
			a.open(p)
			return
		}
	}
}

// scrollTreeRowIntoView keeps row j comfortably visible in the sidebar scroll viewport, clear of any sticky
// collection header at the top.
func (a *app) scrollTreeRowIntoView(j int) {
	b := a.bars[a.ps.paneKey(nil)+"/sidebar:133"]
	if b == nil || b.view <= 0 {
		return
	}
	top := float32(j) * rowH
	bot := top + rowH
	if top < b.st.Y+rowH { // keep one row of room for a sticky collection header
		b.st.Y = max(0, top-rowH)
	} else if bot > b.st.Y+b.view-8 {
		b.st.Y = bot - b.view + 8
	}
}

// treeKeys moves through the tree with the arrows, from the row focused: ↑ ↓
// step strictly across notes (skipping collections); → opens a branch or steps
// into its first child note; ← folds a branch or steps up to its parent note;
// Enter moves focus into the open note's editor.
func (a *app) treeKeys(r ui.Element, item any) {
	if !a.treeStepped {
		switch {
		case r.Shortcut(0, ui.KeyDown):
			a.treeStepped = true
			a.stepNoteFrom(item, 1)
			return
		case r.Shortcut(0, ui.KeyUp):
			a.treeStepped = true
			a.stepNoteFrom(item, -1)
			return
		case r.Shortcut(0, ui.KeyEnter):
			if p, ok := item.(*Page); ok {
				a.treeStepped = true
				a.treeNav, a.treeHeld, a.treeFocus = false, false, nil
				a.open(p)
				a.pane().refocus = true
				return
			}
		}
	}
	switch {
	case r.Shortcut(0, ui.KeyRight):
		switch x := item.(type) {
		case *Collection:
			x.Open = true
		case *Page:
			if len(x.Children) > 0 {
				if !x.Open {
					x.Open = true
				} else {
					a.treeNav, a.treeHeld, a.treeFocus = true, true, any(x.Children[0])
					a.open(x.Children[0])
				}
			}
		}
	case r.Shortcut(0, ui.KeyLeft):
		switch x := item.(type) {
		case *Collection:
			x.Open = false
		case *Page:
			switch {
			case x.Open && len(x.Children) > 0:
				x.Open = false
			case x.Parent != nil:
				a.treeNav, a.treeHeld, a.treeFocus = true, true, any(x.Parent)
				a.open(x.Parent)
			}
		}
	}
}

// ---- what the tree is like, kept

// treeSig is a number for what is open in the tree, closed branches too, to see it changed.
func (a *app) treeSig() uint64 {
	var h uint64 = 14695981039346656037
	mix := func(s string) {
		for i := 0; i < len(s); i++ {
			h = (h ^ uint64(s[i])) * 1099511628211
		}
		h = (h ^ 0xff) * 1099511628211
	}
	var walk func(ps []*Page)
	walk = func(ps []*Page) {
		for _, p := range ps {
			if p.Open {
				mix(p.Dir)
			}
			walk(p.Children)
		}
	}
	for _, c := range a.lib.Collections {
		if c.Open {
			mix(c.Dir)
		}
		walk(c.Pages)
	}
	return h
}

// census is what one walk through the tree's shown rows finds, once a frame: how many there are (the collections
// and their open pages). Closed branches are not walked: a tree of 40 000 pages took a third of a millisecond a frame
// when they were (#204).
type census struct {
	rows  int
	frame uint64
}

// treeCensus is the tree's census, this frame.
func (a *app) treeCensus() census {
	if a.census.frame == a.frameSeq && a.frameSeq != 0 {
		return a.census
	}
	rows := 0
	var walk func(ps []*Page)
	walk = func(ps []*Page) {
		for _, p := range ps {
			rows++
			if p.Open {
				walk(p.Children)
			}
		}
	}
	for _, c := range a.lib.Collections {
		rows++
		if c.Open {
			walk(c.Pages)
		}
	}
	a.census = census{rows: rows, frame: a.frameSeq}
	return a.census
}

// treeKeepEvery is how often what is open in the tree is looked at to be kept: the look walks every page, closed
// branches too, and a branch opened is kept within a second, and at once when the app quits (#204).
const treeKeepEvery = time.Second

// keepTree keeps what is open in the tree in the settings, when it changed; now looks at once, as the app quits,
// rather than once a treeKeepEvery.
func (a *app) keepTree(now bool) {
	t := a.clock()
	if !now && t.Sub(a.treeKeptAt) < treeKeepEvery && !a.treeKeptAt.After(t) {
		return
	}
	a.treeKeptAt = t
	if sig := a.treeSig(); sig != a.treeSigSeen {
		first := a.treeSigSeen == 0
		a.treeSigSeen = sig
		if first && !a.settings.TreeSaved {
			return // what the library starts with is not a choice
		}
		var open []string
		var walk func(ps []*Page)
		walk = func(ps []*Page) {
			for _, p := range ps {
				if p.Open {
					open = append(open, p.Dir)
				}
				walk(p.Children)
			}
		}
		for _, c := range a.lib.Collections {
			if c.Open {
				open = append(open, c.Dir)
			}
			walk(c.Pages)
		}
		a.settings.TreeOpen, a.settings.TreeSaved = open, true
		a.saveSettings()
	}
}

// applyTree opens what the settings say was open, and the sidebar as it was.
func (a *app) applyTree() {
	a.sidebarClosed = a.settings.SidebarClosed
	if !a.settings.TreeSaved {
		a.collapseBigLibrary()
		return
	}
	open := map[string]bool{}
	for _, d := range a.settings.TreeOpen {
		open[d] = true
	}
	var walk func(ps []*Page)
	walk = func(ps []*Page) {
		for _, p := range ps {
			p.Open = open[p.Dir]
			walk(p.Children)
		}
	}
	for _, c := range a.lib.Collections {
		c.Open = open[c.Dir]
		walk(c.Pages)
	}
}

// later has fn done once the view is built: what changes the list the tree is
// made from is not done while it is being made from it.
func (a *app) later(fn func()) { a.afterView = append(a.afterView, fn) }

// runLater does what was left for after the view.
func (a *app) runLater() {
	fns := a.afterView
	a.afterView = nil
	for _, fn := range fns {
		fn()
	}
}

// bigLibraryPages is how many pages a library has, over which it starts with
// its collections closed: the tree is built of a row for every page of an open
// collection, each frame, and a library started in a mass of 7000 rows took
// most of a second to draw one frame.
const bigLibraryPages = 300

// collapseBigLibrary closes the collections of a big library that has no tree
// of its own yet (settings.TreeSaved), but the one of the page open.
func (a *app) collapseBigLibrary() {
	n := 0
	for _, c := range a.lib.Collections {
		n += len(c.All())
	}
	if n <= bigLibraryPages {
		return
	}
	for _, c := range a.lib.Collections {
		c.Open = a.pane().page != nil && a.pane().page.Coll == c
	}
}
