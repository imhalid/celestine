package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestStatusExtras: what the settings turn on is in the status bar; what was taken away of it
// (the path, the reading time, the selected letters, the words, the links, the last edit,
// today's count) is not, whatever an old settings file says.
func TestStatusExtras(t *testing.T) {
	a, tt := newTestApp(t, "bir iki üç\n\nikinci paragraf\n")
	tt.SetSize(1300, 700)
	tt.Frame()
	if tt.HasText("Satır 2") {
		t.Fatalf("the caret's place is shown before it is asked for")
	}
	a.settings.ShowPos = true
	a.pane().doc.SetSelection(13, 13) // in the second paragraph
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if texts := strings.Join(tt.Texts(), "|"); !strings.Contains(texts, "Satır 2, sütun") {
		t.Fatalf("no caret place: %v", tt.Texts())
	}
	a.pane().doc.SetSelection(0, 5)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	for _, gone := range []string{"harf seçili", "dk okuma", "geri bağlantı", "düzenlendi", "kelime"} {
		if strings.Contains(strings.Join(tt.Texts(), "|"), gone) {
			t.Fatalf("%q is in the status bar: %v", gone, tt.Texts())
		}
	}
}

// An old settings file with the keys that were taken away opens without trouble.
func TestOldStatusKeysIgnored(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	if err := json.Unmarshal([]byte(`{"showWords":true,"showPath":true,"showToday":true,"showLinks":true,"showEdited":true,"showSel":true,"showReading":true,"showPos":true}`), &a.settings); err != nil {
		t.Fatal(err)
	}
	tt.SetSize(1000, 600)
	tt.Frame()
	if !a.settings.ShowPos {
		t.Fatal("the kept setting was lost")
	}
}

// TestStatusBarCalendarHints: the calendar's prompts say what its keys do, on its days and in a day's pages, where
// Escape goes back to the day rather than home.
func TestStatusBarCalendarHints(t *testing.T) {
	a, tt, _ := viewsLibrary(t) // Anna Karenina made 25 October 2026
	j, err := a.journal()
	if err != nil {
		t.Fatal(err)
	}
	a.openCollection(j)
	a.openCalDay(time.Date(2026, 10, 25, 0, 0, 0, 0, time.Local))
	tt.Frame()
	tt.Advance(time.Second)
	for _, w := range []string{msg("calendar_hintDay"), msg("calendar_hintMonth"), msg("cross_home")} {
		if !tt.HasText(w) {
			t.Fatalf("no %q on the days: %v", w, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(time.Second)
	if a.pane().calLine != 1 || !tt.HasText(msg("common_back")) || slices.Contains(tt.Texts(), msg("calendar_hintMonth")) {
		t.Fatalf("in the day's pages (line %d): %v", a.pane().calLine, tt.Texts())
	}
	if arms, ok := padArms("←→↑↓"); !ok || arms != [4]bool{true, true, true, true} {
		t.Fatalf("the arrows are not a pad: %v", arms)
	}
	if _, ok := padArms("Esc"); ok {
		t.Fatal("Esc is read as arrows")
	}
}
