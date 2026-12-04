package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pageOf is a page file of the blocks, each a paragraph of its text.
func pageOf(title string, texts ...string) string {
	var blocks []string
	for _, t := range texts {
		blocks = append(blocks, `{"r":[{"t":"`+t+`"}]}`)
	}
	return string(JoinPage(map[string]string{"title": title}, "["+strings.Join(blocks, ",")+"]"))
}

// mergeDevice is a device that keeps the bases of its pages, as the app's do.
func mergeDevice(t *testing.T) *device {
	d := newDevice(t)
	d.st.Bases = DirBases{Root: t.TempDir()}
	return d
}

func conflictCopies(t *testing.T, d *device) []string {
	var out []string
	filepath.WalkDir(d.root, func(p string, e os.DirEntry, err error) error {
		if err == nil && strings.Contains(p, "(çakışma ") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// Two devices change different blocks of a page between syncs: the page is merged, with no conflict copy.
func TestSyncMergesDifferentBlocks(t *testing.T) {
	inner := DirRemote{Root: t.TempDir()}
	remote, err := NewEncRemote(inner, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	a, b := mergeDevice(t), mergeDevice(t)
	const page = "Not/Bir/page.json"
	a.write(page, pageOf("Bir", "one", "two", "three"))
	a.sync(remote)
	b.sync(remote)
	a.write(page, pageOf("Bir", "ONE", "two", "three"))
	b.write(page, pageOf("Bir", "one", "two", "THREE", "four"))
	a.sync(remote)
	r := b.sync(remote)
	if r.Merged != 1 || len(r.Conflicts) != 0 {
		t.Fatalf("not merged: %+v", r)
	}
	want := pageOf("Bir", "ONE", "two", "THREE", "four")
	if got := b.read(page); got != want {
		t.Fatalf("merged:\n%s\nwant\n%s", got, want)
	}
	if r := a.sync(remote); r.Pulled != 1 || a.read(page) != want {
		t.Fatalf("the merge did not come to A: %+v %s", r, a.read(page))
	}
	if r := b.sync(remote); r.Pushed+r.Pulled+r.Merged != 0 {
		t.Fatalf("a pass after the merge did something: %+v", r)
	}
	if c := append(conflictCopies(t, a), conflictCopies(t, b)...); len(c) > 0 {
		t.Fatalf("conflict copies: %v", c)
	}
	// and again from the merged base: both change other blocks once more
	a.write(page, pageOf("Bir", "ONE", "two!", "THREE", "four"))
	b.write(page, pageOf("Bir", "ONE", "two", "THREE", "four!"))
	a.sync(remote)
	if r := b.sync(remote); r.Merged != 1 {
		t.Fatalf("the second merge: %+v", r)
	}
	if got, want := b.read(page), pageOf("Bir", "ONE", "two!", "THREE", "four!"); got != want {
		t.Fatalf("merged again:\n%s\nwant\n%s", got, want)
	}
}

// The same block changed on both devices is a conflict: theirs stays, ours is kept beside, as before.
func TestSyncSameBlockConflicts(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := mergeDevice(t), mergeDevice(t)
	const page = "Not/Bir/page.json"
	a.write(page, pageOf("Bir", "one", "two"))
	a.sync(remote)
	b.sync(remote)
	a.write(page, pageOf("Bir", "one", "two by A"))
	b.write(page, pageOf("Bir", "one", "two by B"))
	a.sync(remote)
	r := b.sync(remote)
	if r.Merged != 0 || len(r.Conflicts) != 1 {
		t.Fatalf("not a conflict: %+v", r)
	}
	if b.read(page) != pageOf("Bir", "one", "two by A") {
		t.Fatalf("theirs did not stay: %s", b.read(page))
	}
	if c := conflictCopies(t, b); len(c) != 1 {
		t.Fatalf("conflict copies: %v", c)
	}
}

// An arbitrary file that is neither a page nor collection.json is not merged.
func TestSyncMergesOnlyPages(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := mergeDevice(t), mergeDevice(t)
	a.write("Not/Bir/note.txt", pageOf("x", "one", "two"))
	a.sync(remote)
	b.sync(remote)
	a.write("Not/Bir/note.txt", pageOf("x", "ONE", "two"))
	b.write("Not/Bir/note.txt", pageOf("x", "one", "TWO"))
	a.sync(remote)
	if r := b.sync(remote); r.Merged != 0 || len(r.Conflicts) != 1 {
		t.Fatalf("%+v", r)
	}
}

// Collection metadata merges cleanly both with a common base (combining independent field/property changes)
// and without a base (first sync / reconnected device), without creating collection conflict copies.
func TestSyncMergesCollectionJSON(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := mergeDevice(t), mergeDevice(t)
	a.write("notes/collection.json", `{"name":"Notes","color":"c6","subPages":true,"order":5,"properties":[{"id":"p1","name":"Status","type":"choice","options":["Todo","Done"]}]}`)
	a.sync(remote)

	// Device B starts with its own default notes/collection.json and no prior sync base.
	b.write("notes/collection.json", `{"name":"Notes","subPages":true,"properties":[{"id":"p2","name":"Tag","type":"tags"}]}`)
	r := b.sync(remote)
	if len(r.Conflicts) != 0 {
		t.Fatalf("no-base collection sync produced conflicts: %+v", r)
	}
	got := b.read("notes/collection.json")
	if !strings.Contains(got, `"color": "c6"`) || !strings.Contains(got, `"p1"`) || !strings.Contains(got, `"p2"`) {
		t.Fatalf("no-base collection merge lost data:\n%s", got)
	}
	a.sync(remote)

	// Now both share a base: A changes color, B changes order -> both kept cleanly!
	a.write("notes/collection.json", `{"name":"Notes","color":"c2","subPages":true,"order":5,"properties":[{"id":"p1","name":"Status","type":"choice","options":["Todo","Done"]},{"id":"p2","name":"Tag","type":"tags"}]}`)
	b.write("notes/collection.json", `{"name":"Notes","color":"c6","subPages":true,"order":1,"properties":[{"id":"p1","name":"Status","type":"choice","options":["Todo","Done"]},{"id":"p2","name":"Tag","type":"tags"}]}`)
	a.sync(remote)
	r = b.sync(remote)
	if len(r.Conflicts) != 0 || r.Merged != 1 {
		t.Fatalf("3-way collection merge failed: %+v", r)
	}
	got = b.read("notes/collection.json")
	if !strings.Contains(got, `"color": "c2"`) || !strings.Contains(got, `"order": 1`) {
		t.Fatalf("3-way collection merge did not combine both fields:\n%s", got)
	}
}

// Auto-managed page metadata (id, created, updated, order) does not cause whole-page conflicts when the body merges cleanly.
func TestMergePageAutoMeta(t *testing.T) {
	base := JoinPage(map[string]string{"title": "Note", "created": "2026-11-01T10:00:00Z", "updated": "2026-11-01T10:00:00Z", "order": "1"}, `[{"r":[{"t":"a"}]},{"r":[{"t":"mid"}]},{"r":[{"t":"b"}]}]`)
	mine := JoinPage(map[string]string{"title": "Note", "id": "uuid-mine", "created": "2026-11-01T10:00:00Z", "updated": "2026-11-05T12:00:00Z", "order": "2"}, `[{"r":[{"t":"A"}]},{"r":[{"t":"mid"}]},{"r":[{"t":"b"}]}]`)
	theirs := JoinPage(map[string]string{"title": "Note", "id": "uuid-theirs", "created": "2026-11-01T10:00:00Z", "updated": "2026-11-03T12:00:00Z", "order": "3"}, `[{"r":[{"t":"a"}]},{"r":[{"t":"mid"}]},{"r":[{"t":"B"}]}]`)
	got, ok := MergePage(base, mine, theirs)
	if !ok {
		t.Fatal("MergePage conflicted on auto-managed metadata")
	}
	meta, body, err := SplitPageChecked(got)
	if err != nil {
		t.Fatal(err)
	}
	if meta["id"] != "uuid-theirs" || meta["updated"] != "2026-11-05T12:00:00Z" || meta["order"] != "3" {
		t.Fatalf("merged meta = %v", meta)
	}
	if !strings.Contains(body, `"A"`) || !strings.Contains(body, `"B"`) {
		t.Fatalf("merged body = %s", body)
	}
}

// Untouched stock Welcome pages and identical-body pages with different timestamps/IDs resolve without conflict even with no sync base.
func TestSyncWelcomeAndIdenticalPagesNoConflict(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := mergeDevice(t), mergeDevice(t)
	a.write("notes/welcome/page.json", string(JoinPage(
		map[string]string{"title": "Welcome", "id": "id-a", "created": "2026-11-26T23:17:40+03:00"},
		`[{"r":[{"t":"Here you "},{"t":"don't see Markdown's marks","w":700},{"t":": new copy"}]}]`,
	)))
	a.write("notes/same/page.json", string(JoinPage(
		map[string]string{"title": "Same", "id": "id-a", "created": "2026-11-20T10:00:00Z"},
		`[{"r":[{"t":"hello world"}]}]`,
	)))
	a.sync(remote)

	b.write("notes/welcome/page.json", string(JoinPage(
		map[string]string{"title": "Welcome", "created": "2026-11-09T04:49:31+03:00"},
		`[{"r":[{"t":"Here you "},{"t":"don't see Markdown's marks","w":700},{"t":": old copy"}]}]`,
	)))
	b.write("notes/same/page.json", string(JoinPage(
		map[string]string{"title": "Same", "created": "2026-11-09T04:49:31+03:00"},
		`[{"r":[{"t":"hello world"}]}]`,
	)))
	r := b.sync(remote)
	if len(r.Conflicts) != 0 || len(conflictCopies(t, b)) != 0 {
		t.Fatalf("unexpected conflicts on stock welcome / identical page: %+v %v", r, conflictCopies(t, b))
	}
	if !strings.Contains(b.read("notes/welcome/page.json"), "new copy") {
		t.Fatalf("welcome did not take account's copy: %s", b.read("notes/welcome/page.json"))
	}
}

func TestMergePage(t *testing.T) {
	base := pageOf("T", "a", "b", "c")
	for _, c := range []struct {
		name, mine, theirs, want string
	}{
		{"one side", pageOf("T", "a", "B", "c"), base, pageOf("T", "a", "B", "c")},
		{"both added at the end", pageOf("T", "a", "b", "c", "mine"), pageOf("T", "a", "b", "c", "theirs"), pageOf("T", "a", "b", "c", "mine", "theirs")},
		{"deleted and changed elsewhere", pageOf("T", "b", "c"), pageOf("T", "a", "b", "C"), pageOf("T", "b", "C")},
		{"changed next to each other", pageOf("T", "a", "c"), pageOf("T", "a", "b", "C"), ""}, // diff3's: neighbours clash
		{"the same change", pageOf("T", "a", "X", "c"), pageOf("T", "a", "X", "c"), pageOf("T", "a", "X", "c")},
		{"title and body", pageOf("U", "a", "b", "c"), pageOf("T", "a", "b", "c", "d"), pageOf("U", "a", "b", "c", "d")},
		{"deleted and changed", pageOf("T", "a", "c"), pageOf("T", "a", "B", "c"), ""},
		{"titles", pageOf("U", "a", "b", "c"), pageOf("V", "a", "b", "c"), ""},
	} {
		got, ok := MergePage([]byte(base), []byte(c.mine), []byte(c.theirs))
		if c.want == "" {
			if ok {
				t.Errorf("%s: merged, should conflict: %s", c.name, got)
			}
			continue
		}
		if !ok || string(got) != c.want {
			t.Errorf("%s: %v %s\nwant %s", c.name, ok, got, c.want)
		}
	}
}
