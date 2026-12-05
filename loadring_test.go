package main

import (
	"testing"
	"time"

	"github.com/imhalid/celestine/locales"
)

// TestSyncRing: while a pass goes, the clock's pane shows the PS3's ring, and none once it is done.
func TestSyncRing(t *testing.T) {
	a, tt := newTestApp(t, "Bir iki üç\n")
	tt.Frame()
	if _, ok := tt.Find(locales.SyncSyncing()); ok {
		t.Fatal("a ring with no pass going")
	}
	a.sy.busy, a.sy.progDone, a.sy.progTotal = true, 2, 5
	tt.Frame()
	if _, ok := tt.Find(locales.SyncSyncing()); !ok {
		t.Fatal("no ring while a pass goes")
	}
	a.sy.busy, a.sy.progDone, a.sy.progTotal = false, 0, 0
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(locales.SyncSyncing()); ok {
		t.Fatal("the ring stayed after the pass")
	}
}
