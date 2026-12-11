package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// More of the status bar, as the settings choose (Ayarlar ▸ Durum çubuğu): where the caret is.

// caretPos is the paragraph the caret is in (from 1) and its place in it.
func caretPos(t richtext.Text, caret int) (line, col int) {
	for at := range t.Paragraphs() {
		if at > caret {
			break
		}
		line++
	}
	ps, _ := t.ParagraphRange(min(caret, t.Len()))
	return max(line, 1), caret - ps + 1
}

// statusExtras draws the pieces of the status bar the settings ask for,
// while a page is open.
func (a *app) statusExtras(c *ui.Context) {
	if a.pane().page == nil || a.pane().doc == nil || a.noPage() {
		return
	}
	if a.settings.ShowPos {
		_, caret := a.pane().doc.Selection()
		line, col := caretPos(a.pane().doc.Text(), caret)
		colInk := c.Theme().TextMuted
		if a.onWave() {
			colInk = crossInk.Alpha(0.76)
		}
		tx := ui.Text(c, locales.SidebarLineColumn(line, col)).FontSize(11.5).FontFeatures("tnum").TextColor(colInk).MaxLines(1)
		if a.onWave() {
			tx.TextShadow(0, 1, 3, crossShadow)
		}
	}
}

// hint is a key to press, and what it does.
type hint struct{ key, what string }

// hints are the keys that can be pressed now, by where the user is: the first the most useful. The keys known to
// all (⌘P, ⌘K, ⌘F) are not among them: the palette lists every key.
func (a *app) hints() []hint {
	switch {
	case a.pal.open:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"Esc", "off3"}, {">", "commands3"}, {"#", "tags4"}}
	case a.pane().find.open:
		return []hint{{"↵", "next"}, {"⇧↵", "previous"}, {"Esc", "off3"}}
	case a.slash.open:
		return []hint{{"↑↓", "choose2"}, {"↵", "insert"}, {"Esc", "off3"}}
	case a.pane().screen == screenAccount && a.acctSignedOut() && (a.ac.mode == "" || a.ac.mode == "invite" || a.ac.mode == "login"):
		return []hint{{"↑↓", "choose2"}, {"←→", "account_hintSwitch"}, {"Esc", "cross_home"}} // the sign-in, its ways tabs
	case a.pane().screen == screenAccount:
		return []hint{{"↑↓", "choose2"}, {"Esc", "cross_home"}}
	case a.pane().screen == screenTag: // its rows, the strip of tags ← and → go along (#714)
		return []hint{{"↑↓", "choose2"}, {"←→", "tags_hintOther"}, {"↵", "on"}, {"Esc", "cross_home"}}
	case a.pane().screen == screenSearch:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"⇧↵", "common_choices"}, {"Esc", "cross_home"}}
	case a.pane().screen == screenCollection && a.pane().coll != nil && a.pane().coll.Journal && a.pane().calLine > 0:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"⇧↵", "common_choices"}, {"Esc", "common_back"}} // in the day's pages
	case a.pane().screen == screenCollection && a.pane().coll != nil && a.pane().coll.Journal: // the calendar
		return []hint{{"←→↑↓", "calendar_hintDay"}, {"↵", "on"}, {"⇞⇟", "calendar_hintMonth"}, {"Esc", "cross_home"}}
	case a.pane().screen == screenCollection && a.pane().bulk.on: // pages being chosen (#703)
		return []hint{{"↑↓", "choose2"}, {"↵", "views_select"}, {"⌫", "moveToTrash"}, {"Esc", "bulk_done"}}
	case a.pane().screen == screenCollection:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"⇧↵", "common_choices"}, {"⌫", "moveToTrash"}, {"⌘N", "newPage3"}, {"Esc", "cross_home"}}
	case a.atHome(a.pane()) && a.pane().crossPick != nil:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"Esc", "off3"}}
	case a.atHome(a.pane()) && len(a.pane().crossFolders) > 0:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"Space", "common_choices"}, {"←", "common_back"}}
	case a.atHome(a.pane()):
		return []hint{{"←→↑↓", "choose2"}, {"↵", "on"}, {"Space", "common_choices"}}
	case a.pane().screen == screenPage && a.pane().page != nil && panelHadFocus:
		return []hint{{"↑↓", "choose2"}, {"↵", "on"}, {"←", "common_back"}, {"Esc", "off3"}}
	case a.pane().screen == screenPage && a.pane().page != nil && a.pane().titleFocused:
		return []hint{{"↵", "intoTheText"}}
	case a.pane().screen == screenPage && a.pane().page != nil:
		return []hint{{"⌘.", "common_blockMenu"}, {"⇧⌘.", "common_choices"}, {"⇧⌘\\", "common_sidePanel"}, {"Esc", "cross_home"}}
	}
	return nil
}

// statusHints writes the keys that can be pressed now, at the left of the status bar, in the room the
// bar has: the ones that do not fit are left out, not squeezed. On the wave they are the PS3's prompts (keyPrompt);
// on a wallpaper, chips of the theme.
func (a *app) statusHints(c *ui.Context) {
	cl := ryugo.From(c).Colors
	wave := a.onWave()
	row := ui.Row(c.Key("status-hints")).Grow(1).MinWidth(0).Gap(map[bool]float32{true: 18, false: 12}[wave]).
		AlignItems(ui.Center).ClipX() // across: the prompts glow over and under it
	if a.settings.HideHints || phone { // a phone has no keys to press
		row.Height(0)
		return
	}
	row.Children(func() {
		for _, h := range a.hints() {
			ui.Row(c.Key("hint:" + h.key)).Gap(map[bool]float32{true: 7, false: 5}[wave]).AlignItems(ui.Center).Shrink(0).Children(func() {
				if wave {
					keyPrompt(c, h.key)
					ui.Text(c, msg(h.what)).FontSize(12).FontWeight(450).LetterSpacing(0.2).TextColor(crossInk.Alpha(0.84)).NoWrap()
					return
				}
				ui.Row(c).Padding(1, 5).Radius(rad(4)).Background(cl.Fill).Border(1, cl.Hairline).Children(func() {
					ui.Text(c, h.key).FontSize(10.5).FontWeight(600).TextColor(cl.Text2).NoWrap()
				})
				ui.Text(c, msg(h.what)).FontSize(11.5).TextColor(cl.Muted).NoWrap()
			})
		}
	})
}

// keyPromptH is the height of a key's prompt in the status bar: a point over and under its line (Margin), so that
// the bar is as high with prompts as without.
const keyPromptH = 20

// keyPrompt draws key as the PS3 drew a button in its prompts: a mark of glass, round for one sign and a pill for a
// word, lit from above with a line of light and edged with a fainter one, its sign white; the arrows are a pad of
// four, those that work lit.
func keyPrompt(c *ui.Context, key string) ui.Element {
	b := ui.Row(c).Height(keyPromptH).Margin(-1, 0).MinWidth(keyPromptH).Radius(keyPromptH/2).Justify(ui.Center).AlignItems(ui.Center).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.26), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.07), At: 1}}}).
		Border(1, ui.RGBA(255, 255, 255, 0.34)).Shadow(0, 0, 8, 0, ui.RGBA(255, 255, 255, 0.1)).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(ui.Rect{X: r.X + r.H/2, Y: r.Y + 0.5, W: r.W - r.H, H: 1}, lightLine(0.7), 0)
		})
	if arms, ok := padArms(key); ok {
		return b.Width(keyPromptH).Draw(func(p *ui.Painter, r ui.Rect) { paintPad(p, r, arms) })
	}
	if key == "⇞⇟" { // too fine a sign to read so small: drawn
		return b.Width(keyPromptH * 1.6).Draw(paintPageKeys)
	}
	if utf8.RuneCountInString(key) > 1 {
		b.Padding(0, 7)
	}
	return b.Children(func() {
		ui.Text(c, key).FontSize(11).FontWeight(650).TextColor(crossInk).NoWrap()
	})
}

// padArms reads key as arrows: which of up, right, down and left it names, and whether it is arrows alone.
func padArms(key string) (arms [4]bool, ok bool) {
	for _, r := range key {
		i := strings.IndexRune("↑→↓←", r)
		if i < 0 {
			return arms, false
		}
		arms[utf8.RuneCountInString("↑→↓←"[:i])] = true
	}
	return arms, key != ""
}

// paintPad paints a pad of four arrows in r, a small triangle for each pointing out from the middle: those of arms
// (up, right, down, left) white, the others faint.
func paintPad(p *ui.Painter, r ui.Rect, arms [4]bool) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	const near, far, half = 1.9, 6.3, 3 // from the middle to a triangle's base and its point, half its base
	for i, lit := range arms {
		col := crossInk.Alpha(0.28)
		if lit {
			col = crossInk.Alpha(0.95)
		}
		dx, dy := [4]float32{0, 1, 0, -1}[i], [4]float32{-1, 0, 1, 0}[i] // the way it points
		px, py := -dy, dx                                                // across it
		path := (&ui.Path{}).
			MoveTo(cx+dx*far, cy+dy*far).
			LineTo(cx+dx*near+px*half, cy+dy*near+py*half).
			LineTo(cx+dx*near-px*half, cy+dy*near-py*half).Close()
		p.FillPath(path, col)
	}
}

// paintPageKeys paints PageUp and PageDown in r: a triangle up under a bar, and beside it one down over a bar.
func paintPageKeys(p *ui.Painter, r ui.Rect) {
	cx, cy, col := r.X+r.W/2, r.Y+r.H/2, crossInk.Alpha(0.95)
	const gap, half, tall = 4.5, 3.2, 4  // from the middle to a mark's, half a triangle's base, its height
	for _, s := range []float32{-1, 1} { // up at the left, down at the right
		x := cx + s*gap
		tip, base := cy+s*tall/2, cy-s*tall/2 // the triangle points up (s -1) or down
		p.FillPath((&ui.Path{}).MoveTo(x, tip).LineTo(x+half, base).LineTo(x-half, base).Close(), col)
		p.Fill(ui.Rect{X: x - half, Y: tip + s*1.6 - 0.6, W: 2 * half, H: 1.2}, col, 0.6)
	}
}
