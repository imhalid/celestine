package main

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Tags: #etiket in a page's text, as it is typed, with nothing kept for it in
// the file. The editor shows it as a soft pill over the word; a click opens
// the tag - the pages that have it - and the palette and the side panel list
// the tags. The index of them is the backlinks' (backlinks.go), made in the
// same reading of the pages.

// tagWord is a tag: a # at the start of a word, then letters, digits, - _ /,
// the first a letter.
var tagWord = regexp.MustCompile(`(^|\s)#(\pL[\pL\pN_/-]*)`)

var (
	fenceLine  = regexp.MustCompile("^\\s*(```|~~~)")
	inlineCode = regexp.MustCompile("`[^`\n]*`")
)

// tagKey is how tags are told apart: lower case, Turkish letters kept.
func tagKey(name string) string { return strings.ToLower(strings.TrimSuffix(name, "/")) }

// tagsOf are the tags in Markdown body, as written, once each; code is left out.
func tagsOf(body string) []string {
	if !strings.Contains(body, "#") {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	inFence := false
	for _, ln := range strings.Split(body, "\n") {
		if fenceLine.MatchString(ln) {
			inFence = !inFence
			continue
		}
		if inFence || !strings.Contains(ln, "#") {
			continue
		}
		ln = inlineCode.ReplaceAllString(ln, " ")
		for _, m := range tagWord.FindAllStringSubmatch(ln, -1) {
			if k := tagKey(m[2]); !seen[k] {
				seen[k] = true
				out = append(out, m[2])
			}
		}
	}
	return out
}

// tagSpan is a tag in a paragraph: where it is, in runes of the paragraph.
type tagSpan struct {
	from, to int
	name     string
}

// tagSpans are the tags in the paragraph line, not in code.
func tagSpans(line string, code bool) []tagSpan {
	if code || !strings.Contains(line, "#") {
		return nil
	}
	var out []tagSpan
	for _, m := range tagWord.FindAllStringSubmatchIndex(line, -1) {
		from := utf8.RuneCountInString(line[:m[4]-1]) // the #
		out = append(out, tagSpan{from, utf8.RuneCountInString(line[:m[5]]), line[m[4]:m[5]]})
	}
	return out
}

// tagHit is a tag drawn, where in the window, for a click on it.
type tagHit struct {
	r   ui.Rect
	key string
}

// tagAt is the tag at (x, y) of the window, as the last frame drew it in pn.
func (a *app) tagAt(pn *paneState, x, y float32) (string, bool) {
	for _, h := range pn.tagSeen {
		if x >= h.r.X && x < h.r.X+h.r.W && y >= h.r.Y && y < h.r.Y+h.r.H {
			return h.key, true
		}
	}
	return "", false
}

// drawTags puts a soft pill over each tag of the paragraphs in view.
func (a *app) drawTags(pn *paneState, p *ui.Painter, r ui.Rect) {
	if pn.doc == nil {
		return
	}
	th := ryugo.Painting(p).Colors
	text := pn.doc.Text()
	pn.tagHits, pn.linkHits = pn.tagHits[:0], pn.linkHits[:0]
	for _, b := range a.shown(pn, r) {
		s, e, para := a.paraOfBox(pn, b) // from the text's table, not read from its start (#312)
		if e <= s {
			continue
		}
		var line string
		for _, run := range para.Runs {
			line += run.Text
		}
		spans := tagSpans(line, para.Style.CodeBlock)
		links := linkSpans(para)
		if len(spans) == 0 && len(links) == 0 {
			continue
		}
		l, left := a.paraLayout(pn, s, para, r.W)
		for _, lk := range links { // where the links are, to be clicked, and the icons of the web's before them
			for i, rc := range l.SelectionRects(ui.TextInputRange{Start: units(line, lk.from), End: units(line, lk.to)}) {
				at := ui.Rect{X: r.X + left + rc.X, Y: r.Y + b.Top + rc.Y, W: rc.W, H: rc.H}
				pn.linkHits = append(pn.linkHits, linkHit{at, lk.url, s + lk.from})
				if i == 0 && lk.first && linkIconPad(lk.url, a.font.Size) > 0 { // its first line's piece alone (#509)
					rtl := startsRTL(string([]rune(line)[lk.from:lk.to]))
					a.drawLinkIcon(p, linkIconBox(at, a.font.Size, rtl), lk.url, th.Muted)
				}
			}
		}
		for _, sp := range spans {
			if text.AttributesAt(s + sp.from).Code {
				continue
			}
			key := tagKey(sp.name)
			hot := key == a.hoverTag
			pill := th.Accent
			if a.onWave() { // a plate of white glass over the wave (#698)
				pill = crossInk
			}
			if para.Style.List == richtext.Tasks { // a task's status tag: in its status's color (taskstyle.go, #597)
				if c, ok := a.tagStatusColor(strings.TrimPrefix(sp.name, "#")); ok {
					pill = c
				}
			}
			for _, rc := range l.SelectionRects(ui.TextInputRange{Start: units(line, sp.from), End: units(line, sp.to)}) {
				// a pill a little wider than its word, two tags a space apart still apart
				box := ui.Rect{X: r.X + left + rc.X - 1, Y: r.Y + b.Top + rc.Y + 1, W: rc.W + 2, H: rc.H - 2}
				if a.onWave() { // a plate of white glass, rounder than the theme's (#698)
					fill := ui.RGBA(255, 255, 255, map[bool]float32{true: 0.22, false: 0.12}[hot])
					if pill != crossInk {
						fill = pill.Alpha(map[bool]float32{true: 0.32, false: 0.2}[hot])
					}
					p.Fill(ui.Rect{X: box.X, Y: box.Y + 1, W: box.W, H: box.H - 2}, fill, rad(7))
				} else {
					p.Fill(box, pill.Alpha(map[bool]float32{true: 0.26, false: 0.13}[hot]), rad(5))
				}
				pn.tagHits = append(pn.tagHits, tagHit{box, key})
			}
		}
	}
}

// openTag shows the pages that have tag key in the active pane.
func (a *app) openTag(key string) { a.openTagIn(a.pane(), key) }

func (a *app) openTagIn(pn *paneState, key string) {
	a.flush()
	pn.show(screenTag)
	pn.tag = key
	a.visitIn(pn)
}

// tagList is every tag of the library, the most used first.
type tagInfo struct {
	key, name string
	pages     []*Page
}

func (a *app) allTags() []tagInfo {
	a.linksTo(a.pane().page, a.clock(), false) // the index is made with the backlinks'
	var out []tagInfo
	for k, ps := range a.links.tags {
		out = append(out, tagInfo{k, a.links.tagNames[k], ps})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].pages) != len(out[j].pages) {
			return len(out[i].pages) > len(out[j].pages)
		}
		return out[i].key < out[j].key
	})
	return out
}

// tagPages are the pages that have the tag, the last changed first.
func (a *app) tagPages(key string) []*Page {
	a.linksTo(a.pane().page, a.clock(), false)
	out := append([]*Page{}, a.links.tags[key]...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

// tagView is the pages of a tag, with the other tags above them to go to.
// tagState is the tag screen's state (screenTag): the tag shown (#694).
type tagState struct {
	tag string
}

func (a *app) tagView(c *ui.Context, pn *paneState) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	now := a.clock()
	all := a.allTags()
	name := pn.tag
	for _, ti := range all {
		if ti.key == pn.tag {
			name = ti.name
		}
	}
	pages := a.tagPages(pn.tag)
	ui.Column(c).Fill().MaxWidth(viewMax).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "#"+name).FontSize(32).FontWeight(720).Padding(2, 0, 2, 0).Grow(1).MaxLines(1)
			if xmbButton(c.Key("tag-rename-open"), locales.CommonRename(), ryugo.ButtonOptions{Icon: iconEdit, Size: ryugo.Sm}).Clicked() {
				a.tagRen = tagRename{open: true, key: pn.tag, name: name}
			}
		})
		sub := locales.TagsPagesWithTag(len(pages))
		if len(pages) == 0 {
			sub = locales.TagsNoPages()
		}
		ui.Text(c, sub).FontSize(13.5).TextColor(t.TextMuted).Padding(0, 0, 4, 0)
		if len(all) > 1 {
			ui.Row(c.Key("tag-cloud")).Wrap().Gap(6).Padding(0, 0, 6, 0).Children(func() {
				for _, ti := range all {
					a.tagPill(c, cl, pn, ti, ti.key == pn.tag)
				}
			})
		}
		a.scrolledPane(c, pn, "tags:220", nil, ui.Scroll(c).Grow(1), func() {
			ui.Column(c).Gap(2).Padding(0, 0, 40, 0).Children(func() {
				// viewStep pages at first, and more as the reader gets to the end, as a collection's list (#195)
				shown := pages[:min(len(pages), a.shownLimit("tag|"+pn.tag))]
				defer a.moreRow(c, len(pages)-len(shown))
				for _, q := range shown {
					q := q
					row := ui.Row(c.Key("tp:"+q.Dir)).Padding(8, 10).Gap(10).Radius(rad(8)).AlignItems(ui.Center).
						Label(locales.CommonPageLabel(q.Title)).Role(ui.RoleButton).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					a.contextOn(row, func() []menuItem { return a.pageMenu(q, false) })
					row.Children(func() {
						ui.Icon(c, iconPage).Width(17).Height(17).TextColor(t.TextMuted)
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, q.Title).FontSize(15).FontWeight(600).MaxLines(1)
							where := collDisplayName(q.Coll)
							if crumb := Parents(q); crumb != "" {
								where += " › " + crumb
							}
							ui.Text(c, where+"  ·  "+ago(q.Modified, now)).FontSize(12.5).TextColor(t.TextMuted).MaxLines(1)
						})
					})
					if row.Clicked() {
						a.openIn(pn, q)
					}
				}
			})
		})
	})
}

// tagPill is a tag as a small button: its name and how many pages have it.
func (a *app) tagPill(c *ui.Context, cl ryugo.Colors, pn *paneState, ti tagInfo, on bool) {
	// a button, which the keys reach and press as the pointer does
	pill := ui.ButtonBase(c.Key("tag:"+ti.key)).Row().Padding(3, 9).Gap(6).Radius(rad(11)).AlignItems(ui.Center).
		Label(locales.TagsTagLabel(ti.name)).Cursor(ui.CursorPointer).FocusRing(false)
	hot := pill.AnimateTo("on", map[bool]float32{true: 1, false: 0}[on], fadeQuick)
	ink := ryugo.Mix(cl.Text2, cl.Accent, hot)
	switch {
	case a.onWave(): // glass: brighter, edged with light, as it is chosen or the pointer or the keys are on it (#698)
		lit := max(hot, map[bool]float32{true: 1, false: 0}[pill.Hovered() || xmbShowsFocus(pill)])
		pill.Background(ui.RGBA(255, 255, 255, 0.07+0.11*lit)).Border(1, ui.RGBA(255, 255, 255, 0.14+0.4*lit))
		ink = crossInk
	case on || pill.Hovered():
		pill.Background(cl.Accent.Alpha(0.12 + 0.12*hot))
	default:
		pill.Background(cl.Fill)
	}
	pill.Children(func() {
		ui.Text(c, "#"+ti.name).FontSize(12.5).FontWeight(580).TextColor(ink)
		ui.Text(c, strconv.Itoa(len(ti.pages))).FontSize(11.5).TextColor(cl.Muted)
	})
	if pill.Clicked() {
		a.openTagIn(pn, ti.key)
	}
}

// panelTags is the side panel's list of the page's tags.
func (a *app) panelTags(c *ui.Context, cl ryugo.Colors) {
	names := a.pageTags()
	if len(names) == 0 {
		return
	}
	all := map[string]tagInfo{}
	for _, ti := range a.allTags() {
		all[ti.key] = ti
	}
	ui.Column(c.Key("panel-tags")).FillWidth().Gap(4).Children(func() {
		panelTitle(c, cl, locales.PanesTags())
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, n := range names {
				ti, ok := all[tagKey(n)]
				if !ok {
					ti = tagInfo{key: tagKey(n), name: n}
				}
				a.tagPill(c, cl, a.pane(), ti, false)
			}
		})
	})
}

// pageTags are the tags in the open page's text, as it is now.
func (a *app) pageTags() []string {
	doc := a.pane().doc
	if doc == nil {
		return nil
	}
	if v := doc.Version(); v != a.ptagsVer || a.ptagsDoc != doc {
		a.ptags, a.ptagsVer, a.ptagsDoc = tagsOf(bodyMarkdown(doc.Text())), v, doc
	}
	return a.ptags
}

// tagQuery is what may be typed after the # of a tag.
var tagQuery = regexp.MustCompile(`^[\pL\pN_/-]*$`)

// tagItems are the menu of a # typed in a line: the tags there are that
// match what is typed, the most used first, and the one typed as a new one.
func (a *app) tagItems(q string) []menuItem {
	var out []menuItem
	exact := false
	for _, ti := range a.allTags() {
		if q != "" && match(q, ti.name) < 0 {
			continue
		}
		exact = exact || ti.key == tagKey(q)
		name := ti.name
		out = append(out, menuItem{title: "#" + name, hint: locales.CommonPageCount(len(ti.pages)), glyph: iconTag, run: func() { a.chooseTag(name) }})
		if len(out) == 8 {
			break
		}
	}
	if q != "" && !exact {
		out = append(out, menuItem{title: locales.TagsNewTag(q), group: "slash_groupNew", glyph: iconPlus, run: func() { a.chooseTag(q) }})
	}
	return out
}

// chooseTag puts the tag name in place of what was typed after the #, and a
// space after it, for the next word.
func (a *app) chooseTag(name string) {
	doc := a.pane().doc
	s := &a.slash
	_, caret := doc.Selection()
	start := s.start
	attrs := doc.Text().AttributesAt(max(start-1, 0))
	attrs.Attachment, attrs.Link, attrs.Code = nil, "", false
	doc.Edit(func(ed *richtext.Edit) {
		ed.ReplaceString(start, max(caret, start), "#"+name+" ", attrs)
		n := start + utf8.RuneCountInString(name) + 2
		ed.Select(n, n)
	})
	doc.SetTypingAttributes(attrs)
}

// tagRename is the dialog that renames a tag, or merges it into another.
type tagRename struct {
	open bool
	key  string // the tag
	name string // what it becomes
	err  string
	busy bool // the pages are being rewritten (renameTagSoon)
}

// tagName is newName as a tag's name, without its # and spaces; an error when it cannot be one.
func tagName(newName string) (string, error) {
	newName = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(newName), "#"))
	if newName == "" || !tagWord.MatchString(" #"+newName) || !tagQuery.MatchString(newName) || tagWord.FindStringSubmatch(" #" + newName)[2] != newName {
		return "", errors.New(locales.TagsErrInvalid())
	}
	return newName, nil
}

// renameTagSoon is renameTag away from the window, for the dialog: the pages that have the tag are taken at once,
// their texts read and rewritten on a goroutine, and written back under the lock, each one whose file is still as it
// was read; one written meanwhile is rewritten there from its text as it is. Every page was read and written in the
// frame that clicked Save (#195). done says how it went, under the lock.
func (a *app) renameTagSoon(key, newName string, done func(n int, err error)) {
	newName, err := tagName(newName)
	if err != nil {
		done(0, err)
		return
	}
	a.flush()
	a.linksStale()
	a.linksTo(nil, a.clock(), true)
	type job struct {
		p    *Page
		read pageRead
		sum  string
		nb   string
		n    int
		err  error
	}
	var jobs []job
	for _, p := range a.links.tags[key] {
		jobs = append(jobs, job{p: p, read: readOf(p)})
	}
	go func() {
		defer a.guard()
		for i := range jobs {
			j := &jobs[i]
			body, sum, err := j.read.body()
			if err == nil {
				err = bodyReadable(body) // what this version does not read would be dropped by writing it again
			}
			j.sum, j.err = sum, err
			if err == nil {
				j.nb, j.n = renameTagInBody(body, key, newName)
			}
		}
		a.do(func() error {
			changed := 0
			var ferr error
			for _, j := range jobs {
				if ferr != nil {
					break
				}
				p, nb, n, err := j.p, j.nb, j.n, j.err
				if !a.inLibrary(p) {
					continue
				}
				src, rerr := p.FS().ReadFile(p.File())
				if rerr != nil || p.Writes != j.read.writes || HashOf(src) != j.sum { // written meanwhile: from its text now
					body, berr := p.Body()
					if berr == nil {
						berr = bodyReadable(body)
					}
					err = berr
					if err == nil {
						nb, n = renameTagInBody(body, key, newName)
					}
				}
				switch {
				case err != nil:
					ferr = err
				case n == 0:
				default:
					if err := p.Save(nb); err != nil {
						ferr = err
						continue
					}
					a.takeOutside(p)
					changed++
				}
			}
			a.linksStale()
			a.linksTo(nil, a.clock(), true)
			done(changed, ferr)
			return nil
		})
	}()
}

// renameTag renames the tag key in every page that has it; when newName is
// the name of a tag there is, the two are one. It says how many pages changed.
func (a *app) renameTag(key, newName string) (int, error) {
	newName, err := tagName(newName)
	if err != nil {
		return 0, err
	}
	a.flush()
	a.linksStale()
	a.linksTo(nil, a.clock(), true)
	pages := append([]*Page{}, a.links.tags[key]...)
	changed := 0
	for _, p := range pages {
		body, err := p.Body()
		if err == nil {
			err = bodyReadable(body) // what this version does not read would be dropped by writing it again
		}
		if err != nil {
			return changed, err
		}
		nb, n := renameTagInBody(body, key, newName)
		if n == 0 {
			continue
		}
		if err := p.Save(nb); err != nil {
			return changed, err
		}
		a.takeOutside(p)
		changed++
	}
	a.linksStale()
	a.linksTo(nil, a.clock(), true)
	return changed, nil
}

// tagRenameView is the dialog.
func (a *app) tagRenameView(c *ui.Context) {
	r := &a.tagRen
	if !r.open {
		return
	}
	a.xmbDialog(c.Key("tag-rename"), &r.open, ryugo.DialogOptions{Title: locales.SidebarRenameTag(), Width: 420, Footer: func() {
		ui.Spacer(c)
		label := locales.CommonSave()
		if r.busy { // the pages are being rewritten
			label = locales.CommonTrying()
		}
		if xmbButton(c.Key("tag-rename-ok"), label, ryugo.ButtonOptions{Color: ryugo.From(c).Colors.Accent, Variant: ryugo.Solid, Size: ryugo.Sm}).Clicked() {
			a.applyTagRename()
		}
	}}, func() {
		cl := ryugo.From(c).Colors
		ui.Column(c).Gap(10).Children(func() {
			xmbField(c, ryugo.FieldOptions{Label: locales.SidebarNewName()}, func() {
				in := a.fieldMenu(xmbInput(c.Key("tag-rename-in"), &r.name, ryugo.InputOptions{Label: locales.SidebarTheTagsNewName(), Placeholder: "fikir", PrefixIcon: iconTag}), &r.name, fieldOpts{oneLine: true})
				in.AutoFocus()
				if in.Submitted() {
					a.applyTagRename()
				}
			})
			ui.Text(c, locales.SidebarIfYouTypeName()).FontSize(12.5).TextColor(cl.Muted).Wrap()
			if r.err != "" {
				ui.Text(c, r.err).FontSize(12.5).TextColor(cl.Up).Wrap()
			}
		})
	})
}

func (a *app) applyTagRename() {
	r := &a.tagRen
	if r.busy {
		return
	}
	r.busy, r.err = true, ""
	key, name := r.key, r.name
	a.renameTagSoon(key, name, func(n int, err error) {
		r.busy = false
		if err != nil {
			r.err = err.Error()
			return
		}
		r.open = false
		a.say(toastOK, locales.TagsChangedIn(n))
		if pn := a.pane(); pn.tag == key {
			a.openTagIn(pn, tagKey(strings.TrimPrefix(strings.TrimSpace(name), "#")))
		}
	})
}
