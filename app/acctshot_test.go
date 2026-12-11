package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/imhalid/celestine/locales"
)

// signedOutAccount opens the account's screen signed out, its first control, the tabs, taking the keys as it comes.
func signedOutAccount(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt := newTestApp(t, "metin")
	tt.SetSize(1180, 760)
	a.settings.AccountUser, a.settings.SyncMode = "", ""
	a.openAccount()
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	return a, tt
}

// key presses k and lets the screen answer it.
func key(tt *ui.Tester, k ui.Key) {
	tt.Key(0, k)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
}

// TestAccountSignInByKeys goes through the signed-out account screen with the keys alone, as a gamepad would
// (#700): the ways are tabs that ← and → switch, ↓ goes down the fields to the buttons, → along them, ↑ back up,
// Enter in a field goes on to the next.
func TestAccountSignInByKeys(t *testing.T) {
	a, tt := signedOutAccount(t)
	if tt.HasText("Kapalı") || tt.HasText("Sunucu") {
		t.Fatalf("the sync's modes show signed out: %v", tt.Texts())
	}
	invite, login := locales.AccountOpenAccountWithInvite(), locales.AccountSign()
	if !tt.Focused(invite) {
		t.Fatal("the screen comes without the keys on its tabs")
	}
	if a.ac.mode != "invite" {
		t.Fatalf("mode %q, want invite", a.ac.mode)
	}
	key(tt, ui.KeyRight)
	if a.ac.mode != "login" {
		t.Fatalf("→ on the tabs: mode %q, want login", a.ac.mode)
	}
	if !tt.Focused(login) {
		t.Fatal("→ took the keys off the tabs")
	}
	key(tt, ui.KeyRight) // the last: it stays
	if a.ac.mode != "login" {
		t.Fatalf("→ past the last tab: mode %q", a.ac.mode)
	}
	key(tt, ui.KeyLeft)
	if a.ac.mode != "invite" {
		t.Fatalf("← on the tabs: mode %q, want invite", a.ac.mode)
	}
	key(tt, ui.KeyRight)
	key(tt, ui.KeyDown)
	if !tt.Focused(msg("email")) {
		t.Fatal("↓ from the tabs does not reach the email")
	}
	tt.Type("me@example.com")
	tt.Frame()
	if a.ac.user != "me@example.com" {
		t.Fatalf("typed %q", a.ac.user)
	}
	key(tt, ui.KeyEnter) // Enter in the email goes on to the password, sending nothing
	if !tt.Focused(msg("account_password")) {
		t.Fatal("Enter in the email does not go on to the password")
	}
	if a.ac.err != "" || a.ac.busy {
		t.Fatalf("Enter in the email sent the form: err %q", a.ac.err)
	}
	key(tt, ui.KeyDown)
	if !tt.Focused(locales.AccountSign()) {
		t.Fatal("↓ from the password does not reach the sign-in button")
	}
	key(tt, ui.KeyRight)
	if !tt.Focused(locales.AccountIForgotMyPassword()) {
		t.Fatal("→ from the button does not reach the next")
	}
	for i, want := range []string{locales.AccountSign(), msg("account_password"), msg("email"), login} {
		if i == 0 {
			key(tt, ui.KeyLeft)
		} else {
			key(tt, ui.KeyUp)
		}
		if !tt.Focused(want) {
			t.Fatalf("back up: %q has not the keys", want)
		}
	}
	if a.ac.mode != "login" {
		t.Fatalf("going back up changed the way: %q", a.ac.mode)
	}
	if a.xmb.screenNav.at != 0 {
		t.Fatalf("back up: stop %d has the keys, not the tabs", a.xmb.screenNav.at)
	}
	if hs := a.hints(); len(hs) < 2 || hs[1].key != "←→" {
		t.Fatalf("the status bar's keys on the sign-in: %v", hs)
	}
	key(tt, ui.KeyDown) // Escape in a field goes back, as the gamepad's ○ does
	key(tt, ui.KeyEscape)
	if a.pane().screen == screenAccount {
		t.Fatal("Escape in a field stays on the account's screen")
	}
}

// TestAccountSignOutShowsSignIn checks that signing out ends the account's sync, so that the screen after it is the
// sign-in and not the server's settings (#700).
func TestAccountSignOutShowsSignIn(t *testing.T) {
	a, _ := newTestApp(t, "metin")
	a.settings.AccountUser, a.settings.SyncMode, a.settings.SyncToken = "me", "server", "t"
	a.acctForget()
	if !a.acctSignedOut() {
		t.Fatalf("after signing out: mode %q, user %q", a.settings.SyncMode, a.settings.AccountUser)
	}
}

// TestAcctShots draws the account's screen signed out, its two ways: run with ACCT=dir.
func TestAcctShots(t *testing.T) {
	dir := os.Getenv("ACCT")
	if dir == "" {
		t.Skip()
	}
	a, tt := signedOutAccount(t)
	save := func(name string) {
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	save("invite")
	key(tt, ui.KeyRight)
	save("login")
	key(tt, ui.KeyDown)
	save("login-email")
	_ = a
}

// TestAccountTabsAfterClickAndSignOut checks the two other ways to the tabs: a click on a word, after which ← and →
// still switch, and signing out, after which the screen comes anew with the keys on its tabs (#700).
func TestAccountTabsAfterClickAndSignOut(t *testing.T) {
	a, tt := signedOutAccount(t)
	if err := tt.Click(locales.AccountSign()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if a.ac.mode != "login" {
		t.Fatalf("a click on the tab: mode %q", a.ac.mode)
	}
	key(tt, ui.KeyLeft)
	if a.ac.mode != "invite" {
		t.Fatalf("← after a click on the tab: mode %q, want invite", a.ac.mode)
	}
	// signed in, on the account's screen, the keys elsewhere; then signed out
	a.settings.AccountUser, a.settings.SyncMode, a.settings.SyncToken, a.settings.SyncURL = "me@example.com", "server", "t", "http://127.0.0.1:1"
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	a.acctForget()
	a.settings.SyncURL = ""
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	key(tt, ui.KeyRight)
	if a.ac.mode != "login" { // signing out leaves the form at the sign-in: → past the last stays
		t.Fatalf("after signing out →: mode %q, want login", a.ac.mode)
	}
	key(tt, ui.KeyLeft)
	if a.ac.mode != "invite" {
		t.Fatalf("after signing out ← does not switch the tabs: mode %q", a.ac.mode)
	}
}

// TestAccountSignedInByKeys walks the signed-in account's screen with ↓ to Sign out, one column of stops.
func TestAccountSignedInByKeys(t *testing.T) {
	a, tt := newTestApp(t, "metin")
	tt.SetSize(1180, 760)
	a.settings.AccountUser, a.settings.SyncMode, a.settings.SyncToken, a.settings.SyncURL = "me@example.com", "server", "t", "http://127.0.0.1:1"
	a.openAccount()
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if tt.HasText("Kapalı") || tt.HasText("Sunucu") { // the account's screen is the account's sync alone (#727)
		t.Fatalf("the sync's modes show signed in: %v", tt.Texts())
	}
	out := locales.AccountSignOut()
	for range 12 {
		if tt.Focused(out) {
			break
		}
		key(tt, ui.KeyDown)
	}
	if !tt.Focused(out) {
		t.Fatalf("↓ does not reach Sign out: %v", tt.Texts())
	}
	if dir := os.Getenv("ACCT"); dir != "" {
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, "signed-in.png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
}
