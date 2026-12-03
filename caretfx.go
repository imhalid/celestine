package main

import (
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	caretfx "github.com/imhalid/celestine/internal/caret"
)

// The app's side of the carets (internal/caret, #696): the presets made as they are asked for, what was erased for
// the next kick, and the caret the settings name.

// fxOf is the caret of preset i, made the first time it is asked for.
func (a *app) fxOf(i int) caretfx.FX {
	for len(a.fx) < len(caretfx.Presets) {
		a.fx = append(a.fx, caretfx.Presets[len(a.fx)].Make())
	}
	return a.fx[i]
}

// fxNamed is the caret of the preset called name, or nil.
func (a *app) fxNamed(name string) caretfx.FX {
	for i, c := range caretfx.Presets {
		if c.Name == name {
			return a.fxOf(i)
		}
	}
	return nil
}

// eachFX is fn for every caret of the presets made so far.
func (a *app) eachFX(fn func(caretfx.FX)) {
	for _, c := range a.fx {
		fn(c)
	}
}

// eraseOf notes letters erased from prev, between from and to, going dir.
func (a *app) eraseOf(prev richtext.Text, from, to, dir int) {
	a.pane().erased += to - from
	a.pane().eraseDir = dir
	if from >= 0 && to <= prev.Len() && to > from {
		s := prev.Slice(from, to).String()
		s = strings.Map(func(r rune) rune {
			if r == '\n' || r == richtext.ObjectReplacement {
				return -1
			}
			return r
		}, s)
		a.pane().gone = s + a.pane().gone
		if r := []rune(a.pane().gone); len(r) > 40 {
			a.pane().gone = string(r[len(r)-40:])
		}
	}
}

// ---- particles ----

// legacyCarets are the carets as they were numbered before some were taken away, the
// number saved in the settings then: 0 and 1 the slime and the mizan, the rest from 2.
var legacyCarets = []string{"Slime", "Mizan", "Pacman", "Jöle (caretfx.Smear)", "Enerji", "Aurora", "CRT", "Neon", "Back-man",
	"Shredder", "portal", "Buharlaşma", "Harf pop", "Yükselen harfler", "Şimşek", "Havai fişek", "Örs kıvılcımı",
	"Daktilo", "Piksel izi", "Yıldız tozu", "speedDemon", "Ateş başı", "torch"}

// savedCaret is the caret the settings keep: by its name, or, in settings of before the
// name was kept, by its old number. With none chosen, and for a caret that is no more, it
// is the plain line (#282).
func (a *app) savedCaret() caretfx.Kind {
	name := a.settings.CaretName
	if name == "" && a.settings.Caret > 0 && a.settings.Caret < len(legacyCarets) {
		name = legacyCarets[a.settings.Caret]
	}
	for k := caretfx.Kind(0); k < caretfx.Count(); k++ {
		if caretfx.Name(k) == name {
			return k
		}
	}
	return caretfx.KindLine()
}
