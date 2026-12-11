package main

import (
	"hash/fnv"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/internal/library"
)

// A table and a callout are raw blocks in the page's text (markdown.go): their Markdown's lines, kept as lines of code,
// so that they are written back as they were read. They are drawn as what they say while the caret is elsewhere: the
// editor's spans of their lines are given no color (rawSpans), the lines keep their places and their heights, and the
// table's cells or the callout's title and words are drawn over the same lines (drawRawBlocks). A click on one, or the
// arrows going into it, puts the caret in its lines, and they show as Markdown to be edited; the caret going out draws
// it again. Nothing of the text changes either way: the page is written as it was read.

// rawDrawn are the kinds of raw block drawn as what they say; the others (HTML, math, a footnote) show as Markdown.
var rawDrawn = map[string]bool{"table": true, "callout": true}

// rawBlockAt is a raw block of the page's text: its first and last paragraphs (from 0), the runes from its first's
// start to its last's end, and its kind.
type rawBlockAt struct {
	first, last int
	start, end  int
	kind        string
}

// rawBlocks are the raw blocks of a text, read once for each version of it: of holds, for each paragraph, the index
// of its block in blocks, or -1.
type rawBlocks struct {
	text   richtext.Text
	of     []int
	blocks []rawBlockAt
}

// rawState is a pane's raw blocks and those of them shown as Markdown this frame, by their index in blocks.
type rawState struct {
	raws rawBlocks
	open []int
	key  int // open's, for the editor's SpansVersion
}

// rawBlocksOf are the raw blocks of the pane's text.
func (a *app) rawBlocksOf(pn *paneState) *rawBlocks {
	t := pn.doc.Text()
	rb := &pn.raw.raws
	if rb.of != nil && rb.text.Same(t) {
		return rb
	}
	pt := a.paraTableOf(pn, t)
	rb.text, rb.of, rb.blocks = t, rb.of[:0], rb.blocks[:0]
	cur := -1
	for i, para := range pt.paras {
		st := para.Style
		kind, starts := strings.CutPrefix(st.ID, rawIDPrefix)
		switch {
		case st.CodeBlock && starts:
			rb.blocks = append(rb.blocks, rawBlockAt{first: i, last: i, start: pt.start[i], kind: kind})
			cur = len(rb.blocks) - 1
		case st.CodeBlock && cur >= 0 && !strings.HasPrefix(st.ID, codeIDPrefix):
			rb.blocks[cur].last = i
		default:
			cur = -1
		}
		rb.of = append(rb.of, cur)
		if cur >= 0 {
			rb.blocks[cur].end = pt.start[i] + paraLen(para)
		}
	}
	return rb
}

// rawOpenNow are the raw blocks of the pane's text shown as Markdown: those the selection touches, the one the match
// find is looking at is in, all of them while a block is dragged, and none that is not drawn otherwise.
func (a *app) rawOpenNow(pn *paneState) []int {
	rb := a.rawBlocksOf(pn)
	if len(rb.blocks) == 0 {
		return nil
	}
	lo, hi := pn.doc.Selection()
	if lo > hi {
		lo, hi = hi, lo
	}
	var open []int
	for i, b := range rb.blocks {
		in := b.start <= hi && lo <= b.end
		if f := &pn.find; f.open && f.cur >= 0 && f.cur < len(f.matches) {
			m := f.matches[f.cur]
			in = in || b.start < m[1] && m[0] <= b.end
		}
		if in || !rawDrawn[b.kind] || pn.grip.dragging {
			open = append(open, i)
		}
	}
	return open
}

// rawKeyOf is a number for the blocks open: another when they change.
func rawKeyOf(open []int, n int) int {
	h := fnv.New32a()
	for _, i := range open {
		h.Write([]byte{byte(i), byte(i >> 8), byte(i >> 16), ','})
	}
	return int(h.Sum32()>>1) + n
}

// rawSettle works out the blocks open before the editor is built, for its spans.
func (a *app) rawSettle(pn *paneState) {
	pn.raw.open = a.rawOpenNow(pn)
	pn.raw.key = rawKeyOf(pn.raw.open, len(pn.raw.raws.blocks))
}

// rawRecheck works them out again after the editor took its events: a click or a key that moved the caret into a block
// or out of one shows it so in the next frame, which is asked for at once rather than left to the next thing to come.
func (a *app) rawRecheck(c *ui.Context, pn *paneState) {
	if open := a.rawOpenNow(pn); !slices.Equal(open, pn.raw.open) {
		c.Invalidate()
	}
}

// rawShut reports whether paragraph p (from 0) is a line of a raw block drawn as what it says this frame, and the block.
func (a *app) rawShut(pn *paneState, p int) (rawBlockAt, bool) {
	rb := &pn.raw.raws
	if p < 0 || p >= len(rb.of) || rb.of[p] < 0 || !rb.text.Same(pn.doc.Text()) {
		return rawBlockAt{}, false
	}
	i := rb.of[p]
	if _, open := slices.BinarySearch(pn.raw.open, i); open {
		return rawBlockAt{}, false
	}
	return rb.blocks[i], true
}

// rawSpans are a shut block's line's spans: there, laid out as ever, but given no color.
func rawSpans(spans []ui.Span) []ui.Span {
	for i := range spans {
		spans[i].Color = rawHidden
	}
	return spans
}

// rawHidden is the color of a shut block's Markdown: as near none as a color is, since a span's color of no alpha at
// all is no color set, and its words would be drawn in the text's.
var rawHidden = ui.Color{A: 1}

// drawRawBlocks draws the shut raw blocks in view over their lines.
func (a *app) drawRawBlocks(pn *paneState, p *ui.Painter, r ui.Rect) {
	if len(pn.raw.raws.blocks) == 0 {
		return
	}
	boxes := map[int]richtext.ParagraphBox{}
	var shown []int
	for _, b := range a.shown(pn, r) {
		if blk, ok := a.rawShut(pn, b.Index); ok {
			boxes[b.Index] = b
			if len(shown) == 0 || shown[len(shown)-1] != blk.first {
				shown = append(shown, blk.first)
			}
		}
	}
	pt := a.paraTableOf(pn, pn.doc.Text())
	for _, first := range shown {
		blk, _ := a.rawShut(pn, first)
		var lines []string
		var rows []richtext.ParagraphBox
		whole := true
		for i := blk.first; i <= blk.last && i < len(pt.paras); i++ {
			b, ok := boxes[i]
			if !ok {
				whole = false // a block cut by the edge of what is laid out: far out of view, not drawn
				break
			}
			var line strings.Builder
			for _, run := range pt.paras[i].Runs {
				line.WriteString(run.Text)
			}
			lines, rows = append(lines, line.String()), append(rows, b)
		}
		if !whole {
			continue
		}
		switch blk.kind {
		case "table":
			a.drawTable(p, r, lines, rows)
		case "callout":
			a.drawCallout(p, r, lines, rows)
		}
	}
}

// rawInk is the color of a drawn block's words, and of its lines.
func (a *app) rawInk(p *ui.Painter) (ink, rule ui.Color) {
	if a.onWave() {
		return crossInk, ui.RGBA(255, 255, 255, 0.1)
	}
	t := p.Theme()
	return a.theme.Text, t.Border
}

// plainCell is the words of a cell or a callout's line with the marks of Markdown's emphasis and code taken out.
func plainCell(s string) string {
	return strings.NewReplacer("**", "", "__", "", "`", "", "~~", "").Replace(s)
}

// drawTable draws a table over its lines, each row in its line's box: the head over its line and the delimiter's,
// a rule under it, hairlines between the rows and the columns, each cell set as its column's delimiter says.
func (a *app) drawTable(p *ui.Painter, r ui.Rect, lines []string, rows []richtext.ParagraphBox) {
	if len(lines) < 2 {
		return
	}
	ink, rule := a.rawInk(p)
	em := a.font.Size
	size := em * 0.92
	pad := em * 0.7 // the block's room inside, at its sides (richtext's CodeBlockPadding)
	cellPad := em * 0.6
	head := library.TableCells(lines[0])
	aligns := library.TableAligns(lines[1])
	cells := make([][]string, len(lines))
	cells[0] = head
	for i := 2; i < len(lines); i++ {
		cells[i] = library.TableCells(lines[i])
	}
	n := len(head)
	span := func(s string, bold bool, c ui.Color) ui.Span {
		w := 400
		if bold {
			w = 650
		}
		return ui.Span{Text: plainCell(s), Font: a.font.Family, Size: size, Weight: w, Color: c}
	}
	// the columns' widths: what their widest cells need, the room left shared among them, or what they need cut down
	// to the room in the same measure
	want := make([]float32, n)
	for i, row := range cells {
		for c := 0; c < n && c < len(row); c++ {
			w, _ := p.MeasureText(10000, span(row[c], i == 0, ink))
			want[c] = max(want[c], w+2*cellPad)
		}
	}
	room := r.W - 2*pad
	var sum float32
	for _, w := range want {
		sum += w
	}
	if sum <= 0 {
		return
	}
	widths := make([]float32, n)
	for c := range want {
		widths[c] = want[c] * room / sum
		if sum < room { // room to spare: each column what it needs, and the spare spread evenly
			widths[c] = want[c] + (room-sum)/float32(n)
		}
	}
	top := r.Y + rows[0].Top
	bottom := r.Y + rows[len(rows)-1].Top + rows[len(rows)-1].Height
	x := r.X + pad
	for c := 1; c < n; c++ { // the hairlines between the columns
		x += widths[c-1]
		p.Fill(ui.Rect{X: x, Y: top - em*0.25, W: 1, H: bottom - top + em*0.5}, rule, 0)
	}
	row := func(i int, y0, y1 float32, bold bool) {
		x := r.X + pad
		for c := 0; c < n; c++ {
			text := ""
			if c < len(cells[i]) {
				text = cells[i][c]
			}
			sp := span(text, bold, ink)
			w, h := p.MeasureText(10000, sp)
			cw := widths[c] - 2*cellPad
			tx := x + cellPad
			if c < len(aligns) && w < cw {
				switch aligns[c] {
				case library.AlignCenter:
					tx += (cw - w) / 2
				case library.AlignEnd:
					tx += cw - w
				}
			}
			cell := ui.Rect{X: x + cellPad, Y: y0, W: max(0, cw), H: y1 - y0}
			p.Clip(cell, 0, func() { p.RichText(tx, y0+(y1-y0-h)/2, w+1, sp) })
			x += widths[c]
		}
	}
	// the head, over its line and the delimiter's, and the rule under it
	h0, h1 := r.Y+rows[0].Top, r.Y+rows[1].Top+rows[1].Height
	row(0, h0, h1, true)
	headRule := ink.Alpha(0.38)
	if !a.onWave() {
		headRule = a.theme.Text.Alpha(0.25)
	}
	p.Fill(ui.Rect{X: r.X + pad, Y: h1 - 0.5, W: room, H: 1}, headRule, 0)
	for i := 2; i < len(rows); i++ {
		y0 := r.Y + rows[i].Top
		if i > 2 {
			p.Fill(ui.Rect{X: r.X + pad, Y: y0 - 0.5, W: room, H: 1}, rule, 0)
		}
		row(i, y0, y0+rows[i].Height, false)
	}
}

// drawCallout draws a callout over its lines: its title in its kind's color and bold, on its first line, and each of
// its other lines' words in the text's own type.
func (a *app) drawCallout(p *ui.Painter, r ui.Rect, lines []string, rows []richtext.ParagraphBox) {
	ink, _ := a.rawInk(p)
	em := a.font.Size
	pad := em * 0.7
	tint, _ := calloutTint(lines[0])
	if tint == calloutNote && a.onWave() {
		tint = xmbCalloutNote
	}
	quoteless := func(s string) string {
		s = strings.TrimLeft(s, " ")
		s = strings.TrimPrefix(s, ">")
		return strings.TrimPrefix(s, " ")
	}
	head := quoteless(lines[0])
	kind := ""
	if m := calloutKind.FindStringSubmatchIndex(head); m != nil {
		kind = head[m[2]:m[3]]
		head = strings.TrimLeft(strings.TrimSpace(head[m[1]:]), "+-")
	}
	title := strings.TrimSpace(head)
	if title == "" { // no title of its own: its kind's name, as Obsidian shows it
		rs := []rune(strings.ToLower(kind))
		if len(rs) > 0 {
			rs[0] = unicode.ToUpper(rs[0])
		}
		title = string(rs)
	}
	text := func(s string, b richtext.ParagraphBox, sp ui.Span, x float32) {
		sp.Text = plainCell(s)
		w := r.W - (x - r.X) - pad
		_, h := p.MeasureText(w, sp)
		y := r.Y + b.Top + max(0, (b.Height-h)/2)
		p.Clip(ui.Rect{X: r.X, Y: r.Y + b.Top, W: r.W, H: b.Height}, 0, func() { p.RichText(x, y, w, sp) })
	}
	x := r.X + pad + 2
	dot := em * 0.42 // a round mark of its color before the title, as a lamp of its kind
	b0 := rows[0]
	p.Fill(ui.Rect{X: x, Y: r.Y + b0.Top + (b0.Height-dot)/2, W: dot, H: dot}, tint, dot/2)
	text(title, b0, ui.Span{Font: a.font.Family, Size: em, Weight: 700, Color: tint}, x+dot+em*0.45)
	for i := 1; i < len(lines); i++ {
		// in the size of the code its line is laid out in, so that its words take no more lines than its Markdown
		text(quoteless(lines[i]), rows[i], ui.Span{Font: a.font.Family, Size: em * 0.92, Weight: a.font.Weight, Color: ink.Alpha(0.92)}, x)
	}
}

// matchShut reports whether the match m of find is in a block drawn as what it says, where its place is not drawn.
func (a *app) matchShut(pn *paneState, m [2]int) bool {
	rb := &pn.raw.raws
	if !rb.text.Same(pn.doc.Text()) {
		return false
	}
	i := sort.Search(len(rb.blocks), func(i int) bool { return rb.blocks[i].end >= m[0] })
	if i >= len(rb.blocks) || rb.blocks[i].start > m[0] {
		return false
	}
	_, open := slices.BinarySearch(pn.raw.open, i)
	return !open
}
