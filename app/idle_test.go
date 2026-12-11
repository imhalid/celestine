package main

import (
	"testing"
	"time"

	caretfx "github.com/imhalid/celestine/internal/caret"
)

// A window left with the caret in its text comes to rest and stops requesting frames (#188).
func TestIdleAsksNoFrames(t *testing.T) {
	for _, name := range []string{"Slime", "line", "Back-man", "speedDemon"} {
		k := caretfx.Kind(-1)
		for i := caretfx.Kind(0); i < caretfx.Count(); i++ {
			if caretfx.Name(i) == name {
				k = i
			}
		}
		if k < 0 {
			t.Fatalf("no caret %q", name)
		}
		a, tt := newTestApp(t, "Bir paragraf, okunacak kadar uzun.\n\nİkincisi.\n")
		a.setCaret(k)
		a.pane().doc.SetSelection(5, 5)
		tt.Frame()
		tt.Move(450, 300)
		tt.Advance(caretfx.Breathes + 30*time.Second)
		n, v := a.caretDraws, a.frameSeq
		tt.Advance(5 * time.Second)
		if d := a.caretDraws - n; d > 1 || a.frameSeq != v {
			t.Errorf("%s: %d paints and %d views in five seconds at rest", name, d, a.frameSeq-v)
		}
	}
}
