// Package assets holds the files the app puts in its binary: its icons and its typefaces. They are embedded here,
// beside the files, because a go:embed line reaches only into its own package's folder, and the app's is app/.
package assets

import _ "embed"

// Icon is the app's icon, for its window and its Dock: in the Dock's shape, a rounded square with room around it.
//
//go:embed icon-512.png
var Icon []byte

// WinIcon is the icon Windows has, the picture filling its square.
//
//go:embed icon-win.png
var WinIcon []byte

// Geist is the app's typeface for its words and the editor's, the variable font with every weight (fonts/Geist-OFL.txt).
//
//go:embed fonts/Geist.ttf
var Geist []byte

// GeistItalic is Geist's italics.
//
//go:embed fonts/Geist-Italic.ttf
var GeistItalic []byte

// DepartureMono is the typeface of code, a single weight (fonts/DepartureMono-OFL.txt).
//
//go:embed fonts/DepartureMono.otf
var DepartureMono []byte
