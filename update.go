package main

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/imhalid/celestine/internal/updater"
	"github.com/imhalid/celestine/locales"
)

// Updating: the app's side (internal/updater checks, downloads and puts a release in place, #696). The app asks a
// manifest whether a newer version is out, when the settings allow it, and says so; with the user's yes it takes a
// backup, has the release downloaded and put in place, and starts it. The check sends nothing but the request
// itself, and can be turned off.

// updateURL and updateKey are put in at the build of a release, as the version is:
//
//	-X main.updateURL=https://… -X main.updateKey=<base64 of the public key>
var (
	updateURL = ""
	updateKey = ""
)

// ---- asking ----

// updateKeyOf is the key releases are checked with: the setting's for a test, else the program's.
func (a *app) updateKeyOf() string {
	if a.updKey != "" {
		return a.updKey
	}
	return updateKey
}

// updateURLOf is where the manifest is: the setting's, else the program's.
func (a *app) updateURLOf() string {
	if a.settings.UpdateURL != "" {
		return a.settings.UpdateURL
	}
	return updateURL
}

// checkUpdate asks in the background, when the settings allow it and it is time; the answer is kept for
// the window to show. Callers hold a.mu.
func (a *app) checkUpdate(force bool) {
	if !force && a.updState != updIdle {
		return
	}
	u := a.updateURLOf()
	if u == "" || a.updBusy.Swap(true) {
		if force && u == "" {
			a.say(toastWarn, locales.UpdateCannotCheck())
		}
		return
	}
	now := a.clock()
	if !force {
		if a.settings.UpdateOff || now.Sub(time.Unix(a.settings.UpdateAt, 0)) < a.updateEvery() || now.Before(time.Unix(a.settings.UpdateSnooze, 0)) {
			a.updBusy.Store(false)
			return
		}
	}
	cur, channel, skip, pub := version, a.settings.UpdateChannel, a.settings.UpdateSkip, a.updateKeyOf()
	if force {
		skip = ""
	}
	go func() {
		defer a.guard()
		defer a.updBusy.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rel, err := updater.FetchRelease(ctx, u, pub, cur, channel, skip)
		a.do(func() error {
			a.settings.UpdateAt = a.clock().Unix()
			a.saveSettingsSoon()
			switch {
			case err != nil:
				a.updErr = err.Error()
				if force {
					a.say(toastErr, locales.UpdateCheckFailed(err.Error()))
				}
			case rel == nil:
				a.updErr = ""
				if force {
					a.say(toastOK, locales.UpdateUpToDate(shownVersion(version)))
				}
			default:
				a.updErr = ""
				if a.updState == updIdle {
					if a.updRel == nil || a.updRel.Version != rel.Version { // a version found again is not news again
						a.notify(notifyUpdate, locales.NotifyUpdateTitle(), locales.NotifyUpdateBody(shownVersion(rel.Version)))
					}
					a.updRel = rel
					if a.settings.UpdateAuto {
						a.updAuto = true
					} else if !a.settings.UpdateQuiet || force {
						a.updOpen = true
					}
				}
			}
			return nil
		})
	}()
}

// updateEvery is the time between two checks.
func (a *app) updateEvery() time.Duration {
	if h := a.settings.UpdateHours; h >= 1 && h <= 24*30 {
		return time.Duration(h) * time.Hour
	}
	return 24 * time.Hour
}

// An updateState is where an update the user asked for is.
type updateState int

const (
	updIdle        updateState = iota // none, or it failed
	updDownloading                    // downloading, checking and putting it in place
	updReady                          // in place: a restart opens it
)

// ---- downloading and putting in place ----

// startUpdate downloads the release in the background, puts it in place and offers to restart.
func (a *app) startUpdate() {
	rel := a.updRel
	if rel == nil || a.updBusy.Swap(true) {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.updBusy.Store(false)
		a.say(toastErr, locales.UpdateFailed(err.Error()))
		return
	}
	if p := updater.AppImagePath(); p != "" {
		exe = p // the AppImage is what is replaced, as a program is (updater.InstallBinary)
	}
	exe, _ = filepath.EvalSymlinks(exe)
	bundle := ""
	if as := rel.Assets[updater.Platform()]; as.Kind == "app-zip" {
		if bundle = updater.AppBundleOf(exe); bundle == "" {
			a.updBusy.Store(false)
			a.say(toastErr, locales.UpdateFailed(locales.UpdateErrNotInApp()))
			return
		}
	}
	dir, err := updater.Dir(exe, bundle)
	if err != nil {
		a.updBusy.Store(false)
		a.say(toastErr, locales.UpdateFailed(err.Error()))
		return
	}
	pub := a.updateKeyOf()
	a.updState = updDownloading
	a.backupBefore("güncelleme")
	go func() {
		defer a.guard()
		defer a.updBusy.Store(false)
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		file, _, err := updater.Download(ctx, rel, pub, dir, &a.updProg)
		var old, target string
		if err == nil {
			if bundle != "" {
				target, old, err = updater.InstallApp(file, bundle)
			} else {
				target = exe
				old, err = updater.InstallBinary(file, exe)
			}
		}
		a.do(func() error {
			if err != nil {
				a.updState = updIdle
				a.updErr = err.Error()
				a.say(toastErr, locales.UpdateFailed(err.Error()))
				return nil
			}
			if m := updater.Mark(); m != "" {
				_ = os.MkdirAll(filepath.Dir(m), 0o700)
				HardenPrivateDir(filepath.Dir(m))
				_ = os.WriteFile(m, []byte(rel.Version+"\n"+target+"\n"+old+"\n"), 0o600)
				_ = os.Chmod(m, 0o600)
			}
			a.settings.UpdateNotes, a.settings.UpdateFor = rel.Notes, rel.Version
			a.saveSettings()
			a.updState = updReady // the card, if it is open, says restart; else the chip does
			return nil
		})
	}()
}

// whatsNew reports whether this is the first start of a version that was installed by an update: its notes are shown.
func (a *app) whatsNew() bool {
	return a.settings.UpdateFor != "" && a.settings.UpdateFor == version && a.settings.UpdateSeen != version
}
