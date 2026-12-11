package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// A collection's settings, as Thymer has them: a dialog (not a sheet along
// the window's edge: the window's controls are there) with tabs - General, Properties, Views, Pages - working on a
// draft of the collection. Kaydet keeps it, Vazgeç (or closing) goes back to
// how it was.

type collSettings struct {
	open  bool
	coll  *Collection
	draft Collection
	orig  []byte // the collection as it was, to go back to
	saved bool
	tab   int
	err   string

	prop string // the property being changed

	newName string
	newTags []string // the options of the property being added
	adding  bool     // the form for a new property is open
	newType int

	closed  bool // what closing does is done: the panel only slides away
	discard bool // closing was asked about, and its changes are let go
}

// changed says whether the draft differs from the collection as it was.
func (cs *collSettings) changed() bool {
	return string(cs.draft.ConfigJSON()) != string(cs.orig)
}

func (a *app) openCollSettings(c *Collection, tab int) {
	cs := &a.cs
	*cs = collSettings{open: true, coll: c, tab: tab, orig: c.ConfigJSON()}
	cs.draft.SetConfig(cs.orig)
	cs.draft.Dir = c.Dir
	if c.Journal && isDefaultJournalName(c.Name) {
		cs.draft.Name = collDisplayName(c)
		cs.orig = cs.draft.ConfigJSON()
	}
}

// endCollSettings closes the panel: kept if saved, else as it was. The
// panel is still built as it slides away.
func (a *app) endCollSettings() {
	cs := &a.cs
	cs.closed = true
}

func (a *app) saveCollSettings() {
	cs := &a.cs
	oldFormat := cs.coll.JournalFormat
	cs.coll.SetConfig(cs.draft.ConfigJSON())
	if err := cs.coll.Save(); err != nil {
		cs.err = err.Error()
		return
	}
	if a.pane().coll == cs.coll {
		a.pane().collName = collDisplayName(cs.coll)
	}
	if cs.coll.Journal && formatOrDefault(cs.coll.JournalFormat) != formatOrDefault(oldFormat) {
		a.retitleJournal(cs.coll) // every day by the new format
	}
	cs.saved, cs.open = true, false
}

// collSettingsView is the panel, while open.
func (a *app) collSettingsView(c *ui.Context) {
	cs := &a.cs
	if cs.coll == nil {
		return
	}
	if !cs.open && !cs.closed { // closed by Vazgeç, Esc or the scrim: as it was, once asked when it changed (#217)
		if !cs.saved && !cs.discard && cs.changed() {
			cs.open = true
			a.ask(locales.CollectionDiscardChanges(), locales.CollectionDiscardChangesNote(collDisplayName(cs.coll)), locales.CollectionDiscard(), func() {
				a.cs.open, a.cs.discard = false, true
			})
		} else {
			a.endCollSettings()
		}
	}
	d := &cs.draft
	a.xmbDialog(c.Key("coll-settings"), &cs.open, ryugo.DialogOptions{Title: d.Name + " / " + locales.CommonSettings(), Width: 720, Fixed: true, Footer: func() {
		if !cs.coll.Journal { // beside the buttons that close it, on the other side
			// asked first: the button's words turn to the question, and a second press trashes it (#709)
			ask := "coll-settings:" + cs.coll.Dir
			label := locales.CollectionMoveCollectionTrash()
			if a.trashAsk == ask {
				label = locales.TrashAreYouSure()
			}
			if xmbButton(c.Key("cs-trash"), label, ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Up, Variant: ryugo.Soft, Size: ryugo.Sm, Icon: iconTrash}).Clicked() {
				coll := cs.coll
				a.askTrash(ask, func() {
					cs.open, cs.saved = false, true
					a.trashCollection(coll)
				})
			}
		}
		ui.Spacer(c)
		if xmbButton(c.Key("cs-cancel"), locales.CommonCancel(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
			cs.open = false
		}
		if xmbButton(c.Key("cs-save"), locales.CommonSave(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Solid}).Clicked() {
			a.saveCollSettings()
		}
	}}, func() {
		cl := ryugo.From(c).Colors
		xmbChoice(c, "cs-tabs", locales.CollectionSettings(), &cs.tab, []string{locales.CollectionGeneral(), locales.CollectionProperties(), locales.CollectionPagesTab()})
		ui.Column(c).Gap(16).Padding(16, 0, 8, 0).Children(func() {
			switch cs.tab {
			case 0:
				a.csGeneral(c)
			case 1:
				a.csProperties(c)
			case 2:
				a.csPages(c)
			}
			if cs.err != "" {
				ui.Text(c, cs.err).FontSize(ryugo.FsSm).TextColor(cl.Up)
			}
		})
	})
}

// ---- General ----

func (a *app) csGeneral(c *ui.Context) {
	cs := &a.cs
	d := &cs.draft
	t := ryugo.From(c)
	cl := t.Colors
	xmbField(c, ryugo.FieldOptions{Label: locales.CommonName()}, func() {
		a.fieldMenu(xmbInput(c.Key("cs-name"), &d.Name, ryugo.InputOptions{Label: locales.CollectionTheCollectionsName()}), &d.Name, fieldOpts{oneLine: true})
	})
	xmbField(c, ryugo.FieldOptions{Label: locales.CollectionDescription(), Help: locales.CollectionDescriptionHelp()}, func() {
		a.fieldMenu(xmbInput(c.Key("cs-desc"), &d.Description, ryugo.InputOptions{Label: locales.CollectionDescription(), Placeholder: locales.CollectionWhatThisCollectionFor()}), &d.Description, fieldOpts{oneLine: true})
	})
	xmbField(c, ryugo.FieldOptions{Label: locales.CollectionIcon()}, func() {
		row := ui.Row(c.Key("cs-icons")).Wrap().Gap(6).Padding(4).Radius(rad(10)).Focusable().FocusRing(false).Label(locales.CollectionIcon())
		xmbStop(c, row)
		if xmbShowsFocus(c, row) {
			xmbLit(row).Radius(rad(10))
		}
		if row.FocusWithin() {
			at := 0
			for i, ic := range collIcons {
				if ic.Name == d.Icon {
					at = i
					break
				}
			}
			switch {
			case row.Shortcut(0, ui.KeyLeft):
				d.Icon = collIcons[(at-1+len(collIcons))%len(collIcons)].Name
			case row.Shortcut(0, ui.KeyRight):
				d.Icon = collIcons[(at+1)%len(collIcons)].Name
			}
		}
		row.Children(func() {
			for _, ic := range collIcons {
				// a button, which the keys reach and press as the pointer does
				b := ui.ButtonBase(c.Key("cs-icon:"+ic.Name)).Size(34, 34).Radius(rad(8)).AlignItems(ui.Center).Justify(ui.Center).
					Label(locales.CollectionIconLabel(map[bool]string{true: locales.CollectionIconStack(), false: ic.Name}[ic.Name == ""])).
					Checked(d.Icon == ic.Name).Cursor(ui.CursorPointer).FocusRing(false)
				xmbPick(c, b, d.Icon == ic.Name)
				tint := cl.Text2
				if col, ok := colorOf(t, d.Color); ok {
					tint = col
				}
				b.Children(func() { ui.Icon(c, ic.Glyph).Width(18).Height(18).TextColor(tint) })
				if b.Clicked() {
					d.Icon = ic.Name
				}
			}
		})
	})
	xmbField(c, ryugo.FieldOptions{Label: locales.CollectionColor()}, func() {
		row := ui.Row(c.Key("cs-colors")).Gap(8).Padding(4).Radius(rad(10)).Focusable().FocusRing(false).Label(locales.CollectionColor())
		xmbStop(c, row)
		if xmbShowsFocus(c, row) {
			xmbLit(row).Radius(rad(10))
		}
		if row.FocusWithin() {
			at := max(0, slices.Index(collColors, d.Color))
			switch {
			case row.Shortcut(0, ui.KeyLeft):
				d.Color = collColors[(at-1+len(collColors))%len(collColors)]
			case row.Shortcut(0, ui.KeyRight):
				d.Color = collColors[(at+1)%len(collColors)]
			}
		}
		row.Children(func() {
			for _, name := range collColors {
				col, ok := colorOf(t, name)
				b := ui.ButtonBase(c.Key("cs-color:"+name)).Size(24, 24).Radius(12).Label(locales.CollectionColorLabel(map[bool]string{true: locales.CommonNone(), false: name}[name == ""])).
					Checked(d.Color == name).Cursor(ui.CursorPointer).FocusRing(false)
				if ok {
					b.Background(col)
				} else {
					b.Border(1.5, ui.RGBA(255, 255, 255, 0.3))
				}
				switch {
				case d.Color == name:
					b.Border(2.5, crossInk).Shadow(0, 0, 10, 0, crossBloom(1, 0.45))
				case b.Hovered() || xmbShowsFocus(c, b):
					b.Border(2, crossInk.Alpha(0.55))
				}
				if b.Clicked() {
					d.Color = name
				}
			}
		})
	})
	if cs.coll.Journal { // how the days are titled: here and nowhere else
		xmbField(c, ryugo.FieldOptions{Label: locales.CollectionTheDaysTitle(), Help: locales.CollectionDayTitleHelp()}, func() {
			ui.Column(c).Gap(8).Children(func() {
				row := ui.Row(c.Key("cs-fmts")).Wrap().Gap(6).Padding(4).Radius(rad(10)).Focusable().FocusRing(false).Label(locales.CollectionTheDaysTitle())
				xmbStop(c, row)
				if xmbShowsFocus(c, row) {
					xmbLit(row).Radius(rad(10))
				}
				if row.FocusWithin() {
					cur := formatOrDefault(d.JournalFormat)
					at := max(0, slices.Index(journalFormats, cur))
					switch {
					case row.Shortcut(0, ui.KeyLeft):
						d.JournalFormat = journalFormats[(at-1+len(journalFormats))%len(journalFormats)]
					case row.Shortcut(0, ui.KeyRight):
						d.JournalFormat = journalFormats[(at+1)%len(journalFormats)]
					}
				}
				row.Children(func() {
					for _, f := range journalFormats {
						f := f
						on := formatOrDefault(d.JournalFormat) == f
						b := ui.ButtonBase(c.Key("cs-fmt:"+f)).Row().Padding(5, 10).Radius(rad(8)).Label(locales.CollectionFormatLabel(f)).
							Checked(on).Cursor(ui.CursorPointer).FocusRing(false)
						xmbPick(c, b, on)
						b.Children(func() { ui.Text(c, formatDay(f, a.clock())).FontSize(13) })
						if b.Clicked() {
							d.JournalFormat = f
						}
					}
				})
				a.fieldMenu(xmbInput(c.Key("cs-journal-format"), &d.JournalFormat, ryugo.InputOptions{Label: locales.CollectionTitleFormat(), Placeholder: defaultFormat}), &d.JournalFormat, fieldOpts{oneLine: true})
				ui.Text(c, locales.CollectionTodayIs(formatDay(d.JournalFormat, a.clock()))).FontSize(ryugo.FsSm).TextColor(cl.Muted)
			})
		})
		return
	}
}

// ---- Properties ----

// builtins are the properties every page has, but its title: that is the page's name, not one of them (#487).
var builtins = []struct {
	key        string
	name, kind func() string
}{
	{"created", locales.CollectionPropCreated, locales.CollectionKindDate},
	{"modified", locales.CollectionPropModified, locales.CollectionKindDate}, {"parent", locales.CollectionPropParent, locales.CollectionKindPage},
}

func (a *app) csProperties(c *ui.Context) {
	cs := &a.cs
	d := &cs.draft
	cl := ryugo.From(c).Colors
	// the built-in ones, as the ones added are, but passive: they are there
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for _, b := range builtins {
			b := b
			xmbCard(ui.Row(c.Key("cs-builtin:"+b.key))).FillWidth().Height(48).Padding(0, 12, 0, 10).Gap(10).Radius(rad(12)).AlignItems(ui.Center).
				Opacity(0.55).Label(locales.CollectionBuiltInLabel(b.name())).Children(func() {
				ui.Icon(c, iconLock).Width(15).Height(15).TextColor(cl.Muted)
				ui.Text(c, b.name()).FontSize(ryugo.FsMd).FontWeight(600).TextColor(cl.Text).MaxLines(1).Shrink(0)
				ui.Text(c, locales.CollectionBuiltInKind(b.kind())).FontSize(ryugo.FsSm).TextColor(cl.Muted).MaxLines(1)
			})
		}
	})
	if len(d.Properties) > 0 {
		ui.Column(c.Key("cs-props")).FillWidth().Gap(8).Children(func() {
			for i := range d.Properties {
				i := i
				p := d.Properties[i]
				sel := cs.prop == p.ID
				card := xmbCard(ui.Column(c.Key("cs-prop:" + p.ID))).FillWidth().Radius(rad(12))
				card.Children(func() {
					// a row the keys reach (Tab) and open with Return or Space, its buttons its own
					row := ui.Row(c.Key("cs-prop-row:"+p.ID)).Focusable().FillWidth().Height(48).Padding(0, 10, 0, 12).Gap(8).AlignItems(ui.Center).
						Label(locales.CollectionPropertyLabel(p.Name)).Role(ui.RoleButton).Expanded(sel).Cursor(ui.CursorPointer).Radius(rad(12)).FocusRing(false)
					xmbStop(c, row)
					if row.Hovered() || xmbShowsFocus(c, row) {
						row.Background(ui.RGBA(255, 255, 255, 0.06))
					}
					row.Children(func() {
						ui.Text(c, p.Name).FontSize(ryugo.FsMd).FontWeight(600).TextColor(cl.Text).MaxLines(1).Shrink(0)
						ui.Text(c, "· "+PropTypeName(p.Type)).FontSize(ryugo.FsSm).TextColor(cl.Muted).MaxLines(1).Shrink(0)
						if p.Type == PropChoice {
							ui.Text(c, strings.Join(p.Options, ", ")).FontSize(ryugo.FsSm).TextColor(cl.Muted).MaxLines(1).Shrink(1).MinWidth(0)
						}
						ui.Spacer(c)
						if i > 0 && a.iconButton(c, iconMoveUp, locales.MoveUp()) {
							d.Properties[i-1], d.Properties[i] = d.Properties[i], d.Properties[i-1]
						}
						if i+1 < len(d.Properties) && a.iconButton(c, iconMoveDown, locales.MoveDown()) {
							d.Properties[i+1], d.Properties[i] = d.Properties[i], d.Properties[i+1]
						}
					})
					if row.Clicked() || row.Focused() && (row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace)) {
						cs.prop = map[bool]string{true: "", false: p.ID}[sel]
					}
					if sel {
						ui.Box(c.Key("cs-prop-ed:"+p.ID)).FillWidth().Padding(0, 12, 12, 12).Children(func() {
							a.csPropEditor(c, &d.Properties[i])
						})
					}
				})
			}
		})
	}
	a.csAddProperty(c)
}

var iconLock = solidIcon(cutOut(`<rect x="4" y="10" width="16" height="11.5" rx="2.8"/><path d="M7.8 10.5V8a4.2 4.2 0 0 1 8.4 0v2.5" fill="none" stroke="currentColor" stroke-width="2.5"/>`, `<circle cx="12" cy="14.8" r="1.8" fill="#000" stroke="none"/><path d="M12 15.5v2.6" stroke-width="1.8"/>`))

// tagField is a field of tags for the options of a choice: each with its cross,
// added with ↵ or a comma.
func (a *app) tagField(c *ui.Context, key string, tags *[]string, placeholder string) {
	before := slices.Clone(*tags)
	a.tagsField(c, key, tags, placeholder, locales.CommonAddChoice())
	if !slices.Equal(before, *tags) {
		*tags = CleanOptions(*tags)
	}
}

// csPropEditor changes a property of the draft.
func (a *app) csPropEditor(c *ui.Context, p *Property) {
	cs := &a.cs
	ui.Column(c.Key("cs-prop-edit:" + p.ID)).FillWidth().Gap(10).Padding(12).Children(func() {
		xmbField(c, ryugo.FieldOptions{Label: locales.CommonName()}, func() {
			a.fieldMenu(xmbInput(c.Key("cs-prop-name"), &p.Name, ryugo.InputOptions{Label: locales.CommonThePropertysName(), Size: ryugo.Sm}), &p.Name, fieldOpts{oneLine: true})
		})
		if p.Type == PropChoice {
			xmbField(c, ryugo.FieldOptions{Label: locales.CommonChoices(), Help: locales.CollectionChoicesHelp()}, func() {
				a.tagField(c, "cs-prop-opts", &p.Options, "common_typeChoice")
			})
		}
		if xmbButton(c.Key("cs-prop-del"), locales.CommonDeleteProperty(), ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Up, Variant: ryugo.Soft, Size: ryugo.Sm}).Clicked() {
			id := p.ID
			cs.draft.Properties = slices.DeleteFunc(cs.draft.Properties, func(q Property) bool { return q.ID == id })
			cs.draft.Normalize()
			cs.prop = ""
		}
	})
}

// csAddProperty adds a property to the draft: a new one, or one of another
// collection's, offered as its name is typed.
func (a *app) csAddProperty(c *ui.Context) {
	cs := &a.cs
	d := &cs.draft
	cl := ryugo.From(c).Colors
	if !cs.adding { // a button at the foot; the form opens when it is pressed
		ui.Row(c).Children(func() {
			if xmbButton(c.Key("cs-add-open"), locales.CommonAddProperty(), ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconPlus}).Clicked() {
				cs.adding = true
			}
		})
		return
	}
	xmbCard(ui.Column(c)).Gap(10).Padding(12).Radius(rad(12)).Children(func() {
		ui.Text(c, locales.CommonAddProperty()).FontSize(ryugo.FsMd).FontWeight(600).TextColor(cl.Text)
		a.fieldMenu(xmbInput(c.Key("cs-new-name"), &cs.newName, ryugo.InputOptions{Label: locales.CollectionTheNewPropertysName(), Placeholder: locales.CollectionTypeNameOtherCollections(), Size: ryugo.Sm}), &cs.newName, fieldOpts{oneLine: true})
		// the properties of the other collections, as the name is typed
		if sugg := a.sharedProps(cs.newName); len(sugg) > 0 {
			ui.Column(c).Gap(2).Children(func() {
				for _, sp := range sugg {
					b := ui.ButtonBase(c.Key("cs-sugg:"+sp.from+":"+sp.p.ID)).Row().Height(32).Gap(8).Padding(0, 10).Radius(rad(8)).AlignItems(ui.Center).
						Label(locales.CollectionSuggestionLabel(sp.p.Name)).Cursor(ui.CursorPointer).FocusRing(false)
					xmbStop(c, b)
					if b.Hovered() || xmbShowsFocus(c, b) {
						xmbLit(b)
					}
					b.Children(func() {
						ui.Icon(c, iconPlus).Width(14).Height(14).TextColor(cl.Muted)
						ui.Text(c, sp.p.Name).FontSize(ryugo.FsSm).FontWeight(600).TextColor(cl.Text)
						ui.Text(c, "· "+PropTypeName(sp.p.Type)+" · "+sp.from).FontSize(ryugo.FsSm).TextColor(cl.Muted)
					})
					if b.Clicked() {
						p := sp.p
						if d.Prop(p.ID) != nil {
							p.ID = Slug(p.Name) + "-2"
						}
						p.Options = slices.Clone(p.Options)
						d.Properties = append(d.Properties, p)
						d.Normalize()
						cs.newName, cs.adding = "", false
					}
				}
			})
		}
		xmbSelect(c.Key("cs-new-type"), &cs.newType, propTypeOptions(), ryugo.SelectOptions{Label: locales.CollectionTheNewPropertysType(), Size: ryugo.Sm})
		if PropTypes[cs.newType].Type == PropChoice {
			a.tagField(c, "cs-new-opts", &cs.newTags, locales.CollectionChoicesPlaceholder())
		}
		ui.Row(c).Gap(8).Children(func() { // as wide as their labels
			if xmbButton(c.Key("cs-new-add"), locales.CommonAdd(), ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconPlus, Disabled: strings.TrimSpace(cs.newName) == ""}).Clicked() {
				a.addDraftProp()
			}
			if xmbButton(c.Key("cs-new-cancel"), locales.CommonCancel(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
				cs.adding, cs.newName, cs.newTags = false, "", nil
			}
		})
	})
}

func (a *app) addDraftProp() {
	cs := &a.cs
	d := &cs.draft
	if _, err := d.AddPropertyDraft(cs.newName, PropTypes[cs.newType].Type, cs.newTags); err != nil {
		cs.err = err.Error()
		return
	}
	cs.err, cs.newName, cs.newTags, cs.adding = "", "", nil, false
}

// sharedProp is a property of another collection.
type sharedProp struct {
	p    Property
	from string
}

// sharedProps are the properties of the other collections whose names
// match name, not yet in the draft, a name once.
func (a *app) sharedProps(name string) []sharedProp {
	cs := &a.cs
	if strings.TrimSpace(name) == "" {
		return nil
	}
	var out []sharedProp
	seen := map[string]bool{}
	for _, c := range a.lib.Collections {
		if c == cs.coll {
			continue
		}
		for _, p := range c.Properties {
			k := foldText(p.Name)
			if seen[k] || cs.draft.PropNamed(p.Name) != nil || match(name, p.Name) < 0 {
				continue
			}
			seen[k] = true
			out = append(out, sharedProp{p, collDisplayName(c)})
		}
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// ---- Views ----

// viewTypes are the kinds of view, each with its name in the window's language and that name's message id.
var viewTypes = []struct {
	Type string
	Name func() string
	id   string
}{
	{"list", locales.ViewsTypeList, "views_typeList"}, {"table", locales.ViewsTypeTable, "views_typeTable"}, {"board", locales.ViewsTypeBoard, "views_typeBoard"},
	{"calendar", locales.ViewsTypeCalendar, "views_typeCalendar"}, {"gallery", locales.ViewsTypeGallery, "views_typeGallery"},
}

// viewLabel is what a view is called in the window: the name it was given, or, while that is still its type's
// name in one of the window's languages ("Liste", which collections made in Turkish keep, or "List"), its type's
// name in the window's language, so that an English window does not show a Turkish "Liste".
func viewLabel(v View) string {
	for _, vt := range viewTypes {
		if vt.Type != v.Type {
			continue
		}
		if v.Label == "" {
			return vt.Name()
		}
		for _, l := range languages {
			if locales.Catalog.Format(l.code, vt.id, nil) == v.Label {
				return vt.Name()
			}
		}
	}
	return v.Label
}

// ---- Pages ----

func (a *app) csPages(c *ui.Context) {
	d := &a.cs.draft
	xmbSwitch(c.Key("cs-subpages"), &d.SubPages, ryugo.SwitchOptions{Label: locales.CollectionSubPages(), Description: locales.CollectionAPageCanHave()})
	xmbField(c, ryugo.FieldOptions{Label: locales.CollectionPageNounTitle(), Help: locales.CollectionPageNounHelp()}, func() {
		a.fieldMenu(xmbInput(c.Key("cs-noun"), &d.PageNoun, ryugo.InputOptions{Label: locales.CollectionThePagesName(), Placeholder: locales.CommonPages()}), &d.PageNoun, fieldOpts{oneLine: true})
	})
}

// itoa writes n in decimal, as strconv.Itoa does: a key made of it is the number's own, a negative one too (the page
// history keys the copy of the page as it was with -1, #377).
func itoa(n int) string { return strconv.Itoa(n) }
