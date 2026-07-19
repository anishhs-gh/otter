package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	goformat "go/format"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/anishhs-gh/otter/internal/editor"
	"github.com/anishhs-gh/otter/internal/search"
	"github.com/anishhs-gh/otter/internal/syntax"
	"github.com/anishhs-gh/otter/internal/theme"
)

// --- command palette ---

type command struct {
	id       string // stable name used in keybindings.json
	name     string
	shortcut string
	run      func()
}

// paletteHidden commands stay bindable in keybindings.json but are not
// listed in the palette (the find prompt already teaches ↓/↑).
var paletteHidden = map[string]bool{
	"find-next":     true,
	"find-previous": true,
}

func (a *App) commands() []command {
	return []command{
		{"save", "Save", "Ctrl+S", func() { a.saveTab(a.curTab(), nil) }},
		{"save-as", "Save As…", "Ctrl+E / Alt+S", func() { a.commandSaveAs() }},
		{"open-file", "Open File…", "Ctrl+O", func() { a.openFileFinder() }},
		{"new-file", "New File", "Ctrl+N", func() { a.newTab(buffer.New(), "") }},
		{"close-tab", "Close Tab", "Ctrl+W", func() { a.closeCurrentTab() }},
		{"next-tab", "Next Tab", "Ctrl+PgDn / Alt+.", func() { a.switchTab(1) }},
		{"previous-tab", "Previous Tab", "Ctrl+PgUp / Alt+,", func() { a.switchTab(-1) }},
		{"find", "Find", "Ctrl+F", func() { a.startSearch() }},
		{"find-next", "Find Next", "", func() { a.findNext(1) }},
		{"find-previous", "Find Previous", "", func() { a.findNext(-1) }},
		{"replace", "Replace", "Ctrl+R", func() { a.startReplace() }},
		{"go-to-line", "Go to Line…", "Ctrl+G", func() { a.startGoToLine() }},
		{"toggle-comment", "Toggle Comment", "Ctrl+/ / Alt+/", func() { a.toggleComment() }},
		{"toggle-regex-search", "Toggle Regex Search", "", func() { a.toggleRegexSearch() }},
		{"undo", "Undo", "Ctrl+Z", func() { a.doUndo() }},
		{"redo", "Redo", "Ctrl+Y", func() { a.doRedo() }},
		{"cut", "Cut", "Ctrl+X", func() { a.doCut() }},
		{"copy", "Copy", "Ctrl+C", func() { a.doCopy() }},
		{"paste", "Paste", "Ctrl+V", func() { a.doPaste() }},
		{"select-all", "Select All", "Ctrl+A", func() { a.curTab().ed.SelectAll() }},
		{"delete-line", "Delete Line", "Ctrl+K", func() { a.curTab().ed.DeleteLine() }},
		{"duplicate-line", "Duplicate Line", "Ctrl+D", func() { a.curTab().ed.DuplicateLine() }},
		{"move-line-up", "Move Line Up", "Alt+Up", func() { a.curTab().ed.MoveLineUp() }},
		{"move-line-down", "Move Line Down", "Alt+Down", func() { a.curTab().ed.MoveLineDown() }},
		{"format-document", "Format Document", "", func() { a.formatDocument() }},
		{"trim-trailing-whitespace", "Trim Trailing Whitespace", "", func() { a.curTab().ed.TrimTrailingWhitespace(); a.setMessage("trailing whitespace trimmed", false) }},
		{"set-language", "Set Language…", "", func() { a.pickLanguage() }},
		{"set-theme", "Set Theme…", "", func() { a.pickTheme() }},
		{"toggle-line-numbers", "Toggle Line Numbers", "", func() { a.cfg.LineNumbers = !a.cfg.LineNumbers }},
		{"toggle-auto-indent", "Toggle Auto-Indent", "", func() { a.cfg.AutoIndent = !a.cfg.AutoIndent; a.curTab().ed.AutoIndent = a.cfg.AutoIndent }},
		{"toggle-auto-pairs", "Toggle Auto-Pairs", "", func() {
			a.cfg.AutoPairs = !a.cfg.AutoPairs
			if a.cfg.AutoPairs {
				a.setMessage("auto-close pairs enabled", false)
			} else {
				a.setMessage("auto-close pairs disabled", false)
			}
		}},
		{"copy-path", "Copy Path", "", func() {
			p := a.curTab().ed.Buf.Path
			if p == "" {
				a.setMessage("buffer has no file path yet", false)
				return
			}
			a.clip = p
			writeSystemClipboard(a.screen, p)
			a.setMessage("copied "+p, false)
		}},
		{"copy-relative-path", "Copy Relative Path", "", func() {
			p := a.curTab().ed.Buf.Path
			if p == "" {
				a.setMessage("buffer has no file path yet", false)
				return
			}
			if rel, err := filepath.Rel(a.workDir, p); err == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			}
			a.clip = p
			writeSystemClipboard(a.screen, p)
			a.setMessage("copied "+p, false)
		}},
		{"refresh-git-status", "Refresh Git Status", "", func() { a.refreshGit(a.curTab()); a.setMessage("git status refreshed", false) }},
		{"help", "Help / Keybindings", "F1", func() { a.mode = modeHelp; a.helpTop = 0 }},
		{"quit", "Quit", "Ctrl+Q", func() { a.requestQuit() }},
	}
}

// runCommand executes a palette command by its stable id.
func (a *App) runCommand(id string) bool {
	for _, c := range a.commands() {
		if c.id == id {
			c.run()
			return true
		}
	}
	return false
}

func (a *App) openPalette() {
	cmds := a.commands()
	// Show user-customized keys alongside the defaults.
	custom := map[string][]string{}
	for ks, id := range a.keyBinds {
		custom[id] = append(custom[id], ks)
	}
	items := make([]listItem, 0, len(cmds))
	for _, c := range cmds {
		c := c
		// Hidden commands surface only once the user gives them a key.
		if paletteHidden[c.id] && custom[c.id] == nil {
			continue
		}
		detail := c.shortcut
		if ks, ok := custom[c.id]; ok {
			sort.Strings(ks)
			s := strings.Join(ks, " / ")
			if detail != "" {
				detail = s + " / " + detail
			} else {
				detail = s
			}
		}
		items = append(items, listItem{label: c.name, detail: detail, action: c.run})
	}
	a.openList("Command Palette", items, nil)
}

func (a *App) commandSaveAs() {
	t := a.curTab()
	a.openPrompt("Save as: ", t.ed.Buf.Path, nil, func(s string) {
		if s == "" {
			return
		}
		a.doSave(t, s)
	})
}

// --- search ---

func (a *App) startSearch() {
	t := a.curTab()
	origin := t.ed.Cursor
	initial := t.lastPattern
	if sel := t.ed.SelectedText(); sel != "" && !strings.Contains(sel, "\n") {
		initial = sel
	}
	label := "Find: "
	if t.searchRegex {
		label = "Find (regex): "
	}
	a.openPrompt(label, initial,
		func(s string) {
			a.applySearch(t, s, origin)
		},
		func(s string) {
			t.lastPattern = s
			if s == "" {
				t.clearSearch()
				return
			}
			ms := t.matches()
			if len(ms) == 0 {
				a.setMessage(fmt.Sprintf("no matches for %q", s), false)
			} else {
				a.setMessage(fmt.Sprintf("%d matches — Ctrl+F Enter resumes, Esc clears highlights", len(ms)), false)
			}
		})
	if initial != "" {
		a.applySearch(t, initial, origin)
	}
	// Browser-style: Enter/↓ next match, ↑ previous, prompt stays open;
	// Esc keeps the spot, Ctrl+Q cancels back to the origin.
	a.prompt.enterSteps = true
	a.prompt.onVert = func(dir int) { a.findNext(dir) }
	// Esc restores the pre-search cursor.
	orig := origin
	a.prompt.onCancel = func() {
		t.ed.Cursor = orig
		t.ed.ClearSelection()
		t.clearSearch()
	}
}

func (a *App) applySearch(t *Tab, pattern string, origin buffer.Position) {
	if pattern == "" {
		t.clearSearch()
		return
	}
	q, err := search.Compile(pattern, search.Options{
		Regex:         t.searchRegex,
		CaseSensitive: strings.ToLower(pattern) != pattern, // smart case
	})
	if err != nil {
		a.setMessage("regex error: "+err.Error(), true)
		t.clearSearch()
		return
	}
	t.searchQuery = q
	t.matchesVersion = -1
	before := origin
	if m, ok, _ := search.Next(t.matches(), buffer.Position{Line: before.Line, Col: before.Col - 1}); ok {
		t.ed.SetSelection(m.Start, m.End)
	}
}

func (a *App) findNext(dir int) {
	t := a.curTab()
	ms := t.matches()
	if len(ms) == 0 {
		if t.lastPattern == "" {
			a.startSearch()
			return
		}
		a.setMessage("no matches", false)
		return
	}
	var m search.Match
	var wrapped bool
	if dir > 0 {
		m, _, wrapped = search.Next(ms, t.ed.Cursor)
	} else {
		s, _ := t.ed.Selection()
		m, _, wrapped = search.Prev(ms, s)
	}
	t.ed.SetSelection(m.Start, m.End)
	if wrapped {
		a.setMessage("search wrapped", false)
	}
}

func (a *App) toggleRegexSearch() {
	t := a.curTab()
	t.searchRegex = !t.searchRegex
	if t.searchRegex {
		a.setMessage("regex search enabled", false)
	} else {
		a.setMessage("regex search disabled (plain text)", false)
	}
}

// --- replace ---

type replaceState struct {
	tab     *Tab
	repl    string
	current search.Match
	// start is where the sweep began; after wrapping we stop before it.
	start   buffer.Position
	wrapped bool
	count   int
	grouped bool
}

func (a *App) startReplace() {
	t := a.curTab()
	if t.ed.Buf.ReadOnly {
		a.setMessage("buffer is read-only", true)
		return
	}
	label := "Replace: "
	if t.searchRegex {
		label = "Replace (regex): "
	}
	origin := t.ed.Cursor
	a.openPrompt(label, t.lastPattern,
		func(s string) { a.applySearch(t, s, origin) },
		func(pattern string) {
			if pattern == "" {
				return
			}
			t.lastPattern = pattern
			if t.searchQuery == nil {
				a.applySearch(t, pattern, origin)
			}
			if t.searchQuery == nil {
				return
			}
			a.openPrompt("With: ", "", nil, func(repl string) {
				ms := t.matches()
				if len(ms) == 0 {
					a.setMessage(fmt.Sprintf("no matches for %q", pattern), false)
					return
				}
				// Start the sweep at the selected match (↓/↑ may have moved
				// it); Selection falls back to the cursor when nothing is
				// selected.
				from, _ := t.ed.Selection()
				m, _, _ := search.Next(ms, buffer.Position{Line: from.Line, Col: from.Col - 1})
				a.replace = &replaceState{tab: t, repl: repl, current: m, start: m.Start}
				t.ed.SetSelection(m.Start, m.End)
				a.mode = modeReplace
			})
		})
	// ↓/↑ pick the starting match without leaving the prompt.
	a.prompt.onVert = func(dir int) { a.findNext(dir) }
}

// replaceCurrent substitutes the active match and advances. Returns false
// when no matches remain.
func (a *App) replaceCurrent() bool {
	r := a.replace
	t := r.tab
	m := r.current
	text := t.searchQuery.Expand(m, r.repl)
	t.ed.Buf.Replace(m.Start, m.End, text, t.ed.Cursor, buffer.EndOf(m.Start, text), r.grouped)
	r.grouped = true
	r.count++
	t.ed.Cursor = buffer.EndOf(m.Start, text)
	t.ed.ClearSelection()
	return a.advanceReplace(t.ed.Cursor)
}

func (a *App) skipReplace() bool {
	return a.advanceReplace(a.replace.current.End)
}

func (a *App) advanceReplace(from buffer.Position) bool {
	r := a.replace
	t := r.tab
	ms := t.matches()
	if len(ms) == 0 {
		return false
	}
	// Col-1 turns Next's strict > into >=, so a match starting exactly at
	// `from` (adjacent match, or one at cursor after a replacement) is found.
	m, ok, wrapped := search.Next(ms, buffer.Position{Line: from.Line, Col: from.Col - 1})
	if !ok {
		return false
	}
	if wrapped {
		r.wrapped = true
	}
	// Stop once the sweep comes back around to (or past) where it began.
	if r.wrapped && !m.Start.Less(r.start) {
		return false
	}
	r.current = m
	t.ed.SetSelection(m.Start, m.End)
	return true
}

func (a *App) replaceAll() {
	r := a.replace
	t := r.tab
	// Replace back-to-front so earlier positions stay valid.
	ms := t.matches()
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		text := t.searchQuery.Expand(m, r.repl)
		t.ed.Buf.Replace(m.Start, m.End, text, t.ed.Cursor, buffer.EndOf(m.Start, text), r.grouped)
		r.grouped = true
		r.count++
	}
	t.ed.Cursor = t.ed.Buf.Clamp(t.ed.Cursor)
	t.ed.ClearSelection()
}

func (a *App) endReplace() {
	if a.replace != nil {
		a.setMessage(fmt.Sprintf("replaced %d occurrence(s)", a.replace.count), false)
		a.replace.tab.clearSearch()
	}
	a.replace = nil
	a.mode = modeNormal
}

// --- goto line ---

func (a *App) startGoToLine() {
	t := a.curTab()
	a.openPrompt(fmt.Sprintf("Go to line (1-%d): ", t.ed.Buf.LineCount()), "", nil, func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		n, err := strconv.Atoi(strings.TrimPrefix(s, ":"))
		if err != nil {
			a.setMessage("not a line number: "+s, true)
			return
		}
		t.ed.GoToLine(n)
	})
}

// --- comment / language / theme ---

func (a *App) toggleComment() {
	t := a.curTab()
	prefix := editor.CommentPrefix(t.hl.Language())
	if prefix == "" {
		a.setMessage("no line comment known for "+t.hl.Language(), false)
		return
	}
	t.ed.ToggleComment(prefix)
}

func (a *App) pickLanguage() {
	t := a.curTab()
	active := t.hl.Language()
	names := syntax.LanguageNames()
	items := make([]listItem, 0, len(names)+2)
	items = append(items, listItem{label: "‹ Back", action: func() { a.openPalette() }})
	items = append(items, listItem{label: "Plain Text", detail: currentMark(active == ""), action: func() {
		t.hl.SetLexer(nil)
		t.ed.Buf.Language = ""
	}})
	for _, n := range names {
		n := n
		items = append(items, listItem{label: n, detail: currentMark(n == active), action: func() {
			t.hl.SetLexer(syntax.Detect(n, "", ""))
			t.ed.Buf.Language = n
		}})
	}
	a.openList("Set Language", items, nil)
	a.list.back = func() { a.openPalette() }
	a.selectCurrentItem()
}

// currentMark labels the active entry in pickers.
func currentMark(active bool) string {
	if active {
		return "✓ current"
	}
	return ""
}

// selectCurrentItem moves the list highlight onto the "✓ current" row.
func (a *App) selectCurrentItem() {
	for fi, idx := range a.list.filtered {
		if a.list.items[idx].detail == "✓ current" {
			a.list.sel = fi
			return
		}
	}
}

// applyThemeByName switches the live theme and rebuilds every tab's
// highlighter; it reports whether the name was a real theme.
func (a *App) applyThemeByName(n string) bool {
	th, ok := theme.Get(n)
	if !ok {
		return false
	}
	a.th = th
	for _, t := range a.tabs {
		lang := t.ed.Buf.Language
		hl := syntax.New(th.ChromaStyle, a.baseStyle())
		if a.cfg.SyntaxHighlighting {
			hl.SetLexer(syntax.Detect(lang, t.ed.Buf.Path, t.ed.Buf.String()))
		}
		t.hl = hl
	}
	return true
}

func (a *App) pickTheme() {
	// prev is restored when the picker closes without a choice; moving the
	// highlight previews each theme live.
	prev := a.cfg.Theme
	items := []listItem{{label: "‹ Back", action: func() { a.applyThemeByName(prev); a.openPalette() }}}
	for _, n := range theme.Names() {
		n := n
		items = append(items, listItem{label: n, detail: currentMark(n == prev), action: func() {
			a.cfg.Theme = n
			a.applyThemeByName(n)
		}})
	}
	a.openList("Set Theme — preview follows the highlight", items, nil)
	a.list.back = func() { a.openPalette() }
	a.list.onDismiss = func() { a.applyThemeByName(prev) }
	a.list.onHover = func(idx int) {
		// Highlighting "‹ Back" (or any non-theme row) restores the
		// active theme instead of keeping the last preview.
		if !a.applyThemeByName(a.list.items[idx].label) {
			a.applyThemeByName(prev)
		}
	}
	a.selectCurrentItem()
}

// --- clipboard ---

func (a *App) doCopy() {
	text := a.curTab().ed.CopyText()
	a.clip = text
	writeSystemClipboard(a.screen, text)
	a.setMessage(fmt.Sprintf("copied %d chars", len([]rune(text))), false)
}

func (a *App) doCut() {
	text := a.curTab().ed.Cut()
	if text == "" {
		return
	}
	a.clip = text
	writeSystemClipboard(a.screen, text)
}

func (a *App) doPaste() {
	text := readSystemClipboard()
	if text == "" {
		text = a.clip
	}
	if text == "" {
		a.setMessage("clipboard is empty", false)
		return
	}
	a.curTab().ed.InsertText(text)
}

func (a *App) doUndo() {
	if !a.curTab().ed.Undo() {
		a.setMessage("nothing to undo", false)
	}
}

func (a *App) doRedo() {
	if !a.curTab().ed.Redo() {
		a.setMessage("nothing to redo", false)
	}
}

// --- formatter ---

// formatters maps a language name to a stdin→stdout formatter invocation.
var formatters = map[string][]string{
	"Go":         {"gofmt"},
	"Rust":       {"rustfmt", "--emit", "stdout"},
	"Python":     {"black", "-q", "-"},
	"JavaScript": {"prettier", "--stdin-filepath", "file.js"},
	"TypeScript": {"prettier", "--stdin-filepath", "file.ts"},
	"JSON":       {"prettier", "--stdin-filepath", "file.json"},
	"CSS":        {"prettier", "--stdin-filepath", "file.css"},
	"HTML":       {"prettier", "--stdin-filepath", "file.html"},
	"markdown":   {"prettier", "--stdin-filepath", "file.md"},
	"YAML":       {"prettier", "--stdin-filepath", "file.yaml"},
	"Lua":        {"stylua", "-"},
	"Bash":       {"shfmt"},
	"C":          {"clang-format"},
	"C++":        {"clang-format"},
}

// builtinFormatters need no external tools: Go via go/format and JSON via
// encoding/json ship inside the binary. They are used when the language's
// preferred external tool is not installed.
var builtinFormatters = map[string]func(string) (string, error){
	"Go":   formatGoBuiltin,
	"JSON": formatJSONBuiltin,
}

func formatGoBuiltin(text string) (string, error) {
	out, err := goformat.Source([]byte(text))
	if err != nil {
		return "", fmt.Errorf("gofmt: %v", err)
	}
	return string(out), nil
}

func formatJSONBuiltin(text string) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(strings.TrimSpace(text)), "", "  "); err != nil {
		return "", fmt.Errorf("invalid JSON: %v", err)
	}
	buf.WriteByte('\n')
	return buf.String(), nil
}

// installHints tells users how to get each formatter when it is missing.
var installHints = map[string]string{
	"gofmt":        "comes with Go: https://go.dev/dl",
	"black":        "pip install black",
	"prettier":     "npm i -g prettier (or npm i -D in your project)",
	"rustfmt":      "rustup component add rustfmt",
	"stylua":       "brew install stylua",
	"shfmt":        "brew install shfmt",
	"clang-format": "brew install clang-format",
}

// resolveFormatter finds the formatter binary: on PATH first, then the
// project-local node_modules/.bin (npm devDependencies).
func resolveFormatter(argv []string) ([]string, error) {
	name := argv[0]
	if _, err := exec.LookPath(name); err == nil {
		return argv, nil
	}
	local := filepath.Join("node_modules", ".bin", name)
	if info, err := os.Stat(local); err == nil && !info.IsDir() {
		return append([]string{local}, argv[1:]...), nil
	}
	if hint, ok := installHints[name]; ok {
		return nil, fmt.Errorf("%s is not installed — %s", name, hint)
	}
	return nil, fmt.Errorf("%s is not installed", name)
}

// FormatText runs the formatter for the given language over text. An
// installed external tool wins; Go and JSON fall back to the built-in
// formatters so they work with nothing installed.
func FormatText(language, text string) (string, error) {
	argv, ok := formatters[language]
	if !ok {
		if builtin, ok := builtinFormatters[language]; ok {
			return builtin(text)
		}
		return "", fmt.Errorf("no formatter configured for %s", language)
	}
	argv, err := resolveFormatter(argv)
	if err != nil {
		if builtin, ok := builtinFormatters[language]; ok {
			return builtin(text)
		}
		return "", err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(text)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 120 {
			msg = msg[:120]
		}
		return "", fmt.Errorf("%s: %s", argv[0], msg)
	}
	return out.String(), nil
}

func (a *App) formatDocument() {
	t := a.curTab()
	if t.ed.Buf.ReadOnly {
		a.setMessage("buffer is read-only", true)
		return
	}
	lang := t.hl.Language()
	formatted, err := FormatText(lang, t.ed.Buf.String())
	if err != nil {
		a.setMessage(err.Error(), true)
		return
	}
	if formatted == t.ed.Buf.String() {
		a.setMessage("already formatted", false)
		return
	}
	t.ed.SetContentPreservingCursor(formatted)
	a.setMessage("document formatted", false)
}
