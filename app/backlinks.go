package main

import (
	"github.com/imhalid/celestine/internal/library"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Backlinks: under a page, the pages that link to it with [[Its title]].
// The links of every page are read from the files into an index when first
// asked for, and again after an edit (at most every few seconds, and at once
// when a page is opened): a library of a few thousand pages reads in a
// moment, and nothing is kept in the files for it.

type linkIndex struct {
	into       map[string][]*Page  // a title, lower case, to the pages that link to it
	tags       map[string][]*Page  // a tag (tags.go), lower case, to the pages that have it
	tagNames   map[string]string   // and as it was first written
	tasks      []taskItem          // the tasks of every page (tasks.go)
	sorted     []taskItem          // and sorted for their view, until the index is made again
	taskRank   map[*Page]int       // where each page's tasks stood when sorted last: ticking one keeps them there (allTasks)
	pages      map[*Page]*pageIdx  // what was read of each page, kept while its file is as it was
	plain      map[*Page]*plainIdx // the text of a page, plain, for the search (search.go), made when asked for
	built      time.Time
	gen        uint64 // library generation (PagesGen + SavesGen) when the index was last built
	stale      bool
	warm       []*Page // the pages being read the first time, over a few frames (warmLinks), and how far it is
	warmAt     int
	warmHits   int // cached SQLite page_index hits on last prewarm
	warmMisses int // pages parsed during last prewarm
	// toKeep are the pages of a library file read again since the app opened (written, or new): what was read of
	// them goes into the file's page_index as the index is made, so that the next start does not read them (#594)
	toKeep map[*Page]bool
}

// linksStale says the pages changed since the index was made.
func (a *app) linksStale() { a.links.stale, a.px.dirty = true, true }

// libLinkGen is a generation counter for page and collection changes in the library.
func (a *app) libLinkGen() uint64 { return PagesGen.Load() + SavesGen.Load() }

// linksTo are the pages that link to p, the title first.
func (a *app) linksTo(p *Page, now time.Time, force bool) []*Page {
	l := &a.links
	if l.into == nil && !force && (a.prewarming || !a.warmLinks(linksWarmBudget)) { // the first time, the files are read over a few frames
		if a.frame != nil {
			a.frame()
		}
		return nil
	}
	if l.into == nil || (l.stale && (force || now.Sub(l.built) > 4*time.Second)) {
		l.into, l.tags, l.tagNames, l.tasks = map[string][]*Page{}, map[string][]*Page{}, map[string]string{}, nil
		l.stale, l.built, l.gen = false, now, a.libLinkGen()
		l.sorted = nil
		kept := map[*Page]*pageIdx{}
		for _, c := range a.lib.Collections {
			for _, q := range c.All() {
				e := l.pages[q]
				if e == nil || q.Modified.IsZero() || !e.mod.Equal(q.Modified) || e.writes != q.Writes {
					body, err := q.Text()
					if err != nil {
						continue
					}
					e = a.reread(q, body)
				}
				kept[q] = e
				l.tasks = append(l.tasks, e.tasks...)
				for _, name := range e.tags {
					k := tagKey(name)
					if _, ok := l.tagNames[k]; !ok {
						l.tagNames[k] = name
					}
					l.tags[k] = append(l.tags[k], q)
				}
				for _, key := range e.links {
					l.into[key] = append(l.into[key], q)
				}
			}
		}
		l.pages = kept
		for q := range l.plain { // the texts of pages there no more (trashed, or replaced by a reload): let go (#196)
			if _, ok := kept[q]; !ok {
				delete(l.plain, q)
			}
		}
		a.keepPageIndexes(false)
	}
	if p == nil { // only the index was wanted (tags.go)
		return nil
	}
	var out []*Page
	for _, name := range append([]string{p.Title}, p.Aliases()...) { // a link by an alias is one to it (#547)
		for _, q := range l.into[strings.ToLower(strings.TrimSpace(name))] {
			if q != p && !slices.Contains(out, q) {
				out = append(out, q)
			}
		}
	}
	return out
}

// reread reads what the index needs of page q, whose text is body, on the window's side: for a page of a library file,
// its plain text too, both to be kept in the file's page_index (keepPageIndexes).
func (a *app) reread(q *Page, body string) *pageIdx {
	if _, ok := q.FS().(*Store); !ok {
		return readPageIdx(q, body)
	}
	e, plain := readPageIdxPlain(q, body)
	l := &a.links
	if l.plain == nil {
		l.plain = map[*Page]*plainIdx{}
	}
	if l.toKeep == nil {
		l.toKeep = map[*Page]bool{}
	}
	l.plain[q] = &plainIdx{mod: q.Modified, writes: q.Writes, folded: foldText(plain)}
	l.toKeep[q] = true
	return e
}

// keepPageIndexes writes what was read again of the pages of a library file (toKeep) into its page_index, each
// with the time and size its file has: what the next start reads in place of the page, if the file is still so. It
// runs as the index is made again, the writes away from the window, and at the quit, waited for (wait). A page
// written since it was read is left for the next time.
func (a *app) keepPageIndexes(wait bool) {
	l := &a.links
	if len(l.toKeep) == 0 {
		return
	}
	byStore := map[*Store][]library.PageIndex{}
	for q := range l.toKeep {
		st, ok := q.FS().(*Store)
		e, pl := l.pages[q], l.plain[q]
		if !ok || e == nil || pl == nil || q.Modified.IsZero() || !e.mod.Equal(q.Modified) || e.writes != q.Writes ||
			!pl.mod.Equal(q.Modified) || pl.writes != q.Writes {
			if !ok || e == nil {
				delete(l.toKeep, q) // trashed, or no page of a library file
			}
			continue
		}
		delete(l.toKeep, q)
		info, err := st.Stat(q.File())
		if err != nil || !info.ModTime().Equal(q.Modified) {
			continue
		}
		byStore[st] = append(byStore[st], *persistablePageIndex(q.File(), q.Modified.UnixNano(), info.Size(), e, pl.folded))
	}
	if len(byStore) == 0 {
		return
	}
	write := func() {
		for st, entries := range byStore {
			_ = st.WritePageIndexes(entries) // a cache: what is not written is read again at the next start
		}
	}
	if wait {
		write()
		return
	}
	a.pageIndexWrites.Add(1)
	go func() {
		defer a.pageIndexWrites.Done()
		defer a.guard()
		write()
	}()
}

// linksWarmBudget is how long a frame reads the pages' files for the index, the first time.
const linksWarmBudget = 6 * time.Millisecond

// warmLinks reads what the index needs of the pages that are not read yet, for at most budget, and
// reports whether all are read: then the index is made from what was read, at once. A big library
// opens without waiting for every file (a window of ten thousand pages read them all in its first frame).
func (a *app) warmLinks(budget time.Duration) bool {
	l := &a.links
	if l.pages == nil {
		l.pages = map[*Page]*pageIdx{}
	}
	if l.warm == nil { // the pages to go through, taken once: each frame goes on from where the last stopped
		for _, c := range a.lib.Collections {
			l.warm = append(l.warm, c.All()...)
		}
	}
	start := time.Now()
	for ; l.warmAt < len(l.warm); l.warmAt++ {
		q := l.warm[l.warmAt]
		if e := l.pages[q]; e != nil && !q.Modified.IsZero() && e.mod.Equal(q.Modified) && e.writes == q.Writes {
			continue
		}
		if time.Since(start) > budget {
			return false
		}
		if body, err := q.Text(); err == nil {
			l.pages[q] = a.reread(q, body)
		}
	}
	l.warm, l.warmAt = nil, 0
	return true
}

// backlinksView is the section under the text: who links here.
func (a *app) backlinksView(c *ui.Context, pn *paneState, p *Page) {
	links := a.linksTo(p, a.clock(), false)
	box := ui.Column(c.Key("backlinks")).FillWidth().Gap(2).Padding(14, 0, 24, 0)
	if len(links) == 0 {
		pn.linksH = 0
		return
	}
	t := ryugo.From(c)
	cl := t.Colors
	box.Children(func() {
		wave := a.onWave()
		if wave {
			ui.Box(c.Key("bl-line")).FillWidth().Height(1).LinearGradient(lightLine(0.32)).Margin(0, 0, 12, 0)
			ui.Column(c).FillWidth().Gap(5).Padding(0, 6, 6, 6).Children(func() {
				ui.Text(c, locales.PageBacklinkCount(len(links))).FontSize(13).FontWeight(500).TextColor(crossInk.Alpha(0.62))
				ui.Box(c).FillWidth().Height(1).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0.24), At: 0}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
			})
		} else {
			ui.Box(c.Key("bl-line")).FillWidth().Height(1).Background(cl.Hairline).Margin(0, 0, 10, 0)
			ui.Text(c, locales.PageBacklinkCount(len(links))).FontSize(12).FontWeight(650).TextColor(cl.Muted).Padding(0, 6, 4, 6)
		}
		for _, q := range links {
			q := q
			row := ui.Column(c.Key("bl:"+q.Dir)).FillWidth().Padding(6, 8).Gap(2).Radius(rad(8)).
				Focusable().FocusRing(false).Label(locales.CommonLinkLabel(q.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			a.footStop(c, pn, row)
			lit := row.Hovered() || xmbShowsFocus(c, row)
			if wave {
				xmbFocusLit(c, "backlinks", row, lit, rad(8))
			} else if lit {
				row.Background(cl.Fill)
			}
			a.contextOn(row, func() []menuItem { return a.pageMenu(q, false) })
			row.Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconPage).Width(15).Height(15).TextColor(cl.Muted)
					ui.Text(c, q.Title).FontSize(14).TextColor(cl.Text).MaxLines(1).Shrink(1)
					ui.Text(c, collDisplayName(q.Coll)).FontSize(12).TextColor(cl.Muted).MaxLines(1).Shrink(2).Grow(1)
				})
				if segs := a.linkContext(q, p); len(segs) > 0 {
					ui.RichText(c, contextSpans(segs, 12.5, cl.Muted, cl.Text, cl.Accent.Alpha(0.18))...).Padding(0, 0, 0, 25).MaxLines(2)
				}
			})
			menuKey := row.Focused() && (row.Shortcut(ui.Shift, ui.KeyEnter) || row.Shortcut(0, ui.KeyContextMenu))
			if menuKey {
				b := row.LayoutBounds()
				a.showContext(b.X+14, b.Y+b.H, a.pageMenu(q, false))
			}
			chosen := row.Focused() && !menuKey && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace))
			if row.Clicked() || chosen {
				a.openIn(pn, q)
			}
		}
	})
	pn.linksH = box.LayoutBounds().H
}

// linkContext is the line of page q that links to page p, as the words one
// reads, the link's marked: what a list of the pages that link here shows
// under each, to tell why. Read again only when q changed.
func (a *app) linkContext(q, p *Page) []seg {
	key := q.Dir + "|" + strings.ToLower(p.Title) + "|" + strconv.FormatInt(q.Modified.UnixNano(), 10)
	if v, ok := a.ctxCache[key]; ok {
		return v
	}
	if a.ctxCache == nil {
		a.ctxCache = map[string][]seg{}
	}
	if len(a.ctxCache) > 4000 { // half of it goes, not all: a page with more backlinks than it holds emptied it and read
		// them all again at every frame (#195); which half does not matter, the lines are read again when asked
		n := 0
		for k := range a.ctxCache {
			if n%2 == 0 {
				delete(a.ctxCache, k)
			}
			n++
		}
	}
	var out []seg
	if body, err := q.Text(); err == nil {
		re := regexp.MustCompile(`(?i)\[\[\s*` + regexp.QuoteMeta(strings.TrimSpace(p.Title)) + `\s*(\|[^\]]*)?\]\]`)
		for _, ln := range strings.Split(body, "\n") {
			if m := re.FindString(ln); m != "" {
				out = snippet(plainText(ln), []string{foldText(p.Title)})
				break
			}
		}
	}
	a.ctxCache[key] = out
	return out
}

// contextSpans are the spans of a link's line.
func contextSpans(segs []seg, size float32, muted, text, mark ui.Color) []ui.Span {
	var spans []ui.Span
	for _, s := range segs {
		sp := ui.Span{Text: s.text, Size: size, Color: muted}
		if s.hit {
			sp.Color, sp.Weight, sp.Background, sp.Radius = text, 650, mark, 3
		}
		spans = append(spans, sp)
	}
	return spans
}

// pageIdx is what the index reads of a page: its tasks, tags and the pages it
// links to (their titles, lower case). It is read again only when the file was
// written since (mod): the index is made on every page opened and every few
// seconds of editing, and reading every page of a library of thousands each time
// took seconds, on the thread that draws.
type pageIdx struct {
	mod    time.Time
	writes int
	tasks  []taskItem
	tags   []string
	links  []string
	words  int  // what the statistics count, read once with the rest of the page
	empty  bool // nothing but whitespace and marks
}

func readPageIdx(q *Page, body string) *pageIdx {
	e, _ := readPageIdxPlain(q, body)
	return e
}

// readPageIdxPlain is readPageIdx, and the page's plain text it was read from.
func readPageIdxPlain(q *Page, body string) (*pageIdx, string) {
	return readPageIdxAt(q, q.Modified, q.Writes, body)
}

// readPageIdxAt is readPageIdxPlain for a page as it was when mod and writes were read: a goroutine that reads
// pages away from the window is given them, and does not read the page's own fields, which the window writes.
func readPageIdxAt(q *Page, mod time.Time, writes int, body string) (*pageIdx, string) {
	plain := plainText(body)
	e := &pageIdx{mod: mod, writes: writes, tasks: pageTasks(q, body), tags: tagsOf(body),
		words: countWords(plain), empty: strings.TrimSpace(plain) == ""}
	if !strings.Contains(body, "[[") {
		return e, plain
	}
	seen := map[string]bool{}
	for _, m := range wikiInText.FindAllStringSubmatch(body, -1) {
		target, _, _ := strings.Cut(m[1], "|")
		key := strings.ToLower(strings.TrimSpace(target))
		if page, heading := splitHeading(strings.TrimSpace(target)); heading != "" { // to a heading: to its page too
			if k := strings.ToLower(page); !seen[k] {
				seen[k] = true
				e.links = append(e.links, k)
			}
		}
		if key != "" && !seen[key] {
			seen[key] = true
			e.links = append(e.links, key)
		}
	}
	return e, plain
}

// plainIdx is the text of a page folded as the search compares it. The plain text is not kept beside it: only the
// snippets of the few hits shown need it, and they read it again (snippetText), where every page's text was kept
// twice (#196).
type plainIdx struct {
	mod    time.Time
	writes int
	folded string
}

// snippetText is the plain text of page p, for the snippet of a hit: read again from its file.
func snippetText(p *Page) string {
	body, err := p.Text()
	if err != nil {
		return ""
	}
	return plainText(body)
}

// plainOf is the text of page p, folded, as the search compares it. It is made the
// first time it is asked for, and again when the page was written.
func (a *app) plainOf(p *Page) *plainIdx {
	l := &a.links
	if e := l.plain[p]; e != nil && !p.Modified.IsZero() && e.mod.Equal(p.Modified) && e.writes == p.Writes {
		return e
	}
	if l.plain == nil {
		l.plain = map[*Page]*plainIdx{}
	}
	e := &plainIdx{mod: p.Modified, writes: p.Writes}
	if body, err := p.Text(); err == nil {
		e.folded = foldText(plainText(body))
	}
	l.plain[p] = e
	return e
}

// countWords is how many words plain has, as strings.Fields would cut it, without making them.
func countWords(plain string) int {
	n, in := 0, false
	for _, r := range plain {
		if unicode.IsSpace(r) {
			in = false
		} else if !in {
			in = true
			n++
		}
	}
	return n
}
