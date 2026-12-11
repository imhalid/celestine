package main

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Emoji bullet lists: a bulleted list may use an emoji as its bullet mark, stored on the first
// item's paragraph ID (celestine:list:mark=...).

const listIDPrefix = "celestine:list:"

type listSpec struct {
	mark string // emoji mark for a bulleted list; "" for the standard dot
}

var listEmojis = []string{"⭐", "👉", "✅", "🔥", "💡", "📌", "➡️", "❤️", "✨", "🎯"}

func parseListSpec(id string) (listSpec, bool) {
	rest, ok := strings.CutPrefix(id, listIDPrefix)
	if !ok {
		return listSpec{}, false
	}
	v, err := url.ParseQuery(rest)
	if err != nil {
		return listSpec{}, false
	}
	mark := v.Get("mark")
	if mark == "" || strings.HasPrefix(mark, "icon:") {
		return listSpec{}, false
	}
	return listSpec{mark: mark}, true
}

func (s listSpec) id() string {
	if s.mark == "" {
		return ""
	}
	v := url.Values{}
	v.Set("mark", s.mark)
	return listIDPrefix + v.Encode()
}

type listItem struct {
	spec  listSpec
	n     int
	group *listGroup
}

type listGroup struct {
	kind  richtext.ListKind
	spec  listSpec
	has   bool
	paras []int
	start []int
}

type listMarks struct {
	text    richtext.Text
	items   map[int]*listItem
	all     map[int]*listItem
	byStart map[int]int
}

func listsOf(t richtext.Text) *listMarks {
	m := &listMarks{text: t, items: map[int]*listItem{}, all: map[int]*listItem{}, byStart: map[int]int{}}
	open := map[int]*listGroup{}
	i := 0
	for at, para := range t.Paragraphs() {
		st := para.Style
		m.byStart[at] = i
		if st.List == richtext.NoList {
			clear(open)
		} else {
			for lvl := range open {
				if lvl > st.Indent {
					delete(open, lvl)
				}
			}
			g := open[st.Indent]
			if g == nil || g.kind != st.List {
				g = &listGroup{kind: st.List}
				open[st.Indent] = g
			}
			if st.List == richtext.Bullets {
				if s, ok := parseListSpec(st.ID); ok && !g.has {
					g.spec, g.has = s, true
				}
			}
			g.paras = append(g.paras, i)
			g.start = append(g.start, at)
			m.all[i] = &listItem{n: len(g.paras), group: g}
		}
		i++
	}
	for p, it := range m.all {
		if it.group.has {
			it.spec = it.group.spec
			m.items[p] = it
		}
	}
	return m
}

func (a *app) lists() *listMarks { return a.listsIn(a.pane()) }

func (a *app) listsIn(pn *paneState) *listMarks {
	t := pn.doc.Text()
	if a.listMarks == nil || a.listMarks.text != t {
		a.listMarks = listsOf(t)
	}
	return a.listMarks
}

func (a *app) listLooks(pn *paneState) *listMarks {
	t := pn.doc.Text()
	if a.looks == nil || a.looks.text != t {
		if hasListLook(t) {
			a.looks = a.listsIn(pn)
		} else {
			a.looks = &listMarks{text: t}
		}
	}
	return a.looks
}

func hasListLook(t richtext.Text) bool {
	for _, para := range t.Paragraphs() {
		if para.Style.List == richtext.Bullets && strings.HasPrefix(para.Style.ID, listIDPrefix) {
			return true
		}
	}
	return false
}

func (a *app) listItemAt(pn *paneState, p int) *listItem {
	if pn.doc == nil {
		return nil
	}
	return a.listLooks(pn).items[p]
}

// ownMarker reports whether the app paints the marker of paragraph p itself (tasks and emoji bullets).
func (a *app) ownMarker(pn *paneState, p int, st richtext.ParagraphStyle) bool {
	if st.Heading > 0 || a.theme == nil {
		return false
	}
	if st.List == richtext.Tasks {
		return true
	}
	if st.List == richtext.Bullets {
		it := a.listItemAt(pn, p)
		return it != nil && it.group.kind == richtext.Bullets && it.spec.mark != ""
	}
	return false
}

func (a *app) markedTask(_ *paneState, _ int, _ richtext.ParagraphStyle) bool { return false }

func markedTaskBox(x float32, line ui.Rect, size float32) ui.Rect {
	box := size * 0.95
	return ui.Rect{X: x - box - size*0.32, Y: line.Y + (line.H-box)/2, W: box, H: box}
}

func (a *app) drawListMarks(pn *paneState, p *ui.Painter, r ui.Rect) {
	if pn.doc == nil || a.theme == nil {
		return
	}
	lm := a.listLooks(pn)
	if len(lm.items) == 0 {
		return
	}
	size := a.font.Size
	indent := size * a.theme.Indent
	for _, b := range a.shown(pn, r) {
		it := lm.items[b.Index]
		if it == nil || it.spec.mark == "" {
			continue
		}
		s, e, para := a.paraOfBox(pn, b)
		if para.Style.Heading > 0 || para.Style.List != richtext.Bullets {
			continue
		}
		cb, ok := locateIn(pn.doc, b.Start, b, s, e, para, pn.editorR.W, a.font, a.theme)
		if !ok {
			continue
		}
		x := r.X + cb.full.X
		line := ui.Rect{X: x, Y: r.Y + cb.full.Y, W: 0, H: cb.full.H}
		f := a.font
		if utf8.RuneCountInString(it.spec.mark) > 0 {
			f.Size = size * 0.86
		}
		l := ui.ShapeText(it.spec.mark, f, 0)
		w, h := l.Size()
		p.TextLayout(l, x-indent*0.5-w/2, line.Y+(line.H-h)/2, a.theme.Marker)
	}
}

func (a *app) setListSpec(p int, spec listSpec) {
	it := a.lists().all[p]
	if it == nil || it.group.kind != richtext.Bullets {
		return
	}
	g, id := it.group, spec.id()
	a.pane().doc.Edit(func(ed *richtext.Edit) {
		for k, at := range g.start {
			ed.FormatParagraphs(at, at, func(st *richtext.ParagraphStyle) {
				switch {
				case k == 0:
					if id != "" || strings.HasPrefix(st.ID, listIDPrefix) {
						st.ID = id
					}
				case strings.HasPrefix(st.ID, listIDPrefix):
					st.ID = ""
				}
			})
		}
	})
}

// listItems offers the bullet emoji picker for bulleted lists.
func (a *app) listItems(at int) []menuItem {
	lm := a.lists()
	s, _ := lm.text.ParagraphRange(at)
	p, ok := lm.byStart[s]
	if !ok {
		return nil
	}
	it := lm.all[p]
	if it == nil || it.group.kind != richtext.Bullets {
		return nil
	}
	spec := it.spec
	set := func(s listSpec) func() { return func() { a.setListSpec(p, s) } }
	return []menuItem{{
		title: "lists_mark",
		glyph: kindIcon["bullets"],
		items: func() []menuItem {
			out := []menuItem{{title: "lists_markDot", hint: tick(spec.mark == ""), run: set(listSpec{})}}
			for _, e := range listEmojis {
				e := e
				out = append(out, menuItem{title: e, group: "emoji", hint: tick(spec.mark == e), run: set(listSpec{mark: e})})
			}
			return out
		},
	}}
}
