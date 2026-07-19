package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	cfg := Default()
	if cfg.TabSize != 4 || !cfg.LineNumbers || !cfg.Mouse || cfg.Theme != "otter" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadMissingFile(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatalf("missing config should not error: %v", err)
	}
	if cfg != Default() {
		t.Fatalf("missing config should yield defaults")
	}
}

func TestLoadValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "otter.toml")
	os.WriteFile(path, []byte(`
theme = "nord"
tab_size = 2
use_tabs = true
line_numbers = false
auto_save = true
`), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "nord" || cfg.TabSize != 2 || !cfg.UseTabs || cfg.LineNumbers || !cfg.AutoSave {
		t.Fatalf("parsed config wrong: %+v", cfg)
	}
	// Unspecified fields keep defaults.
	if !cfg.Mouse || !cfg.SyntaxHighlighting {
		t.Fatalf("unset fields should default: %+v", cfg)
	}
}

func TestLoadMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "otter.toml")
	os.WriteFile(path, []byte("theme = [broken"), 0o644)
	cfg, err := Load(path)
	if err == nil {
		t.Fatal("malformed config should surface the error")
	}
	if cfg != Default() {
		t.Fatal("malformed config should fall back to defaults")
	}
}

func TestTabSizeClamped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "otter.toml")
	os.WriteFile(path, []byte("tab_size = 999"), 0o644)
	cfg, _ := Load(path)
	if cfg.TabSize != 4 {
		t.Fatalf("absurd tab_size should clamp to 4, got %d", cfg.TabSize)
	}
}

func TestLoadProjectLocalConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "otter.toml"), []byte("theme = \"gruvbox\"\n"), 0o644)
	t.Chdir(dir)
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "gruvbox" {
		t.Fatalf("project-local otter.toml not loaded, theme = %q", cfg.Theme)
	}
}
