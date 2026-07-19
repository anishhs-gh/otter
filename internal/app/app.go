// Package app wires the editor core to a tcell screen: event loop, tabs,
// overlays, rendering and clipboard.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
	"github.com/anishhs-gh/otter/internal/config"
	"github.com/anishhs-gh/otter/internal/editor"
	"github.com/anishhs-gh/otter/internal/gitinfo"
	"github.com/anishhs-gh/otter/internal/search"
	"github.com/anishhs-gh/otter/internal/syntax"
	"github.com/anishhs-gh/otter/internal/theme"
	"github.com/gdamore/tcell/v2"
)

type mode int

const (
	modeNormal mode = iota
	modePrompt
	modeList
	modeHelp
	modeConfirm
	modeReplace
)

// Tab couples one editor view with its per-file services.
type Tab struct {
	ed *editor.Editor
	hl *syntax.Highlighter

	gitBranch      string
	gitLines       map[int]gitinfo.LineStatus
	gitAtVersion   int
	searchQuery    *search.Query
	searchMatches  []search.Match
	matchesVersion int
	lastPattern    string
	searchRegex    bool
}

// App is the running editor application.
type App struct {
	screen  tcell.Screen
	cfg     config.Config
	th      theme.Theme
	workDir string

	tabs []*Tab
	cur  int
	quit bool

	mode    mode
	prompt  *prompt
	list    *listOverlay
	confirm *confirmState
	replace *replaceState
	helpTop int

	msg    string
	msgErr bool

	// keyLog, when non-nil (OTTER_DEBUG_KEYS=<path>), receives every key
	// event as tcell delivered it — for diagnosing terminal key encoding.
	keyLog *os.File

	// keyBinds maps canonical key strings from keybindings.json to
	// command ids; consulted before the built-in bindings.
	keyBinds map[string]string

	// browser is the Ctrl+O directory tree; kept so expansion state
	// survives closing and reopening the overlay.
	browser *browserState

	// listBox is the list overlay's geometry from the last draw, used for
	// mouse hit-testing; plusX0/plusX1 is the tab bar's "+" button.
	listBox        struct{ x, y, w, rows int }
	plusX0, plusX1 int

	// listDrag tracks dragging a browser file onto a folder row.
	listDrag struct {
		active bool
		srcIdx int // index into list.items
		moved  bool
	}

	// lastListFilter/lastListSel capture the filter text and chosen row at
	// the moment a list action fires (browser actions read them), and
	// listClick powers double-click detection on list rows.
	lastListFilter string
	lastListSel    listItem
	listClick      clickInfo

	clip string // internal clipboard register

	pasting  bool
	pasteBuf []rune

	lastClick     clickInfo
	mouseHeld     bool
	dragAnchor    buffer.Position
	tabHitRegions []tabHit

	// Scrollbar layout, recomputed each draw and used for mouse hit tests.
	vbarOn, hbarOn           bool
	hContentW                int // widest visible line (visual columns)
	dragScrollV, dragScrollH bool

	// followCursor makes the next draw keep the cursor in view. Keyboard
	// actions set it; wheel and scrollbar scrolling clear it so the view
	// can move away from the cursor without snapping back.
	followCursor bool
}

type clickInfo struct {
	x, y  int
	count int
	when  int64
}

type tabHit struct {
	x0, x1, index int
	// closeX0..closeX1 is the × close-button region inside the tab.
	closeX0, closeX1 int
}

type confirmState struct {
	message string
	onYes   func()
	onNo    func()
}

// Options carries CLI settings into the app.
type Options struct {
	ThemeName string
	Language  string
	ReadOnly  bool
	Line      int
}

// New builds the app, opening the given paths (files or a directory).
func New(scr tcell.Screen, cfg config.Config, opts Options, paths []string) (*App, error) {
	thName := cfg.Theme
	if opts.ThemeName != "" {
		thName = opts.ThemeName
	}
	th, themeOK := theme.Get(thName)
	if themeOK {
		cfg.Theme = thName // keep cfg.Theme the source of truth for --theme
	}

	wd, _ := os.Getwd()
	a := &App{screen: scr, cfg: cfg, th: th, workDir: wd, followCursor: true}
	if logPath := os.Getenv("OTTER_DEBUG_KEYS"); logPath != "" {
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			a.keyLog = f
		}
	}
	if warns := a.loadKeyBinds(); len(warns) > 0 {
		a.setMessage(warns[0], true)
	}

	openFinder := false
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			if abs, err := filepath.Abs(p); err == nil {
				a.workDir = abs
			}
			openFinder = true
			continue
		}
		if err := a.openFile(p, opts.Language, opts.ReadOnly); err != nil {
			return nil, err
		}
	}
	if len(a.tabs) == 0 {
		a.newTab(buffer.New(), opts.Language)
		if opts.ReadOnly {
			a.curTab().ed.Buf.ReadOnly = true
		}
	}
	if opts.Line > 0 {
		a.curTab().ed.GoToLine(opts.Line)
	}
	if !themeOK {
		a.setMessage(fmt.Sprintf("unknown theme %q, using default (themes: %s)", thName, strings.Join(theme.Names(), ", ")), true)
	}
	if openFinder {
		a.openFileFinder()
	}
	return a, nil
}

func (a *App) curTab() *Tab { return a.tabs[a.cur] }

func (a *App) baseStyle() tcell.Style {
	return tcell.StyleDefault.Background(a.th.Bg).Foreground(a.th.Fg)
}

func (a *App) newTab(b *buffer.Buffer, lang string) *Tab {
	ed := editor.New(b)
	ed.TabSize = a.cfg.TabSize
	ed.UseTabs = a.cfg.UseTabs
	ed.AutoIndent = a.cfg.AutoIndent

	t := &Tab{ed: ed, hl: syntax.New(a.th.ChromaStyle, a.baseStyle()), gitAtVersion: -1, matchesVersion: -1}
	if a.cfg.SyntaxHighlighting {
		t.hl.SetLexer(syntax.Detect(coalesceStr(lang, b.Language), b.Path, b.String()))
	}
	a.tabs = append(a.tabs, t)
	a.cur = len(a.tabs) - 1
	a.refreshGit(t)
	return t
}

func coalesceStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *App) openFile(path, lang string, readOnly bool) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	// Focus an existing tab instead of opening a duplicate.
	for i, t := range a.tabs {
		if t.ed.Buf.Path == abs {
			a.cur = i
			return nil
		}
	}
	b, err := buffer.Load(abs)
	if err != nil {
		return err
	}
	if readOnly {
		b.ReadOnly = true
	}
	b.Language = lang
	// Replace a pristine unnamed tab rather than keeping it around.
	if len(a.tabs) == 1 && a.tabs[0].ed.Buf.Path == "" && !a.tabs[0].ed.Buf.Modified() {
		a.tabs = nil
	}
	a.newTab(b, lang)
	if b.ReadOnly && !readOnly {
		a.setMessage("binary file: opened read-only", false)
	}
	return nil
}

func (a *App) refreshGit(t *Tab) {
	if !a.cfg.GitIntegration || t.ed.Buf.Path == "" {
		return
	}
	dir := filepath.Dir(t.ed.Buf.Path)
	if br, ok := gitinfo.Branch(dir); ok {
		t.gitBranch = br
	} else {
		t.gitBranch = ""
		return
	}
	if st, ok := gitinfo.DiffLines(t.ed.Buf.Path, t.ed.Buf.LineCount()); ok {
		t.gitLines = st
		t.gitAtVersion = t.ed.Buf.Version()
	}
}

// fileMissing reports whether a tab's file vanished from disk (deleted or
// moved externally). Saving such a buffer recreates the file.
func fileMissing(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func (a *App) setMessage(s string, isErr bool) {
	a.msg = s
	a.msgErr = isErr
}

// Run is the main event loop.
func (a *App) Run() error {
	a.screen.EnablePaste()
	if a.cfg.Mouse {
		a.screen.EnableMouse()
	}
	for !a.quit {
		a.draw()
		ev := a.screen.PollEvent()
		if ev == nil {
			break
		}
		a.handleEvent(ev)
	}
	return nil
}

func (a *App) handleEvent(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		a.screen.Sync()
	case *tcell.EventPaste:
		if ev.Start() {
			a.pasting = true
			a.pasteBuf = a.pasteBuf[:0]
		} else {
			a.pasting = false
			a.deliverPaste(string(a.pasteBuf))
			a.pasteBuf = a.pasteBuf[:0]
		}
	case *tcell.EventKey:
		if a.keyLog != nil {
			fmt.Fprintf(a.keyLog, "mode=%d key=%d rune=%q mods=%03b name=%s\n",
				a.mode, ev.Key(), ev.Rune(), ev.Modifiers(), ev.Name())
		}
		if a.pasting {
			a.collectPasteKey(ev)
			return
		}
		a.msg = ""
		a.followCursor = true
		a.handleKey(ev)
	case *tcell.EventMouse:
		a.handleMouse(ev)
	}
}

func (a *App) collectPasteKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyRune:
		a.pasteBuf = append(a.pasteBuf, ev.Rune())
	case tcell.KeyEnter, tcell.KeyLF:
		a.pasteBuf = append(a.pasteBuf, '\n')
	case tcell.KeyTab:
		a.pasteBuf = append(a.pasteBuf, '\t')
	}
}

func (a *App) deliverPaste(text string) {
	if text == "" {
		return
	}
	switch a.mode {
	case modePrompt:
		a.prompt.insert(strings.ReplaceAll(text, "\n", " "))
		if a.prompt.onChange != nil {
			a.prompt.onChange(string(a.prompt.input))
		}
	case modeList:
		a.list.insert(strings.ReplaceAll(text, "\n", " "))
		a.list.refilter()
	case modeNormal:
		a.curTab().ed.InsertText(text)
	}
}

// requestQuit closes tabs in order, prompting for unsaved changes.
func (a *App) requestQuit() {
	for i, t := range a.tabs {
		if t.ed.Buf.Modified() && !(a.cfg.AutoSave && t.ed.Buf.Path != "") {
			a.cur = i
			a.confirmSaveThen(t, func() { a.requestQuit() })
			return
		}
	}
	if a.cfg.AutoSave {
		for _, t := range a.tabs {
			if t.ed.Buf.Modified() && t.ed.Buf.Path != "" {
				t.ed.Buf.Save("")
			}
		}
	}
	a.quit = true
}

// confirmSaveThen asks to save tab t, then continues with cont.
func (a *App) confirmSaveThen(t *Tab, cont func()) {
	name := t.ed.Buf.Name()
	a.mode = modeConfirm
	a.confirm = &confirmState{
		message: fmt.Sprintf("Save changes to %s? (y)es (n)o (esc)cancel", name),
		onYes: func() {
			a.saveTab(t, func() { cont() })
		},
		onNo: func() {
			// Discard: mark as saved so the next pass skips it.
			t.ed.Buf.SetContent(t.ed.Buf.String())
			cont()
		},
	}
}

// saveTab saves, prompting for a filename when needed, then calls cont.
func (a *App) saveTab(t *Tab, cont func()) {
	if t.ed.Buf.Path == "" {
		a.openPrompt("Save as: ", "", nil, func(s string) {
			if s == "" {
				a.setMessage("save cancelled", false)
				return
			}
			a.doSave(t, s)
			if cont != nil {
				cont()
			}
		})
		return
	}
	a.doSave(t, "")
	if cont != nil {
		cont()
	}
}

func (a *App) doSave(t *Tab, path string) {
	if a.cfg.TrimTrailingSpace {
		t.ed.TrimTrailingWhitespace()
	}
	if err := t.ed.Buf.Save(path); err != nil {
		a.setMessage("save failed: "+err.Error(), true)
		return
	}
	if path != "" && a.cfg.SyntaxHighlighting {
		t.hl.SetLexer(syntax.Detect(t.ed.Buf.Language, t.ed.Buf.Path, t.ed.Buf.String()))
	}
	a.refreshGit(t)
	a.setMessage(fmt.Sprintf("saved %s (%d lines)", t.ed.Buf.Name(), t.ed.Buf.LineCount()), false)
}

func (a *App) closeCurrentTab() {
	t := a.curTab()
	if t.ed.Buf.Modified() {
		a.confirmSaveThen(t, func() { a.closeCurrentTab() })
		return
	}
	a.tabs = append(a.tabs[:a.cur], a.tabs[a.cur+1:]...)
	if len(a.tabs) == 0 {
		a.quit = true
		return
	}
	if a.cur >= len(a.tabs) {
		a.cur = len(a.tabs) - 1
	}
}

func (a *App) switchTab(delta int) {
	if len(a.tabs) < 2 {
		return
	}
	if a.cfg.AutoSave {
		if t := a.curTab(); t.ed.Buf.Modified() && t.ed.Buf.Path != "" {
			a.doSave(t, "")
		}
	}
	a.cur = (a.cur + delta + len(a.tabs)) % len(a.tabs)
}

// matches returns current search matches, recomputing after buffer edits.
func (t *Tab) matches() []search.Match {
	if t.searchQuery == nil {
		return nil
	}
	if t.matchesVersion != t.ed.Buf.Version() {
		t.searchMatches = t.searchQuery.FindAll(t.ed.Buf)
		t.matchesVersion = t.ed.Buf.Version()
	}
	return t.searchMatches
}

func (t *Tab) clearSearch() {
	t.searchQuery = nil
	t.searchMatches = nil
	t.matchesVersion = -1
}
