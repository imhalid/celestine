package library

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// A page changed on two devices between syncs is merged, when it can be, instead of being kept twice: the page as
// it was at the last sync (its base) is compared with each side, block by block, and what changed on one side
// only is taken from that side. Blocks added at the same place on both are both kept, ours first. A block changed
// on both sides, or changed on one and deleted on the other, is a conflict, and the page is kept twice as before.
// The meta is merged the same way, key by key.

// maxMergeCells bounds the work of comparing two pages, block by block (the product of their lengths): a page past it
// is not merged, and a conflict keeps it twice.
const maxMergeCells = 4_000_000

// MergePage merges the page files mine and theirs, both changed from base; ok is false when they changed the same
// thing, or one of them is not a page file.
func MergePage(base, mine, theirs []byte) (merged []byte, ok bool) {
	var metas [3]map[string]string
	var bodies [3][]string
	for i, src := range [][]byte{base, mine, theirs} {
		meta, body, err := SplitPageChecked(src)
		if err != nil {
			return nil, false
		}
		var blocks []json.RawMessage
		if err := json.Unmarshal([]byte(body), &blocks); err != nil {
			return nil, false
		}
		for _, b := range blocks {
			var c bytes.Buffer
			if json.Compact(&c, b) != nil {
				return nil, false
			}
			bodies[i] = append(bodies[i], c.String())
		}
		metas[i] = meta
	}
	meta, ok := mergeMeta(metas[0], metas[1], metas[2])
	if !ok {
		return nil, false
	}
	blocks, ok := merge3(bodies[0], bodies[1], bodies[2])
	if !ok {
		return nil, false
	}
	return JoinPage(meta, "["+strings.Join(blocks, ",")+"]"), true
}

// mergeMeta merges the meta key by key. System/auto-managed metadata (timestamps, IDs, ordering)
// resolves deterministically instead of causing whole-page conflict copies when the body merges cleanly.
func mergeMeta(base, mine, theirs map[string]string) (map[string]string, bool) {
	out := map[string]string{}
	keys := map[string]bool{}
	for _, m := range []map[string]string{base, mine, theirs} {
		for k := range m {
			keys[k] = true
		}
	}
	for k := range keys {
		o, oin := base[k]
		a, ain := mine[k]
		b, bin := theirs[k]
		switch {
		case a == o && ain == oin:
			a, ain = b, bin
		case b == o && bin == oin, a == b && ain == bin:
		default:
			resolved, ok := resolveAutoMeta(k, a, ain, b, bin)
			if !ok {
				return nil, false
			}
			a, ain = resolved, resolved != ""
		}
		if ain {
			out[k] = a
		}
	}
	return out, true
}

// resolveAutoMeta resolves both-side changes for system-managed page metadata without triggering a conflict.
func resolveAutoMeta(k, a string, ain bool, b string, bin bool) (string, bool) {
	switch k {
	case "updated":
		return pickTimestamp(a, b, true), true
	case "created":
		return pickTimestamp(a, b, false), true
	case "id", "order", "manualrank", "rank", "celestine:day":
		if bin && b != "" {
			return b, true
		}
		if ain && a != "" {
			return a, true
		}
		return "", true
	default:
		return "", false
	}
}

func pickTimestamp(a, b string, latest bool) string {
	ta, ea := time.Parse(time.RFC3339Nano, a)
	tb, eb := time.Parse(time.RFC3339Nano, b)
	switch {
	case ea == nil && eb == nil:
		if latest {
			if ta.After(tb) {
				return a
			}
			return b
		}
		if ta.Before(tb) {
			return a
		}
		return b
	case eb == nil:
		return b
	case ea == nil:
		return a
	default:
		if b != "" {
			return b
		}
		return a
	}
}

// MergePageNoBase resolves two page files when no common sync base exists (e.g. first sync on a reconnected
// device) if they represent the same content or an untouched stock Welcome page.
func MergePageNoBase(name string, mine, theirs []byte) ([]byte, bool) {
	mMeta, mBody, err1 := SplitPageChecked(mine)
	tMeta, tBody, err2 := SplitPageChecked(theirs)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	if strings.EqualFold(name, "notes/welcome/"+PageFileName) && isStockWelcome(mMeta, mBody) {
		return theirs, true
	}
	var mRaw, tRaw []json.RawMessage
	if json.Unmarshal([]byte(mBody), &mRaw) != nil || json.Unmarshal([]byte(tBody), &tRaw) != nil {
		return nil, false
	}
	if len(mRaw) != len(tRaw) || mMeta["title"] != tMeta["title"] {
		return nil, false
	}
	for i := range mRaw {
		if compactJSON(mRaw[i]) != compactJSON(tRaw[i]) {
			return nil, false
		}
	}
	// Identical body and title: take theirs, preserving any non-empty properties only present in mine.
	changed := false
	merged := map[string]string{}
	for k, v := range tMeta {
		merged[k] = v
	}
	for k, v := range mMeta {
		if v == "" {
			continue
		}
		if cur, ok := merged[k]; !ok || cur == "" {
			if k != "id" && k != "order" && k != "manualrank" && k != "rank" {
				merged[k] = v
				changed = true
			}
		}
	}
	if !changed {
		return theirs, true
	}
	return JoinPage(merged, tBody), true
}

// isStockWelcome reports whether a page is the default seeded Welcome page (in English or Turkish).
func isStockWelcome(meta map[string]string, body string) bool {
	title := strings.TrimSpace(meta["title"])
	if !strings.EqualFold(title, "Welcome") && !strings.EqualFold(title, "Hoş geldin") {
		return false
	}
	return strings.Contains(body, "don't see Markdown's marks") || strings.Contains(body, "Markdown işaretlerini görmezsin")
}

// MergeCollection merges two collection.json files (3-way when base is provided, or field-wise preferring
// theirs while keeping unique custom properties from mine when base is nil) so collection metadata never
// spawns useless "collection (çakışma ...).json" files.
func MergeCollection(base, mine, theirs []byte) ([]byte, bool) {
	var mObj, tObj map[string]json.RawMessage
	if json.Unmarshal(mine, &mObj) != nil || json.Unmarshal(theirs, &tObj) != nil || mObj == nil || tObj == nil {
		return nil, false
	}
	var bObj map[string]json.RawMessage
	hasBase := len(base) > 0 && json.Unmarshal(base, &bObj) == nil && bObj != nil

	out := map[string]json.RawMessage{}
	keys := map[string]bool{}
	for k := range mObj {
		keys[k] = true
	}
	for k := range tObj {
		keys[k] = true
	}
	if hasBase {
		for k := range bObj {
			keys[k] = true
		}
	}

	for k := range keys {
		if k == "properties" {
			var bp, mp, tp []Property
			if hasBase {
				_ = json.Unmarshal(bObj[k], &bp)
			}
			_ = json.Unmarshal(mObj[k], &mp)
			_ = json.Unmarshal(tObj[k], &tp)
			merged := mergeProperties(bp, mp, tp, hasBase)
			if len(merged) > 0 {
				if raw, err := json.Marshal(merged); err == nil {
					out[k] = raw
				}
			}
			continue
		}
		mv, min := mObj[k]
		tv, tin := tObj[k]
		if hasBase {
			bv, bin := bObj[k]
			mSame := min == bin && (!min || compactJSON(mv) == compactJSON(bv))
			tSame := tin == bin && (!tin || compactJSON(tv) == compactJSON(bv))
			switch {
			case mSame:
				if tin {
					out[k] = tv
				}
			case tSame:
				if min {
					out[k] = mv
				}
			default:
				// Both sides changed this field: prefer theirs deterministically.
				if tin {
					out[k] = tv
				} else if min {
					out[k] = mv
				}
			}
		} else {
			if tin {
				out[k] = tv
			} else if min {
				out[k] = mv
			}
		}
	}

	if jsonMapEqual(out, tObj) {
		return theirs, true
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, false
	}
	return b, true
}

func mergeProperties(base, mine, theirs []Property, hasBase bool) []Property {
	bBy := map[string]Property{}
	for _, p := range base {
		bBy[p.ID] = p
	}
	mBy := map[string]Property{}
	for _, p := range mine {
		mBy[p.ID] = p
	}
	tBy := map[string]Property{}
	for _, p := range theirs {
		tBy[p.ID] = p
	}
	var out []Property
	seen := map[string]bool{}
	add := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		bp, bin := bBy[id]
		mp, min := mBy[id]
		tp, tin := tBy[id]
		if hasBase {
			mSame := min == bin && (!min || propEqual(mp, bp))
			tSame := tin == bin && (!tin || propEqual(tp, bp))
			switch {
			case mSame:
				if tin {
					out = append(out, tp)
				}
			case tSame:
				if min {
					out = append(out, mp)
				}
			default:
				if tin {
					out = append(out, tp)
				} else if min {
					out = append(out, mp)
				}
			}
			return
		}
		if tin {
			out = append(out, tp)
		} else if min {
			out = append(out, mp)
		}
	}
	for _, p := range theirs {
		add(p.ID)
	}
	for _, p := range mine {
		add(p.ID)
	}
	return out
}

func propEqual(a, b Property) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Type == b.Type && slices.Equal(a.Options, b.Options)
}

func compactJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return string(raw)
	}
	return buf.String()
}

func jsonMapEqual(a, b map[string]json.RawMessage) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || compactJSON(va) != compactJSON(vb) {
			return false
		}
	}
	return true
}

// merge3 merges two sequences changed from base (a three-way merge, diff3's): the stretches between the blocks all
// three have in common are taken from the side that changed them.
func merge3(base, mine, theirs []string) ([]string, bool) {
	if len(base)*(len(mine)+len(theirs)) > maxMergeCells {
		return nil, false
	}
	ma, mb := matchLCS(base, mine), matchLCS(base, theirs)
	var out []string
	i, ja, jb := 0, 0, 0
	for {
		k := i // the next block of the base that both sides kept
		for k < len(base) && (ma[k] < 0 || mb[k] < 0) {
			k++
		}
		ea, eb := len(mine), len(theirs)
		if k < len(base) {
			ea, eb = ma[k], mb[k]
		}
		o, a, b := base[i:k], mine[ja:ea], theirs[jb:eb]
		switch {
		case slices.Equal(a, o):
			out = append(out, b...)
		case slices.Equal(b, o), slices.Equal(a, b):
			out = append(out, a...)
		case len(o) == 0: // added at the same place on both: both are kept
			out = append(append(out, a...), b...)
		default:
			return nil, false
		}
		if k == len(base) {
			return out, true
		}
		out = append(out, base[k])
		i, ja, jb = k+1, ea+1, eb+1
	}
}

// matchLCS is, for each element of a, the index in b it is matched to in a longest common subsequence, or -1.
func matchLCS(a, b []string) []int {
	n, m := len(a), len(b)
	l := make([][]int32, n+1) // l[i][j]: the length of the longest common subsequence of a[i:] and b[j:]
	for i := range l {
		l[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case a[i] == b[j]:
				l[i][j] = l[i+1][j+1] + 1
			case l[i+1][j] >= l[i][j+1]:
				l[i][j] = l[i+1][j]
			default:
				l[i][j] = l[i][j+1]
			}
		}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out[i] = j
			i++
			j++
		case l[i+1][j] >= l[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}
