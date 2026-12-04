package main

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// File types in the vault: each entry's kind is inferred from its filename so
// keys, keystores, scripts, configs, images, documents, data, and archives are
// immediately distinguishable at a glance.

// vaultKind categorizes a file stored in the vault.
type vaultKind int

const (
	kindOther vaultKind = iota
	kindKey
	kindScript
	kindConfig
	kindImage
	kindDoc
	kindData
	kindArchive
)

// vaultKindsByExt maps lowercase extensions (without leading dot) to kinds.
var vaultKindsByExt = map[string]vaultKind{}

func init() {
	for k, exts := range map[vaultKind]string{
		kindKey:     "pem key pub ppk p12 pfx jks keystore bks crt cer der csr gpg asc pgp kdbx age",
		kindScript:  "sh bash zsh fish ps1 bat cmd py rb js mjs ts go pl php lua",
		kindConfig:  "env yml yaml toml ini conf cfg properties plist gradle xml config",
		kindImage:   "png jpg jpeg gif webp svg bmp ico heic tiff",
		kindDoc:     "txt md pdf rtf doc docx odt pages",
		kindData:    "json csv tsv sql db sqlite ndjson",
		kindArchive: "zip tar gz tgz bz2 xz 7z rar zst",
	} {
		for _, e := range strings.Fields(exts) {
			vaultKindsByExt[e] = k
		}
	}
}

// vaultExt returns the lowercase extension without its leading dot.
func vaultExt(name string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
}

// vaultKindOf returns the vaultKind inferred from name.
func vaultKindOf(name string) vaultKind {
	if k, ok := vaultKindsByExt[vaultExt(name)]; ok {
		return k
	}
	base := strings.ToLower(name)
	switch {
	case strings.HasPrefix(base, ".env"), base == "config", base == "dockerfile", base == "makefile", strings.HasPrefix(base, ".") && strings.HasSuffix(base, "rc"):
		return kindConfig
	case strings.HasPrefix(base, "id_"), base == "authorized_keys", base == "known_hosts":
		return kindKey
	}
	return kindOther
}

// vaultIsSensitive reports whether name represents a private key, keystore, or
// secret environment file that should be hidden in previews and saved with 0600
// permissions on disk.
func vaultIsSensitive(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, ".env") {
		return true
	}
	k := vaultKindOf(name)
	if k != kindKey {
		return false
	}
	if strings.HasSuffix(lower, ".pub") || lower == "authorized_keys" || lower == "known_hosts" {
		return false
	}
	return true
}

var (
	iconKeyFile  = icon(`<circle cx="8" cy="15" r="4"/><path d="m11 12 8.5-8.5M16 7l2.5 2.5M14 9l2 2"/>`)
	iconConsole  = icon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="m7.5 9.5 3 2.5-3 2.5M12.5 15h4"/>`)
	iconBraces   = icon(`<path d="M9 4.5H8a2 2 0 0 0-2 2v3a2.5 2.5 0 0 1-2 2.5 2.5 2.5 0 0 1 2 2.5v3a2 2 0 0 0 2 2h1M15 4.5h1a2 2 0 0 1 2 2v3a2.5 2.5 0 0 0 2 2.5 2.5 2.5 0 0 0-2 2.5v3a2 2 0 0 1-2 2h-1"/>`)
	iconArchive  = icon(`<rect x="3.5" y="4.5" width="17" height="4.5" rx="1.5"/><path d="M5 9v9a1.5 1.5 0 0 0 1.5 1.5h11A1.5 1.5 0 0 0 19 18V9M10 13h4"/>`)
	iconDownload = icon(`<path d="M12 4.5v10M7.5 10.5 12 15l4.5-4.5"/><path d="M5 19.5h14"/>`)
	iconUpload   = icon(`<path d="M12 15V5M7.5 9.5 12 5l4.5 4.5"/><path d="M5 19.5h14"/>`)
	iconGridView = icon(`<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>`)
	iconListView = icon(`<path d="M9 6.5h11M9 12h11M9 17.5h11"/><circle cx="5" cy="6.5" r="1"/><circle cx="5" cy="12" r="1"/><circle cx="5" cy="17.5" r="1"/>`)
	iconShield   = icon(`<path d="M12 3.5 5 6.5v5.2c0 4.3 3 7.5 7 8.8 4-1.3 7-4.5 7-8.8V6.5L12 3.5Z"/><path d="m9.2 12 2 2 3.8-4"/>`)
	iconVaultLok = icon(`<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>`)
)

// look returns the kind's SVG glyph and palette accent color.
func (k vaultKind) look(cl ryugo.Colors) (*ui.SVG, ui.Color) {
	switch k {
	case kindKey:
		return iconKeyFile, cl.C3
	case kindScript:
		return iconConsole, cl.C6
	case kindConfig:
		return iconSettings, cl.C5
	case kindImage:
		return iconImage, cl.C4
	case kindDoc:
		return iconPage, cl.C8
	case kindData:
		return iconBraces, cl.C2
	case kindArchive:
		return iconArchive, cl.C7
	}
	return iconFile, cl.Muted
}

// name returns the localized label of kind k.
func (k vaultKind) name() string {
	switch k {
	case kindKey:
		return locales.FilesKindKey()
	case kindScript:
		return locales.FilesKindScript()
	case kindConfig:
		return locales.FilesKindConfig()
	case kindImage:
		return locales.FilesKindImage()
	case kindDoc:
		return locales.FilesKindDoc()
	case kindData:
		return locales.FilesKindData()
	case kindArchive:
		return locales.FilesKindArchive()
	}
	return locales.FilesKindOther()
}

// vaultType returns a short human-readable type badge for name (such as "JKS",
// "PEM", "SSH", or the localized kind name).
func vaultType(name string) string {
	e := vaultExt(name)
	if _, known := vaultKindsByExt[e]; known && e != strings.ToLower(strings.TrimPrefix(name, ".")) {
		return strings.ToUpper(e)
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "id_") || lower == "authorized_keys" || lower == "known_hosts" {
		return "SSH"
	}
	if k := vaultKindOf(name); k != kindOther || e == "" {
		return k.name()
	}
	return strings.ToUpper(e)
}

// vaultTile renders the file kind icon inside a softly tinted rounded square.
func vaultTile(c *ui.Context, name string, size float32) ui.Element {
	glyph, col := vaultKindOf(name).look(ryugo.From(c).Colors)
	return ui.Box(c).Width(size).Height(size).Radius(size*0.28).
		Background(col.Alpha(0.14)).Border(1, col.Alpha(0.24)).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, glyph).Width(size * 0.56).Height(size * 0.56).TextColor(col)
	})
}

// vaultTypePill renders a compact uppercase extension/kind badge tinted in its kind color.
func vaultTypePill(c *ui.Context, name string) {
	_, col := vaultKindOf(name).look(ryugo.From(c).Colors)
	ui.Box(c.Key("type-pill:"+name)).Padding(2, 6).Radius(rad(6)).
		Background(col.Alpha(0.12)).Border(1, col.Alpha(0.2)).Shrink(0).Children(func() {
		ui.Text(c, vaultType(name)).FontSize(10.5).FontWeight(650).LetterSpacing(0.4).TextColor(col).NoWrap()
	})
}
