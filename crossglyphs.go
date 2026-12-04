package main

import "github.com/egoist/mygo/ui"

// The settings' pictures on the cross, one for each, as the PS3 gave each of its settings its own (#698).

var (
	iconSpeaker   = icon(`<path d="M4.5 9.5h3l4.5-4v13l-4.5-4h-3z"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/>`)
	iconBell      = icon(`<path d="M6.5 16.5V11a5.5 5.5 0 0 1 11 0v5.5l1.5 1.5H5z"/><path d="M10 20.5h4"/>`)
	iconBellOff   = icon(`<path d="M6.5 16.5V11a5.5 5.5 0 0 1 9.3-4M17.5 11v5.5l1.5 1.5H8M10 20.5h4M4 4l16 16"/>`)
	iconSave      = icon(`<path d="M5.5 4.5h10l3 3v11a1 1 0 0 1-1 1h-12a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1z"/><path d="M8.5 4.5v4h6v-4M8 19.5v-5h8v5"/>`)
	iconTimer     = icon(`<circle cx="12" cy="13.5" r="7"/><path d="M12 10v3.5l2.2 2.2M10 3.5h4"/>`)
	iconClock     = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`)
	iconKeyboard  = icon(`<rect x="3" y="6.5" width="18" height="11" rx="2"/><path d="M7 10h.01M10 10h.01M13 10h.01M16 10h.01M8 14h8"/>`)
	iconStatusBar = icon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M3.5 15.5h17M7 17.5h3"/>`)
	iconCheckDot  = icon(`<circle cx="12" cy="12" r="8.5"/><path d="m8.5 12.2 2.4 2.4 4.6-4.8"/>`)
	iconCount     = icon(`<path d="M5 8.5 7 7v10M11 9a2 2 0 1 1 3.5 1.3L11 17h4M17.5 7.5h2.5l-1.5 3a2.2 2.2 0 1 1-1.5 4"/>`)
	iconCursorPos = icon(`<path d="M9 4.5h2M9 19.5h2M10 4.5v15M14 9h5M14 15h5"/>`)
	iconWave      = icon(`<path d="M3 13c3-4 5-4 8 0s5 4 10 0"/><path d="M3 9c3-4 5-4 8 0s5 4 10 0" opacity=".55"/><path d="M3 17c3-4 5-4 8 0s5 4 10 0" opacity=".55"/>`)
	iconFrame     = icon(`<rect x="3.5" y="3.5" width="17" height="17" rx="2"/><rect x="7" y="7" width="10" height="10" rx="1"/>`)
	iconZoom      = icon(`<circle cx="10.5" cy="10.5" r="6"/><path d="m15 15 5 5M10.5 8v5M8 10.5h5"/>`)
	iconWidth     = icon(`<path d="M4 12h16M7 9l-3 3 3 3M17 9l3 3-3 3M4 5v14M20 5v14" opacity="1"/>`)
	iconType      = icon(`<path d="M5 7V5h14v2M12 5v14M9 19h6"/>`)
	iconPenType   = icon(`<path d="M4 19.5h5M6.5 19.5V9M3.5 9h6"/><path d="m13 17 7-7-2.5-2.5-7 7L10 17z"/>`)
	iconSpacing   = icon(`<path d="M7 16 10 7l3 9M8 13h4M3.5 5v14M20.5 5v14M16 12h3"/>`)
	iconLigature  = icon(`<path d="M6 19V8.5a3 3 0 0 1 5.5-1.6M4 11.5h9M13 11.5v7.5M17 5v14"/>`)
	iconNumbers   = icon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M9.5 4.5v15M14.5 4.5v15M3.5 12h17"/>`)
	iconCorner    = icon(`<path d="M5 19v-6a8 8 0 0 1 8-8h6"/><path d="M5 19h.01M19 5h.01"/>`)
	iconRound     = icon(`<rect x="4" y="4" width="16" height="16" rx="6"/>`)
	iconSlow      = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M10 9v6M14 9v6"/>`)
	iconSparkle   = icon(`<path d="M12 3.5 13.8 10.2 20.5 12l-6.7 1.8L12 20.5l-1.8-6.7L3.5 12l6.7-1.8z"/><path d="M19 4v3M17.5 5.5h3"/>`)
	iconTextSize  = icon(`<path d="M3.5 8V6h9v2M8 6v12M6 18h4M13 12v-1.5h7V12M16.5 10.5V18M15 18h3"/>`)
	iconLineH     = icon(`<path d="M10 6h10M10 12h10M10 18h10M5 4v16M3 6l2-2 2 2M3 18l2 2 2-2"/>`)
	iconPilcrow   = icon(`<path d="M13 4.5v15M17 4.5v15M19 4.5h-9a4 4 0 0 0 0 8h3"/>`)
	iconTab       = icon(`<path d="M4 12h12M12 8l4 4-4 4M19.5 6v12"/>`)
	iconCaret     = icon(`<path d="M9 4.5c1.5 0 3 .7 3 2.5v10c0 1.8 1.5 2.5 3 2.5M15 4.5c-1.5 0-3 .7-3 2.5M9 19.5c1.5 0 3-.7 3-2.5M10 12h4"/>`)
	iconBlink     = icon(`<path d="M12 5v14"/><path d="M7 8.5 5 7M7 15.5 5 17M17 8.5 19 7M17 15.5 19 17" opacity=".6"/>`)
	iconJelly     = icon(`<path d="M12 4c4.5 4.5 7 7.5 7 10.5a7 7 0 0 1-14 0C5 11.5 7.5 8.5 12 4z"/><path d="M9 14.5a3 3 0 0 0 3 3"/>`)
	iconSpell     = icon(`<path d="M4 15 6.5 8 9 15M4.8 13h3.4M12 8v7h2.2a1.8 1.8 0 0 0 0-3.6H12M14 11.4a1.7 1.7 0 0 0 0-3.4h-2M14.5 18l2 2 4-4.5"/>`)
	iconPreview   = icon(`<rect x="3.5" y="5.5" width="17" height="13" rx="2"/><path d="M3.5 9.5h17M7 13h6M7 15.5h4"/>`)
	iconConfetti  = icon(`<path d="M4 20 8.5 8.5 15.5 15.5z"/><path d="M13 4.5v1.5M18 6l-1 1M19.5 11H18M15 8.5l1.5-1.5M9.5 5.5l.5 1"/>`)
	iconBackupDay = icon(`<path d="M4 12a8 8 0 1 0 2.4-5.7L4 8.5"/><path d="M4 4.5v4h4M12 8v4l2.5 1.5"/>`)
	iconRefresh   = icon(`<path d="M19.5 12a7.5 7.5 0 0 1-13.1 5M4.5 12a7.5 7.5 0 0 1 13.1-5"/><path d="M17.5 3.5v3.5H14M6.5 20.5V17H10"/>`)
	iconAuto      = icon(`<path d="M12 4v10m0 0-4-4m4 4 4-4M5 19h14"/><path d="M19 4.5v3M17.5 6h3"/>`)
)

// settingGlyphs are the settings' pictures on the cross, by their names (settingDef.name).
var settingGlyphs = map[string]*ui.SVG{
	"common_language":           iconGlobe,
	"cross_sounds":              iconSpeaker,
	"notify_name":               iconBell,
	"common_autosave":           iconSave,
	"common_saveDelay":          iconTimer,
	"shortcutHints":             iconKeyboard,
	"common_sidePanel":          iconPanel,
	"hideTheStatusBar":          iconStatusBar,
	"saveStatusInTheStatusBar":  iconCheckDot,
	"letterCountInTheStatusBar": iconCount,
	"lineAndColumnInTheStatus":  iconCursorPos,
	"cross_background":          iconWave,
	"settings_wallpaperFrame":   iconFrame,
	"view_zoom":                 iconZoom,
	"common_pageWidth":          iconWidth,
	"appTypeface":               iconType,
	"editorTypeface":            iconPenType,
	"codeTypeface":              iconBraces,
	"common_fontWeight":         iconBold,
	"letterSpacing":             iconSpacing,
	"common_ligatures":          iconLigature,
	"common_tabularNumbers":     iconNumbers,
	"common_corners":            iconCorner,
	"common_cornerRoundness":    iconRound,
	"settings_reduceMotion":     iconSlow,
	"settings_shaderEffects":    iconSparkle,
	"common_fontSize":           iconTextSize,
	"common_lineSpacing":        iconLineH,
	"common_paragraphSpacing":   iconPilcrow,
	"common_tabWidth":           iconTab,
	"caret":                     iconCaret,
	"caretBlink":                iconBlink,
	"common_jellyEffect":        iconJelly,
	"common_lightMode":          iconSun,
	"spell_title":               iconSpell,
	"settings_linkPreviews":     iconPreview,
	"settings_linkIcons":        iconLink,
	"journal_dayExtras":         iconCalendar,
	"tasks_counts":              iconTask,
	"tasks_burst":               iconConfetti,
	"common_dailyBackup":        iconBackupDay,
	"backup_every":              iconClock,
	"sync4":                     iconSync,
	"syncInterval":              iconRefresh,
	"common_mcpServer":          iconPlug,
	"checkForUpdates":           iconUpdate,
	"updateAutomatically":       iconAuto,
	"quietUpdateMode":           iconBellOff,
	"updateCheckInterval":       iconClock,
}

// settingGlyph is the setting name's picture, or else its section's.
func settingGlyph(name string, section *ui.SVG) *ui.SVG {
	if g := settingGlyphs[name]; g != nil {
		return g
	}
	return section
}
