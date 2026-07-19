// Package editor implements per-view editing state and operations: cursor,
// selection, movement, and all text-mutating commands.
package editor

import (
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/mattn/go-runewidth"
)

type editKind int

const (
	editNone editKind = iota
	editInsert
	editBackspace
	editDelete
)

// Editor is one editable view of a buffer.
type Editor struct {
	Buf    *buffer.Buffer
	Cursor buffer.Position
	// anchor is the fixed end of the selection; nil means no selection.
	anchor *buffer.Position

	ScrollX, ScrollY int
	// desiredCol keeps the visual column stable across vertical movement.
	desiredCol int

	TabSize    int
	UseTabs    bool
	AutoIndent bool

	lastKind editKind
	lastPos  buffer.Position
}

// New wraps a buffer in an editor view.
func New(b *buffer.Buffer) *Editor {
	return &Editor{Buf: b, TabSize: 4, AutoIndent: true}
}

// --- selection ---

// HasSelection reports whether a non-empty selection exists.
func (e *Editor) HasSelection() bool {
	return e.anchor != nil && *e.anchor != e.Cursor
}

// Selection returns the selection in document order.
func (e *Editor) Selection() (start, end buffer.Position) {
	if e.anchor == nil {
		return e.Cursor, e.Cursor
	}
	a, c := *e.anchor, e.Cursor
	if c.Less(a) {
		return c, a
	}
	return a, c
}

// ClearSelection drops the selection without moving the cursor.
func (e *Editor) ClearSelection() { e.anchor = nil }

// SelectAll selects the whole buffer.
func (e *Editor) SelectAll() {
	a := buffer.Position{}
	e.anchor = &a
	e.Cursor = e.Buf.End()
	e.breakCoalesce()
}

// SetSelection sets an explicit selection range.
func (e *Editor) SetSelection(anchor, cursor buffer.Position) {
	a := e.Buf.Clamp(anchor)
	e.anchor = &a
	e.Cursor = e.Buf.Clamp(cursor)
	e.syncDesired()
	e.breakCoalesce()
}

// SelectedText returns the selection contents ("" when none).
func (e *Editor) SelectedText() string {
	if !e.HasSelection() {
		return ""
	}
	s, en := e.Selection()
	return e.Buf.TextRange(s, en)
}

// --- movement ---

func (e *Editor) moveTo(p buffer.Position, extend bool) {
	p = e.Buf.Clamp(p)
	if extend {
		if e.anchor == nil {
			a := e.Cursor
			e.anchor = &a
		}
	} else {
		e.anchor = nil
	}
	e.Cursor = p
	e.breakCoalesce()
}

func (e *Editor) syncDesired() {
	e.desiredCol = VisualCol(e.Buf.Line(e.Cursor.Line), e.Cursor.Col, e.TabSize)
}

// MoveLeft moves one rune left, wrapping to the previous line end. When a
// selection exists and extend is false, the cursor collapses to its start.
func (e *Editor) MoveLeft(extend bool) {
	if e.HasSelection() && !extend {
		s, _ := e.Selection()
		e.moveTo(s, false)
		e.syncDesired()
		return
	}
	p := e.Cursor
	if p.Col > 0 {
		p.Col--
	} else if p.Line > 0 {
		p.Line--
		p.Col = e.Buf.LineLen(p.Line)
	}
	e.moveTo(p, extend)
	e.syncDesired()
}

// MoveRight mirrors MoveLeft.
func (e *Editor) MoveRight(extend bool) {
	if e.HasSelection() && !extend {
		_, en := e.Selection()
		e.moveTo(en, false)
		e.syncDesired()
		return
	}
	p := e.Cursor
	if p.Col < e.Buf.LineLen(p.Line) {
		p.Col++
	} else if p.Line < e.Buf.LineCount()-1 {
		p.Line++
		p.Col = 0
	}
	e.moveTo(p, extend)
	e.syncDesired()
}

// MoveVert moves delta lines, preserving the desired visual column.
func (e *Editor) MoveVert(delta int, extend bool) {
	p := e.Cursor
	p.Line += delta
	if p.Line < 0 {
		e.moveTo(buffer.Position{}, extend)
		e.syncDesired()
		return
	}
	if p.Line >= e.Buf.LineCount() {
		e.moveTo(e.Buf.End(), extend)
		e.syncDesired()
		return
	}
	p.Col = ColFromVisual(e.Buf.Line(p.Line), e.desiredCol, e.TabSize)
	e.moveTo(p, extend)
}

// MoveHome implements smart home: first press goes to the first non-blank
// column, second press to column zero.
func (e *Editor) MoveHome(extend bool) {
	line := e.Buf.Line(e.Cursor.Line)
	first := 0
	for first < len(line) && (line[first] == ' ' || line[first] == '\t') {
		first++
	}
	col := first
	if e.Cursor.Col == first {
		col = 0
	}
	e.moveTo(buffer.Position{Line: e.Cursor.Line, Col: col}, extend)
	e.syncDesired()
}

// MoveEnd moves to end of line.
func (e *Editor) MoveEnd(extend bool) {
	e.moveTo(buffer.Position{Line: e.Cursor.Line, Col: e.Buf.LineLen(e.Cursor.Line)}, extend)
	e.syncDesired()
}

// MoveDocStart and MoveDocEnd jump to the buffer extremes.
func (e *Editor) MoveDocStart(extend bool) { e.moveTo(buffer.Position{}, extend); e.syncDesired() }
func (e *Editor) MoveDocEnd(extend bool)   { e.moveTo(e.Buf.End(), extend); e.syncDesired() }

// GoToLine jumps to a 1-based line number.
func (e *Editor) GoToLine(n int) {
	e.moveTo(buffer.Position{Line: n - 1, Col: 0}, false)
	e.syncDesired()
}

func isWordRune(r rune) bool {
	return r == '_' || ('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || r > 127
}

// MoveWordLeft jumps to the start of the previous word.
func (e *Editor) MoveWordLeft(extend bool) {
	p := e.Cursor
	if p.Col == 0 {
		e.MoveLeft(extend)
		return
	}
	line := e.Buf.Line(p.Line)
	i := p.Col
	for i > 0 && !isWordRune(line[i-1]) {
		i--
	}
	for i > 0 && isWordRune(line[i-1]) {
		i--
	}
	e.moveTo(buffer.Position{Line: p.Line, Col: i}, extend)
	e.syncDesired()
}

// MoveWordRight jumps past the end of the next word.
func (e *Editor) MoveWordRight(extend bool) {
	p := e.Cursor
	line := e.Buf.Line(p.Line)
	if p.Col >= len(line) {
		e.MoveRight(extend)
		return
	}
	i := p.Col
	for i < len(line) && !isWordRune(line[i]) {
		i++
	}
	for i < len(line) && isWordRune(line[i]) {
		i++
	}
	e.moveTo(buffer.Position{Line: p.Line, Col: i}, extend)
	e.syncDesired()
}

// WordAt returns the word range around p (used for double-click selection).
func (e *Editor) WordAt(p buffer.Position) (buffer.Position, buffer.Position) {
	p = e.Buf.Clamp(p)
	line := e.Buf.Line(p.Line)
	s, en := p.Col, p.Col
	for s > 0 && isWordRune(line[s-1]) {
		s--
	}
	for en < len(line) && isWordRune(line[en]) {
		en++
	}
	return buffer.Position{Line: p.Line, Col: s}, buffer.Position{Line: p.Line, Col: en}
}

func (e *Editor) breakCoalesce() { e.lastKind = editNone }

// --- visual column math ---

// VisualCol converts a rune column to a display column, accounting for tabs
// and wide runes.
func VisualCol(line []rune, col, tabSize int) int {
	v := 0
	for i := 0; i < col && i < len(line); i++ {
		if line[i] == '\t' {
			v += tabSize - v%tabSize
		} else {
			v += runewidth.RuneWidth(line[i])
		}
	}
	return v
}

// ColFromVisual converts a display column back to the nearest rune column.
func ColFromVisual(line []rune, vcol, tabSize int) int {
	v := 0
	for i, r := range line {
		var w int
		if r == '\t' {
			w = tabSize - v%tabSize
		} else {
			w = runewidth.RuneWidth(r)
		}
		if v+w > vcol {
			return i
		}
		v += w
	}
	return len(line)
}

// LeadingWhitespace returns the indentation prefix of a line.
func LeadingWhitespace(line []rune) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return string(line[:i])
}

// indentUnit returns one level of indentation per current settings.
func (e *Editor) indentUnit() string {
	if e.UseTabs {
		return "\t"
	}
	return strings.Repeat(" ", e.TabSize)
}
