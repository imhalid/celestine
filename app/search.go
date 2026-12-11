package main

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/textnorm"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Search over the whole library: the text of every page, not only its title.
// The texts are read with the backlinks' index (backlinks.go), plain and on
// one line; a page has to have every word asked for, in its title or its
// text, Turkish letters taken as their ASCII (as the palette does), and the
// ones with the words in the title, or the most of them, come first. A
// result shows the place it was found, the words marked.

// plainText renders Markdown to plain visible words via textnorm.Plain.
func plainText(md string) string { return textnorm.Plain(md) }

func cutLineMark(line string) string { return textnorm.CutLineMark(line) }

func cutBox(line string) string { return textnorm.CutBox(line) }

// seg is a piece of a result's text; hit when it is a word asked for.
type seg struct {
	text string
	hit  bool
}

// searchHit is a page found, and a place in its text.
type searchHit struct {
	page  *Page
	score int
	snip  []seg
	at    string // the first word, folded: where in the page's text to go
}

// snippet is the words of text around the first of the words, marked.
func snippet(text string, words []string) []seg {
	folded := foldText(text)
	src := text
	if utf8.RuneCountInString(folded) != utf8.RuneCountInString(text) {
		src = folded // the letters do not line up: the folded text is shown
	}
	rs, fr := []rune(src), []rune(folded)
	first := -1
	for _, w := range words {
		if i := runeIndex(fr, []rune(w)); i >= 0 && (first < 0 || i < first) {
			first = i
		}
	}
	from, to := 0, min(len(rs), 160)
	if first >= 0 {
		from = max(0, first-45)
		to = min(len(rs), first+120)
	}
	var out []seg
	i := from
	for i < to {
		hit := 0
		for _, w := range words {
			if wr := []rune(w); len(wr) > 0 && i+len(wr) <= len(fr) && string(fr[i:i+len(wr)]) == w && len(wr) > hit {
				hit = len(wr)
			}
		}
		if hit > 0 {
			out = append(out, seg{string(rs[i:min(i+hit, len(rs))]), true})
			i += hit
			continue
		}
		j := i + 1
		for j < to {
			stop := false
			for _, w := range words {
				if wr := []rune(w); len(wr) > 0 && j+len(wr) <= len(fr) && string(fr[j:j+len(wr)]) == w {
					stop = true
				}
			}
			if stop {
				break
			}
			j++
		}
		out = append(out, seg{string(rs[i:j]), false})
		i = j
	}
	if from > 0 && len(out) > 0 {
		out[0].text = "…" + strings.TrimLeft(out[0].text, " ")
	}
	if to < len(rs) && len(out) > 0 {
		out[len(out)-1].text += "…"
	}
	return out
}

func runeIndex(hay, needle []rune) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		if string(hay[i:i+len(needle)]) == string(needle) {
			return i
		}
	}
	return -1
}

// searchPages are the pages that meet query q (searchquery.go), the best first.
func (a *app) searchPages(q string, limit int, force bool) []searchHit {
	return a.searchKept(q, limit, force, true)
}

// searchList is searchPages without the snippets: what wants only the pages (a dynamic collection, a count).
func (a *app) searchList(q string, limit int, force bool) []searchHit {
	return a.searchKept(q, limit, force, false)
}

// searchKey is what a search's hits come from: the query and how many, whether with snippets, the pages and their
// texts as last indexed, the open page's text, and the day (a query may say "today").
type searchKey struct {
	q             string
	limit         int
	snips         bool
	pages, writes uint64
	built         time.Time
	text          uint64
	day           string
}

func scoreWords(words []string, ftitle, ftext string) (int, bool) {
	score := 0
	for _, w := range words {
		inT := strings.Contains(ftitle, w)
		inB := strings.Contains(ftext, w)
		if !inT && !inB {
			return 0, false
		}
		if inT {
			score += 100
			if ftitle == w {
				score += 200
			} else if strings.HasPrefix(ftitle, w) {
				score += 50
			}
		}
		if inB {
			score += 10 * countCap(ftext, w, 5)
		}
	}
	return score, true
}

// searchKept is the search, its hits kept while what they come from is as it was.
func (a *app) searchKept(q string, limit int, force, snips bool) []searchHit {
	if len(strings.Fields(foldText(q))) == 0 {
		return nil
	}
	a.linksTo(nil, a.clock(), force)
	k := searchKey{q: q, limit: limit, snips: snips, pages: PagesGen.Load(), writes: a.libWrites() + SavesGen.Load(), built: a.links.built, day: a.clock().Format("2006-01-02")}
	if a.pane().doc != nil {
		k.text = a.pane().doc.Version()
	}
	if hits, ok := a.searchCache[k]; ok {
		return hits
	}
	hits := a.findPages(q, limit, snips)
	a.searchMade++
	if len(a.searchCache) >= 32 { // a handful of queries at a time: the oldest go with the rest
		clear(a.searchCache)
	}
	if a.searchCache == nil {
		a.searchCache = map[searchKey][]searchHit{}
	}
	a.searchCache[k] = hits
	return hits
}

// findPages is the search itself: the pages containing every word of q, best first.
func (a *app) findPages(q string, limit int, snips bool) []searchHit {
	words := strings.Fields(foldText(q))
	if len(words) == 0 {
		return nil
	}
	first := words[0]
	if a.sx != nil && a.sx.ready { // the index: the pages that may have it, then the snippets of the few shown
		hits := a.sx.query(a, words, limit)
		out := make([]searchHit, 0, len(hits))
		for _, h := range hits {
			hit := searchHit{page: h.d.page, score: h.score, at: first}
			if snips {
				hit.snip = snippet(snippetText(h.d.page), words)
			}
			out = append(out, hit)
		}
		return out
	}
	var out []searchHit
	for _, c := range a.lib.Collections {
		for _, p := range c.All() {
			score, ok := scoreWords(words, foldText(p.Title), a.plainOf(p).folded)
			if !ok {
				continue
			}
			hit := searchHit{page: p, score: score, at: first}
			if snips {
				hit.snip = snippet(snippetText(p), words)
			}
			out = append(out, hit)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].page.Modified.After(out[j].page.Modified)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// openSearch shows the search in the active pane, with q asked.
func (a *app) openSearch(q string) { a.openSearchIn(a.pane(), q) }

func (a *app) openSearchIn(pn *paneState, q string) {
	a.flush()
	pn.show(screenSearch)
	pn.searchQ, pn.searchFocus = q, true
	a.linksStale()
	a.visitIn(pn)
}

// openFound opens the page of a result with the caret where the word is.
func (a *app) openFound(h searchHit) { a.openFoundIn(a.pane(), h) }

func (a *app) openFoundIn(pn *paneState, h searchHit) {
	a.openIn(pn, h.page)
	if pn.doc == nil {
		return
	}
	if at := runeIndex([]rune(foldText(pn.doc.Text().String())), []rune(h.at)); at >= 0 {
		a.gotoPosIn(pn, at)
	}
}

// searchView is the search: a field, and the pages it finds.
// searchState is the search screen's state (screenSearch): what is looked for, and whether its field is to take the
// focus (#694).
type searchState struct {
	searchQ     string
	searchFocus bool
}

func (a *app) searchView(c *ui.Context, pn *paneState) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	hits := a.searchPages(pn.searchQ, 80, a.links.stale)
	root := ui.Column(c.Key("search-screen")).Fill().MaxWidth(viewMax).Gap(10)
	if pn == a.pane() {
		xmbNavBegin(c, root, false, a.navSound)
		defer xmbNavEnd(c)
	}
	wave := a.onWave()
	root.Children(func() {
		if wave {
			ui.Row(c.Key("search-head")).FillWidth().Padding(10, 4, 4, 4).Gap(16).AlignItems(ui.Center).Children(func() {
				glassIcon(c, iconSearch, crossInk, 48)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					xmbBloom(ui.Text(c, locales.CommonSearch()).FontSize(32).FontWeight(300).LetterSpacing(0.3).TextColor(crossInk).MaxLines(1))
				})
			})
			ui.Box(c).FillWidth().Height(1).LinearGradient(lightLine(0.32)).Margin(0, 0, 4, 0)
		} else {
			ui.Text(c, locales.CommonSearch()).FontSize(32).FontWeight(720).Padding(2, 0, 2, 0)
		}
		in := a.fieldMenu(xmbInput(c.Key("search-q"), &pn.searchQ, ryugo.InputOptions{Label: locales.SearchTheLibrary(), Placeholder: locales.QuerySearchPagesTitlesText(), PrefixIcon: iconSearch, Clearable: true}), &pn.searchQ, fieldOpts{oneLine: true})
		if pn.searchFocus {
			in.Focus()
			pn.searchFocus = false
		}
		if in.Submitted() && len(hits) > 0 {
			a.openFoundIn(pn, hits[0])
		}
		sub := locales.QueryPagesWithEveryWord()
		switch {
		case strings.TrimSpace(pn.searchQ) == "":
		case len(hits) == 0:
			sub = locales.SearchNoMatches()
		default:
			sub = locales.CommonPageCount(len(hits))
			if len(hits) == 80 {
				sub = locales.SearchFirst80()
			}
		}
		subCol := t.TextMuted
		if wave {
			subCol = crossInk.Alpha(0.58)
		}
		ui.Text(c, sub).FontSize(13.5).TextColor(subCol).Padding(2, 0, 4, 0)
		if len(hits) == 0 {
			if strings.TrimSpace(pn.searchQ) == "" {
				a.emptyState(c, iconSearch, locales.SearchTheLibrary(), locales.SearchThePagesTitlesAndText(), "", nil)
			} else {
				a.emptyState(c, iconSearch, locales.CommonNoPageMatches(), locales.TryAnotherWordOrTakeThe(), "", nil)
			}
			return
		}
		a.scrolledPane(c, pn, "search-scroll", nil, ui.Scroll(c.Key("search-scroll")).Grow(1), func() {
			ui.Column(c).FillWidth().Gap(2).Padding(0, 0, 40, 0).Children(func() {
				for _, h := range hits {
					h := h
					row := ui.Column(c.Key("sr:"+h.page.Dir)).FillWidth().Padding(8, 10).Gap(3).Radius(rad(8)).
						Focusable().FocusRing(false).Label(locales.SearchResultLabel(h.page.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					xmbStop(c, row)
					lit := row.Hovered() || xmbShowsFocus(c, row)
					if wave {
						xmbFocusLit(c, "search", row, lit, rad(8))
					} else if lit {
						row.Background(t.SurfaceHover)
					}
					a.contextOn(row, func() []menuItem { return a.pageMenu(h.page, false) })
					row.Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconPage).Width(16).Height(16).TextColor(cl.Muted)
							tx := ui.Text(c, h.page.Title).FontSize(15).FontWeight(620).MaxLines(1).Shrink(1)
							if wave && lit {
								xmbBloom(tx)
							}
							where := collDisplayName(h.page.Coll)
							if crumb := Parents(h.page); crumb != "" {
								where += " › " + crumb
							}
							ui.Text(c, where).FontSize(12).TextColor(cl.Muted).MaxLines(1).Shrink(2).Grow(1)
						})
						var spans []ui.Span
						for _, sg := range h.snip {
							sp := ui.Span{Text: sg.text, Size: 13, Color: cl.Muted}
							if sg.hit {
								sp.Color, sp.Weight, sp.Background, sp.Radius = cl.Text, 650, map[bool]ui.Color{true: ui.RGBA(255, 255, 255, 0.18), false: cl.Accent.Alpha(0.2)}[wave], 3
							}
							spans = append(spans, sp)
						}
						if len(spans) > 0 {
							ui.RichText(c, spans...).Padding(0, 0, 0, 24).MaxLines(2)
						}
					})
					menuKey := row.Focused() && (row.Shortcut(ui.Shift, ui.KeyEnter) || row.Shortcut(0, ui.KeyContextMenu))
					if menuKey {
						b := row.LayoutBounds()
						a.showContext(b.X+14, b.Y+b.H, a.pageMenu(h.page, false))
					}
					chosen := row.Focused() && !menuKey && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace))
					if row.Clicked() || chosen {
						a.openFoundIn(pn, h)
					}
				}
			})
		})
	})
}
