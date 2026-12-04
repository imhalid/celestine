package main

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The single unified Calendar, shown only in the Journal.
// It aggregates every item added across the entire library:
// journal day pages on their journal day, pages from all other
// collections on the day they were created, and any page on each day
// a date property of it names (#691). Pills over the grid show the
// pages of one collection alone.

// pageDate returns the local calendar day page p belongs to.
func pageDate(p *Page) (time.Time, bool) {
	if p.Coll != nil && p.Coll.Journal {
		return dayOf(p), true
	}
	d := p.Created.Local()
	if d.IsZero() {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local), true
}

const (
	calGap = 4
	calRow = 84 // a day cell's height
)

// calSpring animates the open day card expanding out of its cell.
var calSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.08}}

// calendarState is the journal calendar's state: the month shown, the day whose card is open and the one opening
// next, where the grid was laid out (#694), and the collection whose pages alone are shown (#691).
type calendarState struct {
	calDay    time.Time
	calOpen   bool
	calNext   time.Time
	calGrid   ui.Rect
	calMonth  time.Time
	calFilter string // the folder of the collection shown alone; "" all of them
	// calKeys is the day the arrows went to, which takes the focus as it is built (zero for none), and calStop the
	// arrows' stop of the grid (xmbNav), its day today's or the month's first: ↑ from its first week goes on to the
	// stop before it
	calKeys time.Time
	calStop int
}

// calEntry is a page on a day of the calendar: on its own day (a journal's day, or the day it was made), on the
// day its date properties name, or both.
type calEntry struct {
	p     *Page
	own   bool     // the day is its own
	props []string // the names of its date properties that name the day
}

// calKept caches pages grouped by day across the library.
type calKept struct {
	search, filter string
	lib            libKey
	days           map[string][]calEntry
}

// calendarDays groups the pages given by day, journal entries first then by creation time: each on its own day, and
// on the day each of its date properties names. The pages of collection filter alone, when it is one's folder.
func (a *app) calendarDays(pages []*Page, search, filter string) map[string][]calEntry {
	d := &a.calDays
	if k := a.libKeyNow(); d.days != nil && d.search == search && d.filter == filter && d.lib == k {
		return d.days
	}
	byDay := map[string][]calEntry{}
	add := func(day time.Time, p *Page, prop string) {
		k := day.Format("2006-01-02")
		list := byDay[k]
		i := slices.IndexFunc(list, func(e calEntry) bool { return e.p == p })
		if i < 0 {
			list, i = append(list, calEntry{p: p}), len(list)
		}
		if prop == "" {
			list[i].own = true
		} else if !slices.Contains(list[i].props, prop) {
			list[i].props = append(list[i].props, prop)
		}
		byDay[k] = list
	}
	for _, p := range pages {
		if filter != "" && (p.Coll == nil || p.Coll.Dir != filter) {
			continue
		}
		if t, ok := pageDate(p); ok {
			add(t, p, "")
		}
		for _, pr := range p.Properties() {
			if pr.Type != PropDate {
				continue
			}
			if t, err := time.ParseInLocation("2006-01-02", p.Value(pr), time.Local); err == nil {
				add(t, p, pr.Name)
			}
		}
	}
	for _, l := range byDay {
		sort.SliceStable(l, func(i, j int) bool {
			ji := l[i].p.Coll != nil && l[i].p.Coll.Journal
			jj := l[j].p.Coll != nil && l[j].p.Coll.Journal
			if ji != jj {
				return ji
			}
			return l[i].p.Created.Before(l[j].p.Created)
		})
	}
	*d = calKept{search, filter, a.libKeyNow(), byDay}
	return byDay
}

// calendarFilters are the pills over the grid: All, the journal and each other collection, the one shown pressed. A
// pill pressed again shows all of them. With no collection but the journal there is nothing to choose.
func (a *app) calendarFilters(c *ui.Context, pn *calendarState, journal *Collection) {
	if len(a.lib.Collections) < 2 {
		if pn.calFilter != "" {
			pn.calFilter = ""
			pn.calOpen, pn.calNext = false, time.Time{}
		}
		return
	}
	if pn.calFilter != "" && !slices.ContainsFunc(a.lib.Collections, func(c *Collection) bool { return c.Dir == pn.calFilter }) {
		pn.calFilter = "" // the one shown is gone
		pn.calOpen, pn.calNext = false, time.Time{}
	}
	ui.Row(c.Key("cal-filters")).FillWidth().Gap(4).Wrap().Role(ui.RoleToolbar).Label(locales.CalendarFilters()).Children(func() {
		pill := func(dir, label string, glyph *ui.SVG) {
			on := pn.calFilter == dir
			if xmbButton(c.Key("cal-f:"+dir), label, ryugo.ButtonOptions{Icon: glyph, Size: ryugo.Sm, Variant: map[bool]ryugo.Variant{true: ryugo.Solid, false: ryugo.Soft}[on]}).Clicked() {
				on = !on
			}
			switch {
			case on && pn.calFilter != dir:
				pn.calFilter = dir
				pn.calOpen, pn.calNext = false, time.Time{}
			case !on && pn.calFilter == dir:
				pn.calFilter = ""
				pn.calOpen, pn.calNext = false, time.Time{}
			}
		}
		pill("", locales.CalendarAll(), nil)
		pill(journal.Dir, collDisplayName(journal), collGlyph(journal))
		for _, co := range a.lib.Collections {
			if co != journal && !co.Journal {
				pill(co.Dir, collDisplayName(co), collGlyph(co))
			}
		}
	})
}

func (a *app) calendarView(c *ui.Context, pn *paneState, coll *Collection, pages []*Page) {
	cl := ryugo.From(c).Colors
	now := a.clock()
	if pn.calMonth.IsZero() {
		pn.calMonth = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	}
	month := pn.calMonth
	offset := weekIndex(month)
	start := month.AddDate(0, 0, -offset)
	days := month.AddDate(0, 1, -1).Day()
	weeks := (offset + days + 6) / 7
	if (pn.calOpen || !pn.calNext.IsZero()) && c.Shortcut(0, ui.KeyEscape) {
		pn.calOpen, pn.calNext = false, time.Time{}
	}
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, monthYear(month, false)).FontSize(20).FontWeight(680)
			ui.Spacer(c)
			if a.iconButton(c, iconBack, locales.CommonPreviousMonth()) {
				pn.calMonth, pn.calOpen, pn.calNext = month.AddDate(0, -1, 0), false, time.Time{}
			}
			if xmbButton(c.Key("cal-today"), locales.CommonToday(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				pn.calMonth, pn.calOpen, pn.calNext = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local), false, time.Time{}
			}
			if a.iconButton(c, iconChevron, locales.CommonNextMonth()) {
				pn.calMonth, pn.calOpen, pn.calNext = month.AddDate(0, 1, 0), false, time.Time{}
			}
		})
		a.calendarFilters(c, &pn.calendarState, coll)
		byDay := a.calendarDays(pages, strings.TrimSpace(pn.search), pn.calFilter)
		daysShown := pn.calFilter == "" || pn.calFilter == coll.Dir // the journal's own days are among those shown
		ui.Row(c).FillWidth().Gap(calGap).Children(func() {
			for _, d := range weekdayHeads(false) {
				ui.Text(c.Key("wd:"+d), d).FontSize(11.5).FontWeight(650).TextColor(cl.Muted).Grow(1).Basis(0).Padding(0, 8, 6, 8)
			}
		})
		grid := ui.Column(c.Key("cal-grid")).FillWidth().Gap(calGap)
		prog := grid.AnimateTo("open", map[bool]float32{true: 1, false: 0}[pn.calOpen], calSpring)
		if !pn.calNext.IsZero() && !pn.calOpen && prog < 0.2 {
			pn.calDay, pn.calOpen, pn.calNext = pn.calNext, true, time.Time{}
		}
		gb := grid.LayoutBounds()
		colW := (gb.W - 6*calGap) / 7
		openCols := float32(2)
		if colW < 110 {
			openCols = 3
		}
		openRows := min(3, weeks)
		oc, orow := int(pn.calDay.Sub(start).Hours()/24+0.5)%7, int(pn.calDay.Sub(start).Hours()/24+0.5)/7
		c0 := min(oc, 7-int(openCols))
		r0 := min(orow, weeks-openRows)
		cardTo := ui.Rect{X: gb.X + float32(c0)*(colW+calGap), Y: gb.Y + float32(r0)*(calRow+calGap),
			W: openCols*colW + (openCols-1)*calGap, H: float32(openRows)*calRow + float32(openRows-1)*calGap}
		cardFrom := ui.Rect{X: gb.X + float32(oc)*(colW+calGap), Y: gb.Y + float32(orow)*(calRow+calGap), W: colW, H: calRow}
		grid.Children(func() { // pn.calStop is the last frame's for the days built before the grid's stop
			for w := 0; w < weeks; w++ {
				ui.Row(c.Key("week:" + start.AddDate(0, 0, 7*w).Format("2006-01-02"))).FillWidth().Gap(calGap).Children(func() {
					for i := 0; i < 7; i++ {
						d := start.AddDate(0, 0, 7*w+i)
						a.calendarDay(c, &pn.calendarState, d, month, now, byDay, daysShown, w, i, prog, [2]int{r0, c0}, [2]int{openRows, int(openCols)})
					}
				})
			}
		})
		pn.calGrid = gb
		if prog > 0.002 && gb.W > 0 && !pn.calDay.IsZero() {
			a.calendarCard(c, pn, pn.calDay, byDay[pn.calDay.Format("2006-01-02")], now, daysShown, cardFrom, cardTo, prog)
		}
	})
}

// hasJournalPage reports whether the journal's page of the day is among its entries.
func hasJournalPage(list []calEntry) bool {
	return slices.ContainsFunc(list, func(e calEntry) bool { return e.own && e.p.Coll != nil && e.p.Coll.Journal })
}

// canMakeJournalToday reports whether day d is today and has no journal page yet; daysShown is false while the
// pills show another collection alone, whose entries say nothing of the journal's.
func canMakeJournalToday(d, now time.Time, list []calEntry, daysShown bool) bool {
	return daysShown && sameDay(d, now) && !hasJournalPage(list)
}

// calendarDay renders one day cell with colored dots for every library item on that day: filled for a page on its
// own day, a ring for one a date property of it puts there.
func (a *app) calendarDay(c *ui.Context, pn *calendarState, d, month, now time.Time, byDay map[string][]calEntry, daysShown bool, row, col int, prog float32, at, size [2]int) {
	cl := ryugo.From(c).Colors
	key := d.Format("2006-01-02")
	list := byDay[key]
	today := sameDay(d, now)
	inMonth := d.Month() == month.Month()
	canMake := canMakeJournalToday(d, now, list, daysShown)
	cell := ui.Column(c.Key("day:"+key)).Focusable().Grow(1).Basis(0).MinWidth(0).Height(calRow).Padding(8).Gap(6).Radius(rad(10)).Border(1, cl.Hairline).
		Label(locales.CalendarDayLabel(key)).Role(ui.RoleButton).Cursor(ui.CursorPointer).FocusRing(false)
	// the keys: the grid is one of the arrows' stops (xmbNav), its day today's or the month's first; ← and → go a day,
	// ↑ and ↓ a week, into the months around it; ↑ from the first week goes on to the stop before the grid
	if sameDay(d, now) && inMonth || d.Day() == 1 && inMonth && !(now.Month() == month.Month() && now.Year() == month.Year()) {
		pn.calStop = xmbStopKeys(cell)
	}
	if !pn.calKeys.IsZero() && sameDay(pn.calKeys, d) {
		cell.Focus()
		pn.calKeys, xmbKeyed = time.Time{}, true
	}
	pressed := false
	if cell.Focused() {
		step := 0
		switch {
		case cell.Shortcut(0, ui.KeyLeft):
			step = -1
		case cell.Shortcut(0, ui.KeyRight):
			step = 1
		case cell.Shortcut(0, ui.KeyUp):
			step = -7
		case cell.Shortcut(0, ui.KeyDown):
			step = 7
		case cell.Shortcut(0, ui.KeyEnter), cell.Shortcut(0, ui.KeySpace):
			pressed = true
		}
		switch to := d.AddDate(0, 0, step); {
		case step == -7 && row == 0 && pn.calStop >= 0:
			xmbNavMove(pn.calStop, -1)
			c.Invalidate()
		case step != 0:
			pn.calKeys = to
			if to.Month() != month.Month() || to.Year() != month.Year() {
				pn.calMonth, pn.calOpen, pn.calNext = time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.Local), false, time.Time{}
			}
			c.Invalidate()
		}
	}
	lit := (cell.Hovered() || xmbShowsFocus(cell)) && prog < 0.5
	switch {
	case a.onWave(): // the PS3's glass: today edged with light, the day the pointer or the keys are on lit (#698)
		switch {
		case lit:
			cell.Background(ui.RGBA(255, 255, 255, 0.16)).Border(1, crossInk.Alpha(0.75)).Shadow(0, 0, 14, 0, crossBloom(1, 0.35))
		case today:
			cell.Background(ui.RGBA(255, 255, 255, 0.1)).Border(1, crossInk.Alpha(0.55))
		case !inMonth:
			cell.Background(ui.RGBA(255, 255, 255, 0.015)).Border(1, ui.RGBA(255, 255, 255, 0.05))
		default:
			cell.Background(ui.RGBA(255, 255, 255, 0.045)).Border(1, ui.RGBA(255, 255, 255, 0.1))
		}
	case today:
		cell.Background(ryugo.Mix(cl.Card, cl.Accent, 0.09)).Border(1, cl.Accent.Alpha(0.6))
	case !inMonth:
		cell.Background(cl.Card.Alpha(0.35))
	default:
		cell.Background(cl.Card)
	}
	if lit && !a.onWave() {
		cell.Background(cl.Fill)
	}
	inCard := row >= at[0] && row < at[0]+size[0] && col >= at[1] && col < at[1]+size[1]
	if !pn.calDay.IsZero() && inCard {
		cell.Opacity(1 - prog)
	}
	if !pn.calDay.IsZero() && !inCard {
		cr, cc := float32(at[0])+float32(size[0]-1)/2, float32(at[1])+float32(size[1]-1)/2
		dx, dy := float32(col)-cc, float32(row)-cr
		cell.Translate(sign(dx)*14*prog, sign(dy)*10*prog).Opacity(1 - 0.6*prog)
	}
	cell.Children(func() {
		numCol := cl.Text2
		if !inMonth {
			numCol = cl.Muted.Alpha(0.6)
		}
		if today {
			numCol = map[bool]ui.Color{true: crossInk, false: cl.Accent}[a.onWave()]
		}
		num := ui.Text(c, pad(d.Day(), 0)).FontSize(12.5).FontWeight(map[bool]int{true: 700, false: 560}[today]).TextColor(numCol)
		if today && a.onWave() {
			xmbBloom(num)
		}
		if len(list) > 0 {
			ui.Row(c).Wrap().Gap(3).Children(func() {
				for i, e := range list {
					if i == 12 {
						ui.Text(c, "+").FontSize(10).TextColor(cl.Muted)
						break
					}
					p := e.p
					dot := map[bool]ui.Color{true: crossInk.Alpha(0.85), false: cl.Accent}[a.onWave()] // a day of the journal
					if p.Coll != nil && !p.Coll.Journal {
						if col, ok := colorOf(ryugo.From(c), p.Coll.Color); ok {
							dot = col
						} else {
							dot = columnTone(c, p.Coll.Name)
						}
					}
					if !e.own { // here by a date property: a ring
						ui.Box(c).Size(9, 9).Radius(rad(5)).Border(1.5, dot.Alpha(0.85))
						continue
					}
					ui.Box(c).Size(9, 9).Radius(rad(3)).LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180,
						From: ryugo.Mix(cl.Card, dot, 0.42), To: ryugo.Mix(cl.Card, dot, 0.26)})).Border(1, dot.Alpha(0.5))
				}
			})
		}
	})
	if cell.Clicked() || pressed {
		switch {
		case !pn.calDay.IsZero() && pn.calOpen && sameDay(pn.calDay, d):
			pn.calOpen = false
		case len(list) > 0 || canMake:
			pn.openDay(d)
		default:
			pn.calOpen, pn.calNext = false, time.Time{}
		}
	}
}

func sign(v float32) float32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// calendarCard shows all library items for the opened day, labeled by collection, and those there by a date property
// with its name.
func (a *app) calendarCard(c *ui.Context, pn *paneState, d time.Time, list []calEntry, now time.Time, daysShown bool, from, to ui.Rect, prog float32) {
	t := ryugo.From(c)
	cl := t.Colors
	lerp := func(a, b float32) float32 { return a + (b-a)*prog }
	r := ui.Rect{X: lerp(from.X, to.X), Y: lerp(from.Y, to.Y), W: lerp(from.W, to.W), H: lerp(from.H, to.H)}
	ui.Overlay(c, func() {
		seen := min(1, prog*2.4)
		card := ui.Box(c.Key("day-card")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(rad(12)).Clip().Opacity(seen)
		if a.onWave() { // the PS3's glass (#698)
			xmbPanel(card).Radius(rad(12))
		} else {
			card.Background(cl.Card).Border(1, cl.Hairline)
			t.Shadows.ShadowPop.Apply(card)
		}
		card.Children(func() {
			ui.Column(c.Key("day-card-in")).Width(to.W).Height(to.H).Padding(10).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, formatDay("D MMMM YYYY, dddd", d)).FontSize(13).FontWeight(650).Grow(1).MaxLines(1)
					if a.iconButton(c, iconClose, locales.CalendarCloseDay()) {
						pn.calOpen = false
					}
				})
				a.scrolled(c, "calendarview:250", nil, ui.Scroll(c).Grow(1), func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, e := range list {
							p := e.p
							row := ui.Row(c.Key("dc:"+p.Dir)).FillWidth().Height(30).Padding(0, 8).Gap(8).Radius(rad(7)).AlignItems(ui.Center).
								Label(locales.ViewsOpenLabel(p.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
							if row.Hovered() {
								row.Background(cl.Fill)
							}
							a.contextOn(row, func() []menuItem { return a.pageMenu(p, false) })
							row.Children(func() {
								glyph := iconPage
								tint := cl.Muted
								if p.Coll != nil && !p.Coll.Journal {
									glyph = collGlyph(p.Coll)
									tint = collTint(c, p.Coll)
								}
								ui.Icon(c, glyph).Width(14).Height(14).TextColor(tint)
								ui.Text(c, p.Title).FontSize(13).MaxLines(1).Grow(1)
								if len(e.props) > 0 { // the date properties that put it on the day
									names := strings.Join(e.props, ", ")
									ui.Row(c.Key("dc-prop:"+p.Dir)).Gap(4).AlignItems(ui.Center).Padding(2, 6).Radius(rad(6)).Shrink(0).
										Background(cl.Accent.Alpha(0.1)).Label(locales.CalendarByProperty(names)).Children(func() {
										ui.Icon(c, iconCalendar).Width(11).Height(11).TextColor(cl.Accent)
										ui.Text(c, names).FontSize(11).FontWeight(600).TextColor(cl.Accent).MaxLines(1)
									})
								}
								if p.Coll != nil && !p.Coll.Journal {
									ui.Text(c, collDisplayName(p.Coll)).FontSize(11).TextColor(cl.Muted).MaxLines(1).Shrink(0)
								}
							})
							if row.Clicked() {
								pn.calOpen = false
								a.openIn(pn, p)
							}
						}
					})
				})
				if canMakeJournalToday(d, now, list, daysShown) {
					if xmbButton(c.Key("day-make"), locales.TodaysPage(),
						ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconPlus, Color: cl.Accent, Variant: ryugo.Soft}).Clicked() {
						pn.calOpen = false
						a.openToday()
					}
				}
			})
		})
	})
}

func (a *app) openCalDay(d time.Time) { a.pane().openDay(d) }

// openDay opens the card of day d: another one open is closed first, and d's opens once it has gone.
func (s *calendarState) openDay(d time.Time) {
	if (s.calOpen || !s.calNext.IsZero()) && !s.calDay.IsZero() && !sameDay(s.calDay, d) {
		s.calNext, s.calOpen = d, false
		return
	}
	s.calDay, s.calOpen, s.calNext = d, true, time.Time{}
}
