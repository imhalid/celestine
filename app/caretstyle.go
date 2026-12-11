package main

import caretfx "github.com/imhalid/celestine/internal/caret"

// The caret takes the look of the text it is in: struck through, it is cut in two with nothing
// between; inside a bracket it takes the bracket's shape - round in ( ), square in [ ], cut at its
// corners in { }.

// styleAt is the style of the caret at caret: what the next letter written would be, and the bracket it is in.
func (a *app) styleAt(caret int) caretfx.Style {
	at := a.pane().doc.TypingAttributes()
	st := caretfx.Style{Strike: at.Strikethrough}
	text := a.pane().doc.Text()
	s, _ := text.ParagraphRange(caret)
	if caret > s {
		var open []rune
		for _, r := range text.Slice(s, caret).String() {
			switch r {
			case '(', '[', '{':
				open = append(open, r)
			case ')', ']', '}':
				if n := len(open); n > 0 && open[n-1] == caretfx.BracketPairs[r] {
					open = open[:n-1]
				}
			}
		}
		if n := len(open); n > 0 {
			st.Bracket = open[n-1]
		}
	}
	return st
}
