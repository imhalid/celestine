package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/imhalid/celestine/internal/spell"
	"github.com/imhalid/celestine/internal/spell/model"
	"github.com/imhalid/celestine/locales"
)

// Turned on, the spell checker downloads its model once into the app's folder; turned off and on again it does not
// download it again; the settings delete it and download it again (#623).
func TestSpellModelDownloadedOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saved, savedBase := model.Files, spellBase
	defer func() { model.Files, spellBase = saved, savedBase }()
	body := "a tiny lexicon"
	sum := sha256.Sum256([]byte(body))
	model.Files = []model.File{{Name: "lexicon.bin", Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}}
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	spellBase = srv.URL + "/"

	a, tt := newTestApp(t, "x\n")
	wait := func(want spellStatus) { // no frame drawn meanwhile: one would load the tiny files here as an engine
		t.Helper()
		for range 400 {
			var st spellStatus
			a.do(func() error { st = a.spell.status; return nil })
			if st == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("status %d, want %d (%s)", a.spell.status, want, a.spell.err)
	}
	a.setSpellCheck(true)
	wait(spellReady)
	a.settings.SpellCheck = false // the tiny files are no engine: not loaded by the frames to come
	if !model.Installed(model.Dir(spellRoot())) || asked.Load() != 1 || filepath.Dir(filepath.Dir(model.Dir(spellRoot()))) != spellRoot() {
		t.Fatalf("installed %v, asked %d", model.Installed(model.Dir(spellRoot())), asked.Load())
	}
	a.spell = spellState{} // as the app opens again: the device is looked at anew
	a.spellLook()
	if a.spell.status != spellReady || asked.Load() != 1 {
		t.Fatalf("downloaded again: status %d, asked %d", a.spell.status, asked.Load())
	}
	a.spellDelete()
	if a.spell.status != spellMissing || model.Installed(model.Dir(spellRoot())) {
		t.Fatal("not deleted")
	}
	a.spellDownload(true)
	wait(spellReady)
	if asked.Load() != 2 {
		t.Fatalf("asked %d", asked.Load())
	}
	// the settings show it, with its buttons
	tt.SetSize(1400, 6400)
	a.sidebarClosed = true
	a.pane().show(screenSettings)
	a.pane().settingsTab = tabEditor
	tt.Advance(600 * time.Millisecond)
	for _, s := range []string{msg("spell_title"), locales.SpellDownloadAgain(), msg("common_delete")} {
		if _, ok := tt.Find(s); !ok {
			t.Fatalf("no %q in the settings", s)
		}
	}
	if err := tt.Click(msg("common_delete")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.spell.status != spellMissing {
		t.Fatal("the settings' Delete did not delete it")
	}
	if _, ok := tt.Find(locales.SpellDownload()); !ok {
		t.Fatal("no Download once deleted")
	}
}

// With the model on the device (TINYFIX_DATA, the files of model.Files), a word is fixed as the space after it is
// typed, an undo leaves it as typed, a word found in the text is underlined with a wave, and the editor's menu over
// it offers its fix (#623).
func TestSpellInTheEditor(t *testing.T) {
	data := os.Getenv("TINYFIX_DATA")
	if data == "" {
		t.Skip("TINYFIX_DATA: the folder of tinyfix-tr's files")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := model.Dir(spellRoot())
	os.MkdirAll(dir, 0o755)
	for _, f := range model.Files {
		b, err := os.ReadFile(filepath.Join(data, f.Name))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f.Name), b, 0o644)
	}
	a, tt := newTestApp(t, "Ankaraya herkez geldi.\n")
	tt.SetSize(1000, 700)
	a.settings.SpellCheck = true
	for range 400 { // the engine loads, and the paragraph is checked, outside the frame
		tt.Frame()
		a.spellEng.mu.Lock()
		ready := a.spellEng.eng != nil && len(a.spellEng.checks) > 0 && len(a.spellEng.queue) == 0 && !a.spellEng.working
		a.spellEng.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if a.spellEng.eng == nil {
		t.Fatalf("the engine did not load: status %d, looked %v, installed %v, loading %v, %s", a.spell.status, a.spell.looked, model.Installed(dir), a.spellEng.loading, a.spell.err)
	}
	tt.Frame()
	waved := ""
	for _, s := range a.paintSpans(a.pane(), 0, a.pane().doc.Text().ParagraphStyleAt(0), spansOfPara(a, 0)) {
		if s.WavyUnderline {
			waved += s.Text + "|"
		}
	}
	if !strings.Contains(waved, "herkez") || !strings.Contains(waved, "Ankaraya") {
		t.Fatalf("underlined: %q", waved)
	}
	tt.Frame() // where the words are drawn, for the menu
	tt.Frame()
	var at int = -1
	for _, h := range a.pane().spellSeen {
		if h.at == strings.Index(a.pane().doc.Text().String(), "herkez") {
			at = h.at
		}
	}
	items := a.spellItems(at)
	if len(items) == 0 || items[0].title != "herkes" {
		t.Fatalf("the menu over herkez: %+v", items)
	}
	items[0].run()
	tt.Frame()
	if !strings.Contains(a.pane().doc.Text().String(), "herkes geldi") {
		t.Fatalf("the fix chosen: %q", a.pane().doc.Text().String())
	}
	// typed: fixed as the space comes
	pn := a.pane()
	pn.doc.SetSelection(pn.doc.Text().Len(), pn.doc.Text().Len())
	tt.Frame()
	typeEach(tt, " Bugün cok ")
	tt.Frame()
	if got := pn.doc.Text().String(); !strings.HasSuffix(got, "Bugün çok ") {
		t.Fatalf("typed: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ) // the fix taken back: the word as typed
	tt.Frame()
	if got := pn.doc.Text().String(); !strings.HasSuffix(got, "Bugün cok ") {
		t.Fatalf("undone: %q", got)
	}
}

// A device that has the model's files of before one was added (the context model) downloads that one alone, as the
// spell checker is on, and none of the others again (#623).
func TestSpellModelAddedFileAlone(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saved, savedBase := model.Files, spellBase
	defer func() { model.Files, spellBase = saved, savedBase }()
	body := map[string]string{"lexicon.bin": "lexicon", "context.onnx": "the context model"}
	model.Files = nil
	for _, name := range []string{"lexicon.bin", "context.onnx"} {
		sum := sha256.Sum256([]byte(body[name]))
		model.Files = append(model.Files, model.File{Name: name, Size: int64(len(body[name])), SHA256: hex.EncodeToString(sum[:])})
	}
	var asked []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		w.Write([]byte(body[strings.TrimPrefix(r.URL.Path, "/")]))
	}))
	defer srv.Close()
	spellBase = srv.URL + "/"
	dir := model.Dir(spellRoot())
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "lexicon.bin"), []byte(body["lexicon.bin"]), 0o644) // the files of before
	a, _ := newTestApp(t, "x\n")
	a.settings.SpellCheck = true
	a.spellLook()
	for range 400 {
		var st spellStatus
		a.do(func() error { st = a.spell.status; return nil })
		if st == spellReady {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if a.spell.status != spellReady || len(asked) != 1 || asked[0] != "/context.onnx" {
		t.Fatalf("status %d, asked %v", a.spell.status, asked)
	}
}

// A paragraph is checked at once without the context model and, once the text settles, with it too: "Su" in "Su
// beni o kadar geriyor ki!" becomes "Şu" only by the context, and its fix comes with the second check (#623).
func TestSpellContextAfterSettling(t *testing.T) {
	data := os.Getenv("TINYFIX_DATA")
	if data == "" {
		t.Skip("TINYFIX_DATA: the folder of tinyfix-tr's files")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := model.Dir(spellRoot())
	os.MkdirAll(dir, 0o755)
	for _, f := range model.Files {
		b, err := os.ReadFile(filepath.Join(data, f.Name))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f.Name), b, 0o644)
	}
	const text = "Su beni o kadar geriyor ki!"
	a, tt := newTestApp(t, text+"\n")
	tt.SetSize(1000, 700)
	a.settings.SpellCheck = true
	byContext := func() bool {
		a.spellEng.mu.Lock()
		defer a.spellEng.mu.Unlock()
		for _, f := range a.spellEng.checks[text].Fixes {
			if f.ByContext && f.Replacement == "Şu" {
				return true
			}
		}
		return false
	}
	sawFast := false
	for range 1000 {
		tt.Frame()
		var done bool
		a.do(func() error {
			a.spellEng.mu.Lock()
			r, ok := a.spellEng.checks[text]
			a.spellEng.mu.Unlock()
			if ok && !sawFast {
				sawFast = true
				for _, f := range r.Fixes { // the first check: without the context, no fix of its
					if f.ByContext {
						t.Errorf("the first check decided by the context: %+v", f)
					}
				}
			}
			done = byContext()
			return nil
		})
		if done {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !a.spellEng.eng.HasContext() || !sawFast || !byContext() {
		t.Fatalf("context %v, first check %v, the context's fix %v: %+v", a.spellEng.eng.HasContext(), sawFast, byContext(), a.spellEng.checks[text])
	}
}

func TestSpellPaintConcurrentAndCodeBlock(t *testing.T) {
	lex := spell.LexiconFromTSV("çok\t1000\ngeldi\t1000\n", "", 1, 1)
	eng := spell.NewEngine(lex, nil, nil, spell.ModeCareful)
	a, tt := newTestApp(t, "cok geldi\n\n```\ncok geldi\n```\n")
	a.settings.SpellCheck = true
	a.spell.status = spellReady
	a.spellEng.mu.Lock()
	a.spellEng.eng = eng
	a.spellEng.checks = map[string]spell.InspectResult{}
	a.spellEng.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 50 {
			a.spellCheckOf(eng, "cok geldi")
			a.spellCheckOf(eng, "herkez geldi")
			time.Sleep(time.Millisecond)
		}
	}()
	for range 15 {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	wg.Wait()

	// Code block paragraphs must never get spell menu items even if their text is in checks.
	a.spellEng.mu.Lock()
	a.spellEng.checks["cok geldi"] = spell.InspectResult{
		Fixes: []spell.Fix{{From: 0, To: 3, Original: "cok", Replacement: "çok"}},
	}
	a.spellEng.mu.Unlock()
	txt := a.pane().doc.Text()
	codeAt := strings.LastIndex(txt.String(), "cok")
	if items := a.spellItems(len([]rune(txt.String()[:codeAt]))); len(items) != 0 {
		t.Fatalf("spellItems returned items inside code block: %+v", items)
	}
}
