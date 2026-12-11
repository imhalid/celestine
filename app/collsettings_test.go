package main

import (
	"github.com/imhalid/celestine/locales"
	"os"
	"strings"
	"testing"
	"time"
)

// TestCollSettings opens a collection's settings, changes it,
// cancels (as it was), changes again and saves (kept, on disk).
func TestCollSettings(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	if err := tt.Click(locales.CollectionOptions("Kitaplar")); err != nil { // the head's options
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(msg("settings2")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !a.cs.open || a.cs.coll != coll {
		t.Fatal("not open")
	}
	a.cs.draft.Name, a.cs.draft.Icon, a.cs.draft.Color = "Okuma", "book", "c3"
	tt.Click("Vazgeç")
	tt.Advance(600 * time.Millisecond)
	if !a.asking.open || !a.cs.open {
		t.Fatal("changes let go without asking")
	}
	if err := tt.Click(locales.CollectionDiscard()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if coll.Name != "Kitaplar" || coll.Icon != "" || a.cs.open {
		t.Fatalf("cancel: %q %q", coll.Name, coll.Icon)
	}
	// again: a property, a page noun, saved
	a.openCollSettings(coll, 1)
	tt.Frame() // opened from outside a frame: ask for one
	tt.Advance(1500 * time.Millisecond)
	a.cs.newName, a.cs.newType, a.cs.newTags = "Durum", 0, []string{"Okunacak", "Okundu"}
	a.addDraftProp()
	a.cs.draft.PageNoun = "kitap"
	a.cs.draft.Description = "Okuduklarım"
	tt.Frame()
	if coll.Prop("durum") != nil {
		t.Fatal("the draft changed the collection before saving")
	}
	if err := tt.Click("Kaydet"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if coll.Prop("durum") == nil || !tt.HasText("Okuduklarım") || newPageLabel(coll) != "Yeni kitap" {
		t.Fatalf("saved: %+v %v", coll.Properties, tt.Texts())
	}
	data, _ := os.ReadFile(coll.Dir + "/" + CollectionFile)
	for _, want := range []string{`"pageNoun": "kitap"`, `"name": "Durum"`, `"type": "table"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("not on disk: %s", want)
		}
	}
	tt.Click("Yeni kitap")
	tt.Frame()
	if a.pane().page == nil || a.pane().page.Coll != coll {
		t.Fatalf("new page not opened: %v", a.pane().page)
	}
}

// TestSharedProps: a property of another collection is offered by name.
func TestSharedProps(t *testing.T) {
	lib, _, one, two := dragLibrary(t)
	one.AddProperty("Yazar", PropText, nil)
	one.AddProperty("Durum", PropChoice, []string{"Açık", "Kapalı"})
	a := newApp(lib)
	a.openCollSettings(two, 1)
	if got := a.sharedProps("dur"); len(got) != 1 || got[0].p.Name != "Durum" || got[0].from != "Bir" {
		t.Fatalf("offered: %+v", got)
	}
	a.cs.draft.Properties = append(a.cs.draft.Properties, got(a, "Durum"))
	if got := a.sharedProps("dur"); len(got) != 0 {
		t.Fatal("offered again once in the draft")
	}
}

func got(a *app, name string) Property { return a.sharedProps(name)[0].p }

// TestViewOptions: a table shows the configured columns.
func TestViewOptions(t *testing.T) {
	_, tt, coll := viewsLibrary(t)
	coll.AddProperty("Durum", PropChoice, []string{"Yapılacak", "Bitti"})
	coll.AddProperty("Yazar", PropText, nil)
	coll.View().Columns = []string{"prop:yazar", "created"}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Yazar") || tt.HasText("Üst sayfa") || tt.HasText("Değiştirilme") {
		t.Fatalf("columns: %v", tt.Texts())
	}
}

// TestItoaNegative checks that itoa writes a negative number as it is: the page history keys the copy of the page as
// it was with -1, and "0" for it was the front copy's key (#377).
func TestItoaNegative(t *testing.T) {
	for n, want := range map[int]string{-1: "-1", 0: "0", 7: "7", 120: "120", -35: "-35"} {
		if got := itoa(n); got != want {
			t.Errorf("itoa(%d) = %q, want %q", n, got, want)
		}
	}
}
