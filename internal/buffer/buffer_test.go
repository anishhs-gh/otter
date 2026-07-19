package buffer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustText(t *testing.T, b *Buffer, want string) {
	t.Helper()
	if got := b.String(); got != want {
		t.Fatalf("buffer content = %q, want %q", got, want)
	}
}

func TestNewIsEmpty(t *testing.T) {
	b := New()
	if b.LineCount() != 1 || b.LineLen(0) != 0 {
		t.Fatalf("new buffer should have one empty line")
	}
	if b.Modified() {
		t.Fatalf("new buffer should not be modified")
	}
}

func TestSetContentAndString(t *testing.T) {
	cases := []struct {
		in          string
		lines       int
		ending      string
		noFinalNL   bool
		roundTripLF string
	}{
		{"hello\nworld\n", 2, "\n", false, "hello\nworld\n"},
		{"hello\nworld", 2, "\n", true, "hello\nworld"},
		{"a\r\nb\r\n", 2, "\r\n", false, "a\nb\n"},
		{"", 1, "\n", false, ""},
		{"héllo → wörld\n", 1, "\n", false, "héllo → wörld\n"},
		{"日本語\nテスト\n", 2, "\n", false, "日本語\nテスト\n"},
	}
	for _, c := range cases {
		b := New()
		b.SetContent(c.in)
		if b.LineCount() != c.lines {
			t.Errorf("SetContent(%q): lines = %d, want %d", c.in, b.LineCount(), c.lines)
		}
		if b.LineEnding != c.ending {
			t.Errorf("SetContent(%q): ending = %q, want %q", c.in, b.LineEnding, c.ending)
		}
		if b.NoFinalNewline != c.noFinalNL {
			t.Errorf("SetContent(%q): noFinalNL = %v, want %v", c.in, b.NoFinalNewline, c.noFinalNL)
		}
		if got := b.String(); got != c.roundTripLF {
			t.Errorf("SetContent(%q): String() = %q, want %q", c.in, got, c.roundTripLF)
		}
	}
}

func TestEmptyBufferString(t *testing.T) {
	b := New()
	// An empty buffer must save as an empty file.
	if got := b.String(); got != "" {
		t.Fatalf("String() = %q, want %q", got, "")
	}
}

func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"lf.txt":      "one\ntwo\nthree\n",
		"crlf.txt":    "one\r\ntwo\r\n",
		"nonl.txt":    "no trailing newline",
		"unicode.txt": "π ≈ 3.14159\n漢字\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%s): %v", name, err)
		}
		if err := b.Save(""); err != nil {
			t.Fatalf("Save(%s): %v", name, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != content {
			t.Errorf("%s: round trip = %q, want %q", name, got, content)
		}
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s: permissions = %v, want 0600", name, info.Mode().Perm())
		}
	}
}

func TestLoadMissingFile(t *testing.T) {
	b, err := Load(filepath.Join(t.TempDir(), "nope.txt"))
	if err != nil {
		t.Fatalf("Load of missing file should not error, got %v", err)
	}
	if b.LineCount() != 1 {
		t.Fatalf("missing file should produce empty buffer")
	}
}

func TestLoadBinaryIsReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin")
	os.WriteFile(path, []byte{0x7f, 'E', 'L', 'F', 0, 1, 2}, 0o644)
	b, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !b.ReadOnly {
		t.Fatal("binary file should load read-only")
	}
}

func TestReplaceSingleLine(t *testing.T) {
	b := New()
	b.SetContent("hello world\n")
	b.Replace(Position{0, 6}, Position{0, 11}, "otter", Position{}, Position{}, false)
	mustText(t, b, "hello otter\n")
	if !b.Modified() {
		t.Fatal("should be modified after edit")
	}
}

func TestReplaceMultiLine(t *testing.T) {
	b := New()
	b.SetContent("aaa\nbbb\nccc\n")
	// Replace from middle of line 0 to middle of line 2.
	c := b.Replace(Position{0, 1}, Position{2, 2}, "X\nY", Position{}, Position{}, false)
	mustText(t, b, "aX\nYc\n")
	if c.OldText != "aa\nbbb\ncc" {
		t.Fatalf("OldText = %q", c.OldText)
	}
}

func TestReplaceInsertNewlines(t *testing.T) {
	b := New()
	b.SetContent("ab\n")
	b.Replace(Position{0, 1}, Position{0, 1}, "1\n2\n3", Position{}, Position{}, false)
	mustText(t, b, "a1\n2\n3b\n")
}

func TestReplaceReversedRange(t *testing.T) {
	b := New()
	b.SetContent("hello\n")
	b.Replace(Position{0, 5}, Position{0, 0}, "bye", Position{}, Position{}, false)
	mustText(t, b, "bye\n")
}

func TestTextRange(t *testing.T) {
	b := New()
	b.SetContent("aaa\nbbb\nccc\n")
	if got := b.TextRange(Position{0, 1}, Position{2, 1}); got != "aa\nbbb\nc" {
		t.Fatalf("TextRange = %q", got)
	}
	if got := b.TextRange(Position{1, 0}, Position{1, 3}); got != "bbb" {
		t.Fatalf("TextRange same line = %q", got)
	}
}

func TestEndOf(t *testing.T) {
	if got := EndOf(Position{2, 3}, "abc"); got != (Position{2, 6}) {
		t.Fatalf("EndOf no newline = %v", got)
	}
	if got := EndOf(Position{2, 3}, "a\nbc"); got != (Position{3, 2}) {
		t.Fatalf("EndOf with newline = %v", got)
	}
	if got := EndOf(Position{0, 0}, "日本"); got != (Position{0, 2}) {
		t.Fatalf("EndOf unicode = %v (cols must count runes)", got)
	}
}

func TestUndoRedo(t *testing.T) {
	b := New()
	b.SetContent("hello\n")
	b.Replace(Position{0, 5}, Position{0, 5}, " world", Position{0, 5}, Position{0, 11}, false)
	mustText(t, b, "hello world\n")

	pos, ok := b.Undo()
	if !ok || pos != (Position{0, 5}) {
		t.Fatalf("Undo = %v, %v", pos, ok)
	}
	mustText(t, b, "hello\n")

	pos, ok = b.Redo()
	if !ok || pos != (Position{0, 11}) {
		t.Fatalf("Redo = %v, %v", pos, ok)
	}
	mustText(t, b, "hello world\n")
}

func TestUndoCoalescedTyping(t *testing.T) {
	b := New()
	b.SetContent("")
	pos := Position{0, 0}
	for i, r := range "abc" {
		next := Position{0, i + 1}
		b.Replace(pos, pos, string(r), pos, next, i > 0)
		pos = next
	}
	mustText(t, b, "abc\n")
	if _, ok := b.Undo(); !ok {
		t.Fatal("undo failed")
	}
	// All three coalesced inserts revert in one step.
	mustText(t, b, "")
	if b.CanUndo() {
		t.Fatal("should be nothing left to undo")
	}
}

func TestUndoMultilineChange(t *testing.T) {
	b := New()
	b.SetContent("aaa\nbbb\nccc\n")
	b.Replace(Position{0, 0}, Position{2, 3}, "xyz", Position{2, 3}, Position{0, 3}, false)
	mustText(t, b, "xyz\n")
	b.Undo()
	mustText(t, b, "aaa\nbbb\nccc\n")
	b.Redo()
	mustText(t, b, "xyz\n")
}

func TestModifiedTracksSaves(t *testing.T) {
	dir := t.TempDir()
	b := New()
	b.Path = filepath.Join(dir, "f.txt")
	b.Replace(Position{0, 0}, Position{0, 0}, "hi", Position{}, Position{}, false)
	if !b.Modified() {
		t.Fatal("modified after edit")
	}
	if err := b.Save(""); err != nil {
		t.Fatal(err)
	}
	if b.Modified() {
		t.Fatal("not modified after save")
	}
	// Undo past the save point marks modified again.
	b.Undo()
	if !b.Modified() {
		t.Fatal("modified after undoing past save")
	}
	// Redo back to the save point clears it.
	b.Redo()
	if b.Modified() {
		t.Fatal("unmodified after redo to save point")
	}
}

func TestNoCoalesceAcrossSave(t *testing.T) {
	dir := t.TempDir()
	b := New()
	b.Path = filepath.Join(dir, "f.txt")
	b.Replace(Position{0, 0}, Position{0, 0}, "a", Position{}, Position{}, false)
	b.Save("")
	b.Replace(Position{0, 1}, Position{0, 1}, "b", Position{}, Position{}, true)
	if !b.Modified() {
		t.Fatal("edit after save must mark buffer modified even when coalescing")
	}
}

func TestRedoClearedByNewEdit(t *testing.T) {
	b := New()
	b.SetContent("")
	b.Replace(Position{0, 0}, Position{0, 0}, "a", Position{}, Position{}, false)
	b.Undo()
	b.Replace(Position{0, 0}, Position{0, 0}, "b", Position{}, Position{}, false)
	if b.CanRedo() {
		t.Fatal("redo history should be cleared by a new edit")
	}
	mustText(t, b, "b\n")
}

func TestClamp(t *testing.T) {
	b := New()
	b.SetContent("ab\ncdef\n")
	cases := []struct{ in, want Position }{
		{Position{-1, 5}, Position{0, 0}},
		{Position{0, 99}, Position{0, 2}},
		{Position{5, 0}, Position{1, 4}},
		{Position{1, -3}, Position{1, 0}},
	}
	for _, c := range cases {
		if got := b.Clamp(c.in); got != c.want {
			t.Errorf("Clamp(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSaveCreatesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")
	b := New()
	b.Replace(Position{0, 0}, Position{0, 0}, "content", Position{}, Position{}, false)
	if err := b.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "content\n" {
		t.Fatalf("saved = %q", data)
	}
}

func TestSaveNoName(t *testing.T) {
	b := New()
	if err := b.Save(""); err == nil {
		t.Fatal("saving unnamed buffer should error")
	}
}

func TestLargeManyLines(t *testing.T) {
	b := New()
	b.SetContent(strings.Repeat("line of text here\n", 50000))
	if b.LineCount() != 50000 {
		t.Fatalf("lines = %d", b.LineCount())
	}
	b.Replace(Position{25000, 0}, Position{25000, 4}, "LINE", Position{}, Position{}, false)
	if string(b.Line(25000)) != "LINE of text here" {
		t.Fatalf("mid-file edit failed: %q", string(b.Line(25000)))
	}
}
