package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The settings on the cross, as the PS3's were: each section of the settings a folder of the cross, each setting a
// row of it with its value under it, and a setting opened a list of its values on a panel at the window's right, the
// one it has chosen, which ↑ ↓ go along, Return keeps and Escape or ← leaves as it was (#698). What a row cannot say,
// as the account or a typeface searched for, is on a band over the cross (crossbands.go).

// settingRows are the settings of each section of the settings, by their names (settingDef.name), in the order of
// the section's folder on the cross. A setting in none is only in the palette; TestCrossSettingsPlaced holds the list
// whole.
var settingRows = [...][]string{
	tabGeneral: {"common_language", "cross_sounds", "notify_name", "common_autosave", "common_saveDelay", "shortcutHints",
		"common_sidePanel", "hideTheStatusBar", "saveStatusInTheStatusBar", "letterCountInTheStatusBar",
		"lineAndColumnInTheStatus"},
	tabAppearance: {"cross_background", "settings_wallpaperFrame", "view_zoom",
		"common_pageWidth", "appTypeface", "editorTypeface", "codeTypeface", "common_fontWeight", "letterSpacing",
		"common_ligatures", "common_tabularNumbers", "common_corners", "common_cornerRoundness",
		"settings_reduceMotion", "settings_shaderEffects"},
	tabEditor: {"common_fontSize", "common_lineSpacing", "common_paragraphSpacing", "common_tabWidth", "caret",
		"caretBlink", "common_jellyEffect", "common_lightMode", "spell_title", "settings_linkPreviews",
		"settings_linkIcons", "journal_dayExtras", "tasks_counts",
		"tasks_burst"},
	tabLibrary:  {"common_dailyBackup", "backup_every"},
	tabSync:     {"sync4", "syncInterval"},
	tabAdvanced: {"common_mcpServer", "checkForUpdates", "updateAutomatically", "quietUpdateMode", "updateCheckInterval"},
}

// crossPicker is a list open on the panel at the right: a setting's values, or a row's options as the PS3's △ opened
// them (menu). It knows where it is in the list, what was chosen when it opened (put back if it is left; -1 for
// options), the column it was opened from (closed when another is shown), and the lists it went into from options
// that open more, outermost first, which Escape goes back out of.
type crossPicker struct {
	key   string // the panel's: "setting:" and a setting's name, "menu:" and a row's key
	title string
	def   settingDef // a setting's; none for options
	menu  bool
	col   string
	at    int
	was   int
	litAt time.Time // when the chosen option last changed: drives the sheen over the band
	litOn int
	opts  []crossOption
	outer []crossLevel
}

// crossLevel is a list of options the panel went into another from, and where it was in it.
type crossLevel struct {
	opts []crossOption
	at   int
}

// crossOption is a value of a setting on the panel: its words, whether it is the one chosen, and what keeping it
// does; show shows it without keeping it, while it is passed over (a coloring of the wave, a theme).
type crossOption struct {
	label   string
	current bool
	keep    func()
	show    func()
	danger  bool                 // an option that deletes: its words reddish
	into    func() []crossOption // an option that opens more options in its place
}

// settingOptions are def's values, in their order: on and off, a number's steps from its least to its most, a
// choice's choices.
func (a *app) settingOptions(def settingDef) []crossOption {
	var out []crossOption
	switch def.kind {
	case setToggle:
		on := def.on(a)
		for _, v := range []bool{true, false} {
			out = append(out, crossOption{label: map[bool]string{true: locales.SettingsOn(), false: locales.SettingsOff()}[v],
				current: on == v, keep: func() { def.flip(a, v) }})
		}
	case setNumber:
		cur, step := def.val(a), def.step
		if step <= 0 {
			step = 1
		}
		for v := def.min; v <= def.max+1e-9 && len(out) < 400; v += step {
			out = append(out, crossOption{label: def.fmt(v), current: v-step/2 < cur && cur <= v+step/2, keep: func() { def.put(a, v) }})
		}
	case setChoice:
		for _, ch := range def.choices(a) {
			o := crossOption{label: msg(ch.name), current: ch.current, keep: func() { ch.set(a) }}
			if ch.preview != nil {
				o.show = func() { ch.preview(a) }
			}
			out = append(out, o)
		}
	}
	return out
}

// settingValue is what def is set to, in words: a row's line under its name.
func (a *app) settingValue(def settingDef) string {
	switch def.kind {
	case setToggle:
		if def.on(a) {
			return locales.SettingsOn()
		}
		return locales.SettingsOff()
	case setNumber:
		return def.fmt(def.val(a))
	}
	for _, o := range a.settingOptions(def) {
		if o.current {
			return o.label
		}
	}
	return ""
}

// crossSettingRows are the rows of section tab's folder: its settings, then what a setting's row cannot hold
// (crossSettingMore).
func (a *app) crossSettingRows(tab int) []crossItem {
	s := settingsSections[tab]
	defs := map[string]settingDef{}
	for _, d := range settingDefs() {
		defs[d.name] = d
	}
	var out []crossItem
	for _, name := range settingRows[tab] {
		d, ok := defs[name]
		if !ok { // another system's: the glass is macOS's
			continue
		}
		it := crossItem{key: "setting:" + d.name, label: msg(d.name), sub: a.settingValue(d), glyph: settingGlyph(d.name, s.glyph),
			setting: true, open: func() { a.openPicker(d) }}
		if d.kind == setToggle { // a switch: On | Off under it, and Return turns it, the PS3's way, no panel
			it.sub, it.setting, it.open, it.toggle = "", false, nil, 2
			if d.on(a) {
				it.toggle = 1
			}
			it.act = func() { a.flipSetting(d, it.key) }
		}
		out = append(out, it)
	}
	return append(out, a.crossSettingMore(tab)...)
}

// openPicker opens def's values on the panel, at the one it has.
func (a *app) openPicker(def settingDef) {
	opts := a.settingOptions(def)
	if len(opts) == 0 {
		return
	}
	at := 0
	for i, o := range opts {
		if o.current {
			at = i
		}
	}
	a.pane().crossPick = &crossPicker{key: "setting:" + def.name, title: msg(def.name), def: def, at: at, was: at, opts: opts}
}

// menuOptions are a menu's lines as the panel's options: those that do something or open more, in their order.
func menuOptions(items []menuItem) []crossOption {
	var out []crossOption
	for _, it := range items {
		if it.back || it.run == nil && it.items == nil {
			continue
		}
		o := crossOption{label: msg(it.title), keep: it.run, danger: it.danger}
		if sub := it.items; sub != nil {
			o.into = func() []crossOption { return menuOptions(sub()) }
		}
		out = append(out, o)
	}
	return out
}

// openMenu opens the options of the row key on the panel, items its menu's lines, title its words.
func (a *app) openMenu(key, title string, items []menuItem) {
	opts := menuOptions(items)
	if len(opts) == 0 {
		a.sound(cross.CueLimit)
		return
	}
	a.sound(cross.CueMenu)
	a.pane().crossPick = &crossPicker{key: "menu:" + key, title: title, menu: true, was: -1, opts: opts}
}

// pickerMove goes to the value at i on the panel, showing it when it shows without being kept.
func (a *app) pickerMove(pk *crossPicker, i int) {
	i = max(0, min(len(pk.opts)-1, i))
	if i == pk.at {
		a.sound(cross.CueLimit)
		return
	}
	a.sound(cross.CueMove)
	pk.at = i
	if show := pk.opts[i].show; show != nil {
		show()
	}
}

// pickerClose closes the panel: keeping the value it is at, or putting back the one it opened at.
func (a *app) pickerClose(keep bool) {
	pn := a.pane()
	pk := pn.crossPick
	if pk == nil {
		return
	}
	if pk.menu {
		switch {
		case keep && pk.opts[pk.at].into != nil: // into the options it opens
			a.sound(cross.CueOpen)
			pk.outer = append(pk.outer, crossLevel{pk.opts, pk.at})
			pk.opts, pk.at = pk.opts[pk.at].into(), 0
			if len(pk.opts) == 0 {
				pk.opts, pk.at, pk.outer = pk.outer[len(pk.outer)-1].opts, pk.outer[len(pk.outer)-1].at, pk.outer[:len(pk.outer)-1]
			}
		case keep:
			pn.crossPick = nil
			a.sound(cross.CueConfirm)
			if run := pk.opts[pk.at].keep; run != nil {
				run()
			}
		case len(pk.outer) > 0: // back out to the options it came from
			a.sound(cross.CueBack)
			l := pk.outer[len(pk.outer)-1]
			pk.opts, pk.at, pk.outer = l.opts, l.at, pk.outer[:len(pk.outer)-1]
		default:
			pn.crossPick = nil
			a.sound(cross.CueClose)
		}
		return
	}
	pn.crossPick = nil
	if keep {
		switch {
		case pk.def.kind != setToggle:
			a.sound(cross.CueConfirm)
		case pk.at == 0: // on
			a.sound(cross.CueOn)
		default:
			a.sound(cross.CueOff)
		}
		pk.opts[pk.at].keep()
		a.settingChanged("setting:" + pk.def.name)
		return
	}
	a.sound(cross.CueClose)
	if show := pk.opts[pk.was].show; show != nil && pk.at != pk.was {
		show()
	}
}

// crossPanel is the panel at the window's right, a setting's values or a row's options, w by h, its sizes times z: a darker glass over the
// wave from the top to the bottom, its values in a column whose chosen one stands level with the cross's chosen row,
// as the PS3's did.
func (a *app) crossPanel(c *ui.Context, pk *crossPicker, w, h, oy, z float32) {
	if !a.modal() && !a.ctx.open {
		switch {
		case c.Shortcut(0, ui.KeyUp):
			a.pickerMove(pk, pk.at-1)
		case c.Shortcut(0, ui.KeyDown):
			a.pickerMove(pk, pk.at+1)
		case c.Shortcut(0, ui.KeyPageUp):
			a.pickerMove(pk, pk.at-8)
		case c.Shortcut(0, ui.KeyPageDown):
			a.pickerMove(pk, pk.at+8)
		case c.Shortcut(0, ui.KeyHome):
			a.pickerMove(pk, 0)
		case c.Shortcut(0, ui.KeyEnd):
			a.pickerMove(pk, len(pk.opts)-1)
		case c.Shortcut(0, ui.KeyEnter), c.Shortcut(0, ui.KeySpace):
			a.pickerClose(true)
			return
		case c.Shortcut(0, ui.KeyEscape), c.Shortcut(0, ui.KeyLeft), c.Shortcut(0, ui.KeyBackspace):
			a.pickerClose(false)
			return
		}
	}
	tz := cross.TextZoom(z)
	pw := min(max(0.34*w, 250), 460)
	rowH := 48 * z
	mid := oy + cross.ItemTop*z + cross.Row*z/2 // level with the chosen row's middle
	panel := ui.Box(c.Key("cross-panel:" + pk.key)).Absolute().Right(0).Top(0).Bottom(0).Width(pw).ZIndex(2).
		LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: ui.RGBA(0, 0, 0, 0.35), At: 0}, {Color: ui.RGBA(0, 0, 0, 0.62), At: 0.35}, {Color: ui.RGBA(0, 0, 0, 0.7), At: 1}}}).
		Transition(crossPanelIn).Clip().Label(pk.title).Role(ui.RoleRegion)
	// in the window's frame the cross is a card, and the panel at its right rounds its corners as the card does; its
	// left side, inside the card, has a soft corner of its own
	if r := a.cardRadius(c); r > 0 {
		panel.Radius(rad(10), r, r, rad(10))
	}
	panel.Children(func() {
		// its edge: a line of light down its left side, as the PS3's panel had
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(1).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.35), At: 0.5}, {Color: ui.RGBA(255, 255, 255, 0), At: 1}}})
		// the chosen value's band of light, still, the values gliding through it
		if pk.litAt.IsZero() || pk.litOn != pk.at {
			pk.litAt, pk.litOn = c.Now(), pk.at
		}
		litAt := pk.litAt
		ui.Box(c.Key("cross-panel-band")).Absolute().Left(0).Right(0).Top(mid-rowH/2).Height(rowH).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0.04), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.16), At: 0.5}, {Color: ui.RGBA(255, 255, 255, 0.04), At: 1}}}).
			Shadow(0, 0, 18, 0, ui.RGBA(255, 255, 255, 0.10)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if !rowLightMoves() {
					return
				}
				since := p.Now().Sub(litAt)
				if since < 0 || since >= rowSheen {
					return
				}
				p.AnimationFrameRate(60)
				u := float32(since) / float32(rowSheen)
				e := 1 - (1-u)*(1-u)*(1-u)
				bw := r.H * 1.15
				x := r.X - bw + (r.W+2*bw)*e
				fade := float32(1)
				if u < 0.25 {
					fade = u / 0.25
				} else if u > 0.75 {
					fade = (1 - u) / 0.25
				}
				paintSoftBand(p, x, r.Y+r.H/2, bw, r.H*0.72, 0.16*fade)
			})
		// Per-row edge fade (colFade) in place of MaskLinearGradient so the GPU renders smoothly without CPU mask passes.
		list := ui.Box(c.Key("cross-panel-list")).Absolute().Left(0).Right(0).Top(0).Bottom(0)
		list.Children(func() {
			from, to := max(0, pk.at-int(h/rowH)-2), min(len(pk.opts), pk.at+int(h/rowH)+3)
			for i := from; i < to; i++ {
				o := pk.opts[i]
				on := i == pk.at
				ink := crossInk
				if o.danger {
					ink = ui.RGB(255, 178, 168)
				}
				el := ui.Row(c.Key(fmt.Sprintf("cross-opt:%d:%d:%s", len(pk.outer), i, o.label))).Absolute().Left(0).Right(0).Top(mid-rowH/2).Height(rowH).
					Padding(0, 20*z, 0, 28*z).Gap(10).AlignItems(ui.Center).Role(ui.RoleButton).Label(o.label).Cursor(ui.CursorPointer)
				slot := el.AnimateTo("slot", float32(i-pk.at), crossRowGlide)
				el.Translate(0, slot*rowH)
				k := el.AnimateTo("on", map[bool]float32{true: 1}[on], crossRowGlide)
				el.Opacity((0.5 + 0.5*k) * colFade(mid+slot*rowH, h))
				grow := (17 + 3*k) / 20
				el.Children(func() {
					ui.Text(c, o.label).FontSize(20*tz).FontWeight(map[bool]int{true: 560, false: 400}[on]).TextColor(ink).MaxLines(1).Grow(1).MinWidth(0).
						Scale(grow, grow).TransformOrigin(0, 0.5).
						TextShadow(0, (1-k)/grow, stepped((6-1.5*k)/grow, 0.5), crossBloom(k, 0.65))
					if o.into != nil { // an option that opens more
						ui.Icon(c, iconChevron).Width(14).Height(14).TextColor(ink).Shrink(0)
					}
					if i == pk.was { // the value it had: the PS3 marked it with a dot
						ui.Box(c).Width(7).Height(7).Radius(4).Background(crossInk).Shrink(0).Shadow(0, 0, 8, 0, ui.RGBA(255, 255, 255, 0.6))
					}
				})
				if el.Clicked() { // a click keeps the one it is on, as Return would there
					pk.at = i
					a.pickerClose(true)
				}
			}
		})
	})
}

// crossPanelIn is the panel coming in from the right, and going back out.
var crossPanelIn = ui.ElementTransition{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(0.2, 0.8, 0.3, 1),
	Enter: &ui.Motion{X: 60, Opacity: 0}, Exit: &ui.Motion{X: 60, Opacity: 0}}

// flipSetting turns the switch def from the cross's row key, with the sound of on or off and the row's flash.
func (a *app) flipSetting(def settingDef, key string) {
	v := !def.on(a)
	if v {
		a.sound(cross.CueOn)
	} else {
		a.sound(cross.CueOff)
	}
	def.flip(a, v)
	a.settingChanged(key)
}

// settingChanged has the cross's row key flash as its setting takes its new value (crossfx.go).
func (a *app) settingChanged(key string) {
	cs := &a.pane().crossState
	cs.crossChanged, cs.crossChangedAt = key, a.frameNow
}
