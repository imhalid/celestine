package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// More of the settings screen, on the list of settings (cmdreg.go): a search over all of them, the list of
// those that are not as they came, a way back to the default for each and for all, profiles (a look and a
// way of writing that are saved under a name and put on with one command), and the settings as a file.

// defaultsApp is an app with nothing set: what a setting is by default is what it reads there.
func defaultsApp() *app { return &app{caretKind: caretLine()} } // the caret not chosen is the line (#282)

// state is the setting as a word: on/off, a number with its unit, the choice's name.
func (d settingDef) state(a *app) string {
	switch d.kind {
	case setToggle:
		return map[bool]string{true: locales.SettingsOn(), false: locales.SettingsOff()}[d.on(a)]
	case setNumber:
		return d.fmt(d.val(a))
	}
	for _, ch := range d.choices(a) {
		if ch.current {
			return ch.name
		}
	}
	return ""
}

// changed reports whether the setting is not as it is by default.
func (d settingDef) changed(a *app) bool { return d.state(a) != d.state(defaultsApp()) }

// reset puts the setting back to its default.
func (d settingDef) reset(a *app) {
	z := defaultsApp()
	switch d.kind {
	case setToggle:
		d.flip(a, d.on(z))
	case setNumber:
		d.put(a, d.val(z))
	case setChoice:
		want := d.state(z)
		for _, ch := range d.choices(a) {
			if ch.name == want {
				ch.set(a)
				return
			}
		}
	}
	a.saveSettings()
}

// changedDefs are the settings that are not as they came.
func (a *app) changedDefs() []settingDef {
	var out []settingDef
	for _, d := range settingDefs() {
		if d.changed(a) {
			out = append(out, d)
		}
	}
	return out
}

// resetAll puts every changed setting back, and says how many.
// resetAllAsked asks, then puts every setting back to its default, with a way back: the language, the sync and
// the MCP server go back too.
func (a *app) resetAllAsked() {
	a.ask(locales.SettingsResetAllSettings(), locales.SettingsEverySettingGoesBack(), locales.SettingsResetAll(), func() {
		before := a.settings
		a.undoSettings(locales.SettingsResetDone(a.resetAll()), before)
	})
}

func (a *app) resetAll() int {
	n := 0
	for _, d := range a.changedDefs() {
		d.reset(a)
		n++
	}
	return n
}

// searchDefs are the settings that the words ask for, best first.
func searchDefs(q string) []settingDef {
	type scored struct {
		d settingDef
		s int
	}
	var all []scored
	for _, d := range settingDefs() {
		s := max(match(q, msg(d.name)), match(q, names(d.name)))
		if s2 := match(q, names(d.name)+" "+d.alias); s < 0 && s2 >= 0 {
			s = s2 / 2
		}
		if s >= 0 {
			all = append(all, scored{d, s})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].s > all[j].s })
	out := make([]settingDef, len(all))
	for i, e := range all {
		out[i] = e.d
	}
	return out
}

// tabOf is the tab of the settings a field is on.
func tabOfField(f string) int {
	switch {
	case strings.HasPrefix(f, "font") || f == "noLigatures" || f == "tabularNums":
		return tabFonts
	case strings.HasPrefix(f, "update"):
		return tabUpdate
	case strings.HasPrefix(f, "sync"):
		return tabSync
	case f == "mcp":
		return tabMCP
	case f == "notify":
		return tabSounds
	case f == "noBackup":
		return tabLibrary
	case f == "hideSaved" || f == "showChars" || f == "showPos" || f == "hideStatus":
		return tabStatus
	case f == "theme" || f == "appTheme" || f == "appIcon" || f == "pageWidth" || f == "corner" || f == "lang" ||
		f == "reduceMotion" || f == "noShaders" || f == "noWaves" || f == "zoom":
		return tabAppearance
	}
	return tabEditor
}

// ---- profiles ----

// profileKeys are the fields a profile holds: how it looks and how it is written in.
var profileKeys = []string{"theme", "appTheme", "caretName", "jelly", "fontSize", "lineHeight", "pageWidth", "paraGap", "indent",
	"fontApp", "fontEditor", "fontMono", "noLigatures", "tabularNums", "fontWeight", "corner", "showSpaces", "showTabs", "showBreaks", "markCode"}

// builtinProfiles are ways of writing that come with the app.
var builtinProfiles = map[string]map[string]any{
	"settings_profileWriter":  {"fontSize": 18.0, "lineHeight": 1.7, "pageWidth": 680.0, "paraGap": 0.75, "indent": 0.0, "fontWeight": 400},
	"code":                    {"fontSize": 14.5, "lineHeight": 1.45, "pageWidth": 900.0, "paraGap": 0.3, "showSpaces": true, "showTabs": true, "noLigatures": true},
	"settings_profileCompact": {"fontSize": 14.0, "lineHeight": 1.35, "pageWidth": 820.0, "paraGap": 0.3},
	"reading":                 {"fontSize": 19.0, "lineHeight": 1.8, "pageWidth": 640.0, "paraGap": 0.9, "indent": 1.0},
}

// profileNames are the saved profiles and the built-in ones.
func (a *app) profileNames() []string {
	seen := map[string]bool{}
	var out []string
	for n := range a.settings.Profiles {
		seen[n] = true
		out = append(out, n)
	}
	for n := range builtinProfiles {
		if !seen[n] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// saveProfile keeps the look and the way of writing as they are now, under a name.
func (a *app) saveProfile(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	data, _ := json.Marshal(a.settings)
	var all map[string]any
	json.Unmarshal(data, &all)
	prof := map[string]any{}
	for _, k := range profileKeys {
		if v, ok := all[k]; ok {
			prof[k] = v
		}
	}
	if a.settings.Profiles == nil {
		a.settings.Profiles = map[string]map[string]any{}
	}
	a.settings.Profiles[name] = prof
	a.saveSettings()
}

// profileLabel is how profile n is called: a built-in one's name is a message, said in the window's language; one
// of the user's own is called as it was named, even a name that happens to be a message's id (#545).
func (a *app) profileLabel(n string) string {
	if _, mine := a.settings.Profiles[n]; !mine {
		if _, built := builtinProfiles[n]; built {
			return msg(n)
		}
	}
	return n
}

// applyProfile puts a profile on: what it holds is set, the rest of the settings stay.
func (a *app) applyProfile(name string) (on bool) {
	prof, ok := a.settings.Profiles[name]
	if !ok {
		prof, ok = builtinProfiles[name]
	}
	if !ok {
		return false
	}
	before := a.settings
	defer func() {
		if on { // the profile was put on: it can be taken off, as one change
			a.undoSettings(locales.SettingsProfileOn(a.profileLabel(name)), before)
		}
	}()
	data, _ := json.Marshal(a.settings)
	var all map[string]any
	json.Unmarshal(data, &all)
	for _, k := range profileKeys { // a profile is what it says: the fields it does not hold are the defaults
		delete(all, k)
	}
	for k, v := range prof {
		all[k] = v
	}
	data, _ = json.Marshal(all)
	var next Settings // from nothing: what the profile does not say is the default, what is not a look is in all
	if err := json.Unmarshal(data, &next); err != nil {
		return false
	}
	next.normalize()
	a.settings = next
	a.caretKind = a.savedCaret()
	a.saveSettings()
	return true
}

func (a *app) deleteProfile(name string) {
	delete(a.settings.Profiles, name)
	a.saveSettings()
}

// ---- the settings as a file ----

// secretKeys are never exported nor imported: they belong to this computer.
var secretKeys = []string{"token", "port", "mcp", "mcpAccess", "updateUrl", "updateAuto", "syncToken", "syncKey", "accountUser", "accountAsked", "syncDir", "syncUrl", "syncMode", "writing", "recentCmds", "recent", "treeOpen", "treeSaved", "pendingRenames", "secretScope",
	"updateAt", "updateSnooze", "updateSkip", "updateNotes", "updateFor", "updateSeen", "welcomeDone", "quickKey", "sidebarClosed", "panelOpen"}

// exportSettingsTo writes the portable settings as JSON.
func (a *app) exportSettingsTo(path string) error {
	data, _ := json.Marshal(a.settings)
	var all map[string]any
	json.Unmarshal(data, &all)
	for _, k := range secretKeys {
		delete(all, k)
	}
	out, _ := json.MarshalIndent(all, "", "  ")
	os.MkdirAll(filepath.Dir(path), 0o755)
	return WriteFilePrivate(path, out) // no key in it, but the user's own settings
}

// importSettingsFrom reads settings from a file written by exportSettingsTo: what it holds is set, secrets are not touched.
func (a *app) importSettingsFrom(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var in map[string]any
	if err := json.Unmarshal(b, &in); err != nil {
		return 0, err
	}
	for _, k := range secretKeys {
		delete(in, k)
	}
	data, _ := json.Marshal(a.settings)
	var all map[string]any
	json.Unmarshal(data, &all)
	for k, v := range in {
		all[k] = v
	}
	data, _ = json.Marshal(all)
	next := a.settings
	if err := json.Unmarshal(data, &next); err != nil {
		return 0, err
	}
	next.normalize()
	a.settings = next
	a.caretKind = a.savedCaret()
	a.saveSettings()
	return len(in), nil
}

func (a *app) settingsFileOut() string {
	dir := filepath.Dir(a.settingsFile)
	if a.settingsFile == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "ayarlar-"+a.clock().Format("20060102-150405")+".json")
}

func (a *app) pickSettingsFile() {
	go func() {
		defer a.guard()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.SettingsTheSettingsFileImport()})
		if err != nil || len(paths) == 0 {
			return
		}
		a.do(func() error {
			n, err := a.importSettingsFrom(paths[0])
			if err != nil {
				a.say(toastErr, locales.CommonDidntWork(err.Error()))
			} else {
				a.say(toastOK, locales.SettingsImported(n))
			}
			return nil
		})
	}()
}

// ---- the screen's top: search, changed, profiles ----

// settingsModes are the settings' own pages, which stand in a section's place.
var settingsModes = []struct{ id, name string }{{"changed", "changed"}, {"profiles", "profiles"}, {"keys", "shortcuts"}, {"file", "common_file"}}

// settingsSearch is the search of the settings, at the top of their sidebar (#605): / gives it the keys, as the status
// bar says.
func (a *app) settingsSearch(c *ui.Context) {
	cl := ryugo.From(c).Colors
	q := a.setSearch
	wrap := ui.Row(c.Key("set-search-wrap")).FillWidth().AlignItems(ui.Center).Gap(7).Padding(0, 10).Radius(rad(10))
	var in ui.Element
	var focused bool
	wrap.Children(func() {
		ic := ui.Icon(c, iconSearch).Width(14).Height(14).TextColor(cl.Muted)
		in = ui.TextInputBase(c.Key("set-search"), &q).Label(locales.SettingsSearchSettings()).Placeholder(locales.SettingsSearchSettings2()).PlaceholderColor(cl.Muted).
			FontSize(13).Padding(7, 0).Grow(1).MinWidth(0).FocusRing(false)
		if phone {
			in.Padding(10, 0)
		}
		a.fieldMenu(in, &q, fieldOpts{oneLine: true, changed: func() { a.setSearch = q }})
		focused = in.Focused()
		if focused {
			ic.TextColor(cl.Accent)
		}
	})
	fieldLook(wrap, cl, focused)
	if in.Changed() {
		if a.setSlash { // the text of the / that focused it comes after the key: not a search
			q = strings.TrimSuffix(q, "/")
		}
		a.setSearch, a.setSlash = q, false
	}
	if a.setFocus || !c.FocusTakesText() && c.Shortcut(0, ui.KeySlash) { // / as the status bar says
		a.setFocus, a.setSlash = false, true
		in.Focus()
	}
}

// settingsModesRow is the buttons of the settings' own pages inside a segmented pill tray.
func (a *app) settingsModesRow(c *ui.Context) {
	t := ryugo.From(c)
	cl := t.Colors
	for _, m := range settingsModes {
		m := m
		on := a.setMode == m.id
		b := ui.Row(c.Key("set-mode:"+m.id)).Padding(5, 12).Radius(rad(7)).AlignItems(ui.Center).
			Label(msg(m.name)).Role(ui.RoleButton).Cursor(ui.CursorPointer).
			Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Colors: true})
		switch {
		case on:
			if t.Dark {
				b.Background(ryugo.Mix(cl.Card, cl.Accent, 0.24)).Border(1, cl.Accent.Alpha(0.45)).
					Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25))
			} else {
				b.Background(ui.RGB(255, 255, 255)).Border(1, cl.Accent.Alpha(0.28)).
					Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.06))
			}
		case b.Hovered():
			b.Background(cl.Fill).Border(1, cl.Text.Alpha(0.05))
		default:
			b.Background(cl.Text.Alpha(0)).Border(1, cl.Text.Alpha(0))
		}
		b.Children(func() {
			ui.Text(c, msg(m.name)).FontSize(12.5).FontWeight(map[bool]int{true: 620, false: 520}[on]).
				TextColor(map[bool]ui.Color{true: cl.Text, false: cl.Text2}[on])
		})
		if b.Clicked() {
			a.setMode = map[bool]string{true: "", false: m.id}[on]
			a.setSearch = ""
		}
	}
}

// settingsExtra draws the search results or the special pages in place of a section; it reports that it did.
func (a *app) settingsExtra(c *ui.Context) bool {
	cl := ryugo.From(c).Colors
	switch {
	case strings.TrimSpace(a.setSearch) != "":
		res := searchDefs(a.setSearch)
		if len(res) == 0 {
			ui.Text(c, locales.SettingsNoSettingMatches()).FontSize(13).TextColor(cl.Muted)
			return true
		}
		a.settingLines(c, "set-found", res, false)
		return true
	case a.setMode == "changed":
		ch := a.changedDefs()
		if len(ch) == 0 {
			ui.Text(c, locales.SettingsNothingHasChangedAll()).FontSize(13).TextColor(cl.Muted)
			return true
		}
		if ryugo.Button(c.Key("reset-all"), locales.SettingsResetAllCount(len(ch)), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
			a.resetAllAsked()
		}
		a.settingLines(c, "set-changed", ch, true)
		return true
	case a.setMode == "profiles":
		a.settingsProfiles(c)
		return true
	case a.setMode == "keys":
		a.settingsKeys(c)
		return true
	case a.setMode == "file":
		settingGroup(c, "set-file",
			func() {
				settingRow(c, locales.CommonWriteSettingsFile(), locales.SettingsTheLookWritingSettings(), func() {
					if ryugo.Button(c.Key("set-export"), locales.CommonExport(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
						p := a.settingsFileOut()
						if err := a.exportSettingsTo(p); err != nil {
							a.say(toastErr, locales.CommonDidntWork(err.Error()))
						} else {
							a.say(toastOK, locales.CommonSavedTo(p))
						}
					}
				})
			},
			func() {
				settingRow(c, locales.SettingsReadSettingsFile(), locales.SettingsWhatFileSetWhat(), func() {
					if ryugo.Button(c.Key("set-import"), locales.SettingsImport(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
						a.pickSettingsFile()
					}
				})
			})
		return true
	}
	return false
}

// settingLines is a list of settings grouped by their section (#403): each section's name over a card of its own, the
// sections in the order of their first setting in defs, so the best match stays at the top. key names the cards.
func (a *app) settingLines(c *ui.Context, key string, defs []settingDef, withReset bool) {
	cl := ryugo.From(c).Colors
	var tabs []int
	by := map[int][]settingDef{}
	for _, d := range defs {
		tab := tabOfField(d.fields[0])
		if _, ok := by[tab]; !ok {
			tabs = append(tabs, tab)
		}
		by[tab] = append(by[tab], d)
	}
	ui.Column(c).FillWidth().Gap(18).Children(func() {
		for _, tab := range tabs {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, msg(settingsSections[tab].name)).FontSize(ryugo.FsSm).FontWeight(650).TextColor(cl.Muted).Margin(0, 0, 0, 6)
				var rows []func()
				for _, d := range by[tab] {
					rows = append(rows, func() { a.settingLine(c, d, withReset) })
				}
				settingGroup(c, key+"-"+itoa(tab), rows...)
			})
		}
	})
}

// settingLine is a setting in a list, with a control that is enough, where it is, and its way back.
func (a *app) settingLine(c *ui.Context, d settingDef, withReset bool) {
	cl := ryugo.From(c).Colors
	tab := tabOfField(d.fields[0])
	where := "⌘P › " + msg(d.name) // its section is the heading over its card
	settingRow(c, d.name, where, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			switch d.kind {
			case setToggle:
				on := d.on(a)
				ryugo.Switch(c.Key("sl:"+d.name), &on, ryugo.SwitchOptions{}).Label(msg(d.name))
				if on != d.on(a) {
					d.flip(a, on)
				}
			case setNumber:
				ui.Text(c, d.fmt(d.val(a))).FontSize(13).FontWeight(620).TextColor(cl.Text2)
				for _, st := range []struct {
					l string
					d float64
				}{{"−", -d.step}, {"+", d.step}} {
					st := st
					b := ui.Row(c.Key("sln:"+d.name+st.l)).Padding(4, 10).Radius(rad(7)).Background(cl.Fill).Label(st.l + " " + msg(d.name)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					b.Children(func() { ui.Text(c, st.l).FontSize(13).TextColor(cl.Text) })
					if b.Clicked() {
						d.put(a, d.clamp(d.val(a)+st.d))
					}
				}
			default:
				ui.Text(c, msg(d.state(a))).FontSize(13).FontWeight(620).TextColor(cl.Text2)
			}
			if withReset || d.changed(a) {
				b := ui.Row(c.Key("slr:"+d.name)).Padding(4, 10).Radius(rad(7)).Background(cl.Fill).Label(locales.SettingsResetLabel(msg(d.name))).Role(ui.RoleButton).Cursor(ui.CursorPointer)
				b.Children(func() { ui.Text(c, locales.SettingsResetDefault()).FontSize(12).TextColor(cl.Text2) })
				if b.Clicked() {
					d.reset(a)
				}
			}
			g := ui.Row(c.Key("slg:"+d.name)).Padding(5, 9).Radius(rad(7)).Background(cl.Fill).Label(locales.SettingsGoLabel(msg(d.name))).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			g.Children(func() { ui.Icon(c, iconArrowRight).Width(14).Height(14).TextColor(cl.Text2) })
			if g.Clicked() {
				a.settingsGoIn(a.settingsPane(), tab)
			}
		})
	})
}

func (a *app) settingsProfiles(c *ui.Context) {
	cl := ryugo.From(c).Colors
	// a card for each, told apart by its color and letter, saying what it changes and whether it is on now (#497)
	settingGroup(c, "set-profiles", func() {
		ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Start).Children(func() {
			for _, n := range a.profileNames() {
				a.profileCard(c, cl, n)
			}
		})
	})
	settingGroup(c, "set-profile-new", func() {
		settingRow(c, locales.SettingsSaveCurrentLookAs(), locales.SettingsThemeColorTypefacesSizes(), func() {
			ui.Row(c).Gap(6).Children(func() {
				a.fieldMenu(ryugo.Input(c.Key("prof-name"), &a.profName, ryugo.InputOptions{Label: locales.SettingsProfileName(), Size: ryugo.Sm, Placeholder: locales.SettingsProfileName()}), &a.profName, fieldOpts{oneLine: true})
				if ryugo.Button(c.Key("prof-save"), locales.CommonSave(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
					a.saveProfile(a.profName)
					a.profName = ""
				}
			})
		})
	})
}

// profileOf is the values profile name sets: the user's of that name, else the built-in one.
func (a *app) profileOf(name string) map[string]any {
	if p, ok := a.settings.Profiles[name]; ok {
		return p
	}
	return builtinProfiles[name]
}

// profileChanges is what a profile sets, in words, a few: each value by its setting's name.
func profileChanges(prof map[string]any) []string {
	byField := map[string]settingDef{}
	for _, d := range settingDefs() {
		for _, f := range d.fields {
			byField[f] = d
		}
	}
	keys := make([]string, 0, len(prof))
	for k := range prof {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		d, ok := byField[k]
		if !ok {
			continue
		}
		switch v := prof[k].(type) {
		case bool:
			if v != (d.kind == setToggle && strings.HasPrefix(k, "no")) { // a "no…" field set false is the thing on
				out = append(out, msg(d.name))
			}
		case float64:
			out = append(out, msg(d.name)+" "+d.fmt(v))
		case int:
			out = append(out, msg(d.name)+" "+d.fmt(float64(v)))
		}
	}
	return out
}

// profileOn reports whether every value profile prof sets is the setting's now.
func (a *app) profileOn(prof map[string]any) bool {
	data, _ := json.Marshal(a.settings)
	var now map[string]any
	json.Unmarshal(data, &now)
	for k, v := range prof {
		got, ok := now[k]
		if !ok { // left out of the file: its zero
			switch v.(type) {
			case bool:
				got = false
			default:
				got = 0.0
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(v) {
			return false
		}
	}
	return len(prof) > 0
}

// profileCard is profile n: its letter in its color, its name, whether it is on, what it changes, and its buttons.
func (a *app) profileCard(c *ui.Context, cl ryugo.Colors, n string) {
	prof := a.profileOf(n)
	_, mine := a.settings.Profiles[n]
	name := a.profileLabel(n)
	tone := columnTone(c, name)
	on := a.profileOn(prof)
	card := ui.Column(c.Key("prof:"+n)).Width(236).Gap(10).Padding(14).Radius(rad(14)).Background(cl.Card).Border(1, cl.Hairline)
	if on {
		card.Border(1.5, tone)
	}
	card.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			letter := "·"
			if r := []rune(strings.TrimSpace(name)); len(r) > 0 {
				letter = strings.ToUpper(string(r[0]))
			}
			ui.Box(c).Size(30, 30).Radius(rad(9)).Center().Background(tone.Alpha(0.16)).Children(func() {
				ui.Text(c, letter).FontSize(15).FontWeight(700).TextColor(tone)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, name).FontSize(14.5).FontWeight(640).TextColor(cl.Text).MaxLines(1)
				kind := locales.SettingsBuiltProfile()
				if mine {
					kind = locales.SettingsSavedProfile()
				}
				ui.Text(c, kind).FontSize(ryugo.FsXs).TextColor(cl.Muted).MaxLines(1)
			})
			if on {
				ryugo.Badge(c.Key("on"), locales.SettingsProfileInUse(), ryugo.ToneDown)
			}
		})
		ui.Row(c).Wrap().Gap(5).Children(func() {
			changes := profileChanges(prof)
			for i, ch := range changes {
				if i == 6 {
					ryugo.Badge(c.Key("more"), "+"+strconv.Itoa(len(changes)-6), ryugo.ToneNeutral)
					break
				}
				ryugo.Badge(c.Key(i), ch, ryugo.ToneNeutral)
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			if ryugo.Button(c.Key("prof-use:"+n), locales.CommonApply(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Soft}).
				Label(locales.SettingsApplyProfile(name)).Clicked() {
				a.applyProfile(n) // its notice, with Undo, is its own
			}
			if mine && ryugo.Button(c.Key("prof-del:"+n), locales.CommonDelete(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				a.deleteProfile(n)
			}
		})
	})
}

// choiceBar is Ryugo's segmented control for a choice among a few: the id chosen is put in *cur.
func choiceBar(c *ui.Context, key, label string, ids, names []string, cur *string) {
	sel := 0
	for i, id := range ids {
		if id == *cur {
			sel = i
		}
	}
	was := sel
	ryugo.Segmented(c.Key(key), &sel, names, ryugo.SegmentedOptions{Label: label})
	if sel != was {
		*cur = ids[sel]
	}
}
