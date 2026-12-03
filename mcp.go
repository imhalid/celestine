package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The MCP server: turned on in the settings, the app serves its library to
// agents (Claude Code, or any MCP client) at http://127.0.0.1:<port>/mcp,
// with a token they send as "Authorization: Bearer <token>" (the bridge of
// `celestine mcp` proves it holds it instead, mcp_auth.go). An agent
// lists, reads, searches, makes, edits, moves and throws away collections
// and pages; what it does shows in the window at once, as if typed there.
//
// The library is the window's: a tool runs holding the app's lock, which a
// frame holds too, and asks for a frame after it.

// mcpURL is where agents reach the server.
func (a *app) mcpURL() string { return fmt.Sprintf("http://127.0.0.1:%d/mcp", a.settings.Port) }

// mcpStdioCommand is the line that adds the server to an agent that starts its servers itself and speaks over
// stdio: this program with `mcp`, which reaches the app (and starts it, or its server, when they are not running).
func (a *app) mcpStdioCommand() string {
	exe, err := os.Executable()
	if err != nil {
		exe = "celestine"
	}
	if strings.ContainsAny(exe, " \t") {
		exe = strconv.Quote(exe)
	}
	return "claude mcp add celestine -- " + exe + " mcp"
}

// mcpCommand is the line that adds the server to Claude Code.
func (a *app) mcpCommand() string {
	return fmt.Sprintf("claude mcp add --transport http celestine %s --header \"Authorization: Bearer %s\"", a.mcpURL(), a.settings.Token)
}

// ---- what an agent sees ----

// A page or collection is named by its folder, from the library's root, as
// "kitaplar/dune/notlar".

type pageInfo struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Properties map[string]string `json:"properties,omitempty"` // by property name
	Children   []pageInfo        `json:"children,omitempty"`
}

type collInfo struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Pages      int        `json:"pages"`
	Properties []Property `json:"properties"`
	SubPages   bool       `json:"subPages"`
}

func (a *app) idOf(dir string) string {
	rel, _ := filepath.Rel(a.lib.Root, dir)
	return filepath.ToSlash(rel)
}

// findColl is the collection id names, for an agent that needs to read it or to write it (need): one the agent may
// not see is not found, one it may only read refuses to be written.
func (a *app) findColl(id string, need string) (*Collection, error) {
	id = strings.Trim(id, "/")
	for _, c := range a.lib.Collections {
		if a.idOf(c.Dir) == id || strings.EqualFold(c.Name, id) {
			if err := a.mcpMay(c, need); err != nil {
				return nil, err
			}
			return c, nil
		}
	}
	return nil, fmt.Errorf("no collection %q: list_collections names them", id)
}

// findPage is the page id names, as findColl its collection.
func (a *app) findPage(id string, need string) (*Page, error) {
	id = strings.Trim(id, "/")
	for _, c := range a.lib.Collections {
		for _, p := range c.All() {
			if a.idOf(p.Dir) == id {
				if err := a.mcpMay(c, need); err != nil {
					return nil, err
				}
				if need == mcpWrite {
					a.agentTouch(p) // what it was is kept, to be put back
				}
				return p, nil
			}
		}
	}
	return nil, fmt.Errorf("no page %q: list_pages names them", id)
}

// What an agent may do with a collection (Settings.MCPAccess): not see it, read it, or read and write it.
const (
	mcpOff   = "off"
	mcpRead  = "read"
	mcpWrite = "write"
)

// mcpAccess is what an agent may do with collection c: its own setting, or the one for the others ("*"), or write.
func (a *app) mcpAccess(c *Collection) string {
	if c != nil {
		if v, ok := a.settings.MCPAccess[filepath.Base(c.Dir)]; ok {
			return v
		}
	}
	if v, ok := a.settings.MCPAccess["*"]; ok {
		return v
	}
	return mcpWrite
}

// mcpSees is whether an agent may see collection c at all.
func (a *app) mcpSees(c *Collection) bool { return a.mcpAccess(c) != mcpOff }

// mcpMay says why an agent may not do need (mcpRead, mcpWrite) with collection c, or nil when it may. A collection it
// may not see is answered as one that is not there.
func (a *app) mcpMay(c *Collection, need string) error {
	switch acc := a.mcpAccess(c); {
	case acc == mcpOff:
		return fmt.Errorf("no such collection or page")
	case need == mcpWrite && acc != mcpWrite:
		return fmt.Errorf("the collection %q is read-only to agents (Settings ▸ MCP)", c.Name)
	}
	return nil
}

func (a *app) tree(ps []*Page) []pageInfo {
	var out []pageInfo
	for _, p := range ps {
		out = append(out, pageInfo{ID: a.idOf(p.Dir), Title: p.Title, Properties: values(p), Children: a.tree(p.Children)})
	}
	return out
}

// values is page p's values, by property name.
func values(p *Page) map[string]string {
	out := map[string]string{}
	for i := range p.Coll.Properties {
		pr := &p.Coll.Properties[i]
		if v := p.Value(pr); v != "" {
			out[pr.Name] = v
		}
	}
	return out
}

// setValues gives page p the values vs, by property name or id.
func (a *app) setValues(p *Page, vs map[string]string) error {
	if p == a.pane().page {
		a.flush()
	}
	for name, v := range vs {
		pr := p.PropNamed(name) // the collection's or the page's own
		if pr == nil {
			var names []string
			for _, x := range p.Properties() {
				names = append(names, x.Name)
			}
			return fmt.Errorf("%s has no property %q (it has: %s; add_property adds one)", p.Coll.Name, name, strings.Join(names, ", "))
		}
		if err := p.SetValue(pr.ID, v); err != nil {
			return err
		}
	}
	return nil
}

// bodyOf is what an agent gives as a page's text: Markdown, without front matter.
func bodyOf(md string) string {
	if _, body := SplitFrontMatter(md); strings.HasPrefix(md, "---\n") {
		md = body
	}
	md = strings.TrimLeft(md, "\n")
	if md != "" && !strings.HasSuffix(md, "\n") {
		md += "\n"
	}
	return md
}

// writeBody gives page p the text body, on disk and in its document if it
// is open: the window shows it at once. What was typed in it is saved first.
func (a *app) writeBody(p *Page, md string) error {
	if p == a.pane().page {
		a.flush()
	}
	body := encodeBody(importMarkdown(md))
	if err := p.Save(body); err != nil {
		return err
	}
	a.linksStale()
	if doc := a.docs[p]; doc != nil {
		doc.SetText(a.parsePage(p, body))
		if p == a.pane().page {
			_, caret := doc.Selection()
			a.pane().version, a.pane().length, a.pane().caretAt = doc.Version(), doc.Text().Len(), caret
			a.pane().lastSave, a.pane().lastWords, a.pane().dirty = encodeBody(doc.Text()), len(strings.Fields(doc.Text().PlainText())), false
		}
	}
	return nil
}

// ---- the tools ----

func indexOf(ps []*Page, p *Page) int {
	for i, q := range ps {
		if q == p {
			return i
		}
	}
	return -1
}

func ptr[T any](v T) *T { return &v }
