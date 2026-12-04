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

// The Journal's calendar, as the PS3 would have drawn one (#698): the month's name over its weeks, its days numbers
// straight on the wave with no box round them, today ringed with light, the day the keys are on a tile of glass that
// slides from day to day, and dots of light under a day for its pages. Beside it, the day chosen: its number, its
// weekday and its pages, rows of the cross's own, each a picture of glass, its title and where it is from.
//
// It gathers every page of the library: a journal's on its day, another collection's on the day it was made, and any
// page on each day a date property of it names (#691). It has no buttons, search or pills: the arrows go from day to
// day and on into the months around, PageUp and PageDown go a month, Return goes into the day's pages (or makes
// today's page, when that is all the day offers), and in them ← or Escape comes back to the day.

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
	calGap      = 4
	calRow      = 58  // a week's height
	calSide     = 300 // the width of the day chosen, beside the weeks
	calWeeksMin = 420 // the weeks' least width: narrower, the day chosen goes under them
	calTileR    = 12  // the corners of the tile of glass
)

// calTries is how many frames the day chosen tries to take the focus.
const calTries = 4

// calSlide moves the tile of glass from day to day.
var calSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.12}}

// calendarState is the journal calendar's state: the month shown and the day chosen in it, the way the month last
// went (its weeks come in from that side), and where the keys are.
type calendarState struct {
	calMonth time.Time // the month shown, its first day; zero, this month
	calDay   time.Time // the day chosen; zero, today's or the month's first
	calDir   int       // the way the month last went: -1 back, 1 on
	calKeys  int       // the day chosen takes the focus as it is built, the keys brought it there: the frames left to try
	calLine  int       // the line of the day's pages the keys are on, 1 for the first; 0, the weeks
	calInto  bool      // that line takes the focus as it is built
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
	lib  libKey
	days map[string][]calEntry
}

// calendarDays groups the pages given by day, journal entries first then by creation time: each on its own day, and
// on the day each of its date properties names.
func (a *app) calendarDays(pages []*Page) map[string][]calEntry {
	d := &a.calDays
	if k := a.libKeyNow(); d.days != nil && d.lib == k {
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
	*d = calKept{a.libKeyNow(), byDay}
	return byDay
}

// calInk is the calendar's colors: white on the wave, the theme's on a wallpaper chosen in its place, which may be
// light (onWave).
type calInk struct {
	wave               bool
	ink, muted, faint  ui.Color
	tile, edge, accent ui.Color
}

func (a *app) calInk(c *ui.Context) calInk {
	if a.onWave() {
		return calInk{true, crossInk, crossInk.Alpha(0.58), crossInk.Alpha(0.2), ui.RGBA(255, 255, 255, 0.2), crossInk.Alpha(0.75), crossInk}
	}
	cl := ryugo.From(c).Colors
	return calInk{false, cl.Text, cl.Muted, cl.Muted.Alpha(0.45), cl.Accent.Alpha(0.14), cl.Accent.Alpha(0.6), cl.Accent}
}

// firstOf is the first day of t's month.
func firstOf(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local) }

// sameMonth reports whether a and b are in one month.
func sameMonth(a, b time.Time) bool { return a.Year() == b.Year() && a.Month() == b.Month() }

// calGo makes d the day chosen, the keys bringing the focus to it, and its month the one shown.
func (s *calendarState) calGo(d time.Time) {
	if m := firstOf(d); !m.Equal(s.calMonth) {
		s.calDir = map[bool]int{true: 1, false: -1}[m.After(s.calMonth)]
		s.calMonth = m
	}
	s.calDay, s.calKeys, s.calLine = d, calTries, 0
}

func (a *app) calendarView(c *ui.Context, pn *paneState, pages []*Page) {
	cs := &pn.calendarState
	now := a.clock()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if cs.calMonth.IsZero() {
		cs.calMonth = firstOf(today)
	}
	if cs.calDay.IsZero() || !sameMonth(cs.calDay, cs.calMonth) { // the month's own: today in this one, the first in another
		cs.calDay = map[bool]time.Time{true: today, false: cs.calMonth}[sameMonth(today, cs.calMonth)]
	}
	byDay := a.calendarDays(pages)
	ink := a.calInk(c)
	month := cs.calMonth
	ui.Column(c.Key("cal")).FillWidth().Gap(14).Children(func() {
		head := ui.Text(c.Key("cal-month"), monthYear(month, false)).FontSize(34).FontWeight(300).LetterSpacing(0.4).TextColor(ink.ink)
		if ink.wave {
			xmbBloom(head)
		}
		// the day chosen beside the weeks, and under them when they would be too narrow: one row that wraps, as a
		// row and a column in turn would build the days anew and lose their focus
		ui.Row(c.Key("cal-body")).FillWidth().Wrap().Gap(28).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(calWeeksMin).Gap(6).Children(func() {
				ui.Row(c).FillWidth().Gap(calGap).Children(func() {
					for _, d := range weekdayHeads(false) {
						ui.Text(c.Key("wd:"+d), d).FontSize(11).FontWeight(600).LetterSpacing(0.8).TextColor(ink.muted).
							Grow(1).Basis(0).TextAlign(ui.Center)
					}
				})
				a.calendarWeeks(c, cs, month, today, byDay, ink)
			})
			key := cs.calDay.Format("2006-01-02")
			a.calendarDayPane(c, pn, cs.calDay, byDay[key], today, ink)
		})
	})
}

// calendarWeeks draws the month's weeks, the tile of glass under the day chosen, and takes the keys of the day that
// has the focus.
func (a *app) calendarWeeks(c *ui.Context, cs *calendarState, month, today time.Time, byDay map[string][]calEntry, ink calInk) {
	start := month.AddDate(0, 0, -weekIndex(month))
	weeks := (weekIndex(month) + month.AddDate(0, 1, -1).Day() + 6) / 7
	grid := ui.Column(c.Key("cal-grid:" + month.Format("2006-01"))).FillWidth().Gap(calGap).
		Transition(ui.ElementTransition{Duration: 260 * time.Millisecond, Enter: &ui.Motion{Opacity: 0, X: float32(24 * cs.calDir)}})
	gb := grid.LayoutBounds()
	colW := (gb.W - 6*calGap) / 7
	at := int(cs.calDay.Sub(start).Hours()/24 + 0.5)
	x := grid.AnimateTo("tile-x", float32(at%7)*(colW+calGap), calSlide)
	y := grid.AnimateTo("tile-y", float32(at/7)*(calRow+calGap), calSlide)
	held := false // the focus is on the day chosen: the tile is lit in full
	grid.Draw(func(p *ui.Painter, r ui.Rect) {
		if colW <= 0 {
			return
		}
		t := ui.Rect{X: r.X + x, Y: r.Y + y, W: colW, H: calRow}
		calTile(p, t, ink, held)
	})
	grid.Children(func() {
		for w := range weeks {
			ui.Row(c.Key("week:" + start.AddDate(0, 0, 7*w).Format("2006-01-02"))).FillWidth().Gap(calGap).Children(func() {
				for i := range 7 {
					d := start.AddDate(0, 0, 7*w+i)
					if a.calendarDay(c, cs, d, month, today, byDay[d.Format("2006-01-02")], ink) {
						held = true
					}
				}
			})
		}
	})
}

// calTile paints the tile of glass under the day chosen: white glass whose top edge is a line of light, in a glow,
// brighter while the keys are on it.
func calTile(p *ui.Painter, r ui.Rect, ink calInk, held bool) {
	k := float32(0.6)
	if held {
		k = 1
	}
	if !ink.wave {
		p.Fill(r, ink.tile, calTileR)
		p.Stroke(r, ink.edge.Alpha(k*0.8), calTileR, 1)
		return
	}
	p.Shadow(r, calTileR, 0, 0, 22, 0, crossBloom(1, 0.32*k))
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.24*k), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07*k), At: 1}}}, calTileR)
	p.Stroke(r, ui.RGBA(255, 255, 255, 0.62*k), calTileR, 1)
	p.FillGradient(ui.Rect{X: r.X + 10, Y: r.Y, W: r.W - 20, H: 1}, lightLine(0.85*k), 0)
}

// calendarDay builds a day of the weeks: its number, ringed today, and a dot of light under it for each of its pages
// (a ring for one a date property puts there), and reports whether it is the day chosen and has the focus. The day
// chosen is the weeks' one stop of the arrows (xmbNav) and takes them.
func (a *app) calendarDay(c *ui.Context, cs *calendarState, d, month, today time.Time, list []calEntry, ink calInk) bool {
	key := d.Format("2006-01-02")
	chosen := sameDay(d, cs.calDay)
	isToday := sameDay(d, today)
	inMonth := d.Month() == month.Month()
	cell := ui.Column(c.Key("day:"+key)).Focusable().FocusRing(false).Grow(1).Basis(0).MinWidth(0).Height(calRow).
		Padding(8, 0, 0, 0).Gap(5).AlignItems(ui.Center).Label(locales.CalendarDayLabel(key)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	if chosen {
		xmbNavEntry() // the screen comes with the keys on it
		xmbStopKeys(cell)
		switch { // given in the frame the month before goes, the focus is lost with it: it is given again until it holds
		case cs.calKeys > 0 && cell.Focused():
			cs.calKeys = 0
		case cs.calKeys > 0:
			cell.Focus()
			cs.calKeys--
			xmbKeyed = true
			c.Invalidate()
		}
	}
	if cell.Focused() {
		a.calendarDayKeys(c, cs, cell, d, today, list)
	}
	if cell.Clicked() {
		switch {
		case chosen && len(list) > 0: // pressed again: into its pages
			cs.calLine, cs.calInto = 1, true
		case chosen:
			a.calendarEnter(cs, d, today, list)
		default:
			cs.calGo(d)
		}
		c.Invalidate()
	}
	cell.Children(func() {
		col := ink.ink.Alpha(0.86)
		switch {
		case isToday || chosen:
			col = ink.ink
		case !inMonth:
			col = ink.faint
		}
		ring := ui.Box(c).Size(30, 30).Radius(15).AlignItems(ui.Center).Justify(ui.Center)
		if isToday {
			ring.Border(1.5, ink.edge)
			if ink.wave {
				ring.Shadow(0, 0, 10, 0, crossBloom(1, 0.35))
			}
		}
		ring.Children(func() {
			num := ui.Text(c, pad(d.Day(), 0)).FontSize(16).FontWeight(map[bool]int{true: 650, false: 400}[isToday || chosen]).
				FontFeatures("tnum").TextColor(col)
			if ink.wave && (isToday || chosen) {
				xmbBloom(num)
			}
		})
		if len(list) == 0 {
			return
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for i, e := range list {
				if i == 4 {
					ui.Text(c, "+").FontSize(10).FontWeight(700).TextColor(ink.muted)
					break
				}
				dot := ink.ink.Alpha(0.9) // a day of the journal
				if p := e.p; p.Coll != nil && !p.Coll.Journal {
					if tc, ok := colorOf(ryugo.From(c), p.Coll.Color); ok {
						dot = tc
					} else {
						dot = columnTone(c, p.Coll.Name)
					}
				}
				if !inMonth {
					dot = dot.Alpha(0.4)
				}
				b := ui.Box(c).Size(6, 6).Radius(3)
				if !e.own { // here by a date property: a ring
					b.Border(1.2, dot)
					continue
				}
				b.Background(dot)
				if ink.wave && inMonth {
					b.Shadow(0, 0, 5, 0, dot.Alpha(0.7))
				}
			}
		})
	})
	return chosen && cell.Focused()
}

// calendarDayKeys takes the keys of the day d chosen: the arrows a day or a week, into the months around, PageUp and
// PageDown a month, Return and Space into its pages.
func (a *app) calendarDayKeys(c *ui.Context, cs *calendarState, cell ui.Element, d, today time.Time, list []calEntry) {
	to := d
	switch {
	case cell.Shortcut(0, ui.KeyLeft):
		to = d.AddDate(0, 0, -1)
	case cell.Shortcut(0, ui.KeyRight):
		to = d.AddDate(0, 0, 1)
	case cell.Shortcut(0, ui.KeyUp):
		to = d.AddDate(0, 0, -7)
	case cell.Shortcut(0, ui.KeyDown):
		to = d.AddDate(0, 0, 7)
	case cell.Shortcut(0, ui.KeyPageUp):
		to = monthOver(d, -1)
	case cell.Shortcut(0, ui.KeyPageDown):
		to = monthOver(d, 1)
	case cell.Shortcut(0, ui.KeyEnter), cell.Shortcut(0, ui.KeySpace):
		a.calendarEnter(cs, d, today, list)
		c.Invalidate()
		return
	}
	if !to.Equal(d) {
		cs.calGo(to)
		a.navSound(true)
		c.Invalidate()
	}
}

// calendarEnter is Return on the day d: into its pages, or today's page made when that is all it offers.
func (a *app) calendarEnter(cs *calendarState, d, today time.Time, list []calEntry) {
	switch {
	case len(list) > 0:
		cs.calLine, cs.calInto = 1, true
		a.navSound(true)
	case canMakeJournalToday(d, today, list):
		a.openToday()
	default:
		a.navSound(false)
	}
}

// monthOver is d's day in the month by months away, or that month's last day when it is shorter.
func monthOver(d time.Time, by int) time.Time {
	m := firstOf(d).AddDate(0, by, 0)
	return m.AddDate(0, 0, min(d.Day(), m.AddDate(0, 1, -1).Day())-1)
}

// hasJournalPage reports whether the journal's page of the day is among its entries.
func hasJournalPage(list []calEntry) bool {
	return slices.ContainsFunc(list, func(e calEntry) bool { return e.own && e.p.Coll != nil && e.p.Coll.Journal })
}

// canMakeJournalToday reports whether day d is today and has no journal page yet.
func canMakeJournalToday(d, now time.Time, list []calEntry) bool {
	return sameDay(d, now) && !hasJournalPage(list)
}

// calendarDayPane is the day chosen, beside the weeks (under them when the window is narrow): its number large, its
// weekday and its month, a line of light, and its pages as rows of the cross's own; today's page among them to be
// made when it has none.
func (a *app) calendarDayPane(c *ui.Context, pn *paneState, d time.Time, list []calEntry, today time.Time, ink calInk) {
	cs := &pn.calendarState
	key := d.Format("2006-01-02")
	ui.Column(c.Key("cal-day")).Width(calSide).Gap(10).Shrink(0).Children(func() {
		ui.Row(c.Key("cal-day-head:"+key)).Gap(14).AlignItems(ui.Center).Padding(4, 4, 0, 4).
			Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Enter: &ui.Motion{Opacity: 0, Y: 6}}).Children(func() {
			num := ui.Text(c, pad(d.Day(), 0)).FontSize(52).FontWeight(250).FontFeatures("tnum").TextColor(ink.ink)
			if ink.wave {
				xmbBloom(num)
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, formatDay("dddd", d)).FontSize(17).FontWeight(560).TextColor(ink.ink)
				ui.Text(c, monthYear(d, false)).FontSize(13).TextColor(ink.muted)
			})
		})
		ui.Box(c).FillWidth().Height(1).Draw(func(p *ui.Painter, r ui.Rect) {
			if ink.wave {
				p.FillGradient(r, lightLine(0.4), 0)
			} else {
				p.Fill(r, ink.faint, 0)
			}
		})
		canMake := canMakeJournalToday(d, today, list)
		n := len(list)
		if canMake {
			n++
		}
		if n == 0 {
			ui.Text(c, locales.CalendarQuietDay()).FontSize(13.5).TextColor(ink.muted).Padding(6, 10)
			return
		}
		cs.calLine = min(cs.calLine, n)
		for i, e := range list {
			p := e.p
			glyph, tint, sub := iconPage, ink.ink, ""
			if p.Coll != nil && !p.Coll.Journal {
				glyph, tint, sub = collGlyph(p.Coll), collTint(c, p.Coll), collDisplayName(p.Coll)
			}
			if len(e.props) > 0 { // the date properties that put it on the day
				sub = locales.CalendarByProperty(strings.Join(e.props, ", "))
			}
			if a.calendarLine(c, cs, i+1, n, "dc:"+p.Dir, locales.ViewsOpenLabel(p.Title), p.Title, sub, glyph, tint, ink,
				func() []menuItem { return a.pageMenu(p, false) }) {
				cs.calLine = 0
				a.openIn(pn, p)
			}
		}
		if canMake && a.calendarLine(c, cs, n, n, "day-make", locales.TodaysPage(), locales.TodaysPage(), "", iconPlus, ink.ink, ink, nil) {
			cs.calLine = 0
			a.openToday()
		}
	})
}

// calendarLine builds line i of n of the day chosen, a row of the cross's own: a picture of glass, its title and
// under it where it is from, a bar of light while it is lit. ↑ and ↓ go along the lines (↑ from the first back to the
// day), ← and Escape back to the day; it reports whether it was opened, with Return, Space or a press.
func (a *app) calendarLine(c *ui.Context, cs *calendarState, i, n int, key, label, title, sub string, glyph *ui.SVG, tint ui.Color, ink calInk, menu func() []menuItem) bool {
	row := ui.Row(c.Key(key)).FillWidth().Height(52).Padding(0, 10).Gap(12).Radius(rad(10)).AlignItems(ui.Center).
		Focusable().FocusRing(false).Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	if cs.calInto && cs.calLine == i {
		row.Focus()
		cs.calInto, xmbKeyed = false, true
	}
	opened := row.Clicked()
	if row.Focused() {
		cs.calLine = i
		switch {
		case row.Shortcut(0, ui.KeyUp) && i == 1, row.Shortcut(0, ui.KeyLeft), row.Shortcut(0, ui.KeyEscape):
			cs.calLine, cs.calKeys = 0, calTries
			a.navSound(true)
		case row.Shortcut(0, ui.KeyUp):
			cs.calLine, cs.calInto = i-1, true
			a.navSound(true)
		case row.Shortcut(0, ui.KeyDown):
			if i < n {
				cs.calLine, cs.calInto = i+1, true
			}
			a.navSound(i < n)
		case row.Shortcut(0, ui.KeyEnter), row.Shortcut(0, ui.KeySpace):
			opened = true
		}
		c.Invalidate()
	}
	lit := row.Hovered() || xmbShowsFocus(row)
	switch {
	case lit && ink.wave:
		xmbLit(row).Radius(rad(10))
	case lit:
		row.Background(ink.tile)
	}
	if menu != nil {
		a.contextOn(row, menu)
	}
	row.Children(func() {
		if ink.wave {
			glassIcon(c, glyph, tint, 32)
		} else {
			ui.Icon(c, glyph).Width(20).Height(20).TextColor(tint)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			t := ui.Text(c, title).FontSize(15).FontWeight(map[bool]int{true: 600, false: 500}[lit]).TextColor(ink.ink).MaxLines(1)
			if lit && ink.wave {
				xmbBloom(t)
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(11.5).TextColor(ink.muted).MaxLines(1)
			}
		})
	})
	return opened
}

// openCalDay shows day d chosen in the calendar of the pane, its month with it.
func (a *app) openCalDay(d time.Time) { a.pane().calGo(d) }
