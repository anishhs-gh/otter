package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anishhs-gh/otter/internal/buffer"
)

// --- single-line prompt (bottom bar) ---

type prompt struct {
	label    string
	input    []rune
	cursor   int
	onChange func(string)
	onSubmit func(string)
	onCancel func()
	// onVert, when set, handles ↓/↑ inside the prompt (search prompts use
	// it to step through matches without closing the prompt).
	onVert func(dir int)
	// enterSteps makes Enter step to the next match instead of closing
	// (browser-style find). Esc then accepts in place; Ctrl+Q cancels.
	enterSteps bool
}

func (p *prompt) insert(s string) {
	rs := []rune(s)
	p.input = append(p.input[:p.cursor], append(rs, p.input[p.cursor:]...)...)
	p.cursor += len(rs)
}

func (a *App) openPrompt(label, initial string, onChange func(string), onSubmit func(string)) {
	a.mode = modePrompt
	a.prompt = &prompt{
		label:    label,
		input:    []rune(initial),
		cursor:   len([]rune(initial)),
		onChange: onChange,
		onSubmit: onSubmit,
	}
}

func (a *App) closePrompt() {
	a.mode = modeNormal
	a.prompt = nil
}

// --- fuzzy list overlay (palette, file finder, pickers) ---

type listItem struct {
	label  string
	detail string
	action func()
	// path/isDir are set for file-browser rows; they power drag & drop.
	path  string
	isDir bool
}

type listOverlay struct {
	title    string
	items    []listItem
	filtered []int
	input    []rune
	cursor   int
	sel      int
	top      int
	// allowFreeText submits the raw input when nothing matches (open path).
	freeText func(string)
	// back, when set, returns to the parent list (← at the filter start,
	// or the "‹ Back" row).
	back func()
	// onHover fires when the highlighted row changes (live theme preview).
	onHover func(itemIdx int)
	// onDismiss fires when the list closes without choosing (Esc, back,
	// click outside) so previews can be reverted.
	onDismiss func()
}

func (l *listOverlay) insert(s string) {
	rs := []rune(s)
	l.input = append(l.input[:l.cursor], append(rs, l.input[l.cursor:]...)...)
	l.cursor += len(rs)
}

func (l *listOverlay) refilter() {
	q := string(l.input)
	l.filtered = l.filtered[:0]
	if q == "" {
		for i := range l.items {
			l.filtered = append(l.filtered, i)
		}
	} else {
		type scored struct{ idx, score int }
		var hits []scored
		for i, it := range l.items {
			if s, ok := fuzzyScore(q, it.label); ok {
				hits = append(hits, scored{i, s})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
		for _, h := range hits {
			l.filtered = append(l.filtered, h.idx)
		}
	}
	if l.sel >= len(l.filtered) {
		l.sel = 0
	}
	l.top = 0
}

// fuzzyScore does case-insensitive subsequence matching. Higher is better:
// consecutive runs and matches at word starts score up; shorter targets win
// ties.
func fuzzyScore(query, target string) (int, bool) {
	q := []rune(strings.ToLower(query))
	t := []rune(strings.ToLower(target))
	score, ti, streak := 0, 0, 0
	for _, qr := range q {
		found := false
		for ti < len(t) {
			if t[ti] == qr {
				bonus := 1 + streak*3
				if ti == 0 || t[ti-1] == ' ' || t[ti-1] == '/' || t[ti-1] == '_' || t[ti-1] == '-' || t[ti-1] == '.' {
					bonus += 8
				}
				score += bonus
				streak++
				ti++
				found = true
				break
			}
			streak = 0
			ti++
		}
		if !found {
			return 0, false
		}
	}
	return score - len(t)/8, true
}

func (a *App) openList(title string, items []listItem, freeText func(string)) {
	a.mode = modeList
	a.list = &listOverlay{title: title, items: items, freeText: freeText}
	a.list.refilter()
}

func (a *App) closeList() {
	a.mode = modeNormal
	a.list = nil
}

// --- directory browser (Ctrl+O) ---

// browserState keeps the tree's root and which folders are expanded; it
// persists across opens so the explorer reopens where you left it.
type browserState struct {
	root     string
	expanded map[string]bool
	// lastDir is the folder most recently opened/expanded; ＋ New File…
	// pre-fills it.
	lastDir string
}

// openFileFinder opens the VS Code-style directory browser.
func (a *App) openFileFinder() {
	if a.browser == nil {
		a.browser = &browserState{root: a.workDir, expanded: map[string]bool{}}
	}
	a.openBrowser("")
}

// openBrowser (re)builds the tree overlay; selPath, when non-empty, is the
// row to leave selected (used after expanding or moving entries).
func (a *App) openBrowser(selPath string) {
	b := a.browser
	items := []listItem{
		{label: "＋ New File…", action: func() { a.browserNewFile() }},
		{label: "＋ New Folder…", action: func() { a.browserNewFolder() }},
		{label: "▴ ..", detail: filepath.Base(filepath.Dir(b.root)), isDir: true,
			path: filepath.Dir(b.root),
			action: func() {
				b.root = filepath.Dir(b.root)
				a.openBrowser("")
			}},
	}
	items = append(items, a.browserTree(b.root, 0)...)

	keepInput := ""
	if a.mode == modeList && a.list != nil {
		keepInput = string(a.list.input)
	}
	a.openList("Files — "+filepath.Base(b.root), items, func(raw string) {
		if raw == "" {
			return
		}
		path := raw
		if !filepath.IsAbs(path) {
			path = filepath.Join(b.root, raw)
		}
		if err := a.openFile(path, "", false); err != nil {
			a.setMessage("open failed: "+err.Error(), true)
		}
	})
	if keepInput != "" {
		a.list.input = []rune(keepInput)
		a.list.cursor = len(a.list.input)
		a.list.refilter()
	}
	if selPath != "" {
		for fi, idx := range a.list.filtered {
			if a.list.items[idx].path == selPath {
				a.list.sel = fi
				break
			}
		}
	}
}

// browserTree lists one directory level, recursing into expanded folders.
func (a *App) browserTree(dir string, depth int) []listItem {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	indent := strings.Repeat("  ", depth)
	var items []listItem
	for _, e := range entries {
		name := e.Name()
		if name == ".git" {
			continue
		}
		path := filepath.Join(dir, name)
		if e.IsDir() {
			arrow := "▸"
			if a.browser.expanded[path] {
				arrow = "▾"
			}
			p := path
			items = append(items, listItem{
				label: indent + arrow + " " + name + "/",
				path:  p, isDir: true,
				action: func() {
					// With a filter query active, Enter scopes into the
					// folder; plain Enter expands/collapses in place.
					if a.lastListFilter != "" {
						a.browserScope(p)
						return
					}
					if !a.browser.expanded[p] {
						a.browser.lastDir = p
					}
					a.browser.expanded[p] = !a.browser.expanded[p]
					a.openBrowser(p)
				},
			})
			if a.browser.expanded[path] {
				items = append(items, a.browserTree(path, depth+1)...)
			}
			continue
		}
		p := path
		items = append(items, listItem{
			label: indent + "  " + name,
			path:  p,
			action: func() {
				if err := a.openFile(p, "", false); err != nil {
					a.setMessage("open failed: "+err.Error(), true)
				}
			},
		})
	}
	return items
}

// browserScope makes dir the tree's root: only its children are shown
// (double-click a folder, or Enter on one while filtering).
func (a *App) browserScope(dir string) {
	a.browser.root = dir
	a.browser.lastDir = dir
	a.openBrowser("")
}

// browserNewFile prompts for a name and opens it as a new tab, creating
// the file (and parent folders) on disk so it shows up in the tree. The
// prompt pre-fills the folder most recently opened in the tree; type any
// relative path (slashes create folders) to target another one.
func (a *App) browserNewFile() {
	root := a.browser.root
	prefix := ""
	if ld := a.browser.lastDir; ld != "" && ld != root {
		if rel, err := filepath.Rel(root, ld); err == nil && !strings.HasPrefix(rel, "..") {
			prefix = rel + string(filepath.Separator)
		}
	}
	a.openPrompt("New file: ", prefix, nil, func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, name)
		}
		if _, err := os.Stat(path); err == nil {
			if err := a.openFile(path, "", false); err != nil {
				a.setMessage("open failed: "+err.Error(), true)
			}
			return
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			a.setMessage("create failed: "+err.Error(), true)
			return
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			a.setMessage("create failed: "+err.Error(), true)
			return
		}
		if err := a.openFile(path, "", false); err != nil {
			a.setMessage("open failed: "+err.Error(), true)
			return
		}
		a.setMessage("created "+path, false)
	})
}

// browserNewFolder mirrors browserNewFile for directories: prompt with
// the last-opened folder pre-filled, create (parents included), reveal.
func (a *App) browserNewFolder() {
	root := a.browser.root
	prefix := ""
	if ld := a.browser.lastDir; ld != "" && ld != root {
		if rel, err := filepath.Rel(root, ld); err == nil && !strings.HasPrefix(rel, "..") {
			prefix = rel + string(filepath.Separator)
		}
	}
	a.openPrompt("New folder: ", prefix, nil, func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, name)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			a.setMessage("create failed: "+err.Error(), true)
			return
		}
		if parent := filepath.Dir(path); parent != root {
			a.browser.expanded[parent] = true
		}
		a.browser.lastDir = path
		a.setMessage("created folder "+path, false)
		a.openBrowser(path)
	})
}

// browserDelete asks for confirmation, then removes the entry (folders
// recursively). Unmodified tabs of deleted files close; modified ones
// keep the unsaved work.
func (a *App) browserDelete(it listItem) {
	root := a.browser.root
	sep := string(filepath.Separator)
	// Never delete rows pointing outside the tree (the ".." row).
	if it.path == "" || !strings.HasPrefix(it.path, root+sep) {
		return
	}
	kind := "file"
	if it.isDir {
		kind = "folder and ALL its contents"
	}
	a.confirm = &confirmState{
		message: fmt.Sprintf("Delete %s %q? (y/n)", kind, filepath.Base(it.path)),
		onYes: func() {
			if err := os.RemoveAll(it.path); err != nil {
				a.setMessage("delete failed: "+err.Error(), true)
				a.openBrowser("")
				return
			}
			// Drop clean tabs for deleted files; keep dirty ones so no
			// unsaved work is lost.
			kept := a.tabs[:0]
			for _, t := range a.tabs {
				gone := t.ed.Buf.Path == it.path || strings.HasPrefix(t.ed.Buf.Path, it.path+sep)
				if gone && !t.ed.Buf.Modified() {
					continue
				}
				kept = append(kept, t)
			}
			a.tabs = kept
			if len(a.tabs) == 0 {
				a.newTab(buffer.New(), "")
			}
			if a.cur >= len(a.tabs) {
				a.cur = len(a.tabs) - 1
			}
			a.setMessage("deleted "+it.path, false)
			a.openBrowser("")
		},
		onNo: func() { a.openBrowser(it.path) },
	}
	a.mode = modeConfirm
}

// browserMove moves (or copies) src into dstDir; open tabs tracking the
// moved file follow it to the new path.
func (a *App) browserMove(src, dstDir string, copyIt bool) {
	dst := filepath.Join(dstDir, filepath.Base(src))
	if src == dst || strings.HasPrefix(dst, src+string(filepath.Separator)) {
		return
	}
	if _, err := os.Stat(dst); err == nil {
		a.setMessage("already exists: "+dst, true)
		return
	}
	// Reveal the destination so the dropped file is visible and selected.
	a.browser.expanded[dstDir] = true
	if copyIt {
		data, err := os.ReadFile(src)
		if err != nil {
			a.setMessage("copy failed: "+err.Error(), true)
			return
		}
		info, _ := os.Stat(src)
		mode := os.FileMode(0o644)
		if info != nil {
			mode = info.Mode()
		}
		if err := os.WriteFile(dst, data, mode); err != nil {
			a.setMessage("copy failed: "+err.Error(), true)
			return
		}
		a.setMessage("copied to "+dst, false)
	} else {
		if err := os.Rename(src, dst); err != nil {
			a.setMessage("move failed: "+err.Error(), true)
			return
		}
		for _, t := range a.tabs {
			if t.ed.Buf.Path == src {
				t.ed.Buf.Path = dst
			}
		}
		a.setMessage("moved to "+dst, false)
	}
	a.openBrowser(dst)
}
