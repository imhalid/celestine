package main

import (
	"bytes"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
	ryugo "github.com/imhalid/ryu-go"
)

// The info card of a file of the vault (#674): a dialog in the window's middle with the file's kind, its buttons
// (download, edit, move to the trash), what is known of it, and a preview where one can be made: a picture drawn,
// text (a script, a configuration, a public key) in the code's typeface. A private key, or an .env file, is text
// that stays hidden until it is asked for.

// vaultPreviewMax is how much of a text file the card shows.
const vaultPreviewMax = 64 << 10

// vaultCard is the info card: the file it is of, whether its secret text is shown, and its preview as last made.
type vaultCard struct {
	open   bool
	id     string
	reveal bool
	prev   vaultPreview
}

// vaultPreview is what the card shows of a file: a picture, text, or nothing, made once for the file as it was
// written (id and mod).
type vaultPreview struct {
	id     string
	mod    time.Time
	img    ui.ImageSource
	text   string
	isText bool
	cut    bool // the text is the file's first vaultPreviewMax bytes
	secret bool // the text stays hidden until it is asked for
}

// openVaultCard opens the info card of the file v.
func (a *app) openVaultCard(v VaultEntry) {
	a.vault.card = vaultCard{open: true, id: v.ID}
}

// vaultPreviewOf makes the card's preview of v, unless it has it already.
func (a *app) vaultPreviewOf(v VaultEntry) *vaultPreview {
	p := &a.vault.card.prev
	if p.id == v.ID && p.mod.Equal(v.Mod) {
		return p
	}
	*p = vaultPreview{id: v.ID, mod: v.Mod}
	data, err := a.lib.ReadVaultData(v.ID)
	if err != nil {
		return p
	}
	kind := vaultKindOf(v.Name)
	if kind == kindImage && vaultExt(v.Name) != "svg" {
		if src, err := decodePicture(v.Name, data); err == nil {
			p.img = src
			return p
		}
	}
	text, cut, ok := previewText(data)
	if !ok {
		return p
	}
	p.text, p.cut, p.isText = text, cut, true
	p.secret = vaultSecret(v.Name, kind, text)
	return p
}

// vaultSecretWords are words that, in a text file, say it holds a secret: a password, a token, a private key.
var vaultSecretWords = []string{"private key", "password", "passwd", "passphrase", "secret", "token", "api_key", "apikey", "şifre", "parola"}

// vaultSecret is whether the card hides the text of the file name, of kind, until it is asked for: a key that is
// not a public one, an .env file, or text that speaks of a secret.
func vaultSecret(name string, kind vaultKind, text string) bool {
	lower := strings.ToLower(name)
	if kind == kindKey && !strings.HasSuffix(lower, ".pub") || strings.HasPrefix(lower, ".env") {
		return true
	}
	text = strings.ToLower(text)
	for _, w := range vaultSecretWords {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// previewText is data as text to show, up to vaultPreviewMax bytes (cut at a letter's start), and whether it is
// text at all: valid UTF-8 with no NUL in it.
func previewText(data []byte) (string, bool, bool) {
	cut := len(data) > vaultPreviewMax
	if cut {
		data = data[:vaultPreviewMax]
		for len(data) > 0 && !utf8.RuneStart(data[len(data)-1]) {
			data = data[:len(data)-1]
		}
		if len(data) > 0 { // the last letter, which may be cut
			data = data[:len(data)-1]
		}
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", false, false
	}
	return string(data), cut, true
}

// vaultCardView is the card, while it is open.
func (a *app) vaultCardView(c *ui.Context) {
	cd := &a.vault.card
	if !cd.open {
		return
	}
	v, ok := a.vaultEntry(cd.id)
	if !ok {
		*cd = vaultCard{}
		return
	}
	t := c.Theme()
	cl := ryugo.From(c).Colors
	now := a.clock()
	prev := a.vaultPreviewOf(v)
	// a dialog in the window's middle: the dialogs it opens (edit, move) are built after it, and stack over it
	// no taller than the window: in a short one, its body scrolls between its title and its buttons
	ryugo.Dialog(c.Key("vault-card"), &cd.open, ryugo.DialogOptions{Title: v.Name, Width: 520, Footer: func() {
		if ryugo.Button(c.Key("card-trash"), msg("moveToTrash"), ryugo.ButtonOptions{Icon: iconTrash, Size: ryugo.Sm, Color: cl.Up}).Clicked() {
			a.trashVaultEntries([]string{v.ID})
		}
		ui.Spacer(c)
		if ryugo.Button(c.Key("card-edit"), locales.FilesEditShort(), ryugo.ButtonOptions{Icon: iconEdit, Size: ryugo.Sm, Color: cl.Accent}).Clicked() {
			a.editVaultEntry(v)
		}
		if ryugo.Button(c.Key("card-dl"), locales.FilesDownloadShort(), ryugo.ButtonOptions{Icon: iconDownload, Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Clicked() {
			a.downloadVaultFile(v)
		}
	}}, func() {
		ui.Column(c).Gap(14).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				vaultTile(c, v.Name, 44)
				ui.Column(c).Gap(2).MinWidth(0).Grow(1).Children(func() {
					kind := vaultKindOf(v.Name).name()
					if typ := vaultType(v.Name); typ != kind { // "Key · JKS", but "Key" alone for a file of no extension
						kind += "  ·  " + typ
					}
					ui.Text(c, kind).FontSize(13).FontWeight(600).TextColor(t.Text).MaxLines(1)
					ui.Text(c, bytesText(v.Size)+"  ·  "+ago(v.Mod, now)).FontSize(12.5).TextColor(t.TextMuted).MaxLines(1)
				})
			})
			ui.Column(c.Key("card-facts")).Gap(0).Radius(rad(10)).Background(t.SurfaceHover).Border(1, t.Border.Alpha(0.6)).Clip().Children(func() {
				group := v.Group
				if group == "" {
					group = locales.FilesNoGroup()
				}
				a.vaultFact(c, "group", locales.FilesGroupLabel(), func() { ui.Text(c, group).FontSize(13).MaxLines(1) })
				a.vaultFact(c, "note", locales.FilesColNote(), func() {
					if v.Note == "" {
						ui.Text(c, "—").FontSize(13).TextColor(t.TextMuted)
					} else {
						ui.Text(c, v.Note).FontSize(13).Wrap().MinWidth(0)
					}
				})
				a.vaultFact(c, "tags", locales.FilesColTags(), func() {
					if len(v.Tags) == 0 {
						ui.Text(c, "—").FontSize(13).TextColor(t.TextMuted)
					} else {
						vaultTagPills(c, v.Tags)
					}
				})
				a.vaultFact(c, "added", locales.FilesAddedLabel(), func() { ui.Text(c, ago(v.Added, now)).FontSize(13) })
			})
			ui.Text(c, locales.FilesPreview()).FontSize(12).FontWeight(650).TextColor(t.TextMuted)
			a.vaultPreviewView(c, prev)
		})
	}).MaxHeightPercent(100)
}

// vaultFact is a line of the card's facts: its label, and its value as value builds it.
func (a *app) vaultFact(c *ui.Context, key, label string, value func()) {
	t := c.Theme()
	line := ui.Row(c.Key("fact:"+key)).Gap(12).Padding(9, 12).AlignItems(ui.Start)
	if key != "added" { // the last line: the box's border is under it
		line.BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.7))
	}
	line.Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(t.TextMuted).Width(96).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Children(value)
	})
}

// vaultPreviewView is the card's preview: the picture, the text (a secret behind a button that shows it), or a word
// that there is none.
func (a *app) vaultPreviewView(c *ui.Context, p *vaultPreview) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	well := ui.Column(c.Key("card-preview")).Radius(rad(10)).Background(t.SurfaceHover).Border(1, t.Border.Alpha(0.6)).Clip()
	cd := &a.vault.card
	well.Children(func() {
		switch {
		case p.img != nil:
			ui.Image(c.Key("prev-img"), p.img).FillWidth().Height(300).Fit(ui.Contain)
		case p.isText && p.secret && !cd.reveal:
			ui.Column(c).Gap(10).Padding(22, 16).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconKeyFile).Width(26).Height(26).TextColor(cl.C3)
				ui.Text(c, locales.FilesSecretHidden()).FontSize(12.5).TextColor(t.TextMuted).Wrap().TextAlign(ui.Center)
				if ryugo.Button(c.Key("prev-show"), locales.FilesShow(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.C3}).Clicked() {
					cd.reveal = true
				}
			})
		case p.isText:
			ui.Column(c).Gap(8).Padding(10, 12).Children(func() {
				if p.secret {
					ui.Row(c).Children(func() {
						ui.Spacer(c)
						if ryugo.Button(c.Key("prev-hide"), locales.FilesHide(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.C3}).Clicked() {
							cd.reveal = false
						}
					})
				}
				ui.Scroll(c.Key("prev-text")).MaxHeight(300).Children(func() {
					ui.Text(c, p.text).Font(a.monoFont()).FontSize(12).LineHeight(1.5).TextColor(t.Text).Wrap().Selectable()
				})
				if p.cut {
					ui.Text(c, locales.FilesPreviewCut(bytesText(vaultPreviewMax))).FontSize(11.5).TextColor(t.TextMuted)
				}
			})
		default:
			ui.Column(c).Gap(8).Padding(24, 16).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconFile).Width(24).Height(24).TextColor(t.TextMuted)
				ui.Text(c, locales.FilesNoPreview()).FontSize(12.5).TextColor(t.TextMuted)
			})
		}
	})
}
