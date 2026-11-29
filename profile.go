package main

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The account's screen: the profile (a screen of the window like the settings: who one is, the server, the quota, the
// sync, the recovery key, the computers signed in, the password). The app is used without an account: one is only for
// synchronizing through the server, and is made or signed in to in the sync settings (account.go).

var (
	iconUser        = icon(`<circle cx="12" cy="8" r="4"/><path d="M4 20c0-4 3.6-6 8-6s8 2 8 6"/>`)
	iconRecoveryKey = icon(`<circle cx="8.5" cy="14.5" r="4"/><path d="M11.5 11.5 19.5 3.5M16.5 6.5l2.5 2.5M14 9l2 2"/>`)
	iconDevice      = icon(`<rect x="3.5" y="5" width="17" height="11.5" rx="2"/><path d="M2 19h20"/>`)
)

// openProfile shows the profile in the active pane.
func (a *app) openProfile() { a.openProfileIn(a.pane()) }

func (a *app) openProfileIn(pn *paneState) {
	if pn.profileScreen {
		return
	}
	if pn == a.pane() {
		a.flush()
	}
	pn.profileScreen, pn.statsScreen, pn.settingsOpen, pn.coll, pn.tag, pn.trashOpen, pn.tasksOpen, pn.searchOpen = true, false, false, nil, "", false, false, false
	pn.filesOpen = false
	a.ac.meAt = time.Time{} // the server is asked again: the quota and the computers are what they are now
	a.ac.err = ""
	a.visitIn(pn)
}

// closeProfile goes back to where the profile was opened from.
func (a *app) closeProfile() {
	if !a.step(-1) {
		a.pane().profileScreen = false
	}
}

// profileView is the screen.
func (a *app) profileView(c *ui.Context, pn *paneState) {
	cl := ryugo.From(c).Colors
	s := &a.settings
	in := s.AccountUser != "" && s.SyncToken != ""
	if in {
		a.acctRefresh()
	}
	title, sub := locales.CommonProfile(), locales.AccountNotSignedYourLibrary()
	initial := "?"
	if in {
		title, initial = s.AccountUser, strings.ToUpper(string([]rune(s.AccountUser)[:1]))
		sub = a.acctHost()
	}
	ui.Column(c).Fill().Gap(12).Children(func() {
		a.scrolledPane(c, pn, "prof-scroll", nil, ui.Scroll(c.Key("prof-scroll")).FillWidth().Grow(1).MinHeight(0), func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Column(c.Key("prof-body")).FillWidth().MaxWidth(viewMax).Gap(16).Padding(4, 4, 44, 0).Children(func() {
					// Hero identity card
					hero := ui.Row(c.Key("prof-hero")).FillWidth().Padding(20, 22).Gap(16).AlignItems(ui.Center)
					accentHeroCard(c, hero, cl.Accent, rad(18))
					hero.Children(func() {
						if in {
							l, ch, h := ryugo.OklchOf(cl.Accent)
							avBot := ui.Oklch(float32(max(0.25, l-0.08)), float32(ch), float32(h))
							avTop := ryugo.Mix(cl.Accent, ui.RGB(255, 255, 255), 0.24)
							ui.Column(c.Key("prof-avatar")).Size(60, 60).Shrink(0).Radius(rad(30)).
								LinearGradient(ryugo.InOklch(ui.LinearGradient{Angle: 155, From: avTop, To: avBot})).
								Border(1, ui.RGBA(255, 255, 255, 0.28)).
								InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.38)).
								Shadow(0, 3, 12, -2, cl.Accent.Alpha(0.45)).
								Justify(ui.Center).AlignItems(ui.Center).Children(func() {
								ui.Text(c, initial).FontSize(25).FontWeight(750).TextColor(ui.RGB(255, 255, 255))
							})
						} else {
							iconBadge(c, "prof-avatar", iconUser, cl.Accent, 54, 0.85)
						}
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, title).FontSize(26).FontWeight(750).TextColor(cl.Text).MaxLines(1)
							ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, sub).FontSize(13.5).TextColor(cl.Muted).MaxLines(1)
								if in {
									dot := cl.Down
									st := a.sy.status
									if st == "" {
										st = locales.CommonNotSyncedYet()
										dot = cl.Muted
									}
									switch {
									case a.sy.busy:
										dot = cl.Accent
									case a.sy.offline:
										dot = cl.Muted
									case a.sy.err != "" || a.sy.conflict > 0:
										dot = cl.Warn
									}
									ui.Row(c.Key("prof-hero-pill")).Gap(6).Padding(3, 10).Radius(rad(12)).Background(cl.Card.Alpha(0.75)).Border(1, cl.WellBorder).AlignItems(ui.Center).Children(func() {
										ui.Box(c).Size(7, 7).Radius(4).Background(dot).Shrink(0)
										ui.Text(c, st).FontSize(12).FontWeight(560).TextColor(cl.Text2).MaxLines(1)
									})
								}
							})
						})
					})
					if !in {
						settingGroup(c, "prof-in", func() {
							ui.Text(c, locales.AccountAnAccountOnlyFor()).FontSize(13).TextColor(cl.Muted).Wrap()
						}, func() { a.acctForm(c) })
						return
					}
					a.profileAccount(c, cl)
					a.profileSync(c, cl)
					a.profileRecovery(c, cl)
					a.acctManage(c)
					settingGroup(c, "prof-out", func() {
						settingRow(c, locales.AccountSignOut(), locales.AccountThisComputerSignsOut(), func() {
							if ryugo.Button(c.Key("acct-out"), locales.AccountSignOut(), ryugo.ButtonOptions{Size: ryugo.Sm, Icon: iconSignOut}).Clicked() {
								a.acctSignOut()
							}
						})
					})
				})
			})
		})
	})
}

// acctHost is the server in a word: its host.
func (a *app) acctHost() string {
	if u, err := url.Parse(a.acctServer()); err == nil && u.Host != "" {
		return u.Host
	}
	return a.acctServer()
}

// profileAccount is who one is, and the room used on the server.
func (a *app) profileAccount(c *ui.Context, cl ryugo.Colors) {
	s := &a.settings
	settingGroup(c, "prof-acct",
		func() {
			ui.Row(c).FillWidth().Gap(16).Wrap().Children(func() {
				cell := func(key, label, value string) {
					ui.Column(c.Key(key)).Grow(1).MinWidth(180).Gap(3).Children(func() {
						ui.Text(c, label).FontSize(12).FontWeight(540).TextColor(cl.Muted)
						ui.Text(c, value).FontSize(14.5).FontWeight(620).TextColor(cl.Text).MaxLines(1)
					})
				}
				cell("prof-kv-user", locales.AccountUsername(), s.AccountUser)
				cell("prof-kv-srv", locales.CommonServer(), a.acctHost())
			})
		},
		func() {
			if a.ac.me == nil {
				ui.Text(c, locales.AccountLoading()).FontSize(ryugo.FsSm).TextColor(cl.Muted)
				return
			}
			me := a.ac.me
			frac := float32(0)
			if me.Quota > 0 {
				frac = float32(min(me.Bytes, me.Quota)) / float32(me.Quota)
			}
			pct := int(frac*100 + 0.5)
			col := cl.Accent
			if frac > 0.9 {
				col = cl.Warn
			}
			grad := ryugo.InOklch(ui.LinearGradient{Angle: 90, From: col, To: ryugo.Mix(col, ui.RGB(255, 255, 255), 0.24)})
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, locales.AccountSpaceUsed()).FontSize(15).FontWeight(640).TextColor(cl.Text).Grow(1)
					ui.Text(c, humanBytes(me.Bytes)+" / "+humanBytes(me.Quota)).FontSize(13).FontWeight(540).TextColor(cl.Text2)
					ui.Row(c).Padding(2, 8).Radius(rad(10)).Background(col.Alpha(0.14)).Border(1, col.Alpha(0.24)).Children(func() {
						ui.Text(c, strconv.Itoa(pct)+"%").FontSize(11.5).FontWeight(650).TextColor(col)
					})
				})
				ui.Box(c.Key("prof-quota")).FillWidth().Height(10).Radius(rad(5)).Background(cl.Well).Border(1, cl.WellBorder).Draw(func(p *ui.Painter, r ui.Rect) {
					if frac > 0 {
						p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: max(float32(10), r.W*frac), H: r.H}, grad, rad(5))
					}
				})
			})
		})
}

// profileSync is the state of the synchronization, with the two buttons: sync now, and try the connection.
func (a *app) profileSync(c *ui.Context, cl ryugo.Colors) {
	status := a.sy.status
	if status == "" {
		status = locales.CommonNotSyncedYet()
	}
	if a.sy.err != "" {
		status += " · " + a.sy.err
	}
	settingGroup(c, "prof-sync",
		func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
					iconBadge(c, "prof-sync-badge", iconSync, ui.Hex("#5B5BD6"), 34, 0.55)
					ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
						ui.Text(c, locales.AccountSyncState(status)).FontSize(15).FontWeight(640).TextColor(cl.Text)
						if a.sy.result != "" {
							ui.Text(c, a.sy.result).FontSize(ryugo.FsSm).TextColor(cl.Muted)
						}
					})
					ui.Row(c).Gap(8).Shrink(0).Children(func() {
						if ryugo.Button(c.Key("prof-sync-now"), locales.CommonSyncNow(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Soft}).Clicked() {
							a.syncNow()
						}
						if ryugo.Button(c.Key("prof-probe"), locales.CommonTryConnection(), ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
							a.syncProbe()
						}
					})
				})
				if a.ac.probe != "" || a.ac.probing {
					pmsg := a.ac.probe
					if a.ac.probing {
						pmsg = locales.CommonTrying()
					}
					ui.Row(c).FillWidth().Padding(8, 12).Radius(rad(10)).Background(cl.Fill.Alpha(0.6)).Border(1, cl.WellBorder).Children(func() {
						ui.Text(c, pmsg).FontSize(12.5).TextColor(cl.Text2).Wrap()
					})
				}
			})
		},
		func() {
			ui.Row(c).FillWidth().Padding(10, 14).Radius(rad(10)).Background(cl.Fill.Alpha(0.45)).Children(func() {
				ui.Text(c, locales.AccountTheServersEarlierStates()).FontSize(12.5).TextColor(cl.Muted).Wrap()
			})
		})
}

// profileRecovery shows the recovery key on request: it is the data key in words, kept here (settings), so that it can be looked at again.
func (a *app) profileRecovery(c *ui.Context, cl ryugo.Colors) {
	key, err := base64.StdEncoding.DecodeString(a.settings.SyncKey)
	if err != nil || len(key) != 32 {
		return
	}
	settingGroup(c, "prof-rec", func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				iconBadge(c, "prof-rec-badge", iconRecoveryKey, ui.Hex("#F59E0B"), 34, 0.55)
				ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
					ui.Text(c, locales.AccountRecoveryKey()).FontSize(15).FontWeight(640).TextColor(cl.Text)
					ui.Text(c, locales.AccountIfYouForgetYour()).FontSize(ryugo.FsSm).TextColor(cl.Muted).Wrap()
				})
				if ryugo.Button(c.Key("prof-rec-show"), map[bool]string{true: locales.CommonHide(), false: locales.AccountShow()}[a.ac.showRec], ryugo.ButtonOptions{Size: ryugo.Sm}).Clicked() {
					a.ac.showRec = !a.ac.showRec
				}
			})
			if a.ac.showRec {
				rec := RecoveryKey(key)
				ui.Row(c.Key("prof-rec-vault")).FillWidth().Gap(12).AlignItems(ui.Center).Padding(12, 14).Radius(rad(12)).Background(cl.Well).Border(1, cl.Accent.Alpha(0.28)).Children(func() {
					ui.Text(c, rec).FontSize(13).Font(monoStack).FontWeight(600).TextColor(cl.Text).Wrap().Grow(1)
					a.secretCopyButton(c, "copy-recovery-prof", rec, locales.CommonCopyRecoveryKey())
				})
			}
		})
	})
}

// syncProbe tries the connection to where the library is synced, away from the window: that the place answers, that the account is
// good, that the key opens what is there; and how many files, and how long it took. It changes nothing.
func (a *app) syncProbe() {
	if a.ac.probing {
		return
	}
	remote, err := a.syncRemote()
	if err != nil {
		a.ac.probe = locales.CommonDidntWork(serverError(err.Error()))
		return
	}
	a.ac.probing, a.ac.probe = true, ""
	go func() {
		defer a.guard()
		t0 := time.Now()
		list, err := remote.List()
		took := time.Since(t0)
		a.do(func() error {
			a.ac.probing = false
			if err != nil {
				a.ac.probe = locales.CommonDidntWork(err.Error())
				return nil
			}
			n := 0
			for name, e := range list {
				if !e.Deleted && !strings.HasPrefix(name, "_") {
					n++
				}
			}
			a.ac.probe = locales.AccountConnectionWorks(n, int(took.Milliseconds()))
			return nil
		})
	}()
}

// ---- the versions the server keeps ----

// serverHist is the versions the server kept of a page, brought here, in the shape the history dialog reads.
type serverHist struct {
	vers []Version
	data map[int64][]byte
}

func (h *serverHist) Versions(string) []Version { return h.vers }
func (h *serverHist) VersionData(_ string, id int64) ([]byte, bool) {
	b, ok := h.data[id]
	return b, ok
}
func (h *serverHist) SnapshotNow(string)         {}
func (h *serverHist) SaveNamed(_, _ string) bool { return false }

// serverVersionsShown is how many of the newest versions are brought: each is a request, and the dialog needs them all to show a difference.
const serverVersionsShown = 10

// openServerHistory brings the versions of p that the server holds, and shows them in the history dialog.
func (a *app) openServerHistory(p *Page) {
	remote, err := a.syncRemote()
	enc, ok := remote.(*EncRemote)
	if err != nil || !ok || a.settings.SyncMode != "server" {
		a.say(toastWarn, locales.VersionsOnTheServerNeedSyncing())
		return
	}
	a.flush()
	name := a.syncName(p.File())
	a.say(toastInfo, locales.FetchingTheVersionsOnTheServer())
	go func() {
		defer a.guard()
		h := &serverHist{data: map[int64][]byte{}}
		vers, err := enc.Versions(name)
		for i := 0; err == nil && i < len(vers) && i < serverVersionsShown; i++ {
			var b []byte
			if b, err = enc.VersionData(name, vers[i].At); err == nil {
				h.vers = append(h.vers, Version{ID: vers[i].At, At: time.UnixMilli(vers[i].At), Size: len(b)})
				h.data[vers[i].At] = b
			}
		}
		a.do(func() error {
			if err != nil {
				a.say(toastErr, locales.CommonDidntWork(err.Error()))
				return nil
			}
			a.notice = ""
			a.vhist = histView{open: true, page: p, vers: h.vers, opsFor: -1, src: h, server: true}
			return nil
		})
	}()
}
