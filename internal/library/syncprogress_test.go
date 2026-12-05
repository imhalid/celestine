package library

import (
	"fmt"
	"testing"
)

// TestSyncProgress: a pass tells how far it is through the files it has work on, from none to all of them, never
// going back; a pass with nothing to do counts none, and the files it need not touch are not counted.
func TestSyncProgress(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a := newDevice(t)
	for i := range 5 {
		a.write(fmt.Sprintf("notes/p%d.md", i), "page")
	}
	var seen [][2]int
	a.st.Progress = func(done, total int) { seen = append(seen, [2]int{done, total}) }
	res := a.sync(remote)
	if res.Pushed != 5 {
		t.Fatalf("pushed %d, want 5", res.Pushed)
	}
	if len(seen) < 2 || seen[0] != [2]int{0, 5} || seen[len(seen)-1] != [2]int{5, 5} {
		t.Fatalf("the first pass told %v, want from 0 of 5 to 5 of 5", seen)
	}
	for i := 1; i < len(seen); i++ {
		if seen[i][0] < seen[i-1][0] || seen[i][1] != 5 {
			t.Fatalf("the count went back or changed its total: %v", seen)
		}
	}
	// one page changed of five: one to do
	a.write("notes/p2.md", "page, changed")
	seen = nil
	a.sync(remote)
	if seen[0] != [2]int{0, 1} || seen[len(seen)-1] != [2]int{1, 1} {
		t.Fatalf("a pass with one change told %v", seen)
	}
	// nothing to do
	seen = nil
	a.sync(remote)
	if seen[0] != [2]int{0, 0} || seen[len(seen)-1] != [2]int{0, 0} {
		t.Fatalf("a pass with nothing to do told %v", seen)
	}
}
