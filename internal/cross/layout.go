package cross

// The cross is placed around a fixed point: the chosen category's column across (Origin's X) and the top of the bar of
// the categories down (its Y). Nothing at that point moves; the categories slide along the bar and the rows up and down
// the column, under it. The sizes are in DIPs, a rem of iBox's 16 of them.

const (
	// Step is how far apart the categories are along the bar.
	Step = 160
	// Row is how tall a row of the column is.
	Row = 89.6
	// ItemTop is how far under the bar's top the chosen row is.
	ItemTop = 118.4
	// ItemLead is how far left of the column's middle a row starts: its picture is centered under the category.
	ItemLead = 72
	// IconBox is the room of a row's picture, which the row's words come after.
	IconBox = 144
	// FolderShift is how far left the bar slides, in Steps, while a folder is open, leaving the column to the folder.
	FolderShift = 0.85
	// BarGap is the bar's height, in rows: the rows before the chosen one jump over it.
	BarGap = 1.5
)

// Origin is the cross's fixed point in a window w by h: the column a little left of a third across, the bar under the
// first quarter down.
func Origin(w, h float32) (x, y float32) {
	return min(max(0.27*w, 240*Zoom(w)), 544), 0.23 * h
}

// Zoom is how much smaller the cross is drawn in a window w wide, its sizes times it: whole from 900 up, then smaller
// with the window, to 0.62 at a phone's width, where a row's words would otherwise keep a few letters of room.
func Zoom(w float32) float32 {
	return min(1, max(0.62, w/900))
}

// TextZoom is how much smaller the cross's words are, at Zoom z: half as much smaller as the rest, to stay read.
func TextZoom(z float32) float32 {
	return (1 + z) / 2
}

// Slot is where row i of the column goes when row is chosen, in rows under the bar: the chosen just under it, the
// ones after it further down, the ones before it above the bar, past it.
func Slot(i, row int) float32 {
	if i >= row {
		return float32(i - row)
	}
	return float32(i-row) - BarGap
}

// Crossing is how much a row is seen at slot s, on its way from under the bar to above it or back (Slot): whole at
// rest, and fading smoothly as it goes behind the bar, to CrossingLeast in the middle of it, so that it is seen to pass
// behind the categories rather than leave under them and come back above them.
func Crossing(s float32) float32 {
	return 1 - (1-CrossingLeast)*Behind(s)
}

// CrossingLeast is how much a row is seen in the middle of the bar.
const CrossingLeast = 0.12

// Behind is how far a row at slot s is behind the bar, 0 at rest under or above it to 1 in its middle, along a smooth
// step: what fades it (Crossing) and blurs it.
func Behind(s float32) float32 {
	if s >= 0 || s <= -1-BarGap {
		return 0
	}
	mid := float32(1+BarGap) / 2
	d := 1 - abs(s+mid)/mid
	return d * d * (3 - 2*d)
}

func abs(v float32) float32 { return max(v, -v) }

// Window is the rows built around the chosen one, from (included) to (excluded): a few before it, more after it, and
// no others, so that a column of thousands of pages costs what one of twenty does.
func Window(row, total int) (from, to int) {
	return max(0, row-5), min(total, row+10)
}
