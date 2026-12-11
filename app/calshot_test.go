package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestCalendarShots saves frames of the Journal's calendar to the folder CAL_SHOT names, a month change among them
// frame by frame, to be looked at; without it, it is skipped.
func TestCalendarShots(t *testing.T) {
	dir := os.Getenv("CAL_SHOT")
	if dir == "" {
		t.Skip("CAL_SHOT unset")
	}
	a, tt, _ := viewsLibrary(t)
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	tt.Frame()
	tt.Frame()
	tt.Advance(time.Second)
	shot := func(name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	shot("cal-rest")
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	for i := range 8 {
		tt.Advance(40 * time.Millisecond)
		shot(fmt.Sprintf("cal-next-%d", i))
	}
	tt.Advance(time.Second)
	shot("cal-next-rest")
	tt.Key(0, ui.KeyPageUp)
	tt.Frame()
	for i := range 8 {
		tt.Advance(40 * time.Millisecond)
		shot(fmt.Sprintf("cal-back-%d", i))
	}
	tt.Advance(time.Second)
	shot("cal-back-rest")
	a.openCalDay(time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local))
	tt.Frame()
	tt.Advance(2 * time.Second)
	shot("cal-oct")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(time.Second)
	shot("cal-oct-pages")
	// the day's number rolling: 4 to 5, and 9 to 10
	for _, from := range []int{4, 9} {
		a.openCalDay(time.Date(2026, 11, from, 0, 0, 0, 0, time.Local))
		tt.Frame()
		tt.Advance(2 * time.Second)
		tt.Key(0, ui.KeyRight)
		tt.Frame()
		for i := range 4 {
			tt.Advance(40 * time.Millisecond)
			shot(fmt.Sprintf("cal-roll%d-%d", from, i))
		}
	}
	tt.Advance(time.Second)
	a.openPalette()
	tt.Frame()
	tt.Advance(time.Second)
	shot("status-palette")
}

// TestStatusShots saves the status bar of a collection and of a page's find to the folder CAL_SHOT names.
func TestStatusShots(t *testing.T) {
	dir := os.Getenv("CAL_SHOT")
	if dir == "" {
		t.Skip("CAL_SHOT unset")
	}
	a, tt, _ := viewsLibrary(t)
	tt.Advance(time.Second)
	save := func(name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	save("status-collection")
	a.openIn(a.pane(), a.pane().coll.Pages[0])
	tt.Frame()
	a.openFind()
	tt.Frame()
	tt.Advance(time.Second)
	save("status-find")
}
