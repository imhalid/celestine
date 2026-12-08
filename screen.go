package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
)

// screenKind identifies the single screen shown in the window's content area.
type screenKind int

const (
	screenPage screenKind = iota
	screenCollection
	screenSearch
	screenTag
	screenHome    // the cross (cross.go)
	screenAccount // the account (accountscreen.go)
)

// paneState is the content area's state: the screen shown, where its parts were laid out, and the state of each
// screen, a struct of its own in that screen's file (#694). A screen's fields are promoted, so pn.page is the
// editor's and pn.taskQuery the tasks'; a function of one screen takes its state alone where it needs nothing else.
type paneState struct {
	screen screenKind
	// flyAt is when, in the window's time, a page came from the cross, its title flying into place (viewfly.go): its
	// caret waits for the flight
	flyAt time.Time

	pageR     ui.Rect // the row the screen is laid out in
	headDragR ui.Rect // the strip over it that drags the window, when there is no tab bar
	barInset  float32 // how far the screen's scroll bar keeps from the right
	topSpace  float32 // the room over a full-bleed screen, given to its own header

	editorState     // screenPage (page_editor.go)
	collectionState // screenCollection (views.go)
	calendarState   // the journal's calendar (calendarview.go)
	tasksState      // the tasks of a journal's day (tasks.go)
	searchState     // screenSearch (search.go)
	tagState        // screenTag (tags.go)
	crossState      // screenHome (cross.go)
}

func newPaneState() *paneState {
	return &paneState{screen: screenHome, editorState: newEditorState()}
}

// show switches the active screen; the collection and the tag shown are let go when their screen is left.
func (pn *paneState) show(kind screenKind) {
	pn.screen = kind
	if kind != screenCollection {
		pn.coll = nil
	}
	if kind != screenTag {
		pn.tagState = tagState{}
	}
}

// pane returns the single active view state, initializing it on first use.
func (a *app) pane() *paneState {
	if a.cur == nil {
		a.cur = newPaneState()
	}
	return a.cur
}

func (a *app) isInactivePane(_ *paneState) bool { return false }

func (a *app) noPage() bool { return a.noPageOf(a.pane()) }

func (a *app) noPageOf(pn *paneState) bool { return pn.screen != screenPage }

func (a *app) paneTitle() string { return a.paneTitleOf(a.pane()) }

func (a *app) paneTitleOf(pn *paneState) string {
	switch pn.screen {
	case screenAccount:
		return locales.AccountAccount()
	case screenSearch:
		return locales.CommonSearch()
	case screenTag:
		return "#" + pn.tag
	case screenCollection:
		if pn.coll != nil {
			return collDisplayName(pn.coll)
		}
	case screenPage:
		if pn.page != nil {
			return pn.page.Title
		}
	}
	return "Celestine"
}

// dropFromView clears the open page or collection if it was trashed or deleted.
func (a *app) dropFromView(pageFn func(*Page) bool, collFn func(*Collection) bool) {
	pn := a.pane()
	if a.propEditPage != nil && pageFn(a.propEditPage) {
		a.propEditing, a.propEditPage, a.propEditID = "", nil, ""
	}
	if pn.page != nil && pageFn(pn.page) {
		pn.page, pn.doc, pn.title, pn.dirty = nil, nil, "", false
	}
	if pn.coll != nil && collFn(pn.coll) {
		pn.show(screenPage)
	}
}

// screenView renders the single content area card and dispatches to the active screen.
// panelRoom is how the room for the side panel opens and closes, in the time of the panel's own coming (crossPanelIn).
var panelRoom = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1)}

func (a *app) screenView(c *ui.Context, th *richtext.Theme) {
	pn := a.pane()
	el := ui.Row(c.Key("screen")).Grow(1).AlignItems(ui.Stretch).Transition(screenFade)
	switch {
	case a.onWave(): // no card: the screen is on the wave, dimmed under it, as the PS3's were (#698)
		el.Clip()
	case !phone && a.wframe.on:
		a.frameCard(c, el, a.pageBg, a.cardR(), 1)
		el.Clip()
	default:
		el.Background(a.pageBg)
	}
	el.Children(func() {
		col := ui.Column(c.Key("pane:main")).Grow(1).MinWidth(0).Focusable().FocusRing(false).Role(ui.RoleRegion).Label(a.paneTitleOf(pn))
		col.Children(func() {
			fullBleed := (pn.screen == screenPage && pn.page != nil) || (pn.screen == screenCollection && pn.coll != nil)
			padX := pageMargin()
			if fullBleed {
				padX = 0
			}
			topPad := float32(pageTop - barH + 8)
			if phone {
				topPad = 12
			}
			if pn.screen == screenPage && pn.page != nil && a.coverKind(pn.page) != coverKindNone {
				topPad = 0
			}
			pn.barInset, pn.topSpace = 0, 0
			if fullBleed {
				pn.topSpace, topPad = topPad, 0
			}
			pn.headDragR = ui.Rect{}
			if h := a.noTabHeaderHeight(); h > 0 {
				topBar := ui.Box(c.Key("content-top-bar")).FillWidth().Height(h).Shrink(0).DragWindow()
				pn.headDragR = topBar.LayoutBounds()
			}
			pageRow := ui.Row(c).Grow(1).Justify(ui.Center).Padding(topPad, padX, 0, padX)
			defer func() { pn.pageR = pageRow.LayoutBounds() }()
			pageRow.Children(func() {
				if pn.screen == screenPage && pn.page != nil {
					a.pageView(c, pn, th)
					return
				}
				pn.focused = false
				switch pn.screen {
				case screenAccount:
					a.accountScreen(c, pn)
				case screenTag:
					a.tagView(c, pn)
				case screenSearch:
					a.searchView(c, pn)
				case screenCollection:
					a.collectionView(c, pn) // with no collection, the cross is shown instead (atHome)
				}
			})
		})
		// the side panel is beside the page, not over it: room is kept for it at the right, opening as it comes in,
		// and the text, centered in what is left, moves over to the left as the panel comes (sidePanel)
		room := float32(0)
		if a.panelShown() {
			room = a.panelWidth()
			if !a.onWave() { // the floating card, clear of the window's edge
				room += 14
			}
		}
		if w := el.AnimateTo("panel-room", room, panelRoom); w > 0.5 {
			ui.Box(c.Key("panel-room")).Width(w).Shrink(0)
		}
	})
	if b := el.LayoutBounds(); b.W > 0 {
		a.panesR = b
	}
}

// textOverlays draws overlays above the active page's editor.
func (a *app) textOverlays(c *ui.Context) {
	a.caretView(c)
	a.selectionBar(c)
	a.linkCardView(c)
	a.gutterView(c)
	a.taskBoxHits(c)
	a.subtaskChips(c)
	a.gripView(c)
	a.codeCopyView(c)
	a.slashView(c)
	a.dateEditView(c)
}
