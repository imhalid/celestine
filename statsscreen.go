package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The page of figures: a screen of the window, like the settings - writing, use, the library and what
// the figures are. It opens from ⌘P ("İstatistikler"), is in the history, and can be in a pane of its own.

var iconStats = icon(`<path d="M5 20V11M12 20V5M19 20v-7"/>`)

// openStats shows the page of figures in the active pane.
func (a *app) openStats() { a.openStatsIn(a.pane()) }

func (a *app) openStatsIn(pn *paneState) {
	if pn.statsScreen {
		return
	}
	if pn == a.pane() {
		a.flush()
	}
	pn.statsScreen, pn.profileScreen, pn.settingsOpen, pn.coll, pn.tag, pn.trashOpen, pn.tasksOpen, pn.searchOpen = true, false, false, nil, "", false, false, false
	pn.filesOpen = false
	a.statCache = libStats{}
	a.statCacheAt = time.Time{}
	a.statLoading = false
	a.visitIn(pn)
}

// closeStats goes back to where the page was opened from.
func (a *app) closeStats() {
	if !a.step(-1) {
		a.pane().statsScreen = false
	}
}

// libStatsNow is the library's figures, read again at most every ten seconds, and only when the library changed since
// they were: they took half a second at every ten for a library of 10 000 pages left on the screen (#201).
func (a *app) libStatsNow() libStats {
	gen := PagesGen.Load() + SavesGen.Load() + a.libWrites()
	if a.statCacheAt.IsZero() || gen != a.statCacheGen && a.clock().Sub(a.statCacheAt) > 10*time.Second {
		a.statCache, a.statCacheAt, a.statCacheGen = a.libraryStats(), a.clock(), gen
	}
	return a.statCache
}

// statTile is an elevated KPI card showing a figure and its label.
func statTile(c *ui.Context, key, label, value string) {
	statTileTint(c, key, label, value, ui.Color{})
}

// statTileTint is a KPI card optionally accented with a subtle colored wash and indicator dot.
func statTileTint(c *ui.Context, key, label, value string, tint ui.Color) {
	label = msg(label)
	cl := ryugo.From(c).Colors
	card := ui.Column(c.Key(key)).Grow(1).MinWidth(116).Padding(14, 16).Gap(4)
	if tint.A > 0 {
		accentHeroCard(c, card, tint, rad(14))
	} else {
		elevatedCard(c, card, rad(14))
	}
	card.Children(func() {
		ui.Text(c, value).FontSize(24).FontWeight(750).TextColor(cl.Text).MaxLines(1)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if tint.A > 0 {
				ui.Box(c).Size(6, 6).Radius(3).Background(tint).Shrink(0)
			}
			ui.Text(c, label).FontSize(12).FontWeight(520).TextColor(cl.Muted).MaxLines(1)
		})
	})
}

// statHead is a section's title and what it counts.
func statHead(c *ui.Context, title, note string) {
	statSectionHead(c, "", nil, ui.Color{}, title, note)
}

// statSectionHead is a chapter heading on the statistics screen, optionally paired with a colored icon badge.
func statSectionHead(c *ui.Context, key string, glyph *ui.SVG, col ui.Color, title, note string) {
	title, note = msg(title), msg(note)
	cl := ryugo.From(c).Colors
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Padding(14, 0, 2, 0).Children(func() {
		if glyph != nil && col.A > 0 {
			iconBadge(c, "st-sec:"+key, glyph, col, 28, 0.55)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(17).FontWeight(700).TextColor(cl.Text)
			if note != "" {
				ui.Text(c, note).FontSize(ryugo.FsSm).TextColor(cl.Muted).Wrap()
			}
		})
	})
}

// statListCard wraps a titled ranked list in an elevated card.
func statListCard(c *ui.Context, key, title string, rows []count, empty string, open func(count)) {
	cl := ryugo.From(c).Colors
	card := ui.Column(c.Key("card:"+key)).Grow(1).MinWidth(0).Padding(14, 16).Gap(10)
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		ui.Text(c, title).FontSize(13.5).FontWeight(650).TextColor(cl.Text)
		statList(c, key, rows, empty, open)
	})
}

// statList is a list of names and numbers, with a soft OKLCH gradient bar behind each row.
func statList(c *ui.Context, key string, rows []count, empty string, open func(count)) {
	t := ryugo.From(c)
	cl := t.Colors
	if len(rows) == 0 {
		ui.Text(c, empty).FontSize(13).TextColor(cl.Muted)
		return
	}
	hi := 1
	for _, r := range rows {
		hi = max(hi, r.N)
	}
	barGrad := ryugo.InOklch(ui.LinearGradient{Angle: 90,
		From: cl.Accent.Alpha(map[bool]float32{true: 0.24, false: 0.16}[t.Dark]),
		To:   cl.Accent.Alpha(map[bool]float32{true: 0.10, false: 0.06}[t.Dark])})
	ui.Column(c.Key(key)).FillWidth().Gap(4).Children(func() {
		for i, r := range rows {
			r := r
			row := ui.Row(c.Key(key+":"+strconv.Itoa(i))).FillWidth().Height(31).Padding(0, 10).Gap(10).Radius(rad(8)).AlignItems(ui.Center).Label(r.Name).
				Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
			if open != nil {
				row.Role(ui.RoleButton).Cursor(ui.CursorPointer)
				if row.Hovered() {
					row.Border(1, cl.Accent.Alpha(0.28))
				} else {
					row.Border(1, cl.Text.Alpha(0))
				}
			}
			frac := float32(r.N) / float32(hi)
			row.Draw(func(p *ui.Painter, rc ui.Rect) {
				p.Fill(rc, cl.Fill.Alpha(0.35), rad(8))
				p.FillGradient(ui.Rect{X: rc.X, Y: rc.Y, W: max(float32(6), rc.W*frac), H: rc.H}, barGrad, rad(8))
			})
			row.Children(func() {
				ui.Text(c, r.Name).FontSize(13).FontWeight(520).TextColor(cl.Text).MaxLines(1).Grow(1).MinWidth(0)
				ui.Text(c, strconv.Itoa(r.N)).FontSize(12.5).FontWeight(650).TextColor(cl.Text2).Shrink(0)
			})
			if open != nil && row.Clicked() {
				open(r)
			}
		}
	})
}

// heatRamp returns a 4-step perceptual OKLCH ramp from soft to vivid accent for heatmaps.
func heatRamp(c *ui.Context) [4]ui.Color {
	t := ryugo.From(c)
	cl := t.Colors
	base := cl.Fill
	if t.Dark {
		return [4]ui.Color{
			ryugo.Mix(base, cl.Accent, 0.28),
			ryugo.Mix(base, cl.Accent, 0.52),
			ryugo.Mix(base, cl.Accent, 0.76),
			ryugo.Mix(cl.Accent, ui.RGB(255, 255, 255), 0.14),
		}
	}
	return [4]ui.Color{
		cl.Accent.Alpha(0.24),
		cl.Accent.Alpha(0.46),
		cl.Accent.Alpha(0.72),
		cl.Accent,
	}
}

func statHeatColor(c *ui.Context, ramp [4]ui.Color, n, hi int) ui.Color {
	if n <= 0 || hi <= 0 {
		return ryugo.From(c).Colors.Fill
	}
	frac := float32(n) / float32(hi)
	switch {
	case frac < 0.25:
		return ramp[0]
	case frac < 0.50:
		return ramp[1]
	case frac < 0.75:
		return ramp[2]
	default:
		return ramp[3]
	}
}

// statsView is the page.
func (a *app) statsView(c *ui.Context, pn *paneState) {
	cl := ryugo.From(c).Colors
	s := a.stats()
	now := startOfDay(a.clock())
	weekFrom := weekStart(now)
	// the scroll bar is the window's: the page is as wide as the area, its column is centered inside it
	ui.Column(c).Fill().Gap(12).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(viewMax).Gap(12).Padding(4, 0, 0, 0).Children(func() {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
					iconBadge(c, "stats-hero-badge", iconStats, cl.Accent, 44, 0.85)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, locales.CommonStatistics()).FontSize(28).FontWeight(750).TextColor(cl.Text)
						ui.Text(c, locales.StatsWritingUseAllStays()).FontSize(13.5).TextColor(cl.Muted)
					})
					on := !a.settings.NoStats
					pill := ui.Row(c.Key("stats-collect-pill")).Gap(9).Padding(7, 12).AlignItems(ui.Center).Shrink(0)
					elevatedCard(c, pill, rad(20))
					pill.Children(func() {
						dot := cl.Down
						if !on {
							dot = cl.Muted
						}
						ui.Box(c).Size(7, 7).Radius(4).Background(dot).Shrink(0)
						ui.Text(c, locales.StatsCollect()).FontSize(13).FontWeight(540).TextColor(cl.Text2)
						ryugo.Switch(c.Key("stats-on"), &on, ryugo.SwitchOptions{}).Label(locales.CommonCollectStatistics())
					})
					if on != !a.settings.NoStats {
						a.settings.NoStats = !on
						a.saveSettings()
					}
				})
				ui.Box(c.Key("stats-head-rule")).FillWidth().Height(1).Background(cl.Text.Alpha(0.07))
			})
		})
		a.scrolledPane(c, pn, "stats-scroll", nil, ui.Scroll(c.Key("stats-scroll")).FillWidth().Grow(1).MinHeight(0), func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Column(c.Key("stats-body")).FillWidth().MaxWidth(viewMax).Gap(14).Padding(2, 4, 44, 0).Children(func() {
					if a.statCacheAt.IsZero() && !a.statLoading { // the screen first, then the figures: opening is never the wait
						a.statLoading = true
						ui.Text(c, locales.StatsCalculating()).FontSize(13).TextColor(cl.Muted)
						c.Invalidate()
						return
					}
					if a.settings.NoStats {
						warn := ui.Row(c.Key("stats-off-banner")).FillWidth().Padding(12, 16).Gap(10).AlignItems(ui.Center)
						accentHeroCard(c, warn, cl.Warn, rad(14))
						warn.Children(func() {
							ui.Box(c).Size(8, 8).Radius(4).Background(cl.Warn).Shrink(0)
							ui.Text(c, locales.StatsStatisticsAreOffNothing()).FontSize(13).FontWeight(540).TextColor(cl.Text).Wrap()
						})
					}
					a.statsWriting(c, cl, s, weekFrom, now)
					a.statsUse(c, cl, now, weekFrom)
					a.statsLibrary(c, cl)
					a.statsData(c, cl)
				})
			})
		})
	})
}

func (a *app) statsWriting(c *ui.Context, cl ryugo.Colors, s writingStats, weekFrom, now time.Time) {
	statSectionHead(c, "writing", iconPen, ui.Hex("#2F80ED"), locales.StatsWriting(), locales.StatsWritingHelp())
	ui.Row(c.Key("st-tiles")).FillWidth().Gap(10).Wrap().Children(func() {
		statTileTint(c, "st-today", locales.StatsToday(), strconv.Itoa(s.today), cl.Accent)
		statTile(c, "st-week", locales.StatsThisWeek(), strconv.Itoa(s.week))
		statTile(c, "st-month", locales.StatsThisMonth(), strconv.Itoa(s.month))
		streakTint := ui.Color{}
		if s.streak > 0 {
			streakTint = ui.Hex("#F59E0B")
		}
		statTileTint(c, "st-streak", locales.StatsDaysRow(), strconv.Itoa(s.streak), streakTint)
		statTile(c, "st-best", locales.StatsBestDay(), strconv.Itoa(s.best))
		statTile(c, "st-total", locales.StatsTotal(), strconv.Itoa(s.total))
	})
	// Daily goal progress & target inside one cohesive card
	goal := a.settings.WriteGoal
	goalCard := ui.Column(c.Key("goal-card")).FillWidth().Padding(16, 18).Gap(10)
	if goal > 0 {
		tint := cl.Accent
		if s.today >= goal {
			tint = cl.Down
		}
		accentHeroCard(c, goalCard, tint, rad(16))
	} else {
		elevatedCard(c, goalCard, rad(16))
	}
	goalCard.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
				if goal > 0 {
					ui.Text(c, locales.StatsDailyGoalProgress(s.today, goal)).FontSize(14.5).FontWeight(650).TextColor(cl.Text)
				} else {
					ui.Text(c, locales.StatsDailyGoalWords()).FontSize(14).FontWeight(620).TextColor(cl.Text)
				}
				if goal > 0 {
					switch {
					case s.today >= goal:
						ui.Text(c, locales.StatsGoalReached()).FontSize(12.5).FontWeight(640).TextColor(cl.Down)
					default:
						ui.Text(c, locales.StatsWordsLeft(goal-s.today)).FontSize(12.5).TextColor(cl.Muted)
					}
				}
			})
			ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				if goal > 0 {
					ui.Text(c, locales.StatsDailyGoalWords()).FontSize(12.5).TextColor(cl.Muted)
				}
				g := goal
				a.countField(c, "write-goal", &g, locales.StatsDailyGoal2()).Width(116)
				if g != a.settings.WriteGoal {
					a.settings.WriteGoal = g
					a.saveSettings()
				}
			})
		})
		if goal > 0 {
			frac := float32(min(s.today, goal)) / float32(goal)
			barCol := cl.Accent
			if s.today >= goal {
				barCol = cl.Down
			}
			barGrad := ryugo.InOklch(ui.LinearGradient{Angle: 90, From: barCol, To: ryugo.Mix(barCol, ui.RGB(255, 255, 255), 0.24)})
			ui.Box(c.Key("goal-bar")).FillWidth().Height(10).Radius(rad(5)).Background(cl.Well).Border(1, cl.WellBorder).Draw(func(p *ui.Painter, r ui.Rect) {
				if frac > 0 {
					p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: max(float32(10), r.W*frac), H: r.H}, barGrad, rad(5))
				}
			})
			if s.today < goal && s.streak > 0 {
				ui.Text(c, locales.StatsStreakNote(s.streak, s.streak+1)).FontSize(12).TextColor(cl.Muted)
			}
		}
	})
	a.writingChart(c, cl, s)
	a.yearHeatCard(c, cl, now)
	grid, best, hi := a.hourGrid()
	a.hourHeatCard(c, cl, grid, best, hi)
	ses := a.writingSessions()
	long, wpm, avg := sessionStats(ses)
	statSectionHead(c, "sessions", iconEditing, ui.Hex("#F2683A"), locales.StatsWritingSessions(), locales.StatsSessionsHelp())
	ui.Row(c.Key("ses-tiles")).FillWidth().Gap(10).Wrap().Children(func() {
		statTile(c, "ses-n", locales.StatsSessions(), strconv.Itoa(len(ses)))
		statTile(c, "ses-long", map[bool]string{true: locales.StatsLongestSessionWords(long.Words), false: locales.StatsLongestSession()}[long.Secs > 0], map[bool]string{true: duration(long.Secs), false: "—"}[long.Secs > 0])
		statTile(c, "ses-wpm", locales.StatsAverageSpeed(), map[bool]string{true: locales.StatsWordsPerMinute(int(wpm)), false: "—"}[wpm > 0])
		statTile(c, "ses-avg", locales.StatsAverageLength(), map[bool]string{true: locales.StatsAvgMinutes(strconv.FormatFloat(avg, 'f', 1, 64)), false: "—"}[avg > 0])
	})
	statHead(c, locales.StatsWhereIWrite(), "")
	if tags := top(a.sumBy(func(u *dayUse) map[string]int { return u.Tags }), 6); len(tags) > 0 {
		statListCard(c, "by-tag", locales.CommonTags(), tags, "", nil)
	}
	ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
		statListCard(c, "by-coll", locales.StatsCollections(), top(a.writtenIn(false), 6), locales.StatsNoneYet(), nil)
		var rows []count
		for _, e := range top(a.writtenIn(true), 6) {
			if p := a.pageAt(e.Name); p != nil {
				rows = append(rows, count{p.Title, e.N})
			}
		}
		statListCard(c, "by-page", locales.StatsMostWrittenPages(), rows, locales.StatsNoneYet(), func(r count) {
			for _, e := range top(a.writtenIn(true), 12) {
				if p := a.pageAt(e.Name); p != nil && p.Title == r.Name {
					a.open(p)
					return
				}
			}
		})
	})
}

// pageAt is the page of a folder, or nil.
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

func (a *app) statsUse(c *ui.Context, cl ryugo.Colors, now, weekFrom time.Time) {
	statSectionHead(c, "use", iconStats, ui.Hex("#A55EEA"), locales.StatsUse(), locales.StatsUseHelp())
	opened := func(u *dayUse) int { return u.Opened }
	created := func(u *dayUse) int { return u.Created }
	deleted := func(u *dayUse) int { return u.Deleted }
	searches := func(u *dayUse) int { return u.Searches }
	ui.Row(c.Key("use-tiles")).FillWidth().Gap(10).Wrap().Children(func() {
		statTile(c, "use-today", locales.StatsUsedToday(), duration(a.activeOver(now, now)))
		statTile(c, "use-week", locales.StatsUsedThisWeek(), duration(a.activeOver(weekFrom, now)))
		statTile(c, "use-open", locales.StatsOpenedThisWeek(), strconv.Itoa(a.useOver(weekFrom, now, opened)))
		statTile(c, "use-new", locales.StatsNewThisWeek(), strconv.Itoa(a.useOver(weekFrom, now, created)))
		statTile(c, "use-del", locales.StatsDeletedThisWeek(), strconv.Itoa(a.useOver(weekFrom, now, deleted)))
		statTile(c, "use-search", locales.StatsSearchesThisWeek(), strconv.Itoa(a.useOver(weekFrom, now, searches)))
	})
	ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
		cmds := top(a.usage.Cmds, 8)
		for i := range cmds { // kept by what the command is, shown in the window's language
			cmds[i].Name = msg(cmds[i].Name)
		}
		statListCard(c, "by-cmd", locales.StatsMostUsedCommands(), cmds, locales.StatsNoCommandsYet(), nil)
		var rows []count
		for _, e := range top(a.usage.Opens, 8) {
			if p := a.pageAt(e.Name); p != nil {
				rows = append(rows, count{p.Title, e.N})
			}
		}
		statListCard(c, "by-open", locales.StatsMostOpenedPages(), rows, locales.StatsNoneYet(), func(r count) {
			for _, e := range top(a.usage.Opens, 16) {
				if p := a.pageAt(e.Name); p != nil && p.Title == r.Name {
					a.open(p)
					return
				}
			}
		})
	})
	var timed []count
	for _, e := range top(a.sumBy(func(u *dayUse) map[string]int { return u.PageSecs }), 6) {
		if p := a.pageAt(e.Name); p != nil {
			timed = append(timed, count{p.Title + " · " + duration(e.N), e.N})
		}
	}
	if len(timed) > 0 {
		statListCard(c, "by-time", locales.StatsPagesYouSpentMost(), timed, "", nil)
	}
	if a.statUnusedAt != a.statCacheAt { // with the library's figures, not at every frame: the commands each (#204)
		a.statUnused, a.statUnusedAt = a.unusedFeatures(6), a.statCacheAt
	}
	if un := a.statUnused; len(un) > 0 {
		hint := ui.Row(c.Key("st-unused")).FillWidth().Padding(12, 16).AlignItems(ui.Center)
		elevatedCard(c, hint, rad(14))
		hint.Children(func() {
			ui.Text(c, locales.StatsNeverUsedList(strings.Join(un, " · "))).FontSize(12.5).TextColor(cl.Muted).Wrap()
		})
	}
}

// unusedFeatures are n of the commands that have not been run, for a hint to look at them.
func (a *app) unusedFeatures(n int) []string {
	var out []string
	seen := map[string]bool{}
	for _, it := range a.commands() {
		if it.kind != palCommand || it.off != "" {
			continue
		}
		id, _, _ := strings.Cut(it.id, ": ")
		if seen[id] || a.usage.Cmds[it.id] > 0 || a.usage.Cmds[id] > 0 || strings.Contains(it.id, "Yedekten") || strings.Contains(it.id, "→") {
			continue
		}
		seen[id] = true
		out = append(out, msg(id))
		if len(out) >= n {
			break
		}
	}
	return out
}

func (a *app) statsLibrary(c *ui.Context, cl ryugo.Colors) {
	l := a.libStatsNow()
	statSectionHead(c, "lib", iconLibrary, ui.Hex("#2FB36B"), locales.CommonLibrary(), "")
	ui.Row(c.Key("lib-tiles")).FillWidth().Gap(10).Wrap().Children(func() {
		statTile(c, "lib-coll", locales.CommonCollections(), strconv.Itoa(l.Collections))
		statTile(c, "lib-pages", locales.CommonPages(), strconv.Itoa(l.Pages))
		statTile(c, "lib-words", locales.StatsWords2(), strconv.Itoa(l.Words))
		statTile(c, "lib-tags", locales.CommonTags2(), strconv.Itoa(l.Tags))
		statTile(c, "lib-links", locales.StatsLinks(), strconv.Itoa(l.Links))
		statTile(c, "lib-tasks", locales.StatsTasks(), strconv.Itoa(l.Tasks))
	})
	if l.Oldest != nil && l.Newest != nil {
		meta := ui.Row(c.Key("lib-meta")).FillWidth().Padding(10, 16).AlignItems(ui.Center)
		elevatedCard(c, meta, rad(12))
		meta.Children(func() {
			ui.Text(c, locales.StatsOldestNewest(l.Oldest.Title, shortDate(l.Oldest.Modified), l.Newest.Title, dateTime(l.Newest.Modified, false))).FontSize(12.5).TextColor(cl.Muted).Wrap()
		})
	}
	statListCard(c, "big-pages", locales.StatsBiggestPages(), l.Biggest, locales.StatsNoPages(), nil)
	statSectionHead(c, "health", iconCheck, ui.Hex("#1FA9B8"), locales.StatsLibraryHealth(), locales.StatsHealthHelp())
	healthRow := func(key, title string, pages []*Page) {
		ui.Column(c.Key("hl:" + key)).FillWidth().Gap(8).Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				dot := cl.Down
				if len(pages) > 0 {
					dot = cl.Warn
				}
				ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0)
				if len(pages) == 0 {
					ui.Text(c, locales.StatsHealthNone(title)).FontSize(13.5).FontWeight(540).TextColor(cl.Down)
				} else {
					ui.Text(c, locales.StatsHealthCount(title, len(pages))).FontSize(13.5).FontWeight(620).TextColor(cl.Warn)
				}
			})
			if len(pages) == 0 {
				return
			}
			var rows []count
			for i, p := range pages {
				if i >= 6 {
					break
				}
				rows = append(rows, count{p.Title, 1})
			}
			ui.Row(c.Key(key)).FillWidth().Gap(6).Wrap().Padding(0, 0, 0, 17).Children(func() {
				for i, r := range rows {
					p := pages[i]
					b := ui.Row(c.Key(key+":"+strconv.Itoa(i))).Padding(5, 11).Radius(rad(8)).Background(cl.Well).Border(1, cl.WellBorder).
						Label(r.Name).Role(ui.RoleButton).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
					if b.Hovered() {
						b.Background(cl.Accent.Alpha(0.12)).Border(1, cl.Accent.Alpha(0.32))
					}
					b.Children(func() { ui.Text(c, r.Name).FontSize(12.5).FontWeight(520).TextColor(cl.Text).MaxLines(1) })
					if b.Clicked() {
						a.open(p)
					}
				}
				if len(pages) > len(rows) {
					ui.Text(c, locales.StatsMore(len(pages)-len(rows))).FontSize(12).TextColor(cl.Muted)
				}
			})
		})
	}
	settingGroup(c, "st-health-card",
		func() { healthRow("orph", locales.StatsOrphans(), l.Orphans) },
		func() { healthRow("empty", locales.StatsEmptyPages(), l.Empty) },
		func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
					dot := cl.Down
					if len(l.Broken) > 0 {
						dot = cl.Warn
					}
					ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0)
					if len(l.Broken) == 0 {
						ui.Text(c, locales.StatsBrokenLinksNone()).FontSize(13.5).FontWeight(540).TextColor(cl.Down)
					} else {
						ui.Text(c, locales.StatsBrokenLinkCount(len(l.Broken))).FontSize(13.5).FontWeight(620).TextColor(cl.Warn)
					}
				})
				if len(l.Broken) > 0 {
					statList(c, "broken", l.Broken, "", nil)
				}
			})
		},
		func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				dot := cl.Down
				if len(l.Dupes) > 0 {
					dot = cl.Warn
				}
				ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0)
				if len(l.Dupes) == 0 {
					ui.Text(c, locales.StatsPagesWithSameTitle()).FontSize(13.5).FontWeight(540).TextColor(cl.Down)
				} else {
					ui.Text(c, locales.StatsSameTitleList(strings.Join(l.Dupes, ", "))).FontSize(13.5).TextColor(cl.Warn).Wrap()
				}
			})
		},
	)
}

func (a *app) statsData(c *ui.Context, cl ryugo.Colors) {
	statSectionHead(c, "data", iconUpdate, ui.Hex("#6B7A90"), locales.StatsData(), locales.StatsDataHelp())
	card := ui.Column(c.Key("stats-data-card")).FillWidth().Padding(16, 18).Gap(12)
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		ui.Row(c.Key("stats-actions")).FillWidth().Gap(8).Wrap().Children(func() {
			if ryugo.Button(c.Key("st-csv"), locales.StatsExportCSV(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				a.sayDone(a.exportStatsCSV())
			}
			if ryugo.Button(c.Key("st-json"), locales.StatsExportJSON(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				a.sayDone(a.exportStatsJSON())
			}
			if ryugo.Button(c.Key("st-week-md"), locales.StatsWriteWeek(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Soft}).Clicked() {
				a.writeWeekSummary()
			}
			label := locales.StatsReset()
			opts := ryugo.ButtonOptions{Size: ryugo.Sm}
			if a.statReset {
				label = locales.StatsResetConfirm()
				opts = ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Up, Variant: ryugo.Soft}
			}
			if ryugo.Button(c.Key("st-reset"), label, opts).Clicked() {
				if a.statReset {
					a.resetUsage()
					a.statReset = false
					a.say(toastOK, locales.StatsCleared())
				} else {
					a.statReset = true
				}
			}
		})
		ui.Text(c, locales.StatsHowCountedWordPiece()).FontSize(12).TextColor(cl.Muted).Wrap()
	})
}

// writeWeekSummary puts the week's summary at the end of today's page of the journal.
func (a *app) writeWeekSummary() {
	md := a.weekSummary()
	p, err := a.todayPage()
	if err != nil {
		a.say(toastErr, locales.CommonDidntWork(err.Error()))
		return
	}
	a.open(p)
	pn := a.pane()
	if pn.doc == nil {
		return
	}
	n := pn.doc.Text().Len()
	pn.doc.SetSelection(n, n)
	pn.doc.InsertText("\n")
	pn.doc.Insert(a.parsePage(p, encodeBody(importMarkdown(md))))
	a.say(toastOK, locales.StatsWeekAdded())
}

// yearHeatCard wraps the yearly writing heatmap in an elevated card with a 5-step OKLCH intensity legend.
func (a *app) yearHeatCard(c *ui.Context, cl ryugo.Colors, now time.Time) {
	ramp := heatRamp(c)
	card := ui.Column(c.Key("year-heat-card")).FillWidth().Padding(16, 18).Gap(12)
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, locales.StatsYear()).FontSize(15).FontWeight(680).TextColor(cl.Text)
				ui.Text(c, locales.StatsYearHelp()).FontSize(12.5).TextColor(cl.Muted)
			})
			ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(10, 10).Radius(rad(3)).Background(cl.Fill)
				for _, col := range ramp {
					ui.Box(c).Size(10, 10).Radius(rad(3)).Background(col)
				}
			})
		})
		a.yearHeat(c, cl, now)
	})
}

// yearHeat draws the year as a grid of days, a column a week, with a perceptual OKLCH color ramp.
func (a *app) yearHeat(c *ui.Context, cl ryugo.Colors, now time.Time) {
	hi := 1
	start := weekStart(now).AddDate(0, 0, -52*7)
	for d := start; !d.After(now); d = d.AddDate(0, 0, 1) {
		hi = max(hi, a.writtenOn(d))
	}
	ramp := heatRamp(c)
	ui.Box(c.Key("year-heat")).FillWidth().Height(7*15 + 2).Label(locales.StatsYearlyWritingHeatMap()).Draw(func(p *ui.Painter, r ui.Rect) {
		cell := min(float32(13), (r.W-52*2)/53)
		col := 0
		for d := start; !d.After(now); d = d.AddDate(0, 0, 1) {
			wd := weekIndex(d)
			if wd == 0 && !d.Equal(start) {
				col++
			}
			f := statHeatColor(c, ramp, a.writtenOn(d), hi)
			p.Fill(ui.Rect{X: r.X + float32(col)*(cell+2), Y: r.Y + float32(wd)*(cell+2), W: cell, H: cell}, f, rad(3))
		}
	})
}

// hourHeatCard wraps the weekday-by-hour heatmap in an elevated card with a highlighted peak-hour pill.
func (a *app) hourHeatCard(c *ui.Context, cl ryugo.Colors, grid [7][24]int, best [2]int, hi int) {
	card := ui.Column(c.Key("hour-heat-card")).FillWidth().Padding(16, 18).Gap(12)
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
				ui.Text(c, locales.StatsWhenDoIWrite()).FontSize(15).FontWeight(680).TextColor(cl.Text)
				ui.Text(c, locales.StatsHourHelp()).FontSize(12.5).TextColor(cl.Muted)
			})
			if hi > 0 {
				ui.Row(c).Padding(5, 11).Radius(rad(10)).Background(cl.Accent.Alpha(0.12)).Border(1, cl.Accent.Alpha(0.24)).Shrink(0).Children(func() {
					ui.Text(c, locales.StatsMostFruitful(dayName((firstWeekday()+time.Weekday(best[0]))%7, false), clockTime(time.Date(2000, 1, 1, best[1], 0, 0, 0, time.Local)), hi)).FontSize(12).FontWeight(580).TextColor(cl.Text)
				})
			}
		})
		a.hourHeat(c, cl, grid, hi)
		if hi == 0 {
			ui.Text(c, locales.StatsNoHourlyDataYet()).FontSize(12.5).TextColor(cl.Muted)
		}
	})
}

// hourHeat draws the weekday by hour grid with perceptual OKLCH cell colors.
func (a *app) hourHeat(c *ui.Context, cl ryugo.Colors, grid [7][24]int, hi int) {
	ramp := heatRamp(c)
	ui.Box(c.Key("hour-heat")).FillWidth().Height(7*19 + 22).Label(locales.StatsWordsWrittenByHour()).Draw(func(p *ui.Painter, r ui.Rect) {
		left := float32(36)
		cell := (r.W - left) / 24
		heads := weekdayHeads(false)
		for wd := 0; wd < 7; wd++ {
			sp := ui.Span{Text: heads[wd], Size: 11, Color: cl.Muted}
			p.RichText(r.X, r.Y+float32(wd)*19+3, left, sp)
			for h := 0; h < 24; h++ {
				f := statHeatColor(c, ramp, grid[wd][h], hi)
				p.Fill(ui.Rect{X: r.X + left + float32(h)*cell, Y: r.Y + float32(wd)*19, W: max(float32(2), cell-2.5), H: 16}, f, rad(4))
			}
		}
		for _, h := range []int{0, 6, 12, 18, 23} {
			sp := ui.Span{Text: pad(h, 2), Size: 10.5, Color: cl.Muted}
			p.RichText(r.X+left+float32(h)*cell, r.Y+7*19+5, 24, sp)
		}
	})
}
