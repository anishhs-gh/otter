// Package theme defines Otter's built-in color themes: UI colors plus the
// name of a chroma style for syntax highlighting.
package theme

import (
	"sort"

	"github.com/gdamore/tcell/v2"
)

// Theme is a complete UI palette.
type Theme struct {
	Name        string
	ChromaStyle string

	Bg, Fg               tcell.Color
	LineNumber           tcell.Color
	LineNumberActive     tcell.Color
	CurrentLineBg        tcell.Color
	SelectionBg          tcell.Color
	StatusBg, StatusFg   tcell.Color
	TabBarBg             tcell.Color
	TabActiveBg          tcell.Color
	TabActiveFg          tcell.Color
	TabInactiveFg        tcell.Color
	SearchBg             tcell.Color
	SearchCurrentBg      tcell.Color
	BracketBg            tcell.Color
	GutterAdded          tcell.Color
	GutterModified       tcell.Color
	GutterDeleted        tcell.Color
	OverlayBg, OverlayFg tcell.Color
	OverlayBorder        tcell.Color
	OverlaySelBg         tcell.Color
	AccentFg             tcell.Color
	ErrorFg              tcell.Color
	DimFg                tcell.Color
}

func hex(v int32) tcell.Color { return tcell.NewHexColor(v) }

var themes = map[string]Theme{
	"otter": {
		Name: "otter", ChromaStyle: "catppuccin-mocha",
		Bg: hex(0x1e1e2e), Fg: hex(0xcdd6f4),
		LineNumber: hex(0x585b70), LineNumberActive: hex(0xb4befe),
		CurrentLineBg: hex(0x2a2a3c), SelectionBg: hex(0x45475a),
		StatusBg: hex(0x313244), StatusFg: hex(0xcdd6f4),
		TabBarBg: hex(0x181825), TabActiveBg: hex(0x1e1e2e), TabActiveFg: hex(0x89b4fa), TabInactiveFg: hex(0x6c7086),
		SearchBg: hex(0x45475a), SearchCurrentBg: hex(0xf9e2af),
		BracketBg:   hex(0x515878),
		GutterAdded: hex(0xa6e3a1), GutterModified: hex(0xf9e2af), GutterDeleted: hex(0xf38ba8),
		OverlayBg: hex(0x181825), OverlayFg: hex(0xcdd6f4), OverlayBorder: hex(0x585b70), OverlaySelBg: hex(0x45475a),
		AccentFg: hex(0x89b4fa), ErrorFg: hex(0xf38ba8), DimFg: hex(0x6c7086),
	},
	"nord": {
		Name: "nord", ChromaStyle: "nord",
		Bg: hex(0x2e3440), Fg: hex(0xd8dee9),
		LineNumber: hex(0x4c566a), LineNumberActive: hex(0xd8dee9),
		CurrentLineBg: hex(0x3b4252), SelectionBg: hex(0x434c5e),
		StatusBg: hex(0x3b4252), StatusFg: hex(0xd8dee9),
		TabBarBg: hex(0x272c36), TabActiveBg: hex(0x2e3440), TabActiveFg: hex(0x88c0d0), TabInactiveFg: hex(0x616e88),
		SearchBg: hex(0x434c5e), SearchCurrentBg: hex(0xebcb8b),
		BracketBg:   hex(0x4c566a),
		GutterAdded: hex(0xa3be8c), GutterModified: hex(0xebcb8b), GutterDeleted: hex(0xbf616a),
		OverlayBg: hex(0x272c36), OverlayFg: hex(0xd8dee9), OverlayBorder: hex(0x4c566a), OverlaySelBg: hex(0x434c5e),
		AccentFg: hex(0x88c0d0), ErrorFg: hex(0xbf616a), DimFg: hex(0x616e88),
	},
	"dracula": {
		Name: "dracula", ChromaStyle: "dracula",
		Bg: hex(0x282a36), Fg: hex(0xf8f8f2),
		LineNumber: hex(0x6272a4), LineNumberActive: hex(0xf8f8f2),
		CurrentLineBg: hex(0x313342), SelectionBg: hex(0x44475a),
		StatusBg: hex(0x44475a), StatusFg: hex(0xf8f8f2),
		TabBarBg: hex(0x21222c), TabActiveBg: hex(0x282a36), TabActiveFg: hex(0xbd93f9), TabInactiveFg: hex(0x6272a4),
		SearchBg: hex(0x44475a), SearchCurrentBg: hex(0xf1fa8c),
		BracketBg:   hex(0x565971),
		GutterAdded: hex(0x50fa7b), GutterModified: hex(0xf1fa8c), GutterDeleted: hex(0xff5555),
		OverlayBg: hex(0x21222c), OverlayFg: hex(0xf8f8f2), OverlayBorder: hex(0x6272a4), OverlaySelBg: hex(0x44475a),
		AccentFg: hex(0xbd93f9), ErrorFg: hex(0xff5555), DimFg: hex(0x6272a4),
	},
	"gruvbox": {
		Name: "gruvbox", ChromaStyle: "gruvbox",
		Bg: hex(0x282828), Fg: hex(0xebdbb2),
		LineNumber: hex(0x7c6f64), LineNumberActive: hex(0xfbf1c7),
		CurrentLineBg: hex(0x32302f), SelectionBg: hex(0x504945),
		StatusBg: hex(0x3c3836), StatusFg: hex(0xebdbb2),
		TabBarBg: hex(0x1d2021), TabActiveBg: hex(0x282828), TabActiveFg: hex(0xfabd2f), TabInactiveFg: hex(0x7c6f64),
		SearchBg: hex(0x504945), SearchCurrentBg: hex(0xfabd2f),
		BracketBg:   hex(0x5a524c),
		GutterAdded: hex(0xb8bb26), GutterModified: hex(0xfabd2f), GutterDeleted: hex(0xfb4934),
		OverlayBg: hex(0x1d2021), OverlayFg: hex(0xebdbb2), OverlayBorder: hex(0x7c6f64), OverlaySelBg: hex(0x504945),
		AccentFg: hex(0xfabd2f), ErrorFg: hex(0xfb4934), DimFg: hex(0x928374),
	},
	"monokai": {
		Name: "monokai", ChromaStyle: "monokai",
		Bg: hex(0x272822), Fg: hex(0xf8f8f2),
		LineNumber: hex(0x75715e), LineNumberActive: hex(0xf8f8f2),
		CurrentLineBg: hex(0x31322c), SelectionBg: hex(0x49483e),
		StatusBg: hex(0x3e3d32), StatusFg: hex(0xf8f8f2),
		TabBarBg: hex(0x1e1f1c), TabActiveBg: hex(0x272822), TabActiveFg: hex(0xa6e22e), TabInactiveFg: hex(0x75715e),
		SearchBg: hex(0x49483e), SearchCurrentBg: hex(0xe6db74),
		BracketBg:   hex(0x57564c),
		GutterAdded: hex(0xa6e22e), GutterModified: hex(0xe6db74), GutterDeleted: hex(0xf92672),
		OverlayBg: hex(0x1e1f1c), OverlayFg: hex(0xf8f8f2), OverlayBorder: hex(0x75715e), OverlaySelBg: hex(0x49483e),
		AccentFg: hex(0xa6e22e), ErrorFg: hex(0xf92672), DimFg: hex(0x75715e),
	},
	"solarized-light": {
		Name: "solarized-light", ChromaStyle: "solarized-light",
		Bg: hex(0xfdf6e3), Fg: hex(0x657b83),
		LineNumber: hex(0x93a1a1), LineNumberActive: hex(0x586e75),
		CurrentLineBg: hex(0xeee8d5), SelectionBg: hex(0xd8d2c0),
		StatusBg: hex(0xeee8d5), StatusFg: hex(0x586e75),
		TabBarBg: hex(0xe4ddc8), TabActiveBg: hex(0xfdf6e3), TabActiveFg: hex(0x268bd2), TabInactiveFg: hex(0x93a1a1),
		SearchBg: hex(0xd8d2c0), SearchCurrentBg: hex(0xb58900),
		BracketBg:   hex(0xcfc9b5),
		GutterAdded: hex(0x859900), GutterModified: hex(0xb58900), GutterDeleted: hex(0xdc322f),
		OverlayBg: hex(0xeee8d5), OverlayFg: hex(0x586e75), OverlayBorder: hex(0x93a1a1), OverlaySelBg: hex(0xd8d2c0),
		AccentFg: hex(0x268bd2), ErrorFg: hex(0xdc322f), DimFg: hex(0x93a1a1),
	},
}

// Get returns the named theme, falling back to the default "otter" theme.
func Get(name string) (Theme, bool) {
	t, ok := themes[name]
	if !ok {
		return themes["otter"], false
	}
	return t, true
}

// Names lists available themes in sorted order.
func Names() []string {
	out := make([]string, 0, len(themes))
	for k := range themes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
