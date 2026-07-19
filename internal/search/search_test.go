package search

import (
	"testing"

	"github.com/anishhs-gh/otter/internal/buffer"
)

func buf(s string) *buffer.Buffer {
	b := buffer.New()
	b.SetContent(s)
	return b
}

func TestPlainCaseInsensitive(t *testing.T) {
	q, err := Compile("hello", Options{})
	if err != nil {
		t.Fatal(err)
	}
	ms := q.FindAll(buf("Hello world\nsay HELLO again\n"))
	if len(ms) != 2 {
		t.Fatalf("matches = %d, want 2", len(ms))
	}
	if ms[0].Start != (buffer.Position{Line: 0, Col: 0}) || ms[0].End.Col != 5 {
		t.Fatalf("first match = %+v", ms[0])
	}
	if ms[1].Start != (buffer.Position{Line: 1, Col: 4}) {
		t.Fatalf("second match = %+v", ms[1])
	}
}

func TestPlainCaseSensitive(t *testing.T) {
	q, _ := Compile("Hello", Options{CaseSensitive: true})
	ms := q.FindAll(buf("Hello hello HELLO\n"))
	if len(ms) != 1 || ms[0].Start.Col != 0 {
		t.Fatalf("matches = %+v", ms)
	}
}

func TestUnicodeColumns(t *testing.T) {
	// Columns must count runes: "日本" is 2 runes but 6 bytes.
	q, _ := Compile("語", Options{})
	ms := q.FindAll(buf("日本語テスト\n"))
	if len(ms) != 1 {
		t.Fatalf("matches = %d", len(ms))
	}
	if ms[0].Start.Col != 2 || ms[0].End.Col != 3 {
		t.Fatalf("match cols = %d..%d, want 2..3", ms[0].Start.Col, ms[0].End.Col)
	}
}

func TestMultipleMatchesOneLine(t *testing.T) {
	q, _ := Compile("ab", Options{})
	ms := q.FindAll(buf("abab ab\n"))
	if len(ms) != 3 {
		t.Fatalf("matches = %d, want 3", len(ms))
	}
	if ms[1].Start.Col != 2 || ms[2].Start.Col != 5 {
		t.Fatalf("cols = %d, %d", ms[1].Start.Col, ms[2].Start.Col)
	}
}

func TestRegex(t *testing.T) {
	q, err := Compile(`\bfunc (\w+)`, Options{Regex: true, CaseSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	ms := q.FindAll(buf("func main() {}\nx := 1\nfunc helper() {}\n"))
	if len(ms) != 2 {
		t.Fatalf("matches = %d, want 2", len(ms))
	}
	if got := q.Expand(ms[1], "$1"); got != "helper" {
		t.Fatalf("Expand = %q, want %q", got, "helper")
	}
}

func TestRegexInvalid(t *testing.T) {
	if _, err := Compile("(unclosed", Options{Regex: true}); err == nil {
		t.Fatal("invalid regex should error")
	}
}

func TestRegexEmptyMatchSkipped(t *testing.T) {
	q, _ := Compile("a*", Options{Regex: true})
	ms := q.FindAll(buf("bab\n"))
	// Only the real "a" occurrence; zero-width matches are skipped.
	if len(ms) != 1 || ms[0].Start.Col != 1 {
		t.Fatalf("matches = %+v", ms)
	}
}

func TestEmptyQuery(t *testing.T) {
	q, _ := Compile("", Options{})
	if ms := q.FindAll(buf("anything\n")); ms != nil {
		t.Fatalf("empty query matched: %+v", ms)
	}
}

func TestNextPrevWrap(t *testing.T) {
	q, _ := Compile("x", Options{})
	ms := q.FindAll(buf("x..x\n..x\n"))
	if len(ms) != 3 {
		t.Fatalf("matches = %d", len(ms))
	}

	m, ok, wrapped := Next(ms, buffer.Position{Line: 0, Col: 0})
	if !ok || wrapped || m.Start != (buffer.Position{Line: 0, Col: 3}) {
		t.Fatalf("Next from start = %+v ok=%v wrapped=%v", m, ok, wrapped)
	}
	m, ok, wrapped = Next(ms, buffer.Position{Line: 1, Col: 2})
	if !ok || !wrapped || m.Start != (buffer.Position{Line: 0, Col: 0}) {
		t.Fatalf("Next past end should wrap: %+v wrapped=%v", m, wrapped)
	}
	m, ok, wrapped = Prev(ms, buffer.Position{Line: 0, Col: 0})
	if !ok || !wrapped || m.Start != (buffer.Position{Line: 1, Col: 2}) {
		t.Fatalf("Prev from start should wrap: %+v wrapped=%v", m, wrapped)
	}
}

func TestCaseInsensitiveRegex(t *testing.T) {
	q, _ := Compile("hello", Options{Regex: true})
	ms := q.FindAll(buf("HELLO\n"))
	if len(ms) != 1 {
		t.Fatalf("case-insensitive regex should match, got %d", len(ms))
	}
}
