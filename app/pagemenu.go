package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/locales"
)

// The page's "…" menu, at the top right of the window while a page is open:
// what is done with the page as a whole.

var iconMore = solidIcon(`<circle cx="5.2" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="18.8" cy="12" r="2"/>`)
var iconExport = icon(`<path d="M12 4.5v10M8 8.5l4-4 4 4"/><path d="M5 14.5v3a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-3"/>`)

// pageButtons are the side panel's button and the page menu's "…", at the
// right end of the status bar while a page is open.
func (a *app) pageButtons(c *ui.Context) {
	pn := a.pane()
	if pn.page == nil || a.noPage() {
		return
	}
	ui.Row(c.Key("page-buttons")).Gap(2).Children(func() {
		if !phone && a.barButton(c, iconPanel, locales.CommonSidePanel()+" (⇧⌘\\)") { // a phone has no side panel
			a.togglePanel()
		}
		if a.barButton(c, iconMore, locales.PageMenu()) {
			ww, wh := c.Size()
			a.showContext(ww-24, wh-34, a.pageMenu(pn.page, false)) // opens upward, from the bar
		}
	})
}

// openPageMenu opens the open page's menu from the keyboard (⇧⌘.).
func (a *app) openPageMenu() {
	pn := a.pane()
	if pn.page == nil || a.noPage() {
		return
	}
	x, y := a.winW-24, a.winH-34
	if x <= 0 || y <= 0 {
		x, y = 240, 200
	}
	a.showContext(x, y, a.pageMenu(pn.page, false))
}

// copyText puts text on the clipboard.
func (a *app) copyText(s string) {
	if a.clipText != nil {
		a.clipText(s)
		return
	}
	mygo.Clipboard.WriteText(s)
}

// copySecret puts a secret on the clipboard as a concealed item so clipboard
// managers and cross-device clipboards keep it out of history. It never
// falls back to un-concealed clipboard writes on failure.
func (a *app) copySecret(s string) bool {
	opts := mygo.ClipboardOptions{Concealed: true}
	if a.clipWrite != nil {
		if err := a.clipWrite(s, opts); err != nil {
			a.say(toastErr, locales.CommonDidntWork(err.Error()))
			return false
		}
		return true
	}
	if a.clipText != nil {
		a.clipText(s)
		return true
	}
	if err := mygo.Clipboard.Write(transfer.TextData(s), opts); err != nil {
		a.say(toastErr, locales.CommonDidntWork(err.Error()))
		return false
	}
	return true
}

// secretCopyButton is a copy button (xmbCopyButton) writing text as a concealed clipboard item.
func (a *app) secretCopyButton(c *ui.Context, key, text, label string) ui.Element {
	return xmbCopyButton(c.Key(key), label, func() bool { return a.copySecret(text) })
}

// currentMarkdown is page p's Markdown as it is in the editor now, its
// front matter left out.
func (a *app) currentMarkdown(p *Page) string {
	if pn := a.pane(); p == pn.page && pn.doc != nil {
		a.flush()
	}
	body, _ := p.Text()
	return body
}

// duplicatePage makes a copy of p, its sub-pages and pictures with it, right
// after it, and opens it.
func (a *app) duplicatePage(p *Page) {
	if p == a.pane().page {
		a.flush()
	}
	fsys := p.FS()
	container := filepath.Dir(p.Dir)
	dir, err := UniqueDir(fsys, container, filepath.Base(p.Dir)+"-kopya")
	if err == nil {
		err = CopyTree(fsys, p.Dir, fsys, dir)
	}
	if err != nil {
		a.fail(err)
		return
	}
	cp := &Page{Title: locales.PageCopyTitle(p.Title), Created: a.clock().Truncate(1e9), Dir: dir, Coll: p.Coll, Parent: p.Parent, Props: map[string]string{}}
	for k, v := range p.Props {
		cp.Props[k] = v
	}
	body, _ := cp.Body() // the copy's, as it came
	cp.Children = ReadPages(dir, p.Coll, cp)
	for _, ch := range cp.Children {
		ch.Parent = cp
	}
	reissueCopyIDs(cp.Children)
	siblings := &p.Coll.Pages
	if p.Parent != nil {
		siblings = &p.Parent.Children
	}
	at := 0
	for i, q := range *siblings {
		if q == p {
			at = i + 1
		}
	}
	*siblings = append((*siblings)[:at], append([]*Page{cp}, (*siblings)[at:]...)...)
	if err := cp.Save(body); err != nil {
		a.fail(err)
	}
	if err := Renumber(*siblings); err != nil {
		a.fail(err)
	}
	a.open(cp)
}

func reissueCopyIDs(ps []*Page) {
	for _, ch := range ps {
		ch.ID = ""
		if body, err := ch.Body(); err == nil {
			_ = ch.Save(body)
		}
		reissueCopyIDs(ch.Children)
	}
}

// exportPage writes the page as a Markdown file where a dialog says, its
// pictures beside it, which its lines name by their files.
func (a *app) exportPage(p *Page) {
	md := a.currentMarkdown(p)
	title := p.Title
	go func() {
		defer a.guard()
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       locales.CommonExport(),
			DefaultPath: safeFile(title) + ".md",
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
		})
		if err != nil || path == "" {
			return
		}
		a.do(func() error {
			a.finishExport(p, md, path)
			return nil
		})
	}()
}

// finishExport writes the export or asks first if attachments in the target folder would be overwritten (#185).
func (a *app) finishExport(p *Page, md, path string) {
	write := func(overwrite bool) {
		if err := a.writeExportMode(p, md, path, overwrite); err != nil {
			a.say(toastErr, locales.CommonDidntWork(err.Error()))
		} else {
			a.say(toastOK, locales.CommonSavedTo(path))
		}
	}
	if conflicts := exportCollisions(p, md, path); len(conflicts) > 0 {
		a.askChoice(
			locales.PageExportOverwriteTitle(),
			locales.PageExportOverwriteBody(strings.Join(conflicts, ", ")),
			locales.PageExportSkipExisting(),
			func() { write(false) },
			locales.PageExportOverwriteAction(),
			func() { write(true) },
		)
		return
	}
	write(false)
}

// exportAttachmentNames returns the attachment filenames in p's folder that md references.
func exportAttachmentNames(p *Page, md string) []string {
	entries, _ := p.FS().ReadDir(p.Dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() || e.Name() == PageFileName || !strings.Contains(md, e.Name()) {
			continue
		}
		out = append(out, e.Name())
	}
	return out
}

// exportCollisions returns the filenames of p's attachments referenced by md that already exist next to path.
func exportCollisions(p *Page, md, path string) []string {
	dir := filepath.Dir(path)
	var out []string
	for _, name := range exportAttachmentNames(p, md) {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			out = append(out, name)
		}
	}
	return out
}

// writeExport writes md to path and the pictures of p beside it without overwriting existing attachments.
func (a *app) writeExport(p *Page, md, path string) error {
	return a.writeExportMode(p, md, path, false)
}

// writeExportMode writes md to path and p's referenced attachments beside it, overwriting collisions when overwrite is true.
func (a *app) writeExportMode(p *Page, md, path string, overwrite bool) error {
	if err := os.WriteFile(path, []byte(md), 0o644); err != nil {
		return err
	}
	for _, name := range exportAttachmentNames(p, md) {
		data, err := p.FS().ReadFile(filepath.Join(p.Dir, name))
		if err != nil {
			return err
		}
		to := filepath.Join(filepath.Dir(path), name)
		if !overwrite {
			if _, err := os.Stat(to); err == nil {
				continue
			}
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// safeFile is a title as a file name.
func safeFile(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return "common_pages"
	}
	return s
}

// barButton is a small icon button for the status bar, as tall as its text.
func (a *app) barButton(c *ui.Context, glyph *ui.SVG, label string) bool {
	label = msg(label) // its tip, in the window's language
	t := c.Theme()
	// a button the keys reach and press as the pointer does, lit as glass (#698)
	b := ui.ButtonBase(c).Width(22).Height(18).Radius(rad(5)).AlignItems(ui.Center).Justify(ui.Center).Label(label).Cursor(ui.CursorPointer).FocusRing(false)
	xmbTip(c, b, label)
	if b.Hovered() || xmbShowsFocus(c, b) {
		b.Background(ui.RGBA(255, 255, 255, 0.12))
	}
	b.Children(func() { ui.Icon(c, glyph).Width(15).Height(15).TextColor(t.TextMuted) })
	return b.Clicked()
}
