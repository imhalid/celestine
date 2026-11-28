package main

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// What is written, by the day: the words each save adds to the page (what is
// deleted does not take them away) are counted into the day's, kept with the
// settings. A dialog shows today, the week, the month, the best day, the
// streak of days written, and the last thirty days as bars.

const writingKeep = 400 // days kept

// wordsOf counts the words of Markdown md as one reads them.
func wordsOf(md string) int { return len(strings.Fields(plainText(md))) }

// countWriting adds to today's count the words a save added to the prev the
// page had before it (-1: not known).
func (a *app) countWriting(prev, words int) {
	if prev < 0 {
		return
	}
	n := words - prev
	if n <= 0 {
		return
	}
	if a.settings.Writing == nil {
		a.settings.Writing = map[string]int{}
	}
	a.settings.Writing[a.clock().Format("2006-01-02")] += n
	a.noteWords(a.pane().page, n)
	if len(a.settings.Writing) > writingKeep {
		days := a.writingDays()
		for _, d := range days[:len(days)-writingKeep] {
			delete(a.settings.Writing, d)
		}
	}
	// the settings are written now and then, not at each save
	if a.clock().Sub(a.writingSaved) > 20*time.Second {
		a.writingSaved = a.clock()
		a.saveSettings()
	}
}

// writingDays are the days with a count, the first first.
func (a *app) writingDays() []string {
	var days []string
	for d := range a.settings.Writing {
		days = append(days, d)
	}
	sort.Strings(days)
	return days
}

// writtenOn is the words written on day d.
func (a *app) writtenOn(d time.Time) int { return a.settings.Writing[d.Format("2006-01-02")] }

// writingStats are the figures the dialog shows.
type writingStats struct {
	today, week, month, total, best int
	bestDay                         string
	streak                          int
	last                            [30]int // the last 30 days, today last
}

// stats counts what was written up to now. The week starts on the window's first day; the
// streak counts the days in a row, back from today (or yesterday, while
// today has nothing yet), on which the goal - at least a word - was reached.
func (a *app) stats() writingStats {
	var s writingStats
	now := startOfDay(a.clock())
	weekFrom := weekStart(now)
	goal := max(a.settings.WriteGoal, 1)
	for d, n := range a.settings.Writing {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		s.total += n
		if n > s.best {
			s.best, s.bestDay = n, d
		}
		if !t.Before(weekFrom) && !t.After(now) {
			s.week += n
		}
		if t.Year() == now.Year() && t.Month() == now.Month() {
			s.month += n
		}
	}
	s.today = a.writtenOn(now)
	for i := range s.last {
		s.last[i] = a.writtenOn(now.AddDate(0, 0, i-29))
	}
	day := now
	if a.writtenOn(day) < goal {
		day = day.AddDate(0, 0, -1)
	}
	for a.writtenOn(day) >= goal {
		s.streak++
		day = day.AddDate(0, 0, -1)
	}
	return s
}

var iconPen = icon(`<path d="M14.5 5.5 18.5 9.5 9 19H5v-4z"/><path d="m12.5 7.5 4 4M4 21h16"/>`)

// writingChart draws the last thirty days as OKLCH gradient bars inside an elevated card with subtle reference lines.
func (a *app) writingChart(c *ui.Context, cl ryugo.Colors, s writingStats) {
	t := ryugo.From(c)
	hi := 1
	for _, n := range s.last {
		hi = max(hi, n)
	}
	goal := a.settings.WriteGoal
	hi = max(hi, goal)
	now := startOfDay(a.clock())
	todayTop := ryugo.Mix(cl.Accent, ui.RGB(255, 255, 255), map[bool]float32{true: 0.16, false: 0.10}[t.Dark])
	todayGrad := ryugo.InOklch(ui.LinearGradient{Angle: 180, From: todayTop, To: cl.Accent})
	pastGrad := ryugo.InOklch(ui.LinearGradient{Angle: 180, From: cl.Accent.Alpha(0.72), To: cl.Accent.Alpha(0.32)})
	gridCol := cl.Text.Alpha(map[bool]float32{true: 0.07, false: 0.06}[t.Dark])
	card := ui.Column(c.Key("chart-card")).FillWidth().Padding(16, 18).Gap(8)
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		box := ui.Box(c.Key("chart")).FillWidth().Height(168).Label(locales.EditorWordsWrittenLast30())
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			const gap = 4
			left := float32(36)
			plotW := r.W - left
			w := max(float32(3), (plotW-gap*29)/30)
			plot := r.H - 24
			// subtle 0%, 50%, 100% horizontal reference lines with scale ticks
			for _, lv := range []struct {
				frac float32
				val  int
			}{{0, hi}, {0.5, hi / 2}, {1, 0}} {
				y := r.Y + plot*lv.frac
				p.Fill(ui.Rect{X: r.X + left, Y: y, W: plotW, H: 1}, gridCol, 0)
				if lv.val > 0 || lv.frac == 1 {
					sp := ui.Span{Text: strconv.Itoa(lv.val), Size: 10.5, Color: cl.Muted}
					tw, _ := p.MeasureText(0, sp)
					ly := max(r.Y, y-6)
					if lv.frac == 1 {
						ly = y - 10
					}
					p.RichText(r.X+max(0, left-tw-8), ly, tw+2, sp)
				}
			}
			if goal > 0 { // the goal's reference line
				y := r.Y + plot*(1-float32(goal)/float32(hi))
				p.Fill(ui.Rect{X: r.X + left, Y: y, W: plotW, H: 1.5}, cl.Down.Alpha(0.55), 1)
			}
			for i, n := range s.last {
				x := r.X + left + float32(i)*(w+gap)
				h := max(plot*float32(n)/float32(hi), map[bool]float32{true: 4, false: 0}[n > 0])
				br := rad(min(4, w/2))
				switch {
				case n == 0:
					p.Fill(ui.Rect{X: x, Y: r.Y + plot - 3, W: w, H: 3}, cl.Fill, rad(1.5))
				case i == 29:
					p.FillGradient(ui.Rect{X: x, Y: r.Y + plot - h, W: w, H: h}, todayGrad, br)
				default:
					p.FillGradient(ui.Rect{X: x, Y: r.Y + plot - h, W: w, H: h}, pastGrad, br)
				}
				if d := now.AddDate(0, 0, i-29); i%7 == 1 || i == 29 {
					col := cl.Muted
					if i == 29 {
						col = cl.Text2
					}
					sp := ui.Span{Text: dayMonth(d), Size: 11, Color: col}
					tw, _ := p.MeasureText(0, sp)
					p.RichText(min(max(x+w/2-tw/2, r.X+left), r.X+r.W-tw), r.Y+plot+7, tw+2, sp)
				}
			}
		})
	})
}
