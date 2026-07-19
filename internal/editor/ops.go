package editor

import (
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
)

// replace routes every mutation through the buffer with cursor bookkeeping.
func (e *Editor) replace(start, end buffer.Position, text string, coalesce bool) {
	before := e.Cursor
	after := buffer.EndOf(e.Buf.Clamp(start), text)
	e.Buf.Replace(start, end, text, before, after, coalesce)
	e.Cursor = e.Buf.Clamp(after)
	e.anchor = nil
	e.syncDesired()
}

// deleteSelection removes the selection if present; returns whether it did.
func (e *Editor) deleteSelection(coalesce bool) bool {
	if !e.HasSelection() {
		return false
	}
	s, en := e.Selection()
	e.replace(s, en, "", coalesce)
	return true
}

// InsertRune types one rune at the cursor, replacing any selection. Runs of
// typed runes coalesce into a single undo group.
func (e *Editor) InsertRune(r rune) {
	if e.Buf.ReadOnly {
		return
	}
	coalesce := e.lastKind == editInsert && e.lastPos == e.Cursor
	if e.deleteSelection(false) {
		coalesce = false
	}
	e.replace(e.Cursor, e.Cursor, string(r), coalesce)
	e.lastKind = editInsert
	e.lastPos = e.Cursor
}

// InsertText inserts a block of text (paste) as one undo group.
func (e *Editor) InsertText(s string) {
	if e.Buf.ReadOnly || s == "" {
		return
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	e.deleteSelection(false)
	e.replace(e.Cursor, e.Cursor, s, false)
	e.breakCoalesce()
}

// InsertNewline splits the line, carrying indentation over and adding one
// level after an opening bracket or colon.
func (e *Editor) InsertNewline() {
	if e.Buf.ReadOnly {
		return
	}
	e.deleteSelection(false)
	text := "\n"
	if e.AutoIndent {
		line := e.Buf.Line(e.Cursor.Line)
		indent := LeadingWhitespace(line[:min(e.Cursor.Col, len(line))])
		trimmed := strings.TrimRight(string(line[:min(e.Cursor.Col, len(line))]), " \t")
		if n := len(trimmed); n > 0 {
			switch trimmed[n-1] {
			case '{', '(', '[', ':':
				indent += e.indentUnit()
			}
		}
		text += indent
	}
	e.replace(e.Cursor, e.Cursor, text, false)
	e.breakCoalesce()
}

// Backspace deletes the selection, or dedents leading whitespace, or joins
// lines, or removes one rune. Consecutive single-rune backspaces coalesce.
func (e *Editor) Backspace() {
	if e.Buf.ReadOnly {
		return
	}
	if e.deleteSelection(false) {
		e.breakCoalesce()
		return
	}
	p := e.Cursor
	if p.Col == 0 {
		if p.Line == 0 {
			return
		}
		start := buffer.Position{Line: p.Line - 1, Col: e.Buf.LineLen(p.Line - 1)}
		e.replace(start, p, "", false)
		e.breakCoalesce()
		return
	}
	line := e.Buf.Line(p.Line)
	// Dedent when everything before the cursor is spaces.
	if !e.UseTabs && strings.TrimRight(string(line[:p.Col]), " ") == "" && p.Col%e.TabSize == 0 {
		start := buffer.Position{Line: p.Line, Col: p.Col - e.TabSize}
		e.replace(start, p, "", false)
		e.breakCoalesce()
		return
	}
	coalesce := e.lastKind == editBackspace && e.lastPos == p
	start := buffer.Position{Line: p.Line, Col: p.Col - 1}
	e.replace(start, p, "", coalesce)
	e.lastKind = editBackspace
	e.lastPos = e.Cursor
}

// Delete removes the selection or the rune under the cursor.
func (e *Editor) Delete() {
	if e.Buf.ReadOnly {
		return
	}
	if e.deleteSelection(false) {
		e.breakCoalesce()
		return
	}
	p := e.Cursor
	end := p
	if p.Col < e.Buf.LineLen(p.Line) {
		end.Col++
	} else if p.Line < e.Buf.LineCount()-1 {
		end = buffer.Position{Line: p.Line + 1, Col: 0}
	} else {
		return
	}
	e.replace(p, end, "", false)
	e.breakCoalesce()
}

// DeleteWordLeft removes from the previous word boundary to the cursor.
func (e *Editor) DeleteWordLeft() {
	if e.Buf.ReadOnly {
		return
	}
	if e.deleteSelection(false) {
		return
	}
	p := e.Cursor
	e.MoveWordLeft(false)
	start := e.Cursor
	e.Cursor = p
	if start == p {
		return
	}
	e.replace(start, p, "", false)
	e.breakCoalesce()
}

// DeleteLine removes the current line (or all lines of the selection) and
// returns the removed text for the clipboard.
func (e *Editor) DeleteLine() string {
	if e.Buf.ReadOnly {
		return ""
	}
	first, last := e.selectedLineRange()
	start := buffer.Position{Line: first, Col: 0}
	var end buffer.Position
	if last < e.Buf.LineCount()-1 {
		end = buffer.Position{Line: last + 1, Col: 0}
	} else {
		end = buffer.Position{Line: last, Col: e.Buf.LineLen(last)}
		if first > 0 {
			start = buffer.Position{Line: first - 1, Col: e.Buf.LineLen(first - 1)}
		}
	}
	text := e.Buf.TextRange(start, end)
	col := e.Cursor.Col
	e.replace(start, end, "", false)
	e.Cursor = e.Buf.Clamp(buffer.Position{Line: first, Col: col})
	e.syncDesired()
	e.breakCoalesce()
	return text
}

// DuplicateLine copies the current line (or selection lines) below itself.
func (e *Editor) DuplicateLine() {
	if e.Buf.ReadOnly {
		return
	}
	first, last := e.selectedLineRange()
	var sb strings.Builder
	for i := first; i <= last; i++ {
		sb.WriteString(string(e.Buf.Line(i)))
		if i < last {
			sb.WriteByte('\n')
		}
	}
	insertAt := buffer.Position{Line: last, Col: e.Buf.LineLen(last)}
	cur := e.Cursor
	sel := e.anchor
	e.replace(insertAt, insertAt, "\n"+sb.String(), false)
	// Keep the original cursor/selection; the duplicate lands below.
	e.Cursor = cur
	e.anchor = sel
	e.syncDesired()
	e.breakCoalesce()
}

// selectedLineRange returns the inclusive line range covered by the selection
// (or just the cursor line). A selection ending at column 0 does not include
// that final line.
func (e *Editor) selectedLineRange() (int, int) {
	if !e.HasSelection() {
		return e.Cursor.Line, e.Cursor.Line
	}
	s, en := e.Selection()
	last := en.Line
	if en.Col == 0 && last > s.Line {
		last--
	}
	return s.Line, last
}

// MoveLineUp swaps the selected lines with the line above.
func (e *Editor) MoveLineUp() {
	if e.Buf.ReadOnly {
		return
	}
	first, last := e.selectedLineRange()
	if first == 0 {
		return
	}
	e.swapLineBlocks(first-1, first-1, first, last)
	e.shiftCursorAndAnchor(-1)
}

// MoveLineDown swaps the selected lines with the line below.
func (e *Editor) MoveLineDown() {
	if e.Buf.ReadOnly {
		return
	}
	first, last := e.selectedLineRange()
	if last >= e.Buf.LineCount()-1 {
		return
	}
	e.swapLineBlocks(first, last, last+1, last+1)
	e.shiftCursorAndAnchor(1)
}

func (e *Editor) shiftCursorAndAnchor(delta int) {
	cur := e.Cursor
	cur.Line += delta
	var anch *buffer.Position
	if e.anchor != nil {
		a := *e.anchor
		a.Line += delta
		anch = &a
	}
	e.Cursor = e.Buf.Clamp(cur)
	if anch != nil {
		p := e.Buf.Clamp(*anch)
		e.anchor = &p
	}
	e.syncDesired()
	e.breakCoalesce()
}

// swapLineBlocks rewrites lines [aFirst..bLast] with block B before block A.
func (e *Editor) swapLineBlocks(aFirst, aLast, bFirst, bLast int) {
	var sb strings.Builder
	for i := bFirst; i <= bLast; i++ {
		sb.WriteString(string(e.Buf.Line(i)))
		sb.WriteByte('\n')
	}
	for i := aFirst; i <= aLast; i++ {
		sb.WriteString(string(e.Buf.Line(i)))
		if i < aLast {
			sb.WriteByte('\n')
		}
	}
	start := buffer.Position{Line: aFirst, Col: 0}
	end := buffer.Position{Line: bLast, Col: e.Buf.LineLen(bLast)}
	cur, anch := e.Cursor, e.anchor
	e.replace(start, end, sb.String(), false)
	e.Cursor, e.anchor = cur, anch
}

// IndentSelection adds one indent unit to each selected line.
func (e *Editor) IndentSelection() {
	if e.Buf.ReadOnly {
		return
	}
	first, last := e.selectedLineRange()
	unit := e.indentUnit()
	cur, anch := e.Cursor, e.anchor
	for i := first; i <= last; i++ {
		if e.Buf.LineLen(i) == 0 {
			continue
		}
		p := buffer.Position{Line: i, Col: 0}
		e.replace(p, p, unit, i != first)
	}
	w := len([]rune(unit))
	cur.Col += w
	e.Cursor = e.Buf.Clamp(cur)
	if anch != nil {
		a := *anch
		if a.Col > 0 {
			a.Col += w
		}
		a = e.Buf.Clamp(a)
		e.anchor = &a
	}
	e.syncDesired()
	e.breakCoalesce()
}

// DedentSelection removes up to one indent unit from each selected line.
func (e *Editor) DedentSelection() {
	if e.Buf.ReadOnly {
		return
	}
	first, last := e.selectedLineRange()
	cur, anch := e.Cursor, e.anchor
	curShift, anchShift := 0, 0
	did := false
	for i := first; i <= last; i++ {
		line := e.Buf.Line(i)
		n := 0
		if len(line) > 0 && line[0] == '\t' {
			n = 1
		} else {
			for n < len(line) && n < e.TabSize && line[n] == ' ' {
				n++
			}
		}
		if n == 0 {
			continue
		}
		e.replace(buffer.Position{Line: i, Col: 0}, buffer.Position{Line: i, Col: n}, "", did)
		did = true
		if i == cur.Line {
			curShift = n
		}
		if anch != nil && i == anch.Line {
			anchShift = n
		}
	}
	cur.Col = max(0, cur.Col-curShift)
	e.Cursor = e.Buf.Clamp(cur)
	if anch != nil {
		a := *anch
		a.Col = max(0, a.Col-anchShift)
		a = e.Buf.Clamp(a)
		e.anchor = &a
	}
	e.syncDesired()
	e.breakCoalesce()
}

// InsertTab indents the selection when it spans lines, otherwise inserts one
// indent unit at the cursor.
func (e *Editor) InsertTab() {
	if e.HasSelection() {
		s, en := e.Selection()
		if s.Line != en.Line {
			e.IndentSelection()
			return
		}
	}
	if e.Buf.ReadOnly {
		return
	}
	e.deleteSelection(false)
	if e.UseTabs {
		e.replace(e.Cursor, e.Cursor, "\t", false)
	} else {
		v := VisualCol(e.Buf.Line(e.Cursor.Line), e.Cursor.Col, e.TabSize)
		n := e.TabSize - v%e.TabSize
		e.replace(e.Cursor, e.Cursor, strings.Repeat(" ", n), false)
	}
	e.breakCoalesce()
}

// ToggleComment comments or uncomments the selected lines using prefix.
func (e *Editor) ToggleComment(prefix string) {
	if e.Buf.ReadOnly || prefix == "" {
		return
	}
	first, last := e.selectedLineRange()

	// Uncomment only when every non-blank line is commented.
	allCommented := true
	anyContent := false
	for i := first; i <= last; i++ {
		t := strings.TrimLeft(string(e.Buf.Line(i)), " \t")
		if t == "" {
			continue
		}
		anyContent = true
		if !strings.HasPrefix(t, prefix) {
			allCommented = false
			break
		}
	}
	if !anyContent {
		return
	}

	cur, anch := e.Cursor, e.anchor
	did := false
	for i := first; i <= last; i++ {
		line := string(e.Buf.Line(i))
		t := strings.TrimLeft(line, " \t")
		if t == "" {
			continue
		}
		ws := len([]rune(line)) - len([]rune(t))
		if allCommented {
			n := len([]rune(prefix))
			end := ws + n
			if strings.HasPrefix(t[len(prefix):], " ") {
				end++
			}
			e.replace(buffer.Position{Line: i, Col: ws}, buffer.Position{Line: i, Col: end}, "", did)
		} else {
			p := buffer.Position{Line: i, Col: ws}
			e.replace(p, p, prefix+" ", did)
		}
		did = true
	}
	e.Cursor = e.Buf.Clamp(cur)
	if anch != nil {
		a := e.Buf.Clamp(*anch)
		e.anchor = &a
	}
	e.syncDesired()
	e.breakCoalesce()
}

// TrimTrailingWhitespace removes trailing spaces/tabs from every line.
func (e *Editor) TrimTrailingWhitespace() {
	if e.Buf.ReadOnly {
		return
	}
	did := false
	for i := 0; i < e.Buf.LineCount(); i++ {
		line := string(e.Buf.Line(i))
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == line {
			continue
		}
		s := buffer.Position{Line: i, Col: len([]rune(trimmed))}
		en := buffer.Position{Line: i, Col: len([]rune(line))}
		cur := e.Cursor
		e.replace(s, en, "", did)
		e.Cursor = e.Buf.Clamp(cur)
		did = true
	}
	e.syncDesired()
	e.breakCoalesce()
}

// SetContentPreservingCursor replaces the whole buffer (used by formatters)
// as a single undoable change.
func (e *Editor) SetContentPreservingCursor(text string) {
	cur := e.Cursor
	e.replace(buffer.Position{}, e.Buf.End(), strings.TrimSuffix(text, "\n"), false)
	e.Cursor = e.Buf.Clamp(cur)
	e.syncDesired()
	e.breakCoalesce()
}

// CopyText returns the selection, or the current line (newline-terminated)
// when nothing is selected.
func (e *Editor) CopyText() string {
	if e.HasSelection() {
		return e.SelectedText()
	}
	return string(e.Buf.Line(e.Cursor.Line)) + "\n"
}

// Cut removes and returns the selection or current line.
func (e *Editor) Cut() string {
	if e.Buf.ReadOnly {
		return ""
	}
	if e.HasSelection() {
		text := e.SelectedText()
		e.deleteSelection(false)
		e.breakCoalesce()
		return text
	}
	text := string(e.Buf.Line(e.Cursor.Line)) + "\n"
	e.DeleteLine()
	return text
}

// Undo and Redo restore buffer state and cursor.
func (e *Editor) Undo() bool {
	pos, ok := e.Buf.Undo()
	if ok {
		e.Cursor = pos
		e.anchor = nil
		e.syncDesired()
	}
	e.breakCoalesce()
	return ok
}

func (e *Editor) Redo() bool {
	pos, ok := e.Buf.Redo()
	if ok {
		e.Cursor = pos
		e.anchor = nil
		e.syncDesired()
	}
	e.breakCoalesce()
	return ok
}

// MatchBracket returns the position of the bracket matching the one at (or
// just before) the cursor.
func (e *Editor) MatchBracket() (buffer.Position, bool) {
	pairs := map[rune]rune{'(': ')', '[': ']', '{': '}'}
	rev := map[rune]rune{')': '(', ']': '[', '}': '{'}

	p := e.Cursor
	line := e.Buf.Line(p.Line)
	var r rune
	pos := p
	if p.Col < len(line) && (pairs[line[p.Col]] != 0 || rev[line[p.Col]] != 0) {
		r = line[p.Col]
	} else if p.Col > 0 && (pairs[line[p.Col-1]] != 0 || rev[line[p.Col-1]] != 0) {
		r = line[p.Col-1]
		pos.Col--
	} else {
		return buffer.Position{}, false
	}

	const scanLimit = 200000
	if close, ok := pairs[r]; ok {
		return e.scanBracket(pos, r, close, +1, scanLimit)
	}
	return e.scanBracket(pos, r, rev[r], -1, scanLimit)
}

func (e *Editor) scanBracket(from buffer.Position, open, close rune, dir, limit int) (buffer.Position, bool) {
	depth := 0
	p := from
	for steps := 0; steps < limit; steps++ {
		line := e.Buf.Line(p.Line)
		if p.Col >= 0 && p.Col < len(line) {
			switch line[p.Col] {
			case open:
				depth++
			case close:
				depth--
				if depth == 0 {
					return p, true
				}
			}
		}
		p.Col += dir
		if p.Col < 0 {
			p.Line--
			if p.Line < 0 {
				return buffer.Position{}, false
			}
			p.Col = e.Buf.LineLen(p.Line) - 1
			if p.Col < 0 {
				p.Col = 0
			}
		} else if p.Col >= len(line) && dir > 0 {
			p.Line++
			if p.Line >= e.Buf.LineCount() {
				return buffer.Position{}, false
			}
			p.Col = 0
		}
	}
	return buffer.Position{}, false
}

// CommentPrefix returns the line-comment leader for a language name, or ""
// when unknown.
func CommentPrefix(language string) string {
	switch language {
	case "Go", "C", "C++", "C#", "Java", "JavaScript", "TypeScript", "JSX", "TSX",
		"Rust", "PHP", "Swift", "Kotlin", "Scala", "Dart", "Zig", "V", "D",
		"Objective-C", "GLSL", "Solidity", "Groovy", "Arduino", "Ceylon",
		"react", "Protocol Buffer", "Thrift":
		return "//"
	case "Python", "Ruby", "Bash", "Zsh", "Fish", "Shell", "YAML", "TOML",
		"Makefile", "Docker", "Perl", "R", "Elixir", "Julia", "Crystal",
		"Nim", "PowerShell", "Tcl", "Awk", "CMake", "Nix", "GDScript",
		"Terraform", "HCL", "properties", "INI", "ApacheConf", "Base Makefile":
		return "#"
	case "SQL", "MySQL", "PostgreSQL SQL dialect", "PL/pgSQL", "Lua", "Haskell", "Elm", "Ada", "VHDL":
		return "--"
	case "Lisp", "Common Lisp", "Clojure", "Scheme", "EmacsLisp", "Racket":
		return ";;"
	case "Erlang", "Prolog", "LaTeX", "TeX", "matlab", "Octave":
		return "%"
	case "VimL", "vim":
		return "\""
	case "Fortran", "FortranFixed", "ABAP":
		return "!"
	case "Assembly", "NASM", "TASM":
		return ";"
	case "Forth", "Pascal", "Delphi", "Modula-2":
		return "//"
	case "BASIC", "VB.net":
		return "'"
	default:
		return ""
	}
}

// --- auto-closing pairs ---

var pairClose = map[rune]rune{'(': ')', '[': ']', '{': '}', '"': '"', '\'': '\'', '`': '`'}

func (e *Editor) runeAt(p buffer.Position) rune {
	line := e.Buf.Line(p.Line)
	if p.Col < 0 || p.Col >= len(line) {
		return 0
	}
	return line[p.Col]
}

// TypeAutoPair handles r as an auto-closing keystroke: wrapping a
// selection in the pair, skipping over a closer that is already there, or
// inserting open+close with the cursor between them. It returns false
// when the rune should be typed normally instead.
func (e *Editor) TypeAutoPair(r rune) bool {
	if e.Buf.ReadOnly {
		return false
	}
	close, isOpen := pairClose[r]
	isQuote := r == '"' || r == '\'' || r == '`'
	isCloser := isQuote || r == ')' || r == ']' || r == '}'

	if isOpen && e.HasSelection() {
		sel := e.SelectedText()
		if isQuote && strings.Contains(sel, "\n") {
			return false
		}
		e.InsertText(string(r) + sel + string(close))
		return true
	}

	next := e.runeAt(e.Cursor)
	if isCloser && next == r {
		e.MoveRight(false)
		return true
	}
	if !isOpen {
		return false
	}
	if isQuote {
		// Quotes pair only in safe spots, so apostrophes in words and
		// closing an existing string keep typing normally.
		prev := e.runeAt(buffer.Position{Line: e.Cursor.Line, Col: e.Cursor.Col - 1})
		if isWordRune(prev) || prev == r {
			return false
		}
	}
	// Never pair directly before a word character — the user is usually
	// wrapping by hand there.
	if isWordRune(next) {
		return false
	}
	e.InsertText(string(r) + string(close))
	e.MoveLeft(false)
	return true
}

// BackspacePair deletes both halves of an empty pair when the cursor sits
// between them; returns false when a plain backspace should run.
func (e *Editor) BackspacePair() bool {
	if e.Buf.ReadOnly || e.HasSelection() || e.Cursor.Col == 0 {
		return false
	}
	prev := e.runeAt(buffer.Position{Line: e.Cursor.Line, Col: e.Cursor.Col - 1})
	close, ok := pairClose[prev]
	if !ok || e.runeAt(e.Cursor) != close {
		return false
	}
	s := buffer.Position{Line: e.Cursor.Line, Col: e.Cursor.Col - 1}
	en := buffer.Position{Line: e.Cursor.Line, Col: e.Cursor.Col + 1}
	e.replace(s, en, "", false)
	e.breakCoalesce()
	return true
}
