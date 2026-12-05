package main

import "github.com/egoist/mygo/ui"

// Blocks move by the keys as lines do in VS Code: ⌥↑ and ⌥↓ move the block the caret is in, or the blocks the
// selection runs over, past the block above or below, at once, with no lifting and no effect; the selection moves
// with them (moveBlock). The editor takes the keys (blockMoveKey, from its OnKey), as a macOS menu takes a key
// without ⌘ only at AppKit's will: the commands show them, and run from a menu or the palette.

// blockKey moves the block the caret is in, or the blocks selected, up (dir -1) or down; it reports whether they
// moved.
func (a *app) blockKey(dir int) bool {
	pn := a.pane()
	if phone || pn.doc == nil || a.noPage() || a.pageLocked(pn.page) {
		return false
	}
	moved := moveBlock(pn.doc, dir)
	pn.refocus = true
	if a.invalidate != nil {
		a.invalidate()
	}
	return moved
}

// blockMoveKey takes ⌥↑ and ⌥↓ in the editor, before it moves the caret by paragraphs with them, and moves the
// blocks; it reports whether it took the key.
func (a *app) blockMoveKey(key ui.Key, mods ui.Modifiers) bool {
	if mods != ui.Alt || key != ui.KeyUp && key != ui.KeyDown {
		return false
	}
	dir := 1
	if key == ui.KeyUp {
		dir = -1
	}
	a.blockKey(dir)
	return true
}
