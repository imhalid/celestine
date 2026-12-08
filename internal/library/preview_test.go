package library

import "testing"

// Preview is the start of a page's text, paragraph by paragraph, with their styles and its objects' words, and it
// follows the page as it changes (#718).
func TestPreview(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := lib.NewCollection("Notes")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.NewPage(nil, "Trip")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SaveText("# Plan\n\nGo to the  sea with [[Ayla]].\n\n- [ ] tickets\n- [x] bags\n\n> slowly\n"); err != nil {
		t.Fatal(err)
	}
	got := p.Preview(10)
	want := []PreviewLine{
		{Text: "Plan", Heading: 1},
		{Text: "Go to the sea with Ayla."},
		{Text: "tickets", List: ListTasks},
		{Text: "bags", List: ListTasks, Checked: true},
		{Text: "slowly", Quote: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if two := p.Preview(2); len(two) != 2 || two[1].Text != "Go to the sea with Ayla." {
		t.Errorf("the first two: %+v", two)
	}
	if err := p.SaveText("Only this.\n"); err != nil {
		t.Fatal(err)
	}
	if got := p.Preview(10); len(got) != 1 || got[0].Text != "Only this." {
		t.Errorf("after a change: %+v", got)
	}
}
