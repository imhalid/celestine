package library

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestLegacyKeysKept: a collection.json with the named templates and the saved search of an earlier version, and a
// page file with its place on a board, are read as any other: the collection takes pages, and what nothing reads
// any more is written back as it was, for a version that still reads it (#697).
func TestLegacyKeysKept(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := lib.NewCollection("Ideas")
	p, _ := c.NewPage(nil, "Dune")
	old := `{"name":"Ideas","subPages":true,"template":"# {{title}}",` +
		`"templates":[{"name":"Meeting","body":"## Notes"}],"query":"#idea"}`
	if err := c.FS.WriteFile(filepath.Join(c.Dir, CollectionFile), []byte(old)); err != nil {
		t.Fatal(err)
	}
	writeMeta(t, p, map[string]string{"title": "Dune", "created": "2026-11-01T10:00:00Z", "rank": "3"})

	again, err := OpenLibrary(lib.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Damaged) != 0 || len(again.Collections) != 1 {
		t.Fatalf("not read: %d collections, damaged %v", len(again.Collections), again.Damaged)
	}
	ideas := again.Collections[0]
	dune := ideas.Pages[0]
	if dune.oldRank != "3" || dune.Props["rank"] != "" || ideas.Template != "# {{title}}" {
		t.Fatalf("rank %q, props %v, template %q", dune.oldRank, dune.Props, ideas.Template)
	}
	// a saved search was a collection without pages of its own; now it is one as any other
	if _, err := ideas.NewPage(nil, "Arrakis"); err != nil {
		t.Fatalf("a page not added to a collection that was a search: %v", err)
	}

	// written again, with a change of its own
	ideas.Description = "what may come"
	if err := ideas.Save(); err != nil {
		t.Fatal(err)
	}
	if err := dune.SetTitle("Dune Messiah"); err != nil {
		t.Fatal(err)
	}
	data, err := ideas.FS.ReadFile(filepath.Join(ideas.Dir, CollectionFile))
	if err != nil {
		t.Fatal(err)
	}
	var kept struct {
		Description string            `json:"description"`
		Query       string            `json:"query"`
		Templates   []json.RawMessage `json:"templates"`
	}
	if err := json.Unmarshal(data, &kept); err != nil || kept.Query != "#idea" || len(kept.Templates) != 1 || kept.Description != "what may come" {
		t.Fatalf("collection.json written again: %v\n%s", err, data)
	}
	src, err := dune.FS().ReadFile(dune.File())
	if err != nil {
		t.Fatal(err)
	}
	if meta, _ := SplitPage(src); meta["rank"] != "3" || meta["title"] != "Dune Messiah" {
		t.Fatalf("page file written again: %v", meta)
	}
}
