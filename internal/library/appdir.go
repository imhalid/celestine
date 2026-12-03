package library

import (
	"os"
	"path/filepath"
)

// AppName is the name of the app's own folders: the one beside the user's other settings (settings, backups,
// crash reports, a pending update) and the data folder.
const AppName = "celestine"

// HardenPrivateDir makes dir, a folder of the app's own, and the app's folder it is in (one named AppName) the user's
// alone, 0700: backups, crash reports and secrets are kept there (#179).
func HardenPrivateDir(dir string) {
	if dir == "" {
		return
	}
	_ = os.Chmod(dir, 0o700)
	if parent := filepath.Dir(dir); filepath.Base(parent) == AppName {
		_ = os.Chmod(parent, 0o700)
	}
}
