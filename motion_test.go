package main

import (
	"testing"

	caretfx "github.com/imhalid/celestine/internal/caret"
	"github.com/imhalid/celestine/locales"
)

// TestReducedMotionCaret: with reduced motion the editor hides the caret card and
// appearance hides the shader and press-wave toggles (#402, #405).
func TestReducedMotionCaret(t *testing.T) {
	a, tt := newTestApp(t, "x\n")
	a.settings.ReduceMotion = true
	a.openSettings()
	a.pane().settingsTab = tabEditor
	tt.Frame()
	tt.Frame()
	if tt.HasText(msg(caretfx.Name(caretfx.KindSlime))) {
		t.Fatalf("the caret card: %v", tt.Texts())
	}
	a.pane().settingsTab = tabAppearance
	tt.Frame()
	if !tt.HasText(locales.SettingsReduceMotion()) || tt.HasText(locales.SettingsShaderEffects()) || tt.HasText(locales.CommonPressWaves()) {
		t.Fatalf("the motion's switches: %v", tt.Texts())
	}
}
