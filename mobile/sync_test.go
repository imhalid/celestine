package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imhalid/celestine/internal/account"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/mobile/locales"
)

// memSecrets is a secret store of a map.
type memSecrets map[string][]byte

func (m memSecrets) Get(name string) ([]byte, error) {
	if v, ok := m[name]; ok {
		return v, nil
	}
	return nil, errors.New("none")
}
func (m memSecrets) Set(name string, v []byte) error { m[name] = v; return nil }
func (m memSecrets) Delete(name string) error        { delete(m, name); return nil }

// waitFor waits for cond, which a goroutine of the app makes true, at most a minute.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("waited for %s", what)
}

// The phone signs in to an account a computer syncs with and the two libraries become one: a page the computer wrote
// comes to the phone, end-to-end encrypted on the way, the phone's journal and a note it writes go to the computer,
// and nothing conflicts (#634). It needs the sync Worker on this machine (scripts/worker-test.sh).
func TestSyncLive(t *testing.T) {
	base, admin := os.Getenv("CELESTINE_SYNC_URL"), os.Getenv("CELESTINE_ADMIN_TOKEN")
	if base == "" || admin == "" {
		t.Skip("CELESTINE_SYNC_URL and CELESTINE_ADMIN_TOKEN are not set")
	}
	library.AllowHTTP = strings.HasPrefix(base, "http://")
	defer func() { library.AllowHTTP = false }()
	old := secrets
	secrets = memSecrets{}
	defer func() { secrets = old }()

	email, pass := fmt.Sprintf("telefon-%d@example.com", time.Now().UnixNano()), "telefon-parola-1"
	token, key := register(t, base, admin, email, pass)

	// the computer: a library with a journal today page AND an unrelated collection, synced up
	desk := t.TempDir()
	dlib, err := library.OpenLibraryIn(library.OSFS{}, desk)
	if err != nil {
		t.Fatal(err)
	}
	dj, _ := dlib.NewCollection("Günlük")
	dj.Journal = true
	dj.Save()
	today := startOfDay(time.Now())
	dj.Creating = true
	dp, _ := dj.NewPage(nil, today.Format("2006-01-02"))
	dj.Creating = false
	dp.Props = map[string]string{journalDayKey: today.Format("2006-01-02")}
	dp.SaveText("Bilgisayarda yazıldı")
	dc, _ := dlib.NewCollection("Masaüstü")
	other, _ := dc.NewPage(nil, "Çekilmemeli")
	other.SaveText("Sadece masaüstü")
	dstate := &library.SyncState{Bases: library.DirBases{Root: filepath.Join(t.TempDir(), "bases")}}
	dsync := func() library.SyncResult {
		r, err := library.NewEncRemote(library.NewHTTPRemote(base, token), key)
		if err != nil {
			t.Fatal(err)
		}
		res, err := library.SyncCounted(library.OSFS{}, desk, r, dstate, map[string]bool{".git": true}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := dsync(); res.Pushed == 0 {
		t.Fatalf("the computer sent nothing: %+v", res)
	}

	// the phone signs in and syncs
	a, _ := newTestApp(t)
	a.settings.SyncURL = base
	a.sy.email, a.sy.pass = email, pass
	a.signIn()
	waitFor(t, "the sign-in", func() bool { return !a.sy.signing })
	if !a.signedIn() || a.sy.signErr != "" {
		t.Fatalf("not signed in: %q", a.sy.signErr)
	}
	waitFor(t, "the first pass", func() bool { return !a.sy.busy })
	if a.sy.err != "" {
		t.Fatalf("pass: %s", a.sy.err)
	}
	got := a.todayPage()
	if got == nil || !strings.Contains(plainOf(got), "Bilgisayarda yazıldı") {
		t.Fatalf("today's journal page did not come: %v", a.allPages())
	}
	if a.lib.PageByID(other.ID) != nil {
		t.Fatalf("non-journal desktop page should not be pulled onto the phone")
	}

	// the phone edits today's page; the computer gets it and keeps its non-journal page intact
	got.SaveText("Bilgisayarda yazıldı\nTelefonda yazıldı")
	a.syncNow()
	waitFor(t, "the second pass", func() bool { return !a.sy.busy })
	if res := dsync(); res.Pulled == 0 || len(res.Conflicts) > 0 {
		t.Fatalf("the computer's pass: %+v", res)
	}
	dlib, _ = library.OpenLibraryIn(library.OSFS{}, desk)
	if p := dlib.PageByID(dp.ID); p == nil {
		t.Fatal("the phone's edit did not come to the computer")
	} else if md, _ := p.Text(); !strings.Contains(md, "Telefonda yazıldı") {
		t.Fatalf("the phone's page came as %q", md)
	}
	if dlib.PageByID(other.ID) == nil {
		t.Fatal("desktop's non-journal page was deleted by selective mobile sync")
	}

	a.signOut()
	if a.signedIn() || len(secrets.(memSecrets)) != 0 {
		t.Fatal("signed out, the secrets stayed")
	}
}

// register opens an account on the Worker at base, as its administrator approves one, as the computer opens it.
func register(t *testing.T, base, admin, email, pass string) (token string, key []byte) {
	t.Helper()
	call := func(method, path string, in, out any) {
		var body io.Reader
		if in != nil {
			b, _ := json.Marshal(in)
			body = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, base+path, body)
		req.Header.Set("Authorization", "Bearer "+admin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, raw)
		}
		if out != nil {
			json.Unmarshal(raw, out)
		}
	}
	var added struct {
		ID int `json:"id"`
	}
	call("POST", "/api/admin/waitlist", map[string]string{"email": email}, &added)
	var approved struct {
		Code string `json:"code"`
	}
	call("POST", fmt.Sprintf("/api/admin/waitlist/%d/approve", added.ID), struct{}{}, &approved)
	token, key, err := account.New(base, nil, func() string { return "Masaüstü" }).Register(email, pass, approved.Code)
	if err != nil {
		t.Fatal(err)
	}
	return token, key
}

// TestMobileSelectiveSync verifies that Android's selective sync pulls ONLY collection metadata and today's journal
// page.json (even with a localized journal name and custom JournalFormat), skipping past days, other collections'
// pages, images/covers, and the .files vault — while never deleting skipped files on the remote and still pushing
// offline edits written before midnight rollover.
func TestMobileSelectiveSync(t *testing.T) {
	remoteDir := t.TempDir()
	remote := library.DirRemote{Root: remoteDir}
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)
	past := time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local)

	// Desktop creates a rich library: localized Turkish journal with custom format, past day, today + cover image,
	// another collection with pages + image, and a binary vault entry.
	desk := t.TempDir()
	dlib, err := library.OpenLibraryIn(library.OSFS{}, desk)
	if err != nil {
		t.Fatal(err)
	}
	dj, err := dlib.NewCollection("Günlük")
	if err != nil {
		t.Fatal(err)
	}
	dj.Journal = true
	dj.JournalFormat = "D MMMM YYYY"
	if err := dj.Save(); err != nil {
		t.Fatal(err)
	}
	dj.Creating = true
	pastPage, err := dj.NewPage(nil, formatDayIn(locales.In("tr"), dj.JournalFormat, past))
	dj.Creating = false
	if err != nil {
		t.Fatal(err)
	}
	pastPage.Props = map[string]string{journalDayKey: "2026-11-01"}
	if err := pastPage.SaveText("Eski günlük notu"); err != nil {
		t.Fatal(err)
	}
	dj.Creating = true
	todayPage, err := dj.NewPage(nil, formatDayIn(locales.In("tr"), dj.JournalFormat, now))
	dj.Creating = false
	if err != nil {
		t.Fatal(err)
	}
	todayPage.Props = map[string]string{journalDayKey: "2026-12-09"}
	if err := todayPage.SaveText("Bugünün notu"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(todayPage.Dir, "kapak-20261209.png"), []byte("FAKEPNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	notes, err := dlib.NewCollection("Notlar")
	if err != nil {
		t.Fatal(err)
	}
	notePage, err := notes.NewPage(nil, "Gizli Not")
	if err != nil {
		t.Fatal(err)
	}
	if err := notePage.SaveText("Bu telefona gelmemeli"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notePage.Dir, "ek.png"), []byte("ATTACH"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := dlib.AddToVault("arsiv.bin", "", []byte("BIGVAULTPAYLOAD"), now); err != nil {
		t.Fatal(err)
	}

	dstate := &library.SyncState{Bases: library.DirBases{Root: filepath.Join(t.TempDir(), "dbases")}}
	if res, err := library.SyncCounted(library.OSFS{}, desk, remote, dstate, map[string]bool{".git": true}, now); err != nil || res.Pushed == 0 {
		t.Fatalf("desktop push: %+v err=%v", res, err)
	}

	// Fresh phone syncs selectively.
	phoneDir := t.TempDir()
	phoneLibDir := filepath.Join(phoneDir, "library")
	if err := os.MkdirAll(phoneLibDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pstate := &library.SyncState{Bases: library.DirBases{Root: filepath.Join(phoneDir, "bases")}}
	makeRemote := func() (library.Remote, error) { return remote, nil }
	res, err := syncOneDay(library.OSFS{}, phoneLibDir, makeRemote, pstate, now)
	if err != nil {
		t.Fatalf("phone selective sync failed: %v", err)
	}
	if res.Pulled == 0 {
		t.Fatalf("phone pulled nothing: %+v", res)
	}

	plib, err := library.OpenLibraryIn(library.OSFS{}, phoneLibDir)
	if err != nil {
		t.Fatal(err)
	}
	// Today's page MUST be present on the phone.
	gotToday := plib.PageByID(todayPage.ID)
	if gotToday == nil {
		t.Fatalf("today's journal page was not pulled onto phone; collections=%+v", plib.Collections)
	}
	if md, _ := gotToday.Text(); !strings.Contains(md, "Bugünün notu") {
		t.Fatalf("today's content = %q", md)
	}
	// Past journal day, non-journal collection, cover image, attachment, and vault MUST NOT exist on the phone.
	if len(plib.Collections) != 1 || plib.Collections[0].Name != "Günlük" {
		t.Fatalf("expected only Günlük collection on phone, got %+v", plib.Collections)
	}
	if plib.PageByID(pastPage.ID) != nil {
		t.Fatal("past journal day should not have been pulled onto phone")
	}
	if plib.PageByID(notePage.ID) != nil {
		t.Fatal("non-journal page should not have been pulled onto phone")
	}
	if _, err := os.Stat(filepath.Join(gotToday.Dir, "kapak-20261209.png")); !os.IsNotExist(err) {
		t.Fatal("cover image inside today's page should not have been pulled onto phone")
	}
	if _, err := os.Stat(filepath.Join(phoneLibDir, library.VaultDir)); !os.IsNotExist(err) {
		t.Fatal(".files vault should not have been pulled onto phone")
	}

	// Phone edits today's page offline, then syncs 3 days later: offline edit MUST still push!
	if err := gotToday.SaveText("Bugünün notu\nGeceyarısından önce eklendi"); err != nil {
		t.Fatal(err)
	}
	later := now.AddDate(0, 0, 3)
	if res, err := syncOneDay(library.OSFS{}, phoneLibDir, makeRemote, pstate, later); err != nil || res.Pushed == 0 {
		t.Fatalf("offline edit after rollover did not push: res=%+v err=%v", res, err)
	}

	// Desktop syncs back: receives phone's edit AND keeps all skipped files (past days, other collections, cover, vault).
	if res, err := library.SyncCounted(library.OSFS{}, desk, remote, dstate, map[string]bool{".git": true}, later); err != nil || len(res.Conflicts) > 0 {
		t.Fatalf("desktop pull back: %+v err=%v", res, err)
	}
	dlib, err = library.OpenLibraryIn(library.OSFS{}, desk)
	if err != nil {
		t.Fatal(err)
	}
	if p := dlib.PageByID(todayPage.ID); p == nil {
		t.Fatal("desktop lost today's page")
	} else if md, _ := p.Text(); !strings.Contains(md, "Geceyarısından önce eklendi") {
		t.Fatalf("desktop did not receive phone edit: %q", md)
	}
	if dlib.PageByID(pastPage.ID) == nil {
		t.Fatal("desktop lost past journal day")
	}
	if dlib.PageByID(notePage.ID) == nil {
		t.Fatal("desktop lost non-journal page")
	}
	if _, err := os.Stat(filepath.Join(todayPage.Dir, "kapak-20261209.png")); err != nil {
		t.Fatalf("desktop lost cover image: %v", err)
	}
	if vs := dlib.Vault(); len(vs) != 1 {
		t.Fatalf("desktop lost vault entry: vs=%+v", vs)
	}
}
