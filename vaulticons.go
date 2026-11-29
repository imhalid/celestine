package main

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// A file of the vault is shown by its kind, read from its name: a key, a script, a configuration, a picture, a
// document, data, an archive, or a file of another kind. Each kind has its glyph and its color of the palette, on a
// tile tinted with it, so that a table of them is read at a glance (#674).

// vaultKind is the kind of a file of the vault.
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

// vaultKindsByExt are the kinds by extension, without its dot, lowercase.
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

// vaultExt is the extension of name, without its dot, lowercase: "" for none, and for a name that is all
// extension (".env" is "env").
func vaultExt(name string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
}

// vaultKindOf is the kind of the file name.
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

var (
	iconKeyFile = icon(`<circle cx="8" cy="15" r="4"/><path d="m11 12 8.5-8.5M16 7l2.5 2.5M14 9l2 2"/>`)
	iconConsole = icon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="m7.5 9.5 3 2.5-3 2.5M12.5 15h4"/>`)
	iconBraces  = icon(`<path d="M9 4.5H8a2 2 0 0 0-2 2v3a2.5 2.5 0 0 1-2 2.5 2.5 2.5 0 0 1 2 2.5v3a2 2 0 0 0 2 2h1M15 4.5h1a2 2 0 0 1 2 2v3a2.5 2.5 0 0 0 2 2.5 2.5 2.5 0 0 0-2 2.5v3a2 2 0 0 1-2 2h-1"/>`)
	iconArchive = icon(`<rect x="3.5" y="4.5" width="17" height="4.5" rx="1.5"/><path d="M5 9v9a1.5 1.5 0 0 0 1.5 1.5h11A1.5 1.5 0 0 0 19 18V9M10 13h4"/>`)
)

// look is the kind's glyph and color, of the palette cl.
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

// name is the kind in a word, as the info card says it.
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

// vaultType is what the table's Type column says of the file name: an extension of a kind known, else its kind as
// its name gives it (".env.production" is a configuration), else an extension of no kind known, else "File".
func vaultType(name string) string {
	e := vaultExt(name)
	if _, known := vaultKindsByExt[e]; known && e != strings.ToLower(strings.TrimPrefix(name, ".")) {
		return strings.ToUpper(e)
	}
	if k := vaultKindOf(name); k != kindOther || e == "" {
		return k.name()
	}
	return strings.ToUpper(e)
}

// vaultTile is the file name's kind as a tile size wide: its glyph in its color, on the color's tint.
func vaultTile(c *ui.Context, name string, size float32) ui.Element {
	glyph, col := vaultKindOf(name).look(ryugo.From(c).Colors)
	return ui.Box(c).Width(size).Height(size).Radius(size * 0.28).Background(col.Alpha(0.16)).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, glyph).Width(size * 0.62).Height(size * 0.62).TextColor(col)
	})
}
