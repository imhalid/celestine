package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// pixelsDiffer counts the bytes that differ between a and b, in the rectangle in and outside skip.
func pixelsDiffer(a, b *image.RGBA, in, skip image.Rectangle) int {
	n := 0
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			if image.Pt(x, y).In(skip) {
				continue
			}
			i := a.PixOffset(x, y)
			for k := 0; k < 4; k++ {
				if a.Pix[i+k] != b.Pix[i+k] {
					n++
				}
			}
		}
	}
	return n
}

func fileText(t *testing.T, a *app) string {
	t.Helper()
	b, err := a.pane().page.Body()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// With autosave off nothing is written by itself: ⌘S writes, and so does leaving the page.
func TestAutoSaveOff(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	a.clock = tt.Now
	a.settings.NoAutoSave = true
	tt.Frame()
	tt.Type("yeni")
	tt.Advance(3 * time.Second)
	if !a.pane().dirty {
		t.Fatal("saved by itself")
	}
	if got := a.savedText(); got != "kaydedilmedi" {
		t.Fatalf("status %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Advance(50 * time.Millisecond)
	if a.pane().dirty {
		t.Fatal("⌘S did not save")
	}
	if a.savedText() == "kaydedildi" || a.savedAt.IsZero() {
		t.Fatalf("no time shown: %q", a.savedText())
	}
	// leaving the page keeps what was typed
	tt.Type("daha")
	tt.Advance(100 * time.Millisecond)
	p := a.pane().page
	a.flush()
	if a.pane().dirty {
		t.Fatal("flush did not save")
	}
	if got := fileText(t, a); got == "" || p == nil {
		t.Fatal("nothing in the file")
	}
}

// The delay of the autosave is the setting's.
func TestAutoSaveDelay(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	a.clock = tt.Now
	a.settings.SaveAfter = 5
	tt.Frame()
	tt.Type("a")
	tt.Advance(2 * time.Second)
	if !a.pane().dirty {
		t.Fatal("saved before the delay")
	}
	tt.Advance(4 * time.Second)
	if a.pane().dirty {
		t.Fatal("not saved after the delay")
	}
}

// ⌥⌘= and ⌥⌘- change the text's size, the View menu puts it back (⌘= and ⌘- zoom the window, winzoom.go).
func TestFontKeys(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	base := a.fontSize()
	tt.Key(ui.Cmd|ui.Alt, ui.KeyEqual)
	tt.Advance(20 * time.Millisecond)
	if a.fontSize() != base+1 {
		t.Fatalf("bigger: %v", a.fontSize())
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyMinus)
	tt.Key(ui.Cmd|ui.Alt, ui.KeyMinus)
	tt.Advance(20 * time.Millisecond)
	if a.fontSize() != base-1 {
		t.Fatalf("smaller: %v", a.fontSize())
	}
	for i := 0; i < 30; i++ {
		a.stepFont(-1)
	}
	if a.fontSize() != minFont {
		t.Fatalf("no floor: %v", a.fontSize())
	}
	a.resetFont() // the View menu's: ⌥⌘0 is the editor's plain text (#535)
	tt.Advance(20 * time.Millisecond)
	if a.fontSize() != base {
		t.Fatalf("reset: %v", a.fontSize())
	}
}

// ⌥⌘0 in a heading makes it plain text, as the block's hints say, and leaves the text's size as it is (#535).
func TestPlainTextKey(t *testing.T) {
	a, tt := newTestApp(t, "# Heading one\n\nbody\n")
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt, ui.KeyEqual) // a size of its own, which a reset would take away
	tt.Advance(20 * time.Millisecond)
	size := a.fontSize()
	a.pane().doc.SetSelection(3, 3) // in the heading
	tt.Frame()
	if a.pane().doc.Text().ParagraphStyleAt(0).Heading != 1 {
		t.Fatal("the test's page has no heading")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.Key0)
	tt.Advance(20 * time.Millisecond)
	if h := a.pane().doc.Text().ParagraphStyleAt(0).Heading; h != 0 || a.fontSize() != size {
		t.Fatalf("⌥⌘0 in a heading: heading %d, size %v (was %v)", h, a.fontSize(), size)
	}
}

// Paragraph spacing reaches the editor's theme.
func TestParagraphSettings(t *testing.T) {
	a, tt := newTestApp(t, "bir\n\niki\n")
	tt.Frame()
	if a.theme.ParagraphSpacing != defaultParaGap {
		t.Fatalf("default: %v", a.theme.ParagraphSpacing)
	}
	g := 1.2
	a.settings.ParaGap = &g
	tt.Frame()
	tt.Frame()
	if a.theme.ParagraphSpacing != 1.2 {
		t.Fatalf("set: %v", a.theme.ParagraphSpacing)
	}
}

// A paragraph begins at the page's left edge, whatever is before it.
func TestNewParagraphNotIndented(t *testing.T) {
	a, tt := newTestApp(t, "## Başlık\n\nilk paragraf\n\nönce\n\nsonra\n")
	f := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(f, []byte(`{"indent":1,"fontSize":19}`), 0o644)
	a.settingsFile = f
	a.loadSettings()
	tt.SetSize(1000, 700)
	tt.Frame()
	tt.Frame()
	if a.theme.FirstLineIndent != 0 {
		t.Fatalf("the first line is indented by %v em", a.theme.FirstLineIndent)
	}
	start := func(i int) float32 { // the caret's x at rune i
		t.Helper()
		a.pane().doc.SetSelection(i, i)
		tt.Frame()
		r, ok := a.pane().doc.CaretRect()
		if !ok {
			t.Fatalf("no caret at %d", i)
		}
		return r.X
	}
	txt := a.pane().doc.Text().String()
	first := len([]rune(txt[:strings.Index(txt, "ilk paragraf")]))
	left := start(first)
	end := first + len([]rune("ilk paragraf"))
	a.pane().doc.SetSelection(end, end)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if r, _ := a.pane().doc.CaretRect(); math.Abs(float64(r.X-left)) > 0.5 {
		t.Fatalf("the caret after Enter is at %v, the paragraph above begins at %v", r.X, left)
	}
	tt.Type("yeni")
	tt.Frame()
	txt = a.pane().doc.Text().String()
	for _, w := range []string{"yeni", "önce", "sonra"} {
		i := len([]rune(txt[:strings.Index(txt, w)]))
		if x := start(i); math.Abs(float64(x-left)) > 0.5 {
			t.Fatalf("%q begins at %v, the paragraph above at %v", w, x, left)
		}
	}
}

// The new settings come out of an old file: nothing set means the defaults.
func TestEditorSettingsDefaults(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	a.settings = Settings{}
	if a.paraGap() != defaultParaGap || a.saveAfter() != 700*time.Millisecond || a.settings.NoAutoSave {
		t.Fatal("defaults are not the old behaviour")
	}
	f := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(f, []byte(`{"mcp":false,"fontSize":18,"showPath":true}`), 0o644)
	a.settingsFile = f
	a.loadSettings()
	if a.fontSize() != 18 {
		t.Fatal("old file not read")
	}
}

// A caret set to blink is shown while it moves, and once still is hidden and shown again; set not to, it stays.
func TestCaretBlink(t *testing.T) {
	a, tt := newTestApp(t, "one two\n")
	a.settings.NoCaretFX = true // a plain caret: nothing else moves round it
	a.pane().doc.SetSelection(3, 3)
	tt.Advance(100 * time.Millisecond)
	box := image.Rect(int(a.pane().editorR.X), int(a.pane().editorR.Y), int(a.pane().editorR.X+a.pane().editorR.W), int(a.pane().editorR.Y)+40)
	snap := func() *image.RGBA {
		im := *tt.Image()
		im.Pix = append([]byte(nil), im.Pix...)
		return &im
	}
	a.settings.CaretBlink = 500
	a.pane().doc.SetSelection(4, 4) // moved: shown
	tt.Frame()
	shown := snap()
	tt.Advance(700 * time.Millisecond) // still past the first half: hidden
	tt.Frame()
	if pixelsDiffer(shown, snap(), box, image.Rectangle{}) == 0 {
		t.Fatal("the caret did not blink off")
	}
	tt.Advance(500 * time.Millisecond) // on again
	tt.Frame()
	if n := pixelsDiffer(shown, snap(), box, image.Rectangle{}); n != 0 {
		t.Fatalf("the caret did not come back: %d", n)
	}
	a.settings.CaretBlink = 0
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if n := pixelsDiffer(shown, snap(), box, image.Rectangle{}); n != 0 {
		t.Fatalf("a caret not set to blink went: %d", n)
	}
}

// Finding in a long page allocates a few times, not at each place of it (#198).
func TestFindAndVimCosts(t *testing.T) {
	a, tt := newTestApp(t, strings.Repeat("a long line of words to find in, ", 3000)+"\n")
	tt.Frame()
	a.pane().find.query = "words"
	allocs := testing.AllocsPerRun(3, func() {
		a.pane().find.ver = 0 // found again
		a.findAll(a.pane())
	})
	if len(a.pane().find.matches) != 3000 || allocs > 100 {
		t.Fatalf("%d matches, %v allocations a search", len(a.pane().find.matches), allocs)
	}
}

// TestAutoSaveBigPage: a page of a book's length is autosaved away from the frame (#198): written once the goroutine is
// done; and what it made is not written when the page changed meanwhile, which the next save writes as it is.
func TestAutoSaveBigPage(t *testing.T) {
	a, tt := newTestApp(t, strings.Repeat("Bir paragraf, biraz metin ve biraz daha metin burada.\n\n", bigSave/50))
	a.clock = tt.Now
	tt.Frame()
	if a.pane().doc.Text().Len() < bigSave {
		t.Fatalf("not big: %d", a.pane().doc.Text().Len())
	}
	read := func() string { b, _ := a.pane().page.Text(); return b }
	edit := func(s string) {
		a.pane().doc.Edit(func(ed *richtext.Edit) { ed.ReplaceString(0, 0, s, richtext.Attributes{}) })
		a.pane().dirty, a.pane().editAt = true, a.clock()
	}
	tt.Type("ilk")
	for i := 0; i < 400 && a.pane().dirty; i++ {
		tt.Advance(50 * time.Millisecond)
	}
	if a.pane().dirty || !strings.Contains(read(), "ilk") {
		t.Fatal("the big page was not autosaved")
	}
	// begun, then changed before it is written: the goroutine's a.do waits for the lock held here
	a.mu.Lock()
	edit("ikinci ")
	a.saveAway()
	edit("üçüncü ")
	a.mu.Unlock()
	for i := 0; i < 400; i++ {
		a.mu.Lock()
		busy := a.savingAway
		a.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if strings.Contains(read(), "ikinci") || !a.pane().dirty {
		t.Fatalf("a text older than the page's was written, or the page left clean: dirty %v", a.pane().dirty)
	}
	a.flush()
	if got := read(); !strings.Contains(got, "üçüncü ikinci ilk") {
		t.Fatalf("flush: %.60q", got)
	}
}
