package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// storeAt opens a temporary Store with a controllable clock.
func storeAt(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	st, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	st.Now = func() time.Time { return now }
	return st, &now
}

// spansOfPara splits paragraph p of the active document into plain spans with objects isolated.
func spansOfPara(a *app, p int) []ui.Span {
	pn := a.pane()
	t := pn.doc.Text()
	pt := a.paraTableOf(pn, t)
	from, to := pt.start[p], t.Len()
	if p+1 < len(pt.start) {
		to = pt.start[p+1] - 1
	}
	var out []ui.Span
	var run strings.Builder
	for _, r := range []rune(t.Slice(from, to).String()) {
		if r == richtext.ObjectReplacement {
			if run.Len() > 0 {
				out = append(out, ui.Span{Text: run.String()})
				run.Reset()
			}
			out = append(out, ui.Span{Text: string(r), ObjectWidth: 16})
			continue
		}
		run.WriteRune(r)
	}
	if run.Len() > 0 {
		out = append(out, ui.Span{Text: run.String()})
	}
	return out
}

// runCommand runs a palette command by title in tests.
func (a *app) runCommand(title string) bool {
	if it := a.commandByTitle(title); it != nil && it.run != nil {
		it.run()
		return true
	}
	return false
}
