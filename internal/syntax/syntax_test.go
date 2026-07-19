package syntax

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestDetectByFilename(t *testing.T) {
	cases := map[string]string{
		"main.go":    "Go",
		"app.py":     "Python",
		"index.js":   "JavaScript",
		"style.css":  "CSS",
		"data.json":  "JSON",
		"conf.yaml":  "YAML",
		"script.sh":  "Bash",
		"lib.rs":     "Rust",
		"page.html":  "HTML",
		"notes.md":   "markdown",
		"Dockerfile": "Docker",
		"Makefile":   "Makefile",
	}
	for name, wantLang := range cases {
		lx := Detect("", name, "")
		if lx == nil {
			t.Errorf("Detect(%q) = nil", name)
			continue
		}
		if got := lx.Config().Name; got != wantLang {
			t.Errorf("Detect(%q) = %q, want %q", name, got, wantLang)
		}
	}
}

func TestDetectOverrideWins(t *testing.T) {
	lx := Detect("python", "main.go", "")
	if lx == nil || lx.Config().Name != "Python" {
		t.Fatalf("override should win: %v", lx)
	}
}

func TestDetectByContent(t *testing.T) {
	lx := Detect("", "", "#!/bin/bash\necho hi\n")
	if lx == nil {
		t.Fatal("shebang content should be detected")
	}
}

func TestDetectUnknown(t *testing.T) {
	if lx := Detect("", "mystery.zzz-unknown", ""); lx != nil {
		t.Fatalf("unknown extension should return nil, got %v", lx.Config().Name)
	}
}

func TestLineSpansCoverGoSource(t *testing.T) {
	src := "package main\n\nfunc main() {\n\t// comment\n\tprintln(\"hi\")\n}\n"
	h := New("otter-does-not-exist-falls-back", tcell.StyleDefault)
	h.SetLexer(Detect("", "main.go", src))

	spans := h.LineSpans(src, 1, 0)
	if len(spans) == 0 {
		t.Fatal("line 0 should have spans")
	}
	// First span must start at column 0 and spans must be ordered/rune-based.
	if spans[0].Start != 0 {
		t.Fatalf("first span starts at %d", spans[0].Start)
	}
	last := 0
	for _, s := range spans {
		if s.Start < last {
			t.Fatalf("spans out of order: %+v", spans)
		}
		last = s.End
	}
	// "package main" is 12 runes; spans must not overrun the line.
	if last > 12 {
		t.Fatalf("spans overrun line: end=%d", last)
	}
}

func TestLineSpansCacheInvalidation(t *testing.T) {
	h := New("monokai", tcell.StyleDefault)
	src1 := "x = 1\n"
	src2 := "y = 2\nz = 3\n"
	h.SetLexer(Detect("", "a.py", src1))

	if got := h.LineSpans(src1, 1, 0); len(got) == 0 {
		t.Fatal("no spans for v1")
	}
	// New version with more lines must produce spans for line 1.
	if got := h.LineSpans(src2, 2, 1); len(got) == 0 {
		t.Fatal("cache not invalidated on version change")
	}
}

func TestUnicodeColumnsAreRunes(t *testing.T) {
	src := "s = \"日本語\"\n"
	h := New("monokai", tcell.StyleDefault)
	h.SetLexer(Detect("", "a.py", src))
	spans := h.LineSpans(src, 1, 0)
	if len(spans) == 0 {
		t.Fatal("no spans")
	}
	lineRunes := len([]rune("s = \"日本語\""))
	for _, s := range spans {
		if s.End > lineRunes {
			t.Fatalf("span %+v exceeds rune length %d (byte/rune confusion)", s, lineRunes)
		}
	}
}

func TestNoLexerMeansNoSpans(t *testing.T) {
	h := New("monokai", tcell.StyleDefault)
	if got := h.LineSpans("hello\n", 1, 0); got != nil {
		t.Fatal("no lexer should mean no spans")
	}
	if h.Language() != "Plain Text" {
		t.Fatalf("Language() = %q", h.Language())
	}
}
