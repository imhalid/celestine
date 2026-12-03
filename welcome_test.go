package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func welcomeApp(t *testing.T) *app {
	welcomeShaders = false
	t.Cleanup(func() { welcomeShaders = true })
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := seed(lib); err != nil {
		t.Fatal(err)
	}
	a := newApp(lib)
	a.wel.on = true
	return a
}

// TestWelcome: the logo and the name rise, and nothing more; Başla opens the app, and the welcome is done.
func TestWelcome(t *testing.T) {
	a := welcomeApp(t)
	tt := ui.NewTester(a.view, 560, 660)
	tt.Advance(1500 * time.Millisecond)
	if !a.wel.chosen || !tt.HasText("Başla") || !tt.HasText("Celestine") {
		t.Fatalf("the welcome is not up: %v", tt.Texts())
	}
	if !a.modal() {
		t.Fatal("the app takes keys under the welcome")
	}
	tt.Advance(2 * time.Second)
	if !a.wel.goAt.IsZero() {
		t.Fatal("the opening started without Başla")
	}
	// the name, and no line under it (#507)
	if !tt.HasText("Celestine") || len(tt.Texts()) > 3 {
		t.Fatalf("not the name alone: %v", tt.Texts())
	}
	// only the pill is the button: its glow, round it, is not
	r, _ := tt.Find("Başla")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2+48)
	tt.Frame()
	if !a.wel.goAt.IsZero() {
		t.Fatal("a click in the glow, off the button, started the opening")
	}
	if err := tt.Click("Başla"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * time.Second)
	if a.wel.on {
		t.Fatalf("the welcome did not end: %v", tt.Texts())
	}
	if !a.settings.WelcomeDone {
		t.Fatal("it will be shown again")
	}
}

// The settings start the welcome again: the button is in the appearance, it closes the settings, and the welcome is up from its start.
func TestWelcomeAgainFromSettings(t *testing.T) {
	a := welcomeApp(t)
	a.wel.on, a.settings.WelcomeDone = false, true
	tt := ui.NewTester(a.view, 900, 6000) // tall: the button is low on the page
	a.openSettings()
	a.pane().settingsTab = tabAppearance
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("Yeniden başlat"); err != nil {
		t.Fatalf("no button: %v %v", err, tt.Texts())
	}
	tt.Frame()
	if !a.wel.on || (a.pane().screen == screenSettings) || a.settings.WelcomeDone || !a.wel.goAt.IsZero() {
		t.Fatalf("the welcome did not start again: on %v, settings %v, done %v", a.wel.on, (a.pane().screen == screenSettings), a.settings.WelcomeDone)
	}
	tt.Advance(500 * time.Millisecond)
	if !a.wel.chosen {
		t.Fatal("the welcome did not start again")
	}
}

// Esc opens the app at once, with nothing after it.
func TestWelcomeSkip(t *testing.T) {
	a := welcomeApp(t)
	tt := ui.NewTester(a.view, 560, 660)
	tt.Advance(500 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.wel.on || !a.settings.WelcomeDone {
		t.Fatalf("the welcome did not end on Esc: on %v, done %v", a.wel.on, a.settings.WelcomeDone)
	}
}

// Showing or focusing the app's window from a frame that holds the app's lock (Başla does) makes the system answer with the focus in that
// same call: the answer must not wait for the lock, or the window freezes.
func TestWindowFocusDoesNotWaitForTheLock(t *testing.T) {
	a := welcomeApp(t)
	a.mu.Lock()
	done := make(chan struct{})
	go func() { a.windowIn(); a.windowOut(); close(done) }() // forward, then behind: it ends behind
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		a.mu.Unlock()
		t.Fatal("the focus handlers wait for the lock a frame holds")
	}
	a.mu.Unlock()
	for i := 0; i < 200; i++ { // and they do their work once the frame lets go
		a.mu.Lock()
		behind := a.sy.behind
		a.mu.Unlock()
		if behind {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("going behind was not noted")
}

// The window is shown by whichever comes first, its first frame drawn or a timer, and showing it waits for the main
// thread; the frame's call is made on the main thread. A call while the first one waits returns at once, rather than
// waiting for it and holding the thread it waits for, which hid the window for good when a big library's first frame
// took over the timer's 1.5 s (#567).
func TestOnlyOnceDoesNotWaitForTheFirst(t *testing.T) {
	posted := make(chan func()) // the main thread's queue
	runs := 0
	show := onlyOnce(func() {
		runs++
		ran := make(chan struct{})
		posted <- func() { close(ran) } // as MyGo's onMain: post to the main thread, and wait
		<-ran
	})
	timer := make(chan struct{})
	go func() { show(); close(timer) }()
	main := make(chan struct{})
	go func() { // the main thread: the frame drawn calls show before it runs what the timer posted
		fn := <-posted
		show()
		fn()
		close(main)
	}()
	for _, ch := range []chan struct{}{timer, main} {
		select {
		case <-ch:
		case <-time.After(2 * time.Second):
			t.Fatal("the second call waits for the first, which waits for the main thread")
		}
	}
	if runs != 1 {
		t.Fatalf("shown %d times", runs)
	}
}

// A flood of the window's comings and goings, more than any buffer held, while a frame holds the lock, ends in the
// last of them: the window behind is behind, never left in front by one dropped (#545).
func TestWindowEventsFloodEndsLast(t *testing.T) {
	a := welcomeApp(t)
	a.mu.Lock()
	for i := 0; i < 200; i++ {
		a.windowIn()
	}
	a.windowOut() // the last, behind a full buffer's worth of the others
	a.mu.Unlock()
	for i := 0; i < 200; i++ {
		a.mu.Lock()
		behind := a.winBehind
		a.mu.Unlock()
		if behind {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the last state, behind, was not taken")
}
