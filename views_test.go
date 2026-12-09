package main

import (
	"encoding/json"
	"fmt"
	"github.com/imhalid/celestine/locales"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// viewsLibrary is a collection of pages made and changed at known times.
func viewsLibrary(t *testing.T) (*app, *ui.Tester, *Collection) {
	t.Helper()
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	coll, _ := lib.NewCollection("Kitaplar")
	now := time.Date(2026, 11, 4, 15, 0, 0, 0, time.Local)
	mk := func(parent *Page, title, body string, made, changed time.Time) *Page {
		p, err := coll.NewPage(parent, title)
		if err != nil {
			t.Fatal(err)
		}
		p.Created = made
		if err := p.SaveText(body); err != nil {
			t.Fatal(err)
		}
		p.Modified = changed
		return p
	}
	day := 24 * time.Hour
	dune := mk(nil, "Dune", "Çöl gezegeni **Arrakis**.", now.Add(-40*day), now.Add(-2*time.Hour))
	mk(dune, "Notlar: Dune", "Baharat her şeydir.", now.Add(-30*day), now.Add(-26*time.Hour))
	mk(nil, "Anna Karenina", "Mutlu aileler birbirine benzer.", now.Add(-10*day), now.Add(-5*day))
	mk(nil, "Yüzyıllık Yalnızlık", "Albay Aureliano Buendía.", now.Add(-400*day), now.Add(-90*day))
	a := newApp(lib)
	a.clock = func() time.Time { return now }
	tt := ui.NewTester(a.view, 1180, 900)
	crossTo(t, a, tt, "collections", "Kitaplar")
	crossOpen(t, a, tt, locales.CrossOpenCollection())
	if a.pane().coll != coll {
		t.Fatal("clicking the collection does not open its page")
	}
	return a, tt, coll
}

func titles(ps []*Page) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Title)
	}
	return out
}

func TestCollectionTableDefault(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	if v := coll.View(); v.Type != "table" || len(coll.Views) != 1 {
		t.Fatalf("default view must be single table: %+v (%d views)", v, len(coll.Views))
	}
	if tt.HasText("Liste") || tt.HasText("Pano") || tt.HasText("Takvim") {
		t.Fatalf("view switcher should be removed from regular collections: %v", tt.Texts())
	}
	coll.Open = false
	tt.Frame()
	if err := tt.Click("Notlar: Dune"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pane().coll != nil || a.pane().page.Title != "Notlar: Dune" {
		t.Fatalf("open from the table: coll %v page %v", a.pane().coll, a.pane().page)
	}
}

func TestTableViewSortsAndRemembers(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.Frame()
	if coll.View().Type != "table" {
		t.Fatal("the table is not shown")
	}
	if err := tt.Click(msg("common_created")); err != nil { // Ryugo's table: the first click sorts up, oldest first
		t.Fatal(err)
	}
	tt.Frame()
	if v := coll.View(); v.Sort != "created" || v.Desc {
		t.Fatalf("first click: %+v", v)
	}
	pages := coll.All()
	sortPages(pages, coll.View())
	if got := titles(pages); !equal(got, []string{"Yüzyıllık Yalnızlık", "Dune", "Notlar: Dune", "Anna Karenina"}) {
		t.Fatalf("by created, oldest first: %v", got)
	}
	if err := tt.Click("Oluşturulma"); err != nil { // again: the other way
		t.Fatal(err)
	}
	tt.Frame()
	if v := coll.View(); !v.Desc || v.Sort != "created" {
		t.Fatalf("second click: %+v", v)
	}
	// The choice is in collection.json.
	data, _ := os.ReadFile(filepath.Join(coll.Dir, CollectionFile))
	var saved Collection
	json.Unmarshal(data, &saved)
	if saved.Views[0].Sort != "created" || !saved.Views[0].Desc {
		t.Fatalf("collection.json: %s", data)
	}
	again, _ := OpenLibrary(a.lib.Root)
	if v := again.Collections[0].View(); v.ID != "table" || v.Sort != "created" {
		t.Fatalf("after reopening: %+v", v)
	}
}

func TestNewPageFromCollection(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	if err := tt.Click(locales.CollectionOptions("Kitaplar")); err != nil { // in the head's options
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Yeni sayfa"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pane().coll != nil || a.pane().page == nil || a.pane().page.Title != "Adsız" || len(coll.Pages) != 4 {
		t.Fatalf("new page: coll %v page %+v", a.pane().coll, a.pane().page)
	}
}

// Relative times, dates and a list's headings are in the window's language (#302).
func TestTimeWords(t *testing.T) {
	withLang(t, "tr")
	now := time.Date(2026, 11, 4, 15, 0, 0, 0, time.Local)
	cases := []struct {
		t          time.Time
		ago, group string
	}{
		{now.Add(-30 * time.Second), "şimdi", "Bugün"},
		{now.Add(-5 * time.Minute), "5 dk. önce", "Bugün"},
		{now.Add(-3 * time.Hour), "3 sa. önce", "Bugün"},
		{now.Add(-20 * time.Hour), "dün", "Dün"},
		{now.Add(-4 * 24 * time.Hour), "4 gün önce", "Son 7 gün"},
		{time.Date(2026, 10, 10, 9, 0, 0, 0, time.Local), "10 Eki 2026", "Son 30 gün"},
		{time.Date(2026, 3, 2, 9, 0, 0, 0, time.Local), "2 Mar 2026", "Mar 2026"},
		{time.Date(2024, 3, 2, 9, 0, 0, 0, time.Local), "2 Mar 2024", "2024"},
	}
	for _, c := range cases {
		if got := ago(c.t, now); got != c.ago {
			t.Errorf("ago(%v) = %q, want %q", c.t, got, c.ago)
		}
		if got := dateGroup(c.t, now); got != c.group {
			t.Errorf("dateGroup(%v) = %q, want %q", c.t, got, c.group)
		}
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A table's columns are as wide in every row as in the header, whatever the
// titles: the values stand under their names. (The rows once took the width of
// their own contents, and the columns after the title drifted by its length.)
func TestTableColumnsAlign(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := lib.NewCollection("Gezi")
	pr, _ := c.AddProperty("Ülke", "text", nil)
	for title, ulke := range map[string]string{"Edirne": "Türkiye", "Bo": "Bulgaristan", "Kapadokya ve çevresindeki vadiler": "Gürcistan", "Prag": "Çekya"} {
		p, _ := c.NewPage(nil, title)
		p.SetValue(pr.ID, ulke)
	}
	for _, v := range c.Views {
		if v.Type == "table" {
			c.SetView(v.ID)
		}
	}
	for _, extra := range []string{"Bütçe", "Ziyaret", "Not"} {
		c.AddProperty(extra, "text", nil)
	}
	a := newApp(lib)
	tt := ui.NewTester(a.view, 900, 760)
	a.do(func() error { a.openCollection(c); return nil })
	tt.Advance(600 * time.Millisecond)
	head, ok := tt.Find("Ülke")
	if !ok {
		t.Fatalf("no header: %v", tt.Texts())
	}
	first := float32(-1)
	for _, v := range []string{"Türkiye", "Bulgaristan", "Gürcistan", "Çekya"} {
		var cell ui.Rect // a text's cell is its field, changed where it is (#693)
		for _, e := range tt.AccessAll() {
			if e.Value == v {
				cell = e.Bounds
			}
		}
		if cell.W == 0 {
			t.Fatalf("no cell %q: %v", v, tt.Texts())
		}
		if first < 0 {
			first = cell.X
		}
		if math.Abs(float64(cell.X-first)) > 1 {
			t.Errorf("%q starts at x=%v, the others at %v", v, cell.X, first)
		}
		if math.Abs(float64(cell.X-head.X)) > 20 { // the header's own inset
			t.Errorf("%q starts at x=%v, its column's header at %v", v, cell.X, head.X)
		}
	}
}

// In the table a click on a row opens its page, and while rows are being chosen
// it chooses it instead; the boxes of the table are the app's choice too.
func TestTableRowOpensOrChooses(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false // the sidebar does not list the pages: the table has the only rows with these titles
	tt.Advance(300 * time.Millisecond)
	a.pane().bulk.on = true
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Anna Karenina"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.pane().coll == nil || len(a.pane().bulk.sel) != 1 {
		t.Fatalf("a click on a row while choosing: coll %v, chosen %d", a.pane().coll, len(a.pane().bulk.sel))
	}
	for p := range a.pane().bulk.sel {
		if p.Title != "Anna Karenina" {
			t.Fatalf("chose %q", p.Title)
		}
	}
	a.bulkClear(a.pane())
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Anna Karenina"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.pane().coll != nil || a.pane().page == nil || a.pane().page.Title != "Anna Karenina" {
		t.Fatalf("a click on a row: coll %v page %v (of %v)", a.pane().coll, a.pane().page, coll.Name)
	}
}

// Views with nothing to show say so with Ryugo's empty state, and what to do.
func TestEmptyStates(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := lib.NewCollection("Boş")
	a := newApp(lib)
	tt := ui.NewTester(a.view, 1100, 760)
	a.do(func() error { a.openCollection(c); return nil })
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("Bu koleksiyon boş") {
		t.Fatalf("an empty collection: %v", tt.Texts())
	}
	a.pane().show(screenSearch)
	a.pane().searchQ = ""
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Kitaplıkta ara") {
		t.Fatalf("the search page with no words: %v", tt.Texts())
	}
	a.pane().searchQ = "hiçbiryerdeyok"
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Eşleşen sayfa yok") {
		t.Fatalf("a search of the library with no hits: %v", tt.Texts())
	}
}

// A table's columns are as the view has them (#698): its widths, its order and what it hides, here and on the table of
// a library opened again. They are no longer dragged, so the view's are set as the columns menu and a library's
// file set them.
func TestTableColumnsRemembered(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	v := coll.View()
	v.Widths = map[string]float32{"created": 220}
	v.Order = []string{"modified", "created"}
	v.Columns = []string{"parent", "created", "modified"} // modified is not shown unless chosen (#726)
	v.Hidden = []string{columnID("parent")}
	if err := coll.Save(); err != nil {
		t.Fatal(err)
	}
	label := func(field string) string {
		for _, col := range tableColumns(coll, v) {
			if col.field == field {
				return msg(col.label)
			}
		}
		t.Fatalf("no column %q", field)
		return ""
	}
	check := func(tt *ui.Tester, how string) {
		t.Helper()
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		created, ok := tt.Find(label("created"))
		modified, ok2 := tt.Find(label("modified"))
		if !ok || !ok2 || modified.X >= created.X {
			t.Fatalf("%s: modified %v before created %v", how, modified, created)
		}
		if _, shown := tt.Find(columnID("parent")); shown {
			t.Fatalf("%s: the parent's column is hidden but shown", how)
		}
	}
	check(tt, "the table")
	again, _ := OpenLibrary(a.lib.Root)
	b := newApp(again)
	ac := again.Collections[0]
	if w := ac.View().Widths["created"]; w != 220 || !slices.Equal(ac.View().Order, []string{"modified", "created"}) {
		t.Fatalf("the view opened again: %+v", ac.View())
	}
	tt2 := ui.NewTester(b.view, 1180, 900)
	b.openCollection(ac)
	check(tt2, "the table opened again")
}

// A table's foot says what the view asks under its columns.
func TestTableFoot(t *testing.T) {
	_, tt, coll := viewsLibrary(t)
	pr, _ := coll.AddProperty("Durum", PropChoice, []string{"Okunacak", "Okundu"})
	pages, _ := coll.AddProperty("Sayfa sayısı", PropNumber, nil)
	vals := map[string][2]string{"Dune": {"Okundu", "412"}, "Anna Karenina": {"Okunacak", "864"}, "Yüzyıllık Yalnızlık": {"Okundu", "417"}}
	for _, p := range coll.All() {
		if v, ok := vals[p.Title]; ok {
			p.SetValue(pr.ID, v[0])
			p.SetValue(pages.ID, v[1])
		}
	}
	v := coll.View()
	v.Columns = []string{"prop:" + pr.ID, "prop:" + pages.ID}
	v.Calcs = map[string]string{"title": "count", "prop:" + pages.ID: "sum"}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Adet 4") || !tt.HasText("Toplam 1.693") && !tt.HasText("Toplam 1693") {
		t.Fatalf("the foot: %v", tt.Texts())
	}
}

// A view's pages are filtered and sorted once, not at every frame, and made again when a page changes (#194).
func TestViewPagesKept(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	made := a.viewCache.made
	for i := range 10 {
		tt.Move(500, float32(200+i*20))
		tt.Frame()
	}
	if a.viewCache.made != made {
		t.Fatalf("made %d times more in ten frames", a.viewCache.made-made)
	}
	coll.Pages[0].SetTitle("Ab")
	tt.Frame()
	if a.viewCache.made == made {
		t.Fatal("not made again when a page changed")
	}
}

// TestViewLabelInWindowLanguage: a view that still has its type's name, in any of the window's languages, is
// shown by its type's name in the window's language; a name of its own is shown as it is (#490).
func TestViewLabelInWindowLanguage(t *testing.T) {
	defer setLang(lang)
	setLang("en")
	for _, c := range []struct {
		v    View
		want string
	}{
		{View{Type: "list", Label: "Liste"}, "List"},
		{View{Type: "table", Label: "Table"}, "Table"},
		{View{Type: "calendar", Label: "Takvim"}, "Calendar"},
		{View{Type: "board", Label: "Pano"}, "Board"},
		{View{Type: "list", Label: ""}, "List"},
		{View{Type: "table", Label: "Reading list"}, "Reading list"},
		{View{Type: "board", Label: "Tablo"}, "Tablo"}, // another type's name is a name of its own
	} {
		if got := viewLabel(c.v); got != c.want {
			t.Errorf("en %q (%s) = %q, want %q", c.v.Label, c.v.Type, got, c.want)
		}
	}
	setLang("tr")
	if got := viewLabel(View{Type: "list", Label: "List"}); got != "Liste" {
		t.Errorf("tr List = %q, want Liste", got)
	}
}

// TestColumnsMenu: the table's Columns menu checks the columns the view shows; hiding one takes it out of the
// view's columns, and showing it again brings it back, even when the table itself had hidden it (#490). The page above
// and the last change are left out until they are turned on (#726).
func TestColumnsMenu(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.Advance(300 * time.Millisecond)
	v := coll.View()
	shown := func(key string) bool {
		for _, it := range a.columnsMenu(coll, v) {
			if it.title == columnName(coll, key) {
				return it.glyph == iconCheck
			}
		}
		t.Fatalf("no %s in the menu", key)
		return false
	}
	if !shown("created") {
		t.Fatal("created should be shown at first")
	}
	if shown("parent") || shown("modified") { // they only widen the table (#726)
		t.Fatalf("parent or modified shown at first: %v", viewColumns(coll, v))
	}
	a.showColumn(coll, v, "modified", true)
	if !shown("modified") || !shown("created") || shown("parent") {
		t.Fatalf("turning modified on: %v", viewColumns(coll, v))
	}
	a.showColumn(coll, v, "created", false)
	if shown("created") || slices.Contains(viewColumns(coll, v), "created") {
		t.Fatalf("created still shown: %v", viewColumns(coll, v))
	}
	v.Hidden = append(v.Hidden, "created")
	a.showColumn(coll, v, "created", true)
	if !shown("created") || slices.Contains(v.Hidden, "created") {
		t.Fatalf("created not back: columns %v hidden %v", viewColumns(coll, v), v.Hidden)
	}
	items := a.columnsMenu(coll, v)
	if items[len(items)-1].title != locales.CommonAddProperty() {
		t.Fatal("the menu does not end with Add a property")
	}
}

// columnName is the name the Columns menu gives the column of key.
func columnName(coll *Collection, key string) string {
	for _, col := range allColumns(coll) {
		if col.key == key {
			return col.label
		}
	}
	return key
}

// TestTableCellEdits: a table's property cells are changed where they are: a choice's badge opens its options, a
// text is typed into, a date opens a small calendar, without opening the page; a click on the title still opens it
// (#693).
func TestTableCellEdits(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false // the sidebar does not list the pages: the table has the only rows with these titles
	state, _ := coll.AddProperty("Durum", PropChoice, []string{"Okunacak", "Okunuyor", "Bitti"})
	author, _ := coll.AddProperty("Yazar", PropText, nil)
	due, _ := coll.AddProperty("Teslim", PropDate, nil)
	tags, _ := coll.AddProperty("Etiket", PropTags, nil)
	tt.SetSize(1600, 900)
	tt.Advance(300 * time.Millisecond)
	anna := coll.Pages[1]
	row, ok := tt.Find("Anna Karenina")
	if !ok || anna.Title != "Anna Karenina" {
		t.Fatalf("no row of Anna Karenina: %v", tt.Texts())
	}
	// the cell of property name in Anna's row
	cellOf := func(name string) ui.Rect {
		t.Helper()
		for _, e := range tt.AccessAll() {
			if b := e.Bounds; e.Name == locales.PropsValueLabel(name) && b.Y <= row.Y+row.H/2 && b.Y+b.H >= row.Y+row.H/2 {
				return b
			}
		}
		t.Fatalf("no %s cell in Anna's row", name)
		return ui.Rect{}
	}
	stays := func(what string) {
		t.Helper()
		if a.pane().screen != screenCollection || a.pane().page == anna {
			t.Fatalf("%s opened the page: screen %v", what, a.pane().screen)
		}
	}

	r := cellOf("Durum")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(300 * time.Millisecond)
	stays("the choice's cell")
	if err := tt.Click("Okunuyor"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if anna.Value(state) != "Okunuyor" {
		t.Fatalf("choice: %q", anna.Value(state))
	}
	stays("the choice's option")

	r = cellOf("Yazar")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	stays("the text's cell")
	tt.Type("Tolstoy")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if anna.Props[author.ID] != "Tolstoy" {
		t.Fatalf("text: %q", anna.Props[author.ID])
	}
	stays("Enter in the text")

	r = cellOf("Teslim")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(300 * time.Millisecond)
	stays("the date's cell")
	if err := tt.Click(shortDate(time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local))); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if anna.Props[due.ID] != "2026-11-20" {
		t.Fatalf("date: %q", anna.Props[due.ID])
	}
	stays("a day of the calendar")

	r = cellOf("Etiket")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(300 * time.Millisecond)
	stays("the tags' cell")
	for _, e := range tt.AccessAll() {
		if e.Placeholder == locales.PropsAddTag() {
			tt.ClickAt(e.Bounds.X+e.Bounds.W/2, e.Bounds.Y+e.Bounds.H/2)
		}
	}
	tt.Type("rus")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if anna.Props[tags.ID] != "rus" {
		t.Fatalf("tags: %q", anna.Props[tags.ID])
	}
	stays("a tag added")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)

	tt.ClickAt(row.X+30, row.Y+row.H/2) // the row's title
	tt.Advance(300 * time.Millisecond)
	if a.pane().page != anna {
		t.Fatalf("the title did not open the page: %v", a.pane().page)
	}
}

// TestTableCellEditCommitsOnOpen: typing into a table's text cell and clicking a row's title without pressing
// Enter still saves the typed value instead of dropping it when the table leaves the screen (#693).
func TestTableCellEditCommitsOnOpen(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false
	author, _ := coll.AddProperty("Yazar", PropText, nil)
	tt.SetSize(1600, 900)
	tt.Advance(300 * time.Millisecond)
	anna := coll.Pages[1]
	row, ok := tt.Find("Anna Karenina")
	if !ok {
		t.Fatalf("no row of Anna Karenina: %v", tt.Texts())
	}
	var cell ui.Rect
	for _, e := range tt.AccessAll() {
		if b := e.Bounds; e.Name == locales.PropsValueLabel("Yazar") && b.Y <= row.Y+row.H/2 && b.Y+b.H >= row.Y+row.H/2 {
			cell = b
			break
		}
	}
	if cell.W == 0 {
		t.Fatal("no Yazar cell in Anna's row")
	}
	tt.ClickAt(cell.X+cell.W/2, cell.Y+cell.H/2)
	tt.Frame()
	tt.Type("Lev Tolstoy")
	tt.Frame()
	if err := tt.Click("Anna Karenina"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.pane().page != anna {
		t.Fatalf("did not open Anna Karenina: %v", a.pane().page)
	}
	if anna.Props[author.ID] != "Lev Tolstoy" {
		t.Fatalf("typed table cell lost on navigation: %q", anna.Props[author.ID])
	}
	if a.propEditing != "" {
		t.Fatalf("stale propEditing left set: %q", a.propEditing)
	}
}

// TestCollectionKeys: a collection is gone through without a mouse (#698): its first row has the focus as it comes,
// ↓ and ↑ go along the rows and on to its head, → goes into a row's values, a choice's menu takes the arrows while
// it is open and gives the focus back as an option is chosen, a date's calendar goes along its days with the arrows,
// ← comes back to the row, and ↵ on the row opens its page.
func TestCollectionKeys(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false
	state, _ := coll.AddProperty("Durum", PropChoice, []string{"Okunacak", "Okunuyor"})
	due, _ := coll.AddProperty("Teslim", PropDate, nil)
	v := coll.View()
	v.Columns = []string{"prop:" + state.ID, "prop:" + due.ID}
	tt.SetSize(1600, 900)
	a.openCollection(coll)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	anna := coll.Pages[1]
	key := func(k ui.Key) {
		t.Helper()
		tt.Key(0, k)
		tt.Advance(300 * time.Millisecond)
	}
	focused := func(label, how string) {
		t.Helper()
		if !tt.Focused(label) {
			nav := a.xmb.current()
			t.Fatalf("%s: %q has not the focus (stop %d of %d)", how, label, nav.at, nav.n)
		}
	}
	focused("Anna Karenina", "as the collection came")
	key(ui.KeyDown)
	focused("Dune", "↓")
	key(ui.KeyUp)
	key(ui.KeyUp)
	focused(locales.ViewsSelect(), "↑ past the first row: the button that chooses pages (#703)")
	key(ui.KeyUp)
	focused(locales.CollectionOptions("Kitaplar"), "↑ past the button")
	key(ui.KeyDown)
	key(ui.KeyDown)
	focused("Anna Karenina", "↓ from the head")

	key(ui.KeyRight)
	focused(locales.PropsValueLabel("Durum"), "→ into the row")
	key(ui.KeyEnter)
	if !tt.HasText("Okunuyor") {
		t.Fatalf("↵ did not open the choice's menu: %v", tt.Texts())
	}
	key(ui.KeyDown) // from the menu's first line, "empty", to the first option
	if tt.Focused("Dune") {
		t.Fatal("↓ in the menu went to the next row")
	}
	key(ui.KeyEnter)
	if anna.Value(state) != "Okunacak" {
		t.Fatalf("the menu chose %q", anna.Value(state))
	}
	focused(locales.PropsValueLabel("Durum"), "an option chosen")

	key(ui.KeyRight)
	focused(locales.PropsValueLabel("Teslim"), "→ along the row")
	key(ui.KeyEnter) // the calendar, on today
	key(ui.KeyRight)
	key(ui.KeyDown)
	key(ui.KeyEnter)
	want := a.clock().AddDate(0, 0, 8).Format("2006-01-02")
	if got := anna.Props[due.ID]; got != want {
		t.Fatalf("the calendar's keys chose %q, not %q", got, want)
	}
	focused(locales.PropsValueLabel("Teslim"), "a day chosen")

	key(ui.KeyLeft)
	key(ui.KeyLeft)
	focused("Anna Karenina", "← back to the row")
	key(ui.KeyEnter)
	if a.pane().page != anna {
		t.Fatalf("↵ on the row did not open its page: %v", a.pane().screen)
	}
}

// TestCollectionHead: a collection's screen has no toolbar but its head, as the PS3 headed a folder (#698), and the
// button that chooses pages (#703): ↑ from the first row goes to the head past it, though a click came before, and ↵ on it shows the collection's options, among them
// choosing pages, the columns and a new page.
func TestCollectionHead(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false
	tt.SetSize(1600, 900)
	a.openCollection(coll)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	for _, gone := range []string{newPageLabel(coll), locales.CollectionColumns(), locales.CollectionSettings()} {
		if _, ok := tt.Find(gone); ok {
			t.Fatalf("%q is still on the screen", gone)
		}
	}
	r, _ := tt.Find("Anna Karenina")
	tt.ClickAt(r.X+r.W+600, r.Y+300) // a press of the pointer somewhere quiet first
	tt.Advance(300 * time.Millisecond)
	key := func(k ui.Key) {
		t.Helper()
		tt.Key(0, k)
		tt.Advance(300 * time.Millisecond)
	}
	for range 10 {
		if tt.Focused("Anna Karenina") {
			break
		}
		key(ui.KeyDown)
	}
	key(ui.KeyUp)
	key(ui.KeyUp) // past the button that chooses pages
	head := locales.CollectionOptions("Kitaplar")
	if !tt.Focused(head) || !a.xmb.keyed {
		t.Fatalf("↑ from the first row: head focused %v, shown %v", tt.Focused(head), a.xmb.keyed)
	}
	key(ui.KeyEnter)
	for _, want := range []string{newPageLabel(coll), locales.ViewsSelect(), locales.CollectionColumns()} {
		if !tt.HasText(want) {
			t.Fatalf("the options have no %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click(locales.ViewsSelect()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !a.pane().bulk.on {
		t.Fatal("Seç did not choose pages")
	}
	// its name is changed in place, from the options
	if err := tt.Click(head); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Yeniden adlandır"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Type(" ve Romanlar")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if coll.Name != "Kitaplar ve Romanlar" || a.renaming != nil {
		t.Fatalf("not renamed in the head: %q", coll.Name)
	}
}

// TestTableRowMenuByKeys: ⇧↵ on a row of a collection's table opens its menu, as a right click does, so the keys
// (and a pad) reach it with no pointer; the arrows go through the menu, its bar of light gliding from a line to the
// next rather than jumping, and Escape closes it (#698).
func TestTableRowMenuByKeys(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	coll.Open = false
	tt.SetSize(1600, 900)
	a.openCollection(coll)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	r, _ := tt.Find("Anna Karenina")
	tt.ClickAt(r.X+r.W+600, r.Y+300) // a press of the pointer somewhere quiet first
	tt.Advance(300 * time.Millisecond)
	for range 10 {
		if tt.Focused("Anna Karenina") {
			break
		}
		tt.Key(0, ui.KeyDown)
		tt.Advance(300 * time.Millisecond)
	}
	if !tt.Focused("Anna Karenina") {
		t.Fatal("the row is not reached by the arrows")
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	open := msg("common_open")
	if !tt.HasText(open) || !tt.HasText(msg("common_rename")) {
		t.Fatalf("⇧↵ opens no menu: %v", tt.Texts())
	}
	if a.pane().coll != coll {
		t.Fatal("⇧↵ opened the page as ↵ does")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if dir := os.Getenv("MENU_SHOT"); dir != "" {
		tt.Advance(time.Second)
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if dir := os.Getenv("MENU_SHOT"); dir != "" { // the bar of light on its way, and arrived
		for i, step := range []time.Duration{40, 80, 600} {
			tt.Advance(step * time.Millisecond)
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("menu%d.png", i)))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if tt.HasText(open) {
		t.Fatal("Escape does not close the menu")
	}
}

// TestSidePanelOnWave: over the wave the page's panel is the PS3's: its sections named as a sentence starts, no
// button to close it but Escape while the keys are in it, and its time to read in the window's language (#698).
func TestSidePanelOnWave(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.SetSize(1400, 860)
	a.open(coll.Pages[0])
	a.settings.PanelOpen = true
	tt.Frame()
	tt.Advance(time.Second)
	if !a.onWave() {
		t.Skip("not over the wave")
	}
	if !tt.HasText(sentenceCase(locales.PanesContents())) || tt.HasText(locales.PanesContents()) {
		t.Fatalf("the sections are not named as sentences: %v", tt.Texts())
	}
	if _, ok := tt.Find(locales.CloseThePanel()); ok {
		t.Fatal("the panel has a button to close it")
	}
	if got := sentenceCase("İÇİNDEKİLER"); lang == "tr" && got != "İçindekiler" {
		t.Fatalf("sentenceCase: %q", got)
	}
}

// TestPagePanelBeside checks the side panel of a page by keys: its key opens it with the focus in it and the page's
// text moved over to make it room, Escape closes it first and goes back to the cross only with a second press (#698).
func TestPagePanelBeside(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.SetSize(1400, 860)
	a.open(coll.Pages[0])
	tt.Frame()
	tt.Advance(time.Second)
	if !a.onWave() {
		t.Skip("not over the wave")
	}
	before := a.pane().pageR
	a.panelKey()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !panelHadFocus {
		t.Fatal("the panel opened without the focus")
	}
	after := a.pane().pageR
	if want := before.W - a.panelWidth(); after.W > want+1 {
		t.Fatalf("the page keeps no room for the panel: %v, then %v", before, after)
	}
	tt.Key(0, ui.KeyDown) // to the next line of the panel, the focus staying in it
	tt.Frame()
	if !panelHadFocus {
		t.Fatal("↓ took the focus out of the panel")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(time.Second)
	if a.settings.PanelOpen || a.atHome(a.pane()) {
		t.Fatalf("the first Escape: panel open %v, home %v", a.settings.PanelOpen, a.atHome(a.pane()))
	}
	if a.pane().pageR.W < before.W-1 {
		t.Fatalf("the room stayed after the panel closed: %v", a.pane().pageR)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.atHome(a.pane()) {
		t.Fatal("the second Escape did not go back")
	}
}

// TestAddPropertyByKeys checks the dialog that adds a property with the keys alone: ⌥⌘P opens it from the page's
// text, ↓ goes from its name to its kind, its choices and its button, ↑ back, ← and → change the kind there, and
// Return on the button adds the property (#698).
func TestAddPropertyByKeys(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.SetSize(1200, 760)
	p := coll.Pages[0]
	a.open(p)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Key(ui.Alt|ui.Cmd, ui.KeyP)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !a.prop.open || a.prop.page != p {
		t.Fatalf("⌥⌘P did not open the dialog: %+v", a.prop)
	}
	tt.Type("Mood")
	if a.prop.name != "Mood" {
		t.Fatalf("the name did not take the keys: %q; name %v ekle %v", a.prop.name, tt.Focused(locales.CommonThePropertysName()), tt.Focused(locales.SlashGroupInsert()))
	}
	tt.Key(0, ui.KeyDown) // to the kind
	tt.Frame()
	was := a.prop.typ
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.prop.typ == was {
		t.Fatal("→ on the kind did not change it")
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if a.prop.typ != was || !a.prop.open {
		t.Fatalf("← on the kind: %d, want %d", a.prop.typ, was)
	}
	for range 3 { // past the choices, to the button
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		if a.xmb.band.btnNow {
			break
		}
	}
	if !a.xmb.band.btnNow {
		t.Fatal("↓ did not reach the button")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(500 * time.Millisecond)
	if a.prop.open {
		t.Fatalf("Return on the button did not add it: %q", a.prop.err)
	}
	found := false
	for _, pr := range p.Properties() {
		found = found || pr.Name == "Mood"
	}
	if !found {
		t.Fatal("the property was not added")
	}
}

// TestChoiceChipsByKeys checks the choices of a property by the keys alone: typed in and added with Return, reached
// from the empty field with ←, gone along with ← and →, taken away with ⌫, and the field again past the last (#698).
func TestChoiceChipsByKeys(t *testing.T) {
	a, tt, coll := viewsLibrary(t)
	tt.SetSize(1200, 760)
	a.open(coll.Pages[0])
	tt.Frame()
	tt.Advance(time.Second)
	a.addProp(coll.Pages[0])
	a.prop.typ = slices.IndexFunc(PropTypes, func(x struct{ Type, Name string }) bool { return x.Type == PropChoice })
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Type("Mood")
	if a.prop.name != "Mood" {
		t.Fatalf("the name has not the keys as the dialog opens: %q", a.prop.name)
	}
	tt.Key(0, ui.KeyDown) // the kind
	tt.Frame()
	tt.Key(0, ui.KeyDown) // the choices
	tt.Frame()
	for _, w := range []string{"calm", "busy", "late"} {
		tt.Type(w)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
	}
	if a.prop.options != "calm,busy,late" {
		t.Fatalf("the choices typed: %q (name %q, typ %d, tags %v)", a.prop.options, a.prop.name, a.prop.typ, tt.Texts())
	}
	tt.Key(0, ui.KeyLeft) // late
	tt.Frame()
	tt.Key(0, ui.KeyLeft) // busy
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.prop.options != "calm,late" {
		t.Fatalf("⌫ on busy: %q", a.prop.options)
	}
	tt.Key(0, ui.KeyRight) // from calm, where the focus went, to late
	tt.Frame()
	tt.Key(0, ui.KeyRight) // past the last: the field
	tt.Frame()
	tt.Type("new")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.prop.options != "calm,late,new" || !a.prop.open {
		t.Fatalf("typed after the chips: %q", a.prop.options)
	}
}

// TestPageHeadByKeys checks the page's head by the arrows: ↑ on the text's first line goes to the buttons under the
// title, ↑ again to a property's value and the title, ↓ back down and into the text; ⇧↵ on a value opens its menu
// (#698).
func TestPageHeadByKeys(t *testing.T) {
	a, tt := newTestApp(t, "gövde")
	pg := a.pane().page
	if _, err := pg.AddProperty("Yazar", PropText, nil); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	pn := a.pane()
	pn.doc.SetSelection(0, 0)
	pn.refocus = true
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyUp) // to the head's button, "Add a property"
	tt.Frame()
	if !tt.Focused(locales.CommonAddProperty()) {
		t.Fatalf("↑ on the first line did not go to the head's button (%d stops)", pn.head.n)
	}
	if tt.HasText("Kapak resmi ekle") || tt.HasText("Add a cover image") || tt.HasText("Yazar") == false {
		t.Fatal("the head shows the cover's button, or the empty value does not say its property's name (#722)")
	}
	tt.Key(0, ui.KeyUp) // the property's value
	tt.Frame()
	if !tt.Focused(locales.PropsValueLabel("Yazar")) {
		t.Fatal("↑ did not reach the property")
	}
	tt.Type("Tolstoy")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Frame()
	if pg.Props[pg.Prop("yazar").ID] != "Tolstoy" {
		t.Fatalf("the value typed: %v, head %+v, screen %+v", pg.Props, pn.head, a.xmb.current())
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if !a.ctx.open {
		t.Fatal("⇧↵ on the value did not open its menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	tt.Key(0, ui.KeyUp) // the title
	tt.Frame()
	if !pn.titleFocused {
		t.Fatal("↑ from the property did not go to the title")
	}
}

// TestTitleDownByKeys checks ↓ in the title: the area takes the arrows itself, and ↓ on its last line still goes on
// to the buttons under it, and past them into the text (#713).
func TestTitleDownByKeys(t *testing.T) {
	a, tt := newTestApp(t, "gövde\n\nikinci")
	tt.Frame()
	tt.Advance(time.Second)
	pn := a.pane()
	pn.doc.SetSelection(3, 3)
	pn.refocus = true
	tt.Frame()
	tt.Frame()
	key := func(k ui.Key) {
		tt.Key(0, k)
		tt.Frame()
		tt.Frame()
	}
	for range 3 { // the buttons under the title, the one beside, the title
		key(ui.KeyUp)
	}
	if !pn.titleFocused {
		t.Fatalf("↑ did not reach the title (stop %d of %d)", pn.head.at, pn.head.n)
	}
	key(ui.KeyDown)
	if pn.titleFocused || pn.head.at != 1 {
		t.Fatalf("↓ in the title stayed in it (stop %d)", pn.head.at)
	}
	key(ui.KeyDown)
	key(ui.KeyDown)
	if !pn.focused {
		t.Fatalf("↓ past the head's buttons did not go into the text (stop %d)", pn.head.at)
	}
}

// TestBlockMoveByKeys checks blocks moved by the keys as lines in VS Code: ⌥↑ and ⌥↓ move the block the caret is in
// at once, the caret with it, and nothing past the first; with a selection over two blocks, both move and stay
// selected.
func TestBlockMoveByKeys(t *testing.T) {
	a, tt := newTestApp(t, "one\n\ntwo\n\nthree\n")
	tt.Frame()
	tt.Advance(time.Second)
	pn := a.pane()
	at := pn.doc.Text().Len() - 2 // in "three"
	pn.doc.SetSelection(at, at)
	pn.refocus = true
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Alt, ui.KeyUp)
	tt.Frame()
	if got := pn.doc.Text().String(); got != "one\nthree\ntwo" {
		t.Fatalf("⌥↑ did not move the block up at once: %q", got)
	}
	if _, c := pn.doc.Selection(); c != 7 {
		t.Fatalf("the caret did not go with the block: %d", c)
	}
	tt.Key(ui.Alt, ui.KeyUp)
	tt.Key(ui.Alt, ui.KeyUp) // the first: it stays
	tt.Frame()
	if got := pn.doc.Text().String(); got != "three\none\ntwo" || a.atHome(pn) {
		t.Fatalf("⌥↑ twice more: %q, home %v", got, a.atHome(pn))
	}
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Frame()
	if got := pn.doc.Text().String(); got != "one\nthree\ntwo" {
		t.Fatalf("⌥↓: %q", got)
	}
	pn.doc.SetSelection(1, 7) // from "one" into "three"
	tt.Key(ui.Alt, ui.KeyDown)
	tt.Frame()
	if got := pn.doc.Text().String(); got != "two\none\nthree" {
		t.Fatalf("⌥↓ over a selection of two blocks: %q", got)
	}
	if an, c := pn.doc.Selection(); an != 5 || c != 11 || pn.doc.Text().Slice(an, c).String() != "ne\nthr" {
		t.Fatalf("the selection did not go with the blocks: %d,%d", an, c)
	}
}

// TestTitleHugsItsWords: the page's title is as wide as its words, for its flight from the cross (#721), while its
// room is the page's width, and a click past its words still goes into it.
func TestTitleHugsItsWords(t *testing.T) {
	a, tt := newTestApp(t, "gövde\n")
	tt.Frame()
	tt.Advance(time.Second)
	pn := a.pane()
	r, ok := tt.Find(locales.CommonTitle())
	if !ok {
		t.Fatal("no title")
	}
	if pn.titleW < 400 || r.W > pn.titleW/2 {
		t.Fatalf("the title is %v wide in a room of %v", r.W, pn.titleW)
	}
	tt.ClickAt(r.X+r.W+80, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
	if !pn.titleFocused {
		t.Fatal("a click past the title's words did not go into it")
	}
}
