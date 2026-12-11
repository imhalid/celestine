package main

import (
	"image/png"
	"os"
	"testing"
	"time"
)

// TestToastsInClockPane: over the wave a notice is in the pane of the day and the time, one at a time: the second
// waits, its time not started, until the first is gone; one that could be undone comes at once, the one up giving
// way, with no button in it; and the time is in its pane the frame the notice ends, not a frame after.
func TestToastsInClockPane(t *testing.T) {
	a, tt, _ := viewsLibrary(t)
	tt.Frame()
	if !a.clockShown() {
		t.Fatal("the pane of the day and the time is not at the window's top")
	}
	baseW := a.clockAt.W
	a.do(func() error {
		a.toastOf(toastOK, "First", "", nil)
		a.toastOf(toastInfo, "Second", "", nil)
		return nil
	})
	tt.Frame()
	tt.Frame()
	items := a.toasts.items
	if len(items) != 2 || items[0].at.IsZero() || !items[1].at.IsZero() {
		t.Fatalf("both shown at once, or neither: %+v", items)
	}
	if !a.clockBusy {
		t.Fatal("the pane is not open for the notice")
	}
	if a.clockAt.W < baseW-0.5 {
		t.Fatalf("clock placeholder shrank from %v to %v while notice was open", baseW, a.clockAt.W)
	}
	if dir := os.Getenv("CLOCK_SHOT"); dir != "" {
		f, _ := os.Create(dir)
		png.Encode(f, tt.Image())
		f.Close()
	}
	// Duplicate identical notice extends its stay instead of expiring at the original deadline.
	origUntil := items[0].until
	tt.Advance(2 * time.Second)
	a.do(func() error { a.toastOf(toastOK, "First", "", nil); return nil })
	tt.Frame()
	if !a.toasts.items[0].until.After(origUntil.Add(time.Second)) {
		t.Fatalf("duplicate notice did not extend stay: orig %v, now %v", origUntil, a.toasts.items[0].until)
	}
	tt.Advance(time.Duration(toastStay*float64(time.Second)) + 100*time.Millisecond)
	tt.Frame()
	tt.Frame()
	if len(a.toasts.items) != 1 || a.toasts.items[0].text != "Second" || a.toasts.items[0].at.IsZero() {
		t.Fatalf("the second notice does not come after the first: %+v", a.toasts.items)
	}
	undone := false
	a.do(func() error { a.toastAction("Deleted", "Undo", func() { undone = true }); return nil })
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if len(a.toasts.items) != 1 || a.toasts.items[0].text != "Deleted" || a.toasts.items[0].at.IsZero() {
		t.Fatalf("a notice that could be undone does not come at once: %+v", a.toasts.items)
	}
	if tt.HasText("Undo") || undone {
		t.Fatal("the notice in the pane has a button, which a pad cannot reach")
	}
	if !tt.HasText("⌘Z") {
		t.Fatalf("the notice with an action does not show the ⌘Z keyboard hint: %v", tt.Texts())
	}
	tt.Advance(time.Duration((a.toasts.items[0].stay+toastOut)*float64(time.Second)) + 100*time.Millisecond)
	tt.Frame()
	tt.Frame()
	if _, at := crossDay(a.clock()); !tt.HasText(at) {
		t.Fatal("the time is gone from its pane the frame the notice ends")
	}
	if len(a.toasts.items) != 0 || a.clockBusy {
		t.Fatalf("the pane stays open with no notice: %+v", a.toasts.items)
	}
}

// TestClockSaysNoSync: the pane of the day and the time says nothing of a sync, which the status bar says: its width
// is the same while the library syncs, closed and with a notice in it, and the time stays in it (#729).
func TestClockSaysNoSync(t *testing.T) {
	a, tt, _ := viewsLibrary(t)
	tt.Frame()
	closed := a.clockAt
	syncing := func() {
		a.sy.busy, a.sy.progDone, a.sy.progTotal = true, 3, 10
		for range 20 {
			tt.Frame()
			tt.Advance(30 * time.Millisecond)
		}
	}
	syncing()
	if a.clockAt != closed {
		t.Fatalf("the clock was %v, syncing %v", closed, a.clockAt)
	}
	a.sy.busy = false
	a.do(func() error { a.toastOf(toastInfo, "Synced", "", nil); return nil })
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	syncing()
	at, ok := tt.Find("15:00")
	if !ok {
		t.Fatalf("no time: %v", tt.Texts())
	}
	if edge := closed.X + closed.W; at.X+at.W > edge-22 { // the clock's face is after it, in the pane
		t.Fatalf("the time ends at %v, past the pane's %v less its face", at.X+at.W, edge)
	}
}

// TestStatusBarSaysSyncing: while a pass goes, the status bar says the library is syncing (#729).
func TestStatusBarSaysSyncing(t *testing.T) {
	a, tt, _ := viewsLibrary(t)
	a.settings.SyncMode, a.sy.status, a.sy.busy = "dir", "x", true
	tt.Frame()
	if !tt.HasText("⇅ " + msg("sync_syncing")) {
		t.Fatalf("the status bar does not say the sync: %v", tt.Texts())
	}
}
