package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/richtext"
)

// newerBody is a page written by a newer version: an object of a kind this one does not know, with fields it does
// not know either.
const newerBody = `[{"r":[{"t":"before "},{"t":"` + string(richtext.ObjectReplacement) + `","o":{"k":"ai-answer","model":"x-1","answer":"hello","at":[1,2]}},{"t":" after"}]}]`

const newerObj = `{"k":"ai-answer","model":"x-1","answer":"hello","at":[1,2]}`

// An object of a kind this version does not know is read as a placeholder and written back as it came.
func TestBodyKeepsUnknownObjects(t *testing.T) {
	text := decodeBody(newerBody)
	if !strings.Contains(text.String(), "before") || !strings.Contains(text.String(), "after") {
		t.Fatalf("read: %q", text.String())
	}
	out := encodeBody(text)
	if !strings.Contains(out, newerObj) {
		t.Fatalf("written back:\n%s\nwant the object\n%s", out, newerObj)
	}
	if md := bodyMarkdown(text); strings.Contains(md, "ai-answer") || !strings.Contains(md, "before") {
		t.Fatalf("Markdown: %q", md)
	}
}

// A page with a block of a newer version, opened and edited elsewhere and saved, still has the block.
func TestEditingKeepsUnknownObjects(t *testing.T) {
	a, tt := newTestApp(t, "")
	tt.Advance(50 * time.Millisecond)
	p := a.pane().page
	if err := p.Save(newerBody); err != nil {
		t.Fatal(err)
	}
	a.takeOutside(p)
	tt.Frame()
	n := a.pane().doc.Text().Len()
	a.pane().doc.SetSelection(n, n)
	a.pane().doc.InsertText(" more")
	tt.Frame()
	a.save()
	body, err := p.Body()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, newerObj) || !strings.Contains(body, "more") {
		t.Fatalf("saved: %s", body)
	}
}

func TestDecodeBodyKeepsUnsafeFileTargetButOpenRefuses(t *testing.T) {
	a, tt := newTestApp(t, "")
	tt.Advance(100 * time.Millisecond)
	var opened []string
	a.shellOpen = func(path string, reveal bool) {
		opened = append(opened, path)
	}
	body := `[{"r":[{"t":"￼","o":{"k":"file","target":"../../Applications/X.app","alias":"Invoice.pdf"}},{"t":"￼","o":{"k":"file","target":"/etc/passwd"}},{"t":"￼","o":{"k":"file","target":"."}},{"t":"￼","o":{"k":"file","target":"con.pdf"}},{"t":"￼","o":{"k":"file","target":"safe.pdf"}}]}]`
	txt := decodeBody(body)
	var files []string
	for _, r := range txt.Runs(0, txt.Len()) {
		if att := r.Attributes.Attachment; att != nil {
			if ch, ok := att.Data.(*chip); ok && ch.kind == "file" {
				files = append(files, ch.target)
			}
		}
	}
	want := []string{"../../Applications/X.app", "/etc/passwd", ".", "con.pdf", "safe.pdf"}
	if len(files) != len(want) {
		t.Fatalf("decoded file chips = %v, want %v", files, want)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Fatalf("decoded file chips = %v, want %v", files, want)
		}
	}
	reencoded := encodeBody(txt)
	for _, target := range want {
		if !strings.Contains(reencoded, target) {
			t.Fatalf("reencoded body dropped %q: %s", target, reencoded)
		}
	}
	for _, bad := range []string{"../../Applications/X.app", "/etc/passwd", "."} {
		a.openAttachedFile(a.pane().page, bad, false)
	}
	a.openAttachedFile(a.pane().page, "safe.pdf", false) // the one that may be opened: the hook sees it at once
	if len(opened) != 1 || filepath.Base(opened[0]) != "safe.pdf" {
		t.Fatalf("opened %v, only safe.pdf may be", opened)
	}
}
