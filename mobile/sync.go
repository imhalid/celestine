package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/imhalid/celestine/internal/account"
	"github.com/imhalid/celestine/internal/library"
	"github.com/imhalid/celestine/mobile/locales"
)

// Sync is the desktop's (#634): the same account (internal/account), the same end-to-end encrypted remote and the
// same pass of the library (library.SyncCounted), over the phone's folder of pages. The token and the data key are in
// the system's secret store (MyGo's Secrets: Android's keystore), the account's address in the settings. A pass runs
// as the app opens and comes back, a moment after the typing stops, every few minutes while it shows, and when asked;
// the screens read the library again after one brought pages.

// The secrets' names in the store.
const (
	secretService  = "celestine"
	secretToken    = "syncToken"
	secretKey      = "syncKey"
	syncQuiet      = 2 * time.Second  // a pass this long after the typing stopped
	syncEvery      = 5 * time.Minute  // and one this often while the app shows
	syncOnActivate = 20 * time.Second // and one as the app comes back, when the last is older
)

// A secretStore keeps the account's secrets by name: the system's, or a test's.
type secretStore interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

// secrets is the app's secret store.
var secrets secretStore = mygo.Secrets.Service(secretService)

// syncState is the sync as the screens tell it.
type syncState struct {
	busy    bool
	err     string    // why the last pass failed, in the app's words; "" when it did not
	at      time.Time // when the last pass ended well
	tried   time.Time // when the last pass started
	due     time.Time // when a pass is due, the typing having stopped; zero for none
	token   string    // the device's token, read once from the store
	key     []byte    // the data key, likewise
	loaded  bool      // the secrets were read
	signing bool      // a sign-in is on its way
	signErr string    // why it failed
	email   string    // the sign-in's fields
	pass    string
}

// signedIn reports whether the phone has an account to sync with.
func (a *app) signedIn() bool {
	a.loadSecrets()
	return a.settings.AccountUser != "" && a.sy.token != "" && len(a.sy.key) == 32
}

// loadSecrets reads the token and the data key from the store, once.
func (a *app) loadSecrets() {
	if a.sy.loaded {
		return
	}
	a.sy.loaded = true
	if b, err := secrets.Get(secretToken); err == nil {
		a.sy.token = string(b)
	}
	if b, err := secrets.Get(secretKey); err == nil {
		a.sy.key, _ = base64.StdEncoding.DecodeString(string(b))
	}
}

// syncServer is the server of the account and of the sync.
func (a *app) syncServer() string {
	if s := strings.TrimSpace(a.settings.SyncURL); s != "" {
		return s
	}
	return account.DefaultServer
}

// newClient is a client of the account's server, its errors in the app's words.
func (a *app) newClient() *account.Client {
	cl := account.New(a.syncServer(), nil, func() string { return "Android" })
	cl.Messages = func(err error) error {
		var st account.StatusError
		switch {
		case errors.Is(err, account.ErrDecrypt):
			return errors.New(locales.SyncErrDecrypt())
		case errors.As(err, &st):
			return errors.New(locales.SyncErrServer(strconv.Itoa(st.Status)))
		}
		return err
	}
	return cl
}

// serverWords is what the server said, which it says in Turkish (cloudflare/sync/auth.js), in the app's words.
func serverWords(s string) string {
	switch s {
	case "e-posta ya da şifre yanlış":
		return locales.SyncErrWrong()
	case "çok fazla deneme, sonra tekrar dene":
		return locales.SyncErrTooMany()
	}
	return s
}

// signIn signs the phone in with the sign-in's fields, away from the window, and syncs once it is.
func (a *app) signIn() {
	email, pass := strings.TrimSpace(a.sy.email), a.sy.pass
	if email == "" || pass == "" {
		a.sy.signErr = locales.SyncFill()
		return
	}
	if a.sy.signing {
		return
	}
	a.sy.signing, a.sy.signErr = true, ""
	cl := a.newClient()
	go func() {
		token, key, err := cl.Login(email, pass)
		a.update(func() {
			a.sy.signing = false
			if err != nil {
				a.sy.signErr = serverWords(err.Error())
				return
			}
			if err := secrets.Set(secretToken, []byte(token)); err != nil {
				a.sy.signErr = err.Error()
				return
			}
			if err := secrets.Set(secretKey, []byte(base64.StdEncoding.EncodeToString(key))); err != nil {
				secrets.Delete(secretToken)
				a.sy.signErr = err.Error()
				return
			}
			a.sy.token, a.sy.key, a.sy.loaded = token, key, true
			a.sy.pass = ""
			a.settings.AccountUser = account.Name(email)
			a.saveSettings()
			if a.sheet == sheetSignIn {
				a.sheet = sheetSettings
			}
			a.syncNow()
		})
	}()
}

// signOut signs the phone out: the server forgets its token, the store its secrets; the pages stay.
func (a *app) signOut() {
	cl, token := a.newClient(), a.sy.token
	go cl.Logout(token) // best done; a token the server keeps signs nothing in without the data key
	secrets.Delete(secretToken)
	secrets.Delete(secretKey)
	a.sy = syncState{loaded: true}
	a.settings.AccountUser = ""
	a.saveSettings()
}

// syncDir is where the sync keeps what it knows: the state of the last pass and the pages as last synced.
func (a *app) syncDir() string { return filepath.Join(a.dir, "sync") }

func (a *app) loadSyncState() *library.SyncState {
	st := &library.SyncState{}
	if b, err := os.ReadFile(filepath.Join(a.syncDir(), "state.json")); err == nil {
		json.Unmarshal(b, st)
	}
	st.Bases = library.DirBases{Root: filepath.Join(a.syncDir(), "bases")}
	return st
}

func (a *app) saveSyncState(st *library.SyncState) {
	if b, err := json.Marshal(st); err == nil && os.MkdirAll(a.syncDir(), 0o700) == nil {
		library.WriteFilePrivate(filepath.Join(a.syncDir(), "state.json"), b)
	}
}

// markPristine notes the files a new library made for itself, so that its first pass takes the account's copies of
// them with no conflict, as the desktop's does: a phone signing in to an account is not a conflict over its journal.
func (a *app) markPristine() {
	files, err := library.PristineOf(a.lib.FS, a.lib.Root)
	if err != nil {
		return
	}
	st := a.loadSyncState()
	st.Pristine = files
	a.saveSyncState(st)
}

// remoteID names the remote for the sync state, as the desktop names it (syncRemoteID): the server and the account,
// and the key; hashed, so that the key is not written beside the state.
func (a *app) remoteID() string {
	id := "server\x00" + base64.StdEncoding.EncodeToString(a.sy.key) + "\x00" + strings.TrimRight(a.syncServer(), "/") +
		"\x00account:" + a.settings.AccountUser
	return library.HashOf([]byte(id))
}

// syncNow makes a pass in the background: what is typed is saved first, and the library is read again if pages came.
// Only what the One Day mobile app actually uses is synced: top-level collection headers (to locate the journal and
// its date format), today's journal page.json (±1 day for timezone drift), and any unsynced local journal edits.
// Non-journal collections, past days, images/covers/attachments, and the .files vault are skipped without ever
// deleting them on the remote.
func (a *app) syncNow() {
	if a.sy.busy || !a.signedIn() {
		return
	}
	server, token, key := a.syncServer(), a.sy.token, a.sy.key
	makeRemote := func() (library.Remote, error) {
		return library.NewEncRemote(library.NewHTTPRemote(server, token), key)
	}
	if _, err := makeRemote(); err != nil {
		a.sy.err = err.Error()
		return
	}
	a.flush()
	now := a.now()
	a.sy.busy, a.sy.tried, a.sy.due = true, time.Now(), time.Time{}
	st := a.loadSyncState()
	st.ForRemote(a.remoteID())
	fsys, root := a.lib.FS, a.lib.Root
	go func() {
		res, err := syncOneDay(fsys, root, makeRemote, st, now)
		a.update(func() {
			a.sy.busy = false
			a.saveSyncState(st)
			switch {
			case errors.Is(err, library.ErrDeviceRefused): // the server no longer takes this phone
				a.signOut()
				a.sy.err = locales.SyncRefused()
			case err != nil:
				a.sy.err = locales.SyncOffline()
			default:
				a.sy.err, a.sy.at = "", time.Now()
				if len(res.Errors) > 0 {
					a.sy.err = res.Errors[0]
				}
				if res.Pulled+res.Removed+res.Merged > 0 {
					a.reload()
					a.say(locales.SyncCame(res.Pulled + res.Merged))
				}
				if len(res.Conflicts) > 0 {
					a.say(locales.SyncConflicts(len(res.Conflicts)))
				}
			}
		})
	}()
}

// mobileSkip lists top-level library directories the Android app never walks or syncs.
var mobileSkip = map[string]bool{".git": true, library.VaultDir: true}

// syncOneDay runs selective sync for the One Day mobile app:
//   - If the phone does not yet have a journal collection locally, it peeks only at top-level */collection.json
//     headers from the remote in memory to identify the journal folder and its date format (never writing other
//     collections to disk).
//   - Then it runs a single SyncCounted pass scoped strictly to the journal's collection.json, today's journal
//     page.json (±1 day for timezone drift), and any unsynced local journal page.json.
func syncOneDay(fsys library.FS, root string, makeRemote func() (library.Remote, error), st *library.SyncState, now time.Time) (library.SyncResult, error) {
	defer func() { st.Want = nil }()
	journalDirs, formats := localJournalDirs(fsys, root)
	if len(journalDirs) == 0 || st.Scope == "" {
		if r, err := makeRemote(); err == nil {
			if rj, rf, derr := remoteJournalDirs(r); derr == nil {
				for d := range rj {
					journalDirs[d] = true
				}
				for f := range rf {
					formats[f] = true
				}
			}
		}
	}
	want, scope := mobileSyncScope(fsys, root, st, journalDirs, formats, now)
	st.Want = want
	st.SetScope(scope)
	r, err := makeRemote()
	if err != nil {
		return library.SyncResult{}, err
	}
	return library.SyncCounted(fsys, root, r, st, mobileSkip, now)
}

type collHeader struct {
	Name          string `json:"name"`
	Journal       bool   `json:"journal"`
	JournalFormat string `json:"journalFormat"`
}

// localJournalDirs inspects top-level local */collection.json files to find the journal folder(s) and date formats.
func localJournalDirs(fsys library.FS, root string) (journalDirs, formats map[string]bool) {
	journalDirs, legacyDirs := map[string]bool{}, map[string]bool{}
	formats = map[string]bool{"": true}
	ents, err := fsys.ReadDir(root)
	if err != nil {
		return journalDirs, formats
	}
	for _, e := range ents {
		if !e.IsDir() || mobileSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		b, err := fsys.ReadFile(filepath.Join(root, e.Name(), library.CollectionFile))
		if err != nil {
			continue
		}
		classifyCollection(e.Name(), b, journalDirs, legacyDirs, formats)
	}
	if len(journalDirs) == 0 {
		journalDirs = legacyDirs
	}
	return journalDirs, formats
}

// remoteJournalDirs peeks only at top-level */collection.json files on the remote (in memory, without writing
// non-journal collections to local disk) so a fresh phone locates its journal collection in a single sync pass.
func remoteJournalDirs(r library.Remote) (journalDirs, formats map[string]bool, err error) {
	entries, err := r.List()
	if err != nil {
		return nil, nil, err
	}
	journalDirs, legacyDirs := map[string]bool{}, map[string]bool{}
	formats = map[string]bool{"": true}
	for name, entry := range entries {
		if entry.Deleted || entry.Held {
			continue
		}
		parts := strings.Split(name, "/")
		if len(parts) != 2 || parts[1] != library.CollectionFile || mobileSkip[parts[0]] || strings.HasPrefix(parts[0], ".") {
			continue
		}
		b, gerr := r.Get(name)
		if gerr != nil {
			continue
		}
		classifyCollection(parts[0], b, journalDirs, legacyDirs, formats)
	}
	if len(journalDirs) == 0 {
		journalDirs = legacyDirs
	}
	return journalDirs, formats, nil
}

func classifyCollection(dir string, raw []byte, journalDirs, legacyDirs, formats map[string]bool) {
	var meta collHeader
	if json.Unmarshal(raw, &meta) != nil {
		return
	}
	if meta.Journal {
		journalDirs[dir] = true
		formats[meta.JournalFormat] = true
	} else if strings.EqualFold(meta.Name, journalName) || strings.EqualFold(meta.Name, "Günlük") {
		legacyDirs[dir] = true
		formats[meta.JournalFormat] = true
	}
}

// mobileSyncScope builds the selective path predicate for Android:
//   - The journal collection's collection.json header.
//   - Today's journal page.json (±1 day buffer for timezone drift) inside journal collection(s).
//   - Any local journal page.json with unsynced local edits (e.g. written offline before midnight rollover).
//
// Everything else (other collections, past journal days, covers, images, attachments, .files vault) is skipped.
func mobileSyncScope(fsys library.FS, root string, st *library.SyncState, journalDirs, formats map[string]bool, now time.Time) (want func(string) bool, scopeKey string) {
	if formats == nil {
		formats = map[string]bool{"": true}
	}
	// Build allowed day slugs for yesterday, today, and tomorrow in current, Turkish, and English locales.
	today := startOfDay(now)
	daySlugs := map[string]bool{}
	for _, offset := range []int{-1, 0, 1} {
		d := today.AddDate(0, 0, offset)
		daySlugs[d.Format("2006-01-02")] = true
		for layout := range formats {
			for _, label := range []string{
				formatDay(layout, d),
				formatDayIn(locales.In("tr"), layout, d),
				formatDayIn(locales.In("en"), layout, d),
			} {
				if s := library.Slug(label); s != "" {
					daySlugs[s] = true
				}
			}
		}
	}

	// Include any local journal page.json that has unsynced edits so offline notes written before midnight still push.
	dirtyLocal := map[string]bool{}
	for jdir := range journalDirs {
		ents, err := fsys.ReadDir(filepath.Join(root, jdir))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			rel := path.Join(jdir, e.Name(), library.PageFileName)
			b, err := fsys.ReadFile(filepath.Join(root, jdir, e.Name(), library.PageFileName))
			if err != nil {
				continue
			}
			synced := ""
			if st != nil && st.Files != nil {
				synced = st.Files[rel].Local
			}
			if synced == "" || library.HashOf(b) != synced {
				dirtyLocal[rel] = true
			}
		}
	}

	sortedKeys := func(m map[string]bool) string {
		ks := make([]string, 0, len(m))
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return strings.Join(ks, ",")
	}
	scopeKey = sortedKeys(journalDirs) + "|" + sortedKeys(daySlugs) + "|" + sortedKeys(dirtyLocal)

	want = func(p string) bool {
		parts := strings.Split(p, "/")
		switch len(parts) {
		case 2:
			return parts[1] == library.CollectionFile && journalDirs[parts[0]]
		case 3:
			if parts[2] != library.PageFileName || !journalDirs[parts[0]] {
				return false
			}
			return dirtyLocal[p] || matchesDaySlug(parts[1], daySlugs)
		default:
			return false
		}
	}
	return want, scopeKey
}

// matchesDaySlug reports whether folder dir matches one of the allowed day slugs (exact or UniqueDir "-N" suffix).
func matchesDaySlug(dir string, slugs map[string]bool) bool {
	if slugs[dir] {
		return true
	}
	if i := strings.LastIndexByte(dir, '-'); i > 0 {
		if _, err := strconv.Atoi(dir[i+1:]); err == nil && slugs[dir[:i]] {
			return true
		}
	}
	return false
}

// syncSoon has a pass made a moment after the typing stops.
func (a *app) syncSoon() {
	if a.signedIn() {
		a.sy.due = time.Now().Add(syncQuiet)
		time.AfterFunc(syncQuiet+50*time.Millisecond, func() { a.update(func() {}) })
	}
}

// syncTick, once a frame, starts the pass that is due: the one after the typing, or the one every few minutes.
func (a *app) syncTick(now time.Time) {
	if a.sy.busy || !a.signedIn() {
		return
	}
	if (!a.sy.due.IsZero() && !now.Before(a.sy.due)) || now.Sub(a.sy.tried) >= syncEvery {
		a.syncNow()
	}
}

// reload reads the library again after a pass brought pages, keeping Today's paper fresh.
func (a *app) reload() {
	lib, err := library.OpenLibraryIn(a.lib.FS, a.lib.Root)
	if err != nil {
		return
	}
	a.lib = lib
	a.cleanEmptyDuplicateJournals()
	a.lockDays()
	if !a.ed.dirty {
		a.showToday()
	}
}

// update runs fn on the window's thread, as the next frame is built; at once where there is no window (a test).
func (a *app) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// syncLine is what the sync says of itself, under the account.
func (a *app) syncLine() string {
	switch {
	case a.sy.busy:
		return locales.SyncSyncing()
	case a.sy.err != "":
		return a.sy.err
	case !a.sy.at.IsZero():
		return locales.SyncLast(ago(a.sy.at))
	}
	return locales.SyncNever()
}
