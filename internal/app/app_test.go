package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/anishhs-gh/otter/internal/config"
	"github.com/gdamore/tcell/v2"
)

// newTestApp builds an App on a simulation screen with the given files open.
func newTestApp(t *testing.T, paths ...string) (*App, tcell.SimulationScreen) {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	cfg := config.Default()
	cfg.GitIntegration = false // keep tests hermetic
	a, err := New(scr, cfg, Options{}, paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scr.Fini)
	return a, scr
}

func key(a *App, k tcell.Key, r rune, m tcell.ModMask) {
	a.handleEvent(tcell.NewEventKey(k, r, m))
}

func typeString(a *App, s string) {
	for _, r := range s {
		if r == '\n' {
			key(a, tcell.KeyEnter, 0, 0)
		} else {
			key(a, tcell.KeyRune, r, 0)
		}
	}
}

// screenText renders and returns the visible screen as a string.
func screenText(a *App, scr tcell.SimulationScreen) string {
	a.draw()
	cells, w, h := scr.GetContents()
	var sb strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) > 0 {
				sb.WriteRune(c.Runes[0])
			} else {
				sb.WriteByte(' ')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestTypeAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.txt")
	a, _ := newTestApp(t, path)

	typeString(a, "hello otter")
	key(a, tcell.KeyEnter, 0, 0)
	typeString(a, "second line")
	key(a, tcell.KeyCtrlS, 0, 0)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello otter\nsecond line\n" {
		t.Fatalf("saved = %q", data)
	}
	if a.curTab().ed.Buf.Modified() {
		t.Fatal("buffer should be clean after save")
	}
}

func TestRenderShowsContentAndLineNumbers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shown.go")
	os.WriteFile(path, []byte("package main\n\nfunc main() {}\n"), 0o644)
	a, scr := newTestApp(t, path)

	out := screenText(a, scr)
	if !strings.Contains(out, "package main") {
		t.Fatalf("screen missing file content:\n%s", out)
	}
	if !strings.Contains(out, " 1 ") {
		t.Fatalf("screen missing line numbers:\n%s", out)
	}
	if !strings.Contains(out, "shown.go") {
		t.Fatalf("status bar missing filename:\n%s", out)
	}
	if !strings.Contains(out, "Go") {
		t.Fatalf("status bar missing language:\n%s", out)
	}
}

func TestSearchSelectsAndNavigates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.txt")
	os.WriteFile(path, []byte("alpha\nneedle one\nbeta\nneedle two\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlF, 0, 0)
	typeString(a, "needle")
	key(a, tcell.KeyEscape, 0, 0) // Esc accepts in place at the first match

	ed := a.curTab().ed
	s, e := ed.Selection()
	if s != (buffer.Position{Line: 1, Col: 0}) || e != (buffer.Position{Line: 1, Col: 6}) {
		t.Fatalf("first match selection = %v..%v", s, e)
	}

	key(a, tcell.KeyF3, 0, 0)
	s, _ = ed.Selection()
	if s.Line != 3 {
		t.Fatalf("F3 should jump to line 3, got %d", s.Line)
	}
	// Wraps back around.
	key(a, tcell.KeyF3, 0, 0)
	s, _ = ed.Selection()
	if s.Line != 1 {
		t.Fatalf("F3 should wrap to line 1, got %d", s.Line)
	}
}

func TestSearchCancelRestoresCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.txt")
	os.WriteFile(path, []byte("aaa\nbbb\nccc\n"), 0o644)
	a, _ := newTestApp(t, path)
	ed := a.curTab().ed

	key(a, tcell.KeyCtrlF, 0, 0)
	typeString(a, "ccc")
	if ed.Cursor.Line != 2 {
		t.Fatalf("incremental search should move cursor, at line %d", ed.Cursor.Line)
	}
	key(a, tcell.KeyCtrlQ, 0, 0)
	if ed.Cursor != (buffer.Position{Line: 0, Col: 0}) {
		t.Fatalf("Ctrl+Q should restore cursor, got %v", ed.Cursor)
	}
}

func TestReplaceAllAndUndo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.txt")
	os.WriteFile(path, []byte("cat dog cat\ncat\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlR, 0, 0) // replace
	typeString(a, "cat")
	key(a, tcell.KeyEnter, 0, 0)
	typeString(a, "fox")
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modeReplace {
		t.Fatalf("mode = %v, want modeReplace", a.mode)
	}
	key(a, tcell.KeyRune, 'a', 0) // replace all

	got := a.curTab().ed.Buf.String()
	if got != "fox dog fox\nfox\n" {
		t.Fatalf("after replace all = %q", got)
	}
	// All replacements undo as one group.
	a.curTab().ed.Undo()
	if got := a.curTab().ed.Buf.String(); got != "cat dog cat\ncat\n" {
		t.Fatalf("after undo = %q", got)
	}
}

func TestReplaceStepwiseYesNo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.txt")
	os.WriteFile(path, []byte("x1 x2 x3\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlR, 0, 0)
	typeString(a, "x")
	key(a, tcell.KeyEnter, 0, 0)
	typeString(a, "y")
	key(a, tcell.KeyEnter, 0, 0)

	key(a, tcell.KeyRune, 'y', 0) // replace x1's x
	key(a, tcell.KeyRune, 'n', 0) // skip x2's x
	key(a, tcell.KeyRune, 'y', 0) // replace x3's x

	if got := a.curTab().ed.Buf.String(); got != "y1 x2 y3\n" {
		t.Fatalf("after y/n/y = %q", got)
	}
	if a.mode != modeNormal {
		t.Fatalf("replace should end after last match, mode = %v", a.mode)
	}
}

func TestCommandPaletteRunsCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.txt")
	os.WriteFile(path, []byte("only line\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlP, 0, 0)
	if a.mode != modeList {
		t.Fatal("palette should open a list")
	}
	typeString(a, "duplicate")
	key(a, tcell.KeyEnter, 0, 0)

	if got := a.curTab().ed.Buf.String(); got != "only line\nonly line\n" {
		t.Fatalf("palette Duplicate Line failed: %q", got)
	}
}

func TestGoToLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "g.txt")
	os.WriteFile(path, []byte(strings.Repeat("line\n", 100)), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlG, 0, 0)
	typeString(a, "42")
	key(a, tcell.KeyEnter, 0, 0)
	if a.curTab().ed.Cursor.Line != 41 {
		t.Fatalf("cursor line = %d, want 41", a.curTab().ed.Cursor.Line)
	}
}

func TestTabsOpenSwitchClose(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.txt")
	p2 := filepath.Join(dir, "two.txt")
	os.WriteFile(p1, []byte("1\n"), 0o644)
	os.WriteFile(p2, []byte("2\n"), 0o644)
	a, _ := newTestApp(t, p1, p2)

	if len(a.tabs) != 2 || a.cur != 1 {
		t.Fatalf("tabs = %d, cur = %d", len(a.tabs), a.cur)
	}
	key(a, tcell.KeyPgUp, 0, tcell.ModCtrl)
	if a.cur != 0 {
		t.Fatalf("Ctrl+PgUp should switch to tab 0, cur = %d", a.cur)
	}
	key(a, tcell.KeyCtrlW, 0, 0)
	if len(a.tabs) != 1 {
		t.Fatalf("Ctrl+W should close clean tab, tabs = %d", len(a.tabs))
	}
}

func TestOpeningSameFileFocusesExistingTab(t *testing.T) {
	path := filepath.Join(t.TempDir(), "same.txt")
	os.WriteFile(path, []byte("x\n"), 0o644)
	a, _ := newTestApp(t, path)
	if err := a.openFile(path, "", false); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 1 {
		t.Fatalf("duplicate open created a new tab: %d", len(a.tabs))
	}
}

func TestQuitPromptsOnUnsavedChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.txt")
	a, _ := newTestApp(t, path)

	typeString(a, "unsaved")
	key(a, tcell.KeyCtrlQ, 0, 0)
	if a.quit {
		t.Fatal("must not quit with unsaved changes")
	}
	if a.mode != modeConfirm {
		t.Fatalf("mode = %v, want modeConfirm", a.mode)
	}
	key(a, tcell.KeyRune, 'n', 0) // discard
	if !a.quit {
		t.Fatal("should quit after discarding")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file must not exist after discard")
	}
}

func TestQuitSavesOnYes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "y.txt")
	a, _ := newTestApp(t, path)

	typeString(a, "keep me")
	key(a, tcell.KeyCtrlQ, 0, 0)
	key(a, tcell.KeyRune, 'y', 0)
	if !a.quit {
		t.Fatal("should quit after saving")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep me\n" {
		t.Fatalf("file = %q, err = %v", data, err)
	}
}

func TestMouseClickMovesCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.txt")
	os.WriteFile(path, []byte("first line\nsecond line\nthird\n"), 0o644)
	a, scr := newTestApp(t, path)
	_ = screenText(a, scr) // establish layout

	gx := a.gutterWidth()
	// Row 0 is the (always-visible) tab bar, so text line 1 sits at y=2.
	a.handleEvent(tcell.NewEventMouse(gx+3, 2, tcell.ButtonPrimary, 0))
	if a.curTab().ed.Cursor != (buffer.Position{Line: 1, Col: 3}) {
		t.Fatalf("cursor = %v, want line 1 col 3", a.curTab().ed.Cursor)
	}
	a.handleEvent(tcell.NewEventMouse(gx+3, 2, tcell.ButtonNone, 0))
}

func TestBracketedPasteInsertsBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.txt")
	a, _ := newTestApp(t, path)

	a.handleEvent(tcell.NewEventPaste(true))
	typeString(a, "if x:\n    y = 1")
	a.handleEvent(tcell.NewEventPaste(false))

	// Auto-indent must not fire during paste: text lands verbatim.
	if got := a.curTab().ed.Buf.String(); got != "if x:\n    y = 1\n" {
		t.Fatalf("pasted = %q", got)
	}
}

func TestBrowserTreeExpandOpenAndNewFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "readme.md"), []byte("x"), 0o644)

	a, _ := newTestApp(t, dir)
	if a.mode != modeList {
		t.Fatal("opening a directory should open the browser")
	}
	labels := func() string {
		var sb strings.Builder
		for _, it := range a.list.items {
			sb.WriteString(it.label + ",")
		}
		return sb.String()
	}
	l := labels()
	if !strings.Contains(l, "New File…") || !strings.Contains(l, "..") {
		t.Fatalf("browser must lead with + and ..: %s", l)
	}
	if !strings.Contains(l, "▸ src/") || !strings.Contains(l, "readme.md") {
		t.Fatalf("browser should list the directory: %s", l)
	}
	if strings.Contains(l, ".git") {
		t.Fatalf(".git must be hidden: %s", l)
	}
	if strings.Contains(l, "main.go") {
		t.Fatalf("collapsed folder must hide children: %s", l)
	}

	// Enter on the folder expands it in place.
	for fi, idx := range a.list.filtered {
		if a.list.items[idx].isDir && strings.Contains(a.list.items[idx].label, "src") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modeList {
		t.Fatal("expanding a folder should keep the browser open")
	}
	if l := labels(); !strings.Contains(l, "▾ src/") || !strings.Contains(l, "main.go") {
		t.Fatalf("expanded folder should reveal children: %s", l)
	}

	// Enter on the revealed file opens it.
	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "main.go") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyEnter, 0, 0)
	if a.curTab().ed.Buf.Name() != "main.go" {
		t.Fatalf("browser opened %q", a.curTab().ed.Buf.Name())
	}

	// + New File creates on disk and opens a tab; the prompt pre-fills the
	// last-opened folder (src/ was expanded above).
	key(a, tcell.KeyCtrlO, 0, 0)
	a.list.sel = 0
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modePrompt {
		t.Fatal("+ should prompt for a filename")
	}
	if got := string(a.prompt.input); got != "src/" {
		t.Fatalf("new-file prompt should pre-fill last folder, got %q", got)
	}
	key(a, tcell.KeyCtrlU, 0, 0) // clear: create at the root instead
	typeString(a, "notes.txt")
	key(a, tcell.KeyEnter, 0, 0)
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("new file should exist on disk")
	}
	if a.curTab().ed.Buf.Name() != "notes.txt" {
		t.Fatalf("new file should be open, got %q", a.curTab().ed.Buf.Name())
	}
}

func TestBrowserMouseClickAndDragMove(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "move.txt"), []byte("m"), 0o644)

	a, scr := newTestApp(t, dir)
	screenText(a, scr) // populate listBox geometry

	rowY := func(substr string) int {
		for fi, idx := range a.list.filtered {
			if strings.Contains(a.list.items[idx].label, substr) {
				return a.listBox.y + 2 + fi - a.list.top
			}
		}
		t.Fatalf("row %q not found", substr)
		return 0
	}
	x := a.listBox.x + 2

	// Drag move.txt onto sub/ and release: the file moves.
	mouse(a, x, rowY("move.txt"), tcell.ButtonPrimary)
	mouse(a, x, rowY("sub"), tcell.ButtonPrimary) // drag
	mouse(a, x, rowY("sub"), 0)                   // drop
	if _, err := os.Stat(filepath.Join(dir, "sub", "move.txt")); err != nil {
		t.Fatal("drag should move the file into sub/")
	}
	if a.mode != modeList {
		t.Fatal("browser should stay open after a move")
	}

	// Click the moved file (inside the now-expanded folder) to open it.
	screenText(a, scr)
	y := rowY("move.txt")
	mouse(a, x, y, tcell.ButtonPrimary)
	mouse(a, x, y, 0)
	if a.mode != modeNormal || a.curTab().ed.Buf.Name() != "move.txt" {
		t.Fatalf("click should open the file, mode=%v name=%q", a.mode, a.curTab().ed.Buf.Name())
	}
}

func TestTabBarPlusOpensNewTab(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.txt")
	p2 := filepath.Join(dir, "b.txt")
	os.WriteFile(p1, []byte("a"), 0o644)
	os.WriteFile(p2, []byte("b"), 0o644)
	a, scr := newTestApp(t, p1, p2)

	screenText(a, scr)
	if a.plusX0 < 0 {
		t.Fatal("tab bar should draw a + button")
	}
	mouse(a, a.plusX0+1, 0, tcell.ButtonPrimary)
	mouse(a, a.plusX0+1, 0, 0)
	if len(a.tabs) != 3 {
		t.Fatalf("+ should open a new tab, have %d", len(a.tabs))
	}
}

func TestFuzzyScoreOrdering(t *testing.T) {
	s1, ok1 := fuzzyScore("main", "src/main.go")
	s2, ok2 := fuzzyScore("main", "domain_utils.py")
	if !ok1 || !ok2 {
		t.Fatal("both should match")
	}
	if s1 <= s2 {
		t.Fatalf("word-start match should outrank scattered match: %d vs %d", s1, s2)
	}
	if _, ok := fuzzyScore("zzz", "main.go"); ok {
		t.Fatal("zzz should not match main.go")
	}
}

func TestToggleCommentViaKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlUnderscore, 0, 0)
	if got := a.curTab().ed.Buf.String(); got != "// package main\n" {
		t.Fatalf("toggle comment = %q", got)
	}
	key(a, tcell.KeyCtrlUnderscore, 0, 0)
	if got := a.curTab().ed.Buf.String(); got != "package main\n" {
		t.Fatalf("untoggle comment = %q", got)
	}
}

func TestReadOnlyFlagBlocksTyping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ro.txt")
	os.WriteFile(path, []byte("locked\n"), 0o644)
	scr := tcell.NewSimulationScreen("UTF-8")
	scr.Init()
	scr.SetSize(80, 24)
	cfg := config.Default()
	cfg.GitIntegration = false
	a, err := New(scr, cfg, Options{ReadOnly: true}, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scr.Fini)

	typeString(a, "nope")
	if got := a.curTab().ed.Buf.String(); got != "locked\n" {
		t.Fatalf("read-only buffer was modified: %q", got)
	}
}

func TestUndoRedoKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "u.txt")
	a, _ := newTestApp(t, path)
	typeString(a, "abc")
	key(a, tcell.KeyCtrlZ, 0, 0)
	if got := a.curTab().ed.Buf.String(); got != "" {
		t.Fatalf("undo = %q", got)
	}
	key(a, tcell.KeyCtrlY, 0, 0)
	if got := a.curTab().ed.Buf.String(); got != "abc\n" {
		t.Fatalf("redo = %q", got)
	}
}

func TestSelectionShiftArrowsAndCutPaste(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sel.txt")
	os.WriteFile(path, []byte("hello world\n"), 0o644)
	a, _ := newTestApp(t, path)
	ed := a.curTab().ed

	for i := 0; i < 5; i++ {
		key(a, tcell.KeyRight, 0, tcell.ModShift)
	}
	if ed.SelectedText() != "hello" {
		t.Fatalf("selected = %q", ed.SelectedText())
	}
	key(a, tcell.KeyCtrlX, 0, 0)
	if got := ed.Buf.String(); got != " world\n" {
		t.Fatalf("after cut = %q", got)
	}
	key(a, tcell.KeyCtrlV, 0, 0)
	// Paste restores from the internal register even without a system tool.
	got := ed.Buf.String()
	if got != "hello world\n" && !strings.HasSuffix(got, " world\n") {
		t.Fatalf("after paste = %q", got)
	}
}

func TestHelpScreenOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.txt")
	a, scr := newTestApp(t, path)
	key(a, tcell.KeyF1, 0, 0)
	out := screenText(a, scr)
	// Check a line near the top: taller sections may be below the fold.
	if !strings.Contains(out, "undo / redo") {
		t.Fatalf("help screen missing content:\n%s", out)
	}
	key(a, tcell.KeyEscape, 0, 0)
	if a.mode != modeNormal {
		t.Fatal("Esc should close help")
	}
}

func TestStatusBarShowsCursorPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "st.txt")
	os.WriteFile(path, []byte("abc\ndef\n"), 0o644)
	a, scr := newTestApp(t, path)
	key(a, tcell.KeyDown, 0, 0)
	key(a, tcell.KeyRight, 0, 0)
	out := screenText(a, scr)
	if !strings.Contains(out, "Ln 2, Col 2") {
		t.Fatalf("status bar missing position:\n%s", out)
	}
}

func TestLongLineHorizontalScroll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.txt")
	os.WriteFile(path, []byte(strings.Repeat("x", 200)+"END\n"), 0o644)
	a, scr := newTestApp(t, path)

	key(a, tcell.KeyEnd, 0, 0)
	out := screenText(a, scr)
	if !strings.Contains(out, "END") {
		t.Fatalf("cursor at EOL should scroll the view to show END:\n%s", out)
	}
}

func TestUnicodeTypingAndRendering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "uni.txt")
	a, scr := newTestApp(t, path)
	typeString(a, "héllo 日本語 →")
	out := screenText(a, scr)
	// Wide runes span two screen cells, so check pieces rather than the
	// contiguous string.
	for _, piece := range []string{"héllo", "日", "本", "語", "→"} {
		if !strings.Contains(out, piece) {
			t.Fatalf("unicode %q not rendered:\n%s", piece, out)
		}
	}
	key(a, tcell.KeyCtrlS, 0, 0)
	// Save prompts for a name since the buffer has a path already? It has path.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "héllo 日本語 →\n" {
		t.Fatalf("saved = %q", data)
	}
}

func TestSaveAsPromptForUnnamedBuffer(t *testing.T) {
	a, _ := newTestApp(t)
	typeString(a, "content")
	key(a, tcell.KeyCtrlS, 0, 0)
	if a.mode != modePrompt {
		t.Fatal("unnamed buffer save should prompt for a name")
	}
	path := filepath.Join(t.TempDir(), "named.txt")
	typeString(a, path)
	key(a, tcell.KeyEnter, 0, 0)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "content\n" {
		t.Fatalf("file = %q, err = %v", data, err)
	}
}

func TestBackspaceAndDeleteKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.txt")
	os.WriteFile(path, []byte("abcd\n"), 0o644)
	a, _ := newTestApp(t, path)
	ed := a.curTab().ed
	ed.Cursor = buffer.Position{Line: 0, Col: 2}

	// 0x7f, the code most terminals send for Backspace.
	key(a, tcell.KeyBackspace2, 0, 0)
	if got := string(ed.Buf.Line(0)); got != "acd" {
		t.Fatalf("after 0x7f backspace: line = %q", got)
	}

	// 0x08, which some terminals (notably over SSH) send for Backspace.
	// tcell reports it as KeyBackspace, aliased to KeyCtrlH — it must
	// delete a rune, not open the replace prompt.
	key(a, tcell.KeyBackspace, 0, 0)
	if got := string(ed.Buf.Line(0)); got != "cd" {
		t.Fatalf("after 0x08 backspace: line = %q", got)
	}
	if a.mode != modeNormal {
		t.Fatalf("0x08 backspace left normal mode (mode = %v)", a.mode)
	}

	// Forward delete removes the rune under the cursor.
	key(a, tcell.KeyDelete, 0, 0)
	if got := string(ed.Buf.Line(0)); got != "d" {
		t.Fatalf("after forward delete: line = %q", got)
	}

	// Replace is reachable only via Ctrl+R.
	key(a, tcell.KeyCtrlR, 0, 0)
	if a.mode != modePrompt {
		t.Fatalf("Ctrl+R should open the replace prompt (mode = %v)", a.mode)
	}
}

// --- cross-platform key layers (ctrl+shift forgiveness) ---

func TestCtrlShiftLetterRunsCtrlCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	os.WriteFile(path, []byte("one\n"), 0o644)
	a, _ := newTestApp(t, path)

	// Modern keyboard protocols deliver Ctrl+Shift+D as a rune with mods.
	key(a, tcell.KeyRune, 'D', tcell.ModCtrl|tcell.ModShift)
	if got := a.curTab().ed.Buf.String(); got != "one\none\n" {
		t.Fatalf("Ctrl+Shift+D should duplicate line, buffer = %q", got)
	}
	// Lowercase rune form (kitty sends the base rune).
	key(a, tcell.KeyRune, 'z', tcell.ModCtrl)
	if got := a.curTab().ed.Buf.String(); got != "one\n" {
		t.Fatalf("Ctrl+Z rune form should undo, buffer = %q", got)
	}
}

func TestCtrlShiftNeverInsertsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	os.WriteFile(path, []byte("abc\n"), 0o644)
	a, _ := newTestApp(t, path)

	for r := 'a'; r <= 'z'; r++ {
		key(a, tcell.KeyRune, r, tcell.ModCtrl|tcell.ModShift)
	}
	// Close any prompt/list/help a command legitimately opened.
	for a.mode != modeNormal {
		key(a, tcell.KeyEscape, 0, 0)
	}
	for a.curTab().ed.Buf.Modified() {
		if !a.curTab().ed.Undo() {
			break
		}
	}
	if got := a.curTab().ed.Buf.String(); got != "abc\n" {
		t.Fatalf("ctrl+shift letters must never type text, buffer = %q", got)
	}
}

func TestAltFindNextPrevAndWordJump(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.txt")
	os.WriteFile(path, []byte("needle one\nplain\nneedle two\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlF, 0, 0)
	typeString(a, "needle")
	key(a, tcell.KeyEscape, 0, 0) // Esc keeps the first match selected

	key(a, tcell.KeyRune, 'n', tcell.ModAlt) // Alt+N → next match (line 2)
	if l := a.curTab().ed.Cursor.Line; l != 2 {
		t.Fatalf("Alt+N should land on line 2, got %d", l)
	}
	key(a, tcell.KeyRune, 'p', tcell.ModAlt) // Alt+P → back to line 0
	if l := a.curTab().ed.Cursor.Line; l != 0 {
		t.Fatalf("Alt+P should land on line 0, got %d", l)
	}

	// Alt+F / Alt+B word jump; Alt+> / Alt+< document end/start.
	key(a, tcell.KeyEscape, 0, 0)
	key(a, tcell.KeyRune, 'f', tcell.ModAlt)
	if c := a.curTab().ed.Cursor.Col; c == 0 {
		t.Fatal("Alt+F should move right by a word")
	}
	before := a.curTab().ed.Cursor.Col
	key(a, tcell.KeyRune, 'b', tcell.ModAlt)
	if c := a.curTab().ed.Cursor.Col; c >= before {
		t.Fatalf("Alt+B should move left by a word, col %d -> %d", before, c)
	}
	key(a, tcell.KeyRune, '>', tcell.ModAlt)
	if l := a.curTab().ed.Cursor.Line; l != a.curTab().ed.Buf.LineCount()-1 {
		t.Fatalf("Alt+> should reach document end, got line %d", l)
	}
	key(a, tcell.KeyRune, '<', tcell.ModAlt)
	if p := a.curTab().ed.Cursor; p.Line != 0 || p.Col != 0 {
		t.Fatalf("Alt+< should reach document start, got %v", p)
	}
}

func TestSearchPromptArrowsStepMatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.txt")
	os.WriteFile(path, []byte("needle a\nplain\nneedle b\nneedle c\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlF, 0, 0)
	typeString(a, "needle")
	// Prompt stays open while ↓/↑ hop matches.
	key(a, tcell.KeyDown, 0, 0)
	if a.mode != modePrompt {
		t.Fatal("down arrow should not close the find prompt")
	}
	if l := a.curTab().ed.Cursor.Line; l != 2 {
		t.Fatalf("first ↓ should select match on line 2, got %d", l)
	}
	key(a, tcell.KeyDown, 0, 0)
	if l := a.curTab().ed.Cursor.Line; l != 3 {
		t.Fatalf("second ↓ should select match on line 3, got %d", l)
	}
	key(a, tcell.KeyUp, 0, 0)
	if l := a.curTab().ed.Cursor.Line; l != 2 {
		t.Fatalf("↑ should step back to line 2, got %d", l)
	}
	// Enter also steps (browser-style) and keeps the prompt open.
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modePrompt {
		t.Fatal("enter should keep the find prompt open")
	}
	if l := a.curTab().ed.Cursor.Line; l != 3 {
		t.Fatalf("enter should step to line 3, got %d", l)
	}
	// Esc closes and keeps the current spot.
	key(a, tcell.KeyEscape, 0, 0)
	if a.mode != modeNormal {
		t.Fatal("esc should close the prompt")
	}
	if l := a.curTab().ed.Cursor.Line; l != 3 {
		t.Fatalf("cursor should stay on line 3 after Esc, got %d", l)
	}
	// Ctrl+Q after reopening cancels back to where the search began.
	key(a, tcell.KeyCtrlF, 0, 0)
	key(a, tcell.KeyDown, 0, 0)
	key(a, tcell.KeyCtrlQ, 0, 0)
	if l := a.curTab().ed.Cursor.Line; l != 3 {
		t.Fatalf("ctrl+q should restore cursor to line 3, got %d", l)
	}
}

func TestReplacePromptArrowsPickStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.txt")
	os.WriteFile(path, []byte("aa\naa\naa\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyCtrlR, 0, 0)
	typeString(a, "aa")
	key(a, tcell.KeyDown, 0, 0) // step to the match on line 1
	key(a, tcell.KeyEnter, 0, 0)
	typeString(a, "bb")
	key(a, tcell.KeyEnter, 0, 0)
	key(a, tcell.KeyRune, 'y', 0) // replace line 1's match only
	key(a, tcell.KeyRune, 'q', 0)
	if got := a.curTab().ed.Buf.String(); got != "aa\nbb\naa\n" {
		t.Fatalf("stepped replace should start at line 1, buffer = %q", got)
	}
}

// --- scrollbars & tab close button ---

func mouse(a *App, x, y int, btns tcell.ButtonMask) {
	a.handleEvent(tcell.NewEventMouse(x, y, btns, 0))
}

func TestVerticalScrollbarDrawsAndDrags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.txt")
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	os.WriteFile(path, []byte(sb.String()), 0o644)
	a, scr := newTestApp(t, path)

	out := screenText(a, scr)
	if !strings.Contains(out, "█") {
		t.Fatalf("expected scrollbar thumb on screen:\n%s", out)
	}
	if !a.vbarOn {
		t.Fatal("vertical scrollbar should be on for a 200-line file")
	}
	// Click near the bottom of the bar jumps deep into the file.
	mouse(a, 79, 22, tcell.ButtonPrimary)
	mouse(a, 79, 22, 0) // release
	if a.curTab().ed.ScrollY < 100 {
		t.Fatalf("scrollbar click should jump far down, ScrollY = %d", a.curTab().ed.ScrollY)
	}
	// The view must not snap back to the cursor on the next draw.
	screenText(a, scr)
	if a.curTab().ed.ScrollY < 100 {
		t.Fatalf("view snapped back after draw, ScrollY = %d", a.curTab().ed.ScrollY)
	}
	// Typing returns the view to the cursor.
	key(a, tcell.KeyRune, 'x', 0)
	screenText(a, scr)
	if a.curTab().ed.ScrollY > 10 {
		t.Fatalf("typing should snap view back to cursor, ScrollY = %d", a.curTab().ed.ScrollY)
	}
}

func TestWheelScrollSticksAwayFromCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.txt")
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	os.WriteFile(path, []byte(sb.String()), 0o644)
	a, scr := newTestApp(t, path)

	mouse(a, 10, 10, tcell.WheelDown)
	screenText(a, scr)
	if got := a.curTab().ed.ScrollY; got != 3 {
		t.Fatalf("wheel scroll should stick (cursor stays at top), ScrollY = %d", got)
	}
}

func TestHorizontalScrollbarAppears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wide.txt")
	os.WriteFile(path, []byte(strings.Repeat("wide ", 40)+"\nshort\n"), 0o644)
	a, scr := newTestApp(t, path)

	screenText(a, scr)
	if !a.hbarOn {
		t.Fatal("horizontal scrollbar should be on for a 200-column line")
	}
	// Click near the right end of the track scrolls right.
	mouse(a, 78, 22, tcell.ButtonPrimary)
	mouse(a, 78, 22, 0)
	if a.curTab().ed.ScrollX == 0 {
		t.Fatal("horizontal scrollbar click should scroll right")
	}
}

func TestTabCloseButton(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.txt")
	p2 := filepath.Join(dir, "b.txt")
	os.WriteFile(p1, []byte("a\n"), 0o644)
	os.WriteFile(p2, []byte("b\n"), 0o644)
	a, scr := newTestApp(t, p1, p2)

	out := screenText(a, scr) // populates tabHitRegions
	if !strings.Contains(out, "×") {
		t.Fatalf("tab bar should show close buttons:\n%s", out)
	}
	if len(a.tabHitRegions) != 2 {
		t.Fatalf("expected 2 tab hit regions, got %d", len(a.tabHitRegions))
	}
	closed := a.tabHitRegions[0]
	mouse(a, closed.closeX0, 0, tcell.ButtonPrimary)
	mouse(a, closed.closeX0, 0, 0)
	if len(a.tabs) != 1 {
		t.Fatalf("clicking × should close the tab, %d tabs left", len(a.tabs))
	}
	if a.curTab().ed.Buf.Name() != "b.txt" {
		t.Fatalf("wrong tab closed, current = %s", a.curTab().ed.Buf.Name())
	}
}

// --- auto-pairs, scoping, back navigation, theme preview ---

func TestAutoPairsTyping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.js")
	os.WriteFile(path, []byte("\n"), 0o644)
	a, _ := newTestApp(t, path)
	ed := a.curTab().ed

	key(a, tcell.KeyRune, '(', 0)
	if got := string(ed.Buf.Line(0)); got != "()" {
		t.Fatalf("( should auto-close, line = %q", got)
	}
	if ed.Cursor.Col != 1 {
		t.Fatalf("cursor should sit inside the pair, col = %d", ed.Cursor.Col)
	}
	key(a, tcell.KeyRune, ')', 0) // type-over, not a second closer
	if got := string(ed.Buf.Line(0)); got != "()" {
		t.Fatalf(") should skip over the closer, line = %q", got)
	}
	if ed.Cursor.Col != 2 {
		t.Fatalf("cursor should be past the pair, col = %d", ed.Cursor.Col)
	}
	// Backspace inside an empty pair removes both halves.
	key(a, tcell.KeyRune, '{', 0)
	key(a, tcell.KeyBackspace2, 0, 0)
	if got := string(ed.Buf.Line(0)); got != "()" {
		t.Fatalf("backspace should delete the empty pair, line = %q", got)
	}
	// Quotes pair at safe spots, but not inside a word (apostrophe).
	key(a, tcell.KeyRune, '"', 0)
	if got := string(ed.Buf.Line(0)); got != "()\"\"" {
		t.Fatalf("quote should pair at EOL, line = %q", got)
	}
	key(a, tcell.KeyEscape, 0, 0)
	ed.MoveDocEnd(false)
	key(a, tcell.KeyRune, 'x', 0)
	key(a, tcell.KeyRune, '\'', 0)
	if got := string(ed.Buf.Line(0)); !strings.HasSuffix(got, "x'") {
		t.Fatalf("apostrophe after a word must not pair, line = %q", got)
	}
	// Wrapping: put "abc" on a fresh line, select it, and type ( .
	ed.ClearSelection()
	ed.MoveDocEnd(false)
	key(a, tcell.KeyEnter, 0, 0)
	line := ed.Cursor.Line
	ed.InsertText("abc")
	ed.SetSelection(buffer.Position{Line: line, Col: 0}, buffer.Position{Line: line, Col: 3})
	key(a, tcell.KeyRune, '(', 0)
	if got := string(ed.Buf.Line(line)); got != "(abc)" {
		t.Fatalf("opener should wrap the selection, line = %q", got)
	}
}

func TestTabBarVisibleWithSingleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "solo.txt")
	os.WriteFile(path, []byte("x\n"), 0o644)
	a, scr := newTestApp(t, path)
	out := screenText(a, scr)
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.Contains(first, "solo.txt") || !strings.Contains(first, "×") {
		t.Fatalf("single file should still show a tab: %q", first)
	}
}

func TestBrowserFilteredEnterScopesIntoDir(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "deep"), 0o755)
	os.WriteFile(filepath.Join(dir, "deep", "inner.txt"), []byte("i"), 0o644)
	os.WriteFile(filepath.Join(dir, "sibling.txt"), []byte("s"), 0o644)
	a, _ := newTestApp(t, dir)

	typeString(a, "deep")
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modeList {
		t.Fatal("scoping should keep the browser open")
	}
	if !strings.Contains(a.list.title, "deep") {
		t.Fatalf("browser should be scoped to deep/, title = %q", a.list.title)
	}
	var labels strings.Builder
	for _, it := range a.list.items {
		labels.WriteString(it.label + ",")
	}
	if strings.Contains(labels.String(), "sibling") {
		t.Fatalf("scoped view must not show siblings: %s", labels.String())
	}
	if !strings.Contains(labels.String(), "inner.txt") {
		t.Fatalf("scoped view should show children: %s", labels.String())
	}
}

func TestBrowserDoubleClickScopes(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pkg"), 0o755)
	os.WriteFile(filepath.Join(dir, "pkg", "in.txt"), []byte("i"), 0o644)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("o"), 0o644)
	a, scr := newTestApp(t, dir)
	screenText(a, scr)

	var y int
	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "pkg") {
			y = a.listBox.y + 2 + fi - a.list.top
			break
		}
	}
	x := a.listBox.x + 2
	mouse(a, x, y, tcell.ButtonPrimary)
	mouse(a, x, y, 0) // first click: expand
	screenText(a, scr)
	mouse(a, x, y, tcell.ButtonPrimary)
	mouse(a, x, y, 0) // second click within 450ms: scope
	if !strings.Contains(a.list.title, "pkg") {
		t.Fatalf("double-click should scope into pkg/, title = %q", a.list.title)
	}
}

func TestPickerBackAndThemeLivePreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	a, _ := newTestApp(t, path)
	origBg := a.th.Bg

	a.pickTheme()
	if a.mode != modeList {
		t.Fatal("theme picker should open")
	}
	// Hover a different theme: the live theme changes.
	for fi, idx := range a.list.filtered {
		if a.list.items[idx].label == "dracula" {
			a.list.sel = fi
			a.fireListHover()
			break
		}
	}
	if a.th.Bg == origBg {
		t.Fatal("hovering a theme should preview it live")
	}
	// Moving the highlight onto "‹ Back" restores the active theme.
	a.list.sel = 0
	a.fireListHover()
	if a.th.Bg != origBg {
		t.Fatal("hovering the Back row should revert the preview")
	}
	// ← at the start of the filter goes back to the palette and reverts.
	key(a, tcell.KeyLeft, 0, 0)
	if a.mode != modeList || a.list.title != "Command Palette" {
		t.Fatalf("left should go back to the palette, title = %q", a.list.title)
	}
	if a.th.Bg != origBg {
		t.Fatal("backing out should revert the preview")
	}
	// Choosing a theme commits it.
	a.pickTheme()
	for fi, idx := range a.list.filtered {
		if a.list.items[idx].label == "nord" {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyEnter, 0, 0)
	if a.cfg.Theme != "nord" || a.th.Bg == origBg {
		t.Fatal("enter should commit the theme")
	}
}

func TestPickersMarkAndPreselectCurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.go")
	os.WriteFile(path, []byte("package main\n"), 0o644)
	a, _ := newTestApp(t, path)

	a.pickLanguage()
	sel := a.list.items[a.list.filtered[a.list.sel]]
	if sel.label != "Go" || sel.detail != "✓ current" {
		t.Fatalf("language picker should preselect Go as current, got %q/%q", sel.label, sel.detail)
	}
	key(a, tcell.KeyEscape, 0, 0)

	a.pickTheme()
	sel = a.list.items[a.list.filtered[a.list.sel]]
	if sel.label != a.cfg.Theme || sel.detail != "✓ current" {
		t.Fatalf("theme picker should preselect %q as current, got %q/%q", a.cfg.Theme, sel.label, sel.detail)
	}
	key(a, tcell.KeyEscape, 0, 0)
}

func TestBrowserNewFolderAndDelete(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("k"), 0o644)
	os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("g"), 0o644)
	a, _ := newTestApp(t, dir)

	// New Folder is the second row; creates on disk and shows in the tree.
	a.list.sel = 1
	key(a, tcell.KeyEnter, 0, 0)
	if a.mode != modePrompt || !strings.HasPrefix(a.prompt.label, "New folder") {
		t.Fatalf("second row should prompt for a folder, label=%q", a.prompt.label)
	}
	typeString(a, "made/deep")
	key(a, tcell.KeyEnter, 0, 0)
	if info, err := os.Stat(filepath.Join(dir, "made", "deep")); err != nil || !info.IsDir() {
		t.Fatal("new folder (with parent) should exist on disk")
	}
	if a.mode != modeList {
		t.Fatal("browser should reopen after creating a folder")
	}

	// Delete key on a file row asks, then removes.
	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "gone.txt") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyDelete, 0, 0)
	if a.mode != modeConfirm {
		t.Fatal("delete should ask for confirmation")
	}
	key(a, tcell.KeyRune, 'n', 0)
	if _, err := os.Stat(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal("answering n must not delete")
	}
	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "gone.txt") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyDelete, 0, 0)
	key(a, tcell.KeyRune, 'y', 0)
	if _, err := os.Stat(filepath.Join(dir, "gone.txt")); err == nil {
		t.Fatal("answering y should delete the file")
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatal("other files must be untouched")
	}

	// Delete on the ".." row is refused (it points outside the tree).
	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "▴ ..") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyDelete, 0, 0)
	if a.mode == modeConfirm {
		t.Fatal(".. must never be deletable")
	}
}

func TestLongMessageNotCroppedAtStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.txt")
	os.WriteFile(path, []byte("x\n"), 0o644)
	a, scr := newTestApp(t, path)

	a.setMessage("prettier is not installed — npm i -g prettier (or npm i -D in your project)", true)
	out := screenText(a, scr)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	bottom := lines[len(lines)-1]
	if !strings.HasPrefix(strings.TrimLeft(bottom, " "), "prettier is not installed") {
		t.Fatalf("message start must be visible, bottom = %q", bottom)
	}
}

func TestDeletedFileIndicatorAndRecreate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vanish.txt")
	os.WriteFile(path, []byte("data\n"), 0o644)
	a, scr := newTestApp(t, path)

	os.Remove(path) // deleted behind our back (Finder, rm, git checkout…)
	out := screenText(a, scr)
	if !strings.Contains(out, "[deleted]") {
		t.Fatalf("tab/status should flag the deleted file:\n%s", strings.SplitN(out, "\n", 2)[0])
	}
	key(a, tcell.KeyCtrlS, 0, 0) // saving recreates it
	if _, err := os.Stat(path); err != nil {
		t.Fatal("save should recreate the deleted file")
	}
	out = screenText(a, scr)
	if strings.Contains(out, "[deleted]") {
		t.Fatal("indicator should clear once the file exists again")
	}
}

func TestHelpPageWheelScrolls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.txt")
	os.WriteFile(path, []byte("x\n"), 0o644)
	a, _ := newTestApp(t, path)

	key(a, tcell.KeyF1, 0, 0)
	mouse(a, 10, 10, tcell.WheelDown)
	if a.helpTop != 3 {
		t.Fatalf("wheel down should scroll help, helpTop = %d", a.helpTop)
	}
	mouse(a, 10, 10, tcell.WheelUp)
	if a.helpTop != 0 {
		t.Fatalf("wheel up should scroll back, helpTop = %d", a.helpTop)
	}
}

func TestCtrlDDeletesInBrowser(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bye.txt"), []byte("b"), 0o644)
	a, _ := newTestApp(t, dir)

	for fi, idx := range a.list.filtered {
		if strings.Contains(a.list.items[idx].label, "bye.txt") {
			a.list.sel = fi
			break
		}
	}
	key(a, tcell.KeyCtrlD, 0, 0)
	if a.mode != modeConfirm {
		t.Fatal("ctrl+d should ask to delete")
	}
	key(a, tcell.KeyRune, 'y', 0)
	if _, err := os.Stat(filepath.Join(dir, "bye.txt")); err == nil {
		t.Fatal("ctrl+d + y should delete the file")
	}
}

func TestCopyPathCommands(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	path := filepath.Join(dir, "sub", "p.txt")
	os.WriteFile(path, []byte("p"), 0o644)
	t.Chdir(dir)
	a, _ := newTestApp(t, filepath.Join("sub", "p.txt"))

	a.runCommand("copy-path")
	if a.clip != path {
		t.Fatalf("copy-path clip = %q, want %q", a.clip, path)
	}
	a.runCommand("copy-relative-path")
	if a.clip != filepath.Join("sub", "p.txt") {
		t.Fatalf("copy-relative-path clip = %q", a.clip)
	}
}

func TestStatusBarShowsRootAndRelativePath(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "s.txt"), []byte("s"), 0o644)
	t.Chdir(dir)
	a, scr := newTestApp(t, filepath.Join("sub", "s.txt"))

	out := screenText(a, scr)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	bottom := lines[len(lines)-1]
	want := filepath.Base(dir) + " › sub/s.txt"
	if !strings.Contains(bottom, want) {
		t.Fatalf("status = %q, want it to contain %q", bottom, want)
	}
}
