package main

import (
	"cmp"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The collection screen, as the PS3 showed a folder (#698): regular collections render their head (collectionHead) over
// a Table view of rows, and the single Journal renders the unified Calendar showing all items added across the entire
// library (calendarview.go). Neither has a toolbar: what a collection offers is in its head's options.

const viewMax = 920

// openCollection shows collection c's screen, saving the page that was open.
func (a *app) openCollection(c *Collection) { a.openCollectionIn(a.pane(), c) }

func (a *app) openCollectionIn(pn *paneState, c *Collection) {
	a.flush()
	pn.show(screenCollection)
	pn.coll, pn.collName = c, collDisplayName(c)
	a.bulkClear(pn)
	pn.calMonth = time.Time{} // this month, until the calendar navigates elsewhere
	c.Open = true
	a.visitIn(pn)
}

// collectionState is the collection screen's state (screenCollection): the collection shown, its name as shown, and
// the pages chosen at once (#694).
type collectionState struct {
	coll     *Collection // open collection
	collName string      // its name, in the window's language for the journal's own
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

// collectionViewIn renders the collection's head and its table, or the
// unified Journal Calendar.
func (a *app) collectionViewIn(c *ui.Context, pn *paneState) {
	coll := pn.coll
	v := coll.View()
	root := ui.Column(c.Key("coll-screen:" + coll.Dir))
	entered := ui.Local(root, "entered", func() bool { return false })
	if pn == a.pane() { // the arrows go along its controls and its rows (xmbNav), the first row's as it comes
		xmbNavBegin(c, root, !*entered, a.navSound)
		defer xmbNavEnd(c)
	}
	*entered = true
	root.Fill().Children(func() {
		a.scrolledPane(c, pn, "coll-scroll:"+coll.Dir, nil, ui.Scroll(c.Key("coll-scroll:"+coll.Dir)).Grow(1), func() {
			if pn.topSpace > 0 { // below the title bar, which lies over the top
				ui.Box(c.Key("coll-top")).FillWidth().Height(pn.topSpace).DragWindow()
			}
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(0, 32).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(viewMax).Gap(10).Children(func() {
						a.bannerView(c, coll)
						if coll.Journal && isDefaultJournalName(coll.Name) && isDefaultJournalName(pn.collName) {
							pn.collName = collDisplayName(coll)
						}
						if !coll.Journal { // the calendar has its own words over it, and no head (calendarview.go)
							a.collectionHead(c, pn, coll, v)
						}
					})
				})
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(0, 32).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(viewMax).Children(func() {
						if coll.Journal {
							a.bulkClear(pn)
							pages := a.allLibraryPages()
							c.Key("body:" + coll.Dir + ":calendar")
							ui.Column(c).Gap(2).Padding(4, 0, 40, 0).Transition(viewSwap).Children(func() {
								a.calendarView(c, pn, pages)
							})
							return
						}
						pages := a.viewPages(pn, coll, v)
						a.bulkStart(c, pn, pages)
						a.bulkBar(c, pn, coll, pages)
						c.Key("body:" + coll.Dir + ":table")
						ui.Column(c).Gap(2).Padding(4, 0, 40, 0).Transition(viewSwap).Children(func() {
							if len(pages) == 0 {
								a.emptyState(c, collGlyph(coll), locales.ViewsEmptyTitle(), locales.ViewsEmptyHelp(), "", nil)
							} else {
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
	view          string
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
	k := viewKey{coll: coll, view: string(vb), pages: PagesGen.Load(), writes: a.libWrites() + SavesGen.Load(), built: a.links.built}
	if pn.doc != nil {
		k.text = pn.doc.Version()
	}
	if a.viewCache.have && a.viewCache.key == k {
		return slices.Clone(a.viewCache.pages)
	}
	pages := coll.All()
	if len(v.Filters) > 0 {
		pages = slices.DeleteFunc(pages, func(p *Page) bool { return !v.Match(coll, p) })
	}
	sortPages(pages, v)
	a.viewCache.key, a.viewCache.pages, a.viewCache.have = k, pages, true
	a.viewCache.made++
	return slices.Clone(pages)
}

// allLibraryPages returns every page across all collections in the library, for the Journal's calendar.
func (a *app) allLibraryPages() []*Page {
	var out []*Page
	for _, c := range a.lib.Collections {
		out = append(out, c.All()...)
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

// toward white so that it reads on the dark glass.
func choiceInk(c *ui.Context, v string) ui.Color { return ryugo.Mix(columnTone(c, v), crossInk, 0.35) }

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

var iconDice = solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/>`, `<circle cx="8.2" cy="8.2" r="1.6" fill="#000" stroke="none"/><circle cx="15.8" cy="8.2" r="1.6" fill="#000" stroke="none"/><circle cx="12" cy="12" r="1.6" fill="#000" stroke="none"/><circle cx="8.2" cy="15.8" r="1.6" fill="#000" stroke="none"/><circle cx="15.8" cy="15.8" r="1.6" fill="#000" stroke="none"/>`))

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

// sortMenu lets the keyboard choose which column sorts the collection's table, or flip its order.
func (a *app) sortMenu(coll *Collection, v *View) []menuItem {
	sorted := v.Sort
	if sorted == "" {
		sorted = "title"
	}
	var items []menuItem
	for _, col := range shownColumns(coll, v) {
		if col.field == "" {
			continue
		}
		field, label := col.field, msg(col.label)
		on := field == sorted
		it := menuItem{title: label, run: func() { a.sortBy(coll, v, field, on && !v.Desc) }}
		if on {
			if v.Desc {
				it.glyph = iconChevronDown
			} else {
				it.glyph = iconChevronUp
			}
		}
		items = append(items, it)
	}
	return items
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

// viewColumns is the columns a view shows: the ones it chose, or every one but the page above and the last change,
// which only widen the table and cut its titles short (#726); the columns menu turns them on.
func viewColumns(c *Collection, v *View) []string {
	if len(v.Columns) == 0 {
		return slices.DeleteFunc(allKeys(c), func(k string) bool { return k == "parent" || k == "modified" })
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

// collectionHead is the head of a collection's screen, as the PS3 headed a folder: its picture of glass, its name
// large and thin, blooming, and under it how many pages it holds and its description. It is one of the arrows' stops,
// over the rows, and it holds the collection's options, as the cross's △ did: Return, Space, the menu key, a click or
// a right click shows them (collScreenMenu); its name is changed in place.
func (a *app) collectionHead(c *ui.Context, pn *paneState, coll *Collection, v *View) {
	name := cmp.Or(pn.collName, collDisplayName(coll))
	head := ui.Row(c.Key("coll-head:"+coll.Dir)).FillWidth().Padding(10, 14).Gap(16).AlignItems(ui.Center).Radius(rad(12)).
		Focusable().FocusRing(false).Role(ui.RoleButton).Label(locales.CollectionOptions(name)).Cursor(ui.CursorPointer)
	xmbStop(c, head)
	lit := head.Hovered() || xmbShowsFocus(c, head)
	if lit {
		xmbLit(head).Radius(rad(12))
	}
	menu := func() []menuItem { return a.collScreenMenu(pn, coll, v) }
	a.contextOn(head, menu)
	if head.Clicked() || head.Focused() && (head.Shortcut(0, ui.KeyEnter) || head.Shortcut(0, ui.KeySpace) || head.Shortcut(0, ui.KeyContextMenu)) {
		r := head.LayoutBounds()
		a.showContext(r.X+r.W-260, r.Y+r.H+4, menu())
	}
	head.Children(func() {
		glassIcon(c, collGlyph(coll), collTint(c, coll), 52).Transition(collIconFly(coll.Dir))
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			if a.renaming == coll {
				a.renameField(c)
			} else {
				xmbBloom(ui.Text(c, name).FontSize(32).FontWeight(300).LetterSpacing(0.3).TextColor(crossInk).MaxLines(1)).Transition(collFly(coll.Dir))
			}
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ink := crossInk.Alpha(0.6)
				ui.Text(c, locales.CrossPageCount(len(coll.All()))).FontSize(13).TextColor(ink).NoWrap()
				if coll.Description != "" {
					ui.Text(c, "·").FontSize(13).TextColor(ink)
					ui.Text(c, coll.Description).FontSize(13).TextColor(ink).MaxLines(2).Shrink(1)
				}
			})
		})
		ui.Icon(c, iconMore).Width(20).Height(20).Shrink(0).TextColor(crossInk.Alpha(map[bool]float32{true: 0.95, false: 0.4}[lit]))
	})
}

// collScreenMenu is what a collection's head offers: a new page, choosing pages at once, the columns shown, and the
// collection's own options as the cross has them, but opening it, which it is.
func (a *app) collScreenMenu(pn *paneState, coll *Collection, v *View) []menuItem {
	out := []menuItem{
		{title: newPageLabel(coll), glyph: iconPlus, hint: "⌘N", run: func() { a.newPage(coll, nil) }},
		{title: map[bool]string{true: locales.ViewsDoneSelecting(), false: locales.ViewsSelect()}[pn.bulk.on], glyph: iconTask, run: func() {
			if pn.bulk.on {
				a.bulkClear(pn)
			} else {
				pn.bulk.on = true
			}
		}},
		a.into(locales.ViewsSort(), iconChevronDown, func() []menuItem { return a.sortMenu(coll, v) }),
		a.into(locales.CollectionColumns(), iconTable, func() []menuItem { return a.columnsMenu(coll, v) }),
	}
	for _, it := range a.collectionMenu(coll) {
		if it.title != "common_open" && it.title != newPageLabel(coll) {
			out = append(out, it)
		}
	}
	return out
}
