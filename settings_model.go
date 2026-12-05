package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	caretfx "github.com/imhalid/celestine/internal/caret"
	"github.com/imhalid/celestine/locales"
)

// The app's settings: what they are (Settings), where they are kept (the user's config folder, the token in the
// keychain where there is one, keychain.go), how they are read and written again, and the values the
// window reads from them. They were in mcp.go, beside the server they once only turned on (#695).

// defaultPort is where the MCP server listens when the settings name no port.
const defaultPort = 7457

// Settings are the app's own, kept in the user's config folder.
type Settings struct {
	MCP   bool   `json:"mcp"`
	Port  int    `json:"port"`
	Token string `json:"token"`
	// MCPAccess is what an agent may do with a collection, by its folder's name ("*": the others, and new ones):
	// "off", "read" or "write" (the default).
	MCPAccess map[string]string `json:"mcpAccess,omitempty"`
	// Recent are the kinds of line the / menu was used for last, newest first.
	Recent []string `json:"recent,omitempty"`
	// RecentCmds are the commands of the palette used last, newest first (palette.go).
	RecentCmds []string `json:"recentCmds,omitempty"`
	// SecretScope is the library's own id, under which the keychain keeps its secrets (keychain.go): it goes where
	// the library goes.
	SecretScope string `json:"secretScope,omitempty"`
	// PendingRenames are the pages whose title was being typed, by folder, and the title each had before: the links
	// to them are written when the title is left, or at the next start if the app went first (relink.go).
	PendingRenames map[string]string `json:"pendingRenames,omitempty"`
	// Appearance and the editor; zero is the default.
	Theme int `json:"theme,omitempty"` // 0 the system's, 1 light, 2 dark
	// the task boxes (taskstyle.go, #597): their preset, the switches of their extras, the names of the tag statuses
	TaskLook string `json:"taskLook,omitempty"` // "" Neon Glass, "vivid", "minimal"
	// WallpaperFrame makes the desktop's wallpaper, blurred, the frame's ground in place of the wave (wallpaper.go)
	WallpaperFrame bool     `json:"wallpaperFrame,omitempty"`
	TaskStill      bool     `json:"taskStill,omitempty"`    // none of the boxes' small ambient motions
	TaskNoFX       bool     `json:"taskNoFx,omitempty"`     // no burst as a task is done
	TaskNoTint     bool     `json:"taskNoTint,omitempty"`   // no tint along a task's row in its status's color
	TaskNoCounts   bool     `json:"taskNoCounts,omitempty"` // no count of a task's subtasks under it
	TaskTags       []string `json:"taskTags,omitempty"`     // the names of the seven tag statuses, "" for a slot's own
	SpellCheck     bool     `json:"spellCheck,omitempty"`   // Turkish spell checking, its model downloaded once (spell.go, #623)
	AppTheme       int      `json:"appTheme,omitempty"`     // the accent's color: an index of appThemes (appthemes.go), 0 Ryugo's blue
	Caret          int      `json:"caret,omitempty"`        // 0 Slime, 1 line, 2 Back-man, 3 speedDemon
	CaretName      string   `json:"caretName,omitempty"`    // the caret by name
	CaretPS3       bool     `json:"caretPS3,omitempty"`     // the PS3 caret was given once in the place of the line, the old default (#701)
	Jelly          bool     `json:"jelly,omitempty"`        // the jelly, put on any caret but the slime
	FontSize       float64  `json:"fontSize,omitempty"`     // the text's, 16.5
	LineHeight     float64  `json:"lineHeight,omitempty"`   // 1.55
	PageWidth      float64  `json:"pageWidth,omitempty"`    // the text column's, 720
	// how the text is set and kept (editing.go)
	ParaGap        *float64 `json:"paraGap,omitempty"`        // the room between paragraphs, in ems: 0.55 when not set
	NoAutoSave     bool     `json:"noAutoSave,omitempty"`     // the page is saved by ⌘S, not by itself
	SaveAfter      float64  `json:"saveAfter,omitempty"`      // seconds of stillness before it saves by itself: 0.7 when not set
	UpdateURL      string   `json:"updateUrl,omitempty"`      // the manifest of releases, when not the program's (update.go)
	UpdateOff      bool     `json:"updateOff,omitempty"`      // no asking for a new version at all: nothing leaves the computer
	UpdateQuiet    bool     `json:"updateQuiet,omitempty"`    // a new version is shown in the settings only, not in a dialog
	UpdateAuto     bool     `json:"updateAuto,omitempty"`     // a new version is downloaded and put in place when it is found
	UpdateChannel  string   `json:"updateChannel,omitempty"`  // "beta" for trial versions too
	UpdateHours    int      `json:"updateHours,omitempty"`    // hours between two checks: 24 when not set
	UpdateAt       int64    `json:"updateAt,omitempty"`       // when it last asked, unix seconds
	UpdateSnooze   int64    `json:"updateSnooze,omitempty"`   // not before this: "remind me in three days"
	UpdateSkip     string   `json:"updateSkip,omitempty"`     // the version that was said no to
	UpdateNotes    string   `json:"updateNotes,omitempty"`    // the notes of the version that was put in place
	UpdateFor      string   `json:"updateFor,omitempty"`      // and its number
	UpdateSeen     string   `json:"updateSeen,omitempty"`     // the version whose notes were shown
	Notify         string   `json:"notify,omitempty"`         // the system's notifications: "" not asked, "on" or "off" (notify.go)
	SyncMode       string   `json:"syncMode,omitempty"`       // "" off, "dir" a folder, "server" a server of one's own (sync.go)
	SyncDir        string   `json:"syncDir,omitempty"`        // the folder, for "dir"
	SyncURL        string   `json:"syncUrl,omitempty"`        // the server's address
	SyncToken      string   `json:"syncToken,omitempty"`      // this device's token
	SyncKey        string   `json:"syncKey,omitempty"`        // the key of end-to-end encryption, base64: "" when it is off
	AccountUser    string   `json:"accountUser,omitempty"`    // the account this computer is signed in to (account.go)
	DeviceName     string   `json:"deviceName,omitempty"`     // what this computer is called in the account's list; its host name when empty (#161)
	SyncOff        []string `json:"syncOff,omitempty"`        // collections (their folders) that stay here
	SyncMinutes    int      `json:"syncMinutes,omitempty"`    // minutes between two syncs: 5 when not set
	TabSpaces      int      `json:"tabSpaces,omitempty"`      // a Tab writes this many spaces; 0 a tab
	NoCaretFX      bool     `json:"noCaretFx,omitempty"`      // a plain caret, whatever caret is chosen: light mode
	ReduceMotion   bool     `json:"reduceMotion,omitempty"`   // animations go to their end at once, as the system's Reduce Motion (motion.go)
	NoShaders      bool     `json:"noShaders,omitempty"`      // the shader effects are off, for a slow computer (motion.go)
	LetterSpacing  int      `json:"letterSpacing,omitempty"`  // how far apart the letters are: a step of letterSpacings
	CaretBlink     int      `json:"caretBlink,omitempty"`     // the caret blinks, on and off this many ms each, once still; 0: it does not
	HideStatus     bool     `json:"hideStatus,omitempty"`     // the status bar is not shown at all
	Glass          bool     `json:"glass,omitempty"`          // macOS's Liquid Glass, as a settings file may hold it: always off (oneLook, #698)
	HideHints      bool     `json:"hideHints,omitempty"`      // the keys to use are not written at the left of the status bar
	Lang           string   `json:"lang,omitempty"`           // "tr", "en"; "" the system's (i18n.go)
	NoLinkPreviews bool     `json:"noLinkPreviews,omitempty"` // web links have no icon nor card, and no site is asked for them (#495)
	NoLinkIcons    bool     `json:"noLinkIcons,omitempty"`    // web links have no site icon before them in the text; their cards still show (#509)
	WelcomeDone    bool     `json:"welcomeDone,omitempty"`    // the first opening was seen (welcome.go)
	NoBackup       bool     `json:"noBackup,omitempty"`       // no backup of the library by itself once a day (backup.go)
	BackupEvery    string   `json:"backupEvery,omitempty"`    // how often it is taken: "" each day, "week", "month"
	// the typefaces (fonts.go): by family; "" is the default
	FontApp     string   `json:"fontApp,omitempty"`
	FontEditor  string   `json:"fontEditor,omitempty"`
	FontMono    string   `json:"fontMono,omitempty"`
	FontFavs    []string `json:"fontFavs,omitempty"`    // the families starred
	FontLast    []string `json:"fontLast,omitempty"`    // and those used last
	NoLigatures bool     `json:"noLigatures,omitempty"` // no ligatures in the text
	TabularNums bool     `json:"tabularNums,omitempty"` // digits of one width
	FontWeight  int      `json:"fontWeight,omitempty"`  // the text's weight: 400 when not set
	// the status bar: what is hidden, and what is shown besides
	HideSaved bool `json:"hideSaved,omitempty"`
	ShowChars bool `json:"showChars,omitempty"`
	// more of the status bar, all off to begin with (statusbar.go)
	ShowPos     bool     `json:"showPos,omitempty"`
	PanelOpen   bool     `json:"panelOpen,omitempty"`
	PanelWidth  int      `json:"panelWidth,omitempty"`
	NoDayExtras bool     `json:"noDayExtras,omitempty"` // a day of the journal shows no tasks of the day nor earlier years under it (dayextras.go)
	DayFold     []string `json:"dayFold,omitempty"`     // the sections under a day that are folded (dayextras.go)
	NoWaves     bool     `json:"noWaves,omitempty"`     // a pressed button sends no wave through itself (Ryugo's Options.Waves)
	NoSounds    bool     `json:"noSounds,omitempty"`    // the cross plays no sounds (crosssound.go)
	Zoom        float32  `json:"zoom,omitempty"`        // the window's zoom, 0 for none (winzoom.go)
	Corner      *int     `json:"corner,omitempty"`      // how round the corners are, in percent (radius.go)
	// Wave is the coloring of the wave under the cross: 0 Midnight, 1 to 13 one of cross.Colorings, 14 the month's
	// (cross.Month), 15 Twilight (cross.Shimmer, crosswave.go), 16 to 19 the scenes (cross.Aurora to cross.Last)
	Wave int `json:"wave,omitempty"`
}

// the settings, with what is not set taken as the default
func (a *app) fontSize() float32 {
	if s := a.settings.FontSize; s >= 12 && s <= 28 {
		return float32(s)
	}
	return 16.5
}

func (a *app) lineHeight() float32 {
	if s := a.settings.LineHeight; s >= 1.2 && s <= 2.2 {
		return float32(s)
	}
	return 1.55
}

func (a *app) pageWidth() float32 {
	w := float32(columnMax)
	if s := a.settings.PageWidth; s >= 480 && s <= 1200 {
		w = float32(s)
	}
	return w
}

// blockWidth is the widest a block in a page's text (a query, an embed, a table) is drawn at its own size: the page's
// width less the column the editor keeps at a paragraph's right for the caret (egoist/mygo#2203). A wider block
// would be scaled down to it, its height with it.
func (a *app) blockWidth() float32 { return a.pageWidth() - 1 }

// setCaret chooses the caret, and keeps the choice.
func (a *app) setCaret(k caretfx.Kind) {
	a.caretKind = k
	a.settings.Caret, a.settings.CaretName = int(k), caretfx.Name(k)
	a.saveSettings()
}

// loadSettings reads the settings, making a token the first time. Settings that cannot be read are kept aside, under
// a name of their own, and the defaults are used without being saved: a change the user makes saves them (#133).
func (a *app) loadSettings() { a.loadSettingsWith(false) }

// loadSettingsReadOnly reads existing settings and keychain secrets without generating a token or writing (#165).
func (a *app) loadSettingsReadOnly() { a.loadSettingsWith(true) }

// loadSettingsWith reads settings and keychain secrets, skipping repairs and writes when readOnly is true.
func (a *app) loadSettingsWith(readOnly bool) {
	var data []byte
	if a.settingsStore != nil { // kept in the library's file, with the token
		if data = a.settingsStore.Meta(SettingsKey); data == nil && a.settingsFile != "" { // the settings of before the file: taken in once
			data, _ = os.ReadFile(a.settingsFile)
		}
	} else if a.settingsFile != "" {
		data, _ = os.ReadFile(a.settingsFile)
	}
	damaged := false
	if len(data) > 0 {
		read := a.settings
		if err := json.Unmarshal(data, &read); err != nil {
			damaged = true
			if !readOnly {
				a.keepDamagedSettings(data, err)
			}
		} else {
			a.settings = read
		}
	}
	oldSyncURL := a.settings.SyncURL
	a.settings.normalize()
	a.settings.oneLook()
	ownDeviceName = a.settings.DeviceName
	moved := a.loadSecretsWith(readOnly) || a.settings.SyncURL != oldSyncURL
	if a.settings.Port == 0 {
		a.settings.Port = defaultPort
	}
	a.caretKind = a.savedCaret()
	a.settings.Caret, a.settings.CaretName = int(a.caretKind), caretfx.Name(a.caretKind)
	if !readOnly && a.settings.Token == "" {
		a.settings.Token = newToken()
		moved = true
	}
	if !readOnly && moved && !damaged {
		a.saveSettings()
	}
}

// keepDamagedSettings keeps settings that could not be read beside where they were, and says so.
func (a *app) keepDamagedSettings(data []byte, err error) {
	stamp := a.clock().Format("20060102-150405")
	where := ""
	if a.settingsStore != nil {
		key := SettingsKey + ".damaged-" + stamp
		if a.settingsStore.SetMeta(key, data) == nil {
			where = key
		}
	} else if a.settingsFile != "" {
		name := a.settingsFile + ".damaged-" + stamp
		if WriteFilePrivate(name, data) == nil {
			where = name
		}
	}
	if where != "" {
		a.say(toastErr, locales.McpSettingsUnreadableKept(err.Error(), where))
	} else {
		a.say(toastErr, locales.McpSettingsUnreadable(err.Error()))
	}
}

// oneLook puts back what is no longer chosen, the cross having one look, the PS3's (#698): dark, Ryugo's own colors,
// no Liquid Glass, no wave through a pressed button, and the one style of the tasks' boxes, still and with no tint.
func (s *Settings) oneLook() {
	s.Theme, s.AppTheme, s.Glass, s.NoWaves = 2, 0, false, true
	s.TaskLook, s.TaskStill, s.TaskNoTint = "", false, false
}

// legacySyncServer is the default sync server address from before the rename to Celestine.
const legacySyncServer = "https://ryudit.halid.dev"

// normalize brings the values that pick from a list into range: a settings file, an import or a profile may hold
// any number, and an index out of range would fail at every frame. It also migrates the legacy default sync URL.
func (s *Settings) normalize() {
	if !s.CaretPS3 { // the line was everyone's caret by default: the PS3 look's is now (#701), chosen once
		if s.CaretName == "line" || s.CaretName == "" && s.Caret <= 0 {
			s.CaretName = "PS3"
		}
		s.CaretPS3 = true
	}
	s.Theme = ((s.Theme % 3) + 3) % 3
	s.AppTheme = ((s.AppTheme % len(appThemes)) + len(appThemes)) % len(appThemes)
	if s.Wave < 0 || s.Wave >= len(waveIDs) { // none of the colorings: the wave's own, Midnight
		s.Wave = 0
	}
	if strings.EqualFold(strings.TrimRight(strings.TrimSpace(s.SyncURL), "/"), legacySyncServer) {
		s.SyncURL = defaultServer
	}
}

func (a *app) saveSettings() {
	a.settingsDirty = false
	kept := a.settingsToSave()
	data, _ := json.MarshalIndent(kept, "", "  ")
	if a.settingsStore != nil {
		if err := a.settingsStore.SetMeta(SettingsKey, data); err != nil {
			a.fail(err)
		}
		return
	}
	if a.settingsFile == "" {
		return
	}
	os.MkdirAll(filepath.Dir(a.settingsFile), 0o700)
	HardenPrivateDir(filepath.Dir(a.settingsFile))
	if err := WriteFilePrivate(a.settingsFile, data); err != nil {
		a.fail(err)
	}
}

// saveSettingsSoon keeps the settings a moment from now: a slider moves them
// at every frame, and a write to the file at each would hold the frames back.
func (a *app) saveSettingsSoon() {
	a.settingsDirty, a.settingsAt = true, a.clock()
}

func newToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}
