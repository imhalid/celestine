package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/ryu-go"
)

// TestFieldCaretPS3: a text field with the keys hides MyGo's caret and has the PS3's in its place, after the letters
// typed and kept in the field's box when they are more than it holds, as MyGo scrolls them; the field left, it is
// gone (#702).
func TestFieldCaretPS3(t *testing.T) {
	a, tt := signedOutAccount(t)
	key(tt, ui.KeyDown)
	if !tt.Focused(msg("email")) {
		t.Fatal("the email has not the keys")
	}
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if a.fc.seq != a.frameSeq || a.fc.id == 0 {
		t.Fatal("the field with the keys has no caret of ours")
	}
	start := a.fc.r.X
	if start < a.fc.box.X || start > a.fc.box.X+4 {
		t.Fatalf("an empty field's caret at %v, its box from %v", start, a.fc.box.X)
	}
	tt.Type("me@example.com")
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if a.fc.r.X < start+60 {
		t.Fatalf("after the letters typed the caret is at %v, from %v", a.fc.r.X, start)
	}
	tt.Type(strings.Repeat("w", 80))
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	if b := a.fc.box; a.fc.r.X > b.X+b.W || a.fc.r.X < b.X || a.fc.scroll <= 0 {
		t.Fatalf("a line longer than its box: the caret at %v, the box %v, scrolled %v", a.fc.r.X, b, a.fc.scroll)
	}
	if a.fc.r.H < 10 || a.fc.r.Y < a.fc.box.Y || a.fc.r.Y+a.fc.r.H > a.fc.box.Y+a.fc.box.H {
		t.Fatalf("the caret %v is not in its box %v", a.fc.r, a.fc.box)
	}
	key(tt, ui.KeyEscape)
	if a.fc.seq == a.frameSeq {
		t.Fatal("the field gone, its caret stays")
	}
}

// TestFieldCaretWindowFont: a field's caret is measured in the window's typeface, which its letters are drawn in,
// not the editor's, which may be another of other heights and put the caret below them (#727).
func TestFieldCaretWindowFont(t *testing.T) {
	a, _ := newTestApp(t, "metin")
	o := caretLook{size: xmbFieldFont(ryugo.Lg), cross: true}
	want, _, _ := a.fieldCaretAt("me@example.com", 5, o, 400)
	a.font.Family = "Noto Serif, Adwaita Mono, monospace"
	got, _, _ := a.fieldCaretAt("me@example.com", 5, o, 400)
	if got != want {
		t.Fatalf("with another font in the editor the caret is %v, not %v", got, want)
	}
}

// TestFieldCaretShots draws the email field with the PS3's caret and with MyGo's: run with FCARET=dir.
func TestFieldCaretShots(t *testing.T) {
	dir := os.Getenv("FCARET")
	if dir == "" {
		t.Skip()
	}
	for _, plain := range []bool{false, true} {
		a, tt := signedOutAccount(t)
		a.settings.NoCaretFX = plain
		key(tt, ui.KeyDown)
		tt.Type("me@example.com")
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		name := map[bool]string{false: "ps3", true: "mygo"}[plain]
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
		key(tt, ui.KeyLeft)
		key(tt, ui.KeyLeft)
		key(tt, ui.KeyLeft)
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		f, _ = os.Create(filepath.Join(dir, name+"-mid.png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
}
