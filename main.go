// celestine: a block editor on MyGo's rich text editor, over a library of
// collections and pages kept as plain Markdown files (library.go). The
// Markdown you type turns into structure as you type it and is never seen.
// The caret is ours: Slime, or one of the presets of internal/caret.
//
// Run with: go run . [library folder]   (default: ./kitaplik)
package main

import (
	"math"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

const (
	columnMax = 720
	pageTop   = 48
)

type app struct {
	lib *Library

	cur *paneState // active screen state (screen.go); a.pane() returns it

	// The state of the app grouped by what it is about (appstate.go, #596, #695): their fields are the app's own,
	// a.links as before, and each says which lock holds it.
	indexState
	updateRuntime
	mcpRuntime
	syncRuntime
	chromeState
	shellState
	editorRuntime
	saveState
	crashState
	settingsRuntime
	clipboardState
	imageCache
	overlayState
	trashState
	vault vaultState
	navState
	journalState
	fieldState
	viewCaches

	// mu is the app's lock: a frame and an agent's tool (mcp.go) each hold it, and the library is theirs one at
	// a time.
	mu sync.Mutex

	scrolls        map[string]*ui.ScrollState // the scrolls the app keeps for its scroll areas, by name (scrollareas.go)
	frameSeq       uint64                     // the frames built, counted
	trashAsk       string                     // what Backspace asked to trash, a second press trashing it (trashask.go)
	fc             fieldCaret                 // the caret of the text field with the keys (fieldcaret.go, #702)
	frameNow       time.Time                  // the window's time this frame (c.Now): what the app's own animations are timed by
	meter          frameMeter                 // what CELESTINE_FRAMES counts and the debug mode shows (framemeter.go)
	wframe         frameState                 // the window's frame (windowframe.go)
	forcePhone     bool                       // a phone's layout in any window (the tests); a narrow browser window has it anyway (mobile.go)
	titleCache     [6]titleEntry              // recent title layouts cached so steady frames avoid Pango shaping (titlesize.go)
	titleCacheNext int

	// ryugoOwn are Ryugo's own colors in the window's appearance, before the app's color theme is put on them:
	// what the Default theme's tile shows, whichever theme is chosen (#484)
	ryugoOwn ryugo.Colors
	font     ui.Font

	nt         notifyState   // the system's notifications (notify.go)
	libPath    string        // the library opened: its file, or the folder of a folder library (recent.go)
	subtasks   subtaskState  // the counts of tasks' subtasks (subtasks.go)
	wel        welcomeState  // the first opening (welcome.go)
	winOnce    sync.Once     // the window coming forward and going behind (windowEvent)
	winWake    chan struct{} // the worker is woken to take winLast
	winLast    atomic.Bool   // the window's last state: in front
	clock      func() time.Time
	backupDir  string // where the backups go, when not the config folder's (a test's)
	backupBusy atomic.Bool
	bk         backupUI           // the backups' settings: the last by hand, a delete asked (backup.go)
	fonts      fontState          // the typefaces installed, and the lists of them (fonts.go)
	shellOpen  func(string, bool) // test seam for opening/revealing attached files (path, reveal)
	runOnUI    func(func())       // UI-thread dispatcher when the event loop is active (#173)
	tasks      taskFx             // the task boxes: what turns, and the confetti (taskkinds.go)
	toggleMu   sync.Mutex         // held by the toggle of a task read and written away from the window (toggleTaskSoon)
	toggling   sync.WaitGroup     // the toggles going on: a test waits for them

	coverW    float32 // the width the picture cover was last laid out at: its height follows it (cover.go)
	coverFix  *Page   // the page whose cover picture is being repositioned: dragged inside its band (cover.go)
	coverDrag bool    // the picture is held, its position not yet written
	coverAt   float32 // its position while held, finer than the page's whole numbers

	win        *mygo.Window // the window, for its own controls (windowcontrols.go)
	look       string       // the light or dark and the color theme the window was last drawn in
	afterView  []func()     // what waits for the view to be built
	frame      func()       // asks for a frame that builds the view
	invalidate func()       // asks the window for a frame, from any goroutine
	nextFrame  []func()     // what goroutines found that the paint reads: done as the next frame starts (doNextFrame)
	menuBar    bool         // the menu bar has the shortcuts, not the window
}

// frameTheme gives the window of the frame the app's look: Ryugo's tokens, in the app's color theme, its
// typeface, and the text's theme. Every window of the app has it, the torn-off panes' too (dockwin.go).
func (a *app) frameTheme(c *ui.Context) (*ryugo.Tokens, *richtext.Theme) {
	a.applyZoom(c) // the window's zoom, before anything is laid out (winzoom.go)
	mode := []ryugo.Mode{ryugo.ModeInherit, ryugo.Light, ryugo.Dark}[a.settings.Theme%3]
	if a.onWave() { // white words over the wave, as the PS3's were (#698)
		mode = ryugo.Dark
	}
	radiusScale = float32(a.cornerPercent()) / 100
	// Ryugo's theme, its components' tokens, for the appearance; a pressed button's wave as the settings say
	opts := ryugo.Options{Mode: mode, Size: ryugo.Sm, Corners: a.ryugoCorners(), CornerScale: a.ryugoScale(), Waves: !a.settings.NoWaves && !fx.still}
	tok := ryugo.Root(c, opts)
	a.menuPanel = menuPanelLook(c) // the menus' look in this theme (popmenu.go)
	a.menuRow = menuRowLookIn(c)
	a.ryugoOwn = tok.Colors
	if a.appTheme().colors(tok.Dark).bg != "" { // and in the app's theme: the same appearance, in its colors
		opts.Mode, opts.Accent = map[bool]ryugo.Mode{false: ryugo.Light, true: ryugo.Dark}[tok.Dark], a.accentOf(tok.Dark)
		tok = ryugo.Root(c, opts)
		a.skin(tok, c.Theme())
	} else {
		lightLevels(tok) // Ryugo's own light, its steps set apart (#491)
	}
	t := c.Theme()
	// the typeface of the window, from the first one that is installed: put in before anything reads the theme,
	// and given to the root again (SetTheme copies the font into it), or the first frame is drawn in Ryugo's own
	// font and the next in this one, and the whole window moves
	if f := a.appFont(); t.Font != f {
		t.Font = f
		c.SetTheme(t)
	}
	// no scroll bar shows, anywhere: the scroll areas turn MyGo's off (scrollareas.go), and what MyGo still paints
	// (a table that scrolls sideways, the board, a text field) is clear (#698)
	t.Scrollbar = ui.Transparent
	th := richtext.DefaultTheme(t)
	th.Caret = invisible // ours is drawn over it
	th.ParagraphSpacing = a.paraGap()
	// A heading's lines are closer than the text's, as a type scale sets them, so that a heading that wraps
	// reads as one (#349). Its room above stays under half such a line: the editor moves ↑ by the height of
	// the line the caret is on, and from a heading that must land in the paragraph above, not in the heading's
	// own room. The room below is a little more (0.5 of the text), for the leading it gave up under its last line.
	for i := range th.Headings {
		th.Headings[i].Top, th.Headings[i].Bottom, th.Headings[i].LineHeight = 0.6, 0.5, headingLeading
	}
	if a.onWave() { // the PS3's colors over the wave (xmbtext.go)
		xmbTextTheme(th)
	}
	a.theme = th
	th.CodeFont = a.monoFont()
	a.font = ui.Font{Family: a.editorFont(), Size: a.fontSize(), LineHeight: a.lineHeight(), Weight: a.fontWeight(), Features: a.fontFeatures()}
	return tok, th
}

// headingLeading is the height of a heading's lines, in ems of its size.
const headingLeading = 1.3

// view is a frame of the window. A panic in it is written to the crash log, and the window shows what
// it was, with a way on, instead of the app falling.
func (a *app) view(c *ui.Context) {
	defer func() {
		if r := recover(); r != nil {
			stack := debug.Stack()
			a.mu.Lock() // the frame's own lock was let go as it unwound
			a.noteCrash(r, stack)
			a.mu.Unlock()
			func() {
				defer func() { recover() }() // the tree may be half made: if this fails too, the next frame tries again
				a.crashFallback(c)
			}()
		}
	}()
	if frameMeterOn || a.meter.hud.Load() {
		t0 := time.Now()
		defer func() { a.meter.mu.Lock(); a.meterView(t0, time.Since(t0)); a.meter.mu.Unlock() }()
	}
	a.viewFrame(c)
}

func (a *app) viewFrame(c *ui.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.testPanic != "" {
		panic(a.testPanic)
	}
	a.frame = c.Invalidate
	if a.frameSeq == 0 && a.firstFrame != nil {
		defer close(a.firstFrame) // the first frame, built: what waited for it goes on (prewarm.go)
	}
	a.frameSeq++
	caretApp = a
	a.bindXMB(c)
	a.frameNow = c.Now()
	a.propEditSeen = false
	a.renameSeen = false
	a.lockDays()          // the journal's past days locked, today's not (journal.go, #622)
	if a.wel.win != nil { // it changes with full screen and back
		a.winRadius = a.wel.win.CornerRadius()
	}
	for _, fn := range a.nextFrame {
		fn()
	}
	a.nextFrame = nil
	a.motionFrame(c) // reduced motion, and the shader effects on or off (motion.go)
	a.updatePhone(c)
	a.keepSettings(c)
	a.syncTick(c)
	if !a.prewarming && !a.sx.warm(a, sxBudget) { // the pages are taken into the search index a little a frame, as the window opens
		c.Invalidate()
	}
	a.chipSeen, a.chipHits = a.chipHits, a.chipSeen[:0] // the last frame's, for a click now
	tok, th := a.frameTheme(c)
	pn := a.pane()
	if pn.doc != nil {
		a.track(c)
		a.trackTasks(pn, c.Now())
	}

	a.pageBg = a.bg(c)
	a.sidePal = makeSidePalette(c.Theme(), ryugo.From(c).Colors.Accent) // the rows' colors, once a frame (rows.go)
	a.syncWallpaper(tok.Dark)                                           // the wallpaper as the frame's ground, read again as it changes (wallpaper.go)
	// A new look (light or dark, or another color theme) is a new tree: what was there
	// would take each color over a moment of its own - the sidebar, the inputs, the
	// boxes of a checkbox, each at its own pace - and the change would show in pieces.
	look := strconv.FormatBool(tok.Dark) + ":" + strconv.Itoa(a.settings.AppTheme)
	if a.look != "" && a.look != look {
		pn.refocus = true // the editor was rebuilt, and has the focus again
	}
	a.look = look
	c.Key("look:" + look)
	a.welcomeBackdrop(c) // the first opening's circles, under the app
	framed := a.framed()
	a.wframe.on = framed
	home := a.atHome(pn) // the cross, over the wave, in place of a screen (cross.go)
	var root ui.Element
	if framed { // the window's frame around the content, a card in it, and the status bar under (windowframe.go)
		root = ui.Column(c).Fill().AlignItems(ui.Stretch).Padding(0, frameW, 0, frameW)
		if g, dark := a.frameGroundCached(c, a.pageBg), tok.Dark; !home && a.wallChosen() { // the wallpaper chosen in place of the wave (#606)
			root.Draw(func(p *ui.Painter, r ui.Rect) { a.paintWallGround(p, r, g, dark) })
		} else { // the wave: the PS3's ground (#698)
			a.waveGround(root, home)
		}
	} else { // without the frame a screen fills the window, on the wave too (screenView)
		root = ui.Column(c).Fill().AlignItems(ui.Stretch)
		a.waveGround(root, home)
	}
	a.welcomeRoot(c, root) // and the app hidden, then opened by a shader
	// the sync's asks rest while nobody is here
	a.activity(root)
	for _, f := range root.DroppedFiles() { // and those dropped elsewhere in the window
		a.dropFile(f, false)
	}
	if !a.menuBar { // in the app, the menu bar has these (menu.go)
		a.appKeys(c)
	}
	// ⌘V with a picture alone on the clipboard (watchClipboard): the editor
	// pastes text, and nothing of a picture, so the key is ours then
	if a.imgOnClip.Load() && c.Shortcut(ui.Cmd, ui.KeyV) && pn.page != nil && pn.doc != nil {
		a.pasteImage()
	}
	if c.Shortcut(ui.Ctrl, ui.KeyN) && pn.page != nil {
		a.newPage(pn.page.Coll, nil)
	}
	a.flushNotices()    // turn pending notices into toasts before crossTop decides whether the clock pane is busy
	content := func() { // the cross, or a screen and the status bar
		col := ui.Column(c).Grow(1).MinWidth(0)
		col.Children(func() { // the header, the content, the status bar: each a region of its own
			if !framed { // in the frame, its top edge has the header's buttons (windowframe.go)
				a.header(c)
			}
			if home {
				a.crossView(c)
				return
			}
			a.screenView(c, th)
			if !framed && !a.settings.HideStatus { // in the frame, the status bar is its bottom edge
				a.status(c)
			}
		})
		if !phone && !home {
			a.sidePanel(c)
		}
	}
	root.Children(func() { // in the frame, the card; without it, the window
		if framed {
			a.frameTop(c)
			ui.Row(c.Key("frame-cards")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(content) // no ground: each its own card
			if home {
				// the cross reaches the frame's bottom edge: no status bar under it
				ui.Box(c.Key("frame-bottom")).FillWidth().Height(frameW).Shrink(0)
			} else {
				a.frameBottom(c)
			}
		} else {
			content()
		}
	})
	a.textOverlays(c)
	a.taskPickerView(c) // the picker of a task's status, ⌥-click on its box (taskstyle.go)
	a.contextView(c)
	// The mouse's back and forward buttons step through the places visited, as ⌘[ and ⌘] do
	if c.Shortcut(0, ui.KeyBack) {
		a.step(-1)
	}
	if c.Shortcut(0, ui.KeyForward) {
		a.step(1)
	}
	if c.Shortcut(ui.Cmd, ui.Key2) && !a.settings.PanelOpen {
		a.togglePanel()
	}
	a.welcomeView(c)
	a.updateView(c)
	a.collSettingsView(c)
	a.propDialog(c)
	a.tagRenameView(c)
	a.vaultDialogs(c)
	a.settingBandView(c)
	a.tickFlush(false) // a task ticked from the cross, its mark turned
	a.crashView(c)
	a.frameMeterView(c)
	a.askView(c)
	// the palette over the dialogs: ⌘P with one open shows it above them, not behind (#483)
	a.paletteView(c)
	a.lightboxView(c)
	a.fieldCaretView(c) // the caret of the field with the keys, over all of it (fieldcaret.go)
	// a screen goes back to the cross with Escape, as the PS3's ○ did: asked last, after what is in the screen or
	// over it (a day of the calendar, the palette, the editor's menus, a name being changed) took the key for itself;
	// a page's too from its text, which has no use for the key, unless the editor's menu is open, which it closes
	// (editorKey), and the account's from its fields, where a gamepad has no other way out (#700); the cross takes its
	// own keys (cross.go)
	if !home && (pn.screen == screenPage && !a.slash.open || pn.screen == screenAccount || !c.FocusTakesText()) && !a.modal() && !a.ctx.open && c.Shortcut(0, ui.KeyEscape) {
		switch {
		case pn.screen == screenPage && pn.find.open: // find/replace bar closes before leaving the page
			a.closeFindIn(pn)
		case a.panelShown(): // the page's side panel first, beside it: a second press goes back
			a.closePanel()
		case pn.screen == screenCollection && pn.bulk.on: // pages being chosen: the choosing ends first (#703)
			a.bulkClear(pn)
		default:
			a.comeHome()
		}
	}
	a.runLater()
	if a.propEditing != "" && !a.propEditSeen {
		a.flushPropEdit()
	}
	if a.renaming != nil && a.renameShown && !a.renameSeen { // renameField unmounted (category/folder/screen changed): do not freeze cross keys
		a.renaming, a.renameShown = nil, false
	}
	a.flushNotices()
	a.toastView(c)
	pn = a.pane()                        // active pane may have changed during panesView/runLater
	if pn.doc != nil && pn.coll == nil { // the boxes were read as the page's editor was built (pageBody)
		a.autosave(c)
	}
}

// bg is the page's background: Ryugo's, but in the dark not its black -
// its card's dark gray, a step below the sidebar.
func (a *app) bg(c *ui.Context) ui.Color {
	if t := ryugo.From(c); a.appTheme().colors(t.Dark).bg == "" { // Ryugo's own, dark and light: the page is its card (#491)
		return t.Colors.Card
	}
	return c.Theme().Background // a theme's page is its own color
}

// status is the line at the bottom: the file, whether it is saved, the caret.
func (a *app) status(c *ui.Context) {
	t := c.Theme()
	state := a.savedText()
	if !a.wframe.on { // in the frame, the card's edge is the line
		ui.Box(c.Key("status-line")).FillWidth().Height(1).Background(ryugo.From(c).Colors.Hairline) // the page ends here
	}
	bar := ui.Row(c.Key("status-bar")).Padding(3, 16, 3, 10).Justify(ui.End).AlignItems(ui.Center).Gap(12)
	wave := a.onWave()
	if wave { // the PS3's prompts stood clear of the screen's edge: room under them and at the sides (#698)
		bar.Padding(6, 26, 16, 26)
	}
	metaInk := t.TextMuted
	if wave {
		metaInk = crossInk.Alpha(0.76)
	}
	sep := func() {
		if !wave {
			return
		}
		ui.Box(c).Width(1).Height(11).Shrink(0).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.34), At: 0.5},
			{Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
	}
	a.statusH = bar.LayoutBounds().H // last frame's: what the notes at the window's bottom keep clear of (updhello.go)
	bar.Children(func() {
		a.statusHints(c)
		// the MCP server on: a dot of the accent, which opens the settings
		if a.mcpServer != nil {
			m := ui.Row(c.Key("mcp-status")).Gap(5).Padding(2, 6).Radius(rad(6)).AlignItems(ui.Center).
				Label(locales.AppMcpSettings()).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			xmbTip(c, m, locales.AppMcpServerOn(a.mcpURL()))
			if m.Hovered() {
				if wave {
					m.Background(ui.RGBA(255, 255, 255, 0.14))
				} else {
					m.Background(t.SurfaceHover)
				}
			}
			m.Children(func() {
				a.pulseDot(c)
				tx := ui.Text(c, locales.Mcp()).FontSize(11.5).FontWeight(600).TextColor(metaInk)
				if wave {
					tx.TextShadow(0, 1, 3, crossShadow)
				}
			})
			if m.Clicked() {
				a.openSettingsAt(tabAdvanced)
			}
		}
		a.agentStatus(c)
		a.syncBadge(c)
		a.statusExtras(c)
		// no file paths: what the settings ask for - the letters, how it is saved, the caret
		if a.settings.ShowChars {
			sep()
			_, chars := a.docStats()
			tx := ui.Text(c, locales.StatusChars(chars)).FontSize(11.5).FontFeatures("tnum").TextColor(metaInk)
			if wave {
				tx.TextShadow(0, 1, 3, crossShadow)
			}
		}
		if !a.settings.HideSaved {
			sep()
			st := ui.Text(c, strings.ToUpper(state[:1])+state[1:]).FontSize(11.5).TextColor(metaInk)
			if wave {
				st.TextShadow(0, 1, 3, crossShadow)
			}
			if a.saveErr != "" {
				st.TextColor(ryugo.From(c).Colors.Up)
			}
		}
		a.pageButtons(c)
	})
}

// pulseDot is the light that says the MCP server is up: a green drop - a
// gradient, lit from above, ringed in a thin line of another green - with a
// wave going out of it and fading, again and again, as a heartbeat.
func (a *app) pulseDot(c *ui.Context) {
	cl := ryugo.From(c).Colors
	base := cl.Down
	host := ui.Box(c.Key("mcp-pulse")).Size(18, 18).Shrink(0)
	var beat, late float32
	if !fx.still {
		beat = host.Keyframes("beat", []ui.Keyframe{{At: 0, Value: 0}, {At: 1800 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever})
		// a second wave, half a beat behind the first
		late = host.Keyframes("beat2", []ui.Keyframe{{At: 0, Value: 0}, {At: 900 * time.Millisecond, Value: 0}, {At: 2700 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever})
	}
	host.Center().Children(func() {
		if !fx.still {
			for i, v := range []float32{beat, late} {
				ui.Box(c.Key("wave"+strconv.Itoa(i))).Absolute().Top(4).Left(4).Size(10, 10).Radius(5).
					Background(base.Alpha(0.5*(1-v)*(1-v))).Scale(1+1.4*v, 1+1.4*v)
			}
		}
		breath := float32(1)
		if !fx.still {
			breath = 1 + 0.07*float32(math.Sin(float64(beat)*2*math.Pi))
		}
		ui.Box(c.Key("drop")).Size(10, 10).Radius(5).
			LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: ryugo.Mix(base, ui.Hex("#ffffff"), 0.55), To: ryugo.Mix(base, ui.Hex("#000000"), 0.1)})).
			Border(1, ryugo.Mix(base, ui.Hex("#d6ffe0"), 0.75)).
			InsetShadow(0, 1, 0, 0, ui.Hex("#ffffff").Alpha(0.35)).
			Scale(breath, breath)
	})
}

// runUI executes fn on the app's UI thread when a window loop is active, or directly in headless/test runs.
func (a *app) runUI(fn func()) {
	if a.runOnUI != nil {
		a.runOnUI(fn)
		return
	}
	fn()
}

// do runs fn on the library, holding the app's lock, and asks for a frame.
func (a *app) do(fn func() error) error {
	err := func() error {
		a.mu.Lock()
		defer a.mu.Unlock() // a panic in fn lets go too: the goroutine that recovers it may need the lock (guard)
		return fn()
	}()
	if a.invalidate != nil {
		a.invalidate()
	}
	return err
}

// doNextFrame has fn done at the start of the next frame, under the window's lock: what a goroutine found that the
// paint reads. The paint runs after the view, out of the lock, on the window's thread: a goroutine's a.do may run
// as it paints, but a frame never does (#582).
func (a *app) doNextFrame(fn func()) {
	a.do(func() error {
		a.nextFrame = append(a.nextFrame, fn)
		return nil
	})
}
