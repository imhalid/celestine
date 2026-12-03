package library

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestHardenPrivateDir: the folder and the app's folder it is in become the user's alone; a folder above that is
// left as it was (#179).
func TestHardenPrivateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	top := t.TempDir()
	app := filepath.Join(top, AppName)
	dir := filepath.Join(app, "backups")
	other := filepath.Join(top, "else", "logs")
	for _, d := range []string{dir, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{top, app, dir, filepath.Dir(other), other} {
		_ = os.Chmod(d, 0o755)
	}
	HardenPrivateDir(dir)
	HardenPrivateDir(other)
	HardenPrivateDir("")
	for d, want := range map[string]os.FileMode{dir: 0o700, app: 0o700, other: 0o700, filepath.Dir(other): 0o755, top: 0o755} {
		info, err := os.Stat(d)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s: mode %v, want %v", d, info.Mode().Perm(), want)
		}
	}
}
