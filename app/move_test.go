package main

import (
	"os"
	"path/filepath"
	"testing"
)

// dragLibrary: collection "Bir" with pages A, B, C (B has a sub-page B1),
// and an empty collection "İki".
func dragLibrary(t *testing.T) (*Library, map[string]*Page, *Collection, *Collection) {
	t.Helper()
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	one, _ := lib.NewCollection("Bir")
	two, _ := lib.NewCollection("İki")
	ps := map[string]*Page{}
	for _, name := range []string{"A", "B", "C"} {
		ps[name], _ = one.NewPage(nil, name)
	}
	ps["B1"], _ = one.NewPage(ps["B"], "B1")
	return lib, ps, one, two
}

func order(ps []*Page) []string { return titles(ps) }

func TestMovePage(t *testing.T) {
	lib, ps, one, two := dragLibrary(t)
	// Reorder: C to the top.
	if err := lib.MovePage(ps["C"], one, nil, 0); err != nil {
		t.Fatal(err)
	}
	if got := order(one.Pages); !equal(got, []string{"C", "A", "B"}) {
		t.Fatalf("reorder: %v", got)
	}
	// Under another page: B (with B1) under A; its folder goes along.
	oldB1 := ps["B1"].Dir
	if err := lib.MovePage(ps["B"], one, ps["A"], 0); err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(ps["B"].Dir) != ps["A"].Dir || filepath.Dir(ps["B1"].Dir) != ps["B"].Dir {
		t.Fatalf("folders: %s %s", ps["B"].Dir, ps["B1"].Dir)
	}
	if _, err := os.Stat(oldB1); !os.IsNotExist(err) {
		t.Fatal("the old folder is still there")
	}
	if body, err := ps["B1"].Text(); err != nil || body != "" {
		t.Fatalf("B1 unreadable after the move: %v", err)
	}
	// Not under itself.
	if err := lib.MovePage(ps["A"], one, ps["B1"], 0); err == nil {
		t.Fatal("a page went under its own sub-page")
	}
	// To another collection, sub-pages and all.
	if err := lib.MovePage(ps["A"], two, nil, 0); err != nil {
		t.Fatal(err)
	}
	if ps["B1"].Coll != two || len(one.Pages) != 1 || filepath.Dir(ps["A"].Dir) != two.Dir {
		t.Fatalf("across: coll %v, left %v", ps["B1"].Coll.Name, order(one.Pages))
	}
	// Read back: the same tree, in the same order.
	again, _ := OpenLibrary(lib.Root)
	var a1, a2 *Collection
	for _, c := range again.Collections {
		switch c.Name {
		case "Bir":
			a1 = c
		case "İki":
			a2 = c
		}
	}
	if !equal(order(a1.Pages), []string{"C"}) || !equal(order(a2.Pages), []string{"A"}) ||
		!equal(order(a2.Pages[0].Children), []string{"B"}) || !equal(order(a2.Pages[0].Children[0].Children), []string{"B1"}) {
		t.Fatalf("read back: %v %v", order(a1.Pages), order(a2.Pages))
	}
}

func TestOrderSurvives(t *testing.T) {
	lib, ps, one, _ := dragLibrary(t)
	lib.MovePage(ps["A"], one, nil, 3) // A to the end
	again, _ := OpenLibrary(lib.Root)
	for _, c := range again.Collections {
		if c.Name == "Bir" && !equal(order(c.Pages), []string{"B", "C", "A"}) {
			t.Fatalf("order after reopening: %v", order(c.Pages))
		}
	}
}
