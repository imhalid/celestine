package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPropertiesOptIn: a collection has no properties until one is added,
// and no board until it has a choice; values are on disk, front matter we
// don't know is kept.
func TestPropertiesOptIn(t *testing.T) {
	lib, ps, one, _ := dragLibrary(t)
	if len(one.Properties) != 0 || one.View().Type != "table" || len(one.Views) != 1 {
		t.Fatalf("a new collection: %+v %+v", one.Properties, one.Views)
	}
	src, _ := os.ReadFile(ps["A"].File())
	if strings.Contains(string(src), "status") {
		t.Fatalf("a value nobody asked for:\n%s", src)
	}
	if _, err := one.AddProperty("Yazar", PropText, nil); err != nil {
		t.Fatal(err)
	}
	if len(one.Views) != 1 {
		t.Fatal("unexpected view added")
	}
	pr, err := one.AddProperty("Durum", PropChoice, []string{"Yapılacak", " Sürüyor", "Bitti", "Bitti"})
	if err != nil || !equal(pr.Options, []string{"Yapılacak", "Sürüyor", "Bitti"}) {
		t.Fatalf("choice: %v %+v", err, pr)
	}
	if len(one.Views) != 1 || one.Views[0].Type != "table" {
		t.Fatalf("collection must stay table-only: %+v", one.Views)
	}
	if _, err := one.AddProperty("durum", PropText, nil); err == nil {
		t.Fatal("two properties of one name")
	}
	// values
	writePageFile(t, ps["A"].File(), map[string]string{"title": "A", "kaynak": "elle yazıldı"}, "metin\n")
	again, _ := OpenLibrary(lib.Root)
	var c *Collection
	for _, x := range again.Collections {
		if x.Name == "Bir" {
			c = x
		}
	}
	var a *Page
	for _, p := range c.Pages {
		if p.Title == "A" {
			a = p
		}
	}
	if err := a.SetValue("yazar", "Herbert"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetValue("durum", "sürüyor"); err != nil { // any case
		t.Fatal(err)
	}
	if err := a.SetValue("durum", "Yok böyle"); err == nil {
		t.Fatal("a value not among the options")
	}
	src, _ = os.ReadFile(a.File())
	if m := PageMeta(src); m["yazar"] != "Herbert" || m["durum"] != "Sürüyor" || m["kaynak"] != "elle yazıldı" {
		t.Fatalf("on disk:\n%s", src)
	}
	if body, _ := a.Text(); body != "metin\n" {
		t.Fatalf("the text: %q", body)
	}
	// taken away: the values stay in the file
	if err := c.RemoveProperty("durum"); err != nil {
		t.Fatal(err)
	}
	if len(c.Views) != 1 || c.Views[0].Type != "table" {
		t.Fatalf("collection views after remove: %+v", c.Views)
	}
}

// TestStatusesMigrate: a collection of the time before properties gets a
// "Durum" choice of its statuses and normalizes to a single table view.
func TestStatusesMigrate(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "eski")
	os.MkdirAll(filepath.Join(dir, "a"), 0o755)
	os.WriteFile(filepath.Join(dir, CollectionFile), []byte(`{"name":"Eski","subPages":true,"statuses":["Açık","Kapalı"],"views":[{"id":"list","label":"Liste","type":"list"},{"id":"board","label":"Pano","type":"board"}]}`), 0o644)
	writePageFile(t, filepath.Join(dir, "a", PageFileName), map[string]string{"title": "A", "status": "Kapalı"}, "")
	lib, err := OpenLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	c := lib.Collections[0]
	pr := c.Prop("status")
	if pr == nil || pr.Name != "Durum" || !equal(pr.Options, []string{"Açık", "Kapalı"}) || c.Statuses != nil {
		t.Fatalf("migrated: %+v", c.Properties)
	}
	if c.Pages[0].Value(pr) != "Kapalı" || len(c.Views) != 1 || c.Views[0].Type != "table" {
		t.Fatalf("value %q, views %+v", c.Pages[0].Value(pr), c.Views)
	}
	data, _ := os.ReadFile(filepath.Join(dir, CollectionFile))
	if strings.Contains(string(data), "statuses") {
		t.Fatalf("not written back: %s", data)
	}
}

// TestPropertyOnPage adds a choice from the page, to that page alone (#487), and gives the page a value.
func TestPropertyOnPage(t *testing.T) {
	a, tt := newTestApp(t, "gövde")
	if tt.HasText("Durum") {
		t.Fatal("a property nobody added")
	}
	if err := tt.Click("Özellik ekle"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Type("Durum")
	if err := tt.Click("Seçenek ekle"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("Yapılacak,Sürüyor,Bitti,")
	if err := tt.Click("Ekle"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	coll := a.pane().page.Coll
	if pr := a.pane().page.Prop("durum"); pr == nil || len(pr.Options) != 3 || a.prop.open || coll.Prop("durum") != nil {
		t.Fatalf("added: %+v, the collection's %+v", a.pane().page.Own, coll.Properties)
	}
	if err := tt.Click("Durum değeri"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Bitti"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if a.pane().page.Props["durum"] != "Bitti" {
		t.Fatalf("value %q", a.pane().page.Props["durum"])
	}
	if body, _ := a.pane().page.Text(); body != "gövde\n" {
		t.Fatalf("the text after the value: %q", body)
	}
	// a text property, typed and left
	coll.AddProperty("Yazar", PropText, nil)
	tt.Frame() // changed from outside the window, which is drawn again only when asked
	if err := tt.Click("Yazar değeri"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("Herbert")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.pane().page.Props["yazar"] != "Herbert" {
		t.Fatalf("text %q", a.pane().page.Props["yazar"])
	}
}

// TestNumberPropertyRefusesLetters: a number takes digits, a sign and one decimal mark as it is typed, and nothing
// else (#487); a choice's value is drawn as a badge. SHOT=file.png draws the properties.
func TestNumberPropertyRefusesLetters(t *testing.T) {
	a, tt := newTestApp(t, "gövde")
	p := a.pane().page
	if _, err := p.AddProperty("Sayfa sayısı", PropNumber, nil); err != nil {
		t.Fatal(err)
	}
	mood, _ := p.AddProperty("Durum", PropChoice, []string{"Yapılacak", "Bitti"})
	p.SetValue(mood.ID, "Bitti")
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Sayfa sayısı değeri"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("rr1a1,5,x")
	tt.Frame()
	if got := *a.propBuf[p.Dir+"|sayfa-sayisi"]; got != "11,5" {
		t.Fatalf("typed: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if p.Props["sayfa-sayisi"] != "11,5" || a.propErr != "" {
		t.Fatalf("value %q, error %q", p.Props["sayfa-sayisi"], a.propErr)
	}
	if file := os.Getenv("SHOT"); file != "" {
		f, _ := os.Create(file)
		png.Encode(f, tt.Image())
		f.Close()
	}
}
