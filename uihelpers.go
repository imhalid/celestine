package main

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Shared UI and text helpers used across screens.

func tick(on bool) string {
	if on {
		return "✓"
	}
	return ""
}

func choiceBar(c *ui.Context, key, label string, ids, names []string, cur *string) {
	sel := 0
	for i, id := range ids {
		if id == *cur {
			sel = i
		}
	}
	was := sel
	ryugo.Segmented(c.Key(key), &sel, names, ryugo.SegmentedOptions{Label: label})
	if sel != was {
		*cur = ids[sel]
	}
}

func deleteRange(doc *richtext.Document, s, e int) {
	t := doc.Text()
	doc.Edit(func(ed *richtext.Edit) {
		switch {
		case e < t.Len():
			ed.Replace(s, e+1, richtext.Text{})
			ed.Select(s, s)
		case s > 0:
			ed.Replace(s-1, e, richtext.Text{})
			ed.Select(s-1, s-1)
		default:
			ed.Replace(s, e, richtext.Text{})
			ed.FormatParagraphs(0, 0, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{} })
			ed.Select(0, 0)
		}
	})
}

func replaceKeepIDs(t richtext.Text, s, e int, with richtext.Text) richtext.Text {
	ps, _ := t.ParagraphRange(s)
	r := t.Replace(s, e, with)
	for off, p := range with.Paragraphs() {
		if p.Style.ID == "" || off == 0 && ps != s {
			continue
		}
		id := p.Style.ID
		r = r.FormatParagraphs(s+off, s+off, func(st *richtext.ParagraphStyle) { st.ID = id })
	}
	return r
}

func (a *app) tabText() string {
	if n := a.settings.TabSpaces; n >= 1 && n <= 8 {
		return strings.Repeat(" ", n)
	}
	return "\t"
}

func (a *app) paraIndex(pn *paneState, t richtext.Text, ps int) int {
	pt := a.paraTableOf(pn, t)
	i, _ := slices.BinarySearch(pt.start, ps)
	return i
}

func (a *app) textPointer(_ *paneState, ed ui.Element) (x, y float32, over bool) {
	return ed.PointerPosition()
}

func (a *app) pageAt(dir string) *Page {
	for _, c := range a.lib.Collections {
		for _, p := range c.All() {
			if p.Dir == dir {
				return p
			}
		}
	}
	return nil
}

func historyOf(p *Page) (Historian, bool) {
	h, ok := p.FS().(Historian)
	return h, ok
}

// openSettingsAt shows section tab of the settings on the cross, its folder open, or the account's screen for the
// sync's.
func (a *app) openSettingsAt(tab int) {
	if tab == tabSync {
		a.openAccount()
		return
	}
	pn := a.pane()
	pn.settingsTab = tab
	a.crossShow(pn, "settings")
	if pn.crossRows == nil {
		pn.crossRows = map[string]int{}
	}
	pn.crossRows["settings"] = tab
	pn.crossFolders = []string{"settings:" + settingsSections[tab].name}
}

func (a *app) commandByTitle(title string) *palItem {
	all := a.commands()
	for i := range all {
		if (all[i].title == title || all[i].id == title) && all[i].off == "" {
			return &all[i]
		}
	}
	best, score := -1, -1
	for i := range all {
		if all[i].off != "" {
			continue
		}
		if s := match(title, all[i].title); s > score && foldText(all[i].title) != "" {
			best, score = i, s
		}
	}
	if best >= 0 {
		return &all[best]
	}
	return nil
}

func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" {
		return 0, false
	}
	if strings.Contains(s, ",") {
		if strings.Contains(s, ".") {
			s = strings.ReplaceAll(s, ".", "")
		}
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func formatNumber(v float64) string {
	v = math.Round(v*100) / 100
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func calcName(k string) string {
	switch k {
	case "sum":
		return locales.TablesCalcSum()
	case "avg":
		return locales.TablesCalcAvg()
	case "count":
		return locales.TablesCalcCount()
	case "min":
		return locales.TablesCalcMin()
	case "max":
		return locales.TablesCalcMax()
	}
	return locales.TablesCalcNone()
}

func (a *app) overlayHere(_ bool) bool { return true }
