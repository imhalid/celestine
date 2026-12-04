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

// The inspector card of a vault file: a centered modal showing its type badge,
// metadata (folder, note, tags, added date, SHA-256 checksum), one-click copy
// for text/public keys and checksums, and a rich preview (images, syntax/code
// text, or a protected lock veil for private keys and .env secrets).

// vaultPreviewMax bounds how many bytes of a text file are shown in the card preview.
const vaultPreviewMax = 64 << 10

// vaultCard tracks the open inspector dialog and cached preview.
type vaultCard struct {
	open   bool
	id     string
	reveal bool
	prev   vaultPreview
}

// vaultPreview caches the decoded preview for an entry's current modification time.
type vaultPreview struct {
	id     string
	mod    time.Time
	img    ui.ImageSource
	text   string
	sha256 string
	isText bool
	cut    bool // truncated to vaultPreviewMax bytes
	secret bool // hidden behind the reveal button until asked for
}

// openVaultCard opens the inspector card for entry v.
func (a *app) openVaultCard(v VaultEntry) {
	a.vault.card = vaultCard{open: true, id: v.ID}
}

// vaultPreviewOf computes or returns the cached preview for entry v.
func (a *app) vaultPreviewOf(v VaultEntry) *vaultPreview {
	p := &a.vault.card.prev
	if p.id == v.ID && p.mod.Equal(v.Mod) {
		return p
	}
	*p = vaultPreview{id: v.ID, mod: v.Mod, sha256: v.SHA256}
	data, err := a.lib.ReadVaultData(v.ID)
	if err != nil {
		return p
	}
	if p.sha256 == "" {
		p.sha256 = HashOf(data)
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

// vaultSecretWords are substrings inside text files that indicate secret material.
var vaultSecretWords = []string{"private key", "password", "passwd", "passphrase", "secret", "token", "api_key", "apikey", "şifre", "parola"}

// vaultSecret reports whether the preview of name should stay hidden until revealed.
func vaultSecret(name string, kind vaultKind, text string) bool {
	if vaultIsSensitive(name) {
		return true
	}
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

// previewText returns up to vaultPreviewMax bytes of data as valid UTF-8 text.
func previewText(data []byte) (string, bool, bool) {
	cut := len(data) > vaultPreviewMax
	if cut {
		data = data[:vaultPreviewMax]
		for len(data) > 0 && !utf8.RuneStart(data[len(data)-1]) {
			data = data[:len(data)-1]
		}
		if len(data) > 0 {
			data = data[:len(data)-1]
		}
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", false, false
	}
	return string(data), cut, true
}

// shortHash formats a 64-char SHA-256 hex digest into a readable fingerprint.
func shortHash(h string) string {
	if len(h) <= 18 {
		return h
	}
	return h[:10] + "…" + h[len(h)-8:]
}

// vaultCardView renders the file inspector dialog when open.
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

	ryugo.Dialog(c.Key("vault-card"), &cd.open, ryugo.DialogOptions{Title: v.Name, Width: 560, Footer: func() {
		if ryugo.Button(c.Key("card-trash"), msg("moveToTrash"), ryugo.ButtonOptions{Icon: iconTrash, Size: ryugo.Sm, Color: cl.Up}).Clicked() {
			a.trashVaultEntries([]string{v.ID})
		}
		ui.Spacer(c)
		if ryugo.Button(c.Key("card-edit"), locales.FilesEditShort(), ryugo.ButtonOptions{Icon: iconEdit, Size: ryugo.Sm}).Clicked() {
			a.editVaultEntry(v)
		}
		if ryugo.Button(c.Key("card-dl"), locales.FilesDownloadShort(), ryugo.ButtonOptions{Icon: iconDownload, Size: ryugo.Sm, Color: cl.Accent, Variant: ryugo.Solid}).Clicked() {
			a.downloadVaultFile(v)
		}
	}}, func() {
		ui.Column(c).Gap(14).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				vaultTile(c, v.Name, 46)
				ui.Column(c).Gap(4).MinWidth(0).Grow(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						kind := vaultKindOf(v.Name).name()
						ui.Text(c, kind).FontSize(13.5).FontWeight(620).TextColor(t.Text).MaxLines(1)
						vaultTypePill(c, v.Name)
						if vaultIsSensitive(v.Name) {
							ui.Row(c.Key("card-lock")).Gap(3).Padding(2, 6).Radius(rad(6)).
								Background(cl.C3.Alpha(0.12)).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, iconVaultLok).Width(11).Height(11).TextColor(cl.C3)
								ui.Text(c, "0600").Font(a.monoFont()).FontSize(10.5).FontWeight(600).TextColor(cl.C3)
							})
						}
					})
					ui.Text(c, bytesText(v.Size)+"  ·  "+ago(v.Mod, now)).FontSize(12.5).TextColor(t.TextMuted).MaxLines(1)
				})
			})
			ui.Column(c.Key("card-facts")).Gap(0).Radius(rad(10)).Background(cl.Text.Alpha(0.04)).Border(1, cl.Text.Alpha(0.11)).Clip().Children(func() {
				group := v.Group
				if group == "" {
					group = locales.FilesNoGroup()
				}
				a.vaultFact(c, "group", locales.FilesGroupLabel(), false, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconFolder).Width(13.5).Height(13.5).TextColor(t.TextMuted)
						ui.Text(c, group).FontSize(13).MaxLines(1)
					})
				})
				a.vaultFact(c, "note", locales.FilesColNote(), false, func() {
					if v.Note == "" {
						ui.Text(c, "—").FontSize(13).TextColor(t.TextMuted)
					} else {
						ui.Text(c, v.Note).FontSize(13).Wrap().MinWidth(0)
					}
				})
				a.vaultFact(c, "tags", locales.FilesColTags(), false, func() {
					if len(v.Tags) == 0 {
						ui.Text(c, "—").FontSize(13).TextColor(t.TextMuted)
					} else {
						vaultTagPills(c, v.Tags)
					}
				})
				a.vaultFact(c, "added", locales.FilesAddedLabel(), prev.sha256 == "", func() {
					ui.Text(c, ago(v.Added, now)).FontSize(13)
				})
				if prev.sha256 != "" {
					a.vaultFact(c, "sha256", locales.FilesSha256Label(), true, func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, shortHash(prev.sha256)).Font(a.monoFont()).FontSize(12).TextColor(t.TextMuted).MaxLines(1)
							ui.Spacer(c)
							if ryugo.Button(c.Key("copy-sha"), locales.FilesCopyHash(), ryugo.ButtonOptions{Icon: iconCopy, Size: ryugo.Sm}).Clicked() {
								a.copyVaultText(prev.sha256)
							}
						})
					})
				}
			})
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.FilesPreview()).FontSize(12).FontWeight(650).TextColor(t.TextMuted)
				ui.Spacer(c)
				if prev.isText && (!prev.secret || cd.reveal) {
					if ryugo.Button(c.Key("copy-prev-text"), locales.FilesCopyContent(), ryugo.ButtonOptions{Icon: iconCopy, Size: ryugo.Sm}).Clicked() {
						a.copyVaultEntryContent(v)
					}
				}
			})
			a.vaultPreviewView(c, prev)
		})
	}).MaxHeightPercent(100)
}

// vaultFact renders one row in the inspector metadata list.
func (a *app) vaultFact(c *ui.Context, key, label string, last bool, value func()) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	line := ui.Row(c.Key("fact:"+key)).Gap(12).Padding(9, 12).AlignItems(ui.Center)
	if !last {
		line.BorderWidth(0, 0, 1, 0).BorderColor(cl.Text.Alpha(0.08))
	}
	line.Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(t.TextMuted).Width(92).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(value)
	})
}

// vaultPreviewView renders the image, protected secret veil, selectable text, or binary fallback.
func (a *app) vaultPreviewView(c *ui.Context, p *vaultPreview) {
	t := c.Theme()
	cl := ryugo.From(c).Colors
	well := ui.Column(c.Key("card-preview")).Radius(rad(10)).Background(cl.Text.Alpha(0.04)).Border(1, cl.Text.Alpha(0.11)).Clip()
	cd := &a.vault.card
	well.Children(func() {
		switch {
		case p.img != nil:
			ui.Image(c.Key("prev-img"), p.img).FillWidth().Height(280).Fit(ui.Contain)
		case p.isText && p.secret && !cd.reveal:
			ui.Column(c).Gap(10).Padding(24, 18).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(44, 44).Radius(12).Background(cl.C3.Alpha(0.14)).Border(1, cl.C3.Alpha(0.24)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, iconVaultLok).Width(20).Height(20).TextColor(cl.C3)
				})
				ui.Text(c, locales.FilesSecretHidden()).FontSize(12.5).TextColor(t.TextMuted).Wrap().TextAlign(ui.Center)
				if ryugo.Button(c.Key("prev-show"), locales.FilesShow(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.C3, Variant: ryugo.Soft}).Clicked() {
					cd.reveal = true
				}
			})
		case p.isText:
			ui.Column(c).Gap(8).Padding(10, 12).Children(func() {
				if p.secret {
					ui.Row(c).Children(func() {
						ui.Spacer(c)
						if ryugo.Button(c.Key("prev-hide"), locales.FilesHide(), ryugo.ButtonOptions{Size: ryugo.Sm, Color: cl.C3, Variant: ryugo.Soft}).Clicked() {
							cd.reveal = false
						}
					})
				}
				ui.Scroll(c.Key("prev-text")).MaxHeight(280).Children(func() {
					ui.Text(c, p.text).Font(a.monoFont()).FontSize(12).LineHeight(1.55).TextColor(t.Text).Wrap().Selectable()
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

// copyVaultText copies s to the clipboard and shows a confirmation toast.
func (a *app) copyVaultText(s string) {
	a.copyText(s)
	a.say(toastOK, locales.FilesCopied())
}

// copyVaultEntryContent reads entry v's full UTF-8 bytes and copies them to the clipboard.
func (a *app) copyVaultEntryContent(v VaultEntry) {
	data, err := a.lib.ReadVaultData(v.ID)
	if err != nil {
		a.fail(err)
		return
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return
	}
	a.copyVaultText(string(data))
}
