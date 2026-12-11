package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/richtext"
)

// TestListSpecs: a bulleted list's emoji mark holds for all items in that list,
// while nested lists and separate lists stay independent.
func TestListSpecs(t *testing.T) {
	s := listSpec{mark: "⭐"}
	if got, ok := parseListSpec(s.id()); !ok || got != s {
		t.Fatalf("spec back: %+v %v from %q", got, ok, s.id())
	}
	if (listSpec{}).id() != "" {
		t.Fatal("the usual look has an ID")
	}
	if _, ok := parseListSpec("celestine:task:urgent"); ok {
		t.Fatal("a task's kind read as a list's look")
	}
	bullets := richtext.ParagraphStyle{List: richtext.Bullets}
	star := bullets
	star.ID = listSpec{mark: "⭐"}.id()
	deeper := richtext.ParagraphStyle{List: richtext.Numbers, Indent: 1}
	txt := richtext.TextOf(
		richtext.Paragraph{Style: bullets, Runs: []richtext.Run{{Text: "bir"}}},
		richtext.Paragraph{Style: star, Runs: []richtext.Run{{Text: "iki"}}}, // its look holds for the whole list
		richtext.Paragraph{Style: deeper, Runs: []richtext.Run{{Text: "a"}}},
		richtext.Paragraph{Style: bullets, Runs: []richtext.Run{{Text: "üç"}}},
		richtext.Paragraph{Runs: []richtext.Run{{Text: "ara"}}},
		richtext.Paragraph{Style: bullets, Runs: []richtext.Run{{Text: "başka"}}},
	)
	lm := listsOf(txt)
	for _, p := range []int{0, 1, 3} {
		if it := lm.items[p]; it == nil || it.spec.mark != "⭐" {
			t.Fatalf("item %d has not its list's look: %+v", p, it)
		}
	}
	if lm.items[2] != nil || lm.items[5] != nil {
		t.Fatal("a look outside its list")
	}
}

// TestListEmojiMark: a bulleted list takes an emoji mark, applies it to all items in the list
// (including newly inserted items), and persists it in the page body.
func TestListEmojiMark(t *testing.T) {
	a, tt := newTestApp(t, "- bir\n- iki\n\n1. elma\n2. armut\n")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	a.setListSpec(0, listSpec{mark: "🔥"})
	if it := a.listItemAt(a.pane(), 1); it == nil || it.spec.mark != "🔥" {
		t.Fatalf("the second item has not the emoji mark: %+v", it)
	}
	// Numbered lists have no custom marker menu (emoji markers are for bullet lists only).
	t2 := a.pane().doc.Text()
	at := len([]rune(t2.String()[:strings.Index(t2.String(), "elma")]))
	if items := a.listItems(at); len(items) != 0 {
		t.Fatalf("numbered list should have no custom marker items, got %v", items)
	}
	body := encodeBody(a.pane().doc.Text())
	lm := listsOf(decodeBody(body))
	if it := lm.items[0]; it == nil || it.spec.mark != "🔥" {
		t.Fatalf("the page did not keep the emoji mark: %s", body)
	}
}

// The paint makes no map of the lists' items for a text none of whose lists has a look: typing in a long list
// rebuilt them at each key (#543). A list with a look still has its marks.
func TestListLooksOnlyWhenThere(t *testing.T) {
	var b strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&b, "- item %d\n", i)
	}
	a, tt := newTestApp(t, b.String())
	tt.Frame()
	a.pane().doc.SetSelection(3, 3)
	tt.Type("x")
	tt.Frame()
	if a.listMarks != nil {
		t.Fatal("the lists' items were made for a text with no look")
	}
	if a.looks == nil || len(a.looks.items) != 0 {
		t.Fatalf("looks: %+v", a.looks)
	}
	a.setListSpec(0, listSpec{mark: "★"})
	tt.Frame()
	if it := a.listItemAt(a.pane(), 0); it == nil || it.spec.mark != "★" {
		t.Fatalf("a list with a look has no mark: %+v", it)
	}
}

// The settings' definitions are made once, not at each call (#543).
func TestSettingDefsOnce(t *testing.T) {
	if a, b := settingDefs(), settingDefs(); len(a) == 0 || &a[0] != &b[0] {
		t.Fatal("made again")
	}
}

// TestOwnMarker: the editor paints no marker the app draws itself, the box of every task and the mark of a list with
// a look of its own, and paints the others; the app covered the editor's before, a dark square on the glass (#664).
func TestOwnMarker(t *testing.T) {
	a, tt := newTestApp(t, "- bir\n- iki\n\n1. elma\n2. armut\n\n- [ ] görev\n")
	tt.Frame()
	pn := a.pane()
	own := func(word string) bool {
		t.Helper()
		i := 0
		for _, para := range pn.doc.Text().Paragraphs() {
			var line strings.Builder
			for _, r := range para.Runs {
				line.WriteString(r.Text)
			}
			if line.String() == word {
				return a.ownMarker(pn, i, para.Style)
			}
			i++
		}
		t.Fatalf("no paragraph %q", word)
		return false
	}
	if !own("görev") {
		t.Fatal("the editor paints a task's box under the app's")
	}
	if own("bir") || own("elma") {
		t.Fatal("the editor paints no marker of a list without a look of its own")
	}
	a.setListSpec(0, listSpec{mark: "★"})
	tt.Frame()
	if !own("bir") || !own("iki") {
		t.Fatal("the editor paints the bullets of a list the app marks with a star")
	}
	if own("elma") {
		t.Fatal("the editor paints no number of a list without a look of its own")
	}
}
