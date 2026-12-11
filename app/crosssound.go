package main

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/imhalid/celestine/internal/cross"
)

// soundsMuted keeps the app silent whatever the settings say: the tests set it.
var soundsMuted bool

// crossSounds are the cross's sounds, each made the first time it plays (cross.Render), and when each last played.
var crossSounds struct {
	once   [cross.CueCount]sync.Once
	sound  [cross.CueCount]*audio.Sound
	mu     sync.Mutex
	played [cross.CueCount]time.Time
}

// soundGap is how soon a cue plays again at the least: the moves of a key held down are not each heard.
var soundGap = [cross.CueCount]time.Duration{cross.CueMove: 45 * time.Millisecond, cross.CueLimit: 40 * time.Millisecond,
	cross.CueStrand: 60 * time.Millisecond}

// sound plays cue, unless the sounds are off (Settings.NoSounds) or it played a moment ago: on another goroutine, as
// it is made the first time, a little off its pitch and its level each time when it is one played again and again.
func (a *app) sound(cue cross.Cue) {
	if soundsMuted || a.settings.NoSounds {
		return
	}
	now := a.clock()
	crossSounds.mu.Lock()
	gap := max(soundGap[cue], 20*time.Millisecond)
	if now.Sub(crossSounds.played[cue]) < gap {
		crossSounds.mu.Unlock()
		return
	}
	crossSounds.played[cue] = now
	crossSounds.mu.Unlock()
	speed, level := 1.0, 1.0
	if d := cross.Drift[cue]; d > 0 {
		speed = math.Pow(2, (rand.Float64()*2-1)*d/1200)
		level = 0.94 + rand.Float64()*0.12
	}
	go func() {
		defer a.guard()
		crossSounds.once[cue].Do(func() { crossSounds.sound[cue] = audio.NewSound(cross.Rate, 2, cross.Render(cue)) })
		crossSounds.sound[cue].NewPlayer().SetVolume(0.9 * level).SetSpeed(speed).Play()
	}()
}

// soundPitched plays cue semis semitones over or under its pitch, unless the sounds are off or it played a moment
// ago: a bell of the files' strand, its note the file's (cross.StrandNote).
func (a *app) soundPitched(cue cross.Cue, semis float64) {
	if soundsMuted || a.settings.NoSounds {
		return
	}
	now := a.clock()
	crossSounds.mu.Lock()
	if now.Sub(crossSounds.played[cue]) < max(soundGap[cue], 20*time.Millisecond) {
		crossSounds.mu.Unlock()
		return
	}
	crossSounds.played[cue] = now
	crossSounds.mu.Unlock()
	go func() {
		defer a.guard()
		crossSounds.once[cue].Do(func() { crossSounds.sound[cue] = audio.NewSound(cross.Rate, 2, cross.Render(cue)) })
		crossSounds.sound[cue].NewPlayer().SetVolume(0.85).SetSpeed(math.Pow(2, semis/12)).Play()
	}()
}
