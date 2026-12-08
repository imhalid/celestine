package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Bulk actions: in a collection's list and table, "Seç" turns the rows into
// ones to be chosen (a click marks, not opens), and a bar over them does the
// same to all the chosen: a tag, a move to another collection, a value of a
// choice, the trash.

type bulkState struct {
	on      bool
	sel     map[*Page]bool
	tagging bool   // the field for a tag is open
	tag     string // what is typed in it
	focus   bool
	toRows  bool // the keys go to the first row, as the choosing starts from its button
}

func (a *app) bulkClear(pn *paneState) { pn.bulk = bulkState{} }

func (a *app) bulkToggle(pn *paneState, p *Page) {
	if pn.bulk.sel == nil {
		pn.bulk.sel = map[*Page]bool{}
	}
	if pn.bulk.sel[p] {
		delete(pn.bulk.sel, p)
	} else {
		pn.bulk.sel[p] = true
	}
}

// bulkPages are the chosen pages among pages, in their order.
func (a *app) bulkPages(pn *paneState, pages []*Page) []*Page {
	var out []*Page
	for _, p := range pages {
		if pn.bulk.sel[p] {
			out = append(out, p)
		}
	}
	return out
}

// bulkMark is the box at the start of a row that shows whether it is chosen.
func (a *app) bulkMark(c *ui.Context, pn *paneState, p *Page) {
	if !pn.bulk.on {
		return
	}
	on := pn.bulk.sel[p]
	box := xmbCheck(c.Key("mark"), &on, "", false).Shrink(0).Margin(0, 10, 0, 0)
	if box.Clicked() {
		a.bulkToggle(pn, p)
	}
}

// bulkRowClicked says a click on the row of p: when rows are being chosen it
// marks the page, and reports true, so that the page is not opened.
func (a *app) bulkRowClicked(pn *paneState, p *Page, clicked bool) bool {
	if !pn.bulk.on || !clicked {
		return false
	}
	a.bulkToggle(pn, p)
	return true
}

// bulkStart is the button over the rows that turns them into ones to be chosen (#703): in sight, and a stop of the
// arrows between the head and the rows, as a gamepad reaches nothing in a menu it does not know of.
func (a *app) bulkStart(c *ui.Context, pn *paneState, pages []*Page) {
	if pn.bulk.on || len(pages) == 0 {
		return
	}
	ui.Row(c.Key("bulk-start")).FillWidth().Justify(ui.End).Padding(0, 14).Children(func() {
		if xmbButton(c.Key("bulk-select"), locales.ViewsSelect(), ryugo.ButtonOptions{Icon: iconTask, Size: ryugo.Sm}).Clicked() {
			pn.bulk.on, pn.bulk.toRows = true, true
		}
	})
}

// bulkBar is the bar over the rows while they are being chosen.
func (a *app) bulkBar(c *ui.Context, pn *paneState, coll *Collection, pages []*Page) {
	if !pn.bulk.on {
		return
	}
	cl := ryugo.From(c).Colors
	chosen := a.bulkPages(pn, pages)
	bar := ui.Row(c.Key("bulk-bar")).FillWidth().Gap(8).Padding(6, 10).Radius(rad(12)).AlignItems(ui.Center).Wrap().
		Background(ui.RGBA(255, 255, 255, 0.06)).Border(1, ui.RGBA(255, 255, 255, 0.16)).Transition(findDrop)
	if a.onWave() {
		bar.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X + 12, Y: r.Y, W: max(0, r.W-24), H: 1}, lightLine(0.38), 0)
		})
	}
	bar.Children(func() { // the PS3's glass (#698)
		if len(chosen) > 0 { // how many are chosen; with none, the rows ask for nothing to be said (#726)
			ui.Text(c, locales.BulkSelectedCount(len(chosen))).FontSize(13).FontWeight(650).TextColor(cl.Text).Padding(0, 6)
		}
		if xmbButton(c.Key("bulk-all"), locales.CommonSelectAll(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
			for _, p := range pages {
				if pn.bulk.sel == nil {
					pn.bulk.sel = map[*Page]bool{}
				}
				pn.bulk.sel[p] = true
			}
		}
		ui.Spacer(c)
		off := len(chosen) == 0
		if pn.bulk.tagging {
			in := a.fieldMenu(xmbInput(c.Key("bulk-tag"), &pn.bulk.tag, ryugo.InputOptions{Label: locales.BulkTag(), Placeholder: locales.BulkTagPlaceholder(), PrefixIcon: iconTag, Size: ryugo.Sm}), &pn.bulk.tag, fieldOpts{oneLine: true}).Width(150)
			if pn.bulk.focus {
				in.Focus()
				pn.bulk.focus = false
			}
			if in.Submitted() || xmbButton(c.Key("bulk-tag-ok"), locales.CommonAdd(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
				a.bulkAddTag(chosen, pn.bulk.tag)
				pn.bulk.tagging, pn.bulk.tag = false, ""
			}
		} else if xmbButton(c.Key("bulk-tagb"), locales.BulkAddTag(), ryugo.ButtonOptions{Icon: iconTag, Size: ryugo.Sm, Disabled: off}).Clicked() {
			pn.bulk.tagging, pn.bulk.focus = true, true
		}
		if mv := xmbButton(c.Key("bulk-move"), locales.BlocksMove(), ryugo.ButtonOptions{Icon: iconMoveDown, Size: ryugo.Sm, Disabled: off}); mv.Clicked() {
			r := mv.LayoutBounds() // the collections under the button, where the keys or the pointer are
			a.showContext(r.X, r.Y+r.H+4, a.bulkMoveMenu(pn, chosen))
		}
		if choices := a.bulkChoices(coll, chosen); len(choices) > 0 {
			if pr := xmbButton(c.Key("bulk-prop"), locales.BlocksSetProperty(), ryugo.ButtonOptions{Icon: iconSettings, Size: ryugo.Sm, Disabled: off}); pr.Clicked() {
				r := pr.LayoutBounds()
				a.showContext(r.X, r.Y+r.H+4, choices)
			}
		}
		if xmbButton(c.Key("bulk-trash"), locales.BlocksThrowAway(), ryugo.ButtonOptions{Icon: iconTrash, Color: cl.Up, Variant: ryugo.Soft, Size: ryugo.Sm, Disabled: off}).Clicked() {
			a.bulkTrash(pn, chosen)
		}
		if xmbButton(c.Key("bulk-done"), locales.BulkDone(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
			a.bulkClear(pn)
		}
	})
}

// bulkAddTag puts #tag at the end of each page that does not have it.
func (a *app) bulkAddTag(pages []*Page, tag string) {
	tag = strings.TrimPrefix(strings.TrimSpace(tag), "#")
	if tag == "" || !tagQuery.MatchString(tag) || !tagWord.MatchString(" #"+tag) {
		a.say(toastWarn, locales.ATagStartsWithALetter())
		return
	}
	n := 0
	for _, p := range pages {
		if p == a.pane().page {
			a.flush()
		}
		text, err := p.Text()
		if err != nil {
			continue
		}
		have := false
		for _, t := range tagsOf(text) {
			have = have || tagKey(t) == tagKey(tag)
		}
		if have {
			continue
		}
		body, err := p.Body()
		if err == nil {
			err = bodyReadable(body) // appendLine would make the page of the tag line alone (#143)
		}
		if err != nil {
			a.fail(err)
			continue
		}
		if err := p.Save(appendLine(body, "#"+tag)); err != nil {
			a.fail(err)
			continue
		}
		a.takeOutside(p)
		n++
	}
	a.linksStale()
	a.say(toastOK, locales.BulkTagAdded(n, tag))
}

// bulkMoveMenu lists the collections the pages can go to: not the one they are in.
func (a *app) bulkMoveMenu(pn *paneState, pages []*Page) []menuItem {
	var out []menuItem
	for _, co := range a.lib.Collections {
		co := co
		if co.Journal || co == pn.coll {
			continue
		}
		out = append(out, menuItem{title: collDisplayName(co), glyph: collGlyph(co), run: func() { a.later(func() { a.bulkMove(pn, pages, co) }) }})
	}
	return out
}

// bulkMove puts the pages at the end of the top of collection to.
func (a *app) bulkMove(pn *paneState, pages []*Page, to *Collection) {
	n := 0
	for _, p := range pages {
		if p == a.pane().page {
			a.flush()
		}
		if p.Coll == to && p.Parent == nil {
			continue
		}
		if err := a.lib.MovePage(p, to, nil, len(to.Pages)); err != nil {
			a.fail(err)
			continue
		}
		n++
	}
	a.linksStale()
	a.bulkClear(pn)
	a.say(toastOK, locales.BulkMovedTo(n, to.Name))
}

// bulkChoices are the values of the collection's choices, as lines to give
// them to the pages.
func (a *app) bulkChoices(coll *Collection, pages []*Page) []menuItem {
	var out []menuItem
	for i := range coll.Properties {
		pr := &coll.Properties[i]
		if pr.Type != PropChoice {
			continue
		}
		for _, o := range pr.Options {
			id, o, name := pr.ID, o, pr.Name
			out = append(out, menuItem{title: name + ": " + o, glyph: iconSettings, run: func() {
				for _, p := range pages {
					if p.Coll == coll {
						a.setValue(p, id, o)
					}
				}
			}})
		}
	}
	return out
}

// bulkTrash moves the pages to the trash.
func (a *app) bulkTrash(pn *paneState, pages []*Page) {
	a.flush() // what is written is saved before the pages go: not after, into a folder that is not there
	n := 0
	for _, p := range pages {
		if a.journalDay(p) { // a day of the journal stays (#631)
			continue
		}
		if _, err := a.lib.TrashPage(p); err == nil {
			n++
			a.dropFromView(func(q *Page) bool { return pageUnder(q, p) }, func(*Collection) bool { return false })
			if ap := a.pane(); pageUnder(ap.page, p) {
				ap.page, ap.doc = nil, nil
			}
		}
	}
	a.linksStale()
	a.bulkClear(pn)
	a.say(toastOK, locales.BulkMovedToTrash(n))
}
