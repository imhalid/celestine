package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/imhalid/celestine/locales"
)

func TestTasksOf(t *testing.T) {
	p := &Page{}
	got := tasksOf(p, "- [ ] bir [[Sayfa|ad]] görevi\n- [x] bitti\ntext\n  * [X] iç\n```\n- [ ] kodda\n```\n- [ ]\n1. [ ] numaralı")
	// a numbered task is a task too, as the page reads it (#536)
	if len(got) != 4 || got[0].text != "bir ad görevi" || got[0].done || !got[1].done || got[1].line != 1 || !got[2].done || got[2].line != 3 || got[3].text != "numaralı" || got[3].line != 8 {
		t.Fatalf("%+v", got)
	}
}

// TestTaskView: the tasks of every page are in the cross's column, the open ones in a folder of it; ticking one
// writes its page, open or not, and it goes to the done ones (#698).
func TestTaskView(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] ilk görev\n- [x] yapılmış\n\nmetin\n")
	tt.SetSize(1100, 800)
	other, _ := a.pane().page.Coll.NewPage(nil, "Öteki")
	other.SaveText("- [ ] öteki görev\n")
	a.linksStale()
	a.links.built = time.Time{}
	tt.Frame()
	crossTo(t, a, tt, "tasks", msg("tasks_open"))
	if !tt.HasText("ilk görev") || !tt.HasText("öteki görev") || tt.HasText("yapılmış") {
		t.Fatalf("the open ones: %v", tt.Texts())
	}
	// ticked in a page that is not open: its file
	crossAct(t, a, tt, "öteki görev")
	a.toggling.Wait()
	tt.Advance(300 * time.Millisecond)
	if body, _ := other.Text(); !strings.Contains(body, "- [x] öteki görev") {
		t.Fatalf("file: %q", body)
	}
	if tt.HasText("öteki görev") {
		t.Fatal("a done task stays in the open ones")
	}
	// ticked in the page that is open: the file and the editor's text
	crossAct(t, a, tt, "ilk görev")
	a.toggling.Wait()
	tt.Advance(300 * time.Millisecond)
	body, _ := a.pane().page.Text()
	src, _ := os.ReadFile(a.pane().page.File())
	if !strings.Contains(body, "- [x] ilk görev") || len(src) == 0 {
		t.Fatalf("file: %q", body)
	}
	if md := a.pageMarkdown(a.pane().page, a.pane().doc.Text()); !strings.Contains(md, "- [x] ilk görev") {
		t.Fatalf("the editor's text: %q", md)
	}
	if !a.lib.Collections[0].Pages[0].Modified.IsZero() && a.pane().dirty {
		t.Fatal("left dirty")
	}
	// the done ones
	crossTo(t, a, tt, "tasks", msg("tasks_done"))
	if !tt.HasText("ilk görev") || !tt.HasText("yapılmış") || !tt.HasText("öteki görev") {
		t.Fatalf("done: %v", tt.Texts())
	}
	// the command and a place go to the column
	a.open(other)
	a.openTasks()
	if !a.atHome(a.pane()) || a.pane().crossCat != "tasks" {
		t.Fatalf("the command: screen %v, %q", a.pane().screen, a.pane().crossCat)
	}
	a.open(other)
	if got := a.goTo(place{"tasks", ""}); !got || a.pane().crossCat != "tasks" || !a.atHome(a.pane()) {
		t.Fatal("no place")
	}
}

// TestTickingKeepsTheOrder: ticking a task off writes its page, which changes it last, and its tasks stay where
// they were in the view; opened again, the view sorts the pages as they are then.
func TestTickingKeepsTheOrder(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] ilk görev\n")
	other, _ := a.pane().page.Coll.NewPage(nil, "Öteki")
	other.SaveText("- [ ] öteki görev\n")
	other.Modified = a.pane().page.Modified.Add(time.Hour) // changed last: first
	a.openTasks()
	tt.Frame()
	pages := func() []*Page {
		var out []*Page
		for _, k := range a.allTasks(true) {
			if len(out) == 0 || out[len(out)-1] != k.page {
				out = append(out, k.page)
			}
		}
		return out
	}
	before := pages()
	if len(before) != 2 || before[0] != other {
		t.Fatalf("not the one changed last first: %v", before)
	}
	for _, k := range a.allTasks(true) {
		if k.page == a.pane().page {
			a.toggleTask(k)
		}
	}
	a.pane().page.Modified = other.Modified.Add(time.Hour) // as the save makes it, whatever the clock
	if after := pages(); after[0] != before[0] || after[1] != before[1] {
		t.Fatalf("ticked, the order changed: %v, was %v", after, before)
	}
	a.openTasks()
	if again := pages(); again[0] != a.pane().page {
		t.Fatalf("opened again, not the one changed last first: %v", again)
	}
}

// TestTaskDue: a day named in a task is its day; the filter groups by it.
func TestTaskDue(t *testing.T) {
	p := &Page{}
	got := tasksOf(p, "- [ ] rapor [[2026-11-10]] bitir\n- [ ] günsüz\n- [ ] [[Sayfa]] bak")
	if got[0].text != "rapor  bitir" && got[0].text != "rapor bitir" {
		t.Fatalf("text %q", got[0].text)
	}
	if got[0].due.Format("2006-01-02") != "2026-11-10" || !got[1].due.IsZero() || got[2].text != "Sayfa bak" {
		t.Fatalf("%+v", got)
	}
	now := time.Date(2026, 11, 5, 15, 0, 0, 0, time.UTC) // a Thursday
	day := func(s string) taskItem { d, _ := parseDay(s); return taskItem{due: d} }
	for _, tc := range []struct {
		due   string
		group int
		want  bool
	}{
		{"2026-11-05", 1, true}, {"2026-11-06", 1, false},
		{"2026-11-08", 2, true}, {"2026-11-09", 2, false}, {"2026-11-04", 2, false},
		{"2026-11-04", 3, true}, {"2026-11-05", 3, false},
	} {
		if dueMatches(day(tc.due), tc.group, now) != tc.want {
			t.Errorf("%s in group %d: want %v", tc.due, tc.group, tc.want)
		}
	}
	if dueMatches(taskItem{}, 1, now) || !dueMatches(taskItem{}, 0, now) {
		t.Error("a task without a day")
	}
}

// TestTaskGoesToItsLine: a task's option opens its page with the caret on it.
func TestTaskGoesToItsLine(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] ilk\n\nmetin\n\n- [ ] ikinci [[2026-11-10]]\n- [ ] üçüncü\n")
	other, _ := a.pane().page.Coll.NewPage(nil, "Öteki")
	other.SaveText("başka\n")
	a.open(other)
	a.linksStale()
	a.links.built = time.Time{}
	tt.Frame()
	crossTo(t, a, tt, "tasks", msg("tasks_open"))
	if err := tt.RightClick("üçüncü"); err != nil { // its options
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(msg("cross_goToTask")); err != nil {
		t.Fatal(err, crossOptions(a))
	}
	tt.Advance(300 * time.Millisecond)
	if a.pane().page.Title != "Sayfa" || a.pane().screen != screenPage {
		t.Fatalf("page %q", a.pane().page.Title)
	}
	_, caret := a.pane().doc.Selection()
	ps, pe := a.pane().doc.Text().ParagraphRange(caret)
	if got := a.pane().doc.Text().Slice(ps, pe).String(); got != "üçüncü" {
		t.Fatalf("the caret is in %q", got)
	}
}

func TestParseEvery(t *testing.T) {
	for in, want := range map[string]string{
		"çöp every:week":    "her hafta",
		"vitamin her:2gün":  "her 2 günde",
		"kira EVERY:month":  "her ay",
		"rapor her:3hafta":  "her 3 haftada",
		"yılbaşı every:yıl": "her yıl",
	} {
		r, ok := parseEvery(in)
		if !ok || r.label() != want {
			t.Errorf("%q: %v %q, want %q", in, ok, r.label(), want)
		}
	}
	if _, ok := parseEvery("her gün bir şey"); ok {
		t.Error("a word is not a recurrence")
	}
	p := &Page{}
	k := tasksOf(p, "- [ ] çöpü çıkar [[2026-11-05]] every:hafta")
	if len(k) != 1 || k[0].text != "çöpü çıkar" || k[0].every != "her hafta" || k[0].due.IsZero() {
		t.Fatalf("%+v", k)
	}
}

// TestRecurringTask: ticking a task that comes again leaves it done and makes
// the next one, a period on from its day (or from today, when it has none).
func TestRecurringTask(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] çöpü çıkar [[2026-11-05]] every:hafta\n- [ ] vitamin her:2gün\n- [ ] bir kez\n")
	a.clock = func() time.Time { return time.Date(2026, 11, 5, 14, 0, 0, 0, time.UTC) }
	a.linksStale()
	a.links.built = time.Time{}
	tt.Frame()
	tasks := a.allTasks(true)
	var weekly, daily taskItem
	for _, k := range tasks {
		switch k.text {
		case "çöpü çıkar":
			weekly = k
		case "vitamin":
			daily = k
		}
	}
	a.toggleTask(weekly)
	a.links.built = time.Time{}
	a.linksStale()
	for _, k := range a.allTasks(true) { // the lines moved: they are read again, as the view reads them
		if k.text == "vitamin" {
			daily = k
		}
	}
	a.toggleTask(daily)
	body, _ := a.pane().page.Text()
	for _, want := range []string{
		"- [x] çöpü çıkar [[2026-11-05]]\n",
		"- [ ] çöpü çıkar [[2026-11-12]] every:hafta",
		"- [x] vitamin\n",
		"- [ ] vitamin [[2026-11-07]] her:2gün",
		"- [ ] bir kez",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("no %q in:\n%s", want, body)
		}
	}
	// a plain task is only ticked
	for _, k := range a.allTasks(true) {
		if k.text == "bir kez" {
			a.toggleTask(k)
		}
	}
	if body, _ = a.pane().page.Text(); !strings.Contains(body, "- [x] bir kez") || strings.Count(body, "bir kez") != 1 {
		t.Fatalf("%s", body)
	}
}

// TestRecurringInText: a task ticked in the page's own text comes again too.
func TestRecurringInText(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] çöpü çıkar [[2026-11-05]] every:hafta\n- [ ] başka\n")
	a.clock = func() time.Time { return time.Date(2026, 11, 5, 14, 0, 0, 0, time.UTC) }
	tt.Frame()
	a.pane().doc.ToggleChecked(0)
	tt.Frame()
	a.save()
	md := a.pageMarkdown(a.pane().page, a.pane().doc.Text())
	if !strings.Contains(md, "- [x] çöpü çıkar [[2026-11-05]]\n") || !strings.Contains(md, "- [ ] çöpü çıkar [[2026-11-12]] every:hafta\n") || !strings.Contains(md, "- [ ] başka") {
		t.Fatalf("%q", md)
	}
	a.save()
	if again := a.pageMarkdown(a.pane().page, a.pane().doc.Text()); again != md {
		t.Fatalf("it rolls on again:\n%q\n%q", md, again)
	}
}

// TestRecurringMonthEnd verifies month-end and leap-year recurrence clamping.
func TestRecurringMonthEnd(t *testing.T) {
	loc := time.UTC
	jan31 := time.Date(2026, 1, 31, 9, 0, 0, 0, loc)
	if got := (recur{n: 1, unit: "month"}).next(jan31); got != time.Date(2026, 2, 28, 9, 0, 0, 0, loc) {
		t.Fatalf("2026-01-31 + 1 month = %s, want 2026-02-28", got.Format("2006-01-02"))
	}
	feb29 := time.Date(2024, 2, 29, 9, 0, 0, 0, loc)
	if got := (recur{n: 1, unit: "year"}).next(feb29); got != time.Date(2025, 2, 28, 9, 0, 0, 0, loc) {
		t.Fatalf("2024-02-29 + 1 year = %s, want 2025-02-28", got.Format("2006-01-02"))
	}
	// ticked off month after month, it comes back to the 31st: the day it is meant for is kept while it is cut (#214)
	line := "- [x] kira [[2026-01-31]] every:month"
	var days []string
	for _, now := range []time.Time{time.Date(2026, 2, 1, 9, 0, 0, 0, loc), time.Date(2026, 3, 1, 9, 0, 0, 0, loc), time.Date(2026, 4, 1, 9, 0, 0, 0, loc), time.Date(2026, 5, 1, 9, 0, 0, 0, loc)} {
		next, ok := comesAgain(line, now)
		if !ok {
			t.Fatalf("no next of %q", line)
		}
		days = append(days, next)
		line = strings.Replace(next, "[ ]", "[x]", 1)
	}
	want := []string{"- [ ] kira [[2026-02-28]] every:month@31", "- [ ] kira [[2026-03-31]] every:month", "- [ ] kira [[2026-04-30]] every:month@31", "- [ ] kira [[2026-05-31]] every:month"}
	if !slices.Equal(days, want) {
		t.Fatalf("month after month:\n%q\nwant\n%q", days, want)
	}
	if next, _ := comesAgain("- [x] doğum günü [[2024-02-29]] her:yıl", time.Date(2024, 3, 1, 0, 0, 0, 0, loc)); next != "- [ ] doğum günü [[2025-02-28]] her:yıl@29" {
		t.Fatalf("a leap day: %q", next)
	}
}

// A library of thousands of tasks builds only the rows in view of the cross's column, and the tasks are still all
// there: End goes to the last.
func TestTasksViewBuildsOnlyWhatShows(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := lib.NewCollection("K")
	for i := 0; i < 40; i++ {
		p, _ := c.NewPage(nil, fmt.Sprintf("Sayfa %02d", i))
		var b strings.Builder
		for j := 0; j < 100; j++ {
			fmt.Fprintf(&b, "- [ ] görev %02d-%03d\n", i, j)
		}
		p.SaveText(b.String())
	}
	a := newApp(lib)
	tt := ui.NewTester(a.view, 1000, 700)
	crossTo(t, a, tt, "tasks")
	crossChoose(t, a, tt, msg("tasks_open"))
	if !tt.HasText(locales.CrossTaskCount(4000)) { // the open ones, under their folder
		t.Fatalf("not 4000 tasks: %v", tt.Texts())
	}
	crossOpen(t, a, tt, msg("tasks_open"))
	built := 0
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "görev ") {
			built++
		}
	}
	if built == 0 || built > 40 || a.pane().crossBuilt > 40 {
		t.Fatalf("%d tasks built of 4000 (%d rows)", built, a.pane().crossBuilt)
	}
	first := a.pane().crossChosen
	press(tt, ui.KeyEnd)
	if last := a.pane().crossChosen; !strings.HasPrefix(last, "görev ") || last == first || !tt.HasText(last) || tt.HasText(first) {
		t.Fatalf("End did not go to the last: %q from %q", last, first)
	}
}

// The open tasks are also in folders of their collections.
func TestTasksByCollection(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k1, _ := lib.NewCollection("Kitaplar")
	k2, _ := lib.NewCollection("Projeler")
	p1, _ := k1.NewPage(nil, "Dune")
	p2, _ := k2.NewPage(nil, "Ev tadilatı")
	p1.SaveText("- [ ] baharat siparişi\n- [ ] kapak tartışması\n")
	p2.SaveText("- [ ] boya al\n- [ ] kapak ölç\n")
	a := newApp(lib)
	tt := ui.NewTester(a.view, 1100, 760)
	crossTo(t, a, tt, "tasks", msg("cross_byCollection"))
	if !tt.HasText("Kitaplar") || !tt.HasText("Projeler") {
		t.Fatalf("no collections: %v", tt.Texts())
	}
	crossOpen(t, a, tt, "Projeler")
	if tt.HasText("baharat siparişi") || tt.HasText("kapak tartışması") || !tt.HasText("boya al") || !tt.HasText("kapak ölç") {
		t.Fatalf("Projeler's: %v", tt.Texts())
	}
}

// A box ticked in the text leaves the page where it is: the caret may be far away (here at the end),
// and an edit that moves nothing does not take the page to it.
func TestTickingABoxKeepsThePage(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "Satır %d\n\n", i)
	}
	b.WriteString("- [ ] bir\n- [ ] iki\n- [ ] üç\n")
	a, tt := newTestApp(t, b.String())
	tt.SetSize(1200, 700)
	tt.Advance(400 * time.Millisecond)
	a.pane().pageScroll.Y = 0
	tt.Advance(200 * time.Millisecond)
	at := strings.Index(a.pane().doc.Text().String(), "iki")
	a.pane().doc.ToggleChecked(at)
	tt.Advance(600 * time.Millisecond)
	if a.pane().pageScroll.Y != 0 {
		t.Fatalf("the page went to %v", a.pane().pageScroll.Y)
	}
	if !strings.Contains(a.pane().doc.Text().String(), "iki") {
		t.Fatal("the task is gone")
	}
}

// TestTaskKinds: a task knows its kind from its box, and the cross has a folder of the open tasks of each kind.
func TestTaskKinds(t *testing.T) {
	got := tasksOf(&Page{}, "- [!] acil\n- [/] sürüyor\n- [ ] düz\n- [x] bitti\n- [?] soru\n")
	kinds := []string{}
	for _, k := range got {
		kinds = append(kinds, taskKindKey(k))
	}
	if strings.Join(kinds, ",") != "important,progress,plain,plain,question" || got[3].kind != "" || !got[3].done {
		t.Fatalf("%v", kinds)
	}
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k1, _ := lib.NewCollection("İş")
	p1, _ := k1.NewPage(nil, "Plan")
	p1.SaveText("- [!] faturayı öde\n- [/] raporu yaz\n- [ ] çiçekleri sula\n")
	a := newApp(lib)
	tt := ui.NewTester(a.view, 1100, 1200) // tall enough for the folder's row
	crossTo(t, a, tt, "tasks", msg("cross_byKind"))
	for kind, want := range map[string]string{"importantTask": "faturayı öde", "taskInProgress": "raporu yaz", "tasks_plainTask": "çiçekleri sula"} {
		crossOpen(t, a, tt, msg(kind))
		n := 0
		for _, s := range []string{"faturayı öde", "raporu yaz", "çiçekleri sula"} {
			if tt.HasText(s) {
				n++
			}
		}
		if n != 1 || !tt.HasText(want) {
			t.Fatalf("%s: %v", kind, tt.Texts())
		}
		press(tt, ui.KeyEscape) // out of it
	}
}

// Ticking a task from the Tasks view, a quick note and a tag renamed change the body where they must and nothing
// else: a starred task, an alignment, empty lines and underline stay as they were (#123).
func TestBodyEditsKeepTheRest(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	p := a.pane().page
	star := richtext.ParagraphStyle{List: richtext.Tasks, ID: taskIDPrefix + "star"}
	under := richtext.Attributes{Underline: true}
	rich := func(firstDone bool) richtext.Text {
		task := richtext.ParagraphStyle{List: richtext.Tasks, Checked: firstDone}
		return richtext.TextOf(
			richtext.Paragraph{Style: task, Runs: []richtext.Run{{Text: "işaretlenecek #fikir"}}},
			richtext.Paragraph{Style: star, Runs: []richtext.Run{{Text: "yıldızlı"}}},
			richtext.Paragraph{},
			richtext.Paragraph{},
			richtext.Paragraph{Style: richtext.ParagraphStyle{Align: ui.Center}, Runs: []richtext.Run{{Text: "ortada "}, {Text: "altı çizili", Attributes: under}}},
		)
	}
	if err := p.Save(encodeBody(rich(false))); err != nil {
		t.Fatal(err)
	}
	a.takeOutside(p)
	body, _ := p.Text()
	a.toggleTask(tasksOf(p, body)[0])
	got, _ := p.Body()
	if want := encodeBody(rich(true)); got != want {
		t.Fatalf("ticked:\n%s\nwant\n%s", got, want)
	}
	if n, err := a.renameTag("fikir", "plan"); err != nil || n != 1 {
		t.Fatalf("renamed %d: %v", n, err)
	}
	got, _ = p.Body()
	if want := strings.Replace(encodeBody(rich(true)), "#fikir", "#plan", 1); got != want {
		t.Fatalf("renamed:\n%s\nwant\n%s", got, want)
	}
	before := got
	got = appendBody(before, importMarkdown("yeni not\n"))
	if !strings.HasPrefix(got, strings.TrimSuffix(before, "]")) || !strings.Contains(got, "yeni not") {
		t.Fatalf("appended:\n%s", got)
	}
}

// TestTasksGlide: a task ticked off leaves the open ones, and the rows under it glide up to their places, no frame
// moving them far (#577).
func TestTasksGlide(t *testing.T) {
	a, tt := newTestApp(t, "- [ ] birinci\n- [ ] ikinci\n- [ ] üçüncü\n- [ ] dördüncü\n")
	tt.SetSize(1100, 800)
	a.linksStale()
	a.links.built = time.Time{}
	tt.Frame()
	crossTo(t, a, tt, "tasks", msg("tasks_open"))
	crossChoose(t, a, tt, "ikinci")
	from, ok := tt.Find("dördüncü")
	if !ok {
		t.Fatalf("no row: %v", tt.Texts())
	}
	if err := tt.Click("ikinci"); err != nil {
		t.Fatal(err)
	}
	ys := []float32{from.Y}
	for range 60 {
		tt.Advance(8 * time.Millisecond)
		if r, ok := tt.Find("dördüncü"); ok {
			ys = append(ys, r.Y)
		}
	}
	end := ys[len(ys)-1]
	if end >= from.Y {
		t.Fatalf("the row did not go up: %v to %v", from.Y, end)
	}
	jump := float32(0)
	for i := 1; i < len(ys); i++ {
		jump = max(jump, ys[i-1]-ys[i])
	}
	if jump > (from.Y-end)/2 {
		t.Fatalf("a frame moved the row %v (%v to %v): %v", jump, from.Y, end, ys)
	}
}

// TestTaskCoin: with the cross moving, a task ticked from it is not ticked at once: its mark turns as a coin, its face
// the ticked one past the turn's middle, and the task is ticked once the turn and its row's fading are over.
func TestTaskCoin(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	tt.SetSize(1100, 800)
	other, _ := a.pane().page.Coll.NewPage(nil, "Öteki")
	other.SaveText("- [ ] para\n")
	a.linksStale()
	a.links.built = time.Time{}
	tt.Frame()
	var k taskItem
	for _, x := range a.allTasks(true) {
		if x.text == "para" {
			k = x
		}
	}
	crossShaders = true
	a.crossTick(k)
	crossShaders = false
	if a.coin.key != "task:"+taskKey(k) || !a.coin.done {
		t.Fatalf("no coin: %+v", a.coin)
	}
	tt.Frame()
	if body, _ := other.Text(); strings.Contains(body, "[x]") {
		t.Fatal("ticked before its mark turned")
	}
	f := coinFrame{turned: true, done: true}
	if it := f.face(crossItem{glyph: iconTaskOpen}); it.glyph != iconTask || it.tint == nil {
		t.Fatal("the turned face is not the ticked one")
	}
	tt.Advance(coinTime + 100*time.Millisecond)
	tt.Frame()
	a.toggling.Wait()
	if body, _ := other.Text(); !strings.Contains(body, "- [x] para") || a.coin.key != "" {
		t.Fatalf("not ticked after its turn: %q", body)
	}
}
