package main

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The Journal's calendar, as the PS3 would have drawn one (#698): the month's name over its weeks, its days numbers
// straight on the wave with no box round them, today ringed with light, the day the keys are on a tile of glass that
// slides from day to day, and dots of light under a day for its pages. The weeks are one timeline that runs down:
// going into the next month scrolls it up, the month under rising into the window, and the month's name rolls up
// with it; numbers that change roll too, up or down, never scaled. Beside it, the day chosen: its number, its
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
	calShown    = 6   // the weeks the window shows, whatever the month: a month of four or five shows the next's first
	calPad      = 12  // the room above and under the weeks, in their window, for the tile's glow
	calTitleH   = 44  // the height of the month's name
	calFar      = 8   // the most weeks (months, for the name) scrolled through: from further, it starts this near
)

// calPitch is the distance from a week to the next.
const calPitch = calRow + calGap

// calTries is how many frames the day chosen tries to take the focus.
const calTries = 4

var (
	// calSlide moves the tile of glass from day to day.
	calSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.12}}
	// calScroll scrolls the weeks from a month to the next and rolls the month's name with them: a spring with no
	// bounce, which keeps its speed when a key comes on the way.
	calScroll = ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond}}
	// calDim brightens a day coming into the month shown and dims one leaving it.
	calDim = ui.Animation{Duration: 320 * time.Millisecond, NonMotion: true}
	// calRoll is a number changing: the old going up (or down) as the new comes in.
	calRoll = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
)

// calendarState is the journal calendar's state: the month shown and the day chosen in it, the way the day last
// went, and where the keys are.
type calendarState struct {
	calMonth  time.Time // the month shown, its first day; zero, this month
	calDay    time.Time // the day chosen; zero, today's or the month's first
	calBack   bool      // the day last went back: its numbers roll down
	calKeys   int       // the day chosen takes the focus as it is built, the keys brought it there: the frames left to try
	calLine   int       // the line of the day's pages the keys are on, 1 for the first; 0, the weeks
	calInto   bool      // that line takes the focus as it is built
	calScroll float32   // the week at the top of the window as last drawn (calWeek's), between two on the way
	calWd     wordsRoll // the weekday of the day chosen, rolling
	calMy     wordsRoll // its month and year, rolling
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
	s.calBack = d.Before(s.calDay)
	s.calMonth = firstOf(d)
	s.calDay, s.calKeys, s.calLine = d, calTries, 0
}

// calDayNo is the number of day d on the calendar's timeline, counted from the first day of a week of January 2000
// as the window's weeks begin.
func calDayNo(d time.Time) int {
	e := weekStart(time.Date(2000, 1, 3, 0, 0, 0, 0, time.UTC))
	// midnights of UTC, whole days apart
	return int(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Sub(e).Hours() / 24)
}

// calWeek is the number of d's week on the timeline.
func calWeek(d time.Time) int {
	return (calDayNo(d) - weekIndex(d)) / 7 // the number of a first day of a week: a multiple of 7, either side of 0
}

// calWeekStart is the first day of week w of the timeline.
func calWeekStart(w int) time.Time {
	e := weekStart(time.Date(2000, 1, 3, 0, 0, 0, 0, time.Local))
	return e.AddDate(0, 0, 7*w)
}

// calGlide is the value under key of el going to target with an, from no further than calFar away, and at once when
// nothing moves.
func calGlide(el ui.Element, key string, target float32, an ui.Animation) float32 {
	if fx.still {
		return el.Jump(key, target)
	}
	v := el.AnimateTo(key, target, an)
	if d := v - target; d > calFar || d < -calFar {
		el.Jump(key, target+max(-calFar, min(calFar, d)))
		v = el.AnimateTo(key, target, an)
	}
	return v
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
	ui.Column(c.Key("cal")).FillWidth().Gap(10).Children(func() {
		calendarTitle(c, month, ink)
		// the day chosen beside the weeks, and under them when they would be too narrow: one row that wraps, as a
		// row and a column in turn would build the days anew and lose their focus
		ui.Row(c.Key("cal-body")).FillWidth().Wrap().Gap(28).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(calWeeksMin).Children(func() {
				if ink.wave {
					ui.Box(c).FillWidth().Height(1).Margin(0, 0, 8, 0).LinearGradient(lightLine(0.32))
				}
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

// calendarTitle is the month's name over the weeks, rolling with them: the old going up as the next rises from under
// it, as the weeks do, or down as the one before comes from over it.
func calendarTitle(c *ui.Context, month time.Time, ink calInk) {
	box := ui.Box(c.Key("cal-month")).FillWidth().Height(calTitleH).Label(monthYear(month, false))
	at := calGlide(box, "month", float32(month.Year()*12+int(month.Month())-1), calScroll)
	box.Children(func() {
		for n := int(math.Floor(float64(at))); float32(n) < at+1; n++ {
			off := float32(n) - at // where it is from its place, in months: below it when after
			k := max(0, 1-1.9*max(off, -off))
			if k <= 0.01 {
				continue
			}
			m := time.Date(n/12, time.Month(n%12+1), 1, 0, 0, 0, 0, time.Local)
			t := ui.Text(c.Key("m:"+m.Format("2006-01")), monthYear(m, false)).FontSize(34).FontWeight(300).
				LetterSpacing(0.4).NoWrap().TextColor(ink.ink.Alpha(k)).Absolute().Left(0).Top(off * calTitleH * 0.5)
			if ink.wave {
				t.TextShadow(0, 0, 6, crossBloom(1, 0.55*k))
			}
		}
	})
}

// calendarWeeks draws the weeks, the tile of glass under the day chosen, and takes the keys of the day that has the
// focus. They are a window of calShown weeks onto the timeline, the month's first at its top, and scroll to the next
// month's as it is chosen; the weeks built are those in the window on the way and those of the month it goes to, so
// that the day chosen is there to take the keys.
func (a *app) calendarWeeks(c *ui.Context, cs *calendarState, month, today time.Time, byDay map[string][]calEntry, ink calInk) {
	view := ui.Box(c.Key("cal-weeks")).FillWidth().Height(calShown*calPitch - calGap + 2*calPad).ClipY()
	top := calWeek(month)
	at := calGlide(view, "scroll", float32(top), calScroll)
	cs.calScroll = at
	colW := (view.LayoutBounds().W - 6*calGap) / 7
	// the tile goes with the weeks while they scroll, so that it comes up to the day chosen, not down to it and back
	slide := calSlide
	if at != float32(top) {
		slide = calScroll
	}
	tw := calGlide(view, "tile-w", float32(calWeek(cs.calDay)), slide)
	tx := calGlide(view, "tile-x", float32(weekIndex(cs.calDay)), calSlide)
	held := false // the focus is on the day chosen: the tile is lit in full
	view.Draw(func(p *ui.Painter, r ui.Rect) {
		if colW <= 0 {
			return
		}
		y := (tw - at) * calPitch
		t := ui.Rect{X: r.X + tx*(colW+calGap), Y: r.Y + calPad + y, W: colW, H: calRow}
		calTile(p, t, ink, held, calRowFade(y))
	})
	first, last := min(int(math.Floor(float64(at))), top)-1, max(int(math.Ceil(float64(at))), top)+calShown
	view.Children(func() {
		for w := first; w <= last; w++ {
			y := (float32(w) - at) * calPitch
			fade := calRowFade(y)
			switch {
			case fade > 0:
			case w >= top && w < top+calShown:
				// a week of the month it goes to, not in the window yet: built, out of it, so that its days are there
				y = -2 * calPitch
			default:
				continue
			}
			start := calWeekStart(w)
			ui.Row(c.Key("week:" + start.Format("2006-01-02"))).Absolute().Left(0).Right(0).Top(calPad + y).Height(calRow).
				Gap(calGap).Children(func() {
				for i := range 7 {
					d := start.AddDate(0, 0, i)
					if a.calendarDay(c, cs, d, month, today, byDay[d.Format("2006-01-02")], ink, fade) {
						held = true
					}
				}
			})
		}
	})
}

// calRowFade is how much of a week y from the top of the window shows: whole in it, fading as it goes out of it over
// less than half a week, gone before the window cuts its number.
func calRowFade(y float32) float32 {
	const out = 0.45 * calPitch
	return max(0, min(1, 1+y/out, 1+(float32(calShown-1)*calPitch-y)/out))
}

// calTile paints the tile of glass under the day chosen: white glass whose top edge is a line of light, in a glow,
// brighter while the keys are on it, as much of it as fade says.
func calTile(p *ui.Painter, r ui.Rect, ink calInk, held bool, fade float32) {
	k := float32(0.6)
	if held {
		k = 1
	}
	k *= fade
	if k <= 0.01 {
		return
	}
	if !ink.wave {
		p.Fill(r, ink.tile.Alpha(fade), calTileR)
		p.Stroke(r, ink.edge.Alpha(k*0.8), calTileR, 1)
		return
	}
	p.Shadow(r, calTileR, 0, 0, 22, 0, crossBloom(1, 0.32*k))
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.24*k), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07*k), At: 1}}}, calTileR)
	p.Stroke(r, ui.RGBA(255, 255, 255, 0.62*k), calTileR, 1)
	p.FillGradient(ui.Rect{X: r.X + 10, Y: r.Y, W: r.W - 20, H: 1}, lightLine(0.85*k), 0)
}

// calendarDay builds a day of the weeks, as much of it as fade says: its number in the middle of the day, ringed
// today, and under it, out of the way of its middle, a dot of light for each of its pages (a ring for one a date
// property puts there); it reports whether it is the day chosen and has the focus. A day out of the month shown is
// dim, dimming and brightening as the month changes. The day chosen is the weeks' one stop of the arrows (xmbNav) and
// takes them.
func (a *app) calendarDay(c *ui.Context, cs *calendarState, d, month, today time.Time, list []calEntry, ink calInk, fade float32) bool {
	key := d.Format("2006-01-02")
	chosen := sameDay(d, cs.calDay)
	isToday := sameDay(d, today)
	cell := ui.Box(c.Key("day:" + key)).Focusable().FocusRing(false).Grow(1).Basis(0).MinWidth(0).Height(calRow).
		AlignItems(ui.Center).Justify(ui.Center).Label(locales.CalendarDayLabel(key)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	in := cell.AnimateTo("in", map[bool]float32{true: 1, false: 0}[sameMonth(d, month)], calDim)
	if chosen {
		xmbNavEntry(c) // the screen comes with the keys on it
		xmbStopKeys(c, cell)
		switch { // given in the frame the month before goes, the focus is lost with it: it is given again until it holds
		case cs.calKeys > 0 && cell.Focused():
			cs.calKeys = 0
		case cs.calKeys > 0:
			cell.Focus()
			cs.calKeys--
			a.xmb.keyed = true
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
		col := ink.ink.Alpha(0.86).Mix(ink.faint, 1-in)
		if isToday || chosen {
			col = ink.ink
		}
		ring := ui.Box(c).Size(30, 30).Radius(15).AlignItems(ui.Center).Justify(ui.Center)
		if isToday {
			ring.Border(1.5, ink.edge.Alpha(fade))
			if ink.wave {
				ring.Shadow(0, 0, 10, 0, crossBloom(1, 0.35*fade))
			}
		}
		ring.Children(func() {
			num := ui.Text(c, pad(d.Day(), 0)).FontSize(16).FontWeight(map[bool]int{true: 650, false: 400}[isToday || chosen]).
				FontFeatures("tnum").TextColor(col.Alpha(fade))
			if ink.wave && (isToday || chosen) {
				num.TextShadow(0, 0, 6, crossBloom(1, 0.55*fade))
			}
		})
		if len(list) == 0 {
			return
		}
		// the dots under the ring, out of the flow, so that a day with pages has its number where one without has it
		ui.Row(c).Absolute().Left(0).Right(0).Top(calRow/2 + 18).Height(6).Gap(4).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			for i, e := range list {
				if i == 4 {
					ui.Text(c, "+").FontSize(10).FontWeight(700).TextColor(ink.muted.Alpha(fade))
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
				dot = dot.Alpha((0.4 + 0.6*in) * fade)
				b := ui.Box(c).Size(6, 6).Radius(3)
				if !e.own { // here by a date property: a ring
					b.Border(1.2, dot)
					continue
				}
				b.Background(dot)
				if ink.wave {
					b.Shadow(0, 0, 5, 0, dot.Alpha(0.7*in))
				}
			}
		})
	})
	return chosen && cell.Focused()
}

// calendarDayKeys takes the keys of the day that has the focus, the day chosen: the arrows a day or a week, into the
// months around, PageUp and PageDown a month, Return and Space into its pages. The arrows go from the day chosen,
// which a key before may have moved on while the focus is still on its way.
func (a *app) calendarDayKeys(c *ui.Context, cs *calendarState, cell ui.Element, d, today time.Time, list []calEntry) {
	from := cs.calDay
	to := from
	switch {
	case cell.Shortcut(0, ui.KeyLeft):
		to = from.AddDate(0, 0, -1)
	case cell.Shortcut(0, ui.KeyRight):
		to = from.AddDate(0, 0, 1)
	case cell.Shortcut(0, ui.KeyUp):
		to = from.AddDate(0, 0, -7)
	case cell.Shortcut(0, ui.KeyDown):
		to = from.AddDate(0, 0, 7)
	case cell.Shortcut(0, ui.KeyPageUp):
		to = monthOver(from, -1)
	case cell.Shortcut(0, ui.KeyPageDown):
		to = monthOver(from, 1)
	case cell.Shortcut(0, ui.KeyEnter), cell.Shortcut(0, ui.KeySpace):
		a.calendarEnter(cs, d, today, list)
		c.Invalidate()
		return
	}
	if !to.Equal(from) {
		cs.calGo(to)
		a.navSound(true)
		dir := 1.0
		if to.Before(from) {
			dir = -1
		}
		if !sameMonth(to, from) {
			a.waveKick(dir * 0.85)
		} else {
			a.waveKick(dir * 0.22)
		}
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
	ui.Column(c.Key("cal-day")).Width(calSide).Gap(10).Shrink(0).Children(func() {
		// its number, its weekday and its month stay, their words rolling as the day changes: up as it goes on,
		// down as it goes back; the number has the room of two figures, so that the words beside it stay still
		roll := ui.ContentTransition{Numeric: true, Down: cs.calBack, Animation: &calRoll}
		ui.Row(c.Key("cal-day-head")).Gap(14).AlignItems(ui.Center).Padding(4, 4, 0, 4).Children(func() {
			num := ui.Text(c.Key("cal-day-num"), pad(d.Day(), 0)).FontSize(52).FontWeight(250).FontFeatures("tnum").
				Width(62).TextAlign(ui.Center).NoWrap().TextColor(ink.ink).ContentTransition(roll)
			if ink.wave {
				xmbBloom(num)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				rollWords(c, "cal-day-wd", &cs.calWd, formatDay("dddd", d), cs.calBack, 22, func(t ui.Element, k float32) {
					t.FontSize(17).FontWeight(560).TextColor(ink.ink.Alpha(k))
				})
				rollWords(c, "cal-day-my", &cs.calMy, monthYear(d, false), cs.calBack, 17, func(t ui.Element, k float32) {
					t.FontSize(13).TextColor(ink.muted.Alpha(k))
				})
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
				a.sound(cross.CueConfirm)
				a.openIn(pn, p)
			}
		}
		if canMake && a.calendarLine(c, cs, n, n, "day-make", locales.TodaysPage(), locales.TodaysPage(), "", iconPlus, ink.ink, ink, nil) {
			cs.calLine = 0
			a.sound(cross.CueConfirm)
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
		cs.calInto, a.xmb.keyed = false, true
	}
	opened := row.Clicked()
	if row.Focused() {
		cs.calLine = i
		handled := true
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
		case menu != nil && (row.Shortcut(ui.Shift, ui.KeyEnter) || row.Shortcut(0, ui.KeyContextMenu)):
			b := row.LayoutBounds()
			a.showContext(b.X+14, b.Y+b.H, menu())
		case row.Shortcut(0, ui.KeyEnter), row.Shortcut(0, ui.KeySpace):
			opened = true
		default:
			handled = false
		}
		if handled {
			c.Invalidate()
		}
	}
	lit := row.Hovered() || xmbShowsFocus(c, row)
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

// wordsRoll is what a line of words that rolls (rollWords) keeps from frame to frame: the words it shows, those it
// showed before, which go as it changes, and how many times it changed.
type wordsRoll struct {
	cur, old string
	n        int
}

// rollWords is a line of words h high under key that rolls as they change, as a number does with a Numeric
// ContentTransition but whole: the old words going up and fading as the new come up from under them, or down when
// down. Words that share letters do not keep them, as a Numeric would ("Wednesday", "Thursday"). look styles a line,
// k how much of it shows.
func rollWords(c *ui.Context, key string, r *wordsRoll, words string, down bool, h float32, look func(t ui.Element, k float32)) {
	box := ui.Box(c.Key(key)).FillWidth().Height(h)
	if words != r.cur {
		if r.cur != "" {
			r.old, r.n = r.cur, r.n+1
		}
		r.cur = words
	}
	k := float32(1) // how far the new words came
	if !fx.still {
		k = max(0, min(1, 1-(float32(r.n)-box.AnimateTo("n", float32(r.n), calRoll))))
	}
	dir := float32(1)
	if down {
		dir = -1
	}
	box.Children(func() {
		if k < 1 && r.old != "" {
			look(ui.Text(c.Key("old"), r.old).NoWrap().Absolute().Left(0).Top(-dir*k*h*0.6), (1-k)*(1-k))
		}
		look(ui.Text(c.Key("cur"), r.cur).NoWrap().MaxLines(1).Absolute().Left(0).Right(0).Top(dir*(1-k)*h*0.6), k)
	})
}
