package main

import (
	"errors"
	"log"
	"regexp"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Quick capture: a small panel over everything, a global key away, to put a
// thought into the journal's day - or into a page of its own - without going
// to the app. ⌘↵ (Ctrl↵) adds it, Esc puts the panel away; ↵ breaks the line.

// the key tried first, then the next; the desktop may bind others (Wayland
// asks the user)
var quickShortcuts = []string{"CmdOrCtrl+Alt+N", "Alt+Shift+N"}

const (
	quickW, quickH = 580, 250
	quickDay       = 0 // into today's page of the journal
	quickPage      = 1 // as a page of its own
)

// quickNote is the panel: what is typed, and where it goes.
type quickNote struct {
	a        *app
	panel    *mygo.Window
	text     string
	mode     int
	input    ui.Handle
	shortcut string
	said     string // what happened to the last note, shown in the panel
	leaving  bool   // the app is quitting: the panel closes, as every window does

	focusWanted bool // the text takes the focus when the panel is shown
}

// listItem starts a line that is already a list's or a task's.
var listStart = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)

// noteLines is text as the lines of a list: each a bullet, unless it is one,
// and "[]" a task.
func noteLines(text string) []string {
	var out []string
	for _, ln := range strings.Split(strings.TrimSpace(text), "\n") {
		ln = strings.TrimRight(ln, " \t\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		switch {
		case strings.HasPrefix(ln, "[]"):
			ln = "- [ ]" + ln[2:]
		case strings.HasPrefix(ln, "[ ]"):
			ln = "- " + ln
		case !listStart.MatchString(ln):
			ln = "- " + ln
		}
		out = append(out, ln)
	}
	return out
}

// quickCollection is the collection a note as a page goes to: the one shown,
// or the first that is not the journal.
func (a *app) quickCollection() *Collection {
	if c := a.currentColl(); c != nil && !c.Journal {
		return c
	}
	for _, c := range a.lib.Collections {
		if !c.Journal {
			return c
		}
	}
	return nil
}

// captureNote puts text away: lines at the end of today's page of the
// journal, or a page of its own; it says what it did.
func (a *app) captureNote(mode int, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", errors.New(locales.QuickErrEmpty())
	}
	if mode == quickPage {
		return a.captureAsPage(text)
	}
	p, err := a.todayPage()
	if err != nil {
		return "", err
	}
	if p == a.pane().page {
		a.flush()
	}
	body, err := p.Body()
	if err == nil {
		err = bodyReadable(body) // what this version does not read would be dropped by writing it again
	}
	if err != nil {
		return "", err
	}
	if err := p.Save(appendBody(body, importMarkdown(strings.Join(noteLines(text), "\n")+"\n"))); err != nil {
		return "", err
	}
	a.takeOutside(p) // the page, if it is open, shows it
	a.linksStale()
	a.noticePage = p
	return locales.QuickAddedToJournal(), nil
}

// captureAsPage makes a page of the note: its first line is the title.
func (a *app) captureAsPage(text string) (string, error) {
	c := a.quickCollection()
	if c == nil {
		return "", errors.New(locales.QuickErrNoCollection())
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	title := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[0]), "#- "))
	if title == "" {
		title = "Not"
	}
	if r := []rune(title); len(r) > 60 {
		title = strings.TrimSpace(string(r[:60])) + "…"
	}
	p, err := c.NewPage(nil, title)
	if err != nil {
		return "", err
	}
	rest := strings.TrimSpace(strings.Join(lines[1:], "\n"))
	if title != strings.TrimSpace(lines[0]) { // cleaned or cut: the text stays whole
		rest = strings.TrimSpace(text)
		rest, _ = SplitTitle(rest, title) // but not the heading that is the title
	}
	if err := p.SaveText(rest); err != nil {
		return "", err
	}
	a.linksStale()
	a.noticePage = p
	return locales.QuickPageAdded(title, collDisplayName(c)), nil
}

// view is the panel.
func (q *quickNote) view(c *ui.Context) {
	a := q.a
	// what the app holds that a frame reads, taken under its lock: this window is drawn beside the main one, and a note
	// added from it (submit) takes the lock itself, so it is not held for the frame
	a.mu.Lock()
	theme, waves, where, zoom := a.settings.Theme, !a.settings.NoWaves && !fx.still, q.where(), a.windowZoom()
	a.mu.Unlock()
	if c.Zoom() != zoom { // the window's zoom, as the main window's (winzoom.go)
		c.SetZoom(zoom)
	}
	ryugo.Root(c, ryugo.Options{Mode: []ryugo.Mode{ryugo.ModeInherit, ryugo.Light, ryugo.Dark}[theme%3], Waves: waves})
	t := ryugo.From(c)
	cl := t.Colors
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(cl.Card)
	}
	if c.Shortcut(0, ui.KeyEscape) && q.panel != nil {
		q.panel.Hide()
	}
	if c.Shortcut(ui.Cmd, ui.KeyEnter) {
		q.submit()
	}
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ryugo.Segmented(c.Key("quick-mode"), &q.mode, []string{locales.QuickToJournal(), locales.QuickNewPage()}, ryugo.SegmentedOptions{Label: locales.QuickWhere(), Size: ryugo.Sm})
			ui.Text(c, where).FontSize(12.5).TextColor(cl.Muted).Grow(1).MaxLines(1)
			ui.Text(c, locales.CommonQuickNote()).FontSize(12.5).FontWeight(620).TextColor(cl.Muted)
		})
		ph := locales.QuickJournalPlaceholder()
		if q.mode == quickPage {
			ph = locales.QuickPagePlaceholder()
		}
		area := a.fieldMenu(ryugo.Textarea(c.Key("quick-text"), &q.text, ryugo.TextareaOptions{Placeholder: ph, Label: locales.QuickNote(), Rows: 4, MaxRows: 4}), &q.text, fieldOpts{}).Bind(&q.input)
		if q.focusWanted {
			area.Focus()
			q.focusWanted = false
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			s := q.said
			if s == "" {
				s = locales.QuickKeys()
			}
			ui.Text(c, s).FontSize(12).TextColor(cl.Muted).Grow(1)
			if ryugo.Button(c.Key("quick-add"), locales.CommonAdd(), ryugo.ButtonOptions{Color: cl.Accent, Variant: ryugo.Soft, Size: ryugo.Sm}).Clicked() {
				q.submit()
			}
		})
	})
}

// where says where the note will go.
func (q *quickNote) where() string {
	if q.mode == quickPage {
		if c := q.a.quickCollection(); c != nil {
			return "→ " + collDisplayName(c)
		}
		return ""
	}
	if c := q.a.journalColl(); c != nil {
		return locales.QuickTarget(collDisplayName(c))
	}
	return ""
}

// submit adds the note and puts the panel away.
func (q *quickNote) submit() {
	if strings.TrimSpace(q.text) == "" {
		return
	}
	var msg string
	err := q.a.do(func() error {
		var err error
		msg, err = q.a.captureNote(q.mode, q.text)
		if err == nil {
			q.a.say(toastOK, msg)
		}
		return err
	})
	if err != nil {
		q.said = locales.CommonDidntWork(err.Error())
		return
	}
	q.text, q.said = "", ""
	if q.panel != nil {
		q.panel.Hide()
	}
}

// newQuick makes the panel, hidden, and gives it its key.
func newQuick(a *app) *quickNote {
	q := &quickNote{a: a}
	q.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:         locales.CommonQuickNote(),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		CornerRadius:  16,
		Width:         quickW,
		Height:        quickH,
		DisableResize: true,
		Content:       ui.View(q.view),
	})
	// put away, not closed: it shows again as it was, a draft kept; but when the app quits
	// it closes, or the quit stops at it and the app stays on with no window
	q.panel.OnClose(func(e *mygo.CloseEvent) {
		if q.leaving {
			return
		}
		e.PreventDefault()
		q.panel.Hide()
	})
	q.panel.OnBlur(q.panel.Hide)
	keys := quickShortcuts
	if k := a.settings.QuickKey; k != "" { // the one chosen first
		keys = append([]string{k}, keys...)
	}
	for _, s := range keys {
		if err := mygo.GlobalShortcut.Register(s, q.toggle); err == nil {
			q.shortcut = s
			break
		} else {
			log.Printf("quick note, shortcut %s: %v", s, err)
		}
	}
	return q
}

// show brings the panel up on the display with the pointer, a third of the
// way down, with the text ready to type in.
func (q *quickNote) show() {
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := q.panel.Size()
	q.panel.SetPosition(d.WorkArea.X+(d.WorkArea.Width-w)/2, d.WorkArea.Y+(d.WorkArea.Height-h)/3)
	q.said, q.focusWanted = "", true
	q.panel.Show()
	q.panel.Invalidate()
}

func (q *quickNote) toggle() {
	if q.panel.IsVisible() {
		q.panel.Hide()
	} else {
		q.show()
	}
}

// showQuick shows the panel; there is none in the tests.
func (a *app) showQuick() {
	if a.quick != nil && a.quick.panel != nil {
		a.quick.show()
	}
}

// quickKeys is the key of the panel, as the palette shows it.
func (a *app) quickKeys() string {
	if a.quick == nil {
		return ""
	}
	return strings.NewReplacer("CmdOrCtrl+", "⌘", "Alt+", "⌥", "Shift+", "⇧").Replace(a.quick.shortcut)
}

// setShortcut gives the panel another global key; the old one is kept when
// the new one cannot be had.
func (q *quickNote) setShortcut(acc string) error {
	if acc == "" || acc == q.shortcut {
		return nil
	}
	old := q.shortcut
	if old != "" {
		mygo.GlobalShortcut.Unregister(old)
	}
	if err := mygo.GlobalShortcut.Register(acc, q.toggle); err != nil {
		if old != "" {
			mygo.GlobalShortcut.Register(old, q.toggle)
		}
		return err
	}
	q.shortcut = acc
	return nil
}
