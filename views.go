package main

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The collection screen: regular collections always render a Table view,
// and the single Journal renders the unified Calendar showing all items
// added across the entire library.

const viewMax = 920

// openCollection shows collection c's screen, saving the page that was open.
func (a *app) openCollection(c *Collection) { a.openCollectionIn(a.pane(), c) }

func (a *app) openCollectionIn(pn *paneState, c *Collection) {
	a.flush()
	pn.show(screenCollection)
	pn.coll, pn.collName, pn.search = c, collDisplayName(c), ""
	a.bulkClear(pn)
	pn.calMonth = time.Time{} // this month, until the calendar navigates elsewhere
	c.Open = true
	a.visitIn(pn)
}

// collectionState is the collection screen's state (screenCollection): the collection shown, its name and search
// fields, and the pages chosen at once (#694).
type collectionState struct {
	coll     *Collection // open collection
	collName string      // its name field text
	search   string      // its search field text
	bulk     bulkState
}

func (a *app) collectionView(c *ui.Context, pn *paneState) {
	a.collScope(c, pn.coll, func() { a.collectionViewIn(c, pn) })
}

// collScope builds a collection's view in its accent color when one is set.
func (a *app) collScope(c *ui.Context, coll *Collection, build func()) {
	root := c.Theme()
	col, _ := colorOf(ryugo.From(c), coll.Color) // none: the window's accent
	ryugo.Scope(c, ryugo.Options{Accent: col}).Fill().Font(root.Font).Children(func() {
		if t := c.Theme(); t != root {
			t.Font, t.Scrollbar, t.ScrollbarWidth = root.Font, root.Scrollbar, root.ScrollbarWidth
		}
		build()
	})
}

// collectionViewIn renders the collection header, toolbar, and either the
// unified Journal Calendar or the collection's Table view.
func (a *app) collectionViewIn(c *ui.Context, pn *paneState) {
	t := c.Theme()
	coll := pn.coll
	v := coll.View()
	ui.Column(c).Fill().Children(func() {
		a.scrolledPane(c, pn, "coll-scroll:"+coll.Dir, nil, ui.Scroll(c.Key("coll-scroll:"+coll.Dir)).Grow(1), func() {
			if pn.topSpace > 0 { // below the title bar, which lies over the top
				ui.Box(c.Key("coll-top")).FillWidth().Height(pn.topSpace).DragWindow()
			}
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(0, 32).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(viewMax).Gap(10).Children(func() {
						a.bannerView(c, coll)
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, collGlyph(coll)).Width(20).Height(20).TextColor(collTint(c, coll))
							if xmbButton(c.Key("coll-settings-btn"), locales.CollectionSettings(), ryugo.ButtonOptions{Icon: iconSettings, Size: ryugo.Sm}).Clicked() {
								a.openCollSettings(coll, 0)
							}
						})
						if coll.Journal && isDefaultJournalName(coll.Name) && isDefaultJournalName(pn.collName) {
							pn.collName = collDisplayName(coll)
						}
						c.Key("coll-name:" + coll.Dir)
						name := ui.TextInputBase(c, &pn.collName).Label(locales.ViewsCollectionName()).FontSize(32).FontWeight(720).Padding(2, 0, 6, 0)
						a.fieldMenu(name, &pn.collName, fieldOpts{oneLine: true, more: func() []menuItem { return a.collectionMenu(coll) }, changed: func() {
							if err := coll.Rename(cmp.Or(strings.TrimSpace(pn.collName), locales.ViewsUntitledCollection())); err != nil {
								a.fail(err)
							}
						}})
						if name.Changed() {
							n := strings.TrimSpace(pn.collName)
							if n == "" {
								n = locales.ViewsUntitledCollection()
							}
							if err := coll.Rename(n); err != nil {
								a.fail(err)
							}
						}
						if coll.Description != "" {
							ui.Text(c, coll.Description).FontSize(14).TextColor(t.TextMuted).Margin(-4, 0, 4, 0)
						}
						// Toolbar: search, table controls (non-journal) or random day (journal), and new page.
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							a.fieldMenu(xmbInput(c.Key("search:"+coll.Dir), &pn.search, ryugo.InputOptions{Label: locales.ViewsSearch(), Placeholder: locales.ViewsSearchPlaceholder(), PrefixIcon: iconSearch, Clearable: true, Size: ryugo.Sm}), &pn.search, fieldOpts{oneLine: true}).Width(220).MinWidth(140).Shrink(1)
							ui.Spacer(c)
							if coll.Journal {
								if xmbButton(c.Key("random-day"), locales.RandomDay(), ryugo.ButtonOptions{Icon: iconDice, Size: ryugo.Sm}).Clicked() {
									a.openRandomDay()
								}
								if xmbButton(c.Key("new-page"), locales.TodaysPage(), ryugo.ButtonOptions{Icon: iconPlus, Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Soft, Size: ryugo.Sm}).Clicked() {
									a.openToday()
								}
								return
							}
							if b := xmbButton(c.Key("columns"), locales.CollectionColumns(), ryugo.ButtonOptions{Icon: iconTable, Size: ryugo.Sm}); b.Clicked() {
								r := b.LayoutBounds()
								a.showContext(r.X, r.Y+r.H+4, a.columnsMenu(coll, v))
							}
							if xmbButton(c.Key("bulk-on"), map[bool]string{true: locales.ViewsDoneSelecting(), false: locales.ViewsSelect()}[pn.bulk.on], ryugo.ButtonOptions{Icon: iconTask, Size: ryugo.Sm}).Clicked() {
								if pn.bulk.on {
									a.bulkClear(pn)
								} else {
									pn.bulk.on = true
								}
							}
							if xmbButton(c.Key("new-page"), newPageLabel(coll), ryugo.ButtonOptions{Icon: iconPlus, Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Soft, Size: ryugo.Sm}).Clicked() {
								a.newPage(coll, nil)
							}
						})
					})
				})
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(0, 32).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(viewMax).Children(func() {
						if coll.Journal {
							a.bulkClear(pn)
							pages := a.allLibraryPages(pn)
							c.Key("body:" + coll.Dir + ":calendar")
							ui.Column(c).Gap(2).Padding(4, 0, 40, 0).Transition(viewSwap).Children(func() {
								a.calendarView(c, pn, coll, pages)
							})
							return
						}
						pages := a.viewPages(pn, coll, v)
						a.bulkBar(c, pn, coll, pages)
						c.Key("body:" + coll.Dir + ":table")
						ui.Column(c).Gap(2).Padding(4, 0, 40, 0).Transition(viewSwap).Children(func() {
							switch {
							case len(pages) == 0 && pn.search != "":
								a.emptyState(c, iconSearch, locales.ViewsNoMatchTitle(), locales.ViewsNoMatchHelp(pn.search), locales.ViewsClearSearch(), func() { pn.search = "" })
							case len(pages) == 0:
								a.emptyState(c, collGlyph(coll), locales.ViewsEmptyTitle(), locales.ViewsEmptyHelp(), "", nil)
							default:
								a.tableView(c, pn, coll, v, pages)
							}
						})
					})
				})
			})
		})
	})
}

// viewSwap fades a collection body in.
var viewSwap = ui.ElementTransition{Duration: 220 * time.Millisecond, Enter: &ui.Motion{Opacity: 0, Y: 8}}

// rowEnter animates rows sliding and fading in lists (used by tags/search/trash).
var rowEnter = ui.ElementTransition{
	Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}},
	Position:  true, Colors: true,
	Enter: &ui.Motion{Opacity: 0, Y: 6},
	Exit:  &ui.Motion{Opacity: 0},
}

// viewKey caches filtered/sorted pages for a collection table.
type viewKey struct {
	coll          *Collection
	view, search  string
	pages, writes uint64
	built         time.Time
	text          uint64
}

// libKey tracks library mutations for view caches.
type libKey struct {
	pages, writes uint64
	built         time.Time
}

func (a *app) libKeyNow() libKey {
	return libKey{PagesGen.Load(), a.libWrites() + SavesGen.Load(), a.links.built}
}

// viewPages returns the collection's filtered and sorted pages for its table.
func (a *app) viewPages(pn *paneState, coll *Collection, v *View) []*Page {
	vb, _ := json.Marshal(v)
	k := viewKey{coll: coll, view: string(vb), search: pn.search, pages: PagesGen.Load(), writes: a.libWrites() + SavesGen.Load(), built: a.links.built}
	if pn.doc != nil {
		k.text = pn.doc.Version()
	}
	if a.viewCache.have && a.viewCache.key == k {
		return slices.Clone(a.viewCache.pages)
	}
	pages := a.filtered(pn, coll)
	if len(v.Filters) > 0 {
		pages = slices.DeleteFunc(pages, func(p *Page) bool { return !v.Match(coll, p) })
	}
	sortPages(pages, v)
	a.viewCache.key, a.viewCache.pages, a.viewCache.have = k, pages, true
	a.viewCache.made++
	return slices.Clone(pages)
}

// allLibraryPages returns every page across all collections in the library,
// filtered by pn.search when set, for the unified Journal calendar.
func (a *app) allLibraryPages(pn *paneState) []*Page {
	q := strings.ToLower(strings.TrimSpace(pn.search))
	var out []*Page
	for _, c := range a.lib.Collections {
		for _, p := range c.All() {
			if q == "" || strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.Excerpt()), q) || strings.Contains(strings.ToLower(collDisplayName(c)), q) {
				out = append(out, p)
			}
		}
	}
	return out
}

// filtered returns coll's pages matching pn.search.
func (a *app) filtered(pn *paneState, coll *Collection) []*Page {
	all := coll.All()
	q := strings.ToLower(strings.TrimSpace(pn.search))
	if q == "" {
		return all
	}
	var out []*Page
	for _, p := range all {
		if strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.Excerpt()), q) {
			out = append(out, p)
		}
	}
	return out
}

// sortPages sorts by the view's field; a tie goes by title.
func sortPages(ps []*Page, v *View) {
	low := make(map[*Page]string, len(ps))
	for _, p := range ps {
		low[p] = strings.ToLower(p.Title)
	}
	less := func(x, y *Page) int {
		switch v.Sort {
		case "created":
			return x.Created.Compare(y.Created)
		case "modified":
			return x.Modified.Compare(y.Modified)
		case "manual":
			return CompareManual(x, y)
		}
		if id, ok := strings.CutPrefix(v.Sort, "prop:"); ok {
			if pr := x.Coll.Prop(id); pr != nil {
				return compareValues(pr, x.Value(pr), y.Value(pr))
			}
		}
		return strings.Compare(low[x], low[y])
	}
	sort.SliceStable(ps, func(i, j int) bool {
		d := less(ps[i], ps[j])
		if d == 0 {
			return low[ps[i]] < low[ps[j]]
		}
		if v.Desc && v.Sort != "manual" {
			return d > 0
		}
		return d < 0
	})
}

func compareValues(pr *Property, a, b string) int { return CompareValues(pr, a, b) }

// viewMore tracks incremental row pagination (used by tags view).
type viewMore struct {
	key string
	n   int
}

const viewStep = 200

func (a *app) shownLimit(key string) int {
	if a.more.key != key {
		a.more = viewMore{key, viewStep}
	}
	return a.more.n
}

func (a *app) moreRow(c *ui.Context, left int) {
	if left <= 0 {
		return
	}
	cl := ryugo.From(c).Colors
	row := ui.Row(c.Key("view-more")).FillWidth().Height(44).Justify(ui.Center).AlignItems(ui.Center).Radius(rad(9)).
		Label(locales.ViewsShowMore(left)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(c.Theme().SurfaceHover)
	}
	row.Children(func() { ui.Text(c, locales.ViewsShowMore(left)).FontSize(13).TextColor(cl.Muted) })
	if b := row.LayoutBounds(); row.Clicked() || b.H > 0 && b.Y < a.winH {
		a.more.n += viewStep
		c.Invalidate()
	}
}

// ---- the table ----

type column struct {
	label, field string
	prop         *Property
	width        float32 // 0: flexible
	right        bool
	cell         func(p *Page, now time.Time) string
}

func tableColumns(coll *Collection, v *View) []column {
	cols := []column{{label: "common_title", field: "title", cell: func(p *Page, _ time.Time) string { return p.Title }}}
	byKey := map[string]column{
		"parent":   {label: locales.ViewsParent(), width: 150, cell: func(p *Page, _ time.Time) string { return Parents(p) }},
		"created":  {label: "common_created", field: "created", width: 140, cell: func(p *Page, _ time.Time) string { return shortDate(p.Created) }},
		"modified": {label: "common_modified", field: "modified", width: 130, cell: func(p *Page, now time.Time) string { return ago(p.Modified, now) }},
	}
	for i := range coll.Properties {
		pr := &coll.Properties[i]
		byKey["prop:"+pr.ID] = column{label: pr.Name, field: "prop:" + pr.ID, width: 140, prop: pr, right: pr.Type == PropNumber,
			cell: func(p *Page, _ time.Time) string { return p.Value(pr) }}
	}
	for _, k := range viewColumns(coll, v) {
		if col, ok := byKey[k]; ok {
			cols = append(cols, col)
		}
	}
	return cols
}

const (
	tablePageSize = 50
	tableTitleMin = 200
)

type tableUI struct {
	st      ryugo.TableState
	applied []ryugo.SortKey
	layout  tableLayout
	dirtyAt time.Time
}

type tableLayout struct {
	widths map[string]float32
	order  []string
	hidden []string
}

func (l tableLayout) equal(o tableLayout) bool {
	return maps.Equal(l.widths, o.widths) && slices.Equal(l.order, o.order) && slices.Equal(l.hidden, o.hidden)
}

func layoutOf(st *ryugo.TableState) tableLayout {
	l := tableLayout{widths: maps.Clone(st.Widths), order: slices.Clone(st.Order)}
	for id, h := range st.Hidden {
		if h {
			l.hidden = append(l.hidden, id)
		}
	}
	slices.Sort(l.hidden)
	return l
}

func (a *app) takeLayout(c *ui.Context, coll *Collection, v *View, tu *tableUI) {
	now := c.Now()
	got := layoutOf(&tu.st)
	switch {
	case !got.equal(tu.layout):
		v.Widths, v.Order, v.Hidden = got.widths, got.order, got.hidden
		tu.layout, tu.dirtyAt = got, now
		c.After(layoutSettle + 50*time.Millisecond)
	case !tu.dirtyAt.IsZero():
		if now.Sub(tu.dirtyAt) < layoutSettle {
			c.After(layoutSettle - now.Sub(tu.dirtyAt) + 20*time.Millisecond)
			return
		}
		tu.dirtyAt = time.Time{}
		if err := coll.Save(); err != nil {
			a.fail(err)
		}
	default:
		want := tableLayout{widths: v.Widths, order: v.Order, hidden: v.Hidden}
		if !want.equal(tu.layout) {
			tu.st.Widths, tu.st.Order = maps.Clone(v.Widths), slices.Clone(v.Order)
			tu.st.Hidden = nil
			for _, id := range v.Hidden {
				if tu.st.Hidden == nil {
					tu.st.Hidden = map[string]bool{}
				}
				tu.st.Hidden[id] = true
			}
			tu.layout = layoutOf(&tu.st)
		}
	}
}

const layoutSettle = 400 * time.Millisecond

func tableLabels() ryugo.TableLabels {
	return ryugo.TableLabels{
		Search: locales.ViewsSearch(), Selected: locales.ViewsSelectedFormat(), Clear: locales.ViewsClear(),
		SelectRow: locales.ViewsSelectRow(), SelectAll: locales.ViewsSelectAll(), Details: locales.ViewsDetails(),
		NoRows: locales.ViewsNoRows(), LoadError: locales.ViewsLoadError(), TryAgain: locales.ViewsTryAgain(),
		Pagination: ryugo.PaginationLabels{Group: locales.ViewsPages(), Of: "/", Previous: locales.ViewsPreviousPage(), Next: locales.ViewsNextPage(), Page: locales.ViewsPage(), Current: locales.ViewsCurrent()},
	}
}

func pagesCalc(calc string, col column, rows []*Page) string {
	var vals []string
	for _, p := range rows {
		v := p.Title
		if col.prop != nil {
			v = p.Value(col.prop)
		}
		vals = append(vals, v)
	}
	out := ""
	if calc == "count" {
		n := 0
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				n++
			}
		}
		out = strconv.Itoa(n)
	} else {
		var nums []float64
		for _, v := range vals {
			if x, ok := parseNumber(v); ok {
				nums = append(nums, x)
			}
		}
		if len(nums) == 0 {
			return ""
		}
		least, most, sum := nums[0], nums[0], 0.0
		for _, x := range nums {
			least, most, sum = min(least, x), max(most, x), sum+x
		}
		out = formatNumber(map[string]float64{"sum": sum, "avg": sum / float64(len(nums)), "min": least, "max": most}[calc])
	}
	return calcName(calc) + " " + out
}

func (a *app) tableOf(coll *Collection, v *View) *tableUI {
	if a.tables == nil {
		a.tables = map[string]*tableUI{}
	}
	key := coll.Dir + "|" + v.ID
	tu := a.tables[key]
	if tu == nil {
		tu = &tableUI{}
		a.tables[key] = tu
	}
	return tu
}

func viewSortKeys(v *View) []ryugo.SortKey {
	if v.Sort == "" || v.Sort == "manual" {
		return nil
	}
	return []ryugo.SortKey{{Column: v.Sort, Desc: v.Desc}}
}

func (a *app) takeSort(coll *Collection, v *View, tu *tableUI) {
	want := viewSortKeys(v)
	switch {
	case !slices.Equal(tu.st.Sort, tu.applied):
		if k := tu.st.Sort; len(k) > 0 {
			v.Sort, v.Desc = k[0].Column, k[0].Desc
		} else if v.Sort != "manual" {
			v.Sort, v.Desc = "title", false
		}
		if err := coll.Save(); err != nil {
			a.fail(err)
		}
		tu.st.Sort = viewSortKeys(v)
	case !slices.Equal(want, tu.applied):
		tu.st.Sort = want
	}
	tu.applied = slices.Clone(tu.st.Sort)
}

func pageSortValue(col column, p *Page) any {
	switch {
	case col.field == "title":
		return p.Title
	case col.field == "created":
		return p.Created
	case col.field == "modified":
		return p.Modified
	case col.prop != nil:
		v := p.Value(col.prop)
		if v == "" {
			return nil
		}
		switch col.prop.Type {
		case PropChoice:
			return float64(slices.Index(col.prop.Options, v))
		case PropNumber:
			f, _ := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
			return f
		}
		return v
	}
	return nil
}

func (a *app) tableView(c *ui.Context, pn *paneState, coll *Collection, v *View, pages []*Page) {
	t := c.Theme()
	now := a.clock()
	tu := a.tableOf(coll, v)
	a.takeSort(coll, v, tu)
	a.takeLayout(c, coll, v, tu)
	var cols []ryugo.Column[*Page]
	for i, col := range tableColumns(coll, v) {
		col, first := col, i == 0
		id := col.field
		if id == "" {
			id = col.label
		}
		rc := ryugo.Column[*Page]{ID: id, Title: msg(col.label), Sortable: col.field != "", Width: col.width,
			Value: func(p *Page) any { return pageSortValue(col, p) },
			Cell: func(c *ui.Context, p *Page) {
				if col.prop != nil && inTableEdit(col.prop.Type) && !pn.bulk.on { // changed where it is (#693)
					a.propValue(c, p, col.prop, "tbl:"+p.Dir+"|"+col.prop.ID, true)
					return
				}
				if col.prop != nil && col.prop.Type == PropChoice {
					if val := p.Value(col.prop); val != "" {
						xmbBadge(c, val, choiceTone(col.prop, val))
					}
					return
				}
				if col.prop != nil && IsList(col.prop.Type) {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Clip().Children(func() {
						for _, tag := range SplitTags(p.Value(col.prop)) {
							xmbBadge(c.Key(tag), tag, crossInk)
						}
					})
					return
				}
				text := col.cell(p, now)
				if col.prop != nil {
					text = a.propLabel(p, col.prop)
				}
				tx := ui.Text(c, text).FontSize(13.5).SingleLine().Ellipsis("…")
				if col.right {
					tx.FontFeatures("tnum")
				}
				if first {
					tx.FontWeight(560)
				} else {
					tx.TextColor(t.TextMuted)
				}
			}}
		if col.width == 0 {
			rc.MinWidth = tableTitleMin
		}
		if calc := v.Calcs[id]; calc != "" {
			rc.Foot = func(rows []*Page) string { return pagesCalc(calc, col, rows) }
		}
		if col.right {
			rc.Align = ui.End
		}
		cols = append(cols, rc)
	}
	tu.st.Selected = nil
	if pn.bulk.on && len(pn.bulk.sel) > 0 {
		tu.st.Selected = map[any]bool{}
		for p := range pn.bulk.sel {
			tu.st.Selected[p] = true
		}
	}
	head, row := ryugo.TableSize(ryugo.From(c).Size)
	from := min(tu.st.Page*tablePageSize, len(pages))
	shown := pages[from:min(from+tablePageSize, len(pages))]
	height := head + float32(len(shown))*row
	if len(v.Calcs) > 0 {
		height += row
	}
	if len(pages) > tablePageSize {
		height += ryugo.PaginationHeight(c, ryugo.From(c).Size) + 10
	}
	xmbTable(c, func() { a.pagesTable(c, pn, coll, v, tu, cols, pages, height) })
	if pn.bulk.on {
		pn.bulk.sel = map[*Page]bool{}
		for k := range tu.st.Selected {
			if p, ok := k.(*Page); ok {
				pn.bulk.sel[p] = true
			}
		}
	}
}

// pagesTable is Ryugo's Table of a collection's pages in a view, height high, with the columns cols.
func (a *app) pagesTable(c *ui.Context, pn *paneState, coll *Collection, v *View, tu *tableUI, cols []ryugo.Column[*Page], pages []*Page, height float32) {
	ryugo.Table(c.Key("table:"+coll.Dir+"|"+v.ID), &tu.st, cols, pages, ryugo.TableOptions[*Page]{
		Key: func(p *Page) any { return p }, Label: locales.Pages(), Height: height + 2,
		Selectable: pn.bulk.on, HideSelectionBar: true, PageSize: tablePageSize, Labels: tableLabels(),
		Pin:     true,
		Striped: true,
		Open: func(p *Page) {
			if pn.bulk.on {
				a.bulkToggle(pn, p)
				if tu.st.Selected == nil {
					tu.st.Selected = map[any]bool{}
				}
				if pn.bulk.sel[p] {
					tu.st.Selected[p] = true
				} else {
					delete(tu.st.Selected, p)
				}
				return
			}
			a.openIn(pn, p)
		},
		Row: func(row ui.Element, p *Page) {
			a.contextOn(row, func() []menuItem { return a.pageMenu(p, false) })
		},
	})
}

// choiceTone is the ink of an option of a choice property: white, the last of a few green as a task done is, those
// between amber.
func choiceTone(pr *Property, v string) ui.Color {
	i := slices.Index(pr.Options, v)
	switch n := len(pr.Options); {
	case n > 5 || i <= 0:
		return crossInk
	case i == n-1:
		return ui.RGB(110, 231, 183)
	}
	return ui.RGB(252, 211, 77)
}

// columnTone derives a consistent palette color from a choice option name.
func columnTone(c *ui.Context, name string) ui.Color {
	cl := ryugo.From(c).Colors
	if name == "" {
		return cl.Muted
	}
	var h uint32 = 2166136261
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	return []ui.Color{cl.C1, cl.C2, cl.C3, cl.C4, cl.C5, cl.C6, cl.C7, cl.C8}[h%8]
}

var iconDice = icon(`<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/><circle cx="9" cy="9" r=".8"/><circle cx="15" cy="9" r=".8"/><circle cx="12" cy="12" r=".8"/><circle cx="9" cy="15" r=".8"/><circle cx="15" cy="15" r=".8"/>`)

// columnsMenu toggles which columns are visible in the collection table.
func (a *app) columnsMenu(coll *Collection, v *View) []menuItem {
	var items []menuItem
	for _, col := range allColumns(coll) {
		key, name := col.key, col.label
		on := slices.Contains(viewColumns(coll, v), key) && !slices.Contains(v.Hidden, columnID(key))
		it := menuItem{title: name, run: func() { a.showColumn(coll, v, key, !on) }}
		if on {
			it.glyph = iconCheck
		}
		items = append(items, it)
	}
	return append(items, menuItem{title: locales.CommonAddProperty(), glyph: iconPlus, run: func() { a.openCollSettings(coll, 1) }})
}

func columnID(key string) string {
	if key == "parent" {
		return locales.ViewsParent()
	}
	return key
}

func (a *app) showColumn(coll *Collection, v *View, key string, on bool) {
	v.Columns = toggleKey(viewColumns(coll, v), key, on, allKeys(coll))
	if on {
		v.Hidden = slices.DeleteFunc(slices.Clone(v.Hidden), func(id string) bool { return id == columnID(key) })
	}
	if err := coll.Save(); err != nil {
		a.fail(err)
	}
}

type colChoice struct{ key, label string }

func allColumns(c *Collection) []colChoice {
	var out []colChoice
	for _, p := range c.Properties {
		out = append(out, colChoice{"prop:" + p.ID, p.Name})
	}
	return append(out, colChoice{"parent", locales.CollectionPropParent()}, colChoice{"created", locales.CollectionPropCreated()}, colChoice{"modified", locales.CollectionPropModified()})
}

func allKeys(c *Collection) []string {
	var out []string
	for _, col := range allColumns(c) {
		out = append(out, col.key)
	}
	return out
}

func viewColumns(c *Collection, v *View) []string {
	if len(v.Columns) == 0 {
		return allKeys(c)
	}
	return v.Columns
}

func toggleKey(keys []string, key string, on bool, all []string) []string {
	var out []string
	for _, k := range all {
		if k == key {
			if on {
				out = append(out, k)
			}
			continue
		}
		if slices.Contains(keys, k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return []string{"none"}
	}
	return out
}
