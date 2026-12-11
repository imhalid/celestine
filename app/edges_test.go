package main

import (
	"testing"
)

func TestSideWidthLimits(t *testing.T) {
	a, _ := newTestApp(t, "x\n")
	a.winRect.W = 2000
	if w := a.sideWidth(9000, panelW, panelMin, panelShare); w != sideMax {
		t.Fatalf("too wide: %v", w)
	}
	if w := a.sideWidth(10, panelW, panelMin, panelShare); w != panelMin {
		t.Fatalf("too narrow: %v", w)
	}
	a.winRect.W = 400
	if w := a.sideWidth(400, panelW, panelMin, panelShare); w != panelMin {
		t.Fatalf("small window: %v", w)
	}
}
