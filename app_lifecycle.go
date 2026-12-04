package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/internal/backup"
	caretfx "github.com/imhalid/celestine/internal/caret"
	"github.com/imhalid/celestine/internal/updater"
	"github.com/imhalid/celestine/locales"
)

const welcome = `Here you **don't see Markdown's marks**: what you type turns into structure as you type it.

## Try it

- At the start of a line, \# and a space: a heading. \- a list, 1. a numbered list, \[\] a task, \> a quote.
- Put words between two stars: **bold**. One star _italic_, backticks ` + "`code`" + `, two tildes ~~struck out~~.
- Three dashes on an empty line: a divider. Three backticks: a code block.
- ⌘B, ⌘I, ⌘U format; ⌘Z undoes a change.
  - Tab in, ⇧Tab out.

---

## Pages

- ⌘\\ is the home screen: ← and → choose a category, ↑ and ↓ a row, Return opens it; a collection opens in place.
- Space on a page's row is its menu: a sub-page, a new name, the trash. ⌃N makes a page in this collection.
- [ ] Click the box
- [x] A task that is done

> Each page is a folder in the library, with page.json in it: the app's own format.

⌘⇧M changes the caret: Slime, Line, Back-man or Speed demon.
`

func newApp(lib *Library) *app {
	a := &app{lib: lib, cur: newPaneState(), docs: map[*Page]*richtext.Document{}, jelly: caretfx.NewSlime(), clock: time.Now,
		indexState: indexState{sx: newSearchIndex(), firstFrame: make(chan struct{})}}
	a.histAt = -1
	a.meter.hud.Store(debugOnStart)
	a.loadSettings()
	a.glassAtLaunch = a.settings.Glass
	a.propBuf = map[string]*string{}
	for _, c := range lib.Collections {
		if len(c.Pages) > 0 {
			a.open(c.Pages[0])
			break
		}
	}
	return a
}

// seed gives an empty library a collection and a page to start from.
func seed(lib *Library) error {
	if len(lib.Collections) > 0 {
		return nil
	}
	_, err := seedWelcome(lib)
	return err
}

// bareLibrary is whether lib has nothing in it but its journal, if that.
func bareLibrary(lib *Library) bool {
	for _, c := range lib.Collections {
		if !c.Journal {
			return false
		}
	}
	return true
}

// seedWelcome makes the Notes collection with its Welcome page.
func seedWelcome(lib *Library) (*Page, error) {
	c, err := lib.NewCollection("Notes")
	if err != nil {
		return nil, err
	}
	p, err := c.NewPage(nil, "Welcome")
	if err != nil {
		return nil, err
	}
	return p, p.SaveText(welcome)
}

// mcpFlag is the command line's word for the app to turn its MCP server on (`celestine mcp` starts it, or the
// running app is handed it).
const mcpFlag = "--mcp"

// withoutMCPFlag is the command line without --mcp, and whether it was there.
func withoutMCPFlag(args []string) ([]string, bool) {
	if !slices.Contains(args, mcpFlag) {
		return args, false
	}
	return slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == mcpFlag }), true
}

// appIcon is the app's icon, for its window and its Dock (assets/): in the Dock's shape, a rounded
// square with room around it. winIcon is the one Windows has, the picture filling its square.
//
//go:embed assets/icon-512.png
var appIcon []byte

//go:embed assets/icon-win.png
var winIcon []byte

func main() {
	keychain = systemKeychain() // the secrets of the settings, out of the file (keychain.go); also needed by `celestine mcp` (#165)
	// `celestine mcp`: the app's MCP server for an agent over stdio, by way of the app itself (mcpbridge.go)
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(runMCP(os.Args[2:]))
	}
	// MyGo's own words, menus and text engine speak the window's language, not the system's (i18n.go).
	showLocale = func(tag string) { mygo.App.SetLocale(tag) }
	// One copy of the app at a time: a second one hands its command line to the first, which comes to the front,
	// and goes, before it opens the library - two would write the same file, and each would take the other's mark
	// of running for a crash (crash.go). --mcp goes with it, for the first to turn its MCP server on.
	// A rollback start carries the pid of the copy that restored it and is exiting, takes the flag off its
	// command line, and waits for that copy to exit before taking the single-instance lock (#338).
	var leaving int
	if len(os.Args) > 1 {
		var rest []string
		rest, leaving = updater.WithoutRollbackFlag(os.Args[1:])
		os.Args = append(os.Args[:1:1], rest...)
	}
	updater.WaitForExit(leaving, 15*time.Second)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// An update's first start is stamped before anything can fail, and a second start that finds the stamp
	// unproved puts the old program back and starts it (internal/updater).
	if note := updater.RollbackIfBroken(updater.Mark(), version); note != "" {
		if exe, err := os.Executable(); err == nil {
			exec.Command(exe, updater.RollbackArgs()...).Start()
		}
		log.Println(note)
		os.Exit(0)
	}
	var mcpOn bool
	os.Args, mcpOn = withoutMCPFlag(os.Args)
	// The library is a file of its own, next to the program: nothing else
	// opens it, and the two move together. A folder named on the command line
	// is a library of plain files, as before; the first time, a folder
	// library found here is taken into the file.
	var (
		lib   *Library
		store *Store
		err   error
	)
	restoreNote, restoreKind := "", toastOK
	arg, libPath := "", "" // libPath: the library opened, its file or its folder, for the recent documents (recent.go)
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	if info, serr := os.Stat(arg); arg != "" && serr == nil && info.IsDir() {
		root, _ := filepath.Abs(arg)
		libPath = root
		lib, err = OpenLibraryIn(&countFS{FS: OSFS{}}, root) // its writes counted: the sync goes a moment after them
	} else {
		file := LibraryFile()
		if arg != "" {
			file, _ = filepath.Abs(arg)
		}
		libPath = file
		bdir := backup.Dir()
		backup.Harden(bdir)                                    // tighten existing backups once on startup (#179)
		restored, rerr := applyRestore(bdir, file, time.Now()) // a backup chosen before the last quit is put in place first
		if rerr != nil {
			restored, restoreKind = locales.AppRestoreFailed(rerr.Error()), toastErr
		}
		restoreNote = restored
		if _, serr := os.Stat(file); serr != nil {
			if err := importFolderLibrary(file); err != nil {
				cannotOpen(nil, err)
				return
			}
		}
		if store, err = OpenStore(file); err == nil {
			store.BeginSnapshot() // the table read at once: not a query a folder and a page
			lib, err = OpenLibraryIn(store, StoreRoot)
			store.EndSnapshot()
		}
	}
	var newer *NewerFormatError
	if errors.As(err, &newer) {
		newerLibrary(store)
		return
	}
	if err != nil {
		cannotOpen(store, err)
		return
	}
	// A library with nothing in it yet but a journal (a new file, or one made and left empty): what it holds after
	// this is only what it makes for itself, and its first sync takes the account's copies of that (markPristine).
	// A folder's has its welcome page at once; one in a file has it once the settings say whether it is signed in
	// to an account (below).
	empty := bareLibrary(lib)
	if store == nil {
		if err := seed(lib); err != nil {
			cannotOpen(store, err)
			return
		}
	}
	a := newApp(lib)
	a.libPath = libPath
	if restoreNote != "" {
		a.say(restoreKind, restoreNote)
	}
	keychain = systemKeychain()                     // the secrets of the settings, out of the file (keychain.go)
	if dir, err := os.UserConfigDir(); err == nil { // the settings kept, not a test's
		a.settingsFile, a.settings = filepath.Join(dir, "celestine", "settings.json"), Settings{}
	}
	if store != nil {
		a.settingsStore = store
	}
	if a.settingsFile != "" || a.settingsStore != nil {
		a.loadSettings()
		a.seedNew(empty && store != nil)
		a.finishRenames()         // a title being typed when the app last went: its links follow now (#560)
		if a.keychainErr != nil { // its secrets not read: said, as no sign-out is (#163)
			a.say(toastWarn, locales.KeychainNoAnswer())
		}
		setLang(a.settings.Lang) // the window speaks the language that was chosen, or the system's
	}
	if !a.sy.seedWait { // wait for the first sync before creating a local journal for a signed-in fresh library
		if _, err := a.journal(); err != nil { // every library has its journal
			cannotOpen(store, err)
			return
		}
	}
	if len(lib.Damaged) > 0 { // left out, and left as they are on disk
		a.say(toastErr, locales.AppDamagedCollections(strings.Join(lib.Damaged, "; ")))
	}
	if empty {
		a.markPristine()
	}
	a.wel.on = a.wantWelcome() // the first opening, if it is one
	if !a.wel.on {             // the app opens on the cross, as the PS3 did on its own (#698)
		a.goHome()
	}
	if runtime.GOOS != "js" {
		go func() { defer a.guard(); clearOpenedCopies() }() // the copies a session that ended badly left
	}
	a.purgeTrash() // what has been in the trash trashDays is deleted for good
	a.prewarm()    // the pages' text, read away from the window
	if runtime.GOOS != "js" {
		rt := runtimeCrashLog()
		unclean, prevLog, rtText := markRunning(crashDir(), rt, time.Now()) // the last session that did not end as it should is told
		if unclean {
			a.crashPrev, a.crashOpen = prevLog, true
			switch {
			case rtText != "": // the panic that ended it, as the runtime wrote it
				a.crashPrev, a.crashText, a.crashPath = rt, rtText, rt
			case prevLog == "":
				a.crashText = locales.AppClosedWithoutLog()
			default:
				if b, err := os.ReadFile(prevLog); err == nil {
					a.crashText, a.crashPath = string(b), prevLog
				}
			}
		}
		time.AfterFunc(20*time.Second, func() { updater.Proved(updater.Mark(), version) }) // twenty seconds in, it has proved itself
	} else {
		browserOnHide(func() {
			a.mu.Lock()
			a.flush()
			if a.settingsDirty {
				a.saveSettings()
			}
			a.mu.Unlock()
			if store != nil {
				_ = store.Close()
			}
		})
	}
	mygo.App.OnQuit(relaunchAtQuit)               // an AppImage or macOS .app started again, as the app goes (relaunch.go)
	mygo.App.OnQuitCanceled(relaunchCancel)       // a canceled quit drops any pending relaunch
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { // what is written and not saved goes to its file before the app goes
		a.mu.Lock()
		if pn := a.pane(); pn.retitle.p != nil { // a title being typed: its links follow before the app goes
			r := pn.retitle
			pn.retitle = titleEdit{}
			a.relinkRenamed(r.p, r.from, false)
		}
		a.flush()
		a.keepPageIndexes(true) // the pages read again since the last write, for the next start (#594)
		if a.settingsDirty {    // what saveSettingsSoon left
			a.saveSettings()
		}
		a.mu.Unlock()
		a.syncAtQuit(6 * time.Second) // what was written since the last pass goes up before the app goes
		clearOpenedCopies()           // the copies of the one-file library's files that were opened
		markClean(crashDir())
		updater.Proved(updater.Mark(), version) // a first start that ended as it should has proved itself too
	})
	defer func() { // a panic of the program itself is written, too, and then goes on
		if r := recover(); r != nil {
			crashLog(crashDir(), r, debug.Stack(), time.Now())
			panic(r)
		}
	}()
	a.watchActive() // before Run: a notification's click that launched the app is told before WhenReady
	if runtime.GOOS != "js" {
		a.watchRecent() // and a library chosen from the system's recent documents (recent.go)
	}
	mygo.App.WhenReady(func() {
		if runtime.GOOS != "js" { // browsers have no native menu bar, so the window takes the app's shortcuts (appKeys)
			mygo.App.SetMenu(a.menu())
			a.menuBar = true
		}
		a.watchSync() // sync waits while offline, and runs at full speed out of sight (netsync.go)
		if runtime.GOOS != "js" {
			a.rememberLibrary() // the library opened, in the system's recent documents (recent.go)
		}
		opts := mygo.WindowOptions{Title: "celestine", Width: 1180, Height: 760, MinWidth: 640, MinHeight: 420,
			TitleBarStyle: mygo.TitleBarHiddenInset, TrafficLightPosition: trafficLights(),
			HideWindowButtons: ownWindowControls, Content: ui.View(a.view)}
		if runtime.GOOS == "darwin" {
			// the window's corners concentric with its cards' (cardR) at the Corners setting's measure, where
			// macOS 26 would draw them at 26, the cards then at 18; drawn by the system, they still widen near a
			// display's rounded corners (#446, #600)
			opts.CornerRadius = winCorner(a.cornerPercent())
		}
		if a.settings.Glass && runtime.GOOS == "darwin" {
			opts.Transparent = true
			opts.Vibrancy = mygo.VibrancyGlass
		}
		if a.wel.on && runtime.GOOS == "darwin" { // the first opening: the window waits, hidden, under the stage (welcome.go)
			opts.Hidden, opts.DisableShadow = true, true
			a.wel.clear = true
		}
		fadeIn := !a.wel.clear && runtime.GOOS != "js" // a browser's tab is there already
		if fadeIn {
			opts.Hidden = true
		}
		w := mygo.NewWindow(opts)
		a.wel.win = w
		if a.wel.clear {
			a.openStage()
		}
		if fadeIn { // shown once its first frame is drawn, and faded in: no blank window, no flash of the system's ground
			show := onlyOnce(func() {
				w.SetOpacity(0)
				w.Show()
				a.fadeWindow(w, 0, 1, 0, 0.22)
			})
			w.OnReadyToShow(show)
			// a platform that never says the frame is drawn still gets its window; the timer's call is made on the main
			// thread, as the window's are, and not under a lock the main thread could be waiting on (#567)
			time.AfterFunc(1500*time.Millisecond, func() { mygo.RunOnMain(show) })
		}
		a.win = w // the settings' window beside it, the app icon's look, the wallpaper's place: on every system (#629)
		a.invalidate = w.Invalidate
		a.runOnUI = mygo.RunOnMain
		mygo.App.OnSecondInstance(func(args []string, _ string) {
			a.handleSecondInstance(args)
		})
		if runtime.GOOS == "darwin" {
			a.keepInDock(w) // on macOS the window closed is hidden, and the app stays in the Dock (#632)
		}
		w.OnClosed(mygo.App.Quit) // the window closed is the app closed: the hidden quick note panel does not keep it on
		w.OnFocus(a.windowIn)     // back from another device: what it wrote comes
		w.OnBlur(a.windowOut)     // the server is not asked for changes behind other windows
		if runtime.GOOS != "js" {
			if runtime.GOOS == "windows" {
				w.SetIcon(winIcon) // the title bar and taskbar
			} else {
				w.SetIcon(appIcon) // the title bar and taskbar (Linux)
			}
			mygo.App.Dock.SetIcon(appIcon) // the Dock (macOS)
		}
		if runtime.GOOS != "js" { // a browser has no global key, and the panel's window would name the tab
			go func() { // the day's backup, a moment after the start, when the window is up, then periodic update checks (#327)
				defer a.guard()
				time.Sleep(4 * time.Second)
				a.do(func() error { a.backupDaily(); return nil })
				time.Sleep(4 * time.Second)
				a.do(func() error { a.checkUpdate(false); return nil })
				tk := time.NewTicker(time.Hour)
				defer tk.Stop()
				for range tk.C {
					a.do(func() error { a.checkUpdate(false); return nil })
				}
			}()
			go func() { defer a.guard(); a.watch(context.Background()) }()
			go func() { defer a.guard(); a.watchClipboard() }()
		}
		if a.settings.MCP || mcpOn { // on as it was left, or asked for by `celestine mcp` (do not persist --mcp, #182)
			a.startMCP(true, a.settings.MCP)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// importFolderLibrary takes a folder library found beside file (from before the one-file library) into a new
// library file, the first time: into file.importing, which becomes file only when it is whole. A copy that failed
// left a file that was there, so the next start skipped the import and opened part of the library (#141).
func importFolderLibrary(file string) error {
	for _, old := range []string{filepath.Join(filepath.Dir(file), "kitaplik"), "kitaplik"} {
		if !IsLibraryFolder(old) {
			continue
		}
		tmp := file + ".importing"
		for _, ext := range []string{"", "-wal", "-shm"} {
			os.Remove(tmp + ext) // what a failed import left
		}
		st, err := OpenStore(tmp)
		if err != nil {
			return err
		}
		st.Fast(true) // a copy of what is still there: no wait for each file
		err = CopyTree(OSFS{}, old, st, StoreRoot)
		st.Fast(false)
		if cerr := st.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp, file)
		}
		for _, ext := range []string{"-wal", "-shm"} {
			os.Remove(tmp + ext)
		}
		if err != nil {
			os.Remove(tmp)
		}
		return err
	}
	return nil
}

// cannotOpen says, in a window, that the library could not be opened and why, and quits when it is closed: a
// library's content is not a reason for the app to vanish with a line in a log no one reads (#134).
func cannotOpen(store *Store, err error) {
	setLang(savedLang(store))
	mygo.App.WhenReady(func() {
		mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageError,
			Title:   "Celestine",
			Message: locales.AppTheLibraryCouldNot(),
			Detail:  err.Error() + "\n\n" + locales.AppNothingWasChangedBackup(),
		})
		mygo.App.Quit()
	})
	if rerr := mygo.App.Run(); rerr != nil {
		log.Fatal(err)
	}
}

// newerLibrary says, in a window, that the library was written by a newer Celestine, and quits when it is closed: the
// app does not open the library, so that it does not write what it does not know (internal/library/format.go).
// The settings are not read yet: the window speaks the language they have chosen all the same.
func newerLibrary(store *Store) {
	setLang(savedLang(store))
	mygo.App.WhenReady(func() {
		mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageWarning,
			Title:   "Celestine",
			Message: locales.AppThisLibraryWasWritten(),
			Detail:  locales.AppUpdateCelestineOpenNothing(),
		})
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// savedLang is the language the settings have chosen, read as loadSettings reads them: from the library's file,
// or from the settings file beside it.
func savedLang(store *Store) string {
	var s struct {
		Lang string `json:"lang"`
	}
	var data []byte
	if store != nil {
		data = store.Meta(SettingsKey)
	}
	if dir, err := os.UserConfigDir(); data == nil && err == nil {
		data, _ = os.ReadFile(filepath.Join(dir, "celestine", "settings.json"))
	}
	json.Unmarshal(data, &s)
	return s.Lang
}

// windowIn and windowOut are the window's coming forward and going behind. They do their work off the window's thread, not in the call
// that raised them: showing or focusing a window is done by a frame that holds the app's lock (the welcome's Başla), and the system
// answers with the focus at once, in that very call. Taking the lock there waited for the frame that was waiting for it, and the
// window froze (TestWindowFocusDoesNotWaitForTheLock). One worker takes the window's last state each time it is woken, so that a window
// that came forward and went behind at once is behind, not forward; a flood of them is the last of them, never one dropped (#545).
func (a *app) windowIn() { a.windowEvent(true) }

func (a *app) windowOut() { a.windowEvent(false) }

func (a *app) windowEvent(forward bool) {
	a.winOnce.Do(func() {
		a.winWake = make(chan struct{}, 1)
		go func() {
			defer a.guard()
			for range a.winWake {
				fwd := a.winLast.Load()
				a.do(func() error {
					if fwd {
						a.windowFocused()
					} else {
						a.sy.behind = true
					}
					a.winBehind = !fwd // the glass matte behind other windows (glassLive)
					return nil
				})
			}
		}()
	})
	a.winLast.Store(forward)
	select {
	case a.winWake <- struct{}{}:
	default: // woken already: it reads the state when it goes, this one's
	}
}

// flush saves the open page now, if it changed.
func (a *app) flush() {
	pn := a.pane()
	if pn.page != nil && pn.dirty {
		a.savePane(pn)
	}
	a.flushPropEdit()
	if len(a.unsaved) > 0 {
		a.retryUnsaved()
	}
}

// autosave writes the file a moment after the last edit.
func (a *app) autosave(c *ui.Context) {
	if a.settingsStore != nil { // the browser's store writes later: what it said is shown once (#238)
		if err := a.settingsStore.WriteError(); err == nil {
			a.storeErr = ""
		} else if err.Error() != a.storeErr {
			a.storeErr = err.Error()
			a.fail(err)
		}
	}
	if len(a.unsaved) > 0 {
		if wait := retrySave - a.clock().Sub(a.unsavedAt); wait > 0 {
			c.After(wait)
		} else {
			a.retryUnsaved()
			c.After(retrySave)
		}
	}
	pn := a.pane()
	if !pn.dirty || pn.page == nil || a.settings.NoAutoSave {
		return
	}
	if a.saveErr != "" { // it failed: again a while after, not at every frame
		if wait := retrySave - a.clock().Sub(a.saveTried); wait > 0 {
			c.After(wait)
			return
		}
	}
	if wait := a.saveAfter() - a.clock().Sub(pn.editAt); wait > 0 {
		c.After(wait)
		return
	}
	if pn.doc.Text().Len() >= bigSave {
		a.saveAway()
		return
	}
	a.savePane(pn)
}

// bigSave is the length of a page's text, in letters, from which its autosave is made away from the frame: a page of
// a book's length (500 000 letters) takes some 30 ms to write and count, a pause in the typing that follows (#198).
// A smaller one is written in the frame, as a save asked for (flush, ⌘S) always is.
const bigSave = 100_000

// saveAway writes the open page as autosave does, its text made and counted in a goroutine and written in a.do. What
// it wrote is the page as it was then: if the page changed meanwhile, was saved, or another is open, nothing is
// written, and the next autosave writes it as it is.
func (a *app) saveAway() {
	if a.savingAway {
		return
	}
	pn := a.pane()
	a.rollRecurring()
	p, doc, t, ver := pn.page, pn.doc, pn.doc.Text(), pn.doc.Version()
	a.savingAway = true
	go func() {
		defer a.guard()
		defer a.do(func() error { a.savingAway = false; return nil }) // a panic too: the next autosave can begin
		body := encodeBody(t)
		words := len(strings.Fields(t.PlainText()))
		a.do(func() error {
			if pn.page != p || pn.doc != doc || doc.Version() != ver || !pn.dirty || a.settings.NoAutoSave {
				return nil
			}
			a.wroteBody(pn, body, words)
			return nil
		})
	}()
}

func (a *app) save() { a.savePane(a.pane()) }

func (a *app) savePane(pn *paneState) {
	a.rollRecurring()
	a.wroteBody(pn, encodeBody(pn.doc.Text()), -1)
}

// wroteBody writes body as pn's page's file, and notes it: words are its words, counted with a fold's lines too
// (folding is not writing, #128), or -1 to count them here, which is done only when the body is new.
func (a *app) wroteBody(pn *paneState, body string, words int) {
	if body == pn.lastSave {
		pn.dirty = false
		return
	}
	if err := pn.page.Save(body); err != nil {
		if errors.Is(err, ErrLocked) { // a past day (#622): an edit that reached its text is put back
			pn.dirty = false
			a.takeOutside(pn.page)
			a.sayLocked()
			return
		}
		a.saveErr, a.saveTried = err.Error(), a.clock()
		return
	}
	a.saveErr = ""
	if words < 0 {
		words = len(strings.Fields(pn.doc.Text().PlainText()))
	}
	pn.lastSave, pn.lastWords, pn.dirty = body, words, false
	a.savedAt = a.clock()
	a.linksStale()
}

// retrySave is how long after a failed save it is tried again.
const retrySave = 5 * time.Second

// retryUnsaved saves again the pages left with a save that failed, and forgets those it could save.
func (a *app) retryUnsaved() {
	a.unsavedAt = a.clock()
	for p := range a.unsaved {
		doc := a.docs[p]
		if doc == nil {
			delete(a.unsaved, p)
			continue
		}
		if err := p.Save(encodeBody(doc.Text())); err == nil {
			delete(a.unsaved, p)
			a.linksStale()
		}
	}
}

// handleSecondInstance handles command-line arguments forwarded from another launch.
func (a *app) handleSecondInstance(args []string) {
	if slices.Contains(args, mcpFlag) { // `celestine mcp` found the server off: it is turned on without persisting (#182)
		a.do(func() error {
			if a.mcpServer == nil {
				a.startMCP(true, false)
			}
			return nil
		})
	}
	a.bringToFront()
}

// bringToFront is the app started again while it runs: its window comes to the front, out of the Dock if it was
// there - or, while the welcome plays, the welcome's.
func (a *app) bringToFront() {
	a.do(func() error {
		if a.wel.clear && a.wel.stage != nil {
			a.wel.stage.Focus()
			return nil
		}
		if w := a.wel.win; w != nil {
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
		}
		return nil
	})
}
