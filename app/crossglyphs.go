package main

import "github.com/egoist/mygo/ui"

// The settings' pictures on the cross, one for each, as the PS3 gave each of its settings its own (#698).

var (
	iconSpeaker   = solidIcon(`<path d="M3.5 9.6a1.1 1.1 0 0 1 1.1-1.1h2.9l4.3-3.8a.9.9 0 0 1 1.5.7v13.2a.9.9 0 0 1-1.5.7l-4.3-3.8H4.6a1.1 1.1 0 0 1-1.1-1.1Z"/><path d="M16.3 9.2a4 4 0 0 1 0 5.6M19 6.5a7.8 7.8 0 0 1 0 11" fill="none" stroke="currentColor"/>`)
	iconBell      = solidIcon(`<path d="M6 14.5V10a6 6 0 0 1 12 0v4.5l1.4 1.5a.9.9 0 0 1-.7 1.5H5.3a.9.9 0 0 1-.7-1.5Z"/><path d="M9.7 19.3h4.6a2.3 2.3 0 0 1-4.6 0Z"/><circle cx="12" cy="3.4" r="1.3"/>`)
	iconBellOff   = solidIcon(cutOut(`<path d="M6 14.5V10a6 6 0 0 1 12 0v4.5l1.4 1.5a.9.9 0 0 1-.7 1.5H5.3a.9.9 0 0 1-.7-1.5Z"/><path d="M9.7 19.3h4.6a2.3 2.3 0 0 1-4.6 0Z"/><circle cx="12" cy="3.4" r="1.3"/>`, `<path d="M2.5 2.5l19 19" stroke-width="5.6"/>`) + `<path d="M4 4l16 16" fill="none" stroke="currentColor"/>`)
	iconSave      = solidIcon(cutOut(`<path d="M5.5 3.5h10.3l4.7 4.7v10.3a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2Z"/>`, `<rect x="7.5" y="5.6" width="6.5" height="3.6" rx=".8" fill="#000" stroke="none"/><rect x="7" y="13" width="10" height="5.4" rx="1" fill="#000" stroke="none"/>`))
	iconTimer     = solidIcon(cutOut(`<circle cx="12" cy="13.5" r="7.8"/><rect x="9.3" y="1.8" width="5.4" height="2.4" rx="1.2"/>`, `<path d="M12 9.6v4.4" stroke-width="2.2"/>`))
	iconClock     = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M12 6.8V12l3.4 2.2" stroke-width="2.2"/>`))
	iconKeyboard  = solidIcon(cutOut(`<rect x="2" y="6" width="20" height="12.5" rx="2.8"/>`, `<path d="M5.5 9.8h.01M8.75 9.8h.01M12 9.8h.01M15.25 9.8h.01M18.5 9.8h.01" stroke-width="2.2"/><path d="M7.5 14.4h9" stroke-width="2"/>`))
	iconStatusBar = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<rect x="4.7" y="6.2" width="14.6" height="7.8" rx="1.2" fill="#000" stroke="none"/><path d="M6.6 17h3.4" stroke-width="1.8"/>`))
	iconCheckDot  = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="m7.8 12.3 2.9 2.9 5.5-5.8" stroke-width="2.4"/>`))
	iconCount     = icon(`<path d="M5 8.5 7 7v10M11 9a2 2 0 1 1 3.5 1.3L11 17h4M17.5 7.5h2.5l-1.5 3a2.2 2.2 0 1 1-1.5 4"/>`)
	iconCursorPos = icon(`<path d="M9 4.5h2M9 19.5h2M10 4.5v15M14 9h5M14 15h5"/>`)
	iconWave      = icon(`<path d="M3 13c3-4 5-4 8 0s5 4 10 0"/><path d="M3 9c3-4 5-4 8 0s5 4 10 0" opacity=".55"/><path d="M3 17c3-4 5-4 8 0s5 4 10 0" opacity=".55"/>`)
	iconFrame     = solidIcon(cutOut(`<rect x="3" y="3" width="18" height="18" rx="3"/>`, `<rect x="5.6" y="5.6" width="12.8" height="12.8" rx="1.4" fill="#000" stroke="none"/>`) + `<rect x="8.2" y="8.2" width="7.6" height="7.6" rx="1"/>`)
	iconZoom      = solidIcon(cutOut(`<circle cx="10.5" cy="10.5" r="7.2"/><path d="m15.6 15.6 4.6 4.6" fill="none" stroke="currentColor" stroke-width="3.2"/>`, `<path d="M10.5 7.4v6.2M7.4 10.5h6.2" stroke-width="2.2"/>`))
	iconWidth     = icon(`<path d="M4 12h16M7 9l-3 3 3 3M17 9l3 3-3 3M4 5v14M20 5v14" opacity="1"/>`)
	iconType      = solidIcon(`<rect x="4.5" y="4" width="15" height="3.4" rx="1.2"/><rect x="10.3" y="4" width="3.4" height="16" rx="1.2"/>`)
	iconPenType   = solidIcon(`<rect x="2.5" y="5" width="9" height="2.8" rx="1"/><rect x="5.6" y="5" width="2.8" height="13" rx="1"/><g transform="translate(8.2 6) scale(.7)"><path d="M4 20l1.2-4.6 8.2-8.2 3.4 3.4-8.2 8.2Z"/><path d="M14.6 6l1-1a1.4 1.4 0 0 1 2 0l1.4 1.4a1.4 1.4 0 0 1 0 2l-1 1Z"/></g>`)
	iconSpacing   = icon(`<path d="M7 16 10 7l3 9M8 13h4M3.5 5v14M20.5 5v14M16 12h3"/>`)
	iconLigature  = icon(`<path d="M6 19V8.5a3 3 0 0 1 5.5-1.6M4 11.5h9M13 11.5v7.5M17 5v14"/>`)
	iconNumbers   = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<rect x="4.5" y="6" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/><rect x="10.05" y="6" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/><rect x="15.6" y="6" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/><rect x="4.5" y="12.8" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/><rect x="10.05" y="12.8" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/><rect x="15.6" y="12.8" width="3.9" height="5.2" rx=".8" fill="#000" stroke="none"/>`))
	iconCorner    = icon(`<path d="M5 19v-6a8 8 0 0 1 8-8h6"/><path d="M5 19h.01M19 5h.01"/>`)
	iconRound     = solidIcon(cutOut(`<rect x="3.5" y="3.5" width="17" height="17" rx="7"/>`, `<rect x="6.3" y="6.3" width="11.4" height="11.4" rx="4.4" fill="#000" stroke="none"/>`))
	iconSlow      = solidIcon(cutOut(`<circle cx="12" cy="12" r="9.2"/>`, `<path d="M9.6 8.5v7M14.4 8.5v7" stroke-width="2.4"/>`))
	iconSparkle   = solidIcon(`<path d="M11 5c.8 4.4 3.6 7.2 8 8-4.4.8-7.2 3.6-8 8-.8-4.4-3.6-7.2-8-8 4.4-.8 7.2-3.6 8-8Z"/><path d="M18.5 1.7c.3 1.5 1.3 2.5 2.8 2.8-1.5.3-2.5 1.3-2.8 2.8-.3-1.5-1.3-2.5-2.8-2.8 1.5-.3 2.5-1.3 2.8-2.8Z"/>`)
	iconTextSize  = solidIcon(`<rect x="2.5" y="4.5" width="11" height="2.8" rx="1"/><rect x="6.6" y="4.5" width="2.8" height="15" rx="1"/><rect x="13.5" y="10" width="8" height="2.4" rx=".9"/><rect x="16.3" y="10" width="2.4" height="9.5" rx=".9"/>`)
	iconLineH     = icon(`<path d="M10 6h10M10 12h10M10 18h10M5 4v16M3 6l2-2 2 2M3 18l2 2 2-2"/>`)
	iconPilcrow   = solidIcon(`<path d="M9.7 4h3.5v9H9.7a4.5 4.5 0 0 1 0-9Z"/><rect x="11" y="4" width="2.4" height="16.5" rx="1"/><rect x="15.4" y="4" width="2.4" height="16.5" rx="1"/><rect x="11" y="4" width="7.8" height="2.4" rx="1"/>`)
	iconTab       = icon(`<path d="M4 12h12M12 8l4 4-4 4M19.5 6v12"/>`)
	iconCaret     = icon(`<path d="M9 4.5c1.5 0 3 .7 3 2.5v10c0 1.8 1.5 2.5 3 2.5M15 4.5c-1.5 0-3 .7-3 2.5M9 19.5c1.5 0 3-.7 3-2.5M10 12h4"/>`)
	iconBlink     = icon(`<path d="M12 5v14"/><path d="M7 8.5 5 7M7 15.5 5 17M17 8.5 19 7M17 15.5 19 17" opacity=".6"/>`)
	iconJelly     = solidIcon(cutOut(`<path d="M12 2.8c4.6 4.4 7.2 7.8 7.2 11.3a7.2 7.2 0 0 1-14.4 0c0-3.5 2.6-6.9 7.2-11.3Z"/>`, `<path d="M8.6 14.4a3.4 3.4 0 0 0 3.4 3.4" stroke-width="1.9"/>`))
	iconSpell     = icon(`<path d="M4 15 6.5 8 9 15M4.8 13h3.4M12 8v7h2.2a1.8 1.8 0 0 0 0-3.6H12M14 11.4a1.7 1.7 0 0 0 0-3.4h-2M14.5 18l2 2 4-4.5"/>`)
	iconPreview   = solidIcon(cutOut(`<rect x="2.5" y="4" width="19" height="16" rx="3"/>`, `<rect x="4.7" y="9" width="14.6" height="8.8" rx="1.2" fill="#000" stroke="none"/>`) + `<path d="M7.4 12.2h6.2M7.4 15h3.6" fill="none" stroke="currentColor" stroke-width="1.6"/>`)
	iconConfetti  = solidIcon(`<path d="M3.2 20.8 8 9.2l6.8 6.8Z" stroke="currentColor" stroke-width="1.4"/><circle cx="12.6" cy="5.2" r="1.4"/><circle cx="19" cy="12.2" r="1.4"/><path d="M13.4 10.6c.6-1.8 2-3 3.8-3.2M16.6 3l-.6 1.8M21 8.2l-1.8.4" fill="none" stroke="currentColor"/>`)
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
