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

// The app's own fields where Ryugo's hold a text input the app cannot reach (TagInput, NumberInput):
// built of a Ryugo Input, they have the app's menu on a right click, as every text does.

// tagsField is a field of tags: each a chip with its cross (and Sil on a right click), and a field
// that adds the words typed, at ↵ or a comma; ⌫ in it, empty, takes the last away. The keys alone go through it:
// ← from the empty field to the chips, ← and → along them, ⌫ or Delete to take one away, → past the last back to
// the field (#698).
func (a *app) tagsField(c *ui.Context, key string, tags *[]string, placeholder, label string) {
	if a.tagDrafts == nil {
		a.tagDrafts = map[string]*string{}
	}
	draft := a.tagDrafts[key]
	if draft == nil {
		draft = new(string)
		a.tagDrafts[key] = draft
	}
	if a.tagPop == nil {
		a.tagPop = map[string]bool{}
	}
	if a.tagPop[key] && len(*tags) > 0 {
		*tags = (*tags)[:len(*tags)-1]
	}
	delete(a.tagPop, key)
	if a.tagWant == nil {
		a.tagWant = map[string]int{}
	}
	want, wants := a.tagWant[key]
	delete(a.tagWant, key)
	th := ryugo.From(c)
	cl := th.Colors
	add := func(s string) {
		for _, w := range strings.Split(s, ",") {
			if w = strings.TrimSpace(w); w != "" && !slices.Contains(*tags, w) {
				*tags = append(*tags, w)
			}
		}
	}
	row := ui.Row(c.Key(key)).FillWidth().Wrap().Gap(6).AlignItems(ui.Center)
	stop := ui.Local(row, "stop", func() int { return -1 }) // the field's place among the arrows' stops (xmbNav)
	row.Children(func() {
		n := len(*tags)
		for i, tag := range slices.Clone(*tags) {
			i := i
			// a chip comes in growing out of nothing, and goes the same way; the keys reach it from the field with ←,
			// go along the chips with ← and →, and ⌫ or Delete takes the one they are on away
			chip := ui.Row(c.Key("chip:"+tag)).Height(26).Gap(2).Padding(0, 3, 0, 10).Radius(13).AlignItems(ui.Center).
				Label(tag).Focusable().FocusRing(false).Transition(chipIn)
			remove := func() {
				*tags = slices.Delete(slices.Clone(*tags), i, i+1)
				if chip.Focused() { // the focus stays near: on the chip before, else the one after, else the field
					a.tagWant[key] = max(0, i-1)
				}
			}
			if wants && want == i {
				chip.Focus()
				a.xmb.keyed = true
			}
			if chip.Focused() {
				switch {
				case chip.Shortcut(0, ui.KeyLeft):
					a.tagWant[key] = max(0, i-1)
					c.Invalidate()
				case chip.Shortcut(0, ui.KeyRight):
					a.tagWant[key] = i + 1 // the next, or the field after the last
					c.Invalidate()
				case chip.Shortcut(0, ui.KeyBackspace), chip.Shortcut(0, ui.KeyDelete):
					remove()
					c.Invalidate()
				case chip.Shortcut(0, ui.KeyUp):
					if xmbNavMove(c, *stop, -1) {
						c.Invalidate()
					}
				case chip.Shortcut(0, ui.KeyDown):
					xmbNavMove(c, *stop, 1)
					c.Invalidate()
				}
			}
			on := chip.Focused() || chip.Hovered()
			k := chip.AnimateTo("lit", map[bool]float32{true: 1, false: 0}[on], btnLit)
			ink, sub := cl.Text, cl.Muted
			if th.Dark { // glass, as the PS3's buttons, white with dark words where the keys are
				chip.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 255, 255, 0.14).Mix(ui.RGB(255, 255, 255), k), At: 0},
					{Color: ui.RGBA(255, 255, 255, 0.05).Mix(ui.RGB(214, 220, 232), k), At: 1}}}).
					Border(1, ui.RGBA(255, 255, 255, 0.22).Mix(ui.RGB(255, 255, 255), k))
				if k > 0.01 {
					chip.Shadow(0, 0, 12, 0, ui.RGBA(255, 255, 255, 0.45*k))
				}
				ink = crossInk.Mix(ui.RGB(10, 14, 28), k)
				sub = crossInk.Alpha(0.55).Mix(ui.RGB(10, 14, 28), k)
			} else {
				chip.Background(cl.Fill.Mix(cl.Hairline, k))
			}
			chip.Children(func() {
				ui.Text(c, tag).FontSize(13).FontWeight(500).TextColor(ink).NoWrap()
				x := ui.Box(c.Key("x")).Size(18, 18).Center().Radius(9).Role(ui.RoleButton).Label(locales.TagsRemoveLabel(tag)).Cursor(ui.CursorPointer)
				if x.Hovered() {
					x.Background(sub.Alpha(0.18))
				}
				x.Children(func() { ui.Icon(c, iconClose).Size(11, 11).TextColor(sub) })
				if x.Clicked() {
					remove()
				}
			})
			a.contextOn(chip, func() []menuItem {
				return []menuItem{
					{title: "common_copy", glyph: iconCopy, run: func() { a.copyText(tag) }},
					{title: "common_delete", group: "~", glyph: iconTrash, danger: true, run: remove},
				}
			})
		}
		in := a.fieldMenu(xmbInput(c.Key(key+":in"), draft, ryugo.InputOptions{Label: label, Placeholder: placeholder, Size: ryugo.Sm}),
			draft, fieldOpts{oneLine: true}).MinWidth(140)
		cellFocus(c, in, key)
		if wants && want >= n {
			in.Focus()
		}
		*stop = xmbInputStop(in)
		at, st := *stop, a.xmb.current()
		in.OnTextKey(func(k ui.TextKey) bool { // ↑ and ↓ to the controls around it; ← or ⌫ in the empty field: the last tag
			if xmbNavKeyIn(st, at, k) {
				return true
			}
			if k.Mods != 0 || k.Text() != "" || *draft != "" || len(*tags) == 0 {
				return false
			}
			switch k.Key {
			case ui.KeyLeft: // to the chips, the last first
				a.tagWant[key] = len(*tags) - 1
			case ui.KeyBackspace:
				a.tagPop[key] = true // taken as the field is built next: the tags may be made anew each frame
			default:
				return false
			}
			c.Invalidate()
			return true
		})
		switch {
		case in.Submitted():
			add(*draft)
			*draft = ""
		case strings.Contains(*draft, ","):
			add(*draft)
			*draft = ""
		}
	})
}

// chipIn is how a tag's chip comes and goes: growing out of nothing and clearing in, shrinking away.
var chipIn = ui.ElementTransition{Duration: 220 * time.Millisecond, ExitDuration: 150 * time.Millisecond,
	Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1), Enter: &ui.Motion{Scale: 0.6, Opacity: 0}, Exit: &ui.Motion{Scale: 0.6, Opacity: 0}}

// countField is a field of a whole number, at least 0: what is typed is taken at ↵ or when it is left;
// what is not a number goes back to the number.
func (a *app) countField(c *ui.Context, key string, n *int, label string) ui.Element {
	if a.tagDrafts == nil {
		a.tagDrafts = map[string]*string{}
	}
	text := a.tagDrafts[key]
	if text == nil {
		text = new(string)
		a.tagDrafts[key] = text
	}
	take := func() {
		if v, err := strconv.Atoi(strings.TrimSpace(*text)); err == nil {
			*n = max(v, 0)
		}
		*text = strconv.Itoa(*n)
	}
	in := a.fieldMenu(xmbInput(c.Key(key), text, ryugo.InputOptions{Label: label, Size: ryugo.Sm}), text, fieldOpts{oneLine: true, changed: take})
	switch {
	case in.Submitted():
		take()
	case in.Focused():
		a.countEditing = key
	case a.countEditing == key: // left
		a.countEditing = ""
		take()
	default:
		*text = strconv.Itoa(*n)
	}
	return in
}
