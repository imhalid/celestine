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
	screenSettings
	screenTrash
	screenTasks
	screenSearch
	screenTag
)

// paneState holds the active screen's state.
type paneState struct {
	screen screenKind

	page     *Page              // open page (screenPage)
	doc      *richtext.Document // its text
	title    string             // title field text
	coll     *Collection        // open collection (screenCollection)
	collName string             // its name field text
	search   string             // collection search field text
	fresh    bool               // page just created: title takes focus
	blank    bool               // page just created: title starts empty

	version  uint64
	length   int
	caretAt  int
	wrote    int
	edited   bool
	erased   int
	eraseDir int
	gone     string
	typed    string
	prevText richtext.Text
	editAt   time.Time
	dirty    bool

	searchQ     string
	searchFocus bool
	taskDue     int
	taskFilter  int
	taskList    *ui.ListState
	taskQuery   string
	taskColl    string
	taskKindF   string
	taskFolded  map[*Page]bool
	taskLeaving map[string]time.Time
	tag         string

	titleCaret   titleCaretSpec
	titleSeen    bool
	titleLen     int
	titleW       float32
	selPrevA     int
	selPrevC     int
	boxes        []richtext.ParagraphBox
	paras        paraTable
	linksH       float32
	dayH         float32
	focused      bool
	lastSave     string
	lastWords    int
	style        richtext.ParagraphStyle
	refocus      bool
	pageR        ui.Rect
	caretPara    int
	caretRel     float32
	caretTop     float32
	sel          selBar
	edPressed    bool
	pageScroll   *ui.ScrollState
	scrollR      ui.Rect
	headDragR    ui.Rect
	barInset     float32
	topSpace     float32
	headH        float32
	titleFocused bool
	retitle      titleEdit
	edH          float32
	revealWant   bool
	statsVer     uint64
	statWords    int
	statChars    int
	settingsTab  int
	settingsBack []int
	settingsFwd  []int
	calDay       time.Time
	calOpen      bool
	calNext      time.Time
	calGrid      ui.Rect
	calMonth     time.Time
	editorR      ui.Rect
	bulk         bulkState
	caretWin     ui.Rect
	find         finder
	grip         gripState

	tagHits   []tagHit
	tagSeen   []tagHit
	spellHits []spellHit
	spellSeen []spellHit
	linkHits  []linkHit
	linkSeen  []linkHit
	picHits   []picHit
	picSeen   []picHit
}

func newPaneState() *paneState {
	return &paneState{
		pageScroll: new(ui.ScrollState),
		taskList:   &ui.ListState{MoveAnimation: &rowGlide},
		grip:       gripState{para: -1},
	}
}

// show switches the active screen and resets screen-specific target fields.
func (pn *paneState) show(kind screenKind) {
	pn.screen = kind
	if kind != screenCollection {
		pn.coll = nil
	}
	if kind != screenTag {
		pn.tag = ""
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
	case screenSettings:
		return locales.CommonSettings()
	case screenTrash:
		return locales.CommonTrash()
	case screenTasks:
		return locales.CommonTasks()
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
	if pn.page != nil && pageFn(pn.page) {
		pn.page, pn.doc, pn.title, pn.dirty = nil, nil, "", false
	}
	if pn.coll != nil && collFn(pn.coll) {
		pn.show(screenPage)
	}
}

// screenView renders the single content area card and dispatches to the active screen.
func (a *app) screenView(c *ui.Context, th *richtext.Theme) {
	pn := a.pane()
	el := ui.Row(c).Grow(1).AlignItems(ui.Stretch)
	if !phone && a.wframe.on {
		cardBg := a.pageBg
		if a.glassLive(c) {
			cardBg = cardBg.Alpha(glassOpacity(c, 0.50))
		}
		a.frameCard(c, el, cardBg, a.cardR(), 1)
		el.Clip()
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
				case screenSettings:
					a.settingsScreen(c, pn)
				case screenTrash:
					a.trashView(c, pn)
				case screenTag:
					a.tagView(c, pn)
				case screenTasks:
					a.tasksView(c, pn)
				case screenSearch:
					a.searchView(c, pn)
				case screenCollection:
					if pn.coll != nil {
						a.collectionView(c, pn)
					} else {
						a.emptyState(c, iconPage, locales.PickAPage(), locales.OpenAPageFromTheTree(), "", nil)
					}
				default:
					a.emptyState(c, iconPage, locales.PickAPage(), locales.OpenAPageFromTheTree(), "", nil)
				}
			})
		})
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
