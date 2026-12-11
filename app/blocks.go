package main

import (
	"github.com/imhalid/celestine/internal/library"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// Blocks richtext doesn't make on its own, made here:
//
//   - A divider: "---" typed in an empty paragraph turns it into a line
//     across the page, and the caret goes on below it. richtext has no
//     such paragraph, so a divider is an empty paragraph we name hrID
//     (ParagraphStyle.ID, which stays with it as it is edited) and draw a
//     line over; on disk it is Markdown's "---". Typing into it makes it a
//     paragraph again, and Backspace after it takes it away.
//   - A block of code at the third backtick: "```" typed in an empty
//     paragraph turns it into code at once. (richtext makes one only with
//     Enter after "```".)

const hrID = library.HrID

// typedTaskBox is a box of a kind of task typed at a line's start, and the space after it.
var typedTaskBox = regexp.MustCompile(`^\[(.)\] $`)

// blockShortcuts turns the paragraph the caret is at the end of into a
// divider or a block of code when what was just typed makes it "---" or
// "```". A divider with text typed into it is a paragraph again.
func (a *app) blockShortcuts(text richtext.Text, caret int, typed bool) bool {
	s, e := text.ParagraphRange(caret)
	st := text.ParagraphStyleAt(s)
	if st.ID == hrID && s != e {
		a.pane().doc.Edit(func(ed *richtext.Edit) {
			ed.FormatParagraphs(s, s, func(p *richtext.ParagraphStyle) { p.ID = "" })
		})
		return true
	}
	// "[*] ", "[!] ", "[?] ", "[/] ", "[e] " at a line's start: a task of that kind (taskkinds.go)
	if typed && caret == e && !st.CodeBlock && st.Heading == 0 && st.List != richtext.Numbers {
		if m := typedTaskBox.FindStringSubmatch(text.Slice(s, e).String()); m != nil {
			if k, ok := taskKindByMD(m[1]); ok {
				a.pane().doc.Edit(func(ed *richtext.Edit) {
					ed.ReplaceString(s, e, "", richtext.Attributes{})
					ed.FormatParagraphs(s, s, func(p *richtext.ParagraphStyle) {
						p.List, p.Checked, p.ID = richtext.Tasks, false, taskIDPrefix+k.id
					})
					ed.Select(s, s)
				})
				return true
			}
		}
	}
	if !typed || caret != e || st.CodeBlock || st.Quote || st.List != richtext.NoList || st.Heading > 0 {
		return false
	}
	switch text.Slice(s, e).String() {
	case "---", "***", "___":
		a.pane().doc.Edit(func(ed *richtext.Edit) {
			ed.ReplaceString(s, e, "\n", richtext.Attributes{})
			ed.FormatParagraphs(s, s, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{ID: hrID} })
			ed.FormatParagraphs(s+1, s+1, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{} })
			ed.Select(s+1, s+1)
		})
	case "```":
		a.pane().doc.Edit(func(ed *richtext.Edit) {
			ed.ReplaceString(s, e, "", richtext.Attributes{})
			ed.FormatParagraphs(s, s, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{CodeBlock: true, Indent: p.Indent} })
			ed.Select(s, s)
		})
	default:
		return false
	}
	a.pane().doc.SetTypingAttributes(richtext.Attributes{})
	return true
}

// blockSeam is the gap between two blocks of code, tables or callouts that meet, in DIPs.
const blockSeam = 4

// blockMeetRoom is the room above paragraph p (from 0) when it starts a block of code, a table or a callout right under
// another: richtext lays out the lines of code next to each other as one block, with its room inside above its first
// and below its last; two blocks that meet get that room between them too, and a seam, so that each is a card of its
// own, its words as far from its edges as a block alone has them.
func (a *app) blockMeetRoom(pn *paneState, p int) float32 {
	pt := a.paraTableOf(pn, pn.doc.Text())
	if p <= 0 || p >= len(pt.paras) {
		return 0
	}
	st, prev := pt.paras[p].Style, pt.paras[p-1].Style
	if !st.CodeBlock || !prev.CodeBlock || !(strings.HasPrefix(st.ID, codeIDPrefix) || strings.HasPrefix(st.ID, rawIDPrefix)) {
		return 0
	}
	return a.font.Size + blockSeam // the room under the block above (0.5 em), the seam, and the room above this one
}

// drawBlockCards draws over the blocks of code and the raw blocks in view what richtext's background of them leaves
// out: a callout's tint and the bar along it, once for the whole callout (a fill for each of its lines doubled where
// they met); and over the wave each block's edge, a line of light round its plate of dark glass (#698). A block is the
// paragraphs of code from one that starts it (its language's or its kind's line, or the first after other text) to
// the next such one.
func (a *app) drawBlockCards(pn *paneState, p *ui.Painter, r ui.Rect) {
	text := pn.doc.Text()
	wave := a.onWave()
	em := a.font.Size
	pad := em * 0.5 // the room richtext leaves inside a block, above its first line and below its last
	radius := em * a.theme.CodeBlockRadius
	indent := a.theme.Indent
	if indent <= 0 {
		indent = 1.7
	}
	starts := func(s int) bool {
		id := text.ParagraphStyleAt(s).ID
		return s == 0 || !text.ParagraphStyleAt(s-1).CodeBlock || strings.HasPrefix(id, codeIDPrefix) || strings.HasPrefix(id, rawIDPrefix)
	}
	type run struct {
		start            int
		top, bottom, ind float32
	}
	var runs []run
	open := false
	for _, b := range a.shown(pn, r) {
		if b.Start > text.Len() {
			continue
		}
		s, _, para := a.paraOfBox(pn, b)
		if !para.Style.CodeBlock {
			open = false
			continue
		}
		if !open || starts(s) {
			runs = append(runs, run{start: s, top: b.Top - pad, ind: float32(para.Style.Indent) * indent * em})
			open = true
		}
		k := &runs[len(runs)-1]
		k.bottom = b.Top + b.Height + pad
	}
	for _, k := range runs {
		var tint ui.Color
		kind, first := rawKindAt(text, k.start)
		if kind == "callout" {
			tint, _ = calloutTint(first)
			if tint == calloutNote && wave {
				tint = xmbCalloutNote
			}
		}
		if !wave { // the theme's look: a flat tint and a bar across the callout's lines
			if kind == "callout" {
				box := ui.Rect{X: r.X, Y: r.Y + k.top, W: r.W, H: k.bottom - k.top}
				p.Fill(box, tint.Alpha(0.10), 0)
				p.Fill(ui.Rect{X: box.X, Y: box.Y, W: 3, H: box.H}, tint.Alpha(0.85), 0)
			}
			continue
		}
		box := ui.Rect{X: r.X + k.ind, Y: r.Y + k.top, W: r.W - k.ind, H: k.bottom - k.top}
		xmbBlockCard(p, box, radius, tint, kind == "callout")
	}
}

// drawDividers draws over the editor what richtext doesn't: the dividers
// in view, a hairline across the column in the middle of their line; and
// the name of a block of code's language, or of a raw block's kind, at its
// top right corner.
func (a *app) drawDividers(pn *paneState, p *ui.Painter, r ui.Rect) {
	text := pn.doc.Text()
	th := p.Theme()
	for _, b := range a.shown(pn, r) {
		if b.Start > text.Len() {
			continue
		}
		s, e, para := a.paraOfBox(pn, b) // from the text's table, not read from its start (#312)
		st := para.Style
		if st.ID == hrID {
			if y := r.Y + b.Top + b.Height/2; s == e && a.onWave() {
				xmbDivider(p, r, y)
			} else if s == e {
				p.Fill(ui.Rect{X: r.X, Y: y - 0.5, W: r.W, H: 1}, th.Border, rad(0.5))
			}
			continue
		}
		if !st.CodeBlock {
			continue
		}
		label := ""
		if lang, ok := strings.CutPrefix(st.ID, codeIDPrefix); ok {
			label = lang
		} else if kind, ok := strings.CutPrefix(st.ID, rawIDPrefix); ok {
			if name, ok := rawNames[kind]; ok {
				label = name() + " · Markdown"
			}
		}
		if _, shut := a.rawShut(pn, b.Index); shut { // a table or a callout drawn as what it says: no name of its Markdown
			label = ""
		}
		if !st.CodeBlock || !(strings.HasPrefix(st.ID, codeIDPrefix) || strings.HasPrefix(st.ID, rawIDPrefix)) {
			continue
		}
		// a block right after another: the seam between their rooms (blockMeetRoom), which richtext fills as one; over
		// the wave their edges of light set them apart (drawBlockCards), as the page's ground is no one color to cut it with
		if b.Start > 0 && text.ParagraphStyleAt(b.Start-1).CodeBlock && !a.onWave() {
			p.Fill(ui.Rect{X: r.X - 2, Y: r.Y + b.Top - a.font.Size*0.5 - blockSeam, W: r.W + 4, H: blockSeam}, a.pageBg, 0)
		}
		if label == "" {
			continue
		}
		span := ui.Span{Text: label, Size: 11, Weight: 560, Color: th.TextMuted.Alpha(0.75)}
		w, h := p.MeasureText(200, span)
		room := float32(0)
		if strings.HasPrefix(st.ID, codeIDPrefix) && !phone { // the copy button is at the corner (codeCopyView)
			room = codeCopyW + 4
		}
		p.RichText(r.X+r.W-w-10-room, r.Y+b.Top+max(0, (b.Height-h)/2), w+1, span)
	}
}

// A rawTemplate is a block put in from the Ekle… menu: Markdown richtext
// has no blocks for, a table and a callout, made as the raw blocks a page
// read from a file has - so they are edited as Markdown and written as it is.
type rawTemplate struct {
	kind, name, sub string
	lines           []string
	caret           int // the line the caret goes to
	glyph           *ui.SVG
}

var (
	iconTable   = solidIcon(cutOut(`<rect x="2.5" y="3.5" width="19" height="17" rx="3"/>`, `<rect x="4.5" y="9" width="4.6" height="4.1" rx=".8" fill="#000" stroke="none"/><rect x="10.7" y="9" width="8.8" height="4.1" rx=".8" fill="#000" stroke="none"/><rect x="4.5" y="14.4" width="4.6" height="4.1" rx=".8" fill="#000" stroke="none"/><rect x="10.7" y="14.4" width="8.8" height="4.1" rx=".8" fill="#000" stroke="none"/>`))
	iconCallout = solidIcon(cutOut(`<rect x="3" y="4" width="18" height="16" rx="3.5"/>`, `<path d="M12 7.6v5.2" stroke-width="2.4"/><circle cx="12" cy="16.2" r="1.4" fill="#000" stroke="none"/>`))
)

// rawTemplates are the raw blocks of the menus, their names and their words in the window's language: the words go
// into the page as they are.
func rawTemplates() []rawTemplate {
	here := "> " + locales.BlocksWriteHere()
	return []rawTemplate{
		{"callout", locales.BlocksNoteBox(), "[!note]", []string{"> [!note] " + locales.BlocksNoteTitle(), here}, 1, iconCallout},
		{"callout", locales.BlocksInfoBox(), "[!info]", []string{"> [!info] " + locales.BlocksInfoTitle(), here}, 1, iconCallout},
		{"callout", locales.BlocksTipBox(), "[!tip]", []string{"> [!tip] " + locales.BlocksTipTitle(), here}, 1, iconCallout},
		{"callout", locales.BlocksWarningBox(), "[!warning]", []string{"> [!warning] " + locales.BlocksWarningTitle(), here}, 1, iconCallout},
	}
}

// insertRaw puts a raw block at start (the empty line the caret is on, or
// under the line it is in), with an empty paragraph after it to write on.
func (a *app) insertRaw(start int, r rawTemplate) (first int) {
	doc := a.pane().doc
	t := doc.Text()
	ps, pe := t.ParagraphRange(min(start, t.Len()))
	at, prefix := ps, ""
	if pe > ps { // a line with text: the block goes under it
		at, prefix = pe, "\n"
	}
	body := strings.Join(r.lines, "\n")
	first = at + utf8.RuneCountInString(prefix)
	doc.Edit(func(ed *richtext.Edit) {
		ed.Replace(at, at, richtext.NewText(prefix+body+"\n"))
		pos := first
		for i, ln := range r.lines {
			ed.FormatParagraphs(pos, pos, func(p *richtext.ParagraphStyle) {
				*p = richtext.ParagraphStyle{CodeBlock: true}
				if i == 0 {
					p.ID = rawIDPrefix + r.kind
				}
			})
			pos += utf8.RuneCountInString(ln) + 1
		}
		ed.FormatParagraphs(pos, pos, func(p *richtext.ParagraphStyle) { *p = richtext.ParagraphStyle{} })
		// the caret in the line asked for, at its end
		c := first
		for i := 0; i < r.caret; i++ {
			c += utf8.RuneCountInString(r.lines[i]) + 1
		}
		c += utf8.RuneCountInString(r.lines[r.caret])
		ed.Select(c, c)
	})
	doc.SetTypingAttributes(richtext.Attributes{})
	return first
}

var calloutKind = regexp.MustCompile(`\[!(\w+)\]`)

// rawKindAt is the kind of the raw block the paragraph at s is in, and the
// text of the block's first line.
func rawKindAt(t richtext.Text, s int) (kind, first string) {
	for s >= 0 {
		st := t.ParagraphStyleAt(s)
		if !st.CodeBlock {
			return "", ""
		}
		if k, ok := strings.CutPrefix(st.ID, rawIDPrefix); ok {
			ps, pe := t.ParagraphRange(s)
			return k, t.Slice(ps, pe).String()
		}
		if strings.HasPrefix(st.ID, codeIDPrefix) || s == 0 {
			return "", ""
		}
		s, _ = t.ParagraphRange(s - 1)
	}
	return "", ""
}

// calloutTint is the color of a callout of the kind the line names.
func calloutTint(line string) (ui.Color, bool) {
	m := calloutKind.FindStringSubmatch(line)
	if m == nil {
		return ui.Color{}, false
	}
	switch strings.ToLower(m[1]) {
	case "warning", "caution", "attention":
		return ui.Hex("#f5a524"), true
	case "danger", "error", "bug", "failure":
		return ui.Hex("#f31260"), true
	case "tip", "success", "check", "done", "hint":
		return ui.Hex("#17c964"), true
	case "question", "help", "faq":
		return ui.Hex("#a855f7"), true
	}
	return calloutNote, true // note, info, abstract, todo, quote, …
}

// calloutNote is the color of a callout of a note, an information and the kinds with no color of their own.
var calloutNote = ui.Hex("#3b82f6")

// codeCopyW is the copy button of a block of code, at its top right corner.
const codeCopyW = 24

// codeCopyView is a copy button at the top right corner of each block of code in view: a click puts the block's
// text on the clipboard as it is, its lines and nothing else.
func (a *app) codeCopyView(c *ui.Context) {
	pn := a.pane()
	if phone || pn.doc == nil || a.noPage() {
		return
	}
	text := pn.doc.Text()
	r := pn.editorR
	cl := ryugo.From(c).Colors
	ui.Overlay(c, func() {
		// the paragraphs the page shows, not every one laid out: each style asked is a read of the text from its
		// start, and on a long page all of them were most of a frame (#312)
		for _, b := range a.shown(pn, r) {
			if b.Start > text.Len() {
				continue
			}
			_, _, para := a.paraOfBox(pn, b)
			st := para.Style
			if !st.CodeBlock || !strings.HasPrefix(st.ID, codeIDPrefix) { // a block's first line holds its language
				continue
			}
			start := b.Start
			btn := ui.Box(c.Key("code-copy:"+strconv.Itoa(start))).Absolute().Left(r.X+r.W-codeCopyW-4).Top(r.Y+b.Top+2).
				Size(codeCopyW, codeCopyW).Radius(rad(6)).AlignItems(ui.Center).Justify(ui.Center).
				Label(locales.BlocksCopyCode()).Role(ui.RoleButton).Cursor(ui.CursorPointer)
			tone := cl.Muted.Alpha(0.55)
			if btn.Hovered() {
				btn.Background(cl.Fill)
				tone = cl.Text2
			}
			btn.Children(func() { ui.Icon(c, iconCopy).Width(14).Height(14).TextColor(tone) })
			if btn.Clicked() {
				a.copyText(codeBlockText(text, start))
				a.say(toastOK, locales.BlocksTheCodeWasCopied())
			}
		}
	})
}

// codeBlockText is the text of the block of code whose first line starts at start: its lines, one after another.
func codeBlockText(text richtext.Text, start int) string {
	var lines []string
	for at := start; at <= text.Len(); {
		if !text.ParagraphStyleAt(at).CodeBlock {
			break
		}
		s, e := text.ParagraphRange(at)
		lines = append(lines, text.Slice(s, e).PlainText())
		if e >= text.Len() {
			break
		}
		at = e + 1
	}
	return strings.Join(lines, "\n")
}
