package main

import (
	"testing"
	"time"

	"github.com/imhalid/celestine/locales"
)

// A phone: the sidebar is a drawer that ☰ opens and that goes as something is opened; one pane, no side
// panel; what opens beside opens here; the commands of the panes and the panel are dim.
func TestPhoneLayout(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	defer func() { phone = false; rowH = 30 }()
	a.forcePhone = true
	tt.SetSize(390, 844)
	tt.Advance(300 * time.Millisecond)
	if !phone || rowH != 42 {
		t.Fatalf("not a phone: %v, rows %v", phone, rowH)
	}
	if err := tt.Click(locales.CrossHome()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !a.atHome(a.pane()) {
		t.Fatal("the header's home button did not show the cross")
	}
	a.open(coll.Pages[0])
	tt.Advance(600 * time.Millisecond)
	if a.pane().page != coll.Pages[0] || a.atHome(a.pane()) {
		t.Fatalf("a page did not open over the cross: %v", a.pane().page)
	}
	for _, it := range a.commands() {
		if it.title == msg("Yan paneli aç/kapat") && it.off == "" {
			t.Fatalf("%q is offered on a phone", it.title)
		}
	}
	// a desktop window is not a phone
	a.forcePhone = false
	tt.SetSize(1000, 700)
	tt.Advance(300 * time.Millisecond)
	if phone || rowH != 30 {
		t.Fatalf("a desktop window is laid out as a phone: %v %v", phone, rowH)
	}
}
