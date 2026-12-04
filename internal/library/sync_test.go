package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A device is a folder that stands for a library, with what it knew at its last sync.
type device struct {
	t    *testing.T
	root string
	st   SyncState
}

func newDevice(t *testing.T) *device { return &device{t: t, root: t.TempDir()} }

func (d *device) write(name, text string) {
	d.t.Helper()
	p := filepath.Join(d.root, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		d.t.Fatal(err)
	}
}

func (d *device) read(name string) string {
	b, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return "<yok>"
	}
	return string(b)
}

func (d *device) sync(r Remote, skip ...string) SyncResult {
	d.t.Helper()
	sk := map[string]bool{}
	for _, s := range skip {
		sk[s] = true
	}
	res, err := SyncOnce(OSFS{}, d.root, r, &d.st, sk, time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC))
	if err != nil {
		d.t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		d.t.Fatalf("errors: %v", res.Errors)
	}
	return res
}

func TestSyncTwoDevices(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/collection.json", `{"name":"Not"}`)
	a.write("Not/Bir/page.json", "bir")
	if r := a.sync(remote); r.Pushed != 2 {
		t.Fatalf("push: %+v", r)
	}
	if r := b.sync(remote); r.Pulled != 2 || b.read("Not/Bir/page.json") != "bir" {
		t.Fatalf("pull: %+v %q", r, b.read("Not/Bir/page.json"))
	}
	if r := a.sync(remote); r.Pushed+r.Pulled != 0 {
		t.Fatalf("a second pass did something: %+v", r)
	}
	// B edits, A gets it
	b.write("Not/Bir/page.json", "bir, düzeltildi")
	b.sync(remote)
	if r := a.sync(remote); r.Pulled != 1 || a.read("Not/Bir/page.json") != "bir, düzeltildi" {
		t.Fatalf("%+v %q", r, a.read("Not/Bir/page.json"))
	}
	// a new file on A, and a deletion on B
	a.write("Not/Iki/page.json", "iki")
	a.sync(remote)
	os.Remove(filepath.Join(b.root, "Not", "Bir", "page.json"))
	b.sync(remote)
	b.sync(remote)
	if b.read("Not/Iki/page.json") != "iki" {
		t.Fatal("the new file did not come")
	}
	if r := a.sync(remote); r.Removed != 1 || a.read("Not/Bir/page.json") != "<yok>" {
		t.Fatalf("the deletion did not go: %+v %q", r, a.read("Not/Bir/page.json"))
	}
	// and it is not brought back by anyone
	b.sync(remote)
	a.sync(remote)
	if b.read("Not/Bir/page.json") != "<yok>" || a.read("Not/Bir/page.json") != "<yok>" {
		t.Fatal("a deleted file came back")
	}
}

// Both sides changed one file: the remote's stays, ours is kept beside it, and goes up too: nothing is lost.
func TestSyncConflictLosesNothing(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/Bir/page.json", "ilk")
	a.sync(remote)
	b.sync(remote)
	a.write("Not/Bir/page.json", "A'nın yazdığı")
	b.write("Not/Bir/page.json", "B'nin yazdığı")
	a.sync(remote) // A is first
	r := b.sync(remote)
	if len(r.Conflicts) != 1 {
		t.Fatalf("no conflict found: %+v", r)
	}
	if b.read("Not/Bir/page.json") != "A'nın yazdığı" {
		t.Fatalf("the remote's did not stay: %q", b.read("Not/Bir/page.json"))
	}
	copyName := "Not/Bir/page (çakışma 2026-11-07 10-00-00).json"
	if b.read(copyName) != "B'nin yazdığı" {
		t.Fatalf("ours was not kept: %q", b.read(copyName))
	}
	b.sync(remote)
	a.sync(remote)
	if a.read(copyName) != "<yok>" {
		t.Fatalf("the conflict copy spread to the other device: %q", a.read(copyName))
	}
	if b.read(copyName) != "B'nin yazdığı" {
		t.Fatalf("B lost its local conflict copy: %q", b.read(copyName))
	}
	// they deleted, we changed: ours stays
	a.write("Not/Iki/page.json", "x")
	a.sync(remote)
	b.sync(remote)
	os.Remove(filepath.Join(a.root, "Not", "Iki", "page.json"))
	a.sync(remote)
	b.write("Not/Iki/page.json", "x ve devamı")
	b.sync(remote)
	b.sync(remote)
	if b.read("Not/Iki/page.json") != "x ve devamı" {
		t.Fatalf("a change was lost to a deletion: %q", b.read("Not/Iki/page.json"))
	}
	if ents, _ := os.ReadDir(filepath.Join(b.root, "Not", "Iki")); len(ents) != 1 { // no conflict copy of our own file (#163)
		t.Fatalf("beside the page kept: %v", ents)
	}
}

// A collection chosen out stays here: nothing of it goes up, nothing of it comes down.
func TestSyncSelective(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Gunluk/g.json", "herkes")
	a.write("Ozel/o.json", "yalnız bende")
	a.sync(remote, "Ozel")
	b.sync(remote)
	if b.read("Gunluk/g.json") != "herkes" || b.read("Ozel/o.json") != "<yok>" {
		t.Fatal("the choice was not kept")
	}
	if _, err := os.Stat(filepath.Join(remote.Root, "Ozel")); err == nil {
		t.Fatal("what was chosen out was sent")
	}
	// choosing it out later does not delete it from the other side
	a.sync(remote, "Ozel")
	if b.sync(remote); b.read("Gunluk/g.json") != "herkes" {
		t.Fatal("lost")
	}
}

// A collection synced before and then chosen out is not deleted on the other side, and choosing it back in
// changes nothing (#145).
func TestSyncChosenOutLater(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Ozel/B/page.json", "ikisinde de")
	a.sync(remote)
	b.sync(remote)
	if b.read("Ozel/B/page.json") != "ikisinde de" {
		t.Fatal("not synced to begin with")
	}
	if res := a.sync(remote, "Ozel"); res.Deleted != 0 {
		t.Fatalf("choosing it out deleted %d", res.Deleted)
	}
	b.sync(remote)
	if b.read("Ozel/B/page.json") != "ikisinde de" {
		t.Fatal("the other device lost it")
	}
	if res := a.sync(remote); res.Deleted+res.Pushed+res.Pulled != 0 {
		t.Fatalf("choosing it back in did something: %+v", res)
	}
}

// A state of one remote used against another, empty one forgets what it knew and sends everything up, deleting
// nothing here (#146): named apart by ForRemote, or seen to be new because it has nothing at all.
func TestSyncNewRemote(t *testing.T) {
	for _, named := range []bool{true, false} {
		first, second := DirRemote{Root: t.TempDir()}, DirRemote{Root: t.TempDir()}
		a := newDevice(t)
		for i := range 6 {
			a.write(fmt.Sprintf("Not/S%d/page.json", i), "sayfa")
		}
		a.write("kök.txt", "kökte")
		a.st.ForRemote("first")
		a.sync(first)
		if named && !a.st.ForRemote("second") {
			t.Fatal("a new name did not forget")
		}
		res := a.sync(second)
		if res.Deleted != 0 || res.Pushed != 7 || a.read("kök.txt") != "kökte" || a.read("Not/S3/page.json") != "sayfa" {
			t.Fatalf("named=%v: %+v", named, res)
		}
		if res := a.sync(second); res.Pushed+res.Pulled+res.Deleted != 0 {
			t.Fatalf("named=%v, second pass: %+v", named, res)
		}
	}
	// a state from before remotes were named takes the name, and keeps what it knows
	st := SyncState{Files: map[string]fileSync{"a": {Local: "x", Remote: "y"}}}
	if st.ForRemote("r") || len(st.Files) != 1 {
		t.Fatal("an unnamed state was forgotten")
	}
}

// A remote that cannot be reached is an error; what was done here waits, and is sent when it can be.
type flaky struct {
	Remote
	down bool
}

func (f *flaky) List() (map[string]RemoteEntry, error) {
	if f.down {
		return nil, io.ErrUnexpectedEOF
	}
	return f.Remote.List()
}

func TestSyncOffline(t *testing.T) {
	inner := DirRemote{Root: t.TempDir()}
	r := &flaky{Remote: inner, down: true}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/Bir/page.json", "çevrimdışı yazıldı")
	if _, err := SyncOnce(OSFS{}, a.root, r, &a.st, nil, time.Now()); err == nil {
		t.Fatal("no error offline")
	}
	if a.read("Not/Bir/page.json") != "çevrimdışı yazıldı" {
		t.Fatal("the file was touched")
	}
	r.down = false
	a.sync(r)
	b.sync(r)
	if b.read("Not/Bir/page.json") != "çevrimdışı yazıldı" {
		t.Fatal("not sent when back")
	}
}

func allRemoteBytes(t *testing.T, root string) (names []string, all []byte) {
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			names = append(names, rel)
			b, _ := os.ReadFile(p)
			all = append(all, b...)
		}
		return nil
	})
	return
}

// Encrypted, the remote holds nothing readable: not the text, not the names; and it still syncs.
func TestSyncEncrypted(t *testing.T) {
	dir := t.TempDir()
	inner := DirRemote{Root: dir}
	open := func(pass string) *EncRemote {
		e, err := OpenEnc(inner, pass)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	a, b := newDevice(t), newDevice(t)
	a.write("Gizli koleksiyon/Banka şifrem/page.json", "çok gizli metin 12345")
	a.sync(open("parola"))
	names, all := allRemoteBytes(t, dir)
	for _, n := range names {
		if strings.Contains(n, "Gizli") || strings.Contains(n, "Banka") || strings.Contains(n, "page") {
			t.Fatalf("a readable name on the remote: %q", n)
		}
	}
	if bytes.Contains(all, []byte("gizli")) || bytes.Contains(all, []byte("12345")) || bytes.Contains(all, []byte("Banka")) {
		t.Fatal("readable text on the remote")
	}
	b.sync(open("parola"))
	if b.read("Gizli koleksiyon/Banka şifrem/page.json") != "çok gizli metin 12345" {
		t.Fatal("did not come through the encryption")
	}
	// a second pass changes nothing, though the sealed bytes of each pass differ
	if r := a.sync(open("parola")); r.Pushed+r.Pulled+len(r.Conflicts) != 0 {
		t.Fatalf("a second pass did something: %+v", r)
	}
	// the wrong passphrase is refused when the remote is opened, and gets nothing (#153)
	if e, err := OpenEnc(inner, "yanlış"); !errors.Is(err, ErrWrongPassphrase) || e != nil {
		t.Fatalf("the wrong passphrase opened the remote: %v", err)
	}
	// a key that is not the remote's, put in by hand, gets nothing, and says so
	bad := newDevice(t)
	wrongKey, _ := NewEncRemote(inner, bytes.Repeat([]byte{3}, 32))
	if _, err := SyncOnce(OSFS{}, bad.root, wrongKey, &bad.st, nil, time.Now()); err == nil {
		t.Fatal("the wrong key read the library")
	}
	if bad.read("Gizli koleksiyon/Banka şifrem/page.json") != "<yok>" {
		t.Fatal("plaintext came with a wrong key")
	}
	// the recovery key opens it, too
	salt, _ := inner.Get(SaltFile)
	key, _ := DeriveKey("parola", salt)
	words := RecoveryKey(key)
	back, err := KeyFromRecovery(words)
	if err != nil || !bytes.Equal(back, key) {
		t.Fatalf("recovery: %q %v", words, err)
	}
	enc, _ := NewEncRemote(inner, back)
	rec := newDevice(t)
	rec.sync(enc)
	if rec.read("Gizli koleksiyon/Banka şifrem/page.json") != "çok gizli metin 12345" {
		t.Fatal("the recovery key did not open it")
	}
	if _, err := KeyFromRecovery("kısa"); err == nil {
		t.Fatal("a bad recovery key accepted")
	}
}

// The server of the protocol, in memory: what worker.js does.
type fakeServer struct {
	mu    sync.Mutex
	files map[string][]byte
	dead  map[string]bool
	token string
	// changes is the counter of writes; noChanges, a server of before that has none
	changes   int64
	noChanges bool
	// exact says the counter moves once for each write answered "ok" (the Worker since #151); listings counts the
	// listings asked for; onPut, if set, runs at a PUT, as another device's write in the middle of a pass
	exact    bool
	listings int
	onPut    func()
}

func (s *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		http.Error(w, "no", 401)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/changes" && !s.noChanges {
		fmt.Fprintf(w, `{"changes":%d,"exact":%v}`, s.changes, s.exact)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/files") {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/files")
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		s.listings++
		out := map[string]RemoteEntry{}
		for n, b := range s.files {
			out[n] = RemoteEntry{Hash: HashOf(b)}
		}
		for n := range s.dead {
			out[n] = RemoteEntry{Deleted: true}
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	cur := ""
	if b, ok := s.files[name]; ok {
		cur = HashOf(b)
	}
	if m := r.Header.Get("If-Match"); r.Method != "GET" && strings.Trim(m, `"`) != cur {
		http.Error(w, "stale", 412)
		return
	}
	switch r.Method {
	case "GET":
		b, ok := s.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	case "PUT":
		b, _ := io.ReadAll(r.Body)
		s.files[name] = b
		delete(s.dead, name)
		s.changes++
		if s.onPut != nil {
			f := s.onPut
			s.onPut = nil
			f()
		}
	case "DELETE":
		delete(s.files, name)
		s.dead[name] = true
		s.changes++
	}
}

func TestSyncOverHTTP(t *testing.T) {
	AllowHTTP = true
	defer func() { AllowHTTP = false }()
	fs := &fakeServer{files: map[string][]byte{}, dead: map[string]bool{}, token: "gizli-jeton"}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	a, b := newDevice(t), newDevice(t)
	ra, rb := NewHTTPRemote(srv.URL, "gizli-jeton"), NewHTTPRemote(srv.URL, "gizli-jeton")
	a.write("Not/Türkçe ad ve boşluk/page.json", "sunucuda")
	if r := a.sync(ra); r.Pushed != 1 {
		t.Fatalf("%+v", r)
	}
	if r := b.sync(rb); r.Pulled != 1 || b.read("Not/Türkçe ad ve boşluk/page.json") != "sunucuda" {
		t.Fatalf("%+v", r)
	}
	os.Remove(filepath.Join(a.root, "Not", "Türkçe ad ve boşluk", "page.json"))
	a.sync(ra)
	if r := b.sync(rb); r.Removed != 1 {
		t.Fatalf("deletion over HTTP: %+v", r)
	}
	// the counter moves with every write, and is read through the encryption
	enc, _ := NewEncRemote(ra, make([]byte, 32))
	n0, err := enc.Changes()
	if err != nil || n0 != 2 {
		t.Fatalf("changes: %d %v", n0, err)
	}
	b.write("Not/Başka/page.json", "yeni")
	b.sync(rb)
	if n, _ := ra.Changes(); n <= n0 {
		t.Fatalf("the counter did not move: %d", n)
	}
	fs.noChanges = true // a server of before: no counter, and an error says so
	if _, err := ra.Changes(); err == nil {
		t.Fatal("a server without a counter gave one")
	}
	wrong := NewHTTPRemote(srv.URL, "başka")
	if _, err := wrong.List(); err == nil {
		t.Fatal("a wrong token listed the files")
	}
	AllowHTTP = false
	if _, err := ra.List(); err == nil {
		t.Fatal("plain HTTP used")
	}
}

// The app's side: two libraries in files, a page written in one is seen in the other.
func TestSyncLibraries(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	mk := func() (*Store, *Library, *SyncState) {
		st, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		lib, err := OpenLibraryIn(st, StoreRoot)
		if err != nil {
			t.Fatal(err)
		}
		return st, lib, &SyncState{}
	}
	sa, la, ta := mk()
	sb, _, tb := mk()
	c, _ := la.NewCollection("Ortak")
	p, _ := c.NewPage(nil, "Birinci")
	p.SaveText("iki cihazda görünecek\n")
	if _, err := SyncOnce(sa, StoreRoot, remote, ta, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	res, err := SyncOnce(sb, StoreRoot, remote, tb, nil, time.Now())
	if err != nil || res.Pulled == 0 {
		t.Fatalf("%+v %v", res, err)
	}
	lb, err := OpenLibraryIn(sb, StoreRoot)
	if err != nil {
		t.Fatal(err)
	}
	var found *Page
	for _, cc := range lb.Collections {
		for _, pp := range cc.All() {
			found = pp
		}
	}
	if found == nil || found.Title != "Birinci" {
		t.Fatalf("the page is not in the other library: %+v", lb.Collections)
	}
	if txt, _ := found.Text(); !strings.Contains(txt, "iki cihazda") {
		t.Fatalf("text %q", txt)
	}
}

// Two devices that open the sealed remote before either has put anything, then each put a file: the
// index must hold both, or the file of the one is no longer seen (and its owner would take it for deleted).
func TestSyncEncryptedIndexRace(t *testing.T) {
	inner := DirRemote{Root: t.TempDir()}
	open := func() *EncRemote {
		e, err := OpenEnc(inner, "parola")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	ea, eb := open(), open()
	if _, err := ea.List(); err != nil { // both read the index (empty) first
		t.Fatal(err)
	}
	if _, err := eb.List(); err != nil {
		t.Fatal(err)
	}
	if err := ea.Put("a/x.json", []byte("x"), ""); err != nil {
		t.Fatal(err)
	}
	if err := eb.Put("b/y.json", []byte("y"), ""); err != nil {
		t.Fatal(err)
	}
	list, err := open().List()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := list["a/x.json"]; !ok {
		t.Fatalf("the first device's file fell out of the index: %v", list)
	}
	if _, ok := list["b/y.json"]; !ok {
		t.Fatalf("the second device's file fell out of the index: %v", list)
	}
}

// listCounter counts the remote's listings.
type listCounter struct {
	Remote
	lists int
}

func (l *listCounter) List() (map[string]RemoteEntry, error) { l.lists++; return l.Remote.List() }

// A first pass of many files puts the sealed index once, before the files, not once a file: each put lists the
// remote and merges, and once a file a library of thousands took minutes. Another device sees them all after it.
func TestSyncEncryptedIndexInSteps(t *testing.T) {
	a := newDevice(t)
	const n = 450
	for i := 0; i < n; i++ {
		a.write(fmt.Sprintf("notlar/s%03d/page.json", i), "x")
	}
	inner := &listCounter{Remote: DirRemote{Root: t.TempDir()}}
	e, err := OpenEnc(inner, "parola")
	if err != nil {
		t.Fatal(err)
	}
	if res := a.sync(e); res.Pushed != n {
		t.Fatalf("pushed %d", res.Pushed)
	}
	if inner.lists > 12 {
		t.Fatalf("the remote was listed %d times for %d files", inner.lists, n)
	}
	b := newDevice(t)
	e2, err := OpenEnc(inner.Remote, "parola")
	if err != nil {
		t.Fatal(err)
	}
	if res := b.sync(e2); res.Pulled != n {
		t.Fatalf("the other device got %d of %d", res.Pulled, n)
	}
}

// indexFails is a remote whose sealed index cannot be written while fail is set.
type indexFails struct {
	Remote
	fail bool
}

func (r *indexFails) Put(name string, data []byte, prev string) error {
	if r.fail && name == IndexFile {
		return errors.New("ağ yok")
	}
	return r.Remote.Put(name, data, prev)
}

// The index of an encrypted remote not written in a pass: the new file does not go up and is not taken as
// sent, so the next pass sends it, and never deletes it here as if it were deleted there.
func TestSyncIndexFailureKeepsLocalFiles(t *testing.T) {
	a := newDevice(t)
	a.write("notlar/bir/page.json", "bir")
	inner := &indexFails{Remote: DirRemote{Root: t.TempDir()}}
	e, err := OpenEnc(inner, "parola")
	if err != nil {
		t.Fatal(err)
	}
	inner.fail = true
	if res, err := SyncOnce(OSFS{}, a.root, e, &a.st, map[string]bool{}, time.Now()); err != nil || len(res.Errors) == 0 || res.Pushed != 0 {
		t.Fatalf("an index not written: %v %+v", err, res)
	}
	if _, ok := a.st.Files["notlar/bir/page.json"]; ok {
		t.Fatal("the file is taken as sent, its name not on the remote")
	}
	// the app opens the remote anew for the next pass, its index read from it
	inner.fail = false
	e2, err := OpenEnc(inner, "parola")
	if err != nil {
		t.Fatal(err)
	}
	res := a.sync(e2)
	if a.read("notlar/bir/page.json") != "bir" || res.Removed != 0 || res.Pushed != 1 {
		t.Fatalf("after: %q, %+v", a.read("notlar/bir/page.json"), res)
	}
	b := newDevice(t)
	e3, _ := OpenEnc(inner, "parola")
	if b.sync(e3); b.read("notlar/bir/page.json") != "bir" {
		t.Fatal("the other device did not get it")
	}
}

// A remote that takes no index put (a Worker at its quota refuses every put that grows, the index's too) still
// gives a device what changed there and its deletions: only the new file's put fails, and says so (#149).
func TestSyncIndexFailureStillPulls(t *testing.T) {
	inner := &indexFails{Remote: DirRemote{Root: t.TempDir()}}
	open := func() *EncRemote {
		e, err := OpenEnc(inner, "parola")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/bir/page.json", "bir")
	a.write("notlar/iki/page.json", "iki")
	a.sync(open())
	b.sync(open())
	a.write("notlar/bir/page.json", "bir, düzeltildi") // a change and a deletion wait on the remote for b
	os.RemoveAll(filepath.Join(a.root, "notlar", "iki"))
	a.sync(open())
	b.write("notlar/yeni/page.json", "yeni") // and b has a new file
	inner.fail = true
	res, err := SyncOnce(OSFS{}, b.root, open(), &b.st, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Pulled != 1 || res.Removed != 1 || res.Pushed != 0 || b.read("notlar/bir/page.json") != "bir, düzeltildi" || b.read("notlar/iki/page.json") != "<yok>" {
		t.Fatalf("the pass with no index: %+v", res)
	}
	failed := false
	for _, e := range res.Errors {
		failed = failed || strings.HasPrefix(e, "notlar/yeni/page.json: ")
	}
	if !failed {
		t.Fatalf("the new file's put said nothing: %v", res.Errors)
	}
	if _, ok := b.st.Files["notlar/yeni/page.json"]; ok {
		t.Fatal("the new file is taken as sent")
	}
	inner.fail = false // the next pass sends it (and what the deletion put in the trash here)
	if b.sync(open()); b.st.Files["notlar/yeni/page.json"].Remote == "" {
		t.Fatal("the new file did not go up at the next pass")
	}
	if c := newDevice(t); c.sync(open()).Pulled == 0 || c.read("notlar/yeni/page.json") != "yeni" {
		t.Fatal("another device did not get the new file")
	}
}

// The same, and the file is written again before the next pass: the pass that failed left nothing on the
// remote, and the new text goes up with no conflict.
func TestSyncIndexFailureThenEdited(t *testing.T) {
	a := newDevice(t)
	a.write("notlar/bir/page.json", "bir")
	inner := &indexFails{Remote: DirRemote{Root: t.TempDir()}}
	e, err := OpenEnc(inner, "parola")
	if err != nil {
		t.Fatal(err)
	}
	inner.fail = true
	if res, err := SyncOnce(OSFS{}, a.root, e, &a.st, map[string]bool{}, time.Now()); err != nil || len(res.Errors) == 0 || res.Pushed != 0 {
		t.Fatalf("an index not written: %v %+v", err, res)
	}
	a.write("notlar/bir/page.json", "bir, ve daha")
	inner.fail = false
	e2, err := OpenEnc(inner, "parola")
	if err != nil {
		t.Fatal(err)
	}
	res := a.sync(e2)
	if len(res.Errors) != 0 || res.Pushed != 1 || res.Removed != 0 || a.read("notlar/bir/page.json") != "bir, ve daha" {
		t.Fatalf("after: %q, %+v", a.read("notlar/bir/page.json"), res)
	}
	b := newDevice(t)
	e3, _ := OpenEnc(inner, "parola")
	if b.sync(e3); b.read("notlar/bir/page.json") != "bir, ve daha" {
		t.Fatalf("the other device got %q", b.read("notlar/bir/page.json"))
	}
}

// A remote that lost many files with no tombstone (its list gone, a folder not mounted) is not a deletion
// there: the pass holds them back and counts them, and deletes them here only when told to.
func TestSyncHoldsMassRemoval(t *testing.T) {
	remoteDir := t.TempDir()
	a := newDevice(t)
	const n = 40
	for i := 0; i < n; i++ {
		a.write(fmt.Sprintf("notlar/s%02d/page.json", i), "x")
	}
	a.sync(DirRemote{Root: remoteDir})
	for i := 0; i < 30; i++ { // gone from the remote, nothing left in its place
		os.RemoveAll(filepath.Join(remoteDir, "notlar", fmt.Sprintf("s%02d", i)))
	}
	res := a.sync(DirRemote{Root: remoteDir})
	if res.Held != 30 || res.Removed != 0 {
		t.Fatalf("held %d removed %d", res.Held, res.Removed)
	}
	for i := 0; i < n; i++ {
		if a.read(fmt.Sprintf("notlar/s%02d/page.json", i)) != "x" {
			t.Fatalf("s%02d was deleted", i)
		}
	}
	if res = a.sync(DirRemote{Root: remoteDir}); res.Held != 30 { // held again: nothing was decided
		t.Fatalf("second pass held %d", res.Held)
	}
	a.st.AllowRemovals = true
	if res = a.sync(DirRemote{Root: remoteDir}); res.Removed != 30 || res.Held != 0 {
		t.Fatalf("allowed: removed %d held %d", res.Removed, res.Held)
	}
	if a.read("notlar/s05/page.json") != "<yok>" || a.read("notlar/s35/page.json") != "x" {
		t.Fatal("the wrong files went")
	}
}

// Few files gone, or many with their tombstones (another device deleted them), are deletions as ever.
func TestSyncMassRemovalNotHeldWhenDeletedThere(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	const n = 60
	for i := 0; i < n; i++ {
		a.write(fmt.Sprintf("notlar/s%02d/page.json", i), "x")
	}
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("notlar/s%02d/page.json", i)
		os.Remove(filepath.Join(b.root, filepath.FromSlash(name)))
	}
	b.sync(DirRemote{Root: remoteDir}) // deleted there, with tombstones
	if res := a.sync(DirRemote{Root: remoteDir}); res.Removed != 40 || res.Held != 0 {
		t.Fatalf("removed %d held %d", res.Removed, res.Held)
	}
	for i := 40; i < 45; i++ { // a few gone with no tombstone: below the line
		os.RemoveAll(filepath.Join(remoteDir, "notlar", fmt.Sprintf("s%02d", i)))
	}
	if res := a.sync(DirRemote{Root: remoteDir}); res.Removed != 5 || res.Held != 0 {
		t.Fatalf("few: removed %d held %d", res.Removed, res.Held)
	}
}

// What a sync takes away from here goes to the trash, as a page thrown away would, and is there to be put back.
func TestSyncRemovalGoesToTrash(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/selam/page.json", `{"meta":{"title":"Selam"},"body":[]}`)
	a.write("notlar/selam/resim.png", "png")
	a.write("notlar/kalan/page.json", `{"meta":{"title":"Kalan"},"body":[]}`)
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	os.RemoveAll(filepath.Join(b.root, "notlar", "selam")) // deleted on the other device, by hand
	b.sync(DirRemote{Root: remoteDir})
	if res := a.sync(DirRemote{Root: remoteDir}); res.Removed != 2 {
		t.Fatalf("removed %d", res.Removed)
	}
	if a.read("notlar/selam/page.json") != "<yok>" || a.read("notlar/kalan/page.json") == "<yok>" {
		t.Fatal("the wrong files went")
	}
	if _, err := os.Stat(filepath.Join(a.root, "notlar", "selam")); !os.IsNotExist(err) {
		t.Fatalf("the empty folder is left: %v", err)
	}
	lib := &Library{Root: a.root, FS: OSFS{}}
	items := lib.Trash()
	if len(items) != 1 || items[0].Title != "Selam" || items[0].Kind != "page" || items[0].From != filepath.FromSlash("notlar/selam") {
		t.Fatalf("trash: %+v", items)
	}
	if b, err := os.ReadFile(filepath.Join(items[0].Dir, "resim.png")); err != nil || string(b) != "png" {
		t.Fatalf("the picture is not kept: %v", err)
	}
	if a.read(".cop/"+filepath.Base(items[0].Dir)+"/page.json") == "<yok>" {
		t.Fatal("the page is not in the trash")
	}
}

func TestSyncOrdinaryFileRemovalNotTrashedAsPage(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/selam/page.json", `{"meta":{"title":"Selam"},"body":[]}`)
	a.write("notlar/selam/resim.png", "png")
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	// Only the attachment is removed on b, not the page itself.
	if err := os.Remove(filepath.Join(b.root, "notlar", "selam", "resim.png")); err != nil {
		t.Fatal(err)
	}
	b.sync(DirRemote{Root: remoteDir})
	if res := a.sync(DirRemote{Root: remoteDir}); res.Removed != 1 {
		t.Fatalf("removed %d, want 1", res.Removed)
	}
	if a.read("notlar/selam/resim.png") != "<yok>" {
		t.Fatal("resim.png should be removed")
	}
	if a.read("notlar/selam/page.json") == "<yok>" {
		t.Fatal("page.json should remain")
	}
	// kept in the trash as the page's files, not as a page of its own (#456)
	items := (&Library{Root: a.root, FS: OSFS{}}).Trash()
	if len(items) != 1 || items[0].Kind != "files" || items[0].From != filepath.FromSlash("notlar/selam") || items[0].Where != "Selam" {
		t.Fatalf("trash: %+v", items)
	}
}

// A page thrown away on the other device comes down into the trash as it was moved: what is taken away from
// its old place is the same bytes, and is not put in the trash a second time.
func TestSyncRemovalNotKeptTwice(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/selam/page.json", `{"meta":{"title":"Selam"},"body":[]}`)
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	lib := &Library{Root: b.root, FS: OSFS{}}
	if err := os.MkdirAll(filepath.Join(b.root, ".cop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.MoveToTrash(filepath.Join(b.root, "notlar", "selam"), TrashItem{Kind: "page", Title: "Selam"}); err != nil {
		t.Fatal(err)
	}
	b.sync(DirRemote{Root: remoteDir})
	a.sync(DirRemote{Root: remoteDir})
	if a.read("notlar/selam/page.json") != "<yok>" {
		t.Fatal("it was not taken away")
	}
	if n := len((&Library{Root: a.root, FS: OSFS{}}).Trash()); n != 1 {
		t.Fatalf("the trash has %d items, want the one that came down", n)
	}
}

// A remote that names a file out of the library (../) gets nothing written or deleted there: the name is
// left out and told.
func TestSyncUnsafeNameFromRemote(t *testing.T) {
	remoteDir := t.TempDir()
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "disari-"+filepath.Base(root))
	os.WriteFile(outside, []byte("dokunma"), 0o644)
	defer os.Remove(outside)
	a := &device{t: t, root: root}
	a.write("notlar/a/page.json", "a")
	rem := &fakeNames{Remote: DirRemote{Root: remoteDir}, extra: map[string]RemoteEntry{"../disari-" + filepath.Base(root): {Hash: "x"}}}
	res, err := SyncOnce(OSFS{}, root, rem, &a.st, map[string]bool{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(outside); string(b) != "dokunma" {
		t.Fatalf("the file outside was written: %q", b)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "güvenli olmayan") {
		t.Fatalf("errors: %v", res.Errors)
	}
	// and it was never asked for
	if rem.got != 0 {
		t.Fatalf("Get called %d times for it", rem.got)
	}
}

// fakeNames is a remote that lists a name more than it has.
type fakeNames struct {
	Remote
	extra map[string]RemoteEntry
	got   int
}

func (f *fakeNames) List() (map[string]RemoteEntry, error) {
	l, err := f.Remote.List()
	for n, e := range f.extra {
		l[n] = e
	}
	return l, err
}

func (f *fakeNames) Get(name string) ([]byte, error) {
	if _, ok := f.extra[name]; ok {
		f.got++
	}
	return f.Remote.Get(name)
}

// countFS counts the files read.
type countFS struct {
	FS
	reads int
}

func (c *countFS) ReadFile(n string) ([]byte, error) { c.reads++; return c.FS.ReadFile(n) }

// A file seen as it was at the last sync is not read and hashed again: a pass over a library that did not change
// reads nothing; one that changed, only what changed, even when it is the same size.
func TestSyncDoesNotReadWhatDidNotChange(t *testing.T) {
	remoteDir := t.TempDir()
	a := newDevice(t)
	for i := 0; i < 20; i++ {
		a.write(fmt.Sprintf("notlar/s%02d/page.json", i), "aaa")
	}
	a.sync(DirRemote{Root: remoteDir})
	cf := &countFS{FS: OSFS{}}
	res, err := SyncOnce(cf, a.root, DirRemote{Root: remoteDir}, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 {
		t.Fatal(err, res.Errors)
	}
	if cf.reads != 0 {
		t.Fatalf("a pass with nothing changed read %d files", cf.reads)
	}
	// one is written again, the same size, and its time is not the same
	a.write("notlar/s07/page.json", "bbb")
	later := time.Now().Add(3 * time.Second)
	os.Chtimes(filepath.Join(a.root, "notlar", "s07", "page.json"), later, later)
	cf.reads = 0
	res, err = SyncOnce(cf, a.root, DirRemote{Root: remoteDir}, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 || res.Pushed != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	if cf.reads > 2 { // the one that changed: read to be hashed, and to be sent
		t.Fatalf("read %d files for one that changed", cf.reads)
	}
	b := newDevice(t)
	if b.sync(DirRemote{Root: remoteDir}); b.read("notlar/s07/page.json") != "bbb" {
		t.Fatal("the change did not arrive")
	}
}

// IsTempFile knows the names writeWhole gives its temporary files, and no others (#542).
func TestIsTempFile(t *testing.T) {
	dir := t.TempDir()
	for _, base := range []string{"index.md", "collection.json", "a.b.c", "page (çakışma 2026-11-07 10-00-00).md"} {
		f, err := os.CreateTemp(dir, tempPattern(base))
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		if name := filepath.Base(f.Name()); !IsTempFile(name) {
			t.Errorf("%q is writeWhole's and was not known", name)
		}
	}
	for _, name := range []string{"index.md", "notes.tmp", ".notes.tmp", ".tmp", "..tmp", ".a.12x.tmp", ".a..tmp", ".12.tmp", "a.12.tmp", "x.tmp~"} {
		if IsTempFile(name) {
			t.Errorf("%q is not writeWhole's", name)
		}
	}
}

// A temporary file of writeWhole's in a folder library is not sent: it is renamed or removed in a moment (#542).
func TestSyncLeavesWriteWholeTemp(t *testing.T) {
	remoteDir := t.TempDir()
	a := newDevice(t)
	a.write("notlar/s1/index.md", "aaa")
	f, err := os.CreateTemp(filepath.Join(a.root, "notlar", "s1"), tempPattern("index.md"))
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("half")
	f.Close()
	if res := a.sync(DirRemote{Root: remoteDir}); res.Pushed != 1 {
		t.Fatalf("%+v", res)
	}
	got, err := DirRemote{Root: remoteDir}.List()
	if err != nil {
		t.Fatal(err)
	}
	for name := range got {
		if IsTempFile(path.Base(name)) {
			t.Fatalf("the temporary file %s was sent", name)
		}
	}
	if _, ok := got["notlar/s1/index.md"]; !ok {
		t.Fatalf("the page was not sent: %v", got)
	}
}

// vanishFS removes a file just before it is read: renamed away between the folder's ReadDir and its ReadFile.
type vanishFS struct {
	FS
	name string
}

func (v vanishFS) ReadFile(n string) ([]byte, error) {
	if filepath.Base(n) == v.name {
		os.Remove(n)
	}
	return v.FS.ReadFile(n)
}

// A file gone while the tree is walked is not there: the pass goes on and sends the rest (#542).
func TestSyncFileGoneMidWalk(t *testing.T) {
	remoteDir := t.TempDir()
	a := newDevice(t)
	a.write("notlar/s1/index.md", "aaa")
	a.write("notlar/s1/gone.png", "bbb")
	res, err := SyncOnce(vanishFS{OSFS{}, "gone.png"}, a.root, DirRemote{Root: remoteDir}, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 {
		t.Fatal(err, res.Errors)
	}
	got, err := DirRemote{Root: remoteDir}.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["notlar/s1/gone.png"]; ok {
		t.Fatal("a file gone mid-walk was sent")
	}
	if _, ok := got["notlar/s1/index.md"]; !ok {
		t.Fatalf("the rest was not sent: %v", got)
	}
	if _, ok := a.st.Seen["notlar/s1/gone.png"]; ok {
		t.Fatal("a file gone mid-walk is kept as seen")
	}
}

// missingOnceFS says, once, that a file or a folder is not there, though it is: one caught as it was renamed.
type missingOnceFS struct {
	FS
	file, dir string
	done      *bool
}

func (m missingOnceFS) ReadFile(n string) ([]byte, error) {
	if !*m.done && m.file != "" && filepath.Base(n) == m.file {
		*m.done = true
		return nil, fs.ErrNotExist
	}
	return m.FS.ReadFile(n)
}

func (m missingOnceFS) ReadDir(n string) ([]fs.DirEntry, error) {
	if !*m.done && m.dir != "" && filepath.Base(n) == m.dir {
		*m.done = true
		return nil, fs.ErrNotExist
	}
	return m.FS.ReadDir(n)
}

// touch writes a file of the device again, with a later time, so the next pass reads it.
func (d *device) touch(name, text string, after time.Duration) {
	d.t.Helper()
	d.write(name, text)
	at := time.Now().Add(after)
	os.Chtimes(filepath.Join(d.root, filepath.FromSlash(name)), at, at)
}

// remoteHas is the remote's names that are there, not deleted.
func remoteHas(t *testing.T, r Remote) map[string]bool {
	t.Helper()
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for n, e := range got {
		if !e.Deleted {
			out[n] = true
		}
	}
	return out
}

// A synced file that reads as not there in the middle of a pass is left as the last sync had it: that pass
// neither deletes it on the remote nor sends it, the next one sends its change, and another device never loses
// it (#542).
func TestSyncKnownFileMissingMidWalk(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/s1/index.md", "aaa")
	a.sync(remote)
	b.sync(remote)
	a.touch("notlar/s1/index.md", "bbb", 3*time.Second)
	done := false
	res, err := SyncOnce(missingOnceFS{FS: OSFS{}, file: "index.md", done: &done}, a.root, remote, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 || !done {
		t.Fatal(err, res.Errors, done)
	}
	if res.Deleted != 0 || res.Pushed != 0 || !remoteHas(t, remote)["notlar/s1/index.md"] {
		t.Fatalf("a file missing for a moment was deleted or sent: %+v", res)
	}
	if b.sync(remote); b.read("notlar/s1/index.md") != "aaa" {
		t.Fatal("the other device lost the file")
	}
	if res := a.sync(remote); res.Pushed != 1 || res.Deleted != 0 {
		t.Fatalf("the next pass did not send the change: %+v", res)
	}
	if b.sync(remote); b.read("notlar/s1/index.md") != "bbb" {
		t.Fatal("the change did not arrive")
	}
}

// A synced file that reads as not there while another device changed it is not written over by that pass: a tool
// may be writing the path right then. The next pass reads what is there and keeps both sides, one of them as a
// conflict copy (#542).
func TestSyncKnownFileMissingWhileRemoteChanged(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/s1/pic.png", "aaa")
	a.sync(remote)
	b.sync(remote)
	b.touch("notlar/s1/pic.png", "theirs", 3*time.Second)
	if res := b.sync(remote); res.Pushed != 1 {
		t.Fatalf("%+v", res)
	}
	a.touch("notlar/s1/pic.png", "ours", 5*time.Second)
	before := a.st.Files["notlar/s1/pic.png"]
	done, fetched := false, false
	watched := &onGet{Remote: remote, fn: func(n string) { fetched = fetched || n == "notlar/s1/pic.png" }}
	res, err := SyncOnce(missingOnceFS{FS: OSFS{}, file: "pic.png", done: &done}, a.root, watched, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 || !done {
		t.Fatal(err, res.Errors, done)
	}
	if fetched { // the pass would write what it fetched, were the path as the last sync left it right then
		t.Fatal("the pass brought down a file that was not there to read")
	}
	if res.Pulled+res.Pushed+res.Deleted+res.Removed != 0 || len(res.Conflicts) != 0 {
		t.Fatalf("the pass worked on a file that was not there to read: %+v", res)
	}
	if got := a.read("notlar/s1/pic.png"); got != "ours" {
		t.Fatalf("the path was written: %q", got)
	}
	if a.st.Files["notlar/s1/pic.png"] != before {
		t.Fatal("the file's state changed")
	}
	res = a.sync(remote)
	if len(res.Conflicts) != 1 {
		t.Fatalf("the next pass did not meet the conflict: %+v", res)
	}
	sides := append([]string{a.read("notlar/s1/pic.png")}, a.conflictCopies("notlar/s1/pic.png")...)
	slices.Sort(sides)
	if !slices.Equal(sides, []string{"ours", "theirs"}) {
		t.Fatalf("a side was lost: %q", sides)
	}
}

// The synced files of a folder that reads as not there in the middle of a pass are left for the next pass as well (#542).
func TestSyncKnownFolderMissingMidWalk(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a := newDevice(t)
	a.write("notlar/s1/index.md", "aaa")
	a.write("notlar/s1/sub/index.md", "ccc")
	a.write("notlar/s2/index.md", "ddd")
	a.sync(remote)
	a.touch("notlar/s2/index.md", "eee", 3*time.Second)
	done := false
	res, err := SyncOnce(missingOnceFS{FS: OSFS{}, dir: "s1", done: &done}, a.root, remote, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 || !done {
		t.Fatal(err, res.Errors, done)
	}
	has := remoteHas(t, remote)
	if res.Deleted != 0 || !has["notlar/s1/index.md"] || !has["notlar/s1/sub/index.md"] {
		t.Fatalf("a folder missing for a moment had its files deleted: %+v %v", res, has)
	}
	if res.Pushed != 1 {
		t.Fatalf("the rest was not sent: %+v", res)
	}
	if res := a.sync(remote); res.Deleted != 0 || res.Pushed != 0 {
		t.Fatalf("the next pass found a change: %+v", res)
	}
}

// A synced file really removed in the middle of a pass is deleted on the remote by the next pass (#542).
func TestSyncKnownFileRemovedMidWalk(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a := newDevice(t)
	a.write("notlar/s1/index.md", "aaa")
	a.write("notlar/s1/gone.png", "bbb")
	a.sync(remote)
	a.touch("notlar/s1/gone.png", "ccc", 3*time.Second)
	res, err := SyncOnce(vanishFS{OSFS{}, "gone.png"}, a.root, remote, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 {
		t.Fatal(err, res.Errors)
	}
	if res.Deleted != 0 || !remoteHas(t, remote)["notlar/s1/gone.png"] {
		t.Fatalf("the pass it vanished in deleted it: %+v", res)
	}
	if res := a.sync(remote); res.Deleted != 1 {
		t.Fatalf("the next pass did not delete it: %+v", res)
	}
	if has := remoteHas(t, remote); has["notlar/s1/gone.png"] || !has["notlar/s1/index.md"] {
		t.Fatalf("%v", has)
	}
}

// onGet runs a function when the remote is asked for a file: the window going on while a pass runs.
type onGet struct {
	Remote
	fn func(name string)
}

func (g *onGet) Get(name string) ([]byte, error) {
	if g.fn != nil {
		g.fn(name)
	}
	return g.Remote.Get(name)
}

// A page saved while a pass is bringing the remote's version down is not written over: the next pass finds
// both changed, and keeps both.
func TestSyncDoesNotOverwriteWhatIsSavedMidPass(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/s/page.json", "ilk")
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	b.write("notlar/s/page.json", "b'nin")
	b.sync(DirRemote{Root: remoteDir})
	hook := &onGet{Remote: DirRemote{Root: remoteDir}}
	hook.fn = func(string) { a.write("notlar/s/page.json", "yazılırken") } // the user saves as it comes down
	res, err := SyncOnce(OSFS{}, a.root, hook, &a.st, map[string]bool{}, time.Now())
	if err != nil || len(res.Errors) != 0 {
		t.Fatal(err, res.Errors)
	}
	if a.read("notlar/s/page.json") != "yazılırken" || res.Pulled != 0 {
		t.Fatalf("written over: %q %+v", a.read("notlar/s/page.json"), res)
	}
	hook.fn = nil
	res = a.sync(DirRemote{Root: remoteDir})
	if len(res.Conflicts) != 1 {
		t.Fatalf("the next pass: %+v", res)
	}
	if a.read("notlar/s/page.json") != "b'nin" {
		t.Fatalf("the remote's did not stay: %q", a.read("notlar/s/page.json"))
	}
	found := false
	filepath.WalkDir(a.root, func(p string, d os.DirEntry, err error) error {
		if b, _ := os.ReadFile(p); err == nil && !d.IsDir() && string(b) == "yazılırken" {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("what the user wrote is lost")
	}
}

// A new device: its library made its own first page and collection, untouched, and the account has the same
// files from the first device. The account's copies come down with no conflict, and what the first device wrote
// besides comes down too; a seeded file the user did change is still a conflict.
func TestSyncNewDeviceTakesTheAccountsSeed(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("notes/collection.json", `{"name":"Notes","id":"a"}`)
	a.write("notes/welcome/page.json", "welcome, from a")
	a.write("notes/meeting/page.json", "the meeting")
	a.write("notes/draft/page.json", "draft from a")
	a.sync(remote)

	b.write("notes/collection.json", `{"name":"Notes","id":"b"}`)
	b.write("notes/welcome/page.json", "welcome, from b")
	b.write("notes/draft/page.json", "draft edited on b")
	b.st.Pristine = map[string]string{
		"notes/collection.json":   HashOf([]byte(`{"name":"Notes","id":"b"}`)),
		"notes/welcome/page.json": HashOf([]byte("welcome, from b")),
		"notes/draft/page.json":   HashOf([]byte("draft untouched")), // changed since it was made
	}
	r := b.sync(remote)
	if len(r.Conflicts) != 1 || r.Conflicts[0] != "notes/draft/page.json" {
		t.Fatalf("conflicts: %v", r.Conflicts)
	}
	for name, want := range map[string]string{
		"notes/collection.json":   `{"name":"Notes","id":"a"}`,
		"notes/welcome/page.json": "welcome, from a",
		"notes/meeting/page.json": "the meeting",
	} {
		if got := b.read(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if len(b.st.Pristine) != 0 {
		t.Fatalf("still pristine after the pass: %v", b.st.Pristine)
	}
}

// countingRemote counts the listings of the remote under it.
type countingRemote struct {
	Remote
	lists int
}

func (c *countingRemote) List() (map[string]RemoteEntry, error) {
	c.lists++
	return c.Remote.List()
}

// A pass that sends an edit lists the remote once: the hash of what was sent is known from the sealed bytes, which
// is the remote's own hash of them, and the next pass, finding the same, does nothing.
func TestSyncPushListsOnce(t *testing.T) {
	inner := &countingRemote{Remote: DirRemote{Root: t.TempDir()}}
	r, err := NewEncRemote(inner, bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	d := newDevice(t)
	d.write("Not/Bir/page.json", "bir")
	d.sync(r)
	d.write("Not/Bir/page.json", "bir, düzeltildi")
	inner.lists = 0
	if res := d.sync(r); res.Pushed != 1 {
		t.Fatalf("%+v", res)
	}
	if inner.lists != 1 {
		t.Fatalf("an edit's pass listed the remote %d times", inner.lists)
	}
	if res := d.sync(r); res.Pushed+res.Pulled+len(res.Conflicts) != 0 {
		t.Fatalf("the next pass did something: %+v", res)
	}
}

// noHash lists one name with no hash, as the Worker lists an object without its metadata.
type noHash struct {
	Remote
	name string
}

func (r noHash) List() (map[string]RemoteEntry, error) {
	m, err := r.Remote.List()
	if e, ok := m[r.name]; ok {
		e.Hash = ""
		m[r.name] = e
	}
	return m, err
}

// The mass-removal guard holds a small library whose every synced file is gone from the remote, sends them up again
// when asked, and reads an entry listed with no hash as an error, not as a deletion (#147).
func TestSyncGuardSmallAndNoHash(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a := newDevice(t)
	for i := range 6 {
		a.write(fmt.Sprintf("Not/S%d/page.json", i), "sayfa")
	}
	a.sync(remote)
	// the remote loses all of it, with no tombstone; a file put there by another hand keeps it from being empty
	os.RemoveAll(filepath.Join(remote.Root, "Not"))
	os.MkdirAll(filepath.Join(remote.Root, "Yeni", "Y"), 0o755)
	os.WriteFile(filepath.Join(remote.Root, "Yeni", "Y", "page.json"), []byte("başka"), 0o644)
	res := a.sync(remote)
	if res.Held != 6 || res.Removed+res.Deleted != 0 || a.read("Not/S0/page.json") != "sayfa" {
		t.Fatalf("not held: %+v", res)
	}
	a.st.Resend = true
	res = a.sync(remote)
	a.st.Resend = false
	if res.Pushed != 6 || a.read("Not/S0/page.json") != "sayfa" {
		t.Fatalf("not sent up again: %+v", res)
	}

	c := newDevice(t)
	c.sync(remote)
	r := noHash{Remote: remote, name: "Not/S1/page.json"}
	res, err := SyncOnce(OSFS{}, c.root, r, &c.st, nil, time.Now())
	if err != nil || len(res.Errors) != 1 || res.Removed+res.Deleted != 0 || c.read("Not/S1/page.json") != "sayfa" {
		t.Fatalf("an entry with no hash: %+v %v", res, err)
	}
}

// A remote whose tombstones claim every file synced before is held too, and a file of the library's top that a
// sync takes away goes to the trash, from which it comes back (#147).
func TestSyncGuardTombstonesAndTopFiles(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/A/page.json", "bir")
	a.write("Not/B/page.json", "iki")
	a.write("kök.txt", "kökte")
	a.sync(remote)
	b.sync(remote)
	for _, n := range []string{"Not/A/page.json", "Not/B/page.json", "kök.txt"} {
		os.Remove(filepath.Join(b.root, filepath.FromSlash(n)))
	}
	b.sync(remote) // tombstones for all three
	res := a.sync(remote)
	if res.Held != 3 || a.read("Not/A/page.json") != "bir" || a.read("kök.txt") != "kökte" {
		t.Fatalf("tombstones for everything were taken at their word: %+v", res)
	}
	a.st.AllowRemovals = true
	res = a.sync(remote)
	a.st.AllowRemovals = false
	if res.Held != 0 || a.read("kök.txt") != "<yok>" {
		t.Fatalf("not removed when allowed: %+v", res)
	}
	lib, err := OpenLibrary(a.root)
	if err != nil {
		t.Fatal(err)
	}
	var files *TrashItem
	for _, it := range lib.Trash() {
		if it.Kind == "files" {
			files = it
		}
	}
	if files == nil {
		t.Fatal("the top's file is not in the trash")
	}
	if _, _, err := lib.Restore(files); err != nil || a.read("kök.txt") != "kökte" {
		t.Fatalf("not back: %v", err)
	}
}

func TestHTTPRemoteTransport(t *testing.T) {
	old := HTTPTransport
	t.Cleanup(func() { HTTPTransport = old })

	HTTPTransport = nil
	if got := NewHTTPRemote("https://example.com", "tok").client.Transport; got != http.DefaultTransport {
		t.Fatalf("nil HTTPTransport used %T, want http.DefaultTransport", got)
	}

	custom := &http.Transport{}
	HTTPTransport = custom
	if got := NewHTTPRemote("https://example.com", "tok").client.Transport; got != custom {
		t.Fatalf("custom HTTPTransport used %#v, want %#v", got, custom)
	}
}

func TestSyncSkipsNestedGitOnPush(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/A/page.json", "bir")
	a.write(".git/config", "root secret")
	a.write("Not/.git/HEAD", "ref: refs/heads/main")
	a.write("Not/Alt/.GIT/hooks/pre-commit", "#!/bin/sh\nid\n")
	// Even if an older state tracked a .git entry, sync should forget it without tombstoning.
	a.st.Files = map[string]fileSync{"Not/.git/HEAD": {Local: HashOf([]byte("x"))}}

	res := a.sync(remote)
	if res.Pushed != 1 {
		t.Fatalf("pushed = %d, want 1 (only page.json): %+v", res.Pushed, res)
	}
	entries, err := remote.List()
	if err != nil {
		t.Fatal(err)
	}
	for name := range entries {
		if hasGitSegment(name) || strings.HasSuffix(name, ".git") {
			t.Fatalf("remote received .git entry %q", name)
		}
	}
	if _, ok := entries["Not/A/page.json"]; !ok || len(entries) != 1 {
		t.Fatalf("unexpected remote entries: %+v", entries)
	}
	if hasGitSegment("Not/.git/HEAD") {
		if _, ok := a.st.Files["Not/.git/HEAD"]; ok {
			t.Fatal("stale .git state entry was not purged")
		}
	}
	b.sync(remote)
	if b.read("Not/A/page.json") != "bir" {
		t.Fatalf("b did not pull normal page: %q", b.read("Not/A/page.json"))
	}
	if a.read("Not/.git/HEAD") == "<yok>" {
		t.Fatal("local .git file on device a was unexpectedly deleted")
	}
}

// An attachment the remote no longer has is kept in the trash as its page's files, on this device alone: it is
// not uploaded as something new, and put back it goes into its page's folder and up again (#456).
func TestSyncRemovedAttachmentRestored(t *testing.T) {
	remoteDir := t.TempDir()
	a, b := newDevice(t), newDevice(t)
	a.write("notlar/selam/page.json", `{"meta":{"title":"Selam"},"body":[]}`)
	a.write("notlar/selam/resim.png", "png")
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	os.Remove(filepath.Join(b.root, "notlar", "selam", "resim.png")) // by hand, not into the trash
	b.sync(DirRemote{Root: remoteDir})
	a.sync(DirRemote{Root: remoteDir})
	if res := a.sync(DirRemote{Root: remoteDir}); res.Pushed != 0 {
		t.Fatalf("the trash went up: %+v", res)
	}
	if got, _ := filepath.Glob(filepath.Join(remoteDir, TrashDir, "*")); len(got) != 0 {
		t.Fatalf("the remote has the trash: %v", got)
	}
	lib := &Library{Root: a.root, FS: OSFS{}}
	items := lib.Trash()
	if len(items) != 1 || items[0].Title != "resim.png" || !strings.HasPrefix(filepath.Base(items[0].Dir), LocalTrash) {
		t.Fatalf("trash: %+v", items)
	}
	if _, _, err := lib.Restore(items[0]); err != nil {
		t.Fatal(err)
	}
	if a.read("notlar/selam/resim.png") != "png" || len(lib.Trash()) != 0 {
		t.Fatal("not put back")
	}
	a.sync(DirRemote{Root: remoteDir})
	b.sync(DirRemote{Root: remoteDir})
	if b.read("notlar/selam/resim.png") != "png" {
		t.Fatal("the restored file did not go to the other device")
	}
}

// Files a sync took from a page come back with it when the page is put back from the trash, and alone they wait
// for it (#456).
func TestRemovedFilesComeBackWithTheirPage(t *testing.T) {
	lib, err := OpenLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, err := lib.NewCollection("Notes")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.NewPage(nil, "Trip")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(p.Dir, "map.png"), []byte("png"), 0o644)
	rel, _ := filepath.Rel(lib.Root, p.Dir)
	gone := path.Join(filepath.ToSlash(rel), "map.png")
	if _, failed := syncTrash(lib.FS, lib.Root, []string{gone}, map[string]string{}, map[string]bool{}, time.Now(), false); len(failed) > 0 {
		t.Fatal(failed)
	}
	if _, err := lib.TrashPage(p); err != nil {
		t.Fatal(err)
	}
	var files, page *TrashItem
	for _, it := range lib.Trash() {
		switch it.Kind {
		case "files":
			files = it
		case "page":
			page = it
		}
	}
	if files == nil || page == nil {
		t.Fatalf("trash: %+v", lib.Trash())
	}
	if _, _, err := lib.Restore(files); err == nil {
		t.Fatal("the files came back with no page to go to")
	}
	_, back, err := lib.Restore(page)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(back.Dir, "map.png")); err != nil || string(b) != "png" {
		t.Fatalf("the file did not come back with its page: %v", err)
	}
	if n := len(lib.Trash()); n != 0 {
		t.Fatalf("%d items left in the trash", n)
	}
}

// A passphrase is checked against the remote's sealed index when the remote is opened: the right one opens it, a
// wrong one (a typo when joining a second device) is refused (#153). Before there is an index, the check put beside
// the salt by the first passphrase does it (#562); a remote whose salt came before the check takes any, and is not
// given a check by a key it cannot check.
func TestSyncOpenEncChecksPassphrase(t *testing.T) {
	inner := DirRemote{Root: t.TempDir()}
	if e, err := OpenEnc(inner, "parola"); err != nil || e.Checked() { // a new remote: the salt and the check are made
		t.Fatalf("a new remote: %v, checked against nothing %v", err, e != nil && e.Checked())
	}
	if _, err := inner.Get(CheckFile); err != nil {
		t.Fatalf("no check beside the salt: %v", err)
	}
	if e, err := OpenEnc(inner, "başka"); !errors.Is(err, ErrWrongPassphrase) || e != nil {
		t.Fatalf("a wrong passphrase before any index: %v", err)
	}
	if e, err := OpenEnc(inner, "parola"); err != nil || !e.Checked() || e.HasIndex() {
		t.Fatalf("the right passphrase before any index: %v", err)
	}
	old := DirRemote{Root: t.TempDir()} // a salt from before the check
	OpenEnc(old, "parola")
	os.Remove(old.file(CheckFile))
	if e, err := OpenEnc(old, "başka"); err != nil || e.Checked() {
		t.Fatalf("a remote with no index and no check refused a passphrase, or said it was checked: %v", err)
	}
	if _, err := old.Get(CheckFile); err == nil {
		t.Fatal("a key that could not be checked put the check")
	}
	e, _ := OpenEnc(inner, "parola")
	a := newDevice(t)
	a.write("Not/Bir/page.json", "bir")
	a.sync(e)
	if e, err := OpenEnc(inner, "parola"); err != nil || !e.HasIndex() {
		t.Fatalf("the right passphrase: %v", err)
	}
	if e, err := OpenEnc(inner, "parol"); !errors.Is(err, ErrWrongPassphrase) || e != nil {
		t.Fatalf("a wrong passphrase: %v", err)
	}
	salt, _ := inner.Get(SaltFile)
	key, _ := DeriveKey("parola", salt)
	if back, err := KeyFromRecovery(RecoveryKey(key)); err != nil || !bytes.Equal(back, e.Key) {
		t.Fatal("the recovery key is not the key the remote was opened with")
	}
}

// pauseRemote runs pause once, around the first put of a file (not the index or the salt): before it when
// before is set, after it otherwise. It stands for the time between one device's steps of a pass, in which
// another device makes a whole pass of its own.
type pauseRemote struct {
	Remote
	before bool
	pause  func()
}

func (p *pauseRemote) Put(name string, data []byte, prev string) error {
	f := p.pause
	if name == IndexFile || name == SaltFile || f == nil {
		return p.Remote.Put(name, data, prev)
	}
	p.pause = nil
	if p.before {
		f()
	}
	err := p.Remote.Put(name, data, prev)
	if !p.before {
		f()
	}
	return err
}

// conflictCopies is the texts of the conflict copies of name in the device's folder.
func (d *device) conflictCopies(name string) []string {
	d.t.Helper()
	dir := filepath.Join(d.root, filepath.FromSlash(path.Dir(name)))
	ents, _ := os.ReadDir(dir)
	var out []string
	for _, e := range ents {
		if strings.Contains(e.Name(), "çakışma") {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			out = append(out, string(b))
		}
	}
	return out
}

// Two devices make a new file of the same path (today's journal page), one while the other is in the middle of
// its pass: neither text is written over, one is at the path and the other kept beside it as a conflict copy, on
// both devices (#149). The other device's pass comes before the first one's file is put, and after it.
func TestSyncEncryptedSameNewPathTwoDevices(t *testing.T) {
	const name = "Günlük/2026-11-15/page.json"
	for _, before := range []bool{true, false} {
		t.Run(fmt.Sprint("before=", before), func(t *testing.T) {
			inner := DirRemote{Root: t.TempDir()}
			open := func(r Remote) *EncRemote {
				e, err := OpenEnc(r, "parola")
				if err != nil {
					t.Fatal(err)
				}
				return e
			}
			a, b := newDevice(t), newDevice(t)
			a.write(name, "A'nın günü")
			b.write(name, "B'nin günü")
			var bErr error
			pause := &pauseRemote{Remote: inner, before: before, pause: func() {
				_, bErr = SyncOnce(OSFS{}, b.root, open(inner), &b.st, nil, time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC))
			}}
			if _, err := SyncOnce(OSFS{}, a.root, open(pause), &a.st, nil, time.Date(2026, 11, 15, 9, 0, 1, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			if bErr != nil {
				t.Fatal(bErr)
			}
			// the one whose put lost the race is told so, and meets the other's file as a conflict at its next pass
			for i := 0; i < 2; i++ {
				for _, d := range []*device{a, b} {
					if _, err := SyncOnce(OSFS{}, d.root, open(inner), &d.st, nil, time.Date(2026, 11, 15, 9, 1, i, 0, time.UTC)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if a.read(name) != b.read(name) {
				t.Fatalf("the devices disagree: %q, %q", a.read(name), b.read(name))
			}
			// Neither text is written over: the winner is at name on both devices, and the loser kept its
			// own copy locally without spreading conflict files to the other device.
			var all []string
			var copies int
			for _, d := range []*device{a, b} {
				all = append(all, d.read(name))
				cc := d.conflictCopies(name)
				copies += len(cc)
				all = append(all, cc...)
			}
			if copies != 1 || !slices.Contains(all, "A'nın günü") || !slices.Contains(all, "B'nin günü") {
				t.Fatalf("copies=%d all=%q: expected both texts kept with 1 local conflict copy", copies, all)
			}
		})
	}
}

// A name in the sealed index whose file never went up (a pass that stopped between the two) is harmless to
// every other device: it is not listed, nothing is pulled or deleted for it, a device that has it synced keeps
// it, and a device that makes a file of that path sends it up as new.
func TestSyncEncryptedNameWithoutFile(t *testing.T) {
	inner := DirRemote{Root: t.TempDir()}
	open := func() *EncRemote {
		e, err := OpenEnc(inner, "parola")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	b := newDevice(t)
	b.write("Not/Bir/page.json", "bir")
	b.sync(open())
	if err := open().Announce([]string{"Not/Yeni/page.json", "Not/Bir/page.json"}); err != nil {
		t.Fatal(err)
	}
	if list, err := open().List(); err != nil || len(list) != 1 {
		t.Fatalf("listed: %v %v", list, err)
	}
	if res := b.sync(open()); res.Pushed+res.Pulled+res.Removed+res.Held+len(res.Conflicts) != 0 {
		t.Fatalf("a name with no file did something: %+v", res)
	}
	c := newDevice(t)
	c.write("Not/Yeni/page.json", "yeni")
	if res := c.sync(open()); res.Pushed != 1 || res.Pulled != 1 {
		t.Fatalf("the new device: %+v", res)
	}
	if res := b.sync(open()); res.Pulled != 1 || b.read("Not/Yeni/page.json") != "yeni" || b.read("Not/Bir/page.json") != "bir" {
		t.Fatalf("after: %+v", res)
	}
}

// A folder remote's listing leaves out the temporary files a Put writes before its rename, and a file gone by the
// time it is read (another program renaming or removing it as the folder is walked) is held: the pass neither fails
// nor deletes the copy here, and the next pass takes the file as it is then (#566). A link to nothing stands in for
// the file gone between the folder's read and the file's.
func TestSyncDirRemoteFileGoneMidWalk(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a := newDevice(t)
	a.write("Not/collection.json", `{"name":"Not"}`)
	a.write("Not/Bir/page.json", "bir")
	a.sync(remote)
	page := remote.file("Not/Bir/page.json")
	os.MkdirAll(filepath.Dir(remote.file("Not/İki/page.json")), 0o755)
	os.WriteFile(remote.file("Not/İki/page.json")+".tmp~", []byte("half"), 0o644)
	saved, _ := os.ReadFile(page)
	os.Remove(page)
	if err := os.Symlink(filepath.Join(remote.Root, "nowhere"), page); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	list, err := remote.List()
	if err != nil {
		t.Fatalf("a file gone mid-walk fails the listing: %v", err)
	}
	for n := range list {
		if strings.HasSuffix(n, ".tmp~") {
			t.Fatalf("a Put's temporary file is listed: %v", list)
		}
	}
	if e := list["Not/Bir/page.json"]; !e.Held {
		t.Fatalf("the file gone mid-walk: %+v", e)
	}
	before := a.st.Files["Not/Bir/page.json"]
	if res := a.sync(remote); res.Pulled+res.Removed+res.Pushed != 0 || a.read("Not/Bir/page.json") != "bir" {
		t.Fatalf("a pass with the file gone mid-walk: %+v, here %q", res, a.read("Not/Bir/page.json"))
	}
	if a.st.Files["Not/Bir/page.json"] != before {
		t.Fatalf("its state moved: %+v, was %+v", a.st.Files["Not/Bir/page.json"], before)
	}
	// back, changed by another device: the next pass takes it
	os.Remove(page)
	b := newDevice(t)
	b.sync(remote) // it has the file but the one gone: nothing of Bir
	os.WriteFile(page, saved, 0o644)
	b.sync(remote)
	b.write("Not/Bir/page.json", "bir, b")
	b.sync(remote)
	if res := a.sync(remote); res.Pulled != 1 || a.read("Not/Bir/page.json") != "bir, b" {
		t.Fatalf("the pass after: %+v, here %q", res, a.read("Not/Bir/page.json"))
	}
}

// The server's refusals are named (#155): a file over its size is refused here and not sent, a full quota is told from
// a file too large, and a token it no longer takes is no "offline".
func TestHTTPRemoteRefusals(t *testing.T) {
	AllowHTTP = true
	defer func() { AllowHTTP = false }()
	var puts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/files/big":
			puts++
		case "/files/quota":
			http.Error(w, "quota", http.StatusRequestEntityTooLarge)
		case "/files/large":
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		default:
			http.Error(w, "no", http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	r := NewHTTPRemote(srv.URL, "jeton")
	if err := r.Put("big", make([]byte, MaxFileBytes+1), ""); !errors.Is(err, ErrTooLarge) || puts != 0 {
		t.Errorf("a file over the size: %v, sent %d", err, puts)
	}
	if err := r.Put("quota", []byte("x"), ""); !errors.Is(err, ErrQuotaFull) {
		t.Errorf("a full quota: %v", err)
	}
	if err := r.Put("large", []byte("x"), ""); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large for the server: %v", err)
	}
	if _, err := r.List(); !errors.Is(err, ErrDeviceRefused) || isTransport(err) {
		t.Errorf("a token refused: %v", err)
	}
}

// A transfer that keeps moving is not cut off however long it takes; one that stops moving is, after transferIdle,
// not after a minute; and a pass whose requests do not get through stops after transportStop of them (#155).
func TestHTTPRemoteIdle(t *testing.T) {
	AllowHTTP = true
	was := transferIdle
	transferIdle = 300 * time.Millisecond
	defer func() { AllowHTTP, transferIdle = false, was }()
	var mu sync.Mutex
	gets := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/files/slow": // a second, a little at a time
			for i := 0; i < 10; i++ {
				w.Write([]byte("0123456789"))
				w.(http.Flusher).Flush()
				time.Sleep(100 * time.Millisecond)
			}
		case r.URL.Path == "/files":
			json.NewEncoder(w).Encode(map[string]RemoteEntry{"A/a": {Hash: "1"}, "A/b": {Hash: "2"}, "A/c": {Hash: "3"}, "A/d": {Hash: "4"}, "A/e": {Hash: "5"}})
		default: // gone quiet
			mu.Lock()
			gets++
			mu.Unlock()
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
	}))
	defer srv.Close()
	r := NewHTTPRemote(srv.URL, "jeton")
	if b, err := r.Get("slow"); err != nil || len(b) != 100 {
		t.Fatalf("a slow transfer that moves: %v, %d bytes", err, len(b))
	}
	start := time.Now()
	if _, err := r.Get("quiet"); !isTransport(err) || time.Since(start) > 2*time.Second {
		t.Fatalf("a server gone quiet: %v after %v", err, time.Since(start))
	}
	d := newDevice(t)
	_, err := SyncOnce(OSFS{}, d.root, r, &d.st, nil, time.Now())
	mu.Lock()
	n := gets
	mu.Unlock()
	if err == nil || n-1 > transportStop { // the one before was Get("quiet")
		t.Fatalf("the pass: %v, after %d requests that did not get through", err, n-1)
	}
}

// BeforeChange is called once by a pass that changes something here, before its first change, and not by one that
// changes nothing here: a backup is taken then, not before every pass (#150).
func TestSyncBeforeChange(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	a, b := newDevice(t), newDevice(t)
	a.write("Not/Bir/page.json", "bir")
	calls := 0
	a.st.BeforeChange = func() { calls++ }
	a.sync(remote) // it only sends
	if calls != 0 {
		t.Fatalf("a pass that only sent called it %d times", calls)
	}
	a.write("Not/Iki/page.json", "iki")
	a.sync(remote)
	b.st.BeforeChange = func() {
		calls++
		if b.read("Not/Bir/page.json") != "<yok>" {
			t.Error("called after a change")
		}
	}
	b.sync(remote) // it brings two files down
	if calls != 1 {
		t.Fatalf("a pass that brought files down called it %d times", calls)
	}
	b.sync(remote)
	if calls != 1 {
		t.Fatalf("a pass with nothing to do called it: %d", calls)
	}
}

// A folder remote's file whose size and time are those it had when last read is not read again; one written since
// is; one written just now is not taken from what was kept, a write in the same second keeping its time (#151).
func TestDirRemoteHashKept(t *testing.T) {
	remote := DirRemote{Root: t.TempDir()}
	p := remote.file("Not/a.json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("one"), 0o644)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
	first, _ := remote.List()
	os.WriteFile(p, []byte("two"), 0o644) // the same size, its time put back: taken for the file kept
	os.Chtimes(p, old, old)
	if again, _ := remote.List(); again["Not/a.json"] != first["Not/a.json"] {
		t.Fatal("read again, its size and time as they were")
	}
	later := old.Add(time.Minute)
	os.Chtimes(p, later, later)
	if got, _ := remote.List(); got["Not/a.json"].Hash != HashOf([]byte("two")) {
		t.Fatal("not read again after its time changed")
	}
	q := remote.file("Not/b.json") // written just now: not kept
	os.WriteFile(q, []byte("one"), 0o644)
	remote.List()
	os.WriteFile(q, []byte("two"), 0o644)
	if got, _ := remote.List(); got["Not/b.json"].Hash != HashOf([]byte("two")) {
		t.Fatal("a file written just now was taken from what was kept")
	}
}

// A pass with a server that counts its writes exactly lists the remote only when another device wrote since this one's
// last pass: a pass that only sends what was typed, or has nothing to do, takes what the state knows for the listing.
// Another device's write, before the pass or in the middle of it, makes the next pass list, and what it wrote comes
// down. A server that does not count exactly is listed at every pass (#151).
func TestSyncCountedSkipsTheListing(t *testing.T) {
	AllowHTTP = true
	defer func() { AllowHTTP = false }()
	for _, sealed := range []bool{false, true} {
		fs := &fakeServer{files: map[string][]byte{}, dead: map[string]bool{}, token: "jeton", exact: true}
		srv := httptest.NewServer(fs)
		remote := func() Remote { // new for each pass, as the app makes it
			var r Remote = NewHTTPRemote(srv.URL, "jeton")
			if sealed {
				r = sealRemote(t, r, false)
			}
			return r
		}
		a, b := newDevice(t), newDevice(t)
		pass := func(d *device) SyncResult {
			t.Helper()
			res, err := SyncCounted(OSFS{}, d.root, remote(), &d.st, nil, time.Now())
			if err != nil || len(res.Errors) > 0 {
				t.Fatalf("sealed %v: %v %v", sealed, err, res.Errors)
			}
			return res
		}
		a.write("Not/Bir/page.json", "bir")
		if res := pass(a); !res.Listed || a.st.Counter == 0 {
			t.Fatalf("sealed %v: the first pass: listed %v, counter %d", sealed, res.Listed, a.st.Counter)
		}
		listings := fs.listings
		if res := pass(a); res.Listed || fs.listings != listings {
			t.Fatalf("sealed %v: a pass with nothing to do listed the remote", sealed)
		}
		a.write("Not/Bir/page.json", "bir, sonra")
		if res := pass(a); res.Listed || res.Pushed != 1 || a.st.Counter != fs.changes {
			t.Fatalf("sealed %v: a pass that sent: listed %v, pushed %d, counter %d of %d", sealed, res.Listed, res.Pushed, a.st.Counter, fs.changes)
		}
		if res := pass(a); res.Listed {
			t.Fatalf("sealed %v: the pass after its own writes listed the remote", sealed)
		}
		// another device writes: the next pass lists, and brings it down
		pass(b)
		b.write("Not/Iki/page.json", "iki")
		pass(b)
		if res := pass(a); !res.Listed || a.read("Not/Iki/page.json") != "iki" {
			t.Fatalf("sealed %v: after another device wrote: listed %v, %q", sealed, res.Listed, a.read("Not/Iki/page.json"))
		}
		// another device writes in the middle of a pass: the pass after it lists
		pass(a)
		a.write("Not/Bir/page.json", "bir, üçüncü")
		fs.onPut = func() {
			fs.files["Not/Uc/page.json"] = []byte("üç")
			fs.changes++
		}
		if !sealed { // a plain remote's names are the paths: another device's file can be put as one
			pass(a)
			if a.st.Counter != 0 {
				t.Fatal("a write of another device in the middle of the pass was taken for none")
			}
			if res := pass(a); !res.Listed || a.read("Not/Uc/page.json") != "üç" {
				t.Fatalf("after a write in the middle of a pass: listed %v, %q", res.Listed, a.read("Not/Uc/page.json"))
			}
		}
		fs.onPut = nil
		// a server that does not count exactly is listed at every pass
		fs.exact = false
		if res := pass(a); !res.Listed {
			t.Fatalf("sealed %v: a server that is not exact was not listed", sealed)
		}
		srv.Close()
	}
}
