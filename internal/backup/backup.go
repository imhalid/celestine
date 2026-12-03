// Package backup is the backups of the library's file (#696). Once a day, a week or a month, as the settings say,
// at the first start in it, a snapshot of it - a consistent copy, made while the app goes on - is written,
// compressed, to the config folder; the last seven days, four weeks and six months are kept. One is taken before
// the big operations too (an import, an update, a restore), and by hand. A restore is put away and made at the next
// start, with the file it replaces kept beside.
//
// It knows nothing of the window: the app takes the backups when they are due, says what they did in its own words,
// and shows them (backup.go, backupview.go).
package backup

import (
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/imhalid/celestine/internal/library"
)

// ErrOpen and ErrNotLibrary are why a backup could not be put in place: it did not open, or what it held was not a
// library. The app says them in its own words (backupErrText).
var (
	ErrOpen       = errors.New("the backup does not open")
	ErrNotLibrary = errors.New("the backup is not a library")
)

// A RestoreError is a backup that could not be put in place: Kind is ErrOpen or ErrNotLibrary, and Err, when there
// is one, what the system said.
type RestoreError struct {
	Kind error
	Err  error
}

func (e *RestoreError) Error() string {
	if e.Err == nil {
		return e.Kind.Error()
	}
	return e.Kind.Error() + ": " + e.Err.Error()
}

// Unwrap gives both, for errors.Is.
func (e *RestoreError) Unwrap() []error {
	if e.Err == nil {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Err}
}

// restoreErr is err as a RestoreError of kind: err itself when it is one already.
func restoreErr(kind, err error) error {
	var re *RestoreError
	if errors.As(err, &re) {
		return err
	}
	return &RestoreError{Kind: kind, Err: err}
}

// Restored is what ApplyRestore put in place: the backup's name, and the name of the library's file it replaced,
// kept beside it ("." when there was none).
type Restored struct {
	From, Kept string
}

const (
	backupDays   = 7 // days of backups kept, the newest of each
	backupWeeks  = 4 // and weeks before, the newest of each
	backupMonths = 6 // and months before, the newest of each: a monthly backup's
	backupPre    = 5 // the ones taken before an operation, newest kept
)

// Ext ends the name of each backup's file: a library's file, compressed.
const Ext = ".db.gz"

// Dir is where the backups are written. A test that sets XDG_CONFIG_HOME has them there, on macOS too, where
// the config folder does not follow it: a test's backups went into the user's own folder, and showed in their list.
func Dir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" && testing.Testing() {
		return filepath.Join(d, library.AppName, "backups")
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, library.AppName, "backups")
	}
	return ""
}

// A Backup is a file of the backups folder.
type Backup struct {
	Path  string
	At    time.Time
	Label string // what it was taken for: "" for the daily, "elle", "içe aktarma"…
	Size  int64
}

var backupName = regexp.MustCompile(`^kitaplik-(\d{8})-(\d{6})(?:-(.+))?\.db\.gz$`)

// Harden tightens an existing backup folder to 0700 and its .db.gz files to 0600 (#179).
func Harden(dir string) {
	library.HardenPrivateDir(dir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), Ext) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 == 0 {
			continue
		}
		_ = os.Chmod(filepath.Join(dir, e.Name()), 0o600)
	}
}

// List lists the folder's backups, newest first, without changing permissions (#179).
func List(dir string) []Backup {
	ents, _ := os.ReadDir(dir)
	var out []Backup
	for _, e := range ents {
		m := backupName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		at, err := time.ParseInLocation("20060102150405", m[1]+m[2], time.Local)
		if err != nil {
			continue
		}
		info, _ := e.Info()
		b := Backup{Path: filepath.Join(dir, e.Name()), At: at, Label: m[3]}
		if info != nil {
			b.Size = info.Size()
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// Take takes a backup of the store into dir: a snapshot, compressed. label says what it is for.
func Take(s *library.Store, dir, label string, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	Harden(dir)
	raw := filepath.Join(dir, ".snapshot-"+now.Format("150405.000")+".db")
	os.Remove(raw)
	if err := s.Snapshot(raw); err != nil {
		os.Remove(raw)
		return "", err
	}
	defer os.Remove(raw)
	name := "kitaplik-" + now.Format("20060102-150405")
	if label != "" {
		name += "-" + strings.Map(func(r rune) rune {
			if r == ' ' || r == '/' || r == '\\' {
				return '-'
			}
			return r
		}, label)
	}
	out := filepath.Join(dir, name+Ext)
	if err := gzipFile(raw, out); err != nil {
		os.Remove(out)
		return "", err
	}
	return out, nil
}

func gzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	f, err := os.OpenFile(dst+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if _, err := io.Copy(zw, in); err != nil {
		f.Close()
		os.Remove(dst + ".tmp")
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(dst + ".tmp")
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(dst+".tmp", dst)
}

func gunzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, zr); err != nil {
		f.Close()
		os.Remove(dst)
		return err
	}
	return f.Close()
}

// dailyDue reports whether no daily backup was taken today.
func dailyDue(dir string, now time.Time) bool { return Due(dir, now, "") }

// Due reports whether no backup of the schedule was taken in now's day, week or month: every is "" (each
// day), "week" or "month" (#409).
func Due(dir string, now time.Time, every string) bool {
	period := func(t time.Time) string {
		switch every {
		case "week":
			y, w := t.ISOWeek()
			return fmt.Sprint(y, "w", w)
		case "month":
			return t.Format("200601")
		}
		return t.Format("20060102")
	}
	p := period(now)
	for _, b := range List(dir) {
		if b.Label == "" && period(b.At) == p {
			return false
		}
	}
	return true
}

// Prune keeps the newest daily backup of each of the last backupDays days, the newest of each of
// the backupWeeks weeks before them and of the backupMonths months before those, and the newest backupPre of those
// taken before an operation or by hand.
func Prune(dir string, now time.Time) {
	all := List(dir)
	keep := map[string]bool{}
	days, weeks, months := map[string]bool{}, map[string]bool{}, map[string]bool{}
	pre := map[string]int{} // by label: the sync's backups, taken often, do not push out one before an import or by hand
	y0, m0, d0 := now.Date()
	today := time.Date(y0, m0, d0, 0, 0, 0, 0, now.Location())
	for _, b := range all { // newest first
		if b.Label != "" {
			if pre[b.Label] < backupPre {
				keep[b.Path] = true
				pre[b.Label]++
			}
			continue
		}
		by, bm, bd := b.At.Date()
		day := time.Date(by, bm, bd, 0, 0, 0, 0, now.Location())
		age := int(today.Sub(day).Hours() / 24)
		dk := day.Format("20060102")
		switch {
		case age < backupDays:
			if !days[dk] {
				days[dk], keep[b.Path] = true, true
			}
		case age < backupDays+7*backupWeeks:
			yr, wk := b.At.ISOWeek()
			k := fmt.Sprint(yr, "-", wk)
			if !weeks[k] {
				weeks[k], keep[b.Path] = true, true
			}
		case age < backupDays+7*backupWeeks+31*backupMonths:
			if k := b.At.Format("200601"); !months[k] {
				months[k], keep[b.Path] = true, true
			}
		}
	}
	for _, b := range all {
		if !keep[b.Path] {
			os.Remove(b.Path)
		}
	}
}

// restoreMark is the file that says a backup is to be put in place at the next start: it holds its path.
func restoreMark(dir string) string { return filepath.Join(filepath.Dir(dir), "restore-from") }

// safeRestorePath verifies that path is an existing regular .db.gz file strictly inside the backup dir (#185).
func safeRestorePath(dir, path string) (string, error) {
	if dir == "" || strings.TrimSpace(path) == "" {
		return "", &RestoreError{Kind: ErrOpen}
	}
	src := filepath.Clean(strings.TrimSpace(path))
	info, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", &RestoreError{Kind: ErrOpen}
	}
	dirAbs, err := filepath.EvalSymlinks(dir)
	if err != nil {
		dirAbs, err = filepath.Abs(dir)
		if err != nil {
			return "", err
		}
	}
	srcAbs, err := filepath.EvalSymlinks(src)
	if err != nil {
		return "", err
	}
	if filepath.Clean(srcAbs) == filepath.Clean(dirAbs) || !library.Within(dirAbs, srcAbs) || !strings.HasSuffix(srcAbs, Ext) {
		return "", &RestoreError{Kind: ErrOpen}
	}
	return srcAbs, nil
}

// PlanRestore puts the restore of backup path away for the next start.
func PlanRestore(dir, path string) error {
	safe, err := safeRestorePath(dir, path)
	if err != nil {
		return err
	}
	library.HardenPrivateDir(dir)
	return os.WriteFile(restoreMark(dir), []byte(safe), 0o600)
}

// ApplyRestore, before the library is opened, puts the planned backup in the place of the library's
// file. The file it replaces is kept beside it, so that nothing is lost by a wrong choice. It says what it
// did, or nil when nothing was planned.
func ApplyRestore(dir, file string, now time.Time) (*Restored, error) {
	mark := restoreMark(dir)
	b, err := os.ReadFile(mark)
	if err != nil {
		return nil, nil
	}
	os.Remove(mark)
	src, err := safeRestorePath(dir, string(b))
	if err != nil {
		return nil, restoreErr(ErrOpen, err)
	}
	tmp := file + ".restoring"
	if err := gunzipFile(src, tmp); err != nil {
		return nil, restoreErr(ErrOpen, err)
	}
	test, err := library.OpenStore(tmp) // a file that does not open is not put in place
	if err != nil {
		os.Remove(tmp)
		return nil, restoreErr(ErrNotLibrary, err)
	}
	test.Close()
	kept := ""
	if _, err := os.Stat(file); err == nil {
		kept = file + ".onceki-" + now.Format("20060102-150405")
		if err := os.Rename(file, kept); err != nil {
			os.Remove(tmp)
			return nil, err
		}
	}
	// the file's journals go with it, not onto the restored one: in WAL what was last written is in -wal (#136)
	for _, ext := range []string{"-wal", "-shm", "-journal"} {
		if kept != "" {
			os.Rename(file+ext, kept+ext)
		}
		os.Remove(file + ext)
	}
	if err := os.Rename(tmp, file); err != nil {
		return nil, err
	}
	return &Restored{From: filepath.Base(src), Kept: filepath.Base(kept)}, nil
}

// ZipDir writes the folder as a zip.
func ZipDir(src, dst string) error {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	base := filepath.Base(src)
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		w, err := zw.Create(filepath.ToSlash(filepath.Join(base, rel)))
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
