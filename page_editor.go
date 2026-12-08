package main

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	caretfx "github.com/imhalid/celestine/internal/caret"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// editorState is the page screen's state (screenPage): the page open, its editor's text, what was typed into it
// since the last frame, where its parts were drawn, and the hits of its overlays (#694).
type editorState struct {
	page  *Page              // open page
	doc   *richtext.Document // its text
	raw   rawState           // its tables and callouts, drawn as what they say or shown as Markdown (rawview.go)
	head  xmbNavState        // the arrows' stops of its head: the title, the properties' values, its buttons (headNav)
	foot  xmbNavState        // the arrows' stops under its text: day extras and backlinks (footNav)
	title string             // title field text
	fresh bool               // page just created: title takes focus
	blank bool               // page just created: title starts empty

	// what the last frame saw of the text, for what was typed since (track)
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

	titleCaret   titleCaretSpec
	titleSeen    bool
	titleLen     int
	titleW       float32
	titleFocused bool
	retitle      titleEdit
	selPrevA     int
	selPrevC     int
	boxes        []richtext.ParagraphBox
	paras        paraTable
	linksH       float32
	dayH         float32
	headH        float32
	edH          float32
	focused      bool
	refocus      bool
	revealWant   bool
	lastSave     string
	lastWords    int
	style        richtext.ParagraphStyle
	caretPara    int
	caretRel     float32
	caretTop     float32
	caretWin     ui.Rect
	railY, railH float32   // active paragraph light rail position & height (drawActiveBlockRail)
	railAt       time.Time // last rail step timestamp
	railHas      bool
	sel          selBar
	edPressed    bool
	pageScroll   *ui.ScrollState
	scrollR      ui.Rect
	editorR      ui.Rect
	statsVer     uint64
	statWords    int
	statChars    int
	find         finder
	grip         gripState

	// what the overlays drew, this frame (…Hits) and the last (…Seen), for a click on them
	tagHits   []tagHit
	tagSeen   []tagHit
	spellHits []spellHit
	spellSeen []spellHit
	linkHits  []linkHit
	linkSeen  []linkHit
	picSeen   []picHit
}

func newEditorState() editorState {
	return editorState{pageScroll: new(ui.ScrollState), grip: gripState{para: -1}}
}

// titleCaretSpec is the caret in the page's title, as it was found: where it
// is, how wide, and what was just written.
type titleCaretSpec struct {
	on     bool
	r      ui.Rect
	cw     float32
	box    ui.Rect
	sel    bool
	wrote  int
	edited bool
}

// open shows page p in the active pane, saving the page that was open first.
func (a *app) open(p *Page) { a.openIn(a.pane(), p) }

// openIn shows page p in pn, saving the page that was open first.
func (a *app) openIn(pn *paneState, p *Page) {
	defer a.visitIn(pn)
	a.flushPropEdit()
	if a.atHome(pn) {
		pn.flyAt = a.frameNow
	}
	pn.show(screenPage)
	if p == pn.page {
		return
	}
	a.endTitleEditIn(pn)
	if pn == a.pane() {
		a.flush()
	} else if pn.page != nil && pn.dirty && pn.doc != nil {
		a.savePane(pn)
	}
	if pn.page != nil && pn.dirty { // its save failed: its text is kept and saved when it can be, not dropped (#129)
		if a.unsaved == nil {
			a.unsaved = map[*Page]bool{}
		}
		a.unsaved[pn.page] = true
	}
	doc := a.docFor(p)
	pn.page, pn.doc, pn.title, pn.blank = p, doc, p.Title, false
	pn.find.ver = 0 // another text to find in
	_, caret := doc.Selection()
	pn.version, pn.length, pn.caretAt = doc.Version(), doc.Text().Len(), caret
	pn.prevText = doc.Text()
	pn.dirty, a.saveErr, pn.lastSave, pn.lastWords = false, "", "", -1
	if a.unsaved[p] { // back to a page whose save failed: what it shows is still to be saved
		delete(a.unsaved, p)
		pn.dirty, pn.editAt = true, a.clock()
	}
	pn.boxes = nil
	*pn.pageScroll = ui.ScrollState{}
	// a page opened starts clean: the caret is put in its place, not flown
	// there from where it was in the last page, and what was laid out is gone
	a.jelly.Placed = false
	a.eachFX(func(c caretfx.FX) { c.Reset() })
	a.jellied.Reset()
	pn.editorR, pn.caretPara, pn.edH, pn.railHas = ui.Rect{}, -1, 0, false
	if a.links.stale || a.links.into == nil || a.links.gen != a.libLinkGen() {
		a.linksStale()
		a.links.built = time.Time{} // asked for at once for the page opened
	}
}

// docFor is the text of page p, read from its file the first time and kept: a page shown in two panes is the one text.
func (a *app) docFor(p *Page) *richtext.Document {
	doc := a.docs[p]
	if doc == nil {
		body, err := p.Body()
		if err == nil {
			err = bodyReadable(body)
		}
		p.Unreadable = "" // read again: what it says now
		if err != nil {   // shown read-only and never saved over, and its pictures kept (#125, #126)
			p.Unreadable = err.Error()
		} else {
			a.sweepPictures(p, body)
		}
		doc = richtext.NewDocument(a.parsePage(p, body))
		doc.SetSelection(0, 0) // a page read starts where it is read from, not after its last letter (#454)
		a.docs[p] = doc
	}
	a.touchDoc(p)
	return doc
}

// maxDocs is how many pages' texts are kept: a text in the editor is some twenty times the size of its page, and a
// session that goes through hundreds of pages kept them all. The pages shown, in any pane, are never let go.
const maxDocs = 40

// touchDoc notes that page p's text was used, and lets go of the longest unused ones past maxDocs. A page
// written is saved when it is left (open), so what is let go is on disk; it is read again when it is opened.
func (a *app) touchDoc(p *Page) {
	if i := slices.Index(a.docUse, p); i >= 0 {
		a.docUse = slices.Delete(a.docUse, i, i+1)
	}
	a.docUse = append(a.docUse, p)
	if len(a.docs) <= maxDocs {
		return
	}
	shown := map[*Page]bool{p: true, a.pane().page: true}
	for q := range a.unsaved { // a text not yet saved is not let go
		shown[q] = true
	}
	for i := 0; len(a.docs) > maxDocs && i < len(a.docUse); {
		if q := a.docUse[i]; shown[q] {
			i++
		} else {
			delete(a.docs, q)
			a.docUse = slices.Delete(a.docUse, i, i+1)
		}
	}
}

// newPage makes a page in c (under parent when not nil) and opens it, its title ready to be typed.
func (a *app) newPage(c *Collection, parent *Page) {
	if c.Journal { // the journal gets today's page and no other
		a.openToday()
		return
	}
	a.flush()
	p, err := c.NewPage(parent, locales.CommonUntitled())
	if err != nil {
		a.fail(err)
		return
	}
	c.Open = true
	if parent != nil {
		parent.Open = true
	}
	a.open(p)
	a.freshTitle(a.pane())
}

// freshTitle readies the title of the page just made in pn to be typed: focused, and empty with "Untitled" as its
// placeholder rather than the word to be typed over. The page keeps "Untitled" as its title, in the file, on
// the cross and in the tabs, until another is typed, and the field shows it again if it is left with nothing typed (#598).
func (a *app) freshTitle(pn *paneState) {
	pn.fresh = true
	if pn.page != nil && untitled(pn.page.Title) {
		pn.title, pn.blank = "", true
	}
}

// pageView is the open page in pn: its title, its properties and its text, one
// page that scrolls as a whole. The editor is as tall as its text (and some
// more, to lay out what is coming), so it has nothing to scroll in itself,
// and the wheel passes to the scroll around it; where the caret is is kept
// in view here (drawCaret asks for it).
func (a *app) pageView(c *ui.Context, pn *paneState, th *richtext.Theme) {
	p := pn.page // where it is shows in the title bar
	// the page is as wide as the window and scrolls in it, the bar at its edge;
	// the text is a column in the middle, with margins either side
	ui.Column(c).Fill().Children(func() {
		sc := ui.Scroll(c.Key("page-scroll:" + p.Dir)).Grow(1)
		a.scrolledPane(c, pn, "page-scroll:"+p.Dir, pn.pageScroll, sc, func() {
			if pn.topSpace > 0 {
				ui.Box(c.Key("page-top")).FillWidth().Height(pn.topSpace).DragWindow()
			}
			// a cover is a band behind the top of the page, over its whole width
			wrap := ui.Column(c.Key("page-wrap")).FillWidth()
			if _, y, over := wrap.PointerPosition(); over && !a.modal() && a.coverKind(p) != coverKindNone {
				a.coverHover = y < a.coverBandOf(p)
			} else {
				a.coverHover = false
			}
			a.paintCover(c, p, wrap)
			wrap.Children(func() {
				a.coverButtons(c, p)
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(0, pageMargin()).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(a.pageWidth()).Gap(4).Children(func() { a.pageBody(c, pn, p, th) })
				})
			})
		})
		// a tree built anew (another theme) has no bounds for its page in its first frame: the last ones stand, or what
		// is drawn over the text would be worked out for every paragraph of a long page, not those in view (#506)
		if b := sc.LayoutBounds(); b.H > 0 {
			pn.scrollR = b
		}
		a.findBar(c, pn) // over the page, at its top right: nothing under it moves
	})
}

// pageBody is the title, the properties and the text.
func (a *app) pageBody(c *ui.Context, pn *paneState, p *Page, th *richtext.Theme) {
	head := ui.Column(c.Key("page-head")).FillWidth()
	head.Children(func() { a.pageHead(c, pn, p) })
	pn.headH = head.LayoutBounds().H
	if p.Unreadable != "" { // shown, not edited: the editor would save what it shows over the file
		ui.Text(c, locales.AppThisPageCouldNot()+"\n"+p.Unreadable).FontSize(13).TextColor(ryugo.From(c).Colors.Warn).Wrap().FillWidth().Padding(0, 0, 8, 0)
	}
	if a.pageLocked(p) { // a past day of the journal, read only (#622): said once, faint, under the head
		cl := ryugo.From(c).Colors
		ui.Row(c.Key("locked-day")).Gap(6).AlignItems(ui.Center).Padding(0, 0, 10, 0).Label(locales.JournalPastDayLocked()).Children(func() {
			ui.Icon(c, iconLock).Width(13).Height(13).TextColor(cl.Muted)
			ui.Text(c, locales.JournalLockedBadge()).FontSize(12).TextColor(cl.Muted)
		})
	}
	c.Key("body:" + p.Dir)
	textSpacing = spacingOf(a.settings.LetterSpacing, a.font.Size) // the editor's spans and the caret's layout (codecolors.go)
	linkPreviews = !a.settings.NoLinkPreviews                      // links' pages asked for, and shown on their cards (linkcards.go)
	linkIcons = linkPreviews && !a.settings.NoLinkIcons            // the room of a link's icon, as well
	a.codeTheme = editor.DefaultTheme(c.Theme())
	a.rawSettle(pn) // the tables and callouts the caret is in, shown as Markdown (rawview.go)
	ed := richtext.EditorBase(c, pn.doc, richtext.EditorOptions{
		Label: locales.Page(), Font: a.font, Theme: th,
		Placeholder: locales.AppEditorPlaceholder(),
		Menu:        a.editorMenu,                                                                                          // the app's menu, not the system's (fieldmenu.go)
		OnKey:       func(k ui.Key, m ui.Modifiers) bool { return a.editorKeys(pn, k, m) },                                 // the / menu's keys, and copy and paste, before the editor's (slash.go, clipmodes.go)
		OnCommand:   func(name string) bool { return a.editorCommand(pn, name) },                                           // the menus' copy and paste, as their keys (clipmodes.go)
		Spans:       func(i int, st richtext.ParagraphStyle, s []ui.Span) []ui.Span { return a.editorSpans(pn, i, st, s) }, // code colored, letters spaced (codecolors.go)
		// a click on a link is the app's to open (openLink, from the editor's click): richtext's own open of it,
		// through the system, opened a web link a second time (#578)
		OnLink: func(string) {},
		// ⌘K is the app's command (linkKey): over a selection it asks for its link (#705). Where no menu bar takes
		// the key first (the web), richtext's own would link a selected address to itself as well
		OnLinkCommand: func() {},
		SpansVersion:  a.spansVersion(pn),
		Space:         func(i int) float32 { return a.paraRoom(pn, i) }, // the room a block dragged opens where it would go (blockui.go), and a parent task's chip (subtasks.go)
		ReadOnly:      p.Unreadable != "" || a.pageLocked(p),            // a past day of the journal is read only (#622)
		// the page scrolls as a whole, the editor as tall as its text, however long: no bar of its own beside the
		// page's, which showed when a split pane narrowed it and the height worked out was a frame behind (#190), and
		// no window on a long text scrolling in itself (#314)
		NoScrollbar: true,
		// the boxes of tasks and the marks of lists with a look of their own are the app's (drawTasks, drawListMarks)
		NoMarker: func(i int, st richtext.ParagraphStyle) bool { return a.ownMarker(pn, i, st) },
	}).FillWidth().Height(a.editorH(c, pn)).FocusRing(false) // the caret shows where the text has the focus
	// this editor's paragraphs, read right after it is built: with the page open in two panes, each pane's are its
	// own, laid out at its width, and its height is worked out from them (#190)
	pn.boxes = pn.doc.VisibleParagraphs()
	a.rawRecheck(c, pn)
	// a new editor (another page, another look) takes the keyboard, as AutoFocus would give it, but the page stays where
	// it is: AutoFocus scrolls the editor into view, which for a text taller than the window puts its top at the
	// window's and the title out of sight, a moment after the page opened at its top. The caret is brought into view, if
	// it must be, by revealCaret.
	if a.editorIsNew(ed) && !pn.titleFocused && !pn.fresh && !a.isInactivePane(pn) {
		ed.Focus(ui.FocusOptions{PreventScroll: true})
	}
	if pn.refocus && !a.isInactivePane(pn) {
		ed.Focus(ui.FocusOptions{PreventScroll: true})
		pn.refocus = false
	}
	pn.focused = ed.Focused()
	a.tabKey(c, pn)
	pn.edPressed = ed.Pressed()
	a.trackGrip(pn, ed)
	a.settleRooms(pn, ed) // the hole a block dropped left, shutting (blockui.go)
	a.hoverCh, a.hoverTag = nil, ""
	pn.tagSeen, pn.tagHits = pn.tagHits, pn.tagSeen[:0] // this frame's are drawn after
	pn.spellSeen, pn.spellHits = pn.spellHits, pn.spellSeen[:0]
	pn.linkSeen, pn.linkHits = pn.linkHits, pn.linkSeen[:0]
	x, y, over := a.textPointer(pn, ed)
	a.hoverLink(c, pn, pn.editorR.X+x, pn.editorR.Y+y, over) // its card, after a moment (linkcards.go)
	if over {
		a.edPtr = ui.Point{X: x, Y: y} // where a right click opens the menu
		if key, ok := a.tagAt(pn, pn.editorR.X+x, pn.editorR.Y+y); ok {
			a.hoverTag = key
			ed.Cursor(ui.CursorPointer)
		}
		if _, ok := a.linkAt(pn, pn.editorR.X+x, pn.editorR.Y+y); ok {
			ed.Cursor(ui.CursorPointer)
		}
		if a.pictureAt(pn, pn.editorR.X+x, pn.editorR.Y+y) != nil {
			ed.Cursor(ui.CursorPointer)
		}
		if h := a.chipAt(pn, pn.editorR.X+x, pn.editorR.Y+y); h != nil {
			a.hoverCh = h.ch
			ed.Cursor(ui.CursorPointer)
		}
	}
	for _, f := range ed.DroppedFiles() { // files dropped on the text
		a.dropFile(f, true)
	}
	if ed.Clicked() { // on a tag: its pages; on a chip: its page, or its day
		x, y, _ := ed.PointerPosition()
		sa, sc := pn.doc.Selection()
		selecting := sa != sc
		if selecting { // the pointer selected text, it did not click what it ended on
		} else if key, ok := a.tagAt(pn, pn.editorR.X+x, pn.editorR.Y+y); ok {
			a.openTagIn(pn, key)
		} else if url, ok := a.linkAt(pn, pn.editorR.X+x, pn.editorR.Y+y); ok {
			a.openLinkIn(pn, url)
		} else if pic := a.pictureAt(pn, pn.editorR.X+x, pn.editorR.Y+y); pic != nil {
			a.lightbox = pic
		} else {
			a.clickChip(pn, pn.editorR.X+x, pn.editorR.Y+y, c.Modifiers()&ui.Alt != 0) // the editor keeps no modifiers of its clicks: those held now
		}
	}
	if !pn.edPressed { // where the caret is when the pointer is not down: the click's own move is not kept
		pn.selPrevA, pn.selPrevC = pn.doc.Selection()
	}
	ed.DrawOver(func(p *ui.Painter, r ui.Rect) {
		pn.editorR = r
		a.drawMatches(pn, p, r)
		a.drawBlockDrop(pn, p, r)
		a.drawBlockCards(pn, p, r)
		a.drawHeadingLines(pn, p, r)
		a.drawActiveBlockRail(pn, p, r)
		a.drawRawBlocks(pn, p, r)
		a.drawDividers(pn, p, r)
		a.drawListMarks(pn, p, r)
		a.drawTasks(pn, p, r)
		a.drawTags(pn, p, r)
		a.spellPlaces(pn, r) // where the words the spell checker found are, for the editor's menu (spell.go)
		a.sealPics(pn)
	})
	endFoot := a.footNav(pn)
	a.dayExtras(c, pn, p)
	a.backlinksView(c, pn, p)
	endFoot()
}

// caretView draws the caret in a layer over the window - the editor clips
// what it draws at its own edge, which cut the caret at the start of a
// line - itself clipped to the page's room.
func (a *app) caretView(c *ui.Context) {
	pn := a.pane()
	if pn.doc == nil || a.noPageOf(pn) || pn.page == nil {
		return
	}
	ww, wh := c.Size()
	a.winRect = ui.Rect{W: ww, H: wh}
	if wait := viewFlyTime - c.Now().Sub(pn.flyAt); wait > 0 && !fx.still { // the title still flying in: no caret yet
		c.After(wait)
		return
	}
	ui.Overlay(c, func() {
		ui.Box(c.Key("caret-layer")).Absolute().Left(0).Top(0).Size(ww, wh).PassThrough().Draw(func(p *ui.Painter, _ ui.Rect) {
			a.drawConfetti(p)
			a.drawCaret(p, pn, pn.editorR)
			if tc := pn.titleCaret; tc.on {
				a.paintCaret(p, pn, tc.r, tc.cw, tc.box, caretfx.Kick{Wrote: tc.wrote, Edited: tc.edited}, tc.sel)
			}
		})
	})
}

// pageHead is the page's title and its properties.
func (a *app) pageHead(c *ui.Context, pn *paneState, p *Page) {
	ink := a.coverInk(c, p)
	if a.coverKind(p) != coverKindNone { // the room of the cover above the title (cover.go)
		ui.Box(c.Key("cover-room")).FillWidth().Height(a.coverRoomOf(p))
	}
	if pn.retitle.p != nil && pn.retitle.p != p { // the pane went on to another page while its title was typed
		a.endTitleEditIn(pn)
	}
	c.Key("title:" + p.Dir)
	if p.Coll.Journal { // a day's title is the journal's format, not typed
		c.Key("title:" + p.Dir)
		// as wide as its words, as the field below is, in a row that measures its room
		size := a.titleSize(p.Title, pn.titleW)
		var ttl ui.Element
		room := ui.Row(c.Key("title-room")).FillWidth()
		room.Children(func() {
			ttl = ui.Text(c, p.Title).FontSize(size).FontWeight(titleWeight).Padding(6, 0, 10, 0).Label(locales.CommonTitle()).Selectable().Wrap().
				Width(min(pn.titleW, titleWidth(a.titleLayout(p.Title, size, pn.titleW))+4)).TextColor(ink).Transition(titleFly(p))
		})
		a.titleMenu(pn, ttl, p, false)
		a.titleRoom(c, pn, room, false)
		pn.titleFocused = false
		a.coverGap(c, p)
		defer a.headNav(pn)()
		a.propsSection(c, pn, p)
		return
	}
	// the title wraps, at a size its length gives it, and is as high as its lines (titlesize.go); it is one line of
	// text all the same: a line break typed or pasted is not kept
	shown := pn.title // what the field shows, its placeholder while a new page's title is empty: what it is measured by
	if shown == "" {
		shown = locales.CommonUntitled()
	}
	size := a.titleSize(shown, pn.titleW)
	_, textH := a.titleLayout(shown, size, pn.titleW).Size()
	before := pn.title
	// the field is as wide as its words, in a row as wide as the page that measures its room and gives a click past
	// them to it: the title flying in from the cross or back to it is the words' box, grown or shrunk as a whole
	// (viewfly.go), not the page's width
	var title ui.Element
	room := ui.Row(c.Key("title-room")).FillWidth().Cursor(ui.CursorText)
	room.Children(func() {
		title = ui.TextAreaBase(c, &pn.title).Label(locales.CommonTitle()).FontSize(size).FontWeight(titleWeight).Padding(6, 0, 10, 0).
			Width(min(pn.titleW+1, titleWidth(a.titleLayout(shown, size, pn.titleW))+size)).Height(textH + 16).TextColor(ink).
			CaretWidth(0).Transition(titleFly(p))
	})
	if room.Clicked() && !title.Focused() {
		title.Focus()
	}
	if a.pageLocked(p) { // a past day of the journal: its title is read only too (#622)
		title.ReadOnly(true)
	}
	if pn.blank {
		title.Placeholder(locales.CommonUntitled()).PlaceholderColor(ink.Alpha(0.32))
	}
	a.titleMenu(pn, title, p, true)
	a.titleRoom(c, pn, room, true)
	enter := false
	if strings.ContainsAny(pn.title, "\r\n") {
		// the area takes ↵ as a break: one break typed into the title as it was is ↵, which goes into the text below,
		// as from the one-line input; a break pasted is a space
		if enter = strings.Count(pn.title, "\n") == 1 && strings.Replace(pn.title, "\n", "", 1) == before; enter {
			pn.title = before
		} else {
			pn.title = strings.Join(strings.Fields(pn.title), " ")
		}
	}
	if pn.fresh && !a.isInactivePane(pn) {
		title.AutoFocus()
		pn.fresh = false
	}
	if title.Changed() {
		name := strings.TrimSpace(pn.title)
		if name == "" {
			name = locales.CommonUntitled()
		}
		a.titleTyped(pn, p, name)
	}
	if pn.blank && pn.titleFocused && !title.Focused() { // a new page's title left: "Untitled" if nothing was typed
		pn.blank = false
		if strings.TrimSpace(pn.title) == "" {
			pn.title = p.Title
		}
	}
	pn.titleFocused = title.Focused()
	if !pn.titleFocused && pn.retitle.p == p { // the field left: the rename is done, and its links follow
		a.endTitleEditIn(pn)
	}
	pn.titleCaret = titleCaretSpec{}
	if b := title.LayoutBounds(); title.Focused() && b.W > 0 { // the caret is ours, as the page's
		anchor, caret := title.TextAnchorCaret()
		cr, cw := a.inputCaretIn(pn.title, caret, size, titleWeight, pn.titleW, b.X, b.Y+6, b.H-16)
		n := utf8.RuneCountInString(pn.title)
		spec := titleCaretSpec{on: true, r: cr, cw: cw, box: b, sel: anchor != caret}
		if pn.titleSeen && n != pn.titleLen {
			spec.edited, spec.wrote = true, max(n-pn.titleLen, 0)
		}
		pn.titleSeen, pn.titleLen = true, n
		pn.titleCaret = spec
	} else if !title.Focused() {
		pn.titleSeen = false
	}
	a.coverGap(c, p)
	// the title is the head's first stop: ↓ goes on to the properties and the buttons under it, and ↵ into the text
	defer a.headNav(pn)()
	stop := xmbStopKeys(c, title)
	if title.Focused() && enter {
		pn.doc.SetSelection(0, 0)
		pn.refocus = true
	}
	// ↓ on its last line, to the stop under it, or the text past the last (headNav): the area takes the arrows itself,
	// so they come to it as it takes them, not as a shortcut, as a property's field's do (#713)
	caret := titleCaretOf(title)
	title.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyDown || !a.titleLastLine(pn, size, caret) {
			return false
		}
		return xmbNavKeyIn(&pn.head, stop, k)
	})
	a.propsSection(c, pn, p)
}

// headNav starts the arrows' stops of the page's head (xmbNav), its own, kept apart from the screen's, and returns
// what ends them: ↓ past the last goes into the text, where ↑ on its first line comes back to the last (headUp).
func (a *app) headNav(pn *paneState) func() {
	outer := a.xmb.current()
	a.xmb.nav = &pn.head
	pn.head.on, pn.head.n, pn.head.at, pn.head.sound = true, 0, -1, nil
	return func() {
		if pn.head.wants && pn.head.want >= pn.head.n { // past the last: the text, from its start
			pn.head.wants = false
			if pn.doc != nil {
				pn.doc.SetSelection(0, 0)
				pn.refocus = true
			}
		}
		pn.head.on = false
		a.xmb.nav = outer
	}
}

// headUp takes the focus from the first line of the page's text up to the last stop of its head: the buttons under
// the title, the properties, the title. It reports whether it did.
func (a *app) headUp(pn *paneState) bool {
	anchor, caret := pn.doc.Selection()
	if pn.head.n == 0 || anchor != caret || pn.caretPara != 0 || pn.caretRel > pn.caretWin.H*0.6 {
		return false
	}
	pn.head.want, pn.head.wants = pn.head.n-1, true
	a.xmb.keyed = true
	if a.invalidate != nil {
		a.invalidate()
	}
	return true
}

// footNav starts the arrows' stops under the page's text (day extras and backlinks), apart from the screen's.
// ↑ past its first stop returns the focus to the end of the page's text.
func (a *app) footNav(pn *paneState) func() {
	outer := a.xmb.current()
	a.xmb.nav = &pn.foot
	pn.foot.on, pn.foot.n, pn.foot.at, pn.foot.sound = true, 0, -1, nil
	return func() {
		if pn.foot.wants && pn.foot.want < 0 { // ↑ past the first stop: back to the text's end
			pn.foot.wants = false
			if pn.doc != nil {
				end := pn.doc.Text().Len()
				pn.doc.SetSelection(end, end)
				pn.refocus = true
			}
		}
		if pn.foot.wants && pn.foot.want >= pn.foot.n {
			pn.foot.wants = false
		}
		pn.foot.on = false
		a.xmb.nav = outer
	}
}

// footStop registers e as a stop in pn.foot: ↓ goes to the next, ↑ to the previous or back into the editor from stop 0.
func (a *app) footStop(c *ui.Context, pn *paneState, e ui.Element) int {
	i := xmbStopKeys(c, e)
	if i < 0 {
		return -1
	}
	switch {
	case e.Shortcut(0, ui.KeyDown):
		xmbNavMove(c, i, 1)
		c.Invalidate()
	case e.Shortcut(0, ui.KeyUp):
		if i == 0 {
			pn.foot.want, pn.foot.wants = -1, true
			c.Invalidate()
		} else if xmbNavMove(c, i, -1) {
			c.Invalidate()
		}
	}
	return i
}

// footDown takes the focus from the last line of the page's text down to the first stop of its foot.
func (a *app) footDown(pn *paneState) bool {
	anchor, caret := pn.doc.Selection()
	if pn.foot.n == 0 || anchor != caret {
		return false
	}
	atEnd := caret == pn.doc.Text().Len()
	if len(pn.boxes) > 0 && pn.caretPara >= 0 {
		last := pn.boxes[len(pn.boxes)-1]
		if pn.caretPara < last.Index {
			return false
		}
		if pn.caretWin.H > 0 && last.Height-(pn.caretRel+pn.caretWin.H) > pn.caretWin.H*0.6 {
			return false
		}
	} else if !atEnd {
		return false
	}
	pn.foot.want, pn.foot.wants = 0, true
	a.xmb.keyed = true
	if a.invalidate != nil {
		a.invalidate()
	}
	return true
}

// drawHeadingLines draws a fading PS3 light line under each visible H1 heading when on the wave.
func (a *app) drawHeadingLines(pn *paneState, p *ui.Painter, r ui.Rect) {
	if !a.onWave() || pn.doc == nil {
		return
	}
	text := pn.doc.Text()
	for _, b := range a.shown(pn, r) {
		if b.Start > text.Len() {
			continue
		}
		_, _, para := a.paraOfBox(pn, b)
		if para.Style.Heading == 1 {
			xmbHeadingLine(p, r, r.Y+b.Top+b.Height+2)
		}
	}
}

// drawActiveBlockRail glides a subtle vertical light filament beside the active paragraph while editing on the wave.
func (a *app) drawActiveBlockRail(pn *paneState, p *ui.Painter, r ui.Rect) {
	if !a.onWave() || !pn.focused || a.modal() || pn.caretPara < 0 || pn.doc == nil {
		pn.railHas = false
		return
	}
	var targetY, targetH float32
	found := false
	for _, b := range a.shown(pn, r) {
		if b.Index == pn.caretPara {
			targetY, targetH, found = b.Top, b.Height, true
			break
		}
	}
	if !found || targetH < 4 {
		return
	}
	now := p.Now()
	if !pn.railHas || fx.still {
		pn.railY, pn.railH, pn.railHas = targetY, targetH, true
	} else {
		dt := min(now.Sub(pn.railAt).Seconds(), 0.1)
		e := float32(1 - math.Exp(-dt/0.065))
		pn.railY += (targetY - pn.railY) * e
		pn.railH += (targetH - pn.railH) * e
		if abs32(targetY-pn.railY) > 0.35 || abs32(targetH-pn.railH) > 0.35 {
			p.AnimationFrame()
		} else {
			pn.railY, pn.railH = targetY, targetH
		}
	}
	pn.railAt = now
	xmbActiveRail(p, r.X-12, r.Y+pn.railY, pn.railH)
}

// editorH is editorHeight, asking for another frame while it grows.
func (a *app) editorH(c *ui.Context, pn *paneState) float32 {
	h := a.editorHeight(pn)
	if h != pn.edH {
		pn.edH = h
		c.Invalidate()
	}
	return h
}

// editorHeight is the editor's: its text, and more while there is text
// still to lay out; at least what is left of the page's room.
func (a *app) editorHeight(pn *paneState) float32 {
	least := max(pn.scrollR.H-pn.topSpace-pn.headH-pn.linksH-pn.dayH-8, 160)
	// the text's height as the editor knows it, every paragraph measured or as tall as it was: with another theme or
	// font the editor lays out again only what shows, and the rest as it comes into view (#506)
	if h, ok := pn.doc.ContentHeight(); ok {
		return max(h+96, least)
	}
	n := len(pn.boxes)
	if n == 0 {
		// nothing laid out yet (a page just opened): room for what the text
		// should take, more than it will, so the editor does not scroll
		// itself to the caret and then slide as it grows. However long the
		// text: a long page is laid out whole in its first frame, once, rather
		// than its height growing frame after frame, the page's bar with it (#314)
		t := pn.doc.Text()
		line := a.fontSize() * a.lineHeight()
		return min(max(least, (float32(t.ParagraphCount())+float32(t.Len())/55)*line*1.5+240), 4e6)
	}
	last := pn.boxes[n-1]
	slack := max(pn.scrollR.H*2, 1600)
	if last.Index >= pn.doc.Text().ParagraphCount()-1 {
		slack = 96 // the last paragraph is in
	}
	return max(last.Top+last.Height+slack, least)
}

// track notes what the user did since the last frame: letters written (for
// the caret's kick), any other edit, and that the file needs saving.
func (a *app) track(c *ui.Context) {
	pn := a.pane()
	v := pn.doc.Version()
	_, caret := pn.doc.Selection()
	text := pn.doc.Text()
	style := text.ParagraphStyleAt(caret)
	if v == pn.version {
		if a.slash.open && caret != pn.caretAt { // the caret moved: ↑ ↓ in the / menu
			a.trackSlash(text, caret, false, false)
			_, caret = pn.doc.Selection()
		}
		if caret != pn.caretAt {
			pn.revealWant = true
		}
		pn.caretAt, pn.style = caret, style
		return
	}
	n := text.Len()
	// an edit that moves nothing - a box ticked, a mark changed - does not take the page to the caret:
	// the caret may be far from what was clicked
	if caret != pn.caretAt || n != pn.length {
		pn.revealWant = true
	}
	// An undo or a redo puts text back as it was: it was not typed now, and what typing turns into something else
	// (a chip, a divider, the / menu) is not done to it again, as a new edit that took the redo away (#210). After an
	// undo the document can redo, and after anything typed it cannot. A few letters to the caret are typed, as two
	// keys that came in one frame (a slow frame, a key held) are: "---" with the last two at once is a divider.
	undone := pn.doc.CanRedo()
	typed := func() bool {
		grew := n - pn.length
		return !undone && grew >= 1 && grew <= 4 && caret-pn.caretAt == grew
	}
	// the / menu (slash.go)
	if a.trackSlash(text, caret, true, !undone && n-pn.length == 1 && caret-pn.caretAt == 1) {
		_, caret = pn.doc.Selection()
		text, v = pn.doc.Text(), pn.doc.Version()
		style = text.ParagraphStyleAt(caret)
		n = text.Len()
		pn.length, pn.caretAt = n, caret
	}
	// "---" and "```" typed: a divider, a block of code (blocks.go)
	if a.blockShortcuts(text, caret, typed()) {
		_, caret = pn.doc.Selection()
		text, v = pn.doc.Text(), pn.doc.Version()
		style = text.ParagraphStyleAt(caret)
		pn.length, pn.caretAt = text.Len()-1, caret-1 // still the letter typed, to the caret
		n = text.Len()
	}
	// "[[Page]]": the "]" typed over the one the "[[" wrote, then a chip (chips.go)
	// typed, as it was before the one ] typed over the one written is taken away
	keyed := typed()
	if a.overtype(text, caret, !undone && n-pn.length == 1 && caret-pn.caretAt == 1) {
		text, v = pn.doc.Text(), pn.doc.Version()
		n = text.Len()
	}
	if a.chipShortcut(text, caret, keyed) || a.spellFixTyped(text, caret, keyed) {
		_, caret = pn.doc.Selection()
		text, v = pn.doc.Text(), pn.doc.Version()
		style = text.ParagraphStyleAt(caret)
		n = text.Len()
		pn.length, pn.caretAt = n, caret
	}
	// pasted text with [[links]] in it: they are chips, as if typed (a link copied from
	// the page's menu is such text)
	if grew := n - pn.length; !undone && grew > 1 && caret-pn.caretAt == grew && a.chipsInPasted(caret-grew, caret) {
		_, caret = pn.doc.Selection()
		text, v = pn.doc.Text(), pn.doc.Version()
		style = text.ParagraphStyleAt(caret)
		n = text.Len()
		pn.length, pn.caretAt = n, caret
	}
	switch grew := n - pn.length; {
	case grew > 0 && caret-pn.caretAt == grew && grew <= 8:
		pn.wrote += grew
		pn.typed += strings.ReplaceAll(text.Slice(caret-grew, caret).String(), string(richtext.ObjectReplacement), "")
	case grew < 0 && grew >= -48 && caret == pn.caretAt+grew: // Backspace: what was behind the caret
		a.eraseOf(pn.prevText, caret, pn.caretAt, -1)
		pn.edited = true
	case grew < 0 && grew >= -48 && caret == pn.caretAt: // Delete: what was ahead
		a.eraseOf(pn.prevText, caret, caret-grew, 1)
		pn.edited = true
	default:
		pn.edited = true
	}
	// A Markdown shortcut ("[] ", "# "…) just turned an empty paragraph into
	// another kind: what is typed there starts plain. (MyGo's richtext took
	// the empty paragraph's attributes from its end mark, which a bold word
	// closed at the end of the paragraph above left bold; seen with v0.7.4.)
	if s, e := text.ParagraphRange(caret); n < pn.length && style != pn.style && s == e {
		pn.doc.SetTypingAttributes(richtext.Attributes{})
	}
	pn.version, pn.length, pn.caretAt, pn.style = v, n, caret, style
	pn.prevText = text
	pn.dirty, pn.editAt, a.saveErr = true, a.clock(), ""
}

// revealCaret scrolls the page, when the caret was moved, to bring it into
// view with some room around it.
func (a *app) revealCaret(pn *paneState, cr ui.Rect) {
	if !pn.revealWant || pn.scrollR.H == 0 {
		return
	}
	pn.revealWant = false
	const room = 56
	vp := pn.scrollR
	var d float32
	switch {
	case cr.Y < vp.Y+room:
		d = cr.Y - (vp.Y + room)
	case cr.Y+cr.H > vp.Y+vp.H-room:
		d = cr.Y + cr.H - (vp.Y + vp.H - room)
	}
	if d != 0 {
		pn.pageScroll.Y = max(0, pn.pageScroll.Y+d)
		if d < 0 && pn.pageScroll.Y < pn.headH+room { // near the top: the title and the properties too
			pn.pageScroll.Y = 0
		}
		if a.frame != nil {
			a.frame()
		}
	}
}

// caretFallback caches CaretRect layout lookups for oversized paragraphs whose runes fail direct positioning.
type caretFallback struct {
	doc   *richtext.Document
	ver   uint64
	spans int
	font  ui.Font
	at    int
	w     float32
	r     ui.Rect
}

// drawCaret paints the custom caret over the editor, falling back to cached CaretRect on oversized paragraphs (#213).
func (a *app) drawCaret(p *ui.Painter, pn *paneState, r ui.Rect) {
	if !pn.focused {
		a.caretDraws++
		// the find bar has the focus, and the match it steps to is the selection: the page goes to it all the same.
		// Only the caret's place is needed, so it is the editor's own (CaretRect), not laid out again (#306).
		if pn.revealWant && pn.find.open {
			if cr, ok := pn.doc.CaretRect(); ok {
				cr.X += r.X
				cr.Y += r.Y
				a.revealCaret(pn, cr)
			}
		}
		return
	}
	_, caret := pn.doc.Selection()
	cb, ok := a.locateRune(pn, caret, r.W)
	if !ok {
		b, hasBox := a.boxAt(pn, caret)
		if !hasBox && !pn.revealWant {
			return
		}
		if hasBox && pn.scrollR.H > 0 && !pn.revealWant && (r.Y+b.Top+b.Height <= pn.scrollR.Y || r.Y+b.Top >= pn.scrollR.Y+pn.scrollR.H) {
			return
		}
		ver, spans := pn.doc.Version(), a.spansVersion(pn)
		var cr ui.Rect
		fb := &a.caretFB
		if fb.doc == pn.doc && fb.ver == ver && fb.spans == spans && fb.font == a.font && fb.at == caret && fb.w == r.W {
			cr = fb.r
		} else {
			var cok bool
			cr, cok = pn.doc.CaretRect()
			if !cok {
				return
			}
			a.caretFBReads++
			*fb = caretFallback{doc: pn.doc, ver: ver, spans: spans, font: a.font, at: caret, w: r.W, r: cr}
		}
		para, top := 0, cr.Y
		if hasBox {
			para, top = b.Start, b.Top
		} else if pn.doc != nil {
			s, _ := pn.doc.Text().ParagraphRange(caret)
			para = s
		}
		cw := cr.H * 0.5
		if cw < 1 {
			cw = a.font.Size * 0.5
		}
		cb = caretBox{r: cr, full: cr, cw: cw, top: top, para: para}
	}
	// scrolled: the caret went with its paragraph, the text under it the
	// same - the jelly goes with it and is not kicked
	top := r.Y + cb.top
	if cb.para == pn.caretPara && cb.r.Y-cb.top == pn.caretRel && top != pn.caretTop {
		a.jelly.Shift(0, top-pn.caretTop)
		a.eachFX(func(c caretfx.FX) { c.Shift(top - pn.caretTop) })
	}
	pn.caretPara, pn.caretRel, pn.caretTop = cb.para, cb.r.Y-cb.top, top
	cr := cb.r
	cr.X += r.X
	cr.Y += r.Y
	pn.caretWin = cr
	a.revealCaret(pn, cr)
	if pn.scrollR.H > 0 && (cr.Y+cr.H <= pn.scrollR.Y || cr.Y >= pn.scrollR.Y+pn.scrollR.H) {
		return
	}
	a.caretDraws++
	anchor, caret := pn.doc.Selection()
	// the off half of a blink; the PS3's caret breathes in its place, as its effects are drawn (#701)
	breathes := a.caretKind == caretfx.KindPS3() && !a.settings.NoCaretFX && !fx.still
	if a.caretBlinkOff(p, pn, anchor, caret) && !breathes {
		return
	}
	if anchor != caret || a.settings.NoCaretFX || fx.still { // over a selection, with the effects off or reduced motion, a plain caret: the jelly would hide what is selected
		a.paintCaret(p, pn, cr, cb.cw, r, caretfx.Kick{}, true)
		return
	}
	k := caretfx.Kick{Wrote: pn.wrote, Edited: pn.edited, Erased: pn.erased, Dir: pn.eraseDir, Gone: pn.gone, Typed: pn.typed, Style: a.styleAt(caret)}
	pn.wrote, pn.edited, pn.erased, pn.gone, pn.typed = 0, false, 0, "", ""
	doc, boxes, font, th := pn.doc, pn.boxes, a.font, a.theme
	a.nearFn = func(n int) []caretfx.Glyph { return nearLetters(doc, boxes, r.X, r.Y, r.W, font, th, n) }
	a.wordsFn = &caretWords{doc: doc, boxes: boxes, x: r.X, y: r.Y, w: r.W, font: font, th: th}
	a.paintCaret(p, pn, cr, cb.cw, r, k, false)
	a.nearFn, a.wordsFn = nil, nil
}

// caretBlink is where the caret last was, and since when: it blinks only once it has been still.
type caretBlink struct {
	anchor, caret int
	since         time.Time
}

// caretBlinkOff reports whether the caret is in the off half of its blink: with the blink set, once it has stood
// still a moment, it is hidden and shown again every CaretBlink ms; typing or moving it shows it at once.
func (a *app) caretBlinkOff(p *ui.Painter, pn *paneState, anchor, caret int) bool {
	rate := time.Duration(a.settings.CaretBlink) * time.Millisecond
	now := p.Now()
	b := &a.blink
	if b.anchor != anchor || b.caret != caret || pn.wrote > 0 || pn.edited || b.since.IsZero() {
		*b = caretBlink{anchor: anchor, caret: caret, since: now}
	}
	if rate <= 0 || anchor != caret {
		return false
	}
	still := now.Sub(b.since)
	if still < rate { // shown, and still while it is moved about
		p.After(rate - still + time.Millisecond)
		return false
	}
	phase := (still - rate) / rate
	p.After(rate - (still-rate)%rate + time.Millisecond)
	return phase%2 == 0
}

// paintCaret draws the caret cr, in the editor's box bounds (or an input's):
// the slime or the mizan, as chosen, or a plain bar over a selection. wrote
// is how many letters were just written, edited whether the text was changed.
func (a *app) paintCaret(p *ui.Painter, pn *paneState, cr ui.Rect, cw float32, bounds ui.Rect, k caretfx.Kick, selecting bool) {
	dark := p.Theme().Dark
	if selecting {
		p.Fill(ui.Rect{X: cr.X - 1, Y: cr.Y, W: 2, H: cr.H}, p.Theme().Accent, rad(1))
		return
	}
	f := caretfx.Frame{R: cr, CW: cw, Dark: dark, Bg: a.pageBg, Bounds: bounds, Wrote: k.Wrote, Edited: k.Edited, Style: k.Style, Near: a.nearFn, Words: a.wordsFn, Still: fx.still}
	// the jelly, when it is on, is the shape of the caret's own body (the slime is jelly already)
	if a.settings.Jelly && a.caretKind != caretfx.KindSlime {
		f.Jelly = a.jellied.Body(p, f)
	}
	// not clipped to the editor's box: at the start of a line the caret
	// goes past its left edge
	var room ui.Rect
	if pn != nil {
		room = pn.scrollR
	}
	if room.H == 0 {
		room = ui.Rect{X: bounds.X - 24, Y: bounds.Y - 12, W: bounds.W + 48, H: bounds.H + 24}
	}
	p.Clip(room, 0, func() {
		if i := int(a.caretKind) - int(caretfx.KindFirstFX); i >= 0 && i < len(caretfx.Presets) {
			a.fxOf(i).Draw(p, f, k)
			return
		}
		caretfx.StyledDraw(p, f, caretfx.BoxOf(f), func() { a.jelly.Draw(p, cr, cw, caretfx.CursorColor(p), dark) })
	})
}

// docStats are the open page's words and letters, counted again when the text changed.
func (a *app) docStats() (words, chars int) {
	pn := a.pane()
	if pn.doc == nil {
		return 0, 0
	}
	if v := pn.doc.Version(); v != pn.statsVer || pn.statChars == 0 {
		s := pn.doc.Text().String()
		pn.statWords, pn.statChars, pn.statsVer = len(strings.Fields(s)), len([]rune(strings.ReplaceAll(strings.ReplaceAll(s, "\n", ""), string(richtext.ObjectReplacement), ""))), v
	}
	return pn.statWords, pn.statChars
}
