package main

import (
	"image/png"
	"os"
	"testing"
	"time"
)

// TestToastsInClockPane: over the wave a notice is in the pane of the day and the time, one at a time: the second
// waits, its time not started, until the first is gone; one with a button comes at once, the one up giving way.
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
		t.Fatalf("a notice with a button does not come at once: %+v", a.toasts.items)
	}
	tt.Click("Undo")
	if !undone {
		t.Fatal("the notice's button in the pane does not run")
	}
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if len(a.toasts.items) != 0 || a.clockBusy {
		t.Fatalf("the pane stays open with no notice: %+v", a.toasts.items)
	}
}
