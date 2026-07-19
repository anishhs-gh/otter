package editor

import (
	"testing"

	"github.com/anishhs-gh/otter/internal/buffer"
)

func ed(content string) *Editor {
	b := buffer.New()
	b.SetContent(content)
	return New(b)
}

func mustText(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := e.Buf.String(); got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func mustCursor(t *testing.T, e *Editor, line, col int) {
	t.Helper()
	if e.Cursor != (buffer.Position{Line: line, Col: col}) {
		t.Fatalf("cursor = %v, want {%d %d}", e.Cursor, line, col)
	}
}

func TestTypingAndUndoGroups(t *testing.T) {
	e := ed("")
	for _, r := range "hello" {
		e.InsertRune(r)
	}
	mustText(t, e, "hello\n")
	mustCursor(t, e, 0, 5)
	e.Undo()
	// A run of typing undoes as one group.
	mustText(t, e, "")
	mustCursor(t, e, 0, 0)
	e.Redo()
	mustText(t, e, "hello\n")
	mustCursor(t, e, 0, 5)
}

func TestMovementBreaksCoalescing(t *testing.T) {
	e := ed("")
	e.InsertRune('a')
	e.InsertRune('b')
	e.MoveLeft(false)
	e.MoveRight(false)
	e.InsertRune('c')
	e.Undo()
	mustText(t, e, "ab\n")
	e.Undo()
	mustText(t, e, "")
}

func TestNewlineAutoIndent(t *testing.T) {
	e := ed("    indented\n")
	e.Cursor = buffer.Position{Line: 0, Col: 12}
	e.InsertNewline()
	mustText(t, e, "    indented\n    \n")
	mustCursor(t, e, 1, 4)
}

func TestNewlineExtraIndentAfterBrace(t *testing.T) {
	e := ed("func main() {\n")
	e.TabSize = 4
	e.Cursor = buffer.Position{Line: 0, Col: 13}
	e.InsertNewline()
	mustCursor(t, e, 1, 4)
	if string(e.Buf.Line(1)) != "    " {
		t.Fatalf("line 1 = %q", string(e.Buf.Line(1)))
	}
}

func TestBackspaceJoinsLines(t *testing.T) {
	e := ed("ab\ncd\n")
	e.Cursor = buffer.Position{Line: 1, Col: 0}
	e.Backspace()
	mustText(t, e, "abcd\n")
	mustCursor(t, e, 0, 2)
}

func TestBackspaceDedents(t *testing.T) {
	e := ed("        x\n")
	e.TabSize = 4
	e.Cursor = buffer.Position{Line: 0, Col: 8}
	e.Backspace()
	mustText(t, e, "    x\n")
	mustCursor(t, e, 0, 4)
}

func TestDeleteAtLineEndJoins(t *testing.T) {
	e := ed("ab\ncd\n")
	e.Cursor = buffer.Position{Line: 0, Col: 2}
	e.Delete()
	mustText(t, e, "abcd\n")
}

func TestSelectionReplace(t *testing.T) {
	e := ed("hello world\n")
	e.SetSelection(buffer.Position{Line: 0, Col: 0}, buffer.Position{Line: 0, Col: 5})
	if e.SelectedText() != "hello" {
		t.Fatalf("selected = %q", e.SelectedText())
	}
	e.InsertRune('X')
	mustText(t, e, "X world\n")
	// One undo restores both the deletion and the insert... two steps max.
	e.Undo()
	e.Undo()
	mustText(t, e, "hello world\n")
}

func TestWordMotion(t *testing.T) {
	e := ed("foo bar_baz  qux\n")
	e.MoveWordRight(false)
	mustCursor(t, e, 0, 3)
	e.MoveWordRight(false)
	mustCursor(t, e, 0, 11)
	e.MoveWordRight(false)
	mustCursor(t, e, 0, 16)
	e.MoveWordLeft(false)
	mustCursor(t, e, 0, 13)
	e.MoveWordLeft(false)
	mustCursor(t, e, 0, 4)
}

func TestDeleteWordLeft(t *testing.T) {
	e := ed("hello world\n")
	e.Cursor = buffer.Position{Line: 0, Col: 11}
	e.DeleteWordLeft()
	mustText(t, e, "hello \n")
}

func TestSmartHome(t *testing.T) {
	e := ed("    text\n")
	e.Cursor = buffer.Position{Line: 0, Col: 8}
	e.MoveHome(false)
	mustCursor(t, e, 0, 4)
	e.MoveHome(false)
	mustCursor(t, e, 0, 0)
	e.MoveHome(false)
	mustCursor(t, e, 0, 4)
}

func TestVerticalMovementKeepsVisualColumn(t *testing.T) {
	e := ed("aaaaaaaaaa\nbb\ncccccccccc\n")
	e.Cursor = buffer.Position{Line: 0, Col: 8}
	e.syncDesired()
	e.MoveVert(1, false)
	mustCursor(t, e, 1, 2) // clamped to short line
	e.MoveVert(1, false)
	mustCursor(t, e, 2, 8) // restored on long line
}

func TestVisualColWithTabsAndWideRunes(t *testing.T) {
	line := []rune("\ta日b")
	if got := VisualCol(line, 1, 4); got != 4 {
		t.Fatalf("after tab = %d, want 4", got)
	}
	if got := VisualCol(line, 3, 4); got != 7 {
		t.Fatalf("after wide rune = %d, want 7 (tab=4 + a=1 + 日=2)", got)
	}
	if got := ColFromVisual(line, 6, 4); got != 2 {
		t.Fatalf("ColFromVisual mid-wide-rune = %d, want 2", got)
	}
	if got := ColFromVisual(line, 99, 4); got != 4 {
		t.Fatalf("ColFromVisual past end = %d, want 4", got)
	}
}

func TestDeleteLine(t *testing.T) {
	e := ed("one\ntwo\nthree\n")
	e.Cursor = buffer.Position{Line: 1, Col: 2}
	text := e.DeleteLine()
	if text != "two\n" {
		t.Fatalf("deleted = %q", text)
	}
	mustText(t, e, "one\nthree\n")
	mustCursor(t, e, 1, 2)
}

func TestDeleteLastLine(t *testing.T) {
	e := ed("one\ntwo\n")
	e.Cursor = buffer.Position{Line: 1, Col: 0}
	e.DeleteLine()
	mustText(t, e, "one\n")
	e.DeleteLine()
	mustText(t, e, "")
	e.DeleteLine() // no-op on empty buffer
	mustText(t, e, "")
}

func TestDuplicateLine(t *testing.T) {
	e := ed("alpha\nbeta\n")
	e.Cursor = buffer.Position{Line: 0, Col: 3}
	e.DuplicateLine()
	mustText(t, e, "alpha\nalpha\nbeta\n")
	mustCursor(t, e, 0, 3)
}

func TestMoveLineUpDown(t *testing.T) {
	e := ed("one\ntwo\nthree\n")
	e.Cursor = buffer.Position{Line: 1, Col: 1}
	e.MoveLineUp()
	mustText(t, e, "two\none\nthree\n")
	mustCursor(t, e, 0, 1)
	e.MoveLineUp() // already at top: no-op
	mustText(t, e, "two\none\nthree\n")
	e.MoveLineDown()
	mustText(t, e, "one\ntwo\nthree\n")
	mustCursor(t, e, 1, 1)
}

func TestMoveSelectedLinesDown(t *testing.T) {
	e := ed("a\nb\nc\nd\n")
	e.SetSelection(buffer.Position{Line: 0, Col: 0}, buffer.Position{Line: 1, Col: 1})
	e.MoveLineDown()
	mustText(t, e, "c\na\nb\nd\n")
	s, en := e.Selection()
	if s.Line != 1 || en.Line != 2 {
		t.Fatalf("selection lines = %d..%d, want 1..2", s.Line, en.Line)
	}
}

func TestIndentDedentSelection(t *testing.T) {
	e := ed("aa\nbb\n")
	e.TabSize = 2
	e.SetSelection(buffer.Position{Line: 0, Col: 0}, buffer.Position{Line: 1, Col: 2})
	e.IndentSelection()
	mustText(t, e, "  aa\n  bb\n")
	e.DedentSelection()
	mustText(t, e, "aa\nbb\n")
}

func TestInsertTabAlignsToStop(t *testing.T) {
	e := ed("ab\n")
	e.TabSize = 4
	e.Cursor = buffer.Position{Line: 0, Col: 2}
	e.InsertTab()
	mustText(t, e, "ab  \n") // 2 spaces to reach column 4
	mustCursor(t, e, 0, 4)
}

func TestToggleComment(t *testing.T) {
	e := ed("code line\n")
	e.ToggleComment("//")
	mustText(t, e, "// code line\n")
	e.ToggleComment("//")
	mustText(t, e, "code line\n")
}

func TestToggleCommentSelectionMixed(t *testing.T) {
	e := ed("a\n\nb\n")
	e.SetSelection(buffer.Position{Line: 0, Col: 0}, buffer.Position{Line: 2, Col: 1})
	e.ToggleComment("#")
	// Blank line untouched; both content lines commented in one undo group.
	mustText(t, e, "# a\n\n# b\n")
	e.Undo()
	mustText(t, e, "a\n\nb\n")
}

func TestToggleCommentPreservesIndent(t *testing.T) {
	e := ed("    x := 1\n")
	e.ToggleComment("//")
	mustText(t, e, "    // x := 1\n")
	e.ToggleComment("//")
	mustText(t, e, "    x := 1\n")
}

func TestCutCopyLine(t *testing.T) {
	e := ed("one\ntwo\n")
	e.Cursor = buffer.Position{Line: 0, Col: 1}
	if got := e.CopyText(); got != "one\n" {
		t.Fatalf("CopyText = %q", got)
	}
	if got := e.Cut(); got != "one\n" {
		t.Fatalf("Cut = %q", got)
	}
	mustText(t, e, "two\n")
}

func TestPasteMultiline(t *testing.T) {
	e := ed("start\n")
	e.Cursor = buffer.Position{Line: 0, Col: 5}
	e.InsertText("\r\nwindows\r\nlines")
	mustText(t, e, "start\nwindows\nlines\n")
	e.Undo()
	mustText(t, e, "start\n")
}

func TestTrimTrailingWhitespace(t *testing.T) {
	e := ed("a  \nb\t\nc\n")
	e.TrimTrailingWhitespace()
	mustText(t, e, "a\nb\nc\n")
	e.Undo()
	mustText(t, e, "a  \nb\t\nc\n")
}

func TestSetContentPreservingCursor(t *testing.T) {
	e := ed("x=1\ny=2\n")
	e.Cursor = buffer.Position{Line: 1, Col: 2}
	e.SetContentPreservingCursor("x = 1\ny = 2\n")
	mustText(t, e, "x = 1\ny = 2\n")
	mustCursor(t, e, 1, 2)
	e.Undo()
	mustText(t, e, "x=1\ny=2\n")
}

func TestMatchBracket(t *testing.T) {
	e := ed("func(a, [b, c]) {\n}\n")
	e.Cursor = buffer.Position{Line: 0, Col: 4} // on '('
	p, ok := e.MatchBracket()
	if !ok || p != (buffer.Position{Line: 0, Col: 14}) {
		t.Fatalf("match ( = %v %v", p, ok)
	}
	e.Cursor = buffer.Position{Line: 1, Col: 0} // on closing '}'
	p, ok = e.MatchBracket()
	if !ok || p != (buffer.Position{Line: 0, Col: 16}) {
		t.Fatalf("match } = %v %v", p, ok)
	}
	e.Cursor = buffer.Position{Line: 0, Col: 6} // on ',', not a bracket
	if _, ok := e.MatchBracket(); ok {
		t.Fatal("no bracket expected")
	}
}

func TestReadOnlyBlocksEdits(t *testing.T) {
	e := ed("locked\n")
	e.Buf.ReadOnly = true
	e.InsertRune('x')
	e.Backspace()
	e.Delete()
	e.DeleteLine()
	e.InsertText("nope")
	mustText(t, e, "locked\n")
}

func TestWordAtDoubleClick(t *testing.T) {
	e := ed("hello wörld\n")
	s, en := e.WordAt(buffer.Position{Line: 0, Col: 8})
	if s.Col != 6 || en.Col != 11 {
		t.Fatalf("WordAt = %d..%d, want 6..11", s.Col, en.Col)
	}
}

func TestCommentPrefixTable(t *testing.T) {
	cases := map[string]string{
		"Go": "//", "Python": "#", "SQL": "--", "Bash": "#",
		"JavaScript": "//", "YAML": "#", "Lua": "--", "Unknown Lang": "",
	}
	for lang, want := range cases {
		if got := CommentPrefix(lang); got != want {
			t.Errorf("CommentPrefix(%q) = %q, want %q", lang, got, want)
		}
	}
}
