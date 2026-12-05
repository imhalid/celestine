package main

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	ryugo "github.com/imhalid/ryu-go"

	"github.com/imhalid/celestine/locales"
)

// A collection's pages as the PS3 listed what a folder held (#698): no box and no grid, a row for each page, its
// title in white and the rest fainter, the row the keys are on lit with the cross's bar of light and its title
// blooming. Over them the columns' names, a click on one sorting by it; under them what the view counts.
// Each row is a stop of the arrows (xmbNav): ↓ and ↑ go along them and on to the toolbar, ↵ opens the page (or
// chooses it while rows are chosen), and → goes into the row's values, which change where they are (#693): ← and →
// among them, ← from the first back to the row, ↑ and ↓ on to the rows around it. The columns keep the widths,
// order and hiding the view has; they are no longer dragged.

const (
	tablePageSize = 50  // the rows a page of the list shows
	tableTitleMin = 200 // the least the title's column is wide
	rowsGap       = 16  // the room between two columns
	pageRowH      = 46  // a row's height
)

// tableUI is a list's own state: the page of it shown.
type tableUI struct{ page int }

// tableOf is the state of coll's list in view v.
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

// colID is a column's name in the view's widths, order and hiding: its field, or its label for the parent's.
func colID(col column) string {
	if col.field != "" {
		return col.field
	}
	return col.label
}

// shownColumns are the columns of v as the view has them: the title first, then those in its order, then the rest,
// none it hides.
func shownColumns(coll *Collection, v *View) []column {
	all := tableColumns(coll, v)
	out := []column{all[0]}
	rest := slices.DeleteFunc(slices.Clone(all[1:]), func(col column) bool { return slices.Contains(v.Hidden, colID(col)) })
	for _, id := range v.Order {
		if i := slices.IndexFunc(rest, func(col column) bool { return colID(col) == id }); i >= 0 {
			out = append(out, rest[i])
			rest = slices.Delete(rest, i, i+1)
		}
	}
	return append(out, rest...)
}

// colWidth sizes el, a column's header or cell, as the view has the column: its own width, or what is left (the
// title's).
func colWidth(el ui.Element, v *View, col column) ui.Element {
	w := col.width
	if vw, ok := v.Widths[colID(col)]; ok && vw > 0 {
		w = vw
	}
	if w == 0 {
		return el.Grow(1).Basis(0).MinWidth(tableTitleMin)
	}
	el.Width(w).Shrink(0).MinWidth(0)
	if col.right {
		el.Justify(ui.End)
	}
	return el
}

// rowCellWant is the value of a row the keys go into, by its key ("tbl:" and the page's and property's), as it is
// built (cellFocus); "" for none.
var rowCellWant string

// cellFocus gives el, the control of a table's value of key, the focus when the keys went to it.
func cellFocus(el ui.Element, key string) {
	if rowCellWant != "" && rowCellWant == key {
		el.Focus()
		rowCellWant, xmbKeyed = "", true
	}
}

// rowsWidth is the least width of a list's rows: the columns, the title's least, the room between them and around
// them, and a chosen box. Where the screen is narrower, the list scrolls sideways.
func rowsWidth(v *View, cols []column, bulk bool) float32 {
	w := float32(28 + rowsGap*(len(cols)-1))
	for _, col := range cols {
		cw := col.width
		if vw, ok := v.Widths[colID(col)]; ok && vw > 0 {
			cw = vw
		}
		if cw == 0 {
			cw = tableTitleMin
		}
		w += cw
	}
	if bulk {
		w += 18 + rowsGap
	}
	return w
}

// tableView is the list of a collection's pages in view v.
func (a *app) tableView(c *ui.Context, pn *paneState, coll *Collection, v *View, pages []*Page) {
	now := a.clock()
	tu := a.tableOf(coll, v)
	cols := shownColumns(coll, v)
	pageCount := (len(pages) + tablePageSize - 1) / tablePageSize
	tu.page = max(0, min(tu.page, pageCount-1))
	from := tu.page * tablePageSize
	shown := pages[from:min(from+tablePageSize, len(pages))]

	// the rows, sideways in a box of their own where they are wider than the screen
	sc := ui.ScrollHorizontal(c.Key("rows-scroll:"+coll.Dir+"|"+v.ID)).FillWidth().ScrollbarAxes(true, false)
	// as wide as the screen has room for (as it was laid out last), wider where the columns need it
	room := ui.Local(sc, "room", func() float32 { return 0 })
	if w := sc.LayoutBounds().W; w != *room {
		*room = w
		c.Invalidate()
	}
	sc.Children(func() {
		ui.Column(c.Key("rows")).Width(max(rowsWidth(v, cols, pn.bulk.on), *room)).Role(ui.RoleTable).Label(locales.Pages()).Children(func() {
			a.rowsHead(c, pn, coll, v, cols, pages)
			xmbNavEntry()
			for _, p := range shown {
				a.pageRow(c, pn, v, cols, p, now)
			}
			if len(v.Calcs) > 0 { // what the view counts, under its columns
				ui.Row(c.Key("rows-foot")).FillWidth().Height(36).Padding(0, 14).Gap(rowsGap).AlignItems(ui.Center).Children(func() {
					if pn.bulk.on {
						ui.Box(c).Width(18).Shrink(0)
					}
					for _, col := range cols {
						cell := colWidth(ui.Row(c.Key("foot:"+colID(col))), v, col).AlignItems(ui.Center)
						cell.Children(func() {
							if calc := v.Calcs[colID(col)]; calc != "" {
								ui.Text(c, pagesCalc(calc, col, pages)).FontSize(12.5).TextColor(palFaint).NoWrap().FontFeatures("tnum")
							}
						})
					}
				})
			}
		})
	})
	if pageCount > 1 {
		ui.Row(c.Key("rows-pages")).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(14).Padding(14, 0, 0, 0).
			Role(ui.RoleGroup).Label(locales.ViewsPages()).Children(func() {
			if xmbButton(c.Key("rows-prev"), locales.ViewsPreviousPage(), ryugo.ButtonOptions{Icon: iconBack, IconOnly: true, Size: ryugo.Sm, Disabled: tu.page == 0}).Clicked() {
				tu.page--
			}
			ui.Text(c, strconv.Itoa(tu.page+1)+" / "+strconv.Itoa(pageCount)).FontSize(13.5).TextColor(crossInk).FontFeatures("tnum")
			if xmbButton(c.Key("rows-next"), locales.ViewsNextPage(), ryugo.ButtonOptions{Icon: iconChevron, IconOnly: true, Size: ryugo.Sm, Disabled: tu.page == pageCount-1}).Clicked() {
				tu.page++
			}
		})
	}
}

// rowsHead is the columns' names over the rows, faint, the one sorted by white with its way; a click sorts by a
// column, and again the other way.
func (a *app) rowsHead(c *ui.Context, pn *paneState, coll *Collection, v *View, cols []column, pages []*Page) {
	head := ui.Row(c.Key("rows-head")).FillWidth().Height(32).Padding(0, 14).Gap(rowsGap).AlignItems(ui.Center).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, lightLine(0.28), 0)
		})
	head.Children(func() {
		if pn.bulk.on { // all of them, or none
			all := len(pages) > 0 && len(a.bulkPages(pn, pages)) == len(pages)
			was := all
			xmbNavOff(func() { xmbCheck(c.Key("rows-all"), &all, "", false).Label(locales.ViewsSelectAll()).Shrink(0) })
			if all != was {
				for _, p := range pages {
					if all != pn.bulk.sel[p] {
						a.bulkToggle(pn, p)
					}
				}
			}
		}
		sorted := v.Sort
		if sorted == "" {
			sorted = "title"
		}
		for _, col := range cols {
			id := colID(col)
			cell := colWidth(ui.Row(c.Key("head:"+id)), v, col).AlignItems(ui.Center).Gap(4)
			on := col.field != "" && col.field == sorted
			cell.Children(func() {
				label := msg(col.label)
				ink := crossInk.Alpha(0.55)
				if col.field == "" { // not sorted by
					ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(ink).MaxLines(1)
					return
				}
				b := ui.ButtonBase(c.Key("sort:" + id)).Label(label).Row().AlignItems(ui.Center).Gap(4).MinWidth(0).
					Cursor(ui.CursorPointer).FocusRing(false)
				if on || b.Hovered() || xmbShowsFocus(b) {
					ink = crossInk
				}
				b.Children(func() {
					tx := ui.Text(c, label).FontSize(12.5).FontWeight(map[bool]int{true: 600, false: 500}[on]).TextColor(ink).MaxLines(1)
					if on {
						xmbBloom(tx)
						glyph := iconChevronUp
						if v.Desc {
							glyph = iconChevronDown
						}
						ui.Icon(c, glyph).Width(12).Height(12).TextColor(crossInk)
					}
				})
				if b.Clicked() {
					a.sortBy(coll, v, col.field, on && !v.Desc)
				}
			})
		}
	})
}

// sortBy sorts view v of coll by the field, the other way when desc, and saves it.
func (a *app) sortBy(coll *Collection, v *View, field string, desc bool) {
	v.Sort, v.Desc = field, desc
	if err := coll.Save(); err != nil {
		a.fail(err)
	}
}

// pageRow is the row of page p: a stop of the arrows, lit while the keys are on it, opening the page
// as it is chosen (choosing it while rows are chosen), its values changed where they are.
func (a *app) pageRow(c *ui.Context, pn *paneState, v *View, cols []column, p *Page, now time.Time) {
	// a row of its own rather than a button, whose values are its children for the keys and assistive technology
	row := ui.Row(c.Key("row:"+p.Dir)).Focusable().Role(ui.RoleRow).Label(p.Title).FillWidth().Height(pageRowH).
		Padding(0, 14).Gap(rowsGap).AlignItems(ui.Center).Radius(rad(6)).Cursor(ui.CursorPointer).FocusRing(false)
	if pn.bulk.on {
		row.Checked(pn.bulk.sel[p])
	}
	stop := xmbStop(c, row)
	if pn.bulk.toRows { // the choosing started from its button, gone now: the keys to the first row
		pn.bulk.toRows = false
		row.Focus()
	}
	lit := row.FocusWithin()                 // one row is lit, as on the PS3: the pointer only brightens the one under it
	xmbFocusLit(c, "rows", row, lit, rad(6)) // the bar of light glides from a row to the next
	if !lit {
		if row.Hovered() {
			row.Background(ui.RGBA(255, 255, 255, 0.05))
		}
		row.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, lightLine(0.08), 0)
		})
	}
	a.contextOn(row, func() []menuItem { return a.pageMenu(p, false) })
	// the question ⌫ asked of it, let be as the keys leave it
	askKey := "row:" + p.Dir
	if a.trashAsk == askKey && !row.FocusWithin() {
		a.trashAsk = ""
	}
	asking := a.trashAsk == askKey
	// the values the keys can go into, in their order
	var keys []string
	for _, col := range cols {
		if col.prop != nil && inTableEdit(col.prop.Type) && !pn.bulk.on {
			keys = append(keys, "tbl:"+p.Dir+"|"+col.prop.ID)
		}
	}
	if len(keys) > 0 && row.Shortcut(0, ui.KeyRight) {
		rowCellWant = keys[0]
		c.Invalidate()
	}
	row.Children(func() {
		if pn.bulk.on { // its box, ticked when chosen
			box := ui.Box(c.Key("mark")).Size(18, 18).Shrink(0).Radius(rad(4)).Center()
			if pn.bulk.sel[p] {
				box.Background(crossInk).Shadow(0, 0, 10, 0, ui.RGBA(255, 255, 255, 0.5)).Children(func() {
					ui.Icon(c, iconCheck).Width(14).Height(14).TextColor(ui.RGB(10, 14, 28))
				})
			} else {
				xmbWell(box, false, false)
			}
		}
		for i, col := range cols {
			cell := colWidth(ui.Row(c.Key("cell:"+colID(col))), v, col).Role(ui.RoleCell).AlignItems(ui.Center)
			if i == 0 {
				cell.Gap(14) // the title, and the question ⌫ asks beside it
			}
			cell.Children(func() {
				if i == 0 {
					tx := ui.Text(c, p.Title).FontSize(16).FontWeight(560).TextColor(crossInk).MaxLines(1).MinWidth(0).Shrink(1)
					if lit {
						xmbBloom(tx)
					}
					if asking {
						trashAskLabel(c, 13.5)
					}
					return
				}
				a.rowValue(c, pn, p, col, now, keys, stop)
			})
		}
	})
	// ⇧↵ on the row itself opens its menu under it, as a right click does where it is: the keys reach what the pointer
	// does, a pad having no pointer (#698)
	menuKey := row.Focused() && row.Shortcut(ui.Shift, ui.KeyEnter)
	if menuKey {
		b := row.LayoutBounds()
		a.showContext(b.X+14, b.Y+b.H, a.pageMenu(p, false))
	}
	// ⌫ on the row itself trashes it, or the pages chosen, asking first (#703)
	if row.Focused() && !menuKey && (row.Shortcut(0, ui.KeyBackspace) || row.Shortcut(0, ui.KeyDelete)) {
		a.askTrash(askKey, func() {
			var chosen []*Page
			for q := range pn.bulk.sel {
				chosen = append(chosen, q)
			}
			switch {
			case pn.bulk.on && len(chosen) > 0:
				a.bulkTrash(pn, chosen)
			case a.journalDay(p):
				a.say(toastWarn, locales.JournalDayCannotBeTrashed())
			default:
				a.trashPage(p)
			}
		})
	}
	// ↵ or Space on the row itself, not on a value of it
	chosen := row.Focused() && !menuKey && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace))
	if row.Clicked() || chosen {
		if pn.bulk.on {
			a.bulkToggle(pn, p)
		} else {
			a.openIn(pn, p)
		}
	}
}

// rowValue is a row's value of col: changed where it is for the kinds a cell edits (keys are those of the row, stop
// the row's place among the arrows' stops), else its words, faint, or its badges.
func (a *app) rowValue(c *ui.Context, pn *paneState, p *Page, col column, now time.Time, keys []string, stop int) {
	pr := col.prop
	switch {
	case pr != nil && inTableEdit(pr.Type) && !pn.bulk.on:
		key := "tbl:" + p.Dir + "|" + pr.ID
		box := ui.Row(c.Key("edit:" + key)).Grow(1).MinWidth(0).AlignItems(ui.Center)
		at := slices.Index(keys, key)
		move := func(to int) { // to another value of the row, or back to the row (-1)
			if to < 0 || to >= len(keys) {
				xmbNavTo(c, stop)
				return
			}
			rowCellWant = keys[to]
			c.Invalidate()
		}
		typed := pr.Type != PropChoice && pr.Type != PropDate && !IsList(pr.Type)
		switch { // ↑ and ↓ are the row's, which has them while its values have the focus; a box typed into keeps ← and →
		case typed:
		case box.Shortcut(0, ui.KeyRight):
			move(min(at+1, len(keys)-1))
		case box.Shortcut(0, ui.KeyLeft):
			move(at - 1)
		}
		box.Children(func() { xmbNavOff(func() { a.propValue(c, p, pr, key, true) }) })
	case pr != nil && pr.Type == PropChoice:
		if val := p.Value(pr); val != "" {
			xmbBadge(c, val, choiceInk(c, val))
		}
	case pr != nil && IsList(pr.Type):
		ui.Row(c).Gap(4).AlignItems(ui.Center).Clip().Children(func() {
			for _, tag := range SplitTags(p.Value(pr)) {
				xmbBadge(c.Key(tag), tag, crossInk)
			}
		})
	default:
		text := col.cell(p, now)
		if pr != nil {
			text = a.propLabel(p, pr)
		}
		tx := ui.Text(c, text).FontSize(13.5).TextColor(crossInk.Alpha(0.6)).MaxLines(1)
		if col.right {
			tx.FontFeatures("tnum")
		}
	}
}
