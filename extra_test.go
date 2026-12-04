package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

func TestHideStatusBar(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	tt.Frame()
	if !tt.HasText("Kaydedildi") {
		t.Fatalf("no status bar to hide: %v", tt.Texts())
	}
	a.settings.HideStatus = true
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("Kaydedildi") {
		t.Fatal("the status bar is still drawn")
	}
	if readingTime(0) != "" || readingTime(150) != duration(45) || readingTime(1000) != duration(300) {
		t.Fatalf("%q %q %q", readingTime(0), readingTime(150), readingTime(1000))
	}
}

// What is shown puts its commands first, and a selection brings its formats.
func TestPaletteContext(t *testing.T) {
	a, tt := newTestApp(t, "bir iki üç\n")
	tt.Frame()
	for _, it := range a.commands() {
		if strings.HasPrefix(it.title, "Seçimi") {
			t.Fatalf("a format without a selection: %q", it.title)
		}
	}
	a.pane().doc.SetSelection(0, 3)
	var bold *palItem
	items := a.commands()
	for i := range items {
		if items[i].title == "Seçimi kalın yap" {
			bold = &items[i]
		}
	}
	if bold == nil || bold.boost == 0 {
		t.Fatalf("no format commands for a selection: %+v", bold)
	}
	a.runItem(*bold)
	if f := a.pane().doc.Text().Slice(0, 3); !strings.Contains(f.String(), "bir") {
		t.Fatal("text changed")
	}
	// page commands beat the same words elsewhere
	if got := a.paletteItems(">sayfa"); len(got) == 0 {
		t.Fatal("nothing")
	}
}

func TestTabAsSpaces(t *testing.T) {
	a, tt := newTestApp(t, "bir\n\niki\n")
	a.settings.TabSpaces = 4
	a.pane().doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Advance(50 * time.Millisecond)
	if !strings.HasPrefix(a.pane().doc.Text().String(), "    bir") {
		t.Fatalf("tab as spaces: %q", a.pane().doc.Text().String())
	}
	if a.tabText() != "    " {
		t.Fatal("tabText")
	}
	a.settings.TabSpaces = 0
	if a.tabText() != "\t" {
		t.Fatal("tabText default")
	}
}

// What dragging does in the sidebar, the palette does: a page up or down its row, out of its parent, into another collection.
func TestMoveCommands(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	c := a.pane().page.Coll
	p2, _ := c.NewPage(nil, "İkinci")
	p3, _ := c.NewPage(nil, "Üçüncü")
	other, _ := a.lib.NewCollection("Başka")
	a.open(p3)
	tt.Frame()
	order := func() string {
		var s []string
		for _, p := range c.Pages {
			s = append(s, p.Title)
		}
		return strings.Join(s, ",")
	}
	runCmd(t, a, ">yukarı taşı", locales.MoveThePageUpInIts())
	if got := order(); got != "Sayfa,Üçüncü,İkinci" {
		t.Fatalf("up: %s", got)
	}
	runCmd(t, a, ">aşağı taşı", locales.MoveThePageDownInIts())
	if got := order(); got != "Sayfa,İkinci,Üçüncü" {
		t.Fatalf("down: %s", got)
	}
	// the end of the row says so
	for _, it := range a.commands() {
		if it.title == locales.MoveThePageDownInIts() && it.off == "" {
			t.Fatal("down at the end is allowed")
		}
	}
	runCmd(t, a, ">taşı başka", "Sayfayı taşı: Başka")
	if p3.Coll != other || len(other.Pages) != 1 {
		t.Fatalf("not moved: %v", p3.Coll.Name)
	}
	_ = p2
	a.openCollection(other)
	tt.Frame()
	runCmd(t, a, ">koleksiyonu aşağı", "Koleksiyonu aşağı taşı")
}
