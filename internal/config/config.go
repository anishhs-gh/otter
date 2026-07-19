// Package config loads Otter's TOML configuration with sensible zero-config
// defaults.
package config

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config holds every user-tunable setting. All fields have working defaults;
// the config file is optional.
type Config struct {
	Theme              string `toml:"theme"`
	TabSize            int    `toml:"tab_size"`
	UseTabs            bool   `toml:"use_tabs"`
	LineNumbers        bool   `toml:"line_numbers"`
	Mouse              bool   `toml:"mouse"`
	AutoIndent         bool   `toml:"auto_indent"`
	HighlightLine      bool   `toml:"highlight_current_line"`
	TrimTrailingSpace  bool   `toml:"trim_trailing_whitespace"`
	AutoSave           bool   `toml:"auto_save"`
	GitIntegration     bool   `toml:"git"`
	SyntaxHighlighting bool   `toml:"syntax"`
	ScrollMargin       int    `toml:"scroll_margin"`
	Scrollbars         bool   `toml:"scrollbars"`
	AutoPairs          bool   `toml:"auto_pairs"`
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Theme:              "otter",
		TabSize:            4,
		UseTabs:            false,
		LineNumbers:        true,
		Mouse:              true,
		AutoIndent:         true,
		HighlightLine:      true,
		TrimTrailingSpace:  false,
		AutoSave:           false,
		GitIntegration:     true,
		SyntaxHighlighting: true,
		ScrollMargin:       2,
		Scrollbars:         true,
		AutoPairs:          true,
	}
}

// Path returns the config file location, honoring XDG_CONFIG_HOME.
func Path() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "otter", "otter.toml")
}

// Load reads the config file at path. When path is empty it looks for
// otter.toml in the current directory (project-local config), then falls
// back to the global location from Path(). A missing file returns pure
// defaults; a malformed file returns defaults plus the parse error so the
// editor can still start.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		if _, err := os.Stat("otter.toml"); err == nil {
			path = "otter.toml"
		} else {
			path = Path()
		}
	}
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, nil // missing config is normal
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return Default(), err
	}
	if cfg.TabSize < 1 || cfg.TabSize > 16 {
		cfg.TabSize = 4
	}
	if cfg.ScrollMargin < 0 || cfg.ScrollMargin > 10 {
		cfg.ScrollMargin = 2
	}
	return cfg, nil
}
