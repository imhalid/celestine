package library

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// JournalViews returns the single unified calendar view for the journal.
func JournalViews() []View {
	return []View{
		{ID: "calendar", Label: "Calendar", Type: "calendar", Sort: "created", DateField: "created"},
	}
}

// journalPageDay returns the YYYY-MM-DD date key for a journal day page.
func journalPageDay(p *Page) string {
	if d := strings.TrimSpace(p.Props["celestine:day"]); len(d) == 10 {
		if _, err := time.Parse("2006-01-02", d); err == nil {
			return d
		}
	}
	base := filepath.Base(p.Dir)
	if len(base) >= 10 {
		if _, err := time.Parse("2006-01-02", base[:10]); err == nil {
			return base[:10]
		}
	}
	if !p.Created.IsZero() {
		return p.Created.Local().Format("2006-01-02")
	}
	return base
}

// isEmptyJournalPage reports whether p is an untouched auto-created day page with no body text,
// no cover image, no user properties, no sub-pages, and no extra attachment files.
func isEmptyJournalPage(p *Page) bool {
	if len(p.Children) > 0 || p.ImageCover() {
		return false
	}
	for k, v := range p.Props {
		if k == "celestine:day" || strings.TrimSpace(v) == "" {
			continue
		}
		return false
	}
	ents, err := p.FS().ReadDir(p.Dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() || e.Name() != PageFileName {
			return false
		}
	}
	body, err := p.Body()
	if err != nil {
		return false
	}
	return isEmptyPageBody(body)
}

func isEmptyPageBody(body string) bool {
	s := strings.TrimSpace(body)
	if s == "" || s == "[]" {
		return true
	}
	var blocks []struct {
		R []struct {
			T string `json:"t"`
		} `json:"r"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal([]byte(s), &blocks); err != nil {
		return false
	}
	for _, b := range blocks {
		if b.Kind != "" {
			return false
		}
		for _, r := range b.R {
			if strings.TrimSpace(r.T) != "" {
				return false
			}
		}
	}
	return true
}

// TidyJournals leaves the library one journal after a pass of sync (#684). A device makes its journal when its
// library opens, before the first pass brings the account's, which may be in another folder (an older one is
// `gunluk`): any extra journal's pages (with their covers, attachments, and sub-pages) are merged into the kept
// journal — skipping redundant empty day pages — and the now-empty extra journal goes to the trash. The one kept
// is the one with the most pages, and between as many the one whose folder comes first, so that every device of
// the account, holding the same files after a complete pass, makes the same choice.
func (l *Library) TidyJournals() ([]*TrashItem, error) {
	var journals []*Collection
	for _, c := range l.Collections {
		if c.Journal {
			journals = append(journals, c)
		}
	}
	if len(journals) == 0 {
		return nil, nil
	}
	keep := slices.MinFunc(journals, func(a, b *Collection) int {
		if n, m := len(a.All()), len(b.All()); n != m {
			return m - n
		}
		return strings.Compare(filepath.Base(a.Dir), filepath.Base(b.Dir))
	})
	byDay := map[string]*Page{}
	for _, p := range keep.Pages {
		day := journalPageDay(p)
		if existing := byDay[day]; existing == nil || (isEmptyJournalPage(existing) && !isEmptyJournalPage(p)) {
			byDay[day] = p
		}
	}
	moved := false
	var trashed []*TrashItem
	for _, c := range journals {
		if c == keep {
			continue
		}
		for _, p := range slices.Clone(c.Pages) {
			day := journalPageDay(p)
			existing := byDay[day]
			if existing != nil && isEmptyJournalPage(p) {
				if err := l.FS.RemoveAll(p.Dir); err != nil {
					return trashed, err
				}
				if idx := slices.Index(c.Pages, p); idx >= 0 {
					c.Pages = slices.Delete(c.Pages, idx, idx+1)
				}
				moved = true
				continue
			}
			dst, err := UniqueDir(l.FS, keep.Dir, filepath.Base(p.Dir))
			if err == nil {
				l.FS.Remove(dst)
				err = l.FS.Rename(p.Dir, dst)
			}
			if err != nil {
				return trashed, err
			}
			p.relocate(p.Dir, dst)
			p.Parent = nil
			p.setColl(keep)
			if idx := slices.Index(c.Pages, p); idx >= 0 {
				c.Pages = slices.Delete(c.Pages, idx, idx+1)
			}
			keep.Pages = append(keep.Pages, p)
			moved = true
			if existing != nil && isEmptyJournalPage(existing) && !isEmptyJournalPage(p) {
				if err := l.FS.RemoveAll(existing.Dir); err == nil {
					if idx := slices.Index(keep.Pages, existing); idx >= 0 {
						keep.Pages = slices.Delete(keep.Pages, idx, idx+1)
					}
					byDay[day] = p
				}
			} else if existing == nil {
				byDay[day] = p
			}
		}
		c.Journal = false // the trash does not take a journal
		item, err := l.TrashCollection(c)
		if err != nil {
			c.Journal = true
			return trashed, err
		}
		trashed = append(trashed, item)
	}
	if moved {
		PagesChanged()
	}
	if len(keep.Views) != 1 || keep.Views[0].Type != "calendar" {
		keep.Views, keep.ActiveView = JournalViews(), "calendar"
		if err := keep.Save(); err != nil {
			return trashed, err
		}
	}
	return trashed, nil
}
