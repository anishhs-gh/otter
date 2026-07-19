# Changelog

All notable changes to Otter are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/) and versions follow
[Semantic Versioning](https://semver.org/).

## [1.0.0] — 2026-07-19

Initial release.

### Editing
- Syntax highlighting for 200+ languages (auto-detected, pure Go)
- Undo/redo with intelligent grouping of typing runs
- Auto-indent, bracket matching, smart Home, word-jump navigation
- Auto-closing pairs: brackets/quotes close themselves, type-over,
  selection wrapping, Backspace removes empty pairs (`auto_pairs`)
- Line operations: duplicate, delete, move up/down, comment toggle,
  indent/dedent selections, trim trailing whitespace
- UTF-8 native, preserves LF/CRLF and missing trailing newlines, atomic
  saves that keep file permissions; binary files open read-only

### Files & tabs
- Always-visible tab bar with per-tab `×` close buttons and a `+`
  new-tab button; externally deleted files flagged **[deleted]** in red,
  recreated on save
- File browser (`Ctrl+O`): directory tree with expand/collapse,
  double-click (or filter + Enter) to scope into a folder, `＋ New
  File…` / `＋ New Folder…`, `Ctrl+D` delete with confirmation, and
  drag-a-file-onto-a-folder to move (Alt to copy)
- Status bar shows `project › relative/path`; Copy Path / Copy Relative
  Path commands

### Search & replace
- Incremental find with smart case, regex mode, and highlight-all;
  browser-style stepping (`Enter`/`↓`/`↑` while the prompt stays open)
- Interactive replace with y/n/all stepping, regex capture groups
  (`$1`), and a pickable starting match

### Interface
- Command palette with fuzzy search showing each command's keys
- Full mouse support: selection gestures, clickable tabs, overlay rows,
  drag & drop, wheel scrolling everywhere including the help page
- Clickable scrollbars (vertical + horizontal) with a viewport that
  stays put while scrolling and follows the cursor when typing
- Six themes with live preview in the picker; active entries marked
  `✓ current`
- Git integration: branch in the status bar, gutter markers, manual
  refresh command

### Customization & tooling
- `keybindings.json`: bind any command to any key (project-local or
  global); custom keys override defaults and show in the palette
- `otter.toml` config (project-local or global) with sensible defaults
- Format Document: Go and JSON built in with zero external tools;
  prettier/black/rustfmt/stylua/shfmt/clang-format discovered on PATH or
  `node_modules/.bin`, with install hints when missing; headless
  `otter --format`
- `Ctrl+Shift+key` forgiven as `Ctrl+key` on modern terminals;
  `OTTER_DEBUG_KEYS` diagnostic logging
- `install.sh` / `uninstall.sh`; gzipped release artifacts
