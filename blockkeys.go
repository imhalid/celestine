package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
)

// A block moves by the keys as it does by its grip (#698): ⌘⇧↑ or ⌘⇧↓ lifts the block the caret is in, faded in the
// accent with its shimmer, and a room opens where it would go, its preview in it; ↑ and ↓ take that room a paragraph
// on, ⌘⇧↑ and ⌘⇧↓ too, Return lets the block go there and Escape puts it back where it was. Any other key lets it
// go where it is aimed, and goes on to the text.

// blockSlot is a place a block lifted by the keys can go: before the paragraph at at, whose index is idx, or at the
// end of the text (idx -1); at -1 is the block's own place.
type blockSlot struct{ at, idx int }

// blockKey lifts the block the caret is in, aimed a paragraph up (dir -1) or down, or aims the block lifted on; it
// reports whether it took the key. The lifting itself is done in the next frame, where the block is laid out
// (gripView, liftBlock).
func (a *app) blockKey(dir int) bool {
	pn := a.pane()
	if phone || pn.doc == nil || a.noPage() || a.pageLocked(pn.page) {
		return false
	}
	g := &pn.grip
	switch {
	case g.keyed:
		a.stepBlock(pn, dir)
	case g.dragging: // the pointer has it
		return false
	default:
		_, caret := pn.doc.Selection()
		s, _ := blockRange(pn.doc.Text(), caret)
		g.keyPara, g.keyLift = s, dir
	}
	if a.invalidate != nil {
		a.invalidate()
	}
	return true
}

// liftBlock lifts the block at the grip's paragraph by the keys, as dragGrip does by the pointer, and aims it a
// paragraph in the way asked (keyLift).
func (a *app) liftBlock(c *ui.Context, pn *paneState) {
	g := &pn.grip
	dir := g.keyLift
	g.keyLift, g.para = 0, g.keyPara
	t := pn.doc.Text()
	s, e := blockRange(t, g.para)
	first := t.Slice(0, s).ParagraphCount() - 1
	g.dragging, g.keyed, g.from, g.to, g.toIdx, g.rooms = true, true, [2]int{s, e}, -1, -1, map[int]float32{}
	g.paras = [2]int{first, first + t.Slice(s, e).ParagraphCount() - 1}
	g.lays, g.ink, g.text = map[int]blockLay{}, c.Theme().Accent, c.Theme().Text
	g.blockH = a.blockHeight(s, e)
	a.notePreview(s, e)
	g.roomH = max(previewH+2*previewGap, g.blockH)
	_, caret := pn.doc.Selection()
	g.keyOff = max(0, min(caret-s, e-s))
	// every paragraph outside the block is a place it can go before, as under the pointer (aimBlock); the one right
	// after it is its own place, and the end of the text one more
	g.keySlots, g.keyHome = g.keySlots[:0], 0
	pos, idx := 0, 0
	for {
		ps, pe := t.ParagraphRange(pos)
		switch {
		case ps == s:
			g.keyHome = len(g.keySlots)
			g.keySlots = append(g.keySlots, blockSlot{at: -1, idx: -1})
		case (ps < s || ps > e) && ps != e+1:
			g.keySlots = append(g.keySlots, blockSlot{at: ps, idx: idx})
		}
		idx++
		if pe >= t.Len() {
			break
		}
		pos = pe + 1
	}
	if e < t.Len() {
		g.keySlots = append(g.keySlots, blockSlot{at: t.Len() + 1, idx: -1})
	}
	g.keySlot = g.keyHome
	// its card comes up over its own place, and glides from there to where it is aimed (keyedCard, #706)
	g.keyFresh = true
	for _, b := range pn.boxes {
		if b.Start == s {
			g.keyY = b.Top
			break
		}
	}
	a.stepBlock(pn, dir)
}

// stepBlock aims the block lifted by the keys a place on, up for a negative dir, and brings that place into view.
func (a *app) stepBlock(pn *paneState, dir int) {
	g := &pn.grip
	to := max(0, min(len(g.keySlots)-1, g.keySlot+dir))
	if to == g.keySlot {
		a.sound(cross.CueLimit)
		return
	}
	g.keySlot = to
	a.sound(cross.CueMove)
	sl := g.keySlots[to]
	g.to, g.toIdx = sl.at, sl.idx
	if sl.at < 0 {
		g.to, g.toIdx = -1, -1
	}
	y := float32(-1) // where it goes, in the editor
	for _, b := range pn.boxes {
		if b.Index == sl.idx {
			y = b.Top
		}
	}
	if sl.idx < 0 && sl.at >= 0 { // the end of the text: below its last paragraph
		if n := len(pn.boxes); n > 0 {
			last := pn.boxes[n-1]
			g.toY = last.Top + last.Height + previewGap
			y = g.toY
		}
	}
	if y < 0 || pn.scrollR.H <= 0 { // out of what is laid out: the page goes to it in the frames to come
		return
	}
	wy := pn.editorR.Y + y // in the window
	top, bottom := pn.scrollR.Y+pn.barInset+48, pn.scrollR.Y+pn.scrollR.H-48
	switch {
	case wy < top:
		pn.pageScroll.Y = max(0, pn.pageScroll.Y-(top-wy))
	case wy+g.roomH > bottom:
		pn.pageScroll.Y = min(pn.pageScroll.MaxY, pn.pageScroll.Y+(wy+g.roomH-bottom))
	}
}

// dropKeyed lets the block lifted by the keys go where they aimed it, the caret where it was in it.
func (a *app) dropKeyed(pn *paneState) {
	g := &pn.grip
	if g.to >= 0 {
		at := a.dropBlock()
		c := min(at+g.keyOff, pn.doc.Text().Len())
		pn.doc.SetSelection(c, c)
		a.sound(cross.CueConfirm)
	}
	g.dragging, g.pressed, g.keyed, g.para, g.rooms = false, false, false, -1, nil
	pn.refocus = true
	if a.invalidate != nil {
		a.invalidate()
	}
}

// keyDragging tells that a block of the active pane is lifted by the keys, whose Escape puts it back.
func (a *app) keyDragging() bool { return a.pane().grip.keyed }

// blockDragKey takes the keys of a block lifted by the keys, before the editor: ↑ and ↓ aim it, Return lets it
// go, Escape puts it back; another key lets it go and goes on. ⌘⇧↑ and ⌘⇧↓ are the commands' (blockKey).
func (a *app) blockDragKey(pn *paneState, key ui.Key, mods ui.Modifiers) bool {
	g := &pn.grip
	if !g.keyed {
		return false
	}
	switch {
	case mods == ui.Cmd|ui.Shift && (key == ui.KeyUp || key == ui.KeyDown):
		return false
	case mods == 0 && key == ui.KeyUp:
		a.stepBlock(pn, -1)
	case mods == 0 && key == ui.KeyDown:
		a.stepBlock(pn, 1)
	case mods == 0 && key == ui.KeyEnter:
		a.dropKeyed(pn)
	case mods == 0 && key == ui.KeyEscape:
		a.cancelGripDrag(pn)
		a.sound(cross.CueClose)
		pn.refocus = true
	default:
		a.dropKeyed(pn)
		return false
	}
	if a.invalidate != nil {
		a.invalidate()
	}
	return true
}
