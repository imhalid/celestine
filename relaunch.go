package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/imhalid/celestine/internal/updater"
)

// Starting the app again: after an update, a trial's restart, or another library opened. MyGo's Relaunch starts the
// program as it runs, which:
//   - in an AppImage is the program inside its mount: after an update the AppImage file is a new one, and the mount the
//     old one's, so Restart started the old version, or nothing once the mount was gone (#528);
//   - in a macOS .app bundle calls `/usr/bin/open -n <bundle>` while this process is still alive, which tells Launch
//     Services to spawn a second separate instance and leaves a duplicate icon in the Dock (#673).
//
// For both, relaunch records the target and quits; relaunchAtQuit (the app's last OnQuit) launches the AppImage
// directly, or for a macOS .app bundle starts a detached shell helper that waits for this PID to exit and then calls
// `/usr/bin/open <bundle>` without `-n`, so the Dock reuses the app's existing tile.

// relaunchImage is the AppImage to start as the app quits, and its arguments; "" for none.
var relaunchImage struct {
	path string
	args []string
}

// relaunchBundle is the macOS .app bundle to open after this process exits, and its arguments; "" for none.
var relaunchBundle struct {
	path string
	args []string
}

// startBundle is the macOS .app bundle this process launched from, captured once at startup before any update moves
// Contents aside.
var startBundle = detectMacBundle()

func detectMacBundle() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return updater.AppBundleOf(exe)
}

// macBundlePath returns the macOS .app bundle to relaunch, or "" when not running from one; a test may replace it.
var macBundlePath = func() string { return startBundle }

// relaunch starts the app again with args (none: the ones it started with) and quits this one.
func (a *app) relaunch(args ...string) {
	if img := updater.AppImagePath(); img != "" {
		if len(args) == 0 {
			args = os.Args[1:]
		}
		relaunchImage.path, relaunchImage.args = img, slices.Clone(args)
		relaunchBundle.path, relaunchBundle.args = "", nil
		appQuit()
		return
	}
	if bundle := macBundlePath(); bundle != "" {
		if len(args) == 0 {
			args = filterMacRelaunchArgs(os.Args[1:])
		} else {
			args = slices.Clone(args)
		}
		relaunchBundle.path, relaunchBundle.args = bundle, args
		relaunchImage.path, relaunchImage.args = "", nil
		appQuit()
		return
	}
	mygo.App.Relaunch(args...)
}

// appQuit quits the app; a test sees it asked for.
var appQuit = mygo.App.Quit

// relaunchCancel clears any pending custom relaunch if a quit is canceled.
func relaunchCancel() {
	relaunchImage.path, relaunchImage.args = "", nil
	relaunchBundle.path, relaunchBundle.args = "", nil
}

// relaunchAtQuit starts the AppImage or macOS .app bundle relaunch asked for, if any: it is the app's last OnQuit.
func relaunchAtQuit() {
	if relaunchImage.path != "" {
		if cmd := relaunchCmd(relaunchImage.path, relaunchImage.args, os.Environ()); cmd.Start() == nil {
			cmd.Process.Release()
		}
		return
	}
	if relaunchBundle.path != "" {
		if cmd := macBundleRelaunchCmd(os.Getpid(), relaunchBundle.path, relaunchBundle.args); cmd.Start() == nil {
			cmd.Process.Release()
		}
	}
}

// macBundleRelaunchScript waits for pid to exit and settle, then opens bundle via Launch Services without -n so macOS
// reuses the app's existing Dock icon instead of spawning a second tile (#673).
const macBundleRelaunchScript = `pid=$1; bundle=$2; shift 2
trap '' HUP
while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
sleep 0.1
if [ $# -gt 0 ]; then
	exec /usr/bin/open "$bundle" --args "$@"
else
	exec /usr/bin/open "$bundle"
fi
`

// macBundleRelaunchCmd builds the detached /bin/sh command that waits for pid to exit and reopens bundle with args.
func macBundleRelaunchCmd(pid int, bundle string, args []string) *exec.Cmd {
	argv := make([]string, 0, 5+len(args))
	argv = append(argv, "-c", macBundleRelaunchScript, "celestine-relaunch", strconv.Itoa(pid), bundle)
	argv = append(argv, args...)
	cmd := exec.Command("/bin/sh", argv...)
	if dir, err := os.Getwd(); err == nil {
		cmd.Dir = dir
	}
	return cmd
}

// filterMacRelaunchArgs drops Launch Services' synthetic -psn_* arguments before passing arguments on to open --args.
func filterMacRelaunchArgs(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		out = append(out, a)
	}
	return out
}

// relaunchCmd is the command that starts the AppImage img with args: in the folder the app started in, and without
// the mount's APPIMAGE and APPDIR, which the AppImage's runtime sets anew for its own mount.
func relaunchCmd(img string, args, env []string) *exec.Cmd {
	cmd := exec.Command(img, args...)
	cmd.Env = withoutMount(env)
	if dir, err := os.Getwd(); err == nil {
		cmd.Dir = dir
	}
	return cmd
}

// withoutMount is env without the APPIMAGE and APPDIR an AppImage's runtime sets for its mount.
func withoutMount(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "APPIMAGE=") && !strings.HasPrefix(kv, "APPDIR=") {
			out = append(out, kv)
		}
	}
	return out
}
