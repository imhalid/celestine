package main

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/locales"
)

// Kinds of task: a task can be a star, important, a question, in progress or an error, each with its own
// box - its color and its mark - besides the plain one. richtext has one kind of task, checked or not,
// so the kind is the paragraph's ID (taskIDPrefix and its id), which stays with it as it is edited and
// is kept in the page's body; in Markdown it is the character in the box, as Obsidian has them:
// "- [*] ", "- [!] ", "- [?] ", "- [/] ", "- [e] ". A task done is "[x]" in Markdown, whatever its kind;
// in the page it keeps its kind, and unchecked it is that kind again.
//
// The boxes are drawn over richtext's own (drawTasks): every task's, so that each turns the same way.
// Checked, a box turns over on its X axis - its face goes, its back comes, done - and confetti bursts
// from it; unchecked it turns back, without the confetti.

const taskIDPrefix = library.TaskIDPrefix

type taskKind struct {
	id, name string
	md       string // the character in its Markdown box
	color    string
	icon     *ui.SVG // in the menus
}

var taskKinds = []taskKind{
	{"star", "starredTask", "*", "#FACC15", solidIcon(`<path d="m12 3.6 2.6 5.3 5.8.8-4.2 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.2-4.1 5.8-.8Z" stroke="currentColor" stroke-width="1.4"/>`)},
	{"important", "importantTask", "!", "#FB7185", solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/>`, `<path d="M12 7.6v5.4" stroke-width="2.4"/><circle cx="12" cy="16.4" r="1.5" fill="#000" stroke="none"/>`))},
	{"question", "question", "?", "#A78BFA", solidIcon(cutOut(`<path d="M3.5 19.6V8a4 4 0 0 1 4-4h9a4 4 0 0 1 4 4v8a4 4 0 0 1-4 4H4.2a.7.7 0 0 1-.7-.4Z"/>`, `<path d="M9.7 9.7a2.4 2.4 0 1 1 3.4 2.2c-.7.4-1.1.9-1.1 1.6v.3" stroke-width="2.1"/><circle cx="12" cy="16.6" r="1.3" fill="#000" stroke="none"/>`))},
	{"progress", "taskInProgress", "/", "#22D3EE", solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M10 8.3v7.4a.6.6 0 0 0 .9.5l5.6-3.7a.6.6 0 0 0 0-1L10.9 7.8a.6.6 0 0 0-.9.5Z" fill="#000" stroke="none"/>`))},
	{"blocked", "tasks_blocked", "w", "#F59E0B", solidIcon(cutOut(`<rect x="3" y="6.5" width="18" height="11" rx="5.5"/>`, `<path d="M10.2 9.8v4.4M13.8 9.8v4.4" stroke-width="2.2"/>`))},
	{"billable", "tasks_billable", "$", "#4ADE80", solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M14.6 9.4c-.4-.9-1.4-1.4-2.6-1.4-1.5 0-2.6.8-2.6 1.9 0 2.7 5.4 1.3 5.4 4.1 0 1.1-1.2 2-2.8 2-1.2 0-2.3-.6-2.7-1.5M12 6.4v11.2" stroke-width="1.9"/>`))},
	{"error", "failedTask", "e", "#F97316", solidIcon(cutOut(`<path d="M10.3 4.2a2 2 0 0 1 3.4 0l7.6 13.2a2 2 0 0 1-1.7 3H4.4a2 2 0 0 1-1.7-3Z"/>`, `<path d="M12 9.3v4.4" stroke-width="2.3"/><circle cx="12" cy="16.9" r="1.4" fill="#000" stroke="none"/>`))},
	{"canceled", "tasks_canceled", "-", "#94A3B8", solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/>`, `<path d="m8.2 15.8 7.6-7.6" stroke-width="2.4"/>`))},
}

func init() {
	// the kinds are kinds of line too: in the / menu and the block's "turn into", after the plain task
	for i, k := range blockKinds {
		if k.kind != "tasks" {
			continue
		}
		var more []struct{ kind, name, md string }
		for _, tk := range taskKinds {
			more = append(more, struct{ kind, name, md string }{"task:" + tk.id, tk.name, "[" + tk.md + "]"})
			kindIcon["task:"+tk.id] = tk.icon
			formatKinds["task:"+tk.id] = true
		}
		blockKinds = append(blockKinds[:i+1], append(more, blockKinds[i+1:]...)...)
		break
	}
}

// taskKindOf is the kind of the task of style st, or false for a plain task, or for a paragraph not a task.
func taskKindOf(st richtext.ParagraphStyle) (taskKind, bool) {
	if st.List != richtext.Tasks {
		return taskKind{}, false
	}
	id, ok := strings.CutPrefix(st.ID, taskIDPrefix)
	if !ok {
		return taskKind{}, false
	}
	for _, k := range taskKinds {
		if k.id == id {
			return k, true
		}
	}
	return taskKind{}, false
}

// taskKindByID is the kind of id, or false.
func taskKindByID(id string) (taskKind, bool) {
	for _, k := range taskKinds {
		if k.id == id {
			return k, true
		}
	}
	return taskKind{}, false
}

// taskKindByMD is the kind whose Markdown box has character c, or false.
func taskKindByMD(c string) (taskKind, bool) {
	for _, k := range taskKinds {
		if k.md == c {
			return k, true
		}
	}
	return taskKind{}, false
}

// setTaskKind gives the task holding rune at the kind id; "" makes it a plain task.
func (a *app) setTaskKind(at int, id string) {
	t := a.pane().doc.Text()
	s, _ := t.ParagraphRange(at)
	a.pane().doc.Edit(func(ed *richtext.Edit) {
		ed.FormatParagraphs(s, s, func(p *richtext.ParagraphStyle) {
			p.List, p.ID = richtext.Tasks, ""
			if id != "" {
				p.ID = taskIDPrefix + id
			}
		})
	})
}

// ---- Markdown ----

// A kind of task is written as the character in its box, and read from it, by the library
// (library.TaskKindMarks, mdpage.go); TestTaskKindMarksAgree holds taskKinds to it.

// paraStarts is where t's paragraphs start, first first (starts, in markdown.go, has them last first).
func paraStarts(t richtext.Text) []int {
	var out []int
	for at := range t.Paragraphs() {
		out = append(out, at)
	}
	return out
}

// ---- drawn ----

const (
	taskFlip     = 520 * time.Millisecond
	taskConfetti = 800 * time.Millisecond
	taskStrike   = 420 * time.Millisecond // the line drawn through a task done, left to right (#494)
)

// taskFx is what the boxes remember between frames: the state each task was last seen in, to know
// when one is checked, and what turns and flies.
type taskFx struct {
	doc   *richtext.Document
	n     int          // the text's length when they were seen: a check changes no text
	seen  map[int]bool // checked, by the paragraph's start
	flips map[int]taskTurn
	bits  []confettiBit
	// striking are the tasks just checked whose line is being drawn through them, by paragraph (from 0); struck holds
	// those whose sweep finished so drawStrike keeps painting the full line without ever bumping SpansVersion (which
	// would invalidate the whole document's layout cache and break partial redraw).
	strikeDoc  *richtext.Document
	strikeN    int
	strikeVer  uint64
	strikeSeen map[int]bool
	striking   map[int]time.Time
	struck     map[int]bool
	pick       taskPick // the picker of a task's status (taskstyle.go)
}

type taskTurn struct {
	t0      time.Time
	checked bool // what it turns to
	color   ui.Color
	burst   bool // its confetti has gone
}

type confettiBit struct {
	x, y, vx, vy, rot, vr, w, h float64 // in the window, DIPs
	color                       ui.Color
	t0                          time.Time
	shape                       int // a strip of paper, a star, or a round glint (burstOf)
}

// taskBoxAt is where the box of the task at paragraph box b is, in the editor's element, as richtext
// draws it (paintMarker); false for a heading's task, whose font is another, or out of view.
func (a *app) taskBoxAt(pn *paneState, b richtext.ParagraphBox, st richtext.ParagraphStyle) (ui.Rect, bool) {
	if st.Heading > 0 || a.theme == nil {
		return ui.Rect{}, false
	}
	s, e, para := a.paraOfBox(pn, b) // from the text's table, not read from its start (#314)
	cb, ok := locateIn(pn.doc, b.Start, b, s, e, para, pn.editorR.W, a.font, a.theme)
	if !ok {
		return ui.Rect{}, false
	}
	size := a.font.Size
	if a.markedTask(pn, b.Index, st) { // a bullet or a number before it: the box at the end of the room (listmarks.go)
		return markedTaskBox(cb.full.X, cb.full, size), true
	}
	indent := size * a.theme.Indent
	box := size * 0.95
	x := cb.full.X - indent + (indent-box)/2 - indent*0.1
	y := cb.full.Y + (cb.full.H-box)/2
	return ui.Rect{X: x, Y: y, W: box, H: box}, true
}

// trackTasks detects checkbox toggles before EditorBase builds so strikeSpans can suppress richtext's built-in
// strikethrough on that single changed paragraph without ever bumping SpansVersion for the whole document.
func (a *app) trackTasks(pn *paneState, now time.Time) {
	if pn == nil || pn.doc == nil {
		return
	}
	fx := &a.tasks
	ver := pn.doc.Version()
	if fx.strikeDoc == pn.doc && fx.strikeVer == ver {
		return
	}
	text := pn.doc.Text()
	n := text.Len()
	same := fx.strikeDoc == pn.doc && fx.strikeN == n && fx.strikeSeen != nil
	pt := a.paraTableOf(pn, text)
	if !same {
		fx.strikeDoc, fx.strikeN = pn.doc, n
		clear(fx.striking)
		clear(fx.struck)
		if fx.strikeSeen == nil {
			fx.strikeSeen = map[int]bool{}
		} else {
			clear(fx.strikeSeen)
		}
		for i, para := range pt.paras {
			if para.Style.List == richtext.Tasks {
				fx.strikeSeen[i] = para.Style.Checked
			}
		}
		fx.strikeVer = ver
		return
	}
	for i, para := range pt.paras {
		if para.Style.List != richtext.Tasks {
			continue
		}
		was, had := fx.strikeSeen[i]
		if had && was != para.Style.Checked {
			if para.Style.Checked {
				if fx.striking == nil {
					fx.striking = map[int]time.Time{}
				}
				fx.striking[i] = now
				delete(fx.struck, i)
			} else {
				delete(fx.striking, i)
				delete(fx.struck, i)
			}
		}
		fx.strikeSeen[i] = para.Style.Checked
	}
	fx.strikeVer = ver
}

// drawTasks draws every task's box in view where richtext's would be (it paints none: ownMarker), turning those just
// checked or unchecked.
func (a *app) drawTasks(pn *paneState, p *ui.Painter, r ui.Rect) {
	fx := &a.tasks
	text := pn.doc.Text()
	now := p.Now()
	same := fx.doc == pn.doc && fx.n == text.Len()
	if !same || fx.seen == nil {
		fx.doc, fx.n, fx.seen, fx.flips = pn.doc, text.Len(), map[int]bool{}, map[int]taskTurn{}
	}
	busy, moving := false, false
	for _, b := range a.shown(pn, r) {
		if b.Start > text.Len() {
			continue
		}
		_, _, para := a.paraOfBox(pn, b) // from the text's table, not read from its start (#312)
		st := para.Style
		if st.List != richtext.Tasks {
			continue
		}
		box, ok := a.taskBoxAt(pn, b, st)
		if !ok {
			continue
		}
		box.X, box.Y = box.X+r.X, box.Y+r.Y
		s, e, _ := a.paraOfBox(pn, b)
		face := a.faceOf(st, paraLine(text, s, e))
		color := face.color
		if was, ok := fx.seen[b.Start]; ok && same && was != st.Checked {
			fx.flips[b.Start] = taskTurn{t0: now, checked: st.Checked, color: color}
			if st.Checked {
				// the confetti with the click, not half a turn after it, which felt late (#494)
				fx.flips[b.Start] = taskTurn{t0: now, checked: true, color: color, burst: true}
				if !a.settings.TaskNoFX {
					a.burstConfetti(float64(box.X+box.W/2), float64(box.Y+box.H/2), face, now)
				}
			}
		}
		if t0, ok := fx.striking[b.Index]; ok {
			if k := float32(now.Sub(t0)) / float32(taskStrike); k < 1 && st.Checked {
				busy = true
				a.drawStrike(pn, p, r, b, k)
			} else if st.Checked {
				delete(fx.striking, b.Index)
				if fx.struck == nil {
					fx.struck = map[int]bool{}
				}
				fx.struck[b.Index] = true
				a.drawStrike(pn, p, r, b, 1)
			} else {
				delete(fx.striking, b.Index)
				delete(fx.struck, b.Index)
			}
		} else if fx.struck[b.Index] && st.Checked {
			a.drawStrike(pn, p, r, b, 1)
		}
		fx.seen[b.Start] = st.Checked
		if tint := face.spec().tint; !a.settings.TaskNoTint && !st.Checked && tint.A > 0 { // the row in its status's color, fading (#597)
			rowTint(p, box, r.X+r.W, tint)
		}
		back := st.Checked // what shows: its back (checked) or its face
		sy, grow := float32(1), float32(0)
		if turn, ok := fx.flips[b.Start]; ok {
			k := float64(now.Sub(turn.t0)) / float64(taskFlip)
			if k >= 1 {
				delete(fx.flips, b.Start)
			} else {
				busy = true
				e := easeInOut(k)
				ang := e * math.Pi
				sy = f32(math.Abs(math.Cos(ang)))
				grow = f32(math.Sin(ang)) * 0.22
				first := ang < math.Pi/2 // the side it turns from
				back = first != turn.checked
			}
		}
		// Keep box at its constant size and apply the flip's grow/squash via Transform so every path and clip mask
		// inside drawShell/drawGlyph stays cached across animation frames.
		drawBox := func() {
			if back {
				a.drawFaceBack(p, box, face, now)
			} else {
				a.drawFace(p, box, face, now)
				if face.id == "" || face.id == "blocked" {
					drawTaskPart(p, box, a.subtasksOf(pn).count[b.Index], color) // as far as its subtasks are done (subtasks.go)
				}
			}
		}
		if grow != 0 || sy < 0.999 {
			cx, cy := box.X+box.W/2, box.Y+box.H/2
			p.Transform(ui.Scaling(1+grow, (1+grow)*max(sy, 0.04)), cx, cy, drawBox)
		} else {
			drawBox()
		}
		if !back && face.id != "" && face.id != "canceled" && a.faceClock(now) >= 0 {
			moving = true
		}
	}
	if moving { // the ambient motions: a slow pace is enough for them
		p.AnimationFrameRate(30)
	}
	if busy || len(fx.bits) > 0 {
		p.AnimationFrame()
	}
}

// drawStrike draws the line through the task of paragraph box b as far as k (0 to 1) of its lines' length, from the
// left, in the muted color of a task done; r is the editor's box.
func (a *app) drawStrike(pn *paneState, p *ui.Painter, r ui.Rect, b richtext.ParagraphBox, k float32) {
	s, e, para := a.paraOfBox(pn, b)
	if e-s > maxCaretParagraph {
		return
	}
	l, left := longMemo.layout(pn.doc, s, e-s, para, pn.editorR.W, a.font, a.theme)
	lines := l.Lines()
	total := float32(0)
	for _, ln := range lines {
		total += ln.Rect.W
	}
	reach := total * f32(easeInOut(float64(k)))
	thick := max(1, a.font.Size/14)
	for _, ln := range lines {
		if reach <= 0 {
			break
		}
		w := min(ln.Rect.W, reach)
		reach -= ln.Rect.W
		y := r.Y + b.Top + ln.Baseline - ln.Ascent*0.32 // through the middle of the small letters
		p.Fill(ui.Rect{X: r.X + left + ln.Rect.X, Y: y - thick/2, W: w, H: thick}, a.theme.Muted, thick/2)
	}
}

// strikeSpans suppresses richtext's built-in strikethrough for a checked task whose animated strike is drawn by
// drawStrike (both while sweeping and after finishing until the paragraph changes).
func (a *app) strikeSpans(p int, st richtext.ParagraphStyle, spans []ui.Span) ([]ui.Span, bool) {
	_, striking := a.tasks.striking[p]
	if (!striking && !a.tasks.struck[p]) || !st.Checked || a.theme == nil {
		return spans, false
	}
	ink := a.theme.Muted
	for i := range spans {
		spans[i].Strikethrough = false
		spans[i].Color = ink
	}
	return spans, true
}

func easeInOut(k float64) float64 {
	k = clamp01(k)
	return k * k * (3 - 2*k)
}

// burstConfetti throws confetti up from x, y (the window's), in the task's color and others.
func (a *app) burstConfetti(x, y float64, face taskFace, now time.Time) {
	colors, shape := burstOf(face) // each status its own bits and colors (#597)
	r := splitmix(uint64(now.UnixNano()))
	// a small burst, close to the box: a few bits that rise a little and fall, not a shower over the window (#494)
	for i := 0; i < 26; i++ {
		ang := -math.Pi/2 + r.in(-1.0, 1.0)
		sp := r.in(150, 330)
		a.tasks.bits = append(a.tasks.bits, confettiBit{
			x: x, y: y, vx: math.Cos(ang) * sp, vy: math.Sin(ang) * sp,
			rot: r.in(0, math.Pi), vr: r.in(-8, 8), w: r.in(4, 7), h: r.in(2.5, 4),
			color: colors[i%len(colors)], t0: now, shape: shape,
		})
	}
}

// drawConfetti draws the confetti in the air, over the window, and lets it fall.
func (a *app) drawConfetti(p *ui.Painter) {
	fx := &a.tasks
	if len(fx.bits) == 0 {
		return
	}
	if stillNow() { // reduced motion: no confetti
		fx.bits = fx.bits[:0]
		return
	}
	now := p.Now()
	keep := fx.bits[:0]
	for _, b := range fx.bits {
		t := now.Sub(b.t0).Seconds()
		life := taskConfetti.Seconds()
		if t >= life {
			continue
		}
		keep = append(keep, b)
		// thrown, slowed by the air, falling
		drag := 2.2
		k := (1 - math.Exp(-drag*t)) / drag
		x := b.x + b.vx*k
		y := b.y + b.vy*k + 0.5*820*t*t*0.55
		alpha := 1 - smooth(0.65, 1, t/life)
		spin := math.Abs(math.Cos(b.rot + b.vr*t)) // it turns as it falls: seen edge on, it narrows
		w, h := f32(b.w*(0.45+0.55*spin)), f32(b.h)
		col := b.color.Alpha(f32(alpha))
		switch b.shape {
		case 1: // a star (fixed base size + Transform scale so all bits share one cached glyph mask)
			const base = 10
			sc := f32(b.w) * 1.6 / base
			p.Transform(ui.Scaling(sc, sc), f32(x), f32(y), func() {
				drawGlyph(p, &glyphSpark, ui.Rect{X: f32(x) - base/2, Y: f32(y) - base/2, W: base, H: base}, paint{from: col})
			})
		case 2: // a glint
			d := f32(b.h) * 1.3
			p.Fill(ui.Rect{X: f32(x) - d/2, Y: f32(y) - d/2, W: d, H: d}, col, d/2)
		default:
			p.Fill(ui.Rect{X: f32(x) - w/2, Y: f32(y) - h/2, W: w, H: h}, col, 1)
		}
	}
	fx.bits = keep
	if len(keep) > 0 { // until the last bit has fallen
		p.AnimationFrame()
	}
}

// taskBoxHits puts a target over each task's box in view, over the window: richtext's editor takes the
// secondary button for its own menu (cut, copy, paste), so a right click on a box would never reach us.
// A click on one ticks the task, as the editor would; a right click opens the menu of its kinds.
func (a *app) taskBoxHits(c *ui.Context) {
	pn := a.pane()
	if pn.doc == nil || a.noPage() || pn.editorR.W == 0 || a.modal() || pn.grip.dragging {
		return
	}
	r := pn.editorR
	top, bottom := r.Y, r.Y+r.H // only where the page shows
	if pn.scrollR.H > 0 {
		top, bottom = max(top, pn.scrollR.Y+pn.barInset), min(bottom, pn.scrollR.Y+pn.scrollR.H)
	}
	text := pn.doc.Text()
	ui.Overlay(c, func() {
		for _, b := range a.shown(pn, r) {
			if b.Start > text.Len() {
				continue
			}
			_, _, para := a.paraOfBox(pn, b)
			st := para.Style
			if st.List != richtext.Tasks {
				continue
			}
			box, ok := a.taskBoxAt(pn, b, st)
			if !ok {
				continue
			}
			box.X, box.Y = box.X+r.X-3, box.Y+r.Y-3
			box.W, box.H = box.W+6, box.H+6
			if box.Y < top || box.Y+box.H > bottom {
				continue
			}
			at := b.Start
			hit := ui.Box(c.Key("taskbox:"+strconv.Itoa(at))).Absolute().Left(box.X).Top(box.Y).Size(box.W, box.H).
				Cursor(ui.CursorPointer).Role(ui.RoleCheckBox).Label(locales.CommonTask())
			if a.pageLocked(pn.page) { // a past day (#622): its tasks stay as they were
				if hit.Clicked() || hit.RightClicked() {
					a.sayLocked()
				}
				continue
			}
			if hit.Clicked() {
				if hit.ClickModifiers()&ui.Alt != 0 { // ⌥-click: the picker of its status (#597)
					b := hit.LayoutBounds()
					a.tasks.pick = taskPick{open: true, at: at, x: b.X, y: b.Y + b.H + 4, pn: pn}
				} else {
					pn.doc.ToggleChecked(at)
				}
			}
			if x, y, ok := rightClick(hit); ok {
				a.taskKindMenu(at, x, y)
			}
		}
	})
}

// taskKindItems are the lines of a task's kind menu at paragraph start at, the current kind ticked.
func (a *app) taskKindItems(at int) []menuItem {
	cur, _ := taskKindOf(a.pane().doc.Text().ParagraphStyleAt(at))
	dark := darkBg(a.pageBg) // each kind as its box looks (#612)
	items := []menuItem{{title: "common_task", glyph: faceIcon(taskFace{slot: -1}, dark), colored: true, hint: tick(cur.id == ""), run: func() { a.setTaskKind(at, "") }}}
	for _, k := range taskKinds {
		id := k.id
		items = append(items, menuItem{title: k.name, glyph: faceIcon(taskFace{id: id, slot: -1}, dark), colored: true, hint: tick(cur.id == id), run: func() { a.setTaskKind(at, id) }})
	}
	return items
}

// taskKindMenu is the menu of the kinds a task can be, at x, y in the window: the one it is, ticked.
func (a *app) taskKindMenu(at int, x, y float32) {
	a.showContext(x, y, a.taskKindItems(at))
}
