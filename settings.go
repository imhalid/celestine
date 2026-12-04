package main

import (
	"path/filepath"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The settings: their sections, each a folder of the cross (crosssettings.go), and the cards and rows that the
// bodies too wide for a row of the cross are made of, on a band of their own (crossbands.go, #698).

// settingsSection is a section of the settings: its name, what it holds and its glyph.
type settingsSection struct {
	name, blurb string
	glyph       *ui.SVG
}

var (
	iconTheme   = icon(`<circle cx="12" cy="12" r="7.5"/><path d="M12 4.5v15a7.5 7.5 0 0 0 0-15Z" fill="currentColor"/>`)
	iconEditing = icon(`<path d="M5 6.5h14M5 11h9M5 15.5h12M5 20h6"/>`)
	iconPlug    = icon(`<path d="M9 4v5M15 4v5M6.5 9h11v2.5a5.5 5.5 0 0 1-11 0zM12 17v3.5"/>`)
	iconSync    = icon(`<path d="M5 9a7 7 0 0 1 12-3l2 2M19 15a7 7 0 0 1-12 3l-2-2M19 4v4h-4M5 20v-4h4"/>`)
	iconUpdate  = icon(`<path d="M12 4v10m0 0-4-4m4 4 4-4M5 19h14"/>`)
	iconLibrary = icon(`<path d="M4.5 7.5a1.5 1.5 0 0 1 1.5-1.5h4l1.8 2H18a1.5 1.5 0 0 1 1.5 1.5v7.5a1.5 1.5 0 0 1-1.5 1.5H6a1.5 1.5 0 0 1-1.5-1.5z"/>`)
)

// the tabs of the settings, by their place in settingsSections
const (
	tabGeneral = iota
	tabAppearance
	tabEditor
	tabLibrary
	tabSync
	tabAdvanced
)

// settingsSections are the sections of the settings, a few with more than one part: General the language, the
// notifications and the status bar; Appearance the window's look and the typefaces; Advanced the MCP server and the
// updates (#692).
var settingsSections = []settingsSection{
	{"settings_general", "settings_generalBlurb", iconSettings},
	{"common_appearance", "settings_appearanceBlurb", iconTheme},
	{"editor", "textLineSpacingAndCaret", iconEditing},
	{"common_library", "theFilesAndWhereTheyAre", iconLibrary},
	{"sync4", "matchingOtherComputersEncryption", iconSync},
	{"settings_advanced", "settings_advancedBlurb", iconPlug},
}

// selSpring is a tile picked settling.
var selSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.1}}

// keepSettings writes what saveSettingsSoon left, once the settings have been
// still a moment or the dialog is shut.
func (a *app) keepSettings(c *ui.Context) {
	if !a.settingsDirty {
		return
	}
	// a moment after the last change, wherever it was made: a pane dragged or a title typed changed them at every
	// frame, and each was a marshal and a write of all the settings (#192)
	if wait := 300*time.Millisecond - a.clock().Sub(a.settingsAt); wait > 0 {
		c.After(wait)
		return
	}
	a.saveSettings()
}

// toggleSettings shows the settings on the cross (#698).
func (a *app) toggleSettings() {
	a.crossShow(a.pane(), "settings")
}

// elevatedCard gives a card on Settings, Statistics, or Profile a tactile top-lit OKLCH sheen, crisp hairline border,
// inner specular highlight, and gentle layered ambient shadow in both light and dark appearances.
func elevatedCard(c *ui.Context, el ui.Element, radius float32) {
	t := ryugo.From(c)
	cl := t.Colors
	base := groupBg(cl)
	el.Radius(radius)
	if t.Dark {
		top := ryugo.Mix(base, cl.Text, 0.032)
		el.Background(base).
			LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: top, To: base})).
			Border(1, ui.RGBA(255, 255, 255, 0.085)).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.06)).
			Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.22)).
			Shadow(0, 8, 22, -6, ui.RGBA(0, 0, 0, 0.18))
	} else {
		top := ryugo.Mix(ui.RGB(255, 255, 255), base, 0.35)
		el.Background(base).
			LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: top, To: base})).
			Border(1, cl.WellBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.85)).
			Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.03)).
			Shadow(0, 4, 14, -4, ui.RGBA(0, 0, 0, 0.04))
	}
}

// accentHeroCard gives a featured banner or summary card a soft wash of tint in OKLCH with a matching border and glow.
func accentHeroCard(c *ui.Context, el ui.Element, tint ui.Color, radius float32) {
	t := ryugo.From(c)
	cl := t.Colors
	base := groupBg(cl)
	el.Radius(radius)
	if t.Dark {
		top := ryugo.Mix(base, tint, 0.16)
		bot := ryugo.Mix(base, tint, 0.05)
		el.Background(bot).
			LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 155, From: top, To: bot})).
			Border(1, tint.Alpha(0.28)).
			InsetShadow(0, 1, 0, 0, ryugo.Mix(ui.RGB(255, 255, 255), tint, 0.4).Alpha(0.14)).
			Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.24)).
			Shadow(0, 10, 26, -8, tint.Alpha(0.18))
	} else {
		top := ryugo.Mix(ui.RGB(255, 255, 255), tint, 0.08)
		bot := ryugo.Mix(ui.RGB(255, 255, 255), tint, 0.025)
		el.Background(bot).
			LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 155, From: top, To: bot})).
			Border(1, tint.Alpha(0.22)).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.9)).
			Shadow(0, 1, 3, 0, tint.Alpha(0.08)).
			Shadow(0, 6, 18, -6, ui.RGBA(0, 0, 0, 0.05))
	}
}

// iconBadge draws a rounded square icon badge in col with top-lit OKLCH sheen and optional glow.
func iconBadge(c *ui.Context, key string, glyph *ui.SVG, col ui.Color, size, glow float32) {
	b := ui.Box(c.Key(key)).Size(size, size).Shrink(0).Radius(rad(size*0.28)).Justify(ui.Center).AlignItems(ui.Center).
		LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: ryugo.Mix(col, ui.Hex("#ffffff"), 0.24), To: col})).
		Border(0.5, col.Alpha(0.65)).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.35))
	if glow > 0.01 {
		b.Shadow(0, 2, 8*glow, -1, col.Alpha(0.45*glow))
	}
	b.Children(func() { ui.Icon(c, glyph).Width(size * 0.58).Height(size * 0.58).TextColor(ui.Hex("#ffffff")) })
}

// settingGroup is an elevated card of settings, a soft inset hairline between its rows.
func settingGroup(c *ui.Context, key string, rows ...func()) {
	cl := ryugo.From(c).Colors
	card := ui.Column(c.Key(key)).FillWidth()
	elevatedCard(c, card, rad(16))
	card.Children(func() {
		for i, r := range rows {
			if i > 0 {
				ui.Box(c.Key(key+"-d"+strconv.Itoa(i))).Height(1).Margin(0, 20).AlignSelf(ui.Stretch).Background(cl.Text.Alpha(0.08))
			}
			ui.Column(c.Key(key+"-r"+strconv.Itoa(i))).FillWidth().Padding(15, 20).Children(r)
		}
	})
}

// settingRow is a setting: what it is, and its control.
func settingRow(c *ui.Context, title, help string, control func()) {
	title, help = msg(title), msg(help)
	cl := ryugo.From(c).Colors
	// its control under its name on a phone, and where the row is narrow (a small window): beside it, the name
	// and its help would be squeezed into a column a word wide
	box := ui.Box(c).FillWidth()
	narrow := phone
	if b := box.LayoutBounds(); b.W > 0 && b.W < settingNarrow {
		narrow = true
	}
	box.Children(func() { settingRowIn(c, cl, title, help, narrow, control) })
}

// settingNarrow is the width under which a setting's control goes under its name.
const settingNarrow = 430

// settingTitle is a setting's name.
func settingTitle(c *ui.Context, cl ryugo.Colors, title string) {
	ui.Text(c, title).FontSize(15).FontWeight(620).TextColor(cl.Text)
}

func settingRowIn(c *ui.Context, cl ryugo.Colors, title, help string, narrow bool, control func()) {
	if narrow {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				settingTitle(c, cl, title)
				if help != "" {
					ui.Text(c, help).FontSize(ryugo.FsSm).TextColor(cl.Muted)
				}
			})
			ui.Row(c).Children(control) // as wide as it is, not stretched across the row
		})
		return
	}
	ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			settingTitle(c, cl, title)
			if help != "" {
				ui.Text(c, help).FontSize(ryugo.FsSm).TextColor(cl.Muted)
			}
		})
		control()
	})
}

// choiceTile is a choice that has a look: a picture over its name, raised as a
// button is; it lifts as the pointer comes, and the chosen one is ringed in
// the accent. It reports a click.
func choiceTile(c *ui.Context, key, label string, on bool, preview func()) bool {
	label = msg(label)
	t := ryugo.From(c)
	cl := t.Colors
	e := ui.Column(c.Key(key)).Width(128).Gap(8).Padding(7, 7, 10, 7).Radius(rad(16)).AlignItems(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	lift := e.AnimateTo("lift", b2f(e.Hovered()), fadeQuick)
	sel := e.AnimateTo("sel", b2f(on), selSpring)
	e.LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 180, From: cl.ControlTop, To: cl.ControlBottom})).
		Border(1.5, ryugo.Mix(cl.ControlBorder, cl.Accent, sel))
	if on {
		t.Shadows.Ring.Apply(e)
	} else {
		t.Shadows.ControlShadow.Apply(e)
	}
	e.Translate(0, -2*lift)
	e.Children(func() {
		ui.Box(c).Width(112).Height(66).Radius(rad(10)).Clip().Children(preview)
		ui.Text(c, label).FontSize(13.5).FontWeight(int(540 + 120*sel)).TextColor(ryugo.Mix(cl.Text2, cl.Text, sel))
	})
	return e.Clicked()
}

// exportLibrary writes the library as a folder of Markdown files next to its file (exportmd.go), and says where
// it went.
// exportLibrarySoon exports the library as Markdown beside its file, and says how it went through done, under the
// lock: what is typed is saved and the page tree taken at once, the pages read and written away from the window,
// which walked them all in the frame (#201).
func (a *app) exportLibrarySoon(store *Store, done func(note string, ok bool)) {
	dir := filepath.Join(filepath.Dir(store.File), "kitaplik-md-"+a.clock().Format("20060102-150405"))
	a.flush()
	plan := a.lib.PlanExport()
	go func() {
		defer a.guard()
		err := plan.Write(dir)
		a.do(func() error {
			if err != nil {
				done(locales.CommonDidntWork(err.Error()), false)
			} else {
				done(locales.CommonSavedTo(dir), true)
			}
			return nil
		})
	}()
}

func (a *app) settingsMCP(c *ui.Context) {
	t := ryugo.From(c)
	cl := t.Colors
	wasOn := a.settings.MCP || a.mcpServer != nil
	on := wasOn
	settingGroup(c, "set-mcp", func() {
		settingRow(c, locales.CommonMcpServer(), locales.SettingsWhenAgentsClaudeCode(), func() {
			ryugo.Switch(c.Key("mcp-switch"), &on, ryugo.SwitchOptions{}).Label(locales.SettingsTurnMcpServer())
		})
	})
	if on != wasOn {
		a.setMCP(on)
	}
	if a.mcpErr != "" {
		ui.Text(c, locales.SettingsCouldNotOpenErr(a.mcpErr)).FontSize(ryugo.FsSm).TextColor(cl.Up)
	}
	if !wasOn {
		return
	}
	copyRow := func(label, text, key string, concealed bool) func() {
		return func() {
			ryugo.Field(c, ryugo.FieldOptions{Label: msg(label)}, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Padding(8, 10).Radius(rad(ryugo.RadiusControl-2)).Background(cl.Well).Border(1, cl.WellBorder).Children(func() {
						tx := ui.Text(c, text).FontSize(12.5).Font(monoStack).TextColor(cl.Text2)
						if concealed {
							a.secretTextMenu(tx, func() string { return text }, nil)
						} else {
							a.textMenu(tx.Selectable(), func() string { return text }, nil)
						}
					})
					if concealed {
						a.secretCopyButton(c, key, text, locales.CommonCopyLabel(msg(label)))
					} else {
						ryugo.CopyButton(c.Key(key), text, ryugo.CopyOptions{Label: locales.CommonCopyLabel(msg(label))})
					}
				})
			})
		}
	}
	settingGroup(c, "set-mcp-how",
		copyRow("address", a.mcpURL(), "copy-url", false),
		copyRow("toAddItToClaudeCode", a.mcpCommand(), "copy-cmd", true),
		copyRow("forAnAgentThatConnectsOver", a.mcpStdioCommand(), "copy-stdio", false),
		a.mcpSetupRow(c),
		func() {
			settingRow(c, locales.SettingsKey(), locales.SettingsOnlyFromThisComputer(), func() {
				if ryugo.Button(c.Key("new-token"), locales.SettingsMakeNewKey(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
					a.settings.Token = newToken()
					a.saveSettings()
				}
			})
		})
	a.settingsMCPAccess(c)
}

// settingsMCPAccess is what agents may do with each collection: not see it, read it, or read and write it; and with
// the others, new ones among them.
func (a *app) settingsMCPAccess(c *ui.Context) {
	opts := []ryugo.Option[string]{{Value: mcpWrite, Label: locales.SettingsReadsWrites()}, {Value: mcpRead, Label: locales.SettingsReadsOnly()}, {Value: mcpOff, Label: locales.SettingsDoesntSee()}}
	row := func(key, name string) func() {
		return func() {
			v := mcpWrite
			if x, ok := a.settings.MCPAccess[key]; ok {
				v = x
			} else if key != "*" {
				v = a.mcpAccess(nil) // as the others
			}
			was := v
			settingRow(c, name, "", func() {
				ryugo.Select(c.Key("mcp-access:"+key), &v, opts, ryugo.SelectOptions{Label: name, Size: ryugo.Sm}).Width(170)
			})
			if v != was {
				if a.settings.MCPAccess == nil {
					a.settings.MCPAccess = map[string]string{}
				}
				a.settings.MCPAccess[key] = v
				a.saveSettings()
			}
		}
	}
	rows := []func(){func() {
		ui.Text(c, locales.SettingsWhatAgentsMayDo()).FontSize(ryugo.FsSm).TextColor(ryugo.From(c).Colors.Muted).Wrap()
	}}
	for _, coll := range a.lib.Collections {
		rows = append(rows, row(filepath.Base(coll.Dir), collDisplayName(coll)))
	}
	rows = append(rows, row("*", locales.SettingsTheOthersNewOnes()))
	settingGroup(c, "set-mcp-access", rows...)
}

// settingStack is a setting whose control is wide: the control under the words, not beside them.
func settingStack(c *ui.Context, title, help string, control func()) {
	cl := ryugo.From(c).Colors
	ui.Column(c).Gap(8).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, msg(title)).FontSize(15).FontWeight(620).TextColor(cl.Text)
			if help != "" {
				ui.Text(c, msg(help)).FontSize(ryugo.FsSm).TextColor(cl.Muted)
			}
		})
		control()
	})
}
