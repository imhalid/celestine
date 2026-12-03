package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// editorState is the page screen's state (screenPage): the page open, its editor's text, what was typed into it
// since the last frame, where its parts were drawn, and the hits of its overlays (#694).
type editorState struct {
	page  *Page              // open page
	doc   *richtext.Document // its text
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
