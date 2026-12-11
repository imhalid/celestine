package main

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Under a day of the journal (#552): the tasks due that day, tickable where they are, and under today's the overdue
// ones, under a heading of their own (#687); and the pages of the journal for the same day in earlier years. The daily review in one place.
// Each is folded by its heading, which the settings keep; the settings turn both off.

// dayFoldTasks, dayFoldOverdue and dayFoldYears are the sections under a day, as the settings keep them folded.
const (
	dayFoldTasks   = "tasks"
	dayFoldOverdue = "overdue"
	dayFoldYears   = "years"
)

// dayTasks are the tasks of other pages due on day; and when day is today, overdue are the open ones due before
// it, but for those of a locked page, a past day of the journal, which cannot be ticked off anywhere (#687).
func dayTasks(all []taskItem, p *Page, day, today time.Time) (due, overdue []taskItem) {
	for _, k := range all {
		if k.page == p || k.due.IsZero() {
			continue
		}
		d := time.Date(k.due.Year(), k.due.Month(), k.due.Day(), 0, 0, 0, 0, time.Local) // the day it names, here
		switch {
		case d.Equal(day):
			due = append(due, k)
		case day.Equal(today) && !k.done && d.Before(day) && (k.page == nil || k.page.Locked == ""):
			overdue = append(overdue, k)
		}
	}
	return due, overdue
}

// onThisDay are the pages of journal c for the month and day of day in earlier years, the latest first.
func onThisDay(c *Collection, day time.Time) []*Page {
	var out []*Page
	for _, q := range c.All() {
		if d := dayOf(q); d.Month() == day.Month() && d.Day() == day.Day() && d.Year() < day.Year() {
			out = append(out, q)
		}
	}
	slices.SortStableFunc(out, func(x, y *Page) int { return dayOf(y).Compare(dayOf(x)) })
	return out
}

// dayExtras is what a day of the journal shows under its text, while the settings have it.
func (a *app) dayExtras(c *ui.Context, pn *paneState, p *Page) {
	pn.dayH = 0
	if a.settings.NoDayExtras || p == nil || p.Coll == nil || !p.Coll.Journal {
		return
	}
	day, today := dayOf(p), startOfDay(a.clock().In(time.Local))
	tasks, overdue := dayTasks(a.allTasks(false), p, day, today)
	years := onThisDay(p.Coll, day)
	if len(tasks) == 0 && len(overdue) == 0 && len(years) == 0 {
		return
	}
	cl := ryugo.From(c).Colors
	wave := a.onWave()
	box := ui.Column(c.Key("day-extras")).FillWidth().Gap(2).Padding(14, 0, 0, 0)
	box.Children(func() {
		if wave {
			ui.Box(c.Key("day-line")).FillWidth().Height(1).LinearGradient(lightLine(0.32)).Margin(0, 0, 12, 0)
		} else {
			ui.Box(c.Key("day-line")).FillWidth().Height(1).Background(cl.Hairline).Margin(0, 0, 10, 0)
		}
		if len(tasks) > 0 && a.daySection(c, pn, dayFoldTasks, locales.JournalDayTasks(len(tasks))) {
			ui.Column(c.Key("day-tasks-body")).FillWidth().Gap(2).Transition(xmbRise).Children(func() {
				for _, k := range tasks {
					a.taskRow(c, cl, pn, k)
				}
			})
		}
		if len(overdue) > 0 && a.daySection(c, pn, dayFoldOverdue, locales.JournalDayOverdue(len(overdue))) {
			ui.Column(c.Key("day-overdue-body")).FillWidth().Gap(2).Transition(xmbRise).Children(func() {
				for _, k := range overdue {
					a.taskRow(c, cl, pn, k)
				}
			})
		}
		if len(years) > 0 && a.daySection(c, pn, dayFoldYears, locales.JournalOnThisDay()) {
			ui.Column(c.Key("day-years-body")).FillWidth().Gap(2).Transition(xmbRise).Children(func() {
				for _, q := range years {
					q := q
					row := ui.Row(c.Key("otd:"+q.Dir)).FillWidth().Padding(6, 8).Gap(10).Radius(rad(8)).AlignItems(ui.Center).
						Focusable().FocusRing(false).Label(locales.CommonLinkLabel(q.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					a.footStop(c, pn, row)
					lit := row.Hovered() || xmbShowsFocus(c, row)
					if wave {
						xmbFocusLit(c, "day-otd", row, lit, rad(8))
					} else if lit {
						row.Background(cl.Fill)
					}
					a.contextOn(row, func() []menuItem { return a.pageMenu(q, false) })
					row.Children(func() {
						ui.Text(c, strconv.Itoa(dayOf(q).Year())).FontSize(12.5).FontWeight(600).TextColor(cl.Muted).Font(monoStack)
						ui.Text(c, q.Title).FontSize(14).TextColor(cl.Text).MaxLines(1).Shrink(1).Grow(1)
					})
					menuKey := row.Focused() && (row.Shortcut(ui.Shift, ui.KeyEnter) || row.Shortcut(0, ui.KeyContextMenu))
					if menuKey {
						b := row.LayoutBounds()
						a.showContext(b.X+14, b.Y+b.H, a.pageMenu(q, false))
					}
					chosen := row.Focused() && !menuKey && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace))
					if row.Clicked() || chosen {
						a.openIn(pn, q)
					}
				}
			})
		}
	})
	pn.dayH = box.LayoutBounds().H
}

// daySection is the heading of a section under a day, which folds it and unfolds it; it reports whether the
// section is open.
func (a *app) daySection(c *ui.Context, pn *paneState, key, title string) bool {
	cl := ryugo.From(c).Colors
	open := !slices.Contains(a.settings.DayFold, key)
	head := ui.Row(c.Key("day-head:"+key)).Padding(6, 6, 4, 6).Gap(6).AlignItems(ui.Center).Radius(rad(6)).
		Focusable().FocusRing(false).Role(ui.RoleDisclosure).Label(title).Expanded(open).Cursor(ui.CursorPointer)
	a.footStop(c, pn, head)
	lit := head.Hovered() || xmbShowsFocus(c, head)
	if a.onWave() {
		xmbFocusLit(c, "day-head", head, lit, rad(6))
	} else if lit {
		head.Background(cl.Fill)
	}
	rot := head.AnimateTo("open", map[bool]float32{true: 90}[open], crossRowGlide)
	head.Children(func() {
		ui.Icon(c, iconChevron).Width(12).Height(12).TextColor(cl.Muted).Rotate(rot)
		tx := ui.Text(c, title).FontSize(12.5).FontWeight(560).TextColor(cl.Muted)
		if a.onWave() && lit {
			xmbBloom(tx.TextColor(crossInk))
		}
	})
	if head.Clicked() || head.Focused() && (head.Shortcut(0, ui.KeyEnter) || head.Shortcut(0, ui.KeySpace)) {
		if open {
			a.settings.DayFold = append(a.settings.DayFold, key)
		} else {
			a.settings.DayFold = slices.DeleteFunc(a.settings.DayFold, func(k string) bool { return k == key })
		}
		a.saveSettings()
		open = !open
	}
	return open
}
