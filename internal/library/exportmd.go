package library

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// The library as Markdown: a folder for each collection, a .md file for each page, its front matter (title,
// when it was made, the values of its properties) over its text; the sub-pages of a page in a folder of its
// name beside it, and the pictures of a page beside it. What "Markdown klasörü içe aktar" reads, and what
// Obsidian or any editor opens. (The library's own folder form, page.json, is what backups keep.)

// ExportMarkdown writes the library's collections under dir, which is made.
func (l *Library) ExportMarkdown(dir string) error { return l.PlanExport().Write(dir) }

// ExportPlan is the library as ExportMarkdown writes it, taken at once: its collections and pages, each with its
// front matter and where its file is. A plan is written away from the window (Write): what the window does to the
// pages meanwhile is not read half way, as it would be by a walk of the pages themselves (#201).
type ExportPlan struct {
	colls []exportColl
}

type exportColl struct {
	name  string
	pages []exportPage
}

type exportPage struct {
	title, front string
	fs           FS
	dir, file    string
	kids         []exportPage
}

// PlanExport takes the plan of the library's export, under the window's lock: the page tree and the front matters
// only, no file read.
func (l *Library) PlanExport() ExportPlan {
	var plan ExportPlan
	var pages func(ps []*Page) []exportPage
	pages = func(ps []*Page) []exportPage {
		out := make([]exportPage, 0, len(ps))
		for _, p := range ps {
			out = append(out, exportPage{title: p.Title, front: frontMatterOf(p), fs: p.FS(), dir: p.Dir, file: p.File(), kids: pages(p.Children)})
		}
		return out
	}
	for _, c := range l.Collections {
		if c.Dynamic() { // a search: its pages are found, not kept
			continue
		}
		plan.colls = append(plan.colls, exportColl{c.Name, pages(c.Pages)})
	}
	return plan
}

// Write writes the plan into dir: a folder for each collection, a Markdown file for each page with its pictures
// beside it, a page's sub-pages in a folder of its name. It reads the pages' files, not the pages.
func (plan ExportPlan) Write(dir string) error {
	osf := OSFS{}
	if err := osf.MkdirAll(dir); err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, c := range plan.colls {
		folder := filepath.Join(dir, uniqueName(taken, FileSafe(c.name)))
		if err := osf.MkdirAll(folder); err != nil {
			return err
		}
		if err := exportPages(osf, c.pages, folder); err != nil {
			return err
		}
	}
	return nil
}

// WriteZip writes the plan directly into a ZIP stream in memory: no temporary directory needed, so it works in
// browsers as well as on the desktop.
func (plan ExportPlan) WriteZip(w io.Writer) error {
	mem := &exportMemFS{files: map[string][]byte{}}
	taken := map[string]bool{}
	for _, c := range plan.colls {
		folder := uniqueName(taken, FileSafe(c.name))
		if err := exportPages(mem, c.pages, folder); err != nil {
			return err
		}
	}
	zw := zip.NewWriter(w)
	names := make([]string, 0, len(mem.files))
	for name := range mem.files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f, err := zw.Create(name)
		if err != nil {
			zw.Close()
			return err
		}
		if _, err := f.Write(mem.files[name]); err != nil {
			zw.Close()
			return err
		}
	}
	return zw.Close()
}

// exportMemFS is an in-memory FS holding exported files by slash-separated path for WriteZip.
type exportMemFS struct {
	files map[string][]byte
}

func (m *exportMemFS) clean(name string) string {
	return strings.TrimPrefix(path.Clean(filepath.ToSlash(name)), "/")
}
func (m *exportMemFS) ReadFile(name string) ([]byte, error) {
	if b, ok := m.files[m.clean(name)]; ok {
		return b, nil
	}
	return nil, fs.ErrNotExist
}
func (m *exportMemFS) WriteFile(name string, data []byte) error {
	m.files[m.clean(name)] = append([]byte(nil), data...)
	return nil
}
func (m *exportMemFS) ReadDir(string) ([]fs.DirEntry, error) { return nil, nil }
func (m *exportMemFS) Mkdir(string) error                    { return nil }
func (m *exportMemFS) MkdirAll(string) error                 { return nil }
func (m *exportMemFS) Rename(string, string) error           { return errors.New("unsupported") }
func (m *exportMemFS) Remove(string) error                   { return errors.New("unsupported") }
func (m *exportMemFS) RemoveAll(string) error                { return errors.New("unsupported") }
func (m *exportMemFS) Stat(string) (fs.FileInfo, error)      { return nil, fs.ErrNotExist }

// exportPages writes pages into folder, each page's sub-pages in a folder of its name beside it.
func exportPages(dst FS, pages []exportPage, folder string) error {
	taken := map[string]bool{}
	for _, p := range pages {
		name := uniqueName(taken, FileSafe(p.title))
		src, err := p.fs.ReadFile(p.file)
		var body string
		if err == nil {
			_, body, err = SplitPageChecked(src)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p.title, err)
		}
		body = TextOfBody(body)
		// the pictures of the page, beside its file: the text names them by their file name
		ents, _ := p.fs.ReadDir(p.dir)
		for _, e := range ents {
			if e.IsDir() || e.Name() == PageFileName || e.Name() == LegacyPageFile || strings.HasPrefix(e.Name(), "page (") || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			data, err := p.fs.ReadFile(filepath.Join(p.dir, e.Name()))
			if err != nil {
				continue
			}
			to := filepath.Join(folder, e.Name())
			if old, err := dst.ReadFile(to); err == nil && string(old) != string(data) { // another page's file by the same name
				renamed := name + " - " + e.Name()
				body = strings.ReplaceAll(body, "("+e.Name()+")", "("+strings.ReplaceAll(renamed, " ", "%20")+")")
				to = filepath.Join(folder, renamed)
			}
			if err := dst.WriteFile(to, data); err != nil {
				return err
			}
		}
		if err := dst.WriteFile(filepath.Join(folder, name+".md"), []byte(p.front+body)); err != nil {
			return err
		}
		if len(p.kids) > 0 {
			sub := filepath.Join(folder, name)
			if err := dst.MkdirAll(sub); err != nil {
				return err
			}
			if err := exportPages(dst, p.kids, sub); err != nil {
				return err
			}
		}
	}
	return nil
}

// frontMatterOf is page p's front matter, YAML between --- lines and a blank line after: its title, when it
// was made, then its properties' values by their names, in order.
func frontMatterOf(p *Page) string {
	m := &yaml.Node{Kind: yaml.MappingNode}
	add := func(k, v string) {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, &yaml.Node{Kind: yaml.ScalarNode, Value: v, Style: quoteStyle(v)})
	}
	add("title", p.Title)
	if !p.Created.IsZero() {
		add("created", p.Created.Format(time.RFC3339))
	}
	keys := make([]string, 0, len(p.Props))
	for k, v := range p.Props {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if pr := p.Prop(k); pr != nil && IsList(pr.Type) { // tags and aliases as a list, as other tools write them
			seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, tag := range SplitTags(p.Props[k]) {
				seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: tag, Style: quoteStyle(tag)})
			}
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, seq)
			continue
		}
		add(k, p.Props[k])
	}
	out, err := yaml.Marshal(m)
	if err != nil {
		return ""
	}
	return "---\n" + string(out) + "---\n\n"
}

// quoteStyle is the YAML style of a value: double-quoted when a reader might take it for something other than
// the text it is (a number, a date, true, null, a list), else plain.
func quoteStyle(v string) yaml.Style {
	var any interface{}
	if err := yaml.Unmarshal([]byte(v), &any); err != nil {
		return yaml.DoubleQuotedStyle
	}
	if _, ok := any.(string); !ok || strings.ContainsAny(v, ":#\n\"'") || strings.TrimSpace(v) != v {
		return yaml.DoubleQuotedStyle
	}
	return 0
}

// FileSafe is a title as a file or folder name: what a file system or a link refuses is a dash, and it is not
// empty, nor made of dots, nor long.
func FileSafe(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
	s = strings.Trim(s, ". ")
	if r := []rune(s); len(r) > 100 {
		s = strings.TrimSpace(string(r[:100]))
	}
	if s == "" {
		s = "Adsız"
	}
	return s
}

// uniqueName is name, or name 2, 3… when it was taken (by case too: a disk may not tell them apart).
func uniqueName(taken map[string]bool, name string) string {
	n := name
	for i := 2; taken[strings.ToLower(n)]; i++ {
		n = fmt.Sprintf("%s %d", name, i)
	}
	taken[strings.ToLower(n)] = true
	return n
}
