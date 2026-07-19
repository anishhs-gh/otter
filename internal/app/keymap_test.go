package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestParseKeyString(t *testing.T) {
	cases := map[string]string{
		"ctrl+l":       "ctrl+l",
		"Ctrl+Shift+L": "ctrl+l", // shift folded for letters
		"ALT+N":        "alt+n",
		"option+s":     "alt+s",
		"f12":          "f12",
		"ctrl+pgup":    "ctrl+pgup",
	}
	for in, want := range cases {
		got, err := parseKeyString(in)
		if err != nil || got != want {
			t.Fatalf("parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"x", "up", "ctrl+", "ctrl+x+y", "ctrl+banana"} {
		if _, err := parseKeyString(bad); err == nil {
			t.Fatalf("parse(%q) should fail", bad)
		}
	}
}

func TestKeybindingsFileOverridesAndAdds(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "keybindings.json"), []byte(`{
		"toggle-comment": ["ctrl+l", "f5"],
		"save-as": "ctrl+t",
		"find": "ctrl+g",
		"bogus-command": "ctrl+b",
		"quit": "plainx"
	}`), 0o644)
	t.Chdir(dir)

	path := filepath.Join(dir, "c.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	a, _ := newTestApp(t, path)

	if a.msg == "" {
		t.Fatal("bad entries should produce a startup warning")
	}
	// Custom addition: Ctrl+L toggles the comment.
	key(a, tcell.KeyCtrlL, 0, 0)
	if got := a.curTab().ed.Buf.Line(0); string(got) != "// package main" {
		t.Fatalf("ctrl+l should toggle comment, line = %q", string(got))
	}
	// F5 too.
	key(a, tcell.KeyF5, 0, 0)
	if got := a.curTab().ed.Buf.Line(0); string(got) != "package main" {
		t.Fatalf("f5 should toggle comment back, line = %q", string(got))
	}
	// Ctrl+T opens Save As.
	key(a, tcell.KeyCtrlT, 0, 0)
	if a.mode != modePrompt || a.prompt.label != "Save as: " {
		t.Fatalf("ctrl+t should open save-as, mode=%v", a.mode)
	}
	key(a, tcell.KeyCtrlQ, 0, 0)
	// Override: Ctrl+G now opens Find instead of Go to Line.
	key(a, tcell.KeyCtrlG, 0, 0)
	if a.mode != modePrompt || a.prompt.label != "Find: " {
		t.Fatalf("ctrl+g should be rebound to find, label=%q", a.prompt.label)
	}
}

func TestCtrlEOpensSaveAsAndAltSlashComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyRune, '/', tcell.ModAlt)
	if got := string(a.curTab().ed.Buf.Line(0)); got != "// package main" {
		t.Fatalf("alt+/ should toggle comment, line = %q", got)
	}
	key(a, tcell.KeyCtrlE, 0, 0)
	if a.mode != modePrompt || a.prompt.label != "Save as: " {
		t.Fatalf("ctrl+e should open save-as, mode=%v", a.mode)
	}
}
