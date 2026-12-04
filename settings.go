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

// settingGroup is a group of settings as the PS3 listed them (#698): no card, but rows of white words on the dark,
// parted by lines of light that fade out to their ends, and one under the group, which parts it from the next.
func settingGroup(c *ui.Context, key string, rows ...func()) {
	line := func(i int) {
		ui.Box(c.Key(key + "-d" + strconv.Itoa(i))).Height(1).AlignSelf(ui.Stretch).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) { p.FillGradient(r, lightLine(0.22), 0) })
	}
	ui.Column(c.Key(key)).FillWidth().Children(func() {
		for i, r := range rows {
			if i > 0 {
				line(i)
			}
			ui.Column(c.Key(key+"-r"+strconv.Itoa(i))).FillWidth().Padding(14, 6).Children(r)
		}
		line(len(rows))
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

// settingTitle is a setting's name, white on the dark as the cross's rows are, a shadow under it.
func settingTitle(c *ui.Context, cl ryugo.Colors, title string) {
	ui.Text(c, title).FontSize(15.5).FontWeight(500).TextColor(crossInk).TextShadow(0, 1, 4, crossBloom(0, 0.5))
}

// settingHelp is what a setting's name says more of, fainter under it.
func settingHelp(c *ui.Context, help string) {
	ui.Text(c, help).FontSize(ryugo.FsSm).TextColor(crossInk.Alpha(0.6))
}

func settingRowIn(c *ui.Context, cl ryugo.Colors, title, help string, narrow bool, control func()) {
	if narrow {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				settingTitle(c, cl, title)
				if help != "" {
					settingHelp(c, help)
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
				settingHelp(c, help)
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
