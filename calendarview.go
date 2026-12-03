package main

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The single unified Calendar, shown only in the Journal.
// It aggregates every item added across the entire library:
// journal day pages on their journal day, and pages from all other
// collections on the day they were created (or dated).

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
// next, and where the grid was laid out (#694).
type calendarState struct {
	calDay   time.Time
	calOpen  bool
	calNext  time.Time
	calGrid  ui.Rect
	calMonth time.Time
}

// calKept caches pages grouped by day across the library.
type calKept struct {
	search string
	lib    libKey
	days   map[string][]*Page
}

// calendarDays groups all given pages by day, journal entries first then by creation time.
func (a *app) calendarDays(pages []*Page, search string) map[string][]*Page {
	d := &a.calDays
	if k := a.libKeyNow(); d.days != nil && d.search == search && d.lib == k {
		return d.days
	}
	byDay := map[string][]*Page{}
	for _, p := range pages {
		if t, ok := pageDate(p); ok {
			k := t.Format("2006-01-02")
			byDay[k] = append(byDay[k], p)
		}
	}
	for _, l := range byDay {
		sort.SliceStable(l, func(i, j int) bool {
			ji := l[i].Coll != nil && l[i].Coll.Journal
			jj := l[j].Coll != nil && l[j].Coll.Journal
			if ji != jj {
				return ji
			}
			return l[i].Created.Before(l[j].Created)
		})
	}
	*d = calKept{search, a.libKeyNow(), byDay}
	return byDay
}

func (a *app) calendarView(c *ui.Context, pn *paneState, coll *Collection, pages []*Page) {
	cl := ryugo.From(c).Colors
	now := a.clock()
	if pn.calMonth.IsZero() {
		pn.calMonth = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	}
	month := pn.calMonth
	byDay := a.calendarDays(pages, strings.TrimSpace(pn.search))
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
			if ryugo.Button(c.Key("cal-today"), locales.CommonToday(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				pn.calMonth, pn.calOpen, pn.calNext = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local), false, time.Time{}
			}
			if a.iconButton(c, iconChevron, locales.CommonNextMonth()) {
				pn.calMonth, pn.calOpen, pn.calNext = month.AddDate(0, 1, 0), false, time.Time{}
			}
		})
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
		grid.Children(func() {
			for w := 0; w < weeks; w++ {
				ui.Row(c.Key("week:" + start.AddDate(0, 0, 7*w).Format("2006-01-02"))).FillWidth().Gap(calGap).Children(func() {
					for i := 0; i < 7; i++ {
						d := start.AddDate(0, 0, 7*w+i)
						a.calendarDay(c, &pn.calendarState, d, month, now, byDay, w, i, prog, [2]int{r0, c0}, [2]int{openRows, int(openCols)})
					}
				})
			}
		})
		pn.calGrid = gb
		if prog > 0.002 && gb.W > 0 && !pn.calDay.IsZero() {
			a.calendarCard(c, pn, pn.calDay, byDay[pn.calDay.Format("2006-01-02")], now, cardFrom, cardTo, prog)
		}
	})
}

func hasJournalPage(list []*Page) bool {
	for _, p := range list {
		if p.Coll != nil && p.Coll.Journal {
			return true
		}
	}
	return false
}

func canMakeJournalToday(d, now time.Time, list []*Page) bool {
	return sameDay(d, now) && !hasJournalPage(list)
}

// calendarDay renders one day cell with colored dots for every library item on that day.
func (a *app) calendarDay(c *ui.Context, pn *calendarState, d, month, now time.Time, byDay map[string][]*Page, row, col int, prog float32, at, size [2]int) {
	cl := ryugo.From(c).Colors
	key := d.Format("2006-01-02")
	list := byDay[key]
	today := sameDay(d, now)
	inMonth := d.Month() == month.Month()
	canMake := canMakeJournalToday(d, now, list)
	cell := ui.Column(c.Key("day:"+key)).Grow(1).Basis(0).MinWidth(0).Height(calRow).Padding(8).Gap(6).Radius(rad(10)).Border(1, cl.Hairline).
		Label(locales.CalendarDayLabel(key)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	switch {
	case today:
		cell.Background(ryugo.Mix(cl.Card, cl.Accent, 0.09)).Border(1, cl.Accent.Alpha(0.6))
	case !inMonth:
		cell.Background(cl.Card.Alpha(0.35))
	default:
		cell.Background(cl.Card)
	}
	if cell.Hovered() && prog < 0.5 {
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
			numCol = cl.Accent
		}
		ui.Text(c, pad(d.Day(), 0)).FontSize(12.5).FontWeight(map[bool]int{true: 700, false: 560}[today]).TextColor(numCol)
		if len(list) > 0 {
			ui.Row(c).Wrap().Gap(3).Children(func() {
				for i, p := range list {
					if i == 12 {
						ui.Text(c, "+").FontSize(10).TextColor(cl.Muted)
						break
					}
					dot := cl.Accent
					if p.Coll != nil && !p.Coll.Journal {
						if col, ok := colorOf(ryugo.From(c), p.Coll.Color); ok {
							dot = col
						} else {
							dot = columnTone(c, p.Coll.Name)
						}
					}
					ui.Box(c).Size(9, 9).Radius(rad(3)).LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180,
						From: ryugo.Mix(cl.Card, dot, 0.42), To: ryugo.Mix(cl.Card, dot, 0.26)})).Border(1, dot.Alpha(0.5))
				}
			})
		}
	})
	if cell.Clicked() {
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

// calendarCard shows all library items for the opened day, labeled by collection.
func (a *app) calendarCard(c *ui.Context, pn *paneState, d time.Time, list []*Page, now time.Time, from, to ui.Rect, prog float32) {
	t := ryugo.From(c)
	cl := t.Colors
	lerp := func(a, b float32) float32 { return a + (b-a)*prog }
	r := ui.Rect{X: lerp(from.X, to.X), Y: lerp(from.Y, to.Y), W: lerp(from.W, to.W), H: lerp(from.H, to.H)}
	ui.Overlay(c, func() {
		seen := min(1, prog*2.4)
		card := ui.Box(c.Key("day-card")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(rad(12)).Clip().
			Background(cl.Card).Border(1, cl.Hairline).Opacity(seen)
		t.Shadows.ShadowPop.Apply(card)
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
						for _, p := range list {
							p := p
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
				if canMakeJournalToday(d, now, list) {
					if ryugo.Button(c.Key("day-make"), locales.TodaysPage(),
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
