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
	if dir := os.Getenv("CLOCK_SHOT"); dir != "" {
		f, _ := os.Create(dir)
		png.Encode(f, tt.Image())
		f.Close()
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
