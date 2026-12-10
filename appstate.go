package main

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
	caretfx "github.com/imhalid/celestine/internal/caret"
	"github.com/imhalid/celestine/internal/updater"
)

// The app's state, grouped by what it is about (#596). Each group is embedded in app, so its fields are the app's
// own (a.links, a.sy) and nothing that reads them changed; what a group holds can be moved out of the app as a
// piece, as the extractions of #570 need. Each says which lock its fields are under: a.mu unless it says otherwise.

// indexState is what the app knows of the library's pages beyond the pages themselves: who links to whom, the
// search's text, the palette's places, and the reading of them all as the app opens (prewarm.go). Under a.mu; the
// reading itself goes on away from the window and hands what it read over through a.do. pageIndexWrites is a
// WaitGroup any goroutine may use, and firstFrame is closed once, by the first frame, and waited on by the reading.
type indexState struct {
	links           linkIndex        // who links to whom (backlinks.go)
	titles          titleIdx         // the pages by their titles, for the chips (chips.go)
	sx              *searchIndex     // the text of every page, for the palette and the search (searchindex.go)
	px              placeIdx         // the palette's places, folded once (palette.go)
	ctxCache        map[string][]seg // the lines that link to a page (backlinks.go)
	prewarming      bool             // the pages are being read away from the window (prewarm.go)
	firstFrame      chan struct{}    // closed once the window's first frame is built: the reading of the pages waits for it (prewarm.go)
	pageIndexWrites sync.WaitGroup   // the writes of keepPageIndexes going on away from the window (backlinks.go)
}

// updateRuntime is the app's updates (update.go): a check, a download, the chip and the card that show them, and the
// note of the version just installed. Under a.mu, but updBusy, which the check's and the download's goroutines set
// as they start and end, and which is atomic.
type updateRuntime struct {
	updKey   string           // a test's key for releases
	updBusy  atomic.Bool      // a check or a download goes on
	updErr   string           // what the last check said, when it failed
	updState updateState      // where an update the user asked for is
	updProg  updater.Progress // how far the download is
	updRel   *updater.Release // the newer version found
	updAuto  bool             // a check found a release and the settings say to put it in place
	updNotes bool             // the dialog shows the notes of the version installed, not a new one
	updOpen  bool             // the dialog of it
}

// mcpRuntime is the MCP server the settings turn on (mcp.go) and what its agents did. mcpServer, agent and mcpErr are
// under a.mu, which an agent's tool holds as a frame does; wob, the shimmer an agent's goroutine sends, is under wobMu.
type mcpRuntime struct {
	mcpServer *http.Server
	mcpErr    string
	agent     agentEdits // what agents changed, to put back
}

// syncRuntime is the synchronization (syncapp.go, netsync.go) and the account it goes through (account.go). Under
// a.mu: a pass runs away from the window and writes what it found through a.do. keepRunning is set once, before the
// window opens, and only read after.
type syncRuntime struct {
	sy          syncUI                               // the state of synchronization (syncapp.go)
	ac          acctUI                               // the account: signing in, its devices (account.go)
	keepRunning func(reason string) (release func()) // MyGo's Power.KeepRunning, for a sync pass; nil in tests (netsync.go)
}

// chromeState is what the window's chrome was drawn with and where, around the pages: the frame, the
// panes' places, the status bar, the notices, and what the pointer is over. A frame writes it and
// the next reads it: under a.mu, as the frame is.
type chromeState struct {
	winW, winH float32 // the window's size, last frame
	winRect    ui.Rect // the window, as the caret layer was last made: the torch darkens all of it
	winRadius  float64 // the window's corners' radius as the system draws them, read each frame (cardR)

	barLeft  float32   // where macOS's window buttons end, as the frame's top edge last read it (frameTop)
	topLeftR ui.Rect   // where the window's top-left corner is, after macOS's window buttons (frameTop): a pane's bar starts after it
	panesR   ui.Rect   // where the panes were, last frame
	statusH  float32   // the status bar's height, as it was laid out
	edge     edgeDrag  // the side panel being dragged wider or narrower
	pageBg   ui.Color  // the page's background this frame (bg)
	wall     wallState // the desktop's wallpaper as the frame's ground (wallpaper.go)

	toasts     toastState // the toasts up (toast.go)
	clockAt    ui.Rect    // where the pane of the day and the time was laid out, in the window (crossTop)
	clockSeq   uint64     // the frame it was laid out in
	clockBusy  bool       // a notice is in it, drawn over the window with it (toast.go)
	notice     string     // a toast to show
	noticePage *Page      // the page the notice is about, to open from it
	noticeUndo func()     // takes back what the notice says was done: the notice has a Geri al
	noticeTone *toastKind // the notice's kind, which a.say tells; none is news

	hoverTag   string
	hoverCh    *chip // the chip the pointer is over
	coverHover bool  // the pointer is in the cover band
}

// shellState is what the window keeps around its screens (#698): the rows' colors made once a frame, the row being
// renamed in place, the journal's days put in order, and the wave under the cross. Under a.mu.
type shellState struct {
	sidePal       sidePalette // the rows' colors, made once a frame (rows.go)
	renaming      any         // the page or collection whose row is a field, being renamed
	renameText    string
	renameFocused bool // the field has had the focus: losing it keeps the name
	renameShown   bool // renameField rendered at least once for the current rename
	renameSeen    bool // renameField rendered during this frame

	// The journal's days, in date order (sortJournals).
	daysSorted    uint64   // PagesGen when the journals' days were last put in date order
	daysSortedLib *Library // and the library they were in

	wave waveState  // the wave as the paints keep it (crosswave.go)
	xmb  xmbUIState // arrow-key stops, keyboard focus flag, and active dialog band (xmbnav.go, crossdialog.go)
}

// editorRuntime is what the page editors are drawn with beyond the open page's own state (editorState): the texts
// kept, the editor's and code's themes, the caret and its effects, the lists, chips, pictures and spelling laid
// over the text, and the side panel's outline and tags. Under a.mu, but what the paint writes: the caret's fields
// (jelly, fx, blink, caretDraws, caretFB, caretFBReads, nearFn, wordsFn) and picHits. The paint runs after the
// view, out of the lock, on the window's thread (#582); the frames are built on that thread too, and nothing else
// touches them.
type editorRuntime struct {
	docs         map[*Page]*richtext.Document
	docUse       []*Page           // the pages whose texts are kept, the longest unused first (touchDoc)
	edBuilt      map[uint64]uint64 // the frame each editor (by its element) was last built in (editorIsNew)
	edPtr        ui.Point          // the pointer over the page's text, last frame
	theme        *richtext.Theme   // the editor's, resolved: what locate lays paragraphs out with
	codeTheme    *editor.Theme     // the colors of code, in the window's theme (codecolors.go)
	codeLangs    codeLangs         // the languages of the page's lines of code, by paragraph (codecolors.go)
	listMarks    *listMarks        // the lists of the page's text and their looks, read once for each text (listmarks.go)
	looks        *listMarks        // the lists that have a look, for the paint: none made for a text with no look (listLooks)
	caretKind    caretfx.Kind
	jelly        *caretfx.Slime
	fx           []caretfx.FX                // the carets of the presets, made as they are used (caretfx.go)
	jellied      caretfx.Smear               // the jelly of the settings, put on a caret (internal/caret)
	blink        caretBlink                  // when the caret last moved, for it to blink once still (caretBlinkOff)
	nearFn       func(n int) []caretfx.Glyph // the letters near the text's caret, while it is being painted (caret.go)
	wordsFn      caretfx.Text                // and the words round it
	caretDraws   int                         // the caret's paints, counted: a window at rest has none (TestIdleAsksNoFrames)
	caretFB      caretFallback               // cached editor CaretRect fallback for oversized paragraphs (#213)
	caretFBReads int                         // CaretRect fallback evaluations, for verifying no per-frame layout (#213)
	chipW        map[string]float32          // how wide the text of each chip is (chips.go)
	chipHits     []chipHit                   // the chips drawn this frame (chips.go)
	chipSeen     []chipHit                   // and last frame, for a click
	picHits      []picHit                    // pictures drawn this paint pass (images.go -> sealed onto pn)
	spell        spellState                  // the spell checker's model (spell.go, #623)
	spellEng     spellEngineState            // and its engine, and the paragraphs it checked
	outlineOf    []heading                   // the page's headings, for the side panel
	outlineVer   uint64
	outlineDoc   *richtext.Document
	ptags        []string // the open page's tags, for the side panel
	ptagsVer     uint64
	ptagsDoc     *richtext.Document
}

// saveState is the saving of the pages (autosave, app_lifecycle.go): when the open page was saved, the saves that
// failed and are tried again, and the store's last error. Under a.mu.
type saveState struct {
	savedAt    time.Time // the last save of the page, shown in the status bar
	saveErr    string
	saveTried  time.Time      // when the open page's save last failed: autosave tries again a while after
	savingAway bool           // a big page's autosave is being made away from the frame (saveAway)
	unsaved    map[*Page]bool // pages left with a save that failed: their texts are kept, and saved again (retryUnsaved)
	unsavedAt  time.Time
	storeErr   string // the library store's last write error, as shown
}

// crashState is the panics a frame or a goroutine caught (crash.go): where their logs go, the last one written, and
// its dialog. Under a.mu.
type crashState struct {
	crashDir  string // where the logs go, when not the config folder's (a test's)
	crashRT   string // the runtime's crash log a test has, with crashDir
	crashMsg  string // the panic last written, and when: the same one is not written over and over
	crashAt   time.Time
	crashPath string // its log
	crashText string // what it said
	crashOpen bool   // the dialog of a crash is shown
	crashPrev string // the last session ended badly: its log, or ""
	testPanic string // a test sets it to have a frame panic
}

// settingsRuntime is the settings (settings_model.go) and where they are kept: their file, the library's store,
// the keychain; and what was not yet written of them. Under a.mu.
type settingsRuntime struct {
	settings     Settings
	settingsFile string // "" in tests: not kept
	// settingsStore, when the library is a file of its own, keeps the settings
	// in it; settingsFile then is only where they were before.
	settingsStore *Store
	// inKeychain is each secret of the settings the keychain holds, as it was put there (keychain.go)
	inKeychain    map[string]string
	keychainErr   error     // the keychain did not answer as the settings were read: said, not taken for a sign-out
	settingsDirty bool      // changed, not yet written (saveSettingsSoon)
	settingsAt    time.Time // when
	importNote    string    // what the last import said, in the settings
	exportNote    string    // what the last export said, in the settings
}

// clipboardState is the clipboard (clipmodes.go): the system's, or a test's in its place, and what the editor
// last copied to it. Under a.mu, but imgOnClip, which a goroutine that reads the clipboard sets, and is atomic.
type clipboardState struct {
	clipText  func(string)                              // the clipboard to write; the system's when nil
	clipWrite func(string, mygo.ClipboardOptions) error // overrides mygo.Clipboard.Write in tests; nil uses system clipboard
	clipRead  func() string                             // and to read
	clipImage func() []byte                             // the clipboard's picture; the system's when nil
	imgOnClip atomic.Bool                               // a picture, and no text, is on the clipboard
	ownClip   ownClip                                   // the blocks or chips of the last copy in the editor (clipmodes.go)
}

// imageCache is the pictures read (images.go), and the ones used last (limits.go). Under a.mu.
type imageCache struct {
	images     map[string]ui.ImageSource // the pictures read, by their file
	imageUsed  map[string]uint64         // when each was used last, by imageClock
	imageClock uint64
	imageMiss  map[string]time.Time // the pictures that could not be read, and when: they are tried again after imageRetry (images.go)
}

// overlayState is what opens over the window: the menus, the palette, the dialogs, the picture shown large. Under
// a.mu.
type overlayState struct {
	menuPanel  func(ui.Element) // the look of the menus' panels in the frame's theme (popmenu.go)
	menuRow    func(ui.Element) // and of their lines
	ctx        ctxMenu          // the context menu (ctxmenu.go)
	pal        palette          // the command palette (palette.go)
	palFx      palFx            // how its list came in: kept apart from pal, which a list replaces whole (palette.go)
	slash      slashMenu        // the / menu (slash.go)
	dateEdit   dateEdit         // the calendar a date chip opens
	prop       propEdit         // the property dialog
	cs         collSettings     // a collection's settings (collsettings.go)
	asking     askState         // a question before an action that cannot be taken back (confirm.go)
	sband      settingBand      // the band of a setting open over the cross (crossbands.go)
	coin       coinFlip         // a task's mark turning as a coin as it is ticked from the cross (crossfx.go)
	bootAt     time.Time        // when the cross was first shown, its coming as the app starts counted from it (crossBoot)
	tagRen     tagRename        // the dialog to rename a tag (tags.go)
	lightbox   *picHit          // the picture shown large
	coverMenu  bool             // the cover's menu is open
	bannerMenu bool             // and the collection banner's (banner.go)
}

// trashState is the trash (trash.go) as its screen shows it, and what was just thrown away. Under a.mu.
type trashState struct {
	trashItems []*TrashItem       // what is in it, read when it opens and changes
	trashPages map[string][]*Page // the pages each collection in it holds, by its folder in the trash (trash.go)
	trashed    *TrashItem         // just thrown away: a toast offers it back
}

// navState is where the app went, and where it is in that (nav.go). Under a.mu.
type navState struct {
	hist   []visited
	histAt int
	going  bool // going back or forward: no new place in the history
}

// journalState is the journal's days kept on its pages (stampDays) and locked (lockDays, #622). Under a.mu; the
// days are written away from the window, and stamping, a WaitGroup, is waited on by the tests.
type journalState struct {
	daysStamped bool           // the journal's pages have their days kept (stampDays)
	locked      lockKey        // what the journal's past days were locked for (lockDays, #622)
	stamping    sync.WaitGroup // the journal's days being written: a test waits for them
	stampHold   func()         // a test holds the writing of the journal's days here
}

// fieldState is what is typed in the small fields of the window, not yet written to its page: properties, tags,
// numbers, the collection tables' cells. Under a.mu.
type fieldState struct {
	propBuf      map[string]*string   // the text of the properties' fields, by page and property
	propEditing  string               // the field being typed in
	propEditPage *Page                // the page of propEditing, to commit if the field disappears before blur
	propEditID   string               // and its property ID
	propEditSeen bool                 // whether propEditing was rendered in the current frame
	propErr      string               // the field whose value did not fit
	tagDrafts    map[string]*string   // what is typed in the fields of tags and numbers (tagfield.go)
	countEditing string               // the number field being typed in
	tagPop       map[string]bool      // a field of tags whose last was taken away with ⌫
	tagWant      map[string]int       // a field of tags whose chip (its place) or field (the count of its tags) takes the focus
	fieldSels    map[*string]fieldSel // a selection the menu of a field left, to set on it (fieldmenu.go)
	tables       map[string]*tableUI  // the state of each collection table, by collection and view (views.go)
}

// viewCaches is what the views keep of what they found, so a steady frame finds it again without looking: the
// pages of a view, the searches, the calendar's days, the embeds and the links' web pages. Under a.mu.
type viewCaches struct {
	viewCache struct { // the pages of the view shown (viewPages)
		key   viewKey
		pages []*Page
		have  bool
		made  int // how many times, counted for a test
	}
	more        viewMore                  // how many pages a list shows (shownLimit)
	searchCache map[searchKey][]searchHit // the last searches' hits (searchKept)
	searchMade  int                       // the searches made, not taken from searchCache: counted for a test
	calDays     calKept                   // the calendar's pages by day, as they were last sorted (calendarDays)
	embedCache  map[string][]string       // the first lines of the pages embedded (embed.go)
	web         webLinks                  // the web pages links go to, as far as they are known (linkcards.go)
}
