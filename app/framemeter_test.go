package main

import (
	"testing"
	"time"

	"github.com/imhalid/celestine/locales"
)

// TestDebugMode: the palette's command turns the debug mode on, and its card shows over the window with the frames
// it counted; at rest the card asks for no frame of its own, and the command turns it off again (#396).
func TestDebugMode(t *testing.T) {
	a, tt := newTestApp(t, "Bir paragraf.\n")
	// the clock at a minute's start: the pane of the time asks a frame as its minute changes, which the real clock
	// put in the five seconds counted at rest when it was 24 to 29 seconds into a minute (#717)
	a.clock = func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) }
	tt.Frame()
	if tt.HasText(locales.DebugTitle()) {
		t.Fatal("the debug card shows before the debug mode is on")
	}
	if !a.runCommand(locales.DebugToggle()) {
		t.Fatal("no command to turn the debug mode on")
	}
	tt.Frame()
	for range 5 { // a few frames, each built
		a.mu.Lock()
		a.frame()
		a.mu.Unlock()
		tt.Advance(16 * time.Millisecond)
	}
	if !tt.HasText(locales.DebugTitle()) {
		t.Fatalf("no debug card: %v", tt.Texts())
	}
	a.meter.mu.Lock()
	s, n := a.meter.stats(), a.meter.n
	a.meter.mu.Unlock()
	if n < 5 || s.builds == 0 || s.paints == 0 || s.fps == 0 {
		t.Errorf("the card counted %d frames: %+v", n, s)
	}

	tt.Advance(30 * time.Second) // whatever moved is done by then
	v := a.frameSeq
	a.meter.mu.Lock()
	n = a.meter.n
	a.meter.mu.Unlock()
	tt.Advance(5 * time.Second)
	a.meter.mu.Lock()
	painted := a.meter.n - n
	a.meter.mu.Unlock()
	if a.frameSeq-v > 1 || painted > 1 { // one a while is a timer's, as with the debug mode off; not one at each refresh
		t.Errorf("at rest with the debug mode on: %d views and %d paints in five seconds", a.frameSeq-v, painted)
	}

	a.runCommand(locales.DebugToggle())
	tt.Frame()
	if tt.HasText(locales.DebugTitle()) {
		t.Fatal("the debug card stays after the debug mode is off")
	}
}

// TestFrameMeterIdleAndAmbient verifies that discrete user-paced key events (typing, key-repeat at sidebar edge) and
// 30 Hz ambient task animations are not misreported as slow frames, while genuine frame stalls still are.
func TestFrameMeterIdleAndAmbient(t *testing.T) {
	var m frameMeter
	m.hud.Store(true)
	t0 := time.Unix(1000, 0)

	// 1. First paint at t0
	m.keep(t0)

	// 2. Simulate user pressing Down/typing after 130ms of idle wait; actual build+paint took 2ms.
	m.lastW = time.Now().Add(-130 * time.Millisecond)
	m.bAt = time.Now().Add(-2 * time.Millisecond)
	m.built = 2 * time.Millisecond
	m.keep(t0.Add(130 * time.Millisecond))
	if s := m.stats(); s.slow != 0 || s.gapWorst >= hudSlow {
		t.Fatalf("idle-woken fast frame counted as slow: %+v", s)
	}

	// 3. Simulate 30 Hz ambient animation frames (33.33ms apart) after a rest: must not count as slow.
	t1 := t0.Add(500 * time.Millisecond)
	m.keep(t1)
	for i := 1; i <= 5; i++ {
		m.keep(t1.Add(time.Duration(i) * (time.Second / 30)))
	}
	if s := m.stats(); s.slow != 0 {
		t.Fatalf("30 Hz ambient frames counted as slow: %+v", s)
	}

	// 4. Genuine 75ms stall during continuous animation: must count as slow.
	m.keep(t1.Add(5*(time.Second/30) + 75*time.Millisecond))
	if s := m.stats(); s.slow != 1 {
		t.Fatalf("genuine 75ms stall not counted as slow: %+v", s)
	}
}
