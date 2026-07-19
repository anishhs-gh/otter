package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/anishhs-gh/otter/internal/editor"
	"github.com/gdamore/tcell/v2"
)

func (a *App) handleKey(ev *tcell.EventKey) {
	switch a.mode {
	case modePrompt:
		a.handlePromptKey(ev)
	case modeList:
		a.handleListKey(ev)
	case modeConfirm:
		a.handleConfirmKey(ev)
	case modeReplace:
		a.handleReplaceKey(ev)
	case modeHelp:
		a.handleHelpKey(ev)
	default:
		a.handleNormalKey(ev)
	}
}

// normalizeCtrlRune folds modern-protocol key reports onto their classic
// forms. Terminals speaking kitty CSI-u or xterm modifyOtherKeys (tcell
// enables both) report Ctrl+Shift+letter as a rune with ModCtrl set rather
// than a control code; shift never changes a command's meaning, so fold it
// back onto the plain Ctrl+letter key. Ctrl+H/I/M are the Backspace, Tab,
// and Enter bytes, so they fold onto those keys.
func normalizeCtrlRune(ev *tcell.EventKey) *tcell.EventKey {
	if ev.Key() != tcell.KeyRune || ev.Modifiers()&tcell.ModCtrl == 0 {
		return ev
	}
	r := ev.Rune()
	if r >= 'A' && r <= 'Z' {
		r += 'a' - 'A'
	}
	mods := ev.Modifiers() &^ (tcell.ModCtrl | tcell.ModShift)
	switch {
	case r == 'h':
		return tcell.NewEventKey(tcell.KeyBackspace, 0, mods)
	case r == 'i':
		return tcell.NewEventKey(tcell.KeyTab, 0, mods)
	case r == 'm':
		return tcell.NewEventKey(tcell.KeyEnter, 0, mods)
	case r >= 'a' && r <= 'z':
		return tcell.NewEventKey(tcell.KeyCtrlA+tcell.Key(r-'a'), r, mods|tcell.ModCtrl)
	case r == ' ':
		return tcell.NewEventKey(tcell.KeyCtrlSpace, 0, mods|tcell.ModCtrl)
	case r == '\\':
		return tcell.NewEventKey(tcell.KeyCtrlBackslash, 0, mods|tcell.ModCtrl)
	}
	return ev
}

func (a *App) handleNormalKey(ev *tcell.EventKey) {
	ev = normalizeCtrlRune(ev)
	// User bindings from keybindings.json run first so they can override
	// the defaults below.
	if len(a.keyBinds) > 0 {
		if ks := eventKeyString(ev); ks != "" {
			if id, ok := a.keyBinds[ks]; ok {
				a.runCommand(id)
				return
			}
		}
	}
	t := a.curTab()
	ed := t.ed
	shift := ev.Modifiers()&tcell.ModShift != 0
	ctrl := ev.Modifiers()&tcell.ModCtrl != 0
	alt := ev.Modifiers()&tcell.ModAlt != 0

	switch ev.Key() {
	case tcell.KeyCtrlS:
		a.saveTab(t, nil)
	case tcell.KeyCtrlQ:
		a.requestQuit()
	case tcell.KeyCtrlO:
		a.openFileFinder()
	case tcell.KeyCtrlP:
		a.openPalette()
	case tcell.KeyCtrlN:
		a.newTab(buffer.New(), "")
	case tcell.KeyCtrlW:
		a.closeCurrentTab()
	case tcell.KeyCtrlF:
		a.startSearch()
	case tcell.KeyCtrlR:
		a.startReplace()
	case tcell.KeyCtrlG:
		a.startGoToLine()
	case tcell.KeyCtrlZ:
		a.doUndo()
	case tcell.KeyCtrlY:
		a.doRedo()
	case tcell.KeyCtrlX:
		a.doCut()
	case tcell.KeyCtrlC:
		a.doCopy()
	case tcell.KeyCtrlV:
		a.doPaste()
	case tcell.KeyCtrlA:
		ed.SelectAll()
	case tcell.KeyCtrlK:
		text := ed.DeleteLine()
		if text != "" {
			a.clip = text
			writeSystemClipboard(a.screen, text)
		}
	case tcell.KeyCtrlD:
		ed.DuplicateLine()
	case tcell.KeyCtrlE:
		a.commandSaveAs()
	case tcell.KeyCtrlUnderscore: // what terminals send for Ctrl+/
		a.toggleComment()
	case tcell.KeyF1:
		a.mode = modeHelp
		a.helpTop = 0
	case tcell.KeyF3:
		if shift {
			a.findNext(-1)
		} else {
			a.findNext(1)
		}
	case tcell.KeyEscape:
		ed.ClearSelection()
		t.clearSearch()
	case tcell.KeyEnter:
		ed.InsertNewline()
	case tcell.KeyTab:
		ed.InsertTab()
	case tcell.KeyBacktab:
		ed.DedentSelection()
	// Terminals disagree on what the Backspace key sends (0x7f vs 0x08,
	// the latter doubling as Ctrl+H), so both mean backspace. Replace is
	// Ctrl+R only.
	case tcell.KeyBackspace2, tcell.KeyBackspace:
		switch {
		case alt:
			ed.DeleteWordLeft()
		case a.cfg.AutoPairs && ed.BackspacePair():
			// deleted both halves of an empty pair
		default:
			ed.Backspace()
		}
	case tcell.KeyDelete:
		ed.Delete()
	case tcell.KeyLeft:
		switch {
		case ctrl || (alt && !shift):
			ed.MoveWordLeft(shift)
		default:
			ed.MoveLeft(shift)
		}
	case tcell.KeyRight:
		switch {
		case ctrl || (alt && !shift):
			ed.MoveWordRight(shift)
		default:
			ed.MoveRight(shift)
		}
	case tcell.KeyUp:
		if alt {
			ed.MoveLineUp()
		} else {
			ed.MoveVert(-1, shift)
		}
	case tcell.KeyDown:
		if alt {
			ed.MoveLineDown()
		} else {
			ed.MoveVert(1, shift)
		}
	case tcell.KeyHome:
		if ctrl {
			ed.MoveDocStart(shift)
		} else {
			ed.MoveHome(shift)
		}
	case tcell.KeyEnd:
		if ctrl {
			ed.MoveDocEnd(shift)
		} else {
			ed.MoveEnd(shift)
		}
	case tcell.KeyPgUp:
		if ctrl {
			a.switchTab(-1)
		} else {
			ed.MoveVert(-a.pageSize(), shift)
		}
	case tcell.KeyPgDn:
		if ctrl {
			a.switchTab(1)
		} else {
			ed.MoveVert(a.pageSize(), shift)
		}
	case tcell.KeyRune:
		r := ev.Rune()
		if alt {
			switch r {
			case ',':
				a.switchTab(-1)
			case '.':
				a.switchTab(1)
			case 's', 'S':
				a.commandSaveAs()
			// Emacs-style aliases: stock macOS Terminal.app sends Esc b /
			// Esc f for Option+arrows, and Alt+N/P/</> fill the gaps left
			// by keys macOS reserves (F3, Ctrl+arrows, missing Home/End).
			case 'n', 'N':
				a.findNext(1)
			case 'p', 'P':
				a.findNext(-1)
			case 'b', 'B':
				ed.MoveWordLeft(false)
			case 'f', 'F':
				ed.MoveWordRight(false)
			case '<':
				ed.MoveDocStart(false)
			case '>':
				ed.MoveDocEnd(false)
			// Alt+/ toggles comments for terminals that never transmit
			// Ctrl+/ — stock macOS Terminal.app included.
			case '/':
				a.toggleComment()
			}
			return
		}
		if ctrl && r == '/' {
			a.toggleComment()
			return
		}
		if ed.Buf.ReadOnly {
			a.setMessage("read-only buffer (open without --readonly to edit)", false)
			return
		}
		if a.cfg.AutoPairs && ed.TypeAutoPair(r) {
			return
		}
		ed.InsertRune(r)
	}
}

func (a *App) pageSize() int {
	return max(1, a.editorHeight()-1)
}

func (a *App) editorTop() int {
	return 1 // tab bar is always shown
}

// --- prompt mode ---

func (a *App) handlePromptKey(ev *tcell.EventKey) {
	p := a.prompt
	fireChange := func() {
		if p.onChange != nil {
			p.onChange(string(p.input))
		}
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		// Browser-style find: Esc accepts in place (stay at the current
		// match); other prompts treat Esc as cancel.
		if p.enterSteps {
			a.closePrompt()
			if p.onSubmit != nil {
				p.onSubmit(string(p.input))
			}
			return
		}
		a.closePrompt()
		if p.onCancel != nil {
			p.onCancel()
		}
	case tcell.KeyCtrlQ:
		a.closePrompt()
		if p.onCancel != nil {
			p.onCancel()
		}
	case tcell.KeyEnter:
		// Browser-style find: Enter jumps to the next match and keeps the
		// prompt open; Esc finishes.
		if p.enterSteps && p.onVert != nil && len(p.input) > 0 {
			p.onVert(1)
			return
		}
		a.closePrompt()
		if p.onSubmit != nil {
			p.onSubmit(string(p.input))
		}
	case tcell.KeyCtrlR:
		// Toggle regex inside search/replace prompts.
		if strings.HasPrefix(p.label, "Find") || strings.HasPrefix(p.label, "Replace") {
			a.toggleRegexSearch()
			base := strings.SplitN(p.label, " (", 2)[0]
			base = strings.TrimSuffix(base, ": ")
			if a.curTab().searchRegex {
				p.label = base + " (regex): "
			} else {
				p.label = base + ": "
			}
			fireChange()
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if p.cursor > 0 {
			p.input = append(p.input[:p.cursor-1], p.input[p.cursor:]...)
			p.cursor--
			fireChange()
		}
	case tcell.KeyDelete:
		if p.cursor < len(p.input) {
			p.input = append(p.input[:p.cursor], p.input[p.cursor+1:]...)
			fireChange()
		}
	case tcell.KeyCtrlU:
		p.input = p.input[:0]
		p.cursor = 0
		fireChange()
	case tcell.KeyLeft:
		if p.cursor > 0 {
			p.cursor--
		}
	case tcell.KeyRight:
		if p.cursor < len(p.input) {
			p.cursor++
		}
	case tcell.KeyDown:
		if p.onVert != nil {
			p.onVert(1)
		}
	case tcell.KeyUp:
		if p.onVert != nil {
			p.onVert(-1)
		}
	case tcell.KeyHome:
		p.cursor = 0
	case tcell.KeyEnd:
		p.cursor = len(p.input)
	case tcell.KeyCtrlV:
		if text := readSystemClipboard(); text != "" {
			p.insert(strings.ReplaceAll(text, "\n", " "))
			fireChange()
		} else if a.clip != "" {
			p.insert(strings.ReplaceAll(a.clip, "\n", " "))
			fireChange()
		}
	case tcell.KeyRune:
		p.insert(string(ev.Rune()))
		fireChange()
	}
}

// --- list overlay mode ---

func (a *App) handleListKey(ev *tcell.EventKey) {
	l := a.list
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyCtrlQ, tcell.KeyCtrlP, tcell.KeyCtrlO:
		onDismiss := l.onDismiss
		a.closeList()
		if onDismiss != nil {
			onDismiss()
		}
	case tcell.KeyEnter:
		if len(l.filtered) > 0 {
			item := l.items[l.filtered[l.sel]]
			a.lastListFilter = string(l.input)
			a.lastListSel = item
			a.closeList()
			item.action()
		} else if l.freeText != nil {
			raw := string(l.input)
			a.lastListFilter = raw
			a.lastListSel = listItem{}
			a.closeList()
			l.freeText(raw)
		} else {
			a.closeList()
		}
	case tcell.KeyUp:
		if l.sel > 0 {
			l.sel--
			a.fireListHover()
		}
	case tcell.KeyDown:
		if l.sel < len(l.filtered)-1 {
			l.sel++
			a.fireListHover()
		}
	case tcell.KeyPgUp:
		l.sel = max(0, l.sel-10)
		a.fireListHover()
	case tcell.KeyPgDn:
		l.sel = min(len(l.filtered)-1, l.sel+10)
		if l.sel < 0 {
			l.sel = 0
		}
		a.fireListHover()
	case tcell.KeyHome:
		l.sel = 0
		a.fireListHover()
	case tcell.KeyEnd:
		l.sel = max(0, len(l.filtered)-1)
		a.fireListHover()
	case tcell.KeyLeft:
		if l.cursor > 0 {
			l.cursor--
		} else if l.back != nil {
			// ← at the start of the filter goes back to the parent list.
			back, onDismiss := l.back, l.onDismiss
			a.closeList()
			if onDismiss != nil {
				onDismiss()
			}
			back()
		}
	case tcell.KeyRight:
		if l.cursor < len(l.input) {
			l.cursor++
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if l.cursor > 0 {
			l.input = append(l.input[:l.cursor-1], l.input[l.cursor:]...)
			l.cursor--
			l.refilter()
			a.fireListHover()
		}
	case tcell.KeyDelete, tcell.KeyCtrlD:
		// In the file browser, Ctrl+D (or forward-Delete; on a Mac that is
		// Fn+Delete — the plain Delete key sends Backspace) removes the
		// selected entry with a y/n confirmation. In other lists Delete
		// edits the filter.
		if len(l.filtered) > 0 {
			if it := l.items[l.filtered[l.sel]]; it.path != "" {
				a.closeList()
				a.browserDelete(it)
				return
			}
		}
		if ev.Key() == tcell.KeyDelete && l.cursor < len(l.input) {
			l.input = append(l.input[:l.cursor], l.input[l.cursor+1:]...)
			l.refilter()
			a.fireListHover()
		}
	case tcell.KeyCtrlU:
		l.input = l.input[:0]
		l.cursor = 0
		l.refilter()
		a.fireListHover()
	case tcell.KeyRune:
		l.insert(string(ev.Rune()))
		l.refilter()
		a.fireListHover()
	}
}

// fireListHover notifies the overlay that the highlighted row changed.
func (a *App) fireListHover() {
	l := a.list
	if l == nil || l.onHover == nil || len(l.filtered) == 0 {
		return
	}
	if l.sel >= 0 && l.sel < len(l.filtered) {
		l.onHover(l.filtered[l.sel])
	}
}

// --- confirm mode ---

func (a *App) handleConfirmKey(ev *tcell.EventKey) {
	c := a.confirm
	switch {
	case ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlQ:
		a.confirm = nil
		a.mode = modeNormal
		a.setMessage("cancelled", false)
	case ev.Key() == tcell.KeyRune && (ev.Rune() == 'y' || ev.Rune() == 'Y'):
		a.confirm = nil
		a.mode = modeNormal
		c.onYes()
	case ev.Key() == tcell.KeyRune && (ev.Rune() == 'n' || ev.Rune() == 'N'):
		a.confirm = nil
		a.mode = modeNormal
		c.onNo()
	}
}

// --- interactive replace mode ---

func (a *App) handleReplaceKey(ev *tcell.EventKey) {
	switch {
	case ev.Key() == tcell.KeyEscape || (ev.Key() == tcell.KeyRune && ev.Rune() == 'q'):
		a.endReplace()
	case ev.Key() == tcell.KeyRune && (ev.Rune() == 'y' || ev.Rune() == 'Y'):
		if !a.replaceCurrent() {
			a.endReplace()
		}
	case ev.Key() == tcell.KeyRune && (ev.Rune() == 'n' || ev.Rune() == 'N'):
		if !a.skipReplace() {
			a.endReplace()
		}
	case ev.Key() == tcell.KeyRune && (ev.Rune() == 'a' || ev.Rune() == 'A'):
		a.replaceAll()
		a.endReplace()
	}
}

// --- help mode ---

func (a *App) handleHelpKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyF1, tcell.KeyCtrlQ, tcell.KeyEnter:
		a.mode = modeNormal
	case tcell.KeyUp:
		a.helpTop = max(0, a.helpTop-1)
	case tcell.KeyDown:
		a.helpTop++
	case tcell.KeyPgUp:
		a.helpTop = max(0, a.helpTop-a.pageSize())
	case tcell.KeyPgDn:
		a.helpTop += a.pageSize()
	default:
		if ev.Key() == tcell.KeyRune && ev.Rune() == 'q' {
			a.mode = modeNormal
		}
	}
}

// --- mouse ---

func (a *App) handleMouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	btns := ev.Buttons()
	t := a.curTab()

	// Wheel scrolling works in every mode that shows the editor.
	if btns&tcell.WheelUp != 0 {
		if a.mode == modeHelp {
			a.helpTop = max(0, a.helpTop-3)
			return
		}
		if a.mode == modeList {
			a.list.sel = max(0, a.list.sel-3)
			return
		}
		a.followCursor = false
		t.ed.ScrollY = max(0, t.ed.ScrollY-3)
		return
	}
	if btns&tcell.WheelDown != 0 {
		if a.mode == modeHelp {
			a.helpTop += 3 // drawHelp clamps to the last line
			return
		}
		if a.mode == modeList {
			a.list.sel = min(len(a.list.filtered)-1, a.list.sel+3)
			if a.list.sel < 0 {
				a.list.sel = 0
			}
			return
		}
		a.followCursor = false
		maxY := max(0, t.ed.Buf.LineCount()-a.pageSize())
		t.ed.ScrollY = min(maxY, t.ed.ScrollY+3)
		return
	}

	if a.mode == modeList {
		a.handleListMouse(x, y, btns, ev.Modifiers())
		return
	}
	if a.mode != modeNormal {
		return
	}

	if btns&tcell.ButtonPrimary != 0 {
		// Scrollbar press or drag.
		if a.dragScrollV || a.dragScrollH || a.scrollbarHit(x, y) {
			a.followCursor = false
			a.dragScrollbar(x, y)
			return
		}
		// Tab bar click.
		if y == 0 {
			if x >= a.plusX0 && x < a.plusX1 && !a.mouseHeld {
				a.mouseHeld = true
				a.newTab(buffer.New(), "")
				return
			}
			for _, h := range a.tabHitRegions {
				if x >= h.x0 && x < h.x1 {
					if x >= h.closeX0 && x < h.closeX1 && !a.mouseHeld {
						a.mouseHeld = true
						a.cur = h.index
						a.closeCurrentTab()
						return
					}
					a.cur = h.index
					return
				}
			}
			return
		}
		pos, ok := a.posFromMouse(x, y)
		if !ok {
			return
		}
		a.followCursor = true
		if a.mouseHeld {
			// Drag: extend selection from the press point.
			t.ed.SetSelection(a.dragAnchor, pos)
			return
		}

		now := time.Now().UnixMilli()
		count := 1
		if now-a.lastClick.when < 450 && a.lastClick.x == x && a.lastClick.y == y {
			count = a.lastClick.count + 1
		}
		a.lastClick = clickInfo{x: x, y: y, count: count, when: now}
		a.mouseHeld = true

		switch {
		case count >= 3:
			start := buffer.Position{Line: pos.Line, Col: 0}
			end := buffer.Position{Line: pos.Line, Col: t.ed.Buf.LineLen(pos.Line)}
			t.ed.SetSelection(start, end)
			a.dragAnchor = start
		case count == 2:
			s, e := t.ed.WordAt(pos)
			t.ed.SetSelection(s, e)
			a.dragAnchor = s
		default:
			extend := ev.Modifiers()&tcell.ModShift != 0
			if extend {
				t.ed.SetSelection(a.dragAnchor, pos)
			} else {
				t.ed.Cursor = pos
				t.ed.ClearSelection()
				a.dragAnchor = pos
			}
			t.ed.Cursor = pos
		}
		return
	}

	// Button released.
	a.mouseHeld = false
	a.dragScrollV = false
	a.dragScrollH = false
}

// handleListMouse gives list overlays (palette, file browser, pickers)
// full mouse support: click to run a row, click outside to dismiss, and —
// in the file browser — drag a file onto a folder to move it (Alt copies).
func (a *App) handleListMouse(x, y int, btns tcell.ButtonMask, mods tcell.ModMask) {
	l := a.list
	rowsY0 := a.listBox.y + 2
	rowAt := func() (int, bool) {
		if y < rowsY0 || y >= rowsY0+a.listBox.rows ||
			x < a.listBox.x || x >= a.listBox.x+a.listBox.w {
			return 0, false
		}
		idx := l.top + (y - rowsY0)
		if idx >= len(l.filtered) {
			return 0, false
		}
		return idx, true
	}
	insideBox := x >= a.listBox.x && x < a.listBox.x+a.listBox.w &&
		y >= a.listBox.y && y < a.listBox.y+a.listBox.rows+4

	if btns&tcell.ButtonPrimary != 0 {
		idx, ok := rowAt()
		if !a.mouseHeld {
			a.mouseHeld = true
			if !insideBox {
				onDismiss := l.onDismiss
				a.closeList()
				if onDismiss != nil {
					onDismiss()
				}
				return
			}
			if !ok {
				a.listDrag.active = false
				return
			}
			l.sel = idx
			a.fireListHover()
			it := l.items[l.filtered[idx]]
			a.listDrag.active = it.path != "" && !it.isDir
			a.listDrag.srcIdx = l.filtered[idx]
			a.listDrag.moved = false
			return
		}
		if ok { // drag in progress
			if idx != l.sel {
				a.listDrag.moved = true
			}
			l.sel = idx
			if a.listDrag.active && a.listDrag.moved {
				src := l.items[a.listDrag.srcIdx]
				a.setMessage("drop "+filepath.Base(src.path)+" on a folder to move it (hold Alt to copy)", false)
			}
		}
		return
	}

	// Button released: finish a drag or treat as a click.
	if !a.mouseHeld {
		return
	}
	a.mouseHeld = false
	drag := a.listDrag
	a.listDrag.active = false
	idx, ok := rowAt()
	if !ok {
		return
	}
	if drag.active && drag.moved {
		src := l.items[drag.srcIdx]
		target := l.items[l.filtered[idx]]
		if target.isDir && target.path != "" {
			a.browserMove(src.path, target.path, mods&tcell.ModAlt != 0)
		} else {
			a.setMessage("drop cancelled — release over a folder to move", false)
		}
		return
	}
	l.sel = idx
	item := l.items[l.filtered[idx]]
	now := time.Now().UnixMilli()
	double := now-a.listClick.when < 450 && a.listClick.x == x && a.listClick.y == y
	a.listClick = clickInfo{x: x, y: y, when: now}
	a.lastListFilter = string(l.input)
	a.lastListSel = item
	if double && item.isDir && item.path != "" {
		// Double-click a folder: scope the tree to it.
		a.closeList()
		a.browserScope(item.path)
		return
	}
	a.closeList()
	item.action()
}

// scrollbarHit reports whether a fresh press at (x, y) lands on a bar.
func (a *App) scrollbarHit(x, y int) bool {
	if a.mouseHeld {
		return false
	}
	w, _ := a.screen.Size()
	top := a.editorTop()
	eh := a.editorHeight()
	if a.vbarOn && x == w-1 && y >= top && y < top+eh {
		return true
	}
	if a.hbarOn && y == top+eh && x >= a.gutterWidth() {
		return true
	}
	return false
}

// dragScrollbar maps a press/drag position on a bar to a scroll offset.
func (a *App) dragScrollbar(x, y int) {
	t := a.curTab()
	ed := t.ed
	w, _ := a.screen.Size()
	top := a.editorTop()
	eh := a.editorHeight()

	startV := a.dragScrollV
	startH := a.dragScrollH
	if !startV && !startH {
		// Fresh press: decide which bar owns the drag.
		if a.vbarOn && x == w-1 {
			a.dragScrollV = true
		} else {
			a.dragScrollH = true
		}
	}

	if a.dragScrollV {
		total := ed.Buf.LineCount()
		if total > eh {
			frac := float64(y-top) / float64(max(1, eh-1))
			ed.ScrollY = int(frac*float64(total-eh) + 0.5)
			ed.ScrollY = max(0, min(ed.ScrollY, total-eh))
		}
		return
	}

	gx := a.gutterWidth()
	trackW := max(1, w-gx-a.vbarWidth())
	textW := trackW
	if a.hContentW > textW {
		frac := float64(x-gx) / float64(max(1, trackW-1))
		ed.ScrollX = int(frac*float64(a.hContentW-textW) + 0.5)
		ed.ScrollX = max(0, min(ed.ScrollX, a.hContentW-textW))
	}
}

// posFromMouse converts screen coordinates to a buffer position.
func (a *App) posFromMouse(x, y int) (buffer.Position, bool) {
	t := a.curTab()
	top := a.editorTop()
	w, _ := a.screen.Size()
	if y < top || y >= top+a.editorHeight() {
		return buffer.Position{}, false
	}
	if a.vbarOn && x == w-1 {
		return buffer.Position{}, false
	}
	line := t.ed.ScrollY + (y - top)
	if line >= t.ed.Buf.LineCount() {
		line = t.ed.Buf.LineCount() - 1
	}
	if line < 0 {
		return buffer.Position{}, false
	}
	gx := a.gutterWidth()
	vcol := t.ed.ScrollX + max(0, x-gx)
	col := editor.ColFromVisual(t.ed.Buf.Line(line), vcol, t.ed.TabSize)
	return buffer.Position{Line: line, Col: col}, true
}
