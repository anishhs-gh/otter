// Package buffer implements the text storage model for Otter: a line-based
// rune buffer with position math, atomic file I/O and an undo/redo stack.
package buffer

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Position addresses a point in the buffer. Line and Col are zero-based and
// Col counts runes, not bytes or display cells.
type Position struct {
	Line int
	Col  int
}

// Less reports whether p sorts before q.
func (p Position) Less(q Position) bool {
	if p.Line != q.Line {
		return p.Line < q.Line
	}
	return p.Col < q.Col
}

// Buffer holds the contents of one open file.
type Buffer struct {
	lines [][]rune

	Path     string
	ReadOnly bool
	// Language is a manual language override for syntax highlighting; empty
	// means auto-detect from the file name and contents.
	Language string

	// LineEnding is what Save joins lines with ("\n" or "\r\n").
	LineEnding string
	// NoFinalNewline preserves files that do not end with a newline.
	NoFinalNewline bool

	fileMode os.FileMode
	version  int
	undo     Stack

	sizeCache   int
	sizeVersion int
}

// New returns an empty, unnamed buffer containing a single empty line.
func New() *Buffer {
	return &Buffer{
		lines:      [][]rune{{}},
		LineEnding: "\n",
		fileMode:   0o644,
	}
}

// Load reads path into a new buffer. A missing file is not an error: the
// buffer is empty and the file will be created on first save.
func Load(path string) (*Buffer, error) {
	b := New()
	b.Path = path

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return b, nil
		}
		return nil, err
	}
	if info, err := os.Stat(path); err == nil {
		b.fileMode = info.Mode().Perm()
	}
	if bytes.IndexByte(data, 0) >= 0 {
		// Binary file: refuse edits rather than corrupt it.
		b.ReadOnly = true
	}
	b.SetContent(string(data))
	return b, nil
}

// SetContent replaces the entire buffer from a string, detecting the line
// ending style and trailing-newline convention. It resets undo history.
func (b *Buffer) SetContent(s string) {
	if strings.Contains(s, "\r\n") {
		b.LineEnding = "\r\n"
	} else {
		b.LineEnding = "\n"
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	b.NoFinalNewline = s != "" && !strings.HasSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\n")

	parts := strings.Split(s, "\n")
	b.lines = make([][]rune, len(parts))
	for i, p := range parts {
		b.lines[i] = []rune(p)
	}
	b.version = 0
	b.undo = Stack{}
}

// Save writes the buffer to its path (or the given path if non-empty),
// atomically when possible, and marks the current state as saved.
func (b *Buffer) Save(path string) error {
	if path != "" {
		b.Path = path
	}
	if b.Path == "" {
		return errors.New("no file name")
	}
	content := b.String()
	if b.LineEnding == "\r\n" {
		content = strings.ReplaceAll(content, "\n", "\r\n")
	}

	mode := b.fileMode
	if mode == 0 {
		mode = 0o644
	}
	if info, err := os.Lstat(b.Path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		// Writing through a temp-file rename would replace the symlink with a
		// regular file; write in place instead.
		return os.WriteFile(b.Path, []byte(content), mode)
	}

	dir := filepath.Dir(b.Path)
	tmp, err := os.CreateTemp(dir, ".otter-*")
	if err != nil {
		// Directory may not permit temp files; fall back to direct write.
		if werr := os.WriteFile(b.Path, []byte(content), mode); werr != nil {
			return werr
		}
		b.undo.MarkSaved()
		return nil
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, b.Path); err != nil {
		os.Remove(tmpName)
		return err
	}
	b.undo.MarkSaved()
	return nil
}

// String returns the buffer contents using "\n" line endings, including the
// trailing newline unless the original file lacked one. An empty buffer
// yields an empty string so empty files stay empty.
func (b *Buffer) String() string {
	if len(b.lines) == 1 && len(b.lines[0]) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, line := range b.lines {
		sb.WriteString(string(line))
		if i < len(b.lines)-1 {
			sb.WriteByte('\n')
		}
	}
	if !b.NoFinalNewline {
		sb.WriteByte('\n')
	}
	return sb.String()
}

// LineCount returns the number of lines. It is always at least 1.
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i as a rune slice. Callers must not mutate it.
func (b *Buffer) Line(i int) []rune {
	if i < 0 || i >= len(b.lines) {
		return nil
	}
	return b.lines[i]
}

// LineLen returns the rune length of line i.
func (b *Buffer) LineLen(i int) int { return len(b.Line(i)) }

// Version increments on every content change; used to invalidate caches.
func (b *Buffer) Version() int { return b.version }

// Modified reports whether the buffer differs from its last saved state.
func (b *Buffer) Modified() bool { return b.undo.Modified() }

// Size returns the content length in bytes (approximate, for guards). The
// result is cached per version since rendering may ask every frame.
func (b *Buffer) Size() int {
	if b.sizeVersion == b.version && b.sizeCache > 0 {
		return b.sizeCache
	}
	n := 0
	for _, l := range b.lines {
		for _, r := range l {
			n += utf8.RuneLen(r)
		}
		n++
	}
	b.sizeCache = n
	b.sizeVersion = b.version
	return n
}

// Clamp constrains p to a valid position in the buffer.
func (b *Buffer) Clamp(p Position) Position {
	if p.Line < 0 {
		return Position{0, 0}
	}
	if p.Line >= len(b.lines) {
		last := len(b.lines) - 1
		return Position{last, len(b.lines[last])}
	}
	if p.Col < 0 {
		p.Col = 0
	}
	if p.Col > len(b.lines[p.Line]) {
		p.Col = len(b.lines[p.Line])
	}
	return p
}

// End returns the position just past the last rune of the buffer.
func (b *Buffer) End() Position {
	last := len(b.lines) - 1
	return Position{last, len(b.lines[last])}
}

// TextRange returns the text between start and end (exclusive), using "\n"
// separators. The positions are clamped and may be given in either order.
func (b *Buffer) TextRange(start, end Position) string {
	start, end = b.orderedClamped(start, end)
	if start == end {
		return ""
	}
	if start.Line == end.Line {
		return string(b.lines[start.Line][start.Col:end.Col])
	}
	var sb strings.Builder
	sb.WriteString(string(b.lines[start.Line][start.Col:]))
	sb.WriteByte('\n')
	for i := start.Line + 1; i < end.Line; i++ {
		sb.WriteString(string(b.lines[i]))
		sb.WriteByte('\n')
	}
	sb.WriteString(string(b.lines[end.Line][:end.Col]))
	return sb.String()
}

// EndOf returns the position reached after inserting text at start.
func EndOf(start Position, text string) Position {
	lines := strings.Count(text, "\n")
	if lines == 0 {
		return Position{start.Line, start.Col + utf8.RuneCountInString(text)}
	}
	lastSeg := text[strings.LastIndexByte(text, '\n')+1:]
	return Position{start.Line + lines, utf8.RuneCountInString(lastSeg)}
}

func (b *Buffer) orderedClamped(start, end Position) (Position, Position) {
	start = b.Clamp(start)
	end = b.Clamp(end)
	if end.Less(start) {
		start, end = end, start
	}
	return start, end
}

// Replace substitutes the text in [start, end) with text, records the change
// on the undo stack and returns it. cursorBefore/cursorAfter capture the
// editing cursor so undo/redo can restore it; coalesce merges the change into
// the previous undo group (used for runs of typing).
func (b *Buffer) Replace(start, end Position, text string, cursorBefore, cursorAfter Position, coalesce bool) Change {
	c := b.replace(start, end, text)
	c.CursorBefore = cursorBefore
	c.CursorAfter = cursorAfter
	b.undo.Push(c, coalesce)
	return c
}

// replace performs the splice without touching the undo stack.
func (b *Buffer) replace(start, end Position, text string) Change {
	start, end = b.orderedClamped(start, end)
	old := b.TextRange(start, end)

	head := string(b.lines[start.Line][:start.Col])
	tail := string(b.lines[end.Line][end.Col:])
	segs := strings.Split(head+text+tail, "\n")

	newLines := make([][]rune, len(segs))
	for i, s := range segs {
		newLines[i] = []rune(s)
	}
	b.lines = append(b.lines[:start.Line], append(newLines, b.lines[end.Line+1:]...)...)
	b.version++
	return Change{Start: start, OldText: old, NewText: text}
}

// Undo reverts the most recent undo group. It returns the cursor position to
// restore and whether anything was undone.
func (b *Buffer) Undo() (Position, bool) {
	g, ok := b.undo.Undo()
	if !ok {
		return Position{}, false
	}
	for i := len(g.Changes) - 1; i >= 0; i-- {
		c := g.Changes[i]
		b.replace(c.Start, EndOf(c.Start, c.NewText), c.OldText)
	}
	return b.Clamp(g.Changes[0].CursorBefore), true
}

// Redo re-applies the most recently undone group.
func (b *Buffer) Redo() (Position, bool) {
	g, ok := b.undo.Redo()
	if !ok {
		return Position{}, false
	}
	for _, c := range g.Changes {
		b.replace(c.Start, EndOf(c.Start, c.OldText), c.NewText)
	}
	return b.Clamp(g.Changes[len(g.Changes)-1].CursorAfter), true
}

// CanUndo and CanRedo report undo stack availability.
func (b *Buffer) CanUndo() bool { return b.undo.CanUndo() }
func (b *Buffer) CanRedo() bool { return b.undo.CanRedo() }

// Name returns a human-readable name for the buffer.
func (b *Buffer) Name() string {
	if b.Path == "" {
		return "[No Name]"
	}
	return filepath.Base(b.Path)
}
