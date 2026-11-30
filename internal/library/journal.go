package library

import (
	"path/filepath"
	"slices"
	"strings"
)

// JournalViews are the views a journal starts with: its calendar first, then its days as a list and a table.
func JournalViews() []View {
	return []View{
		{ID: "calendar", Label: "Calendar", Type: "calendar", Sort: "created", DateField: "created"},
		{ID: "list", Label: "List", Type: "list", Sort: "created", Desc: true},
		{ID: "table", Label: "Table", Type: "table", Sort: "created", Desc: true},
	}
}

// TidyJournals leaves the library one journal after a pass of sync (#684). A device makes its journal when its
// library opens, before the first pass brings the account's, which may be in another folder (an older one is
// `gunluk`): the empty journals beside the one kept go to the trash. The one kept is the one with the most pages,
// and between as many the one whose folder comes first, so that every device of the account, holding the same
// files after a complete pass, keeps the same one and trashes the same others. A journal with pages is never
// trashed. The one kept, when it has only the calendar of a journal made before List and Table, is given them.
// It says what it trashed.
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
	var trashed []*TrashItem
	for _, c := range journals {
		if c == keep || len(c.All()) > 0 {
			continue
		}
		c.Journal = false // the trash does not take a journal
		item, err := l.TrashCollection(c)
		if err != nil {
			c.Journal = true
			return trashed, err
		}
		trashed = append(trashed, item)
	}
	if len(keep.Views) == 1 && keep.Views[0].Type == "calendar" {
		keep.Views = append(keep.Views, JournalViews()[1:]...)
		if err := keep.Save(); err != nil {
			return trashed, err
		}
	}
	return trashed, nil
}
