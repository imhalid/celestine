package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var archTableTokenRe = regexp.MustCompile("`([^`]+)`")

// repoRoot is the repository's root, seen from the app's folder, where its tests run.
const repoRoot = ".."

// TestArchitectureLayoutComplete verifies that every non-test Go file and top-level
// resource directory is explicitly listed in the ## Layout table of docs/architecture.md.
func TestArchitectureLayoutComplete(t *testing.T) {
	docBytes, err := os.ReadFile(filepath.Join(repoRoot, "docs", "architecture.md"))
	if err != nil {
		t.Fatalf("read docs/architecture.md: %v", err)
	}
	doc := string(docBytes)

	inLayout := false
	listed := map[string]bool{}
	for _, line := range strings.Split(doc, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## ") {
			if inLayout {
				break
			}
			inLayout = trim == "## Layout"
			continue
		}
		if !inLayout || !strings.HasPrefix(trim, "|") {
			continue
		}
		cells := strings.Split(trim, "|")
		if len(cells) < 3 {
			continue
		}
		for _, m := range archTableTokenRe.FindAllStringSubmatch(cells[1], -1) {
			listed[strings.TrimSpace(m[1])] = true
		}
	}

	for _, dir := range []string{"app/", "assets/", "internal/library/", "locales/", "web/", "mobile/", "cloudflare/", "scripts/"} {
		if !listed[dir] {
			t.Errorf("directory %q missing from docs/architecture.md Layout table", dir)
		}
	}

	skipDirs := map[string]bool{
		".git":       true,
		"prototypes": true,
		"cloudflare": true,
		"web":        true,
		"mobile":     true, // documented as mobile/: an app of its own
		"locales":    true, // documented as locales/
		"scripts":    true, // documented as scripts/
	}

	var missing []string
	err = filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || (path != repoRoot && strings.HasPrefix(d.Name(), ".")) { // .git, .claude (worktrees of other sessions) are not the app
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if listed[rel] {
			return nil
		}
		missing = append(missing, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	if len(missing) > 0 {
		t.Errorf("non-test .go files missing from docs/architecture.md Layout table:\n  %s", strings.Join(missing, "\n  "))
	}
}

// TestLibraryImportsNoUI: the library and the table package depend on nothing of MyGo's but its Markdown parser,
// which imports nothing of MyGo's own, and on no catalog of words (CLAUDE.md, #595).
func TestLibraryImportsNoUI(t *testing.T) {
	for _, pkg := range []string{"github.com/imhalid/celestine/internal/library"} {
		out, err := exec.Command("go", "list", "-deps", pkg).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, dep := range strings.Fields(string(out)) {
			if strings.HasPrefix(dep, "github.com/egoist/mygo") && dep != "github.com/egoist/mygo/ui/markdown/parser" ||
				dep == "github.com/imhalid/celestine/locales" {
				t.Errorf("%s depends on %s", pkg, dep)
			}
		}
	}
}
