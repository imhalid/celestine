package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The page's properties section, under its title, as Thymer's: a row per
// property of its collection, then of its own - its name, its value to change - and
// "+ Add property", which adds one to this page alone (#487); the collection's are added in its settings. A
// property's name opens it to rename it, change its options or, one of the page's own, delete it.

// propEdit is the property dialog: a new property, or one to change.
type propEdit struct {
	open    bool
	coll    *Collection
	page    *Page  // set for a property of this page alone
	id      string // "" for a new one
	name    string
	typ     int // index in PropTypes
	options string
	err     string
}

// A property's value is quiet, so as not to pull the eye from the page: plain text, side by side with the others
// under the title, with no name and no field drawn around it until the pointer is on it or it is being changed (#722).
// A choice opens a menu, a date a small calendar; every value is one height, so that they sit on one line.
const (
	propValW = 300
	propRowH = 28
	propFs   = 13.5
)

var iconChevronBack = icon(`<path d="M14.5 6.5 9 12l5.5 5.5"/>`)

func (a *app) propsSection(c *ui.Context, pn *paneState, p *Page) {
	ui.Column(c).Gap(1).Padding(0, 0, 14, 0).Children(func() {
		// the values side by side, wrapping, with no names: an empty one says its property's name in its place (#722)
		if props := p.Properties(); len(props) > 0 {
			ui.Row(c.Key("prop-values")).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
				for _, pr := range props {
					a.propRow(c, p, pr)
				}
			})
		}
		ui.Row(c).Gap(2).Padding(2, 0, 0, 0).Children(func() {
			if a.quietButton(c.Key("add-prop"), iconPlus, locales.CommonAddProperty()) {
				a.addProp(p)
			}
		})
	})
}

// addProp opens the dialog that adds a property to page p: the button under its title, the page menu's line, and
// ⌥⌘P from its text, as the keys alone reach it (#698).
func (a *app) addProp(p *Page) {
	if p != nil {
		a.prop = propEdit{open: true, coll: p.Coll, page: p}
	}
}

// propStop makes tr, a property's value under the page's title, one of the head's stops (headNav), taking ↑ and ↓
// when arrows; ⇧↵ on it opens the property's menu: to change it, clear its value or delete it, as a right click does.
func (a *app) propStop(c *ui.Context, tr ui.Element, p *Page, pr *Property, arrows bool) {
	if arrows {
		xmbStop(c, tr)
	} else {
		xmbStopKeys(c, tr)
	}
	if tr.Focused() && tr.Shortcut(ui.Shift, ui.KeyEnter) {
		b := tr.LayoutBounds()
		a.showContext(b.X, b.Y+b.H, a.propRowMenu(p, pr))
	}
}

// quietButton is a small button of an icon and a few words, under a page's title or as a line of a popover: faint
// until the pointer or the keys are on it, then the PS3's bar of light, its words white and blooming.
func (a *app) quietButton(c *ui.Context, glyph *ui.SVG, label string) bool {
	b := ui.ButtonBase(c).Row().Height(28).Gap(7).Padding(0, 10, 0, 8).Radius(rad(4)).AlignItems(ui.Center).
		Label(label).Cursor(ui.CursorPointer).FocusRing(false)
	// a stop of the arrows where there are (the page's head): ↑ and ↓ go on, ← and → to the button beside it
	if i := xmbStop(c, b); i >= 0 {
		switch {
		case b.Shortcut(0, ui.KeyRight):
			xmbNavMove(c, i, 1)
			c.Invalidate()
		case b.Shortcut(0, ui.KeyLeft):
			if xmbNavMove(c, i, -1) {
				c.Invalidate()
			}
		}
	}
	lit := b.Hovered() || xmbShowsFocus(c, b)
	color := crossInk.Alpha(0.72)
	if lit {
		xmbLit(b)
		color = crossInk
	}
	b.Children(func() {
		ui.Icon(c, glyph).Width(14).Height(14).TextColor(color)
		tx := ui.Text(c, label).FontSize(13).TextColor(color).NoWrap()
		if lit {
			xmbBloom(tx)
		}
	})
	return b.Clicked()
}

// propCell is the place of a value: no fill, but when hot, the pointer on it or it being changed. In the page's
// properties it is a column's width; in a table's cell (fill) it takes the cell's (#693).
func propCell(c *ui.Context, e ui.Element, hot, fill bool, ink ui.Color) ui.Element {
	t := c.Theme()
	if !fill { // under the title, a badge of glass in its color, as wide as what it shows, beside the others (#723)
		return propBadge(e, hot, ink)
	}
	e.Grow(1).MinWidth(0).Margin(0, -6)
	e.Height(propRowH).Padding(0, 8).Radius(rad(6)).AlignItems(ui.Center).Justify(ui.Start).Gap(6).
		Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true})
	if hot {
		e.Background(t.SurfaceHover)
	} else {
		e.Background(t.SurfaceHover.Alpha(0))
	}
	return e
}

// propEmpty is what a value without one shows: a faint "Boş".
func propEmpty(c *ui.Context, word string) {
	ui.Text(c, word).FontSize(propFs).TextColor(c.Theme().TextMuted.Alpha(0.5)).NoWrap()
}

// propBadge makes e a value's badge under the page's title (#723): glass edged in its color ink, as a choice's badge
// is, lit while hot, the pointer on it or it being changed.
func propBadge(e ui.Element, hot bool, ink ui.Color) ui.Element {
	top, edge := float32(0.14), float32(0.32)
	if hot {
		top, edge = 0.22, 0.75
		e.Shadow(0, 0, 10, 0, ink.Alpha(0.35))
	}
	return e.MaxWidth(propValW).Height(propBadgeH).Padding(0, 9).Radius(rad(4)).AlignItems(ui.Center).Justify(ui.Start).Gap(6).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, top), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.05), At: 1}}}).
		Border(1, ink.Alpha(edge)).Transition(ui.ElementTransition{Duration: 120 * time.Millisecond, Colors: true, Shadows: true})
}

// propBadgeH is how tall a value's badge is.
const propBadgeH = 24

// valueInk is the color of page p's value v of pr under its title (#723): a choice's option's, as its badge in a
// table; any other its property's own, so that a property keeps its color from page to page; an empty one faint.
func valueInk(c *ui.Context, pr *Property, v string) ui.Color {
	switch {
	case v == "":
		return crossInk.Alpha(0.55)
	case pr.Type == PropChoice:
		return choiceInk(c, v)
	}
	return choiceInk(c, pr.Name)
}

// emptyWord is what an empty value of pr says: in a table's cell, that it is empty; under a page's title, where no
// name is beside it, its property's name (#722).
func emptyWord(pr *Property, fill bool) string {
	if fill {
		return locales.CommonEmpty()
	}
	return pr.Name
}

// propWordsW is how wide s is at a value's size.
func (a *app) propWordsW(s string) float32 {
	w, _ := ui.ShapeRichTextWith([]ui.Span{{Text: s, Size: propFs}}, a.font, ui.TextShape{}).Size()
	return w
}

// propRow is a property of page p under its title: its value to change, with no name beside it, among the others
// (#722); its menu, to change the property itself, is the value's right click and ⇧↵.
func (a *app) propRow(c *ui.Context, p *Page, pr *Property) {
	key := p.Dir + "|" + pr.ID
	ui.Row(c.Key("prop-row:" + key)).AlignItems(ui.Center).MinWidth(0).Children(func() {
		a.propValue(c, p, pr, key, false)
	})
}

// propValue is page p's value of property pr, to change where it shows: in the page's properties, or in a table's
// cell (fill) for the kinds a cell edits (inTableEdit).
func (a *app) propValue(c *ui.Context, p *Page, pr *Property, key string, fill bool) {
	switch pr.Type {
	case PropChoice:
		a.propChoice(c, p, pr, key, fill)
	case PropDate:
		a.propDate(c, p, pr, key, fill)
	case PropTags, PropAliases:
		a.propTagsCell(c, p, pr, key, fill)
	case PropPage:
		a.propPageLink(c, p, pr, key)
	case PropFile:
		a.propFile(c, p, pr, key)
	default:
		a.propText(c, p, pr, key, fill)
	}
}

// inTableEdit reports whether a table's cell edits a value of kind typ where it is: a choice, a date, tags and the
// kinds typed. A page or a file is shown, and its page opened to change it.
func inTableEdit(typ string) bool { return typ != PropPage && typ != PropFile }

// propChoice is a choice's value, a badge of glass in the option's color, which opens the menu of its options.
func (a *app) propChoice(c *ui.Context, p *Page, pr *Property, key string, fill bool) {
	kc := c.Key("prop-val:" + key)
	tr := ui.ButtonBase(kc).Role(ui.RolePopUpButton).Label(locales.PropsValueLabel(pr.Name)).Cursor(ui.CursorPointer).FocusRing(false)
	a.contextOn(tr, func() []menuItem { return a.propRowMenu(p, pr) })
	a.propStop(c, tr, p, pr, true)
	open := ui.Local(tr, "open", func() bool { return false })
	if tr.Clicked() {
		*open = !*open
	}
	tr.Expanded(*open)
	cellFocus(c, tr, key)
	hot := tr.Hovered() || xmbShowsFocus(c, tr) || *open
	v := p.Value(pr)
	propCell(c, tr, hot, fill, valueInk(c, pr, v))
	tr.Children(func() {
		if v == "" {
			if !fill || hot { // a table's empty cells stay quiet
				propEmpty(c, emptyWord(pr, fill))
			}
			return
		}
		if !fill { // the cell is the badge itself
			ui.Text(c, v).FontSize(propFs).FontWeight(500).TextColor(choiceInk(c, v)).NoWrap()
			return
		}
		xmbBadge(c, v, choiceInk(c, v))
	})
	xmbMenu(kc, tr, open, func(m *xmbMenuList) {
		if m.Item(locales.CommonEmpty(), v == "") && v != "" {
			a.setValue(p, pr.ID, "")
		}
		for _, o := range pr.Options {
			if m.Item(o, v == o) && v != o {
				a.setValue(p, pr.ID, o)
			}
		}
	})
}

// propDate is a date's value, which opens a small calendar to choose another, or to take it away.
func (a *app) propDate(c *ui.Context, p *Page, pr *Property, key string, fill bool) {
	t := c.Theme()
	var d time.Time
	if v := p.Props[pr.ID]; v != "" {
		d, _ = time.Parse("2006-01-02", v)
	}
	kc := c.Key("prop-val:" + key)
	tr := ui.ButtonBase(kc).Role(ui.RolePopUpButton).Label(locales.PropsValueLabel(pr.Name)).Cursor(ui.CursorPointer).FocusRing(false)
	a.contextOn(tr, func() []menuItem { return a.propRowMenu(p, pr) })
	open := ui.Local(tr, "open", func() bool { return false })
	month := ui.Local(tr, "month", func() time.Time { return time.Time{} })
	cur := ui.Local(tr, "cur", func() time.Time { return time.Time{} }) // the day the keys are on
	pick := func(day time.Time) {
		a.setValue(p, pr.ID, day.Format("2006-01-02"))
		*open = false
		tr.Focus()
	}
	if *open { // the arrows go along the days, a week up or down; ↵ chooses the day, ⌫ takes the date away
		step := 0
		switch {
		case tr.Shortcut(0, ui.KeyEnter), tr.Shortcut(0, ui.KeySpace):
			pick(*cur)
		case tr.Shortcut(0, ui.KeyLeft):
			step = -1
		case tr.Shortcut(0, ui.KeyRight):
			step = 1
		case tr.Shortcut(0, ui.KeyUp):
			step = -7
		case tr.Shortcut(0, ui.KeyDown):
			step = 7
		case tr.Shortcut(0, ui.KeyBackspace) || tr.Shortcut(0, ui.KeyDelete):
			a.setValue(p, pr.ID, "")
			*open = false
		}
		if step != 0 {
			*cur = cur.AddDate(0, 0, step)
			*month = *cur
		}
	}
	a.propStop(c, tr, p, pr, !*open) // open, the arrows are the calendar's
	if tr.Clicked() {
		if *open = !*open; *open {
			if *month = d; d.IsZero() {
				*month = a.clock()
			}
			*cur = *month
		}
	}
	tr.Expanded(*open)
	cellFocus(c, tr, key)
	hot := tr.Hovered() || xmbShowsFocus(c, tr) || *open
	propCell(c, tr, hot, fill, valueInk(c, pr, p.Props[pr.ID]))
	tr.Children(func() {
		if d.IsZero() {
			if !fill || hot { // a table's empty cells stay quiet
				propEmpty(c, emptyWord(pr, fill))
			}
			return
		}
		ink := t.Text
		if !fill {
			ink = valueInk(c, pr, p.Props[pr.ID])
		}
		ui.Text(c, shortDate(d)).FontSize(propFs).FontWeight(map[bool]int{true: 500, false: 400}[!fill]).TextColor(ink).NoWrap().FontFeatures("tnum")
	})
	xmbPopover(kc, tr, open, func() {
		xmbNavOff(c, func() { // its own keys, not stops of the page's head
			a.miniCalendar(c, month, d, *cur, pick)
			if !d.IsZero() && a.quietButton(c.Key("prop-date-clear"), iconClose, locales.PropsRemoveDate()) {
				a.setValue(p, pr.ID, "")
				*open = false
				tr.Focus()
			}
		})
	})
}

// miniCalendar is a month's days to choose one from, with the buttons to the months around it; cur, the day the keys
// are on, has a ring of light.
func (a *app) miniCalendar(c *ui.Context, month *time.Time, chosen, cur time.Time, pick func(time.Time)) {
	t := c.Theme()
	now := a.clock()
	first := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.Local)
	ui.Column(c).Gap(2).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(2).Padding(0, 0, 4, 4).Children(func() {
			ui.Text(c, monthYear(first, false)).FontSize(13.5).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			if a.iconButton(c.Key("cal-prev"), iconChevronBack, locales.CommonPreviousMonth()) {
				*month = first.AddDate(0, -1, 0)
			}
			if a.iconButton(c.Key("cal-next"), iconChevron, locales.CommonNextMonth()) {
				*month = first.AddDate(0, 1, 0)
			}
		})
		const cell = 30
		ui.Row(c).Children(func() {
			for _, w := range weekdayHeads(false) {
				ui.Box(c).Width(cell).Height(22).Center().Children(func() {
					ui.Text(c, w).FontSize(11).TextColor(t.TextMuted.Alpha(0.7))
				})
			}
		})
		start := weekStart(first)
		for w := range 6 {
			ui.Row(c.Key(w)).Children(func() {
				for i := range 7 {
					day := start.AddDate(0, 0, w*7+i)
					b := ui.Box(c.Key(i)).Width(cell).Height(cell - 2).Center().Radius(rad(6)).
						Role(ui.RoleButton).Label(shortDate(day)).Cursor(ui.CursorPointer)
					color := t.Text
					switch {
					case sameDay(day, chosen) && a.onWave(): // a plate of white light, as the PS3 lit what was set (#698)
						b.Background(ui.RGBA(255, 255, 255, 0.9))
						color = ui.RGB(10, 14, 28)
					case sameDay(day, chosen):
						b.Background(t.Accent)
						color = ui.RGB(255, 255, 255)
					case b.Hovered():
						b.Background(t.SurfaceHover)
					}
					if sameDay(day, cur) {
						b.Border(1.5, crossInk).Shadow(0, 0, 8, 0, crossBloom(1, 0.5))
					}
					if day.Month() != first.Month() && !sameDay(day, chosen) {
						color = t.TextMuted.Alpha(0.45)
					} else if sameDay(day, now) && !sameDay(day, chosen) {
						color = t.Accent
						if a.onWave() {
							color = crossInk
						}
					}
					b.Children(func() {
						ui.Text(c, strconv.Itoa(day.Day())).FontSize(12.5).TextColor(color).FontFeatures("tnum")
					})
					if b.Clicked() {
						pick(day)
					}
				}
			})
		}
	})
}

// propText is a value typed: text, a number or an address, written where it shows.
func (a *app) propText(c *ui.Context, p *Page, pr *Property, key string, fill bool) {
	t := c.Theme()
	buf := a.propBuf[key]
	if buf == nil {
		buf = new(string)
		a.propBuf[key] = buf
	}
	if a.propEditing != key { // what the page has, unless it is being typed
		*buf = p.Props[pr.ID]
	}
	kc := c.Key("prop-val:" + key)
	cell := ui.Row(kc).Cursor(ui.CursorText)
	empty := emptyWord(pr, fill)
	if fill && !cell.Hovered() && a.propEditing != key { // a table's empty cells stay quiet
		empty = ""
	}
	var in ui.Element
	cell.Children(func() {
		in = ui.TextInputBase(kc, buf).Grow(1).MinWidth(0).Placeholder(empty).PlaceholderColor(t.TextMuted.Alpha(0.5)).
			TextColor(t.Text).FontSize(propFs).FocusRing(false).Label(locales.PropsValueLabel(pr.Name))
		if !fill { // as wide as its words, or its placeholder's, and room for the caret after them
			shown := *buf
			if shown == "" {
				shown = empty
			}
			in.Width(a.propWordsW(shown) + 6)
		}
		a.ps3Field(in, *buf, caretLook{size: propFs})
		a.fieldMenu(in, buf, fieldOpts{oneLine: true, changed: func() { a.commitValue(p, pr.ID, key, *buf) }, more: func() []menuItem { return a.propRowMenu(p, pr) }})
	})
	if i, st := xmbStopKeys(c, in), a.xmb.current(); i >= 0 { // a stop of the page's head: ↑ and ↓ go on, ⇧↵ opens the property's menu
		menu := ui.Local(in, "menu", func() bool { return false }) // asked between frames, opened in the next
		if *menu {
			*menu = false
			b := in.LayoutBounds()
			a.showContext(b.X, b.Y+b.H, a.propRowMenu(p, pr))
		}
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == ui.Shift {
				*menu = true
				c.Invalidate()
				return true
			}
			return xmbNavKeyIn(st, i, k)
		})
	}
	if pr.Type == PropNumber { // a number takes what a number is made of, and nothing else as it is typed (#487)
		*buf = numberOnly(*buf)
	}
	cellFocus(c, in, key)
	propCell(c, cell, cell.Hovered() || in.Focused(), fill, valueInk(c, pr, *buf))
	if !fill && *buf != "" {
		in.TextColor(valueInk(c, pr, *buf)).FontWeight(500)
	}
	if a.propErr == key {
		cell.Border(1, ryugo.From(c).Colors.Up)
	}
	if cell.Clicked() {
		in.Focus()
	}
	switch {
	case in.Submitted():
		a.propEditSeen = true
		a.commitValue(p, pr.ID, key, *buf)
	case in.Focused():
		a.propEditing, a.propEditPage, a.propEditID, a.propEditSeen = key, p, pr.ID, true
	case a.propEditing == key: // the focus went elsewhere
		a.propEditing, a.propEditPage, a.propEditID = "", nil, ""
		a.commitValue(p, pr.ID, key, *buf)
	}
}

// flushPropEdit commits any property text field currently being typed into before navigation,
// screen change, or shutdown drops it from the frame without a blur event.
func (a *app) flushPropEdit() {
	key, p, id := a.propEditing, a.propEditPage, a.propEditID
	if key == "" || p == nil || id == "" {
		a.propEditing, a.propEditPage, a.propEditID = "", nil, ""
		return
	}
	a.propEditing, a.propEditPage, a.propEditID = "", nil, ""
	if buf := a.propBuf[key]; buf != nil && *buf != p.Props[id] {
		a.commitValue(p, id, key, *buf)
	}
}

// numberOnly is s with only what a number is written with: digits, a sign before them and one decimal mark,
// a point or a comma.
func numberOnly(s string) string {
	var b strings.Builder
	mark := false
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case (r == '-' || r == '+') && i == 0:
		case (r == '.' || r == ',') && !mark:
			mark = true
		default:
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// commitValue writes a typed value; one that doesn't fit stays, marked.
func (a *app) commitValue(p *Page, id, key, v string) {
	a.propErr = ""
	if p == a.pane().page {
		a.flush()
	}
	if err := p.SetValue(id, v); err != nil {
		a.propErr = key
		a.say(toastErr, err.Error())
	}
}

func (a *app) setValue(p *Page, id, v string) {
	if p == a.pane().page {
		a.flush()
	}
	if err := p.SetValue(id, v); err != nil {
		a.fail(err)
	}
}

// propDialog adds a property, or changes or deletes one.
func (a *app) propDialog(c *ui.Context) {
	e := &a.prop
	title := locales.CommonAddProperty()
	if e.id != "" {
		title = locales.PropsEditProperty()
	}
	a.xmbDialog(c.Key("prop-dialog"), &e.open, ryugo.DialogOptions{Title: title, Width: 440, Footer: func() {
		if e.id != "" && e.page != nil && xmbButton(c.Key("prop-delete"), locales.CommonDeleteProperty(), ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Up, Variant: ryugo.Soft, Size: ryugo.Sm}).Clicked() {
			a.removePageProperty(e.page, e.id)
			e.open = false
		}
		ui.Spacer(c)
		label := locales.SlashGroupInsert()
		if e.id != "" {
			label = locales.CommonSave()
		}
		if xmbButton(c.Key("prop-save"), label, ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.saveProp()
		}
	}}, func() {
		cl := ryugo.From(c).Colors
		ui.Column(c).Gap(14).Children(func() {
			xmbField(c, ryugo.FieldOptions{Label: locales.CommonName()}, func() {
				in := a.fieldMenu(xmbInput(c.Key("prop-name-in"), &e.name, ryugo.InputOptions{Label: locales.CommonThePropertysName(), Placeholder: locales.PropsStatusAuthorDue()}), &e.name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.saveProp()
				}
			})
			if e.id == "" {
				xmbField(c, ryugo.FieldOptions{Label: locales.CommonKind()}, func() {
					xmbSelect(c.Key("prop-type"), &e.typ, propTypeOptions(), ryugo.SelectOptions{Label: locales.CommonKind()})
				})
			}
			if e.typ >= 0 && PropTypes[e.typ].Type == PropChoice {
				xmbField(c, ryugo.FieldOptions{Label: locales.CommonChoices(), Help: locales.CollectionChoicesHelp()}, func() {
					tags := CleanOptions(strings.Split(e.options, ","))
					before := strings.Join(tags, ",")
					a.tagsField(c, "prop-options", &tags, locales.CommonTypeChoice(), locales.CommonAddChoice())
					if now := strings.Join(tags, ","); now != before {
						e.options = now
					}
				})
			}
			if e.id != "" && e.page == nil { // the collection's: every page of it has it, and its settings take it away
				ui.Text(c, locales.PropsCollectionsProperty(collDisplayName(e.coll))).FontSize(ryugo.FsSm).TextColor(cl.Muted)
			}
			if e.err != "" {
				ui.Text(c, e.err).FontSize(ryugo.FsSm).TextColor(cl.Up)
			}
		})
	})
}

func (a *app) saveProp() {
	e := &a.prop
	opts := strings.Split(e.options, ",")
	var err error
	switch {
	case e.page != nil && e.id == "":
		_, err = e.page.AddProperty(e.name, PropTypes[max(e.typ, 0)].Type, opts)
	case e.page != nil:
		err = e.page.EditProperty(e.id, e.name, opts)
	case e.id == "":
		_, err = e.coll.AddProperty(e.name, PropTypes[max(e.typ, 0)].Type, opts)
	default:
		err = e.coll.EditProperty(e.id, e.name, opts)
	}
	if err != nil {
		e.err = err.Error()
		return
	}
	e.open, e.err = false, ""
}

// propRowMenu is what a property's row offers on a right click, after its text's lines: the property
// to change, its value to clear and, one of the page's own, the property to delete. The collection's are
// deleted in its settings, not from one of its pages (#487).
func (a *app) propRowMenu(p *Page, pr *Property) []menuItem {
	id := pr.ID
	out := []menuItem{{title: "props_editPropertyMenu", glyph: iconEdit, run: func() { a.editProp(p, pr) }}}
	if p.Props[id] != "" {
		out = append(out, menuItem{title: "props_clearValue", glyph: iconClose, run: func() { a.setValue(p, id, "") }})
	}
	if !p.IsOwn(id) {
		return out
	}
	return append(out, menuItem{title: "common_deleteProperty", group: "~", glyph: iconTrash, danger: true, run: func() {
		a.removePageProperty(p, id)
	}})
}

// editProp opens the dialog of property pr: the page's own, or its collection's.
func (a *app) editProp(p *Page, pr *Property) {
	a.prop = propEdit{open: true, coll: p.Coll, id: pr.ID, name: pr.Name, options: strings.Join(pr.Options, ", ")}
	if p.IsOwn(pr.ID) {
		a.prop.page = p
	}
	a.prop.typ = slices.IndexFunc(PropTypes, func(x struct{ Type, Name string }) bool { return x.Type == pr.Type })
}

// removePageProperty takes page p's own property id away, with a way back that brings its value too.
func (a *app) removePageProperty(p *Page, id string) {
	own, value := slices.Clone(p.Own), p.Props[id]
	if p == a.pane().page {
		a.flush()
	}
	if err := p.RemoveProperty(id); err != nil {
		a.fail(err)
		return
	}
	a.toastAction(locales.PropsPropertyDeleted(), locales.CommonUndo(), func() {
		p.Own = own
		if value != "" {
			p.Props[id] = value
		}
		if p == a.pane().page {
			a.flush()
		}
		body, err := p.Body()
		if err == nil {
			err = p.Save(body)
		}
		if err != nil {
			a.fail(err)
		}
	})
}
