package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/anishhs-gh/otter/internal/editor"
	"github.com/anishhs-gh/otter/internal/gitinfo"
	"github.com/anishhs-gh/otter/internal/syntax"
	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

func (a *App) draw() {
	a.screen.Fill(' ', a.baseStyle())
	a.computeScrollbars()
	if a.followCursor {
		a.ensureVisible()
	}

	a.drawTabBar()
	a.drawEditor()
	a.drawScrollbars()
	a.drawStatusBar()

	switch a.mode {
	case modeList:
		a.drawList()
	case modeHelp:
		a.drawHelp()
	}
	a.screen.Show()
}

// gutterWidth is the width of the git-marker + line-number area.
func (a *App) gutterWidth() int {
	w := 1 // git marker column
	if a.cfg.LineNumbers {
		digits := len(fmt.Sprintf("%d", a.curTab().ed.Buf.LineCount()))
		if digits < 2 {
			digits = 2
		}
		w += digits + 1
	}
	return w + 1
}

func (a *App) editorHeight() int {
	_, h := a.screen.Size()
	eh := h - 1 - a.editorTop()
	if a.hbarOn {
		eh--
	}
	return max(1, eh)
}

// vbarWidth is the number of columns the vertical scrollbar occupies.
func (a *App) vbarWidth() int {
	if a.vbarOn {
		return 1
	}
	return 0
}

// computeScrollbars decides which scrollbars are visible this frame and
// measures the widest visible line for the horizontal one. Runs before
// ensureVisible so heights and widths account for the bars.
func (a *App) computeScrollbars() {
	a.vbarOn, a.hbarOn = false, false
	if !a.cfg.Scrollbars {
		return
	}
	t := a.curTab()
	ed := t.ed
	w, h := a.screen.Size()
	baseH := max(1, h-1-a.editorTop())
	a.vbarOn = ed.Buf.LineCount() > baseH

	textW := max(1, w-a.gutterWidth()-a.vbarWidth())
	widest := 0
	for row := 0; row < baseH; row++ {
		lineNum := ed.ScrollY + row
		if lineNum >= ed.Buf.LineCount() {
			break
		}
		line := ed.Buf.Line(lineNum)
		if vw := editor.VisualCol(line, len(line), ed.TabSize); vw > widest {
			widest = vw
		}
	}
	a.hContentW = max(widest, ed.ScrollX+textW)
	a.hbarOn = ed.ScrollX > 0 || widest > textW
	// The horizontal bar costs a row, which can newly tip the vertical one.
	if a.hbarOn && !a.vbarOn {
		a.vbarOn = ed.Buf.LineCount() > baseH-1
	}
}

// drawScrollbars renders the bars; proportional thumbs show position.
func (a *App) drawScrollbars() {
	t := a.curTab()
	ed := t.ed
	w, _ := a.screen.Size()
	top := a.editorTop()
	eh := a.editorHeight()
	trackSt := a.baseStyle().Foreground(a.th.LineNumber)
	thumbSt := a.baseStyle().Foreground(a.th.LineNumberActive)

	if a.vbarOn {
		total := ed.Buf.LineCount()
		thumbH := max(1, eh*eh/max(1, total))
		maxTop := eh - thumbH
		pos := 0
		if total > eh {
			pos = ed.ScrollY * maxTop / (total - eh)
		}
		for row := 0; row < eh; row++ {
			r, st := '│', trackSt
			if row >= pos && row < pos+thumbH {
				r, st = '█', thumbSt
			}
			a.screen.SetContent(w-1, top+row, r, nil, st)
		}
	}

	if a.hbarOn {
		gx := a.gutterWidth()
		y := top + eh // row directly below the text area, above the status bar
		trackW := max(1, w-gx-a.vbarWidth())
		textW := trackW
		total := max(1, a.hContentW)
		thumbW := max(1, trackW*textW/total)
		maxLeft := trackW - thumbW
		pos := 0
		if total > textW {
			pos = ed.ScrollX * maxLeft / (total - textW)
		}
		for i := 0; i < trackW; i++ {
			r, st := '─', trackSt
			if i >= pos && i < pos+thumbW {
				r, st = '█', thumbSt
			}
			a.screen.SetContent(gx+i, y, r, nil, st)
		}
	}
}

// ensureVisible scrolls the viewport so the cursor stays on screen.
func (a *App) ensureVisible() {
	t := a.curTab()
	ed := t.ed
	h := a.editorHeight()
	w, _ := a.screen.Size()
	margin := a.cfg.ScrollMargin
	if margin*2 >= h {
		margin = 0
	}

	if ed.Cursor.Line < ed.ScrollY+margin {
		ed.ScrollY = max(0, ed.Cursor.Line-margin)
	}
	if ed.Cursor.Line >= ed.ScrollY+h-margin {
		ed.ScrollY = ed.Cursor.Line - h + 1 + margin
	}
	ed.ScrollY = max(0, min(ed.ScrollY, max(0, ed.Buf.LineCount()-1)))

	textW := max(1, w-a.gutterWidth()-a.vbarWidth())
	vcol := editor.VisualCol(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.TabSize)
	if vcol < ed.ScrollX {
		ed.ScrollX = vcol
	}
	if vcol >= ed.ScrollX+textW {
		ed.ScrollX = vcol - textW + 1
	}
	if ed.ScrollX < 0 {
		ed.ScrollX = 0
	}
}

func (a *App) drawTabBar() {
	w, _ := a.screen.Size()
	barStyle := a.baseStyle().Background(a.th.TabBarBg).Foreground(a.th.TabInactiveFg)
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, 0, ' ', nil, barStyle)
	}
	a.tabHitRegions = a.tabHitRegions[:0]
	x := 0
	for i, t := range a.tabs {
		name := t.ed.Buf.Name()
		if t.ed.Buf.Modified() {
			name += " ●"
		}
		missing := fileMissing(t.ed.Buf.Path)
		if missing {
			name += " [deleted]"
		}
		label := " " + name + " "
		style := barStyle
		if i == a.cur {
			style = a.baseStyle().Background(a.th.TabActiveBg).Foreground(a.th.TabActiveFg).Bold(true)
		}
		if missing {
			style = style.Foreground(a.th.ErrorFg).Bold(true)
		}
		x0 := x
		for _, r := range label {
			if x >= w {
				break
			}
			a.screen.SetContent(x, 0, r, nil, style)
			x += runewidth.RuneWidth(r)
		}
		// Clickable × closes the tab.
		closeX0 := x
		for _, r := range "× " {
			if x >= w {
				break
			}
			a.screen.SetContent(x, 0, r, nil, style)
			x += runewidth.RuneWidth(r)
		}
		a.tabHitRegions = append(a.tabHitRegions, tabHit{
			x0: x0, x1: x, index: i, closeX0: closeX0, closeX1: closeX0 + 1,
		})
		if x >= w {
			break
		}
	}
	// "+" button: click to open a new tab.
	a.plusX0, a.plusX1 = -1, -1
	if x+3 <= w {
		a.plusX0 = x
		for _, r := range " + " {
			a.screen.SetContent(x, 0, r, nil, barStyle)
			x += runewidth.RuneWidth(r)
		}
		a.plusX1 = x
	}
}

func (a *App) drawEditor() {
	t := a.curTab()
	ed := t.ed
	w, _ := a.screen.Size()
	top := a.editorTop()
	h := a.editorHeight()
	gx := a.gutterWidth()
	textW := w - gx

	// Only materialize the buffer as a string when the highlighter will
	// actually use it: building it per frame is wasteful for huge files.
	var content string
	version := ed.Buf.Version()
	if a.cfg.SyntaxHighlighting && t.hl.HasLexer() && ed.Buf.Size() <= syntax.MaxHighlightBytes {
		content = ed.Buf.String()
	}

	selStart, selEnd := ed.Selection()
	hasSel := ed.HasSelection()

	var bracket buffer.Position
	hasBracket := false
	if !hasSel {
		if p, ok := ed.MatchBracket(); ok {
			bracket = p
			hasBracket = true
		}
	}

	matches := t.matches()
	mi := 0
	for mi < len(matches) && matches[mi].Start.Line < ed.ScrollY {
		mi++
	}

	numStyle := a.baseStyle().Foreground(a.th.LineNumber)
	numActive := a.baseStyle().Foreground(a.th.LineNumberActive)

	for row := 0; row < h; row++ {
		lineNum := ed.ScrollY + row
		y := top + row
		if lineNum >= ed.Buf.LineCount() {
			a.screen.SetContent(0, y, '~', nil, numStyle)
			continue
		}
		line := ed.Buf.Line(lineNum)
		isCursorLine := lineNum == ed.Cursor.Line

		rowBase := a.baseStyle()
		if a.cfg.HighlightLine && isCursorLine && !hasSel {
			rowBase = rowBase.Background(a.th.CurrentLineBg)
			for x := gx; x < w; x++ {
				a.screen.SetContent(x, y, ' ', nil, rowBase)
			}
		}

		// Gutter: git marker then line number.
		marker := ' '
		mstyle := numStyle
		if t.gitLines != nil && t.gitAtVersion == version {
			switch t.gitLines[lineNum+1] {
			case gitinfo.Added:
				marker, mstyle = '▎', numStyle.Foreground(a.th.GutterAdded)
			case gitinfo.Modified:
				marker, mstyle = '▎', numStyle.Foreground(a.th.GutterModified)
			case gitinfo.DeletedAfter:
				marker, mstyle = '▁', numStyle.Foreground(a.th.GutterDeleted)
			}
		}
		a.screen.SetContent(0, y, marker, nil, mstyle)

		if a.cfg.LineNumbers {
			numW := gx - 3
			num := fmt.Sprintf("%*d", numW, lineNum+1)
			st := numStyle
			if isCursorLine {
				st = numActive
			}
			for i, r := range num {
				a.screen.SetContent(1+i, y, r, nil, st)
			}
		}

		// Line matches for search highlight.
		var lineMatches []struct{ s, e int }
		for mi < len(matches) && matches[mi].Start.Line == lineNum {
			lineMatches = append(lineMatches, struct{ s, e int }{matches[mi].Start.Col, matches[mi].End.Col})
			mi++
		}

		var spans []syntax.Span
		if content != "" {
			spans = t.hl.LineSpans(content, version, lineNum)
		}
		si := 0

		vcol := 0
		for col := 0; col <= len(line); col++ {
			if col == len(line) {
				break
			}
			r := line[col]
			var width int
			if r == '\t' {
				width = ed.TabSize - vcol%ed.TabSize
			} else {
				width = runewidth.RuneWidth(r)
			}

			x := gx + vcol - ed.ScrollX
			if vcol+width > ed.ScrollX && x < w {
				st := rowBase
				for si < len(spans) && spans[si].End <= col {
					si++
				}
				if si < len(spans) && spans[si].Start <= col && col < spans[si].End {
					st = mergeFg(rowBase, spans[si], a)
				}
				for _, lm := range lineMatches {
					if col >= lm.s && col < lm.e {
						st = st.Background(a.th.SearchBg)
					}
				}
				if hasSel && inRange(buffer.Position{Line: lineNum, Col: col}, selStart, selEnd) {
					st = st.Background(a.th.SelectionBg)
				}
				if hasBracket {
					here := buffer.Position{Line: lineNum, Col: col}
					cur := ed.Cursor
					onCursorBracket := here.Line == cur.Line && (here.Col == cur.Col || here.Col == cur.Col-1)
					if here == bracket || (onCursorBracket && isBracketRune(r)) {
						st = st.Background(a.th.BracketBg).Bold(true)
					}
				}

				if r == '\t' {
					for i := 0; i < width; i++ {
						tx := gx + vcol + i - ed.ScrollX
						if tx >= gx && tx < w {
							a.screen.SetContent(tx, y, ' ', nil, st)
						}
					}
				} else if x >= gx {
					a.screen.SetContent(x, y, r, nil, st)
				}
			}
			vcol += width
			if gx+vcol-ed.ScrollX >= w && vcol > ed.ScrollX+textW {
				break
			}
		}
	}

	// Cursor.
	if a.mode == modeNormal || a.mode == modeConfirm || a.mode == modeReplace {
		vcol := editor.VisualCol(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.TabSize)
		cx := gx + vcol - ed.ScrollX
		cy := top + ed.Cursor.Line - ed.ScrollY
		if cx >= gx && cx < w && cy >= top && cy < top+h {
			a.screen.ShowCursor(cx, cy)
		} else {
			a.screen.HideCursor()
		}
	} else if a.mode != modePrompt {
		a.screen.HideCursor()
	}
}

func mergeFg(base tcell.Style, span syntax.Span, a *App) tcell.Style {
	fg, _, attrs := span.Style.Decompose()
	_, bg, _ := base.Decompose()
	return tcell.StyleDefault.Foreground(fg).Background(bg).Attributes(attrs)
}

func isBracketRune(r rune) bool {
	switch r {
	case '(', ')', '[', ']', '{', '}':
		return true
	}
	return false
}

func inRange(p, start, end buffer.Position) bool {
	return !p.Less(start) && p.Less(end)
}

func (a *App) drawStatusBar() {
	w, h := a.screen.Size()
	y := h - 1
	st := a.baseStyle().Background(a.th.StatusBg).Foreground(a.th.StatusFg)
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, y, ' ', nil, st)
	}

	switch a.mode {
	case modePrompt:
		a.drawPromptLine(y, st)
		return
	case modeConfirm:
		drawText(a.screen, 1, y, st.Foreground(a.th.AccentFg).Bold(true), a.confirm.message)
		return
	case modeReplace:
		msg := fmt.Sprintf("Replace? (y)es (n)o (a)ll (q)uit — %d replaced", a.replace.count)
		drawText(a.screen, 1, y, st.Foreground(a.th.AccentFg).Bold(true), msg)
		return
	}

	t := a.curTab()
	ed := t.ed

	// Right segment first so we know how much room the left side has.
	lineEnding := "LF"
	if ed.Buf.LineEnding == "\r\n" {
		lineEnding = "CRLF"
	}
	right := fmt.Sprintf(" %s  %s  %s  Ln %d, Col %d ",
		t.hl.Language(), "UTF-8", lineEnding,
		ed.Cursor.Line+1,
		editor.VisualCol(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.TabSize)+1)
	if t.gitBranch != "" {
		right = fmt.Sprintf("  %s %s", t.gitBranch, right)
	}
	rx := w - runewidth.StringWidth(right)
	if rx > 0 {
		drawText(a.screen, rx, y, st.Foreground(a.th.DimFg), right)
	}

	var left string
	leftStyle := st
	if a.msg != "" {
		left = " " + a.msg
		if a.msgErr {
			leftStyle = st.Foreground(a.th.ErrorFg).Bold(true)
		} else {
			leftStyle = st.Foreground(a.th.AccentFg)
		}
	} else {
		name := a.displayPath(ed.Buf.Path)
		if name == "" {
			name = ed.Buf.Name()
		}
		flags := ""
		if ed.Buf.Modified() {
			flags += " ●"
		}
		if ed.Buf.ReadOnly {
			flags += " [RO]"
		}
		if fileMissing(ed.Buf.Path) {
			flags += " [deleted — Ctrl+S recreates]"
		}
		left = " " + name + flags
	}
	maxLeft := rx - 1
	if a.msg != "" && runewidth.StringWidth(left) > maxLeft {
		// A long message outranks the right-side info: give it the full
		// width and truncate its tail, never its start.
		for x := 0; x < w; x++ {
			a.screen.SetContent(x, y, ' ', nil, st)
		}
		drawText(a.screen, 0, y, leftStyle, runewidth.Truncate(left, w-1, "…"))
		return
	}
	if maxLeft > 0 {
		if runewidth.StringWidth(left) > maxLeft {
			// Truncate from the left: the filename at the end matters most.
			left = truncateLeft(left, maxLeft)
		}
		drawText(a.screen, 0, y, leftStyle, left)
	}
}

// displayPath shortens a path for the status bar: relative to the working
// directory when inside it, ~ for the home directory.
func (a *App) displayPath(p string) string {
	if p == "" {
		return ""
	}
	if rel, err := filepath.Rel(a.workDir, p); err == nil && !strings.HasPrefix(rel, "..") {
		// Lead with the opened project folder, then the path inside it.
		return filepath.Base(a.workDir) + " › " + rel
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

// truncateLeft keeps the tail of s within width cells, prefixing "…".
func truncateLeft(s string, width int) string {
	if runewidth.StringWidth(s) <= width {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 && runewidth.StringWidth(string(rs))+1 > width {
		rs = rs[1:]
	}
	return "…" + string(rs)
}

func (a *App) drawPromptLine(y int, st tcell.Style) {
	p := a.prompt
	label := " " + p.label
	drawText(a.screen, 0, y, st.Foreground(a.th.AccentFg).Bold(true), label)
	x := runewidth.StringWidth(label)
	drawText(a.screen, x, y, st, string(p.input))
	cx := x + runewidth.StringWidth(string(p.input[:p.cursor]))
	w, _ := a.screen.Size()
	if p.onVert != nil {
		hint := "↓/↑ step · Enter submit · Esc back"
		if p.enterSteps {
			hint = "↓/↑ match · Esc done · Ctrl+Q cancel"
		}
		hw := runewidth.StringWidth(hint)
		if cx+2+hw < w {
			drawText(a.screen, w-hw-1, y, st.Dim(true), hint)
		}
	}
	if cx < w {
		a.screen.ShowCursor(cx, y)
	}
}

// --- list overlay ---

func (a *App) drawList() {
	l := a.list
	w, h := a.screen.Size()
	bw := min(64, w-4)
	if bw < 20 {
		bw = w - 2
	}
	maxRows := min(14, h-6)
	rows := min(len(l.filtered), maxRows)
	bh := rows + 4 // border + title/input + items + border
	bx := (w - bw) / 2
	// Anchor the box to the max height so it never jumps as rows come and
	// go (double-clicks depend on rows staying put).
	by := max(1, (h-(maxRows+4))/3)

	border := a.baseStyle().Background(a.th.OverlayBg).Foreground(a.th.OverlayBorder)
	inner := a.baseStyle().Background(a.th.OverlayBg).Foreground(a.th.OverlayFg)

	// Box fill and border.
	for yy := by; yy < by+bh; yy++ {
		for xx := bx; xx < bx+bw; xx++ {
			a.screen.SetContent(xx, yy, ' ', nil, inner)
		}
	}
	drawBox(a, bx, by, bw, bh, border)
	title := " " + l.title + " "
	drawText(a.screen, bx+2, by, border.Foreground(a.th.AccentFg).Bold(true), title)

	// Input line.
	inputY := by + 1
	q := "› " + string(l.input)
	drawText(a.screen, bx+2, inputY, inner.Bold(true), runewidth.Truncate(q, bw-4, "…"))
	a.screen.ShowCursor(bx+2+runewidth.StringWidth("› "+string(l.input[:l.cursor])), inputY)

	// Keep selection in the visible window.
	if l.sel < l.top {
		l.top = l.sel
	}
	if l.sel >= l.top+rows {
		l.top = l.sel - rows + 1
	}

	// Remember geometry for mouse hit-testing (rows start at y+2).
	a.listBox = struct{ x, y, w, rows int }{bx, by, bw, rows}

	for i := 0; i < rows; i++ {
		idx := l.top + i
		if idx >= len(l.filtered) {
			break
		}
		item := l.items[l.filtered[idx]]
		yy := by + 2 + i
		st := inner
		if idx == l.sel {
			st = st.Background(a.th.OverlaySelBg).Bold(true)
			for xx := bx + 1; xx < bx+bw-1; xx++ {
				a.screen.SetContent(xx, yy, ' ', nil, st)
			}
		}
		label := runewidth.Truncate(item.label, bw-4-runewidth.StringWidth(item.detail)-2, "…")
		drawText(a.screen, bx+2, yy, st, label)
		if item.detail != "" {
			dx := bx + bw - 2 - runewidth.StringWidth(item.detail)
			drawText(a.screen, dx, yy, st.Foreground(a.th.DimFg), item.detail)
		}
	}

	countLine := fmt.Sprintf(" %d/%d ", len(l.filtered), len(l.items))
	drawText(a.screen, bx+bw-2-runewidth.StringWidth(countLine), by+bh-1, border, countLine)
}

func drawBox(a *App, x, y, w, h int, st tcell.Style) {
	for xx := x + 1; xx < x+w-1; xx++ {
		a.screen.SetContent(xx, y, '─', nil, st)
		a.screen.SetContent(xx, y+h-1, '─', nil, st)
	}
	for yy := y + 1; yy < y+h-1; yy++ {
		a.screen.SetContent(x, yy, '│', nil, st)
		a.screen.SetContent(x+w-1, yy, '│', nil, st)
	}
	a.screen.SetContent(x, y, '╭', nil, st)
	a.screen.SetContent(x+w-1, y, '╮', nil, st)
	a.screen.SetContent(x, y+h-1, '╰', nil, st)
	a.screen.SetContent(x+w-1, y+h-1, '╯', nil, st)
}

func drawText(s tcell.Screen, x, y int, st tcell.Style, text string) {
	for _, r := range text {
		s.SetContent(x, y, r, nil, st)
		x += runewidth.RuneWidth(r)
	}
}

// --- help screen ---

var helpLines = []string{
	"",
	"  Otter — fast, familiar, terminal-native",
	"",
	"  FILES                              EDITING",
	"  Ctrl+S        save                 Ctrl+Z / Ctrl+Y   undo / redo",
	"  Ctrl+E, Alt+S save as…             Ctrl+X / C / V    cut / copy / paste",
	"  Ctrl+O        file browser         Ctrl+K            delete line",
	"  Ctrl+N        new file             Ctrl+D            duplicate line",
	"  Ctrl+W        close tab            Alt+Up / Down     move line up / down",
	"  Ctrl+Q        quit                 Ctrl+/ or Alt+/   toggle comment",
	"                                     ( [ { \" ' \u0060       auto-close pairs",
	"                                     Tab / Shift+Tab   indent / dedent",
	"  NAVIGATION                         Alt+Backspace     delete word left",
	"  Ctrl+G        go to line",
	"  Ctrl+Home/End document start/end   SEARCH",
	"  Alt+< / Alt+> document start/end   Ctrl+F            find (smart case)",
	"  Ctrl+Left/Right   word jump        ↓ / ↑ in find     next / previous",
	"  Alt+B / Alt+F     word jump        F3, Alt+N / Alt+P next / previous",
	"  Home          smart home           Ctrl+R            find & replace",
	"  PgUp / PgDn   page up / down       Ctrl+R in prompt  toggle regex",
	"                                     Esc               clear highlights",
	"  TABS",
	"  Ctrl+PgUp/PgDn  previous / next    SELECTION",
	"  Alt+, / Alt+.   previous / next    Shift+arrows      select",
	"                                     Ctrl+A            select all",
	"  COMMANDS                           Mouse drag        select",
	"  Ctrl+P        command palette      Double-click      select word",
	"  F1            this help            Triple-click      select line",
	"",
	"  macOS: Alt = the Option key; it only works when your terminal",
	"  sends Option as Meta/Alt (see README). Otherwise rebind any",
	"  command to a Ctrl key via keybindings.json.",
	"",
	"  Ctrl+Shift+key runs the same command as Ctrl+key (modern terminals).",
	"",
	"  The command palette (Ctrl+P) lists every command, including",
	"  Format Document, Set Language, Set Theme, and Toggle Line Numbers.",
	"",
	"  Config file: ~/.config/otter/otter.toml   (see README)",
	"  Custom keys: keybindings.json — any command, any key (see README)",
	"",
	"  Browser (Ctrl+O): Enter expands folders, double-click one to scope",
	"  into it, .. goes up, + makes a new file or folder (relative paths",
	"  work), Ctrl+D deletes the selection (confirms first), and dragging",
	"  a file onto a folder moves it (Alt = copy).",
	"",
	"  Theme picker previews live as you move; Esc reverts, Enter keeps.",
	"",
	"  Press Esc or q to close this help.",
	"",
}

func (a *App) drawHelp() {
	w, h := a.screen.Size()
	st := a.baseStyle()
	a.screen.HideCursor()
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			a.screen.SetContent(x, y, ' ', nil, st)
		}
	}
	maxTop := max(0, len(helpLines)-(h-1))
	if a.helpTop > maxTop {
		a.helpTop = maxTop
	}
	for row := 0; row < h-1; row++ {
		i := a.helpTop + row
		if i >= len(helpLines) {
			break
		}
		line := helpLines[i]
		style := st
		if strings.HasPrefix(strings.TrimSpace(line), "Otter —") {
			style = st.Foreground(a.th.AccentFg).Bold(true)
		}
		drawText(a.screen, 0, row, style, line)
	}
	bar := a.baseStyle().Background(a.th.StatusBg).Foreground(a.th.DimFg)
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, h-1, ' ', nil, bar)
	}
	drawText(a.screen, 1, h-1, bar, "Help — arrows scroll, Esc closes")
}
