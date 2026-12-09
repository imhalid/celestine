package main

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The cross (#698): the window's home, in place of a sidebar. The categories lie in a row across the window - the
// profile, the settings, the journal, the collections, the tasks, the tags, the files and the trash - and the items of
// the chosen one in a column under it, over the wave (crosswave.go). The cross does not move: the categories slide
// along its bar and the rows up and down its column. The chosen row sits just under the bar, larger and lit; the rows
// after it go down the window, and those before it over the bar. A collection, or a page with pages under it, is a
// folder that opens in place: the bar slides left, an arrow back to it shows, and its items take the column. An item
// opens its screen over the wave - a page's editor, a collection's table, the calendar - and ⌘\, the frame's button
// or ⌘[ come back to the cross as it was. The concept is iBox's PS3 theme's (internal/cross).
//
// Keys: ← → the category (← out of a folder), ↑ ↓ the row, Page Up and Page Down eight rows, Home and End the ends,
// Return opens (a row that opens nothing, its options), Space, the menu key or a right click the row's options on the
// panel at the right, as the PS3's △ did, Escape out of a folder or back to the first row.

// crossState is the cross's state (screenHome): the category chosen, the folders open in it, outermost first, and the
// row chosen in each column, kept while the app runs.
type crossState struct {
	crossCat     string
	crossFolders []string
	crossRows    map[string]int
	crossR       ui.Rect      // where the cross was laid out, last frame
	crossBuilt   int          // the rows of the column built, last frame: the debug card shows it
	crossMinute  int64        // the minute the window's top shows (crossTop)
	crossTick    time.Time    // when, in the window's time, the next minute's frame is due (crossTop)
	crossPick    *crossPicker // a setting's values open on the panel at the right, nil with none (crosssettings.go)
	crossBackAt  time.Time    // when the cross was come back to from a screen, in the window's time: its coming back (crossBack)
	crossLit     string       // the chosen row's key, and when, in the window's time, it was chosen: its light (crossfx.go)
	crossLitAt   time.Time
	crossChosen  string // the chosen row's words, last frame
	// crossChanged is the row whose setting took a new value, and when, in the window's time: its flash (crossfx.go)
	crossChanged   string
	crossChangedAt time.Time
	// crossIn is the column a move along the bar came to, when, in the window's time, and from which side, -1 the
	// left, 1 the right; crossEnter the one whose rows are still to be put a step aside, at its first frame, to come
	// in from there (crossRowMove)
	crossIn    string
	crossInAt  time.Time
	crossInDir float32
	crossEnter string
	// crossLeft is the categories whose columns were left along the bar and are still going, by when each was left,
	// in the window's time: as many as quick moves left, each going on from where it was (#712)
	crossLeft map[string]time.Time
	// crossOut is the columns of folders left, going, by their keys (the category's id and the folders): to the left
	// behind a folder opened, to the right as one is closed (#724)
	crossOut map[string]colOut
	// crossMovedAt is when, in the window's time, a row was last chosen up or down, and crossHurry whether it came
	// right after the one before it: the rows then slide together, with no ripple to fall behind
	crossMovedAt time.Time
	crossHurry   bool
}

// colOut is a folder's column going: when it was left, in the window's time, how far along the bar it goes, in
// steps, and its category and folders (a folder's key may hold a "/" of its own: they are not read back from the
// column's key).
type colOut struct {
	at      time.Time
	along   float32
	cat     string
	folders []string
}

// crossFold moves the column from, a folder's or its category's, out along the bar by out steps, and brings the
// column to in from in steps the other way (#724): into a folder the one left goes left behind it and the folder's
// comes from the right; out of it the other way. A column still going comes back from where it is.
func crossFold(cs *crossState, now time.Time, cat string, folders []string, from, to string, out, in float32) {
	if fx.still {
		return
	}
	if cs.crossOut == nil {
		cs.crossOut = map[string]colOut{}
	}
	cs.crossOut[from] = colOut{at: now, along: out, cat: cat, folders: slices.Clone(folders)}
	cs.crossIn, cs.crossInAt, cs.crossInDir = to, now, in
	if _, going := cs.crossOut[to]; going {
		delete(cs.crossOut, to)
		cs.crossEnter = ""
	} else {
		cs.crossEnter = to
	}
}

// crossCategory is a category of the bar; its items are made only while it is chosen.
type crossCategory struct {
	id    string
	label string
	glyph *ui.SVG
	items func() []crossItem
	enter func() // what is read again as it is chosen; nil for nothing
}

// crossItem is a row of the column: what opens a screen, or a folder of more rows.
type crossItem struct {
	key     string
	label   string
	sub     string
	act     func() // what Return does in place, the cross staying, with its own sound: a task ticked off
	toggle  int    // a switch's row: 1 on, 2 off, its On | Off under it as it is chosen; 0 for none
	glyph   *ui.SVG
	tint    *ui.Color
	wave    int                // a coloring of the wave, drawn as its square: 1 + its number, 0 for none
	open    func()             // what Return does; nil for a folder
	kids    func() []crossItem // a folder's rows
	menu    func() []menuItem  // what the item offers, Space or a right click
	rename  any                // the page or the collection the row renames in place
	flyPage *Page              // page whose title flies into the editor when opened from a sub-page folder
	setting bool               // a setting's row, which opens its values on the panel (crosssettings.go)
	late    bool               // a task past its day: a red mark at the row's left
	coin    int                // a task's coin for its picture (coinFace): 1 open, 2 done; 0 for none
	mark    bool               // a row of the settings: the wrench's disk at its picture's corner (crossGlyph)
}

var (
	// crossGlide is the bar's categories sliding along it, on the spring their columns ride (crossRowIn).
	crossGlide = ui.Animation{Spring: crossRowIn}
	// crossRowGlide is the rows of a setting's values on the panel sliding, and growing into the chosen one.
	crossRowGlide = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1)}
	// crossRowSlide is the rows sliding up and down the column: a spring that settles with a little give, each row
	// crossRowRipple later than the one nearer the chosen one (at most crossRowRipples of them), so that the column
	// moves as a ripple from the chosen row out rather than as one board.
	crossRowSlide = ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.14}
	// crossRowCross is a row going over the bar, or coming to be the chosen one: two rows and a half to go, slower, so
	// that it shrinks back behind the bar and grows again at the pace the others slide.
	crossRowCross = ui.SpringOptions{Duration: 620 * time.Millisecond, Bounce: 0.1}
	// crossRowGrow is a row growing into the chosen one, or back: with the slide, not ahead of it.
	crossRowGrow = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond}}
	// crossColumnIn is a column coming in, as a folder opens or a category is chosen: from a little right, faded.
	crossColumnIn = ui.ElementTransition{Duration: 240 * time.Millisecond, Ease: ui.EaseOut, Enter: &ui.Motion{X: 24, Opacity: 0}}
	// crossRowOut is how long a row of the column left takes to go as another category is chosen (crossRowsOut).
	crossRowOut = 300 * time.Millisecond
	// crossRowIn is a category sliding along the bar as one is chosen, and the rows of its column with it: a spring
	// that overshoots a little.
	crossRowIn = ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.16}
)

// A category chosen along the bar, the rows of its column ride with it, from where it was a step along the bar, and those
// of the one left with that one, a step the other way: the nearest the chosen row first and each one farther
// crossRowStagger after it, each fading in over crossRowFade, or out over crossRowOut.
const (
	crossBehindBlur  = 9    // how blurred a row is in the middle of the bar, in DIPs
	crossGoneBlur    = 5    // how blurred a row of a column left is as it is gone, in DIPs
	crossBehindScale = 0.78 // how big a row's picture is in the middle of the bar, gone back behind it
	crossRowRipple   = 22 * time.Millisecond
	crossRowRipples  = 6
	crossRowHurry    = 260 * time.Millisecond // moves closer than this apart are a key held or tapped fast: no ripple
	crossRowStagger  = 24 * time.Millisecond
	crossRowFade     = 160 * time.Millisecond
)

// The cross's ink: white words over the wave, a shadow under them to keep them read over its light colorings.
var (
	crossInk    = ui.RGB(255, 255, 255)
	crossShadow = ui.RGBA(0, 0, 0, 0.45)
)

// crossBloom is the shadow of a row's words as it is chosen, k from 0 to 1: the dark one under the words at rest, a
// white glow of alpha at whole, the PS3's bloom.
func crossBloom(k, alpha float32) ui.Color {
	return ui.RGBA(uint8(255*k), uint8(255*k), uint8(255*k), 0.45*(1-k)+alpha*k) // 0.45: crossShadow's
}

// atHome reports whether pn shows the cross: the home screen, or a page or a collection screen with nothing left in
// it (what was open went to the trash).
func (a *app) atHome(pn *paneState) bool {
	return pn.screen == screenHome || (pn.screen == screenPage && pn.page == nil) || (pn.screen == screenCollection && pn.coll == nil)
}

// comeHome goes back to the cross as the user asks it, with its sound: the home button, ⌘\, Escape.
func (a *app) comeHome() {
	if !a.atHome(a.pane()) {
		a.sound(cross.CueHome)
	}
	a.goHome()
}

// goHome shows the cross, as it was left.
func (a *app) goHome() {
	pn := a.pane()
	if pn.screen == screenHome {
		return
	}
	a.flush()
	pn.show(screenHome)
	pn.crossBackAt = a.frameNow
	a.visitIn(pn)
}

// crossShow shows the cross in pn at the category id, at its top, what it shows read again: what the trash, the tasks
// and the files commands do.
func (a *app) crossShow(pn *paneState, id string) {
	a.flush()
	pn.crossCat, pn.crossFolders, pn.crossPick = id, nil, nil
	for _, k := range a.crossCategories(nil) {
		if k.id == id && k.enter != nil {
			k.enter()
		}
	}
	if pn.screen != screenHome {
		pn.show(screenHome)
		a.visitIn(pn)
	}
}

// crossCategories are the categories of the bar, in their order.
func (a *app) crossCategories(c *ui.Context) []crossCategory {
	return []crossCategory{
		{"profile", locales.CrossProfile(), iconUser, a.crossProfile, nil},
		{"settings", locales.CommonSettings(), iconSettings, a.crossSettings, nil},
		{"journal", locales.CommonJournal(), iconCalendar, a.crossJournal, nil},
		{"collections", locales.CrossCollections(), iconStack, func() []crossItem { return a.crossCollections(ryugo.From(c)) }, nil},
		{"tasks", locales.CommonTasks(), iconTask, a.crossTasks, a.freshTasks},
		{"tags", locales.CrossTags(), iconTag, a.crossTags, nil},
		{"files", locales.FilesTitle(), iconFolder, a.crossFiles, a.loadVault},
		{"trash", locales.CommonTrash(), iconTrash, a.crossTrash, func() { a.trashItems = nil }},
	}
}

// crossProfile is the profile's column: the account, and the wave's colorings.
func (a *app) crossProfile() []crossItem {
	return []crossItem{
		{key: "account", label: locales.AccountAccount(), glyph: iconUser, act: a.openAccount},
		{key: "wave", label: locales.CrossBackground(), sub: waveName(a.settings.Wave), glyph: iconTheme, wave: a.settings.Wave + 1, kids: a.crossWaves},
	}
}

// crossWaves are the wave's colorings to choose from: Midnight, Twilight, the scenes and the month's, which the PS3's
// wave took from the calendar, and the thirteen of cross.Colorings in a folder of their own.
func (a *app) crossWaves() []crossItem {
	out := make([]crossItem, 0, len(waveFirst)+1)
	for _, n := range waveFirst {
		out = append(out, a.crossWave(n))
	}
	more := crossItem{key: "wave:more", label: locales.CrossMoreColors(), wave: 8 + 1, kids: func() []crossItem {
		kids := make([]crossItem, 0, len(cross.Colorings))
		for n := 1; n <= len(cross.Colorings); n++ {
			kids = append(kids, a.crossWave(n))
		}
		return kids
	}}
	if n := a.settings.Wave; n >= 1 && n <= len(cross.Colorings) { // the one chosen is in it: it shows it
		more.wave, more.sub = n+1, waveName(n)
	}
	return append(out, more)
}

// crossWave is coloring n's row, which chooses it.
func (a *app) crossWave(n int) crossItem {
	it := crossItem{key: "wave:" + itoa(n), label: waveName(n), wave: n + 1, open: func() {
		a.settings.Wave = n
		a.saveSettings()
	}}
	if n == a.settings.Wave {
		it.sub = locales.CrossChosen()
	}
	return it
}

// waveFirst are the colorings offered first, before the others: Midnight, Twilight, Silk and the month's.
var waveFirst = [...]int{0, cross.Shimmer, cross.Silk, cross.Month}

// waveOrder are the colorings' numbers in the order they are offered: waveFirst, then cross.Colorings'.
func waveOrder() []int {
	out := append([]int(nil), waveFirst[:]...)
	for n := 1; n <= len(cross.Colorings); n++ {
		out = append(out, n)
	}
	return out
}

// waveIDs are the messages of the wave's colorings, by their numbers: Midnight, those of cross.Colorings in their
// order, the month's (cross.Month), Twilight (cross.Shimmer) and the scenes (cross.Silk to cross.Last).
var waveIDs = [cross.Last + 1]string{"cross_midnight", "cross_wave1", "cross_wave2", "cross_wave3",
	"cross_wave4", "cross_wave5", "cross_wave6", "cross_wave7", "cross_wave8", "cross_wave9", "cross_wave10", "cross_wave11",
	"cross_wave12", "cross_wave13", "cross_monthsColor", "cross_shimmer",
	"cross_silk"}

// waveName is coloring n's name: 0 Midnight.
func waveName(n int) string {
	if n < 0 || n >= len(waveIDs) {
		n = 0
	}
	return msg(waveIDs[n])
}

// crossSettings is the settings' column: a row for each of their sections.
func (a *app) crossSettings() []crossItem {
	out := make([]crossItem, 0, len(settingsSections))
	for i, s := range settingsSections {
		out = append(out, crossItem{key: "settings:" + s.name, label: msg(s.name), sub: msg(s.blurb), glyph: s.glyph,
			kids: func() []crossItem { return a.crossSettingRows(i) }})
	}
	return out
}

// crossJournal is the journal's column: today, the calendar, and the days written, the last first.
func (a *app) crossJournal() []crossItem {
	out := []crossItem{{key: "today", label: locales.CommonToday(), sub: dayTitleOf(a.journalColl(), a.clock()), glyph: iconCalendar, open: a.openToday}}
	j := a.journalColl()
	if j == nil {
		return out
	}
	out = append(out, crossItem{key: "calendar", label: locales.JournalViewCalendar(), glyph: iconGridView, open: func() { a.openCollection(j) }, menu: func() []menuItem { return a.collectionMenu(j) }})
	days := append([]*Page(nil), j.Pages...)
	sort.SliceStable(days, func(x, y int) bool { return dayOf(days[x]).After(dayOf(days[y])) })
	for _, p := range days {
		out = append(out, a.crossPage(p))
	}
	return out
}

// dayTitleOf is day d's title in the journal j, "" with no journal yet.
func dayTitleOf(j *Collection, d time.Time) string {
	if j == nil {
		return ""
	}
	return dayTitle(j, d)
}

// crossCollections is the collections' column: each a folder, then a row that makes a new one.
func (a *app) crossCollections(t *ryugo.Tokens) []crossItem {
	var out []crossItem
	for _, coll := range a.lib.Collections {
		if coll.Journal {
			continue
		}
		var tint *ui.Color
		if col, ok := colorOf(t, coll.Color); ok {
			tint = &col
		}
		out = append(out, crossItem{key: "coll:" + coll.Dir, label: collDisplayName(coll), sub: locales.CrossPageCount(len(coll.All())),
			glyph: collGlyph(coll), tint: tint, rename: coll, menu: func() []menuItem { return a.collectionMenu(coll) },
			kids: func() []crossItem {
				kids := []crossItem{
					{key: "open-coll:" + coll.Dir, label: locales.CrossOpenCollection(), glyph: iconTable, open: func() { a.openCollection(coll) }},
					{key: "new-page:" + coll.Dir, label: msg(newPageLabel(coll)), glyph: iconPlus, open: func() { a.newPage(coll, nil) }},
				}
				for _, p := range coll.Pages {
					kids = append(kids, a.crossPage(p))
				}
				return kids
			}})
	}
	return append(out, crossItem{key: "new-coll", label: locales.NewCollection(), glyph: iconPlus, open: func() {
		if coll, err := a.lib.NewCollection(msg("newCollection")); err == nil {
			a.newPage(coll, nil)
		} else {
			a.fail(err)
		}
	}})
}

// crossPage is page p's row: it opens the page, or, with pages under it, is a folder whose first row opens it.
func (a *app) crossPage(p *Page) crossItem {
	it := crossItem{key: "page:" + p.Dir, label: p.Title, glyph: iconPage, rename: p, menu: func() []menuItem { return a.pageMenu(p, true) }}
	if strings.TrimSpace(it.label) == "" {
		it.label = locales.CommonUntitled()
	}
	if len(p.Children) == 0 {
		it.open = func() { a.open(p) }
		return it
	}
	it.glyph, it.sub = iconStack, locales.CrossPageCount(len(p.Children))
	it.kids = func() []crossItem {
		kids := []crossItem{{key: "open-page:" + p.Dir, label: locales.CrossOpenPage(), sub: it.label, glyph: iconPage, flyPage: p, open: func() { a.open(p) }}}
		for _, ch := range p.Children {
			kids = append(kids, a.crossPage(ch))
		}
		return kids
	}
	return it
}

// crossTags is the tags' column, the most used first.
func (a *app) crossTags() []crossItem {
	tags := a.allTags()
	if len(tags) == 0 {
		return []crossItem{{key: "no-tags", label: locales.CrossNoTags(), glyph: iconTag}}
	}
	out := make([]crossItem, 0, len(tags))
	for _, t := range tags {
		out = append(out, crossItem{key: "tag:" + t.key, label: "#" + t.name, sub: locales.CrossPageCount(len(t.pages)), glyph: iconTag, open: func() { a.openTag(t.key) }})
	}
	return out
}

// crossColumn is what the column shows: the chosen category's rows, or its innermost folder's, a folder no longer
// there closing with those inside it. It returns the folder open, nil for none.
func (a *app) crossColumn(cat crossCategory, cs *crossState) (items []crossItem, folder *crossItem) {
	items = cat.items()
	for i, key := range cs.crossFolders {
		found := false
		for _, it := range items {
			if it.key == key && it.kids != nil {
				f := it
				folder, items, found = &f, it.kids(), true
				break
			}
		}
		if !found {
			cs.crossFolders = cs.crossFolders[:i]
			break
		}
	}
	return items, folder
}

// crossNav holds the resolved state of the cross for one frame so its actions, keyboard handling and bar rendering
// share it cleanly without nesting closures inside crossView.
type crossNav struct {
	a      *app
	pn     *paneState
	cs     *crossState
	cats   []crossCategory
	at     int
	cat    crossCategory
	items  []crossItem
	folder *crossItem
	key    string
	row    int
}

func (n *crossNav) setRow(c *ui.Context, to int) {
	to = max(0, min(len(n.items)-1, to))
	if to == n.row {
		n.a.sound(cross.CueLimit)
		return
	}
	n.a.sound(cross.CueMove)
	n.cs.crossRows[n.key] = to
	now := c.Now()
	n.cs.crossHurry = !n.cs.crossMovedAt.IsZero() && now.Sub(n.cs.crossMovedAt) < crossRowHurry
	n.cs.crossMovedAt = now
}

func (n *crossNav) setCat(c *ui.Context, to int) {
	if to < 0 || to >= len(n.cats) || to == n.at {
		n.a.sound(cross.CueLimit)
		return
	}
	n.a.sound(cross.CueTab)
	if to > n.at {
		n.a.waveKick(1)
	} else {
		n.a.waveKick(-1)
	}
	if len(n.cs.crossFolders) == 0 && !fx.still { // the column of a category itself goes; one of a folder in it, at once
		if n.cs.crossLeft == nil {
			n.cs.crossLeft = map[string]time.Time{}
		}
		n.cs.crossLeft[n.cs.crossCat] = c.Now()
	}
	n.cs.crossCat, n.cs.crossFolders = n.cats[to].id, nil
	n.cs.crossIn, n.cs.crossInAt, n.cs.crossInDir = n.cats[to].id, c.Now(), float32(1)
	if to < n.at {
		n.cs.crossInDir = -1
	}
	// a column still going comes back from where it is; another comes in from a step aside
	if _, going := n.cs.crossLeft[n.cats[to].id]; going {
		delete(n.cs.crossLeft, n.cats[to].id)
		n.cs.crossEnter = ""
	} else if !fx.still {
		n.cs.crossEnter = n.cats[to].id
	}
	if enter := n.cats[to].enter; enter != nil {
		enter()
	}
}

func (n *crossNav) leave(c *ui.Context) {
	n.a.sound(cross.CueBack)
	n.a.waveKick(-0.8)
	was := n.cs.crossFolders
	n.cs.crossFolders = n.cs.crossFolders[:len(n.cs.crossFolders)-1]
	crossFold(n.cs, c.Now(), n.cat.id, was, n.key, strings.Join(append([]string{n.cat.id}, n.cs.crossFolders...), "/"), 1, -cross.FolderShift)
}

// options shows the row's options on the panel, which belongs to this column.
func (n *crossNav) options(it crossItem) {
	if it.menu == nil {
		n.a.sound(cross.CueLimit)
		return
	}
	n.a.openMenu(it.key, it.label, it.menu())
	if n.pn.crossPick != nil {
		n.pn.crossPick.col = n.key
	}
}

func (n *crossNav) open(c *ui.Context, it crossItem) {
	n.a.trashAsk = ""
	switch {
	case it.kids != nil:
		n.a.sound(cross.CueOpen)
		n.a.waveKick(0.8)
		crossFold(n.cs, c.Now(), n.cat.id, n.cs.crossFolders, n.key, n.key+"/"+it.key, -cross.FolderShift, 1)
		n.cs.crossFolders = append(n.cs.crossFolders, it.key)
	case it.setting:
		n.a.sound(cross.CueOpen)
		it.open()
		if n.pn.crossPick != nil {
			n.pn.crossPick.col = n.key
		}
	case it.act != nil:
		it.act()
	case it.open == nil && it.menu != nil: // a row that only has options: Return shows them
		n.options(it)
	case it.open != nil:
		n.a.sound(cross.CueEnter)
		it.open()
	}
}

// handleKeys dispatches the cross's keyboard shortcuts while nothing else holds them.
func (n *crossNav) handleKeys(c *ui.Context, pk *crossPicker) {
	// the row Backspace may trash, a page's or a collection's, and the question asked of it, which a move to another
	// row lets be
	var trash func()
	if n.row < len(n.items) {
		switch x := n.items[n.row].rename.(type) {
		case *Page:
			if !n.a.journalDay(x) {
				trash = func() { n.a.trashPage(x) }
			}
		case *Collection:
			if !x.Journal {
				trash = func() { n.a.trashCollection(x) }
			}
		}
	}
	if strings.HasPrefix(n.a.trashAsk, "cross:") && (n.row >= len(n.items) || n.a.trashAsk != "cross:"+n.items[n.row].key) {
		n.a.trashAsk = ""
	}
	if pk != nil || n.a.modal() || n.a.ctx.open || n.a.renaming != nil || c.FocusTakesText() {
		return
	}
	switch {
	case trash != nil && (c.Shortcut(0, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete)):
		n.a.askTrash("cross:"+n.items[n.row].key, trash)
	case c.Shortcut(0, ui.KeyLeft):
		if n.folder != nil {
			n.leave(c)
		} else {
			n.setCat(c, n.at-1)
		}
	case c.Shortcut(0, ui.KeyRight):
		if n.folder == nil {
			n.setCat(c, n.at+1)
		} else {
			n.a.sound(cross.CueLimit)
		}
	case c.Shortcut(0, ui.KeyUp):
		n.setRow(c, n.row-1)
	case c.Shortcut(0, ui.KeyDown):
		n.setRow(c, n.row+1)
	case c.Shortcut(0, ui.KeyPageUp):
		n.setRow(c, n.row-8)
	case c.Shortcut(0, ui.KeyPageDown):
		n.setRow(c, n.row+8)
	case c.Shortcut(0, ui.KeyHome):
		n.setRow(c, 0)
	case c.Shortcut(0, ui.KeyEnd):
		n.setRow(c, len(n.items)-1)
	case c.Shortcut(0, ui.KeyEnter):
		if n.row < len(n.items) {
			n.open(c, n.items[n.row])
		}
	case c.Shortcut(0, ui.KeyEscape), c.Shortcut(0, ui.KeyBackspace):
		if n.folder != nil {
			n.leave(c)
		} else {
			n.setRow(c, 0)
		}
	case c.Shortcut(0, ui.KeySpace), c.Shortcut(0, ui.KeyContextMenu):
		if n.row < len(n.items) {
			n.options(n.items[n.row])
		}
	}
}

// buildBar builds the horizontal category bar and the chosen category's label under its picture.
func (n *crossNav) buildBar(c *ui.Context, boot crossBootStep, ox, oy, z, tz float32) {
	folderOn := float32(0)
	if n.folder != nil {
		folderOn = 1
	}
	bar := ui.Box(c.Key("cross-bar")).Absolute().Left(ox).Top(oy).Width(0).Height(0)
	shift := bar.AnimateTo("folder", folderOn, crossGlide)
	bar.Translate(-cross.FolderShift*cross.Step*z*shift, -10*(1-boot.bar)).Opacity(boot.bar)
	bar.Children(func() {
		for i, k := range n.cats {
			on := i == n.at
			el := ui.Column(c.Key("cross-cat:" + k.id)).Absolute().Left(-cross.Step * z / 2).Top(0).Width(cross.Step * z).
				AlignItems(ui.Center).Gap(6).Role(ui.RoleButton).Label(k.label).Cursor(ui.CursorPointer)
			off := el.AnimateTo("at", float32(i-n.at), crossGlide)
			scale := el.AnimateTo("scale", map[bool]float32{true: 1.12, false: 0.82}[on], crossGlide)
			light := float32(0.55)
			switch {
			case on:
				light = 1
			case n.folder != nil:
				light = 0.15
			}
			lit := el.AnimateTo("light", light, crossGlide)
			el.Translate(off*cross.Step*z, 0).Scale(scale, scale).TransformOrigin(0.5, 0).Opacity(lit)
			el.Children(func() { glassIcon(c, k.glyph, crossInk, 50*z) })
			// its name, under its picture, at the size the chosen one's has: beside the picture, not in it, as only
			// moved and never scaled, for a glyph's shadow is blurred for the scale it is drawn at, and drawn at a new
			// one in every frame of a move it was every letter blurred again on the CPU. Only the chosen one's shows.
			name := ui.Column(c.Key("cross-name:" + k.id)).Absolute().Left(-cross.Step * z / 2).Top(0).Width(cross.Step * z).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			shown := name.AnimateTo("shown", map[bool]float32{true: 1}[on], crossGlide)
			name.Translate(off*cross.Step*z, (50*z+6)*scale).Opacity(shown * lit)
			if shown > 0.01 {
				name.Children(func() {
					ui.Text(c, k.label).FontSize(16*1.12*tz).TextColor(crossInk).NoWrap().TextShadow(0, 1, 6, crossShadow)
				})
			}
			if el.Clicked() || name.Clicked() {
				switch {
				case !on:
					n.setCat(c, i)
				case n.folder != nil:
					n.leave(c)
				default:
					n.setRow(c, 0)
				}
			}
		}
	})
}

// crossView is the cross, filling the room under the frame's top edge.
func (a *app) crossView(c *ui.Context) {
	pn := a.pane()
	cs := &pn.crossState
	if cs.crossRows == nil {
		cs.crossRows = map[string]int{}
	}
	if cs.crossCat == "" {
		cs.crossCat = "journal"
	}
	cats := a.crossCategories(c)
	at := 0
	for i, k := range cats {
		if k.id == cs.crossCat {
			at = i
		}
	}
	cat := cats[at]
	items, folder := a.crossColumn(cat, cs)
	if cat.id == "settings" { // every row of the settings, in any folder of them, wears the wrench's disk, as the PS3's
		for i := range items {
			items[i].mark = true
		}
		if folder != nil {
			folder.mark = true
		}
	}
	key := strings.Join(append([]string{cat.id}, cs.crossFolders...), "/")
	row := max(0, min(cs.crossRows[key], len(items)-1))
	if cs.crossChosen = ""; row < len(items) {
		cs.crossChosen = items[row].label
	}
	var rowTint *ui.Color
	if row < len(items) && items[row].tint != nil {
		rowTint = items[row].tint
	} else if folder != nil && folder.tint != nil {
		rowTint = folder.tint
	}
	a.waveTint(rowTint)
	nav := crossNav{a: a, pn: pn, cs: cs, cats: cats, at: at, cat: cat, items: items, folder: folder, key: key, row: row}

	box := ui.Box(c.Key("cross")).Grow(1).FillWidth().MinHeight(0).Clip().Label(locales.CrossCategories()).Role(ui.RoleRegion).
		Transition(crossFade)
	boot := a.crossBoot(c)
	a.crossBack(c, box, cs)
	// the cross is placed in the room it had last frame: laid out for the first time, or elsewhere, it asks for another
	if b := box.LayoutBounds(); b != cs.crossR || b.W <= 0 {
		cs.crossR = b
		c.Invalidate()
	}
	w, h := cs.crossR.W, cs.crossR.H
	if w <= 0 {
		w, h = a.winW, a.winH
	}
	ox, oy := cross.Origin(w, h)
	z := cross.Zoom(w) // the cross's sizes, smaller in a narrow window
	tz := cross.TextZoom(z)

	pk := pn.crossPick
	if pk != nil && pk.col != key { // the panel is its column's own
		pn.crossPick, pk = nil, nil
	}
	nav.handleKeys(c, pk)

	box.Children(func() {
		// the column, under the bar, its rows fading out toward the top and the bottom of the cross (colFade): each row
		// by its own opacity, not a mask over the column, which the GPU could not draw and the CPU drew again at every
		// frame of a move
		a.crossRowsOut(c, cs, cats, at, ox, oy, w, h, z)
		a.crossFoldersOut(c, cs, cats, key, ox, oy, w, h, z)
		col := ui.Box(c.Key("cross-col:" + key)).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		along := a.crossAlong(c, cs, key)
		if cs.crossBackAt.IsZero() && !along { // come back from a screen, it comes with the bar (crossBack); its rows come one by one along the bar
			col.Transition(crossColumnIn)
		}
		enter := cs.crossEnter == key // not before the frame after the move, which builds it as the one chosen
		if enter {
			cs.crossEnter = ""
		}
		if boot.col < 1 { // the app starting: the column comes after the bar, from the right
			col.Opacity(boot.col).Translate(28*(1-boot.col), 0)
		}
		// a row's click chooses it, and opens it chosen; its right click shows its options, the row chosen first, the
		// panel level with it
		click := func(i int) {
			if i == row {
				nav.open(c, items[i])
			} else {
				nav.setRow(c, i)
			}
		}
		more := func(i int) {
			cs.crossRows[key] = i
			nav.options(items[i])
		}
		col.Children(func() {
			if cat.id == "files" && slices.Contains(cs.crossFolders, "files:all") { // All files lie along a strand in 3D (vault3d.go)
				cs.crossBuilt = a.filesStrand(c, items, row, key, ox, oy, w, h, z, click, more, func(to int) { nav.setRow(c, to) })
				return
			}
			from, to := cross.Window(row, len(items))
			cs.crossBuilt = to - from
			for i := from; i < to; i++ {
				mv := rowMove{delay: time.Duration(max(i-row, row-i)) * crossRowStagger}
				if enter {
					mv.jump, mv.from = true, cs.crossInDir
				}
				a.crossRow(c, items[i], i == row, cross.Slot(i, row), mv, ox, oy, w, h, z, func() { click(i) }, func() { more(i) })
			}
		})
		// the folder open, left of the column: an arrow back to the one it is in
		if folder != nil {
			back := ui.Row(c.Key("cross-parent")).Absolute().Left(ox - cross.FolderShift*cross.Step*z - 70*z).Top(oy + cross.ItemTop*z).Height(cross.Row * z).
				Gap(6).AlignItems(ui.Center).Opacity(0.7).Role(ui.RoleButton).Label(locales.CommonBack()).Cursor(ui.CursorPointer).
				Transition(crossParentFade)
			back.Children(func() {
				ui.Icon(c, iconBack).Width(19).Height(19).TextColor(crossInk)
				a.crossGlyph(c, *folder, 40*z)
			})
			if back.Clicked() {
				nav.leave(c)
			}
		}
		if pk != nil {
			a.crossPanel(c, pk, w, h, oy, z)
		}
		nav.buildBar(c, boot, ox, oy, z, tz)
	})
}

// crossRowsOut draws the columns left along the bar a moment ago, going: each a step aside for each category between
// it and the chosen one, to the side the chosen one's rows slid from, fading and blurring, the chosen row in it first
// and each one farther crossRowStagger after it. A move made while they go turns them from where they are (rowMove),
// and a column past its going is no longer built. They are only drawn, never clicked.
func (a *app) crossRowsOut(c *ui.Context, cs *crossState, cats []crossCategory, at int, ox, oy, w, h, z float32) {
	if len(cs.crossLeft) == 0 {
		return
	}
	now := c.Now()
	ids := make([]string, 0, len(cs.crossLeft))
	for id, left := range cs.crossLeft {
		if since := now.Sub(left); fx.still || since < 0 || since > crossRowIn.SettleTime()+10*crossRowStagger {
			delete(cs.crossLeft, id)
			continue
		}
		if id != cats[at].id { // not in the frame it was left in, which still builds it as the one chosen
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		i := slices.IndexFunc(cats, func(k crossCategory) bool { return k.id == id })
		if i < 0 {
			delete(cs.crossLeft, id)
			continue
		}
		c.AnimationFrame()
		items := cats[i].items()
		for j := range items {
			items[j].mark = id == "settings"
		}
		row := max(0, min(cs.crossRows[id], len(items)-1))
		// the key of the column it was while chosen, so its rows keep where they are, and their springs
		ui.Box(c.Key("cross-col:" + id)).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().Children(func() {
			from, to := cross.Window(row, len(items))
			for j := from; j < to; j++ {
				mv := rowMove{along: float32(i - at), gone: true, delay: time.Duration(max(j-row, row-j)) * crossRowStagger}
				a.crossRow(c, items[j], j == row, cross.Slot(j, row), mv, ox, oy, w, h, z, nil, nil)
			}
		})
	}
}

// crossParentFade is the folder's picture at the left coming as the folder opens, where its row goes, and going as it
// closes.
var crossParentFade = ui.ElementTransition{Duration: crossRowOut, Ease: ui.EaseOut, Enter: &ui.Motion{Opacity: 0, X: 30}, Exit: &ui.Motion{Opacity: 0, X: 30}}

// crossFoldersOut draws the columns of folders left a moment ago, going (crossFold), as crossRowsOut draws a
// category's: each under the key it had, so that its rows go on from where they are, the chosen one first. The
// column chosen, key, is not one of them: in the frame it was left in it is still built as the one chosen.
func (a *app) crossFoldersOut(c *ui.Context, cs *crossState, cats []crossCategory, key string, ox, oy, w, h, z float32) {
	if len(cs.crossOut) == 0 {
		return
	}
	now := c.Now()
	keys := make([]string, 0, len(cs.crossOut))
	for k, out := range cs.crossOut {
		if since := now.Sub(out.at); fx.still || since < 0 || since > crossRowIn.SettleTime()+10*crossRowStagger {
			delete(cs.crossOut, k)
			continue
		}
		if k != key {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		out := cs.crossOut[k]
		i := slices.IndexFunc(cats, func(x crossCategory) bool { return x.id == out.cat })
		if i < 0 {
			delete(cs.crossOut, k)
			continue
		}
		path := crossState{crossFolders: slices.Clone(out.folders)}
		items, _ := a.crossColumn(cats[i], &path)
		if len(path.crossFolders) != len(out.folders) { // a folder of it gone since
			delete(cs.crossOut, k)
			continue
		}
		c.AnimationFrame()
		for j := range items {
			items[j].mark = out.cat == "settings"
		}
		row := max(0, min(cs.crossRows[k], len(items)-1))
		along := out.along
		ui.Box(c.Key("cross-col:" + k)).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().Children(func() {
			from, to := cross.Window(row, len(items))
			for j := from; j < to; j++ {
				mv := rowMove{along: along, gone: true, delay: time.Duration(max(j-row, row-j)) * crossRowStagger}
				a.crossRow(c, items[j], j == row, cross.Slot(j, row), mv, ox, oy, w, h, z, nil, nil)
			}
		})
	}
}

// crossAlong reports whether the column key came along the bar a moment ago and its rows are still coming in: then it
// comes with them, not as a column of its own (crossColumnIn).
func (a *app) crossAlong(c *ui.Context, cs *crossState, key string) bool {
	if cs.crossIn != key || cs.crossInAt.IsZero() || fx.still {
		return false
	}
	// the farthest row built is 10 from the chosen one (cross.Window)
	if since := c.Now().Sub(cs.crossInAt); since < 0 || since > crossRowIn.SettleTime()+10*crossRowStagger {
		cs.crossIn = ""
		return false
	}
	return true
}

// rowMove is where a row of the cross is along the bar, as springs keep it, so that a move made on the way turns it
// from where it is (#712): along is its column's place from the chosen one's, in steps, the side it goes to, and gone
// whether that column was left, fading and blurred as it goes. Jump puts the row first a step aside, from, faded, to
// come in from there, as a column come to along the bar does; delay is how long the row waits before it turns, the
// stagger of its distance from the chosen row.
type rowMove struct {
	along, from float32
	jump, gone  bool
	delay       time.Duration
}

// crossRow is row it of the column, slot rows under the bar, lit when it is the chosen one, its sizes times z (cross.Zoom),
// moved along the bar as mv says: a step aside for each category from the chosen one, fading in as its column comes or
// out as it goes, mv.gone; then it is only drawn, blurred as it fades. click is its click, more its right click.
func (a *app) crossRow(c *ui.Context, it crossItem, on bool, slot float32, mv rowMove, ox, oy, w, h, z float32, click, more func()) {
	tz := cross.TextZoom(z)
	left := ox - cross.ItemLead*z
	el := ui.Row(c.Key("cross-row:" + it.key)).Absolute().Left(left).Top(oy + cross.ItemTop*z).Height(cross.Row * z).MaxWidth(max(0, w-left-24)).
		AlignItems(ui.Center).Gap(18 * z).Role(ui.RoleButton).Label(it.label).Cursor(ui.CursorPointer)
	slide := ui.Animation{Spring: crossRowSlide}
	if slot == 0 || slot == -1-cross.BarGap { // going over the bar, one way or the other
		slide.Spring = crossRowCross
	}
	if !a.pane().crossState.crossHurry {
		slide.Delay = time.Duration(min(crossRowRipples, abs32(slot))) * crossRowRipple
	}
	at := el.AnimateTo("slot", slot, slide)
	k := el.AnimateTo("on", map[bool]float32{true: 1}[on], crossRowGrow) // 0 a row at rest, 1 the chosen
	if mv.jump {
		el.Jump("along", mv.from)
		el.Jump("seen", 0)
	}
	dx := el.AnimateTo("along", mv.along, ui.Animation{Spring: crossRowIn, Delay: mv.delay}) * cross.Step * z
	seen := ui.Animation{Duration: crossRowFade, Delay: mv.delay, NonMotion: true}
	if mv.gone {
		seen.Duration = crossRowOut
	}
	alpha := el.AnimateTo("seen", map[bool]float32{false: 1}[mv.gone], seen)
	gone := mv.gone
	el.Translate(dx, at*cross.Row*z)
	fade := colFade(oy+(cross.ItemTop+(at+0.5)*cross.Row)*z, h) * alpha
	el.Opacity((0.6 + 0.4*k) * cross.Crossing(at) * fade)
	if b := cross.Behind(at); b > 0.01 { // behind the bar, blurred as well as faded
		el.Blur(crossBehindBlur * z * b)
	}
	if gone {
		el.PassThrough().Blur(crossGoneBlur * z * (1 - alpha))
	}
	var litAt time.Time
	if on && !gone {
		cs := &a.pane().crossState
		if cs.crossLit != it.key {
			cs.crossLit, cs.crossLitAt = it.key, c.Now()
		}
		litAt = cs.crossLitAt
	}
	el.Children(func() {
		if it.late { // past its day: a glowing red mark at its left, as the PS3 marked what was new
			ui.Box(c.Key("row-late")).Absolute().Left(-4*z).Top((cross.Row-20)*z/2).Width(4*z).Height(20*z).Radius(2*z).
				Background(lateRed).Shadow(0, 0, 8*z, 0, lateRed.Alpha(0.7)).Label(locales.TasksDueLate())
		}
		flip, turning := a.coinStep(c, it.key)
		if turning { // its mark turning over as a coin (coinFace)
			el.Opacity((0.6 + 0.4*k) * cross.Crossing(at) * fade * flip.stay)
		}
		a.crossRowIcon(c, it, on && !gone, k, at, z, flip, turning)
		ui.Column(c).MinWidth(0).Shrink(1).Children(func() {
			if a.renaming != nil && a.renaming == it.rename {
				a.renameField(c)
				return
			}
			// the chosen one's words bloom: a white glow close about their letters, in place of the shadow under them
			// (its glow's blur in steps: a glyph blurred is kept by each, and one new at every frame of a move was every
			// letter blurred again on the CPU). They grow by a scale about their left edge, laid out at the chosen
			// one's size: a font size that changed at every frame of the move went in steps on Linux, whose text stack
			// puts glyphs and the baseline on whole pixels, as the icon's scale does not (#711).
			ui.Row(c).Gap(18 * z).MinWidth(0).AlignItems(ui.Center).Children(func() {
				grow := (20.8 + 4.8*k) / 25.6
				words := ui.Text(c, it.label).FontSize(25.6*tz).LineHeight(1.35).TextColor(crossInk).MaxLines(1).MinWidth(0).Shrink(1).
					Scale(grow, grow).TransformOrigin(0, 0.5).
					TextShadow(0, (1-k)/grow, stepped((6-1.5*k)/grow, 0.5), crossBloom(k, 0.7))
				if fly, ok := rowFly(it); ok && on && !gone { // the chosen row's words fly into its screen's title as it opens (viewfly.go)
					words.Transition(fly)
				}
				if on && a.trashAsk == "cross:"+it.key { // Backspace asked to trash it: again, and it goes (#704)
					trashAskLabel(c, stepped(17*tz, 0.5))
				}
			})
			a.crossRowUnder(c, it, k, tz)
		})
		if on && !gone {
			cs := &a.pane().crossState
			changed := time.Duration(-1) // how long ago its setting changed, -1 for not lately
			if cs.crossChanged == it.key && !cs.crossChangedAt.IsZero() {
				changed = c.Now().Sub(cs.crossChangedAt)
			}
			ui.Box(c.Key("row-sheen")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) {
					paintRowSheen(p, r, cross.IconBox*z, 44*z, p.Now().Sub(litAt))
					if changed >= 0 {
						paintRowFlash(p, r, cross.IconBox*z, 44*z, p.Now().Sub(cs.crossChangedAt))
					}
				})
		}
	})
	if gone {
		return
	}
	if el.Clicked() {
		click()
	}
	if it.menu != nil && el.RightClicked() {
		more()
	}
}

// crossRowIcon builds a row's picture box, shrinking behind the bar or turning as a task's coin when ticked.
func (a *app) crossRowIcon(c *ui.Context, it crossItem, flyOK bool, k, at, z float32, flip coinFrame, turning bool) {
	icon := ui.Box(c).Width(cross.IconBox * z).Height(cross.Row * z).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
	s := (0.74 + 0.26*k) * (1 - (1-crossBehindScale)*cross.Behind(at)) // smaller, gone back, behind the bar
	icon.Scale(s, s)
	icon.Children(func() {
		coin := ui.Box(c.Key("row-coin")).Width(44 * z).Height(44 * z)
		if flyOK {
			if fly, ok := rowIconFly(it); ok {
				coin.Transition(fly)
			}
		}
		if turning {
			coin.Translate(0, -flip.rise*30*z).Scale(flip.pop, flip.pop)
		}
		coin.Children(func() {
			if turning { // the coin turning over, squeezed from its sides: one turn and a half, from the face it rested on
				done, w := coinSide(!flip.done, flip.angle)
				coinFace(c, done, 44*z, w)
				return
			}
			a.crossGlyph(c, it, 44*z) // no glow about it: the glass's own light is enough
		})
		if turning && flip.burst > 0 { // as it lands, a star
			ui.Box(c.Key("row-coin-star")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
				DrawOver(func(p *ui.Painter, r ui.Rect) {
					paintGlint(p, r.X+r.W/2, r.Y+r.H/2-flip.rise*30*z, 40*z*flip.burst, 45*flip.burst)
				})
		}
	})
}

// crossRowUnder builds what opens under the chosen row's words: its description and its On | Off switch.
func (a *app) crossRowUnder(c *ui.Context, it crossItem, k, tz float32) {
	under := 0
	if it.sub != "" {
		under++
	}
	if it.toggle != 0 {
		under++
	}
	if under == 0 || k <= 0.01 {
		return
	}
	ui.Column(c.Key("row-under")).MaxHeight(k*26*tz*float32(under)).Clip().Opacity(k*k).Translate(0, -6*tz*(1-k)).Children(func() {
		if it.sub != "" {
			ui.Text(c, it.sub).FontSize(16*tz).TextColor(crossInk.Alpha(0.8)).MaxLines(1).TextShadow(0, 1-k, stepped(6-2*k, 0.5), crossBloom(k, 0.4))
		}
		if it.toggle == 0 {
			return
		}
		// On | Off, the one it is lit; flipped, the light passes from one to the other
		lk := float32(1)
		if cs := &a.pane().crossState; cs.crossChanged == it.key && !fx.still {
			if since := c.Now().Sub(cs.crossChangedAt); since >= 0 && since < rowSwitch {
				u := float32(since) / float32(rowSwitch)
				lk = 1 - (1-u)*(1-u)*(1-u)
				c.AnimationFrame()
			}
		}
		ui.Row(c.Key("row-switch")).Gap(10 * tz).AlignItems(ui.Center).Children(func() {
			for i, word := range []string{locales.SettingsOn(), "|", locales.SettingsOff()} {
				// both words of one weight, so the one lit does not push the other aside
				t := ui.Text(c, word).FontSize(16 * tz).FontWeight(560).MaxLines(1)
				lit := float32(0)
				switch {
				case i == 1:
					t.TextColor(crossInk.Alpha(0.3))
					continue
				case i/2+1 == it.toggle:
					lit = lk
				default: // the one it was, going out
					lit = 1 - lk
				}
				t.TextColor(crossInk.Alpha(0.38 + 0.62*lit))
				if lit > 0.01 {
					t.TextShadow(0, 0, 5, crossBloom(1, 0.6*lit))
				}
			}
		})
	})
}

// crossGlyph is an item's picture, size DIPs: its icon in glass, clear or of its own color (crossglass.go), with the
// wrench's disk at its corner on a row of the settings, or a coloring's square of the wave.
func (a *app) crossGlyph(c *ui.Context, it crossItem, size float32) {
	if it.wave > 0 {
		ui.Image(c, waveTileBitmap(cross.Ground(it.wave-1, a.clock()))).Width(size).Height(size).Shrink(0)
		return
	}
	if it.coin > 0 { // a task's coin, at rest: its face
		coinFace(c, it.coin == 2, size, 1)
		return
	}
	ink := crossInk
	if it.tint != nil {
		ink = *it.tint
	}
	glyph := it.glyph
	if glyph == nil {
		glyph = iconPage
	}
	if !it.mark {
		glassIcon(c, glyph, ink, size)
		return
	}
	// a setting's: its picture a little smaller, to the bottom right, and the disk at the top left, over its corner
	ui.Box(c).Width(size).Height(size).Shrink(0).Children(func() {
		glassIcon(c, glyph, ink, size*0.8).Absolute().Left(size * 0.2).Top(size * 0.18)
		glassIcon(c, iconSettingMark, crossInk, size*0.48).Absolute().Left(-size * 0.14).Top(-size * 0.12)
	})
}

// iconHome is the cross's glyph, its command's and the phone's button: a cross of rows.
var iconHome = solidIcon(`<path d="M3.5 8.5h17M8.5 3.5v17" fill="none" stroke="currentColor" stroke-width="3"/><path d="M13.5 13.5h6M13.5 18h3.5" fill="none" stroke="currentColor" stroke-width="2.4"/>`)

// crossTop is the top of the window over the wave, as the PS3's was: where a screen opened from the cross is, the
// category's glyph and name and the screen's, on the left, which a click takes back to the cross, and the day and the
// time on the right. It fills the room the window's top keeps beside the window's own buttons (#698).
func (a *app) crossTop(c *ui.Context) {
	pn := a.pane()
	now := a.clock()
	// the next minute's time: a frame at its start, asked for again by each frame before it, once for each minute
	if m := now.Unix() / 60; m != pn.crossMinute {
		pn.crossMinute = m
		pn.crossTick = c.Now().Add(now.Truncate(time.Minute).Add(time.Minute).Sub(now) + 50*time.Millisecond)
	}
	if wait := pn.crossTick.Sub(c.Now()); wait > 0 {
		c.After(wait)
	}
	ui.Row(c.Key("cross-top")).Fill().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
		if !a.atHome(pn) {
			// where the screen is, the category it was opened from first, if it was: a click on it comes back to the
			// cross, as Escape and ⌘\ do
			var glyph *ui.SVG
			words := a.paneTitleOf(pn)
			for _, k := range a.crossCategories(c) {
				if k.id == pn.crossCat {
					glyph = k.glyph
					if words != k.label {
						words = k.label + "  ›  " + words
					}
				}
			}
			crumb := ui.Row(c.Key("cross-crumb")).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(8).
				Padding(4, 10, 4, 8).Radius(rad(8)).Role(ui.RoleButton).Label(locales.CrossHome()).Cursor(ui.CursorPointer)
			lit := crumb.Hovered()
			if lit {
				crumb.Background(ui.RGBA(255, 255, 255, 0.14)).Border(1, ui.RGBA(255, 255, 255, 0.28)).
					Shadow(0, 0, 10, 0, ui.RGBA(255, 255, 255, 0.14))
			} else {
				crumb.Border(1, ui.RGBA(255, 255, 255, 0))
			}
			crumb.Children(func() {
				if glyph != nil {
					ui.Icon(c, glyph).Width(15).Height(15).TextColor(crossInk).Shrink(0)
				}
				tx := ui.Text(c, words).FontSize(13).FontWeight(560).TextColor(crossInk).TextShadow(0, 1, 6, crossShadow).
					MaxLines(1).MinWidth(0)
				if lit {
					xmbBloom(tx)
				}
			})
			if crumb.Clicked() {
				a.comeHome()
			}
		}
		ui.Box(c).Grow(1)
		// the day and the time as the PS3 showed them: in a pane of smoked glass with a thin edge of light, its clock's
		// hands at the time; a notice opens it downward, drawn over the window, and while it is open the pane here
		// keeps its exact closed width so the clock never squeezes or jumps as the notice closes (clockPane)
		busy := a.noticeInClock(c.Now())
		minW := float32(140)
		if busy && a.clockAt.W > minW {
			minW = a.clockAt.W
		}
		clock := ui.Box(c.Key("cross-clock")).Shrink(0).Height(clockLineH).MinWidth(minW)
		if !busy {
			xmbClockLook(clock).Children(func() { clockLine(c, now, a.syncShown()) }) // as wide as its line
		}
		a.clockAt, a.clockSeq = clock.LayoutBounds(), a.frameSeq
	})
}

// stepped is v to the nearest step: a size or a blur that glides, in the few values the glyphs' cache keeps.
func stepped(v, step float32) float32 { return float32(math.Round(float64(v/step))) * step }

// colFade is how much of a row at y, in a cross h high, shows: the column fades in over the top tenth of the cross
// and out over the bottom sixth, as a mask over it did (#698).
func colFade(y, h float32) float32 {
	if h <= 0 {
		return 1
	}
	u := y / h
	return max(0, min(1, u/0.09, (1-u)/0.16))
}

// clockLineH is the height of the line of the day and the time, and clockRadius its pane's corners.
const (
	clockLineH  = 30
	clockRadius = 10
)

// xmbClockLook is the look of the pane of the day and the time: translucent PS3 smoked glass, dark enough that the
// white words on it read over any wave, with a crisp specular edge of light along its top, a fine frosted rim, and a
// soft shadow underneath.
func xmbClockLook(e ui.Element) ui.Element {
	return e.Radius(clockRadius).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(34, 42, 62, 0.56), At: 0}, {Color: ui.RGBA(10, 14, 26, 0.68), At: 0.48},
			{Color: ui.RGBA(4, 7, 16, 0.78), At: 1}}}).
		Border(1, ui.RGBA(255, 255, 255, 0.22)).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.42)).
		Shadow(0, 6, 20, -4, ui.RGBA(0, 0, 0, 0.45))
}

// clockLine is the line of the day and the time in their pane, at its right: the day a little quieter, a thin rule,
// the time in full white, and the clock's face at the end, as the PS3 had it. While the library syncs, the PS3's ring
// turns before the day, and a thin line of light along the pane's foot fills as the pass goes through its files. As
// the pass ends the line fills to its end, and both fade out where they stand while the ring's room closes, so the
// pane narrows under them: nothing of theirs is left behind it as it does. It returns how much wider than the day and
// the time alone the ring makes it, which a pane of a set width (clockPane) must take in, or the line runs out of it.
func clockLine(c *ui.Context, now time.Time, sy syncShow) float32 {
	day, at := crossDay(now)
	line := ui.Row(c.Key("clock-line")).FillWidth().Height(clockLineH).Padding(0, 7, 0, 14).Gap(7).AlignItems(ui.Center).
		Justify(ui.End).Label(dateTime(now, false))
	// the pass as last seen going, kept while the ring and the line fade out
	last := ui.Local(line, "sync", func() syncShow { return syncShow{} })
	if sy.busy {
		*last = sy
	}
	on := float32(0)
	if sy.busy {
		on = 1
	}
	k := line.AnimateTo("sync", on, syncFade)
	line.Children(func() {
		if sy.busy || k > 0.004 {
			// the ring's room, its gap to the day taken back as it closes; it says the pass is going from its first
			// frame, before it has opened
			room := ui.Box(c.Key("clock-ring-room")).Width(18*k).Height(15).Shrink(0).Margin(0, -7*(1-k), 0, 0)
			if sy.busy {
				room.Label(locales.SyncSyncing())
			}
			room.Children(func() {
				// it grows and shrinks from its left, so it is never wider than its room and over the day
				loadingRing(c.Key("clock-ring"), 15, crossInk).Absolute().Left(0).Top(0).
					Opacity(k).Scale(k, k).TransformOrigin(0, 0.5)
			})
		}
		if k > 0.004 && last.total > 0 {
			done := float32(1) // a pass that ended went through all its files
			if sy.busy {
				done = float32(last.done) / float32(last.total)
			}
			bar := ui.Box(c.Key("clock-sync")).Absolute().Left(12).Right(12).Bottom(3).Height(2).PassThrough().Opacity(k)
			f := bar.AnimateTo("done", done, springShift)
			bar.Draw(func(p *ui.Painter, r ui.Rect) { paintSyncLine(p, r, f) })
		}
		if day != "" {
			ui.Text(c, day).FontSize(13.5).FontWeight(520).TextColor(crossInk.Alpha(0.74)).FontFeatures("tnum").NoWrap().
				TextShadow(0, 1, 2, crossShadow)
			ui.Box(c).Width(1).Height(13).Shrink(0).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.42), At: 0.5},
				{Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
		}
		ui.Text(c, at).FontSize(16).FontWeight(640).TextColor(crossInk).FontFeatures("tnum").NoWrap().
			TextShadow(0, 1, 3, crossShadow)
		// the face's hands at the minute of the day, the minute hand stepping on to the next with a little swing, as a
		// station clock's does; at midnight they are set back at once rather than turned back round
		face := ui.Box(c.Key("clock-face")).Width(22).Height(22).Shrink(0).Margin(0, 0, 0, 2)
		mins := float32(now.Hour()*60 + now.Minute())
		prev := ui.Local(face, "m", func() float32 { return mins })
		if mins < *prev {
			face.Jump("m", mins)
		}
		*prev = mins
		m := face.AnimateTo("m", mins, clockTick)
		face.Draw(func(p *ui.Painter, r ui.Rect) { paintClock(p, r, m) })
	})
	if sy.busy || k > 0.004 {
		return 25 * k // the ring's room and its gap to the day, less the gap its margin takes back as it closes
	}
	return 0
}

// syncFade is how the sync's ring and line come and go in the clock's pane, and clockTick how the clock's minute hand
// steps on.
var (
	syncFade  = ui.Animation{Duration: 260 * time.Millisecond}
	clockTick = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.38}}
)

// crossDay is t's day and its time as the PS3 wrote them at the top right, short: "12/4" and "10:21 AM", "4.12" and
// "10:21".
func crossDay(t time.Time) (day, at string) {
	return i18n.FormatDate(lang, t, i18n.DateOptions{Skeleton: "Md"}), i18n.FormatDate(lang, t, i18n.DateOptions{Skeleton: "jm"})
}

// paintClock paints a PS3 XMB optical clock in r with its hands at mins minutes into the day: a translucent dark-glass
// dial inside a luminous white-silver optical ring, delicate white hour ticks (brighter on the quarters), and crisp
// white hands over a gleaming center pin, matching XMB's white monochrome icon language.
func paintClock(p *ui.Painter, r ui.Rect, mins float32) {
	d := min(r.W, r.H)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := d/2 - 1.0
	dial := ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}
	// soft optical outer glow behind the luminous ring
	p.Shadow(dial, rad, 0, 0, 4.5, 0, ui.RGBA(215, 232, 255, 0.28))
	// translucent smoked-glass inner face with subtle top specular reflection
	p.FillRadialGradient(dial, ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.22}, Radius: rad * 1.4, Stops: []ui.GradientStop{
		{Color: ui.RGBA(255, 255, 255, 0.20), At: 0},
		{Color: ui.RGBA(24, 32, 54, 0.42), At: 0.55},
		{Color: ui.RGBA(6, 10, 22, 0.62), At: 1}}}, rad)
	// luminous optical rim
	p.StrokePath(new(ui.Path).Circle(cx, cy, rad), 1.35, ui.RGBA(255, 255, 255, 0.86))
	// subtle 12 hour marks in translucent white, quarters brighter and longer
	in := rad - 1.1
	for i := range 12 {
		a := float64(i) * math.Pi / 6
		sx, sy := float32(math.Sin(a)), -float32(math.Cos(a))
		r0, w, c := in*0.80, float32(0.75), ui.RGBA(255, 255, 255, 0.36)
		if i%3 == 0 {
			r0, w, c = in*0.66, 1.15, ui.RGBA(255, 255, 255, 0.86)
		}
		p.Line(cx+sx*r0, cy+sy*r0, cx+sx*in*0.92, cy+sy*in*0.92, w, c)
	}
	// hand paints a luminous white tapered hand at turns of a full turn, with a soft shadow behind it for depth
	hand := func(turns float32, length, tail, base, tip float32, alpha float32) {
		a := 2 * math.Pi * float64(turns)
		ux, uy := float32(math.Sin(a)), -float32(math.Cos(a))
		nx, ny := -uy, ux
		bx, by := cx-ux*tail, cy-uy*tail
		ex, ey := cx+ux*length, cy+uy*length
		draw := func(dx, dy float32, col ui.Color) {
			path := new(ui.Path).MoveTo(bx+dx+nx*base/2, by+dy+ny*base/2).
				LineTo(ex+dx+nx*tip/2, ey+dy+ny*tip/2).
				LineTo(ex+dx-nx*tip/2, ey+dy-ny*tip/2).
				LineTo(bx+dx-nx*base/2, by+dy-ny*base/2).Close()
			p.FillPath(path, col)
			p.FillPath(new(ui.Path).Circle(ex+dx, ey+dy, tip/2), col)
		}
		draw(0, 0.7, ui.RGBA(0, 0, 0, 0.45))
		draw(0, 0, ui.RGBA(255, 255, 255, alpha))
	}
	hand(mins/720, in*0.52, in*0.10, 1.9, 1.1, 0.94)
	hand(mins/60, in*0.78, in*0.14, 1.5, 0.85, 0.98)
	p.FillPath(new(ui.Path).Circle(cx, cy, 1.65), ui.RGBA(255, 255, 255, 0.98))
}
