package library

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportPlanWriteZip(t *testing.T) {
	dir := t.TempDir()
	lib, err := OpenLibraryIn(OSFS{}, dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := lib.NewCollection("Notes")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.NewPage(nil, "Hello")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SaveText("World ![pic](pic.png)\n"); err != nil {
		t.Fatal(err)
	}
	if err := p.FS().WriteFile(filepath.Join(p.Dir, "pic.png"), []byte("PNGDATA")); err != nil {
		t.Fatal(err)
	}
	sub, err := c.NewPage(p, "Child")
	if err != nil {
		t.Fatal(err)
	}
	if err := sub.SaveText("Nested text\n"); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := lib.PlanExport().WriteZip(&buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(b)
	}
	if !strings.Contains(got["Notes/Hello.md"], "title: Hello") || !strings.Contains(got["Notes/Hello.md"], "World") {
		t.Fatalf("Notes/Hello.md = %q", got["Notes/Hello.md"])
	}
	if got["Notes/pic.png"] != "PNGDATA" {
		t.Fatalf("Notes/pic.png = %q", got["Notes/pic.png"])
	}
	if !strings.Contains(got["Notes/Hello/Child.md"], "Nested text") {
		t.Fatalf("Notes/Hello/Child.md = %q", got["Notes/Hello/Child.md"])
	}
}
