<div align="center">

# Otter 🦦

**A modern terminal code editor — fast, familiar, and terminal-native.**

Open a file, start typing, hit `Ctrl+S`. No modes, no manual.

[![CI](https://github.com/anishhs-gh/otter/actions/workflows/ci.yml/badge.svg)](https://github.com/anishhs-gh/otter/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/anishhs-gh/otter?include_prereleases&sort=semver)](https://github.com/anishhs-gh/otter/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go)](go.mod)

</div>

Every shortcut is the one you already know, every command is
discoverable, and the whole editor is **one static binary** with zero
dependencies — perfect for servers, containers, and SSH sessions.

```bash
otter main.go
```

## Highlights

- **Zero learning curve** — `Ctrl+S` save, `Ctrl+F` find, `Ctrl+Z` undo,
  `Ctrl+C/X/V` copy/cut/paste, mouse everything
- **Single static binary** — no runtime, no plugins directory, no setup
- **Instant startup**, smooth on files with hundreds of thousands of lines
- **Discoverable** — `Ctrl+P` command palette lists every command with its
  keys; `F1` shows all bindings
- **Every key is rebindable** — if any default is awkward or your
  terminal reserves it, remap it in [`keybindings.json`](#custom-keybindings)

## Install

One command, on any machine or server — no clone, no dependencies:

```bash
curl -fsSL https://github.com/anishhs-gh/otter/releases/latest/download/install.sh | sh
```

Add `-s -- --local` after `sh` for a no-sudo install into `~/.local/bin`:

```bash
curl -fsSL https://github.com/anishhs-gh/otter/releases/latest/download/install.sh | sh -s -- --local
```

Uninstall just as easily (`--yes` answers the confirmation, required when
piping; add `--purge` to also remove `~/.config/otter`):

```bash
curl -fsSL https://github.com/anishhs-gh/otter/releases/latest/download/uninstall.sh | sh -s -- --yes
```

Pin a **specific version to install** (stable or beta) instead of the
latest:

```bash
curl -fsSL https://github.com/anishhs-gh/otter/releases/latest/download/install.sh | sh -s -- --version 1.2.0
```

**From a cloned repo** (or next to downloaded release files) the same
scripts run directly:

```bash
./install.sh                  # system-wide (/usr/local/bin)
./install.sh --local          # ~/.local/bin, never asks for sudo
./install.sh --dir ~/bin      # anywhere you like
./install.sh --version 1.2.0  # a specific release instead of the latest

./uninstall.sh                # removes every installed copy it finds
./uninstall.sh --purge        # also offer to remove ~/.config/otter
./uninstall.sh --yes          # no questions (for scripts)
```

**Updating** — run the install command again; it fetches the latest
release and replaces the binary in place. Check what you have with
`otter --version`.
Installing and updating only ever touch the binary — your config and
custom keybindings (`~/.config/otter/`, project `otter.toml` /
`keybindings.json`) are never modified; only `uninstall.sh --purge`
removes config, and it asks first.

The installer tries, in order: a binary already built in the directory →
a matching prebuilt binary in `dist/` → the latest
[GitHub release](https://github.com/anishhs-gh/otter/releases) (regular
or `.gz` asset) → building from source with Go as a last resort. It
verifies the install with `otter --version` and warns if the target
directory isn't on your `PATH`.

<details>
<summary><b>Manual install / build from source</b></summary>

```bash
# prebuilt binary, by hand
install -m 0755 otter-darwin-arm64 /usr/local/bin/otter

# from source (Go 1.26+)
make build && sudo make install         # or copy ./otter anywhere on PATH

# cross-compile everything (linux/darwin × amd64/arm64, windows) + .gz
make release
```

Binaries are ~7.5 MB (≈2.4 MB of that is the embedded grammar for 200+
languages, ≈2 MB the Go runtime); `.gz` release copies are ~2.5 MB.
</details>

## Usage

```bash
otter file.go              # edit a file
otter a.go b.go            # multiple files in tabs
otter .                    # open the file browser in a directory
otter +42 main.go          # open at line 42 (main.go:42 works too)
otter --lang yaml config   # force a language
otter --theme dracula f.md # pick a theme
otter --readonly prod.conf # look, don't touch
otter --format main.go     # format in place and exit (no UI)
otter --config my.toml f   # use an alternate config file
otter --version | --help
```

## Features

- **Syntax highlighting** for 200+ languages, auto-detected, pure Go
- **Tabs, always visible** — per-tab `×` close buttons, a `+` new-tab
  button, and a red `[deleted]` flag when a file vanishes outside Otter
  (`Ctrl+S` recreates it)
- **File browser** (`Ctrl+O` or `otter .`) — a VS Code-style tree:
  expand folders in place, double-click (or filter + `Enter`) to scope
  into one, `＋ New File…` / `＋ New Folder…` create anywhere (relative
  paths make parent folders), `Ctrl+D` deletes with confirmation, drag a
  file onto a folder to move it (hold `Alt` to copy)
- **Find, browser-style** — `Ctrl+F`, type, then `Enter`/`↓`/`↑` hop
  matches while the prompt stays open; smart case; regex mode with
  capture groups in replace (`$1`)
- **Interactive replace** — step y/n/all through matches from any start
- **Command palette** (`Ctrl+P`) — every command, fuzzy-searchable, with
  its current keys (including your custom ones)
- **Full mouse support** — click/drag/select, double-click word,
  triple-click line, clickable tabs, scrollbars, overlay rows, drag &
  drop in the browser, wheel everywhere (including the help page)
- **Clickable scrollbars** — appear only when needed; the view stays
  where you scroll it and snaps back to the cursor when you type
- **Auto-closing pairs** — brackets/quotes close, type-over, wrap the
  selection, and Backspace removes empty pairs (`auto_pairs = false` to
  turn off)
- **Format Document** — Go and JSON built in (zero tools needed); other
  languages via their standard tool (prettier, black, rustfmt, stylua,
  shfmt, clang-format) found on `PATH` or in `node_modules/.bin`, with a
  clear install hint when missing
- **Git integration** — branch in the status bar, add/change/delete
  markers in the gutter, palette command to refresh after external
  commits or branch switches
- **Undo/redo** with intelligent grouping of typing runs
- **Themes** — `otter`, `nord`, `dracula`, `gruvbox`, `monokai`,
  `solarized-light`; the picker previews live as you move the highlight
- **Clipboard** — system clipboard, OSC 52 (works over SSH), internal
  fallback; Copy Path / Copy Relative Path commands
- **Solid text handling** — UTF-8 native (CJK/wide chars), preserves
  LF/CRLF and missing trailing newlines, atomic saves keep permissions,
  binary files open read-only

## Keybindings

Defaults below; **any command can be rebound** — see
[Custom keybindings](#custom-keybindings). On terminals with a modern
keyboard protocol, `Ctrl+Shift+key` is treated as `Ctrl+key`.

> **Function keys:** on most laptop keyboards `F1`–`F12` default to
> media/system controls, so hold `Fn` with them (e.g. `Fn+F1` for help) —
> or enable your OS/keyboard's "use as standard function keys" (Fn-lock)
> setting to press them directly.

### Files & application

| Key | Action |
|---|---|
| `Ctrl+S` | Save (prompts for a name if the buffer has none; recreates externally deleted files) |
| `Ctrl+E` | Save As… |
| `Ctrl+O` | File browser (see [File browser](#file-browser)) |
| `Ctrl+N` | New tab · tab bar `+` does the same |
| `Ctrl+W` | Close tab (asks save/discard) · tab `×` does the same |
| `Ctrl+P` | Command palette |
| `Ctrl+Q` | Quit (asks save/discard per modified tab) |
| `F1` | Help — arrows/PgUp/PgDn/wheel scroll, `Esc` closes |

### Editing

| Key | Action |
|---|---|
| `Ctrl+Z` / `Ctrl+Y` | Undo / redo |
| `Ctrl+X` / `Ctrl+C` / `Ctrl+V` | Cut / copy / paste |
| `Ctrl+K` | Delete line (goes to clipboard) |
| `Ctrl+D` | Duplicate line |
| `Alt+↑` / `Alt+↓` | Move line up / down |
| `Ctrl+/` or `Alt+/` | Toggle comment (language-aware) |
| `Tab` / `Shift+Tab` | Indent / dedent (works on selections) |
| `Backspace` / `Delete` | Delete left / right (both Backspace encodings accepted) |
| `Alt+Backspace` / `fn+Delete` | Delete word left |
| `(` `[` `{` `"` `'` `` ` `` | Auto-close pairs (see Features) |
| `Ctrl+A` | Select all |

### Navigation

| Key | Action |
|---|---|
| `Ctrl+←/→`, `Alt+←/→`, `Alt+B`/`Alt+F` | Word jump |
| `Home` / `End` | Smart home / line end |
| `Ctrl+Home/End`, `Alt+<`/`Alt+>` | Document start / end |
| `PgUp` / `PgDn` | Page up / down |
| `Ctrl+G` | Go to line |
| `Shift` + movement | Extend selection |
| `Ctrl+PgUp/PgDn`, `Alt+,`/`Alt+.` | Previous / next tab |
| `Esc` | Clear selection & search highlights |

### Find & replace

| Key | Action |
|---|---|
| `Ctrl+F` | Find — type, then `Enter`/`↓` next, `↑` previous, prompt stays open; `Esc` finishes at the match, `Ctrl+Q` cancels back; reopening remembers the last search |
| `F3` / `Shift+F3`, `Alt+N` / `Alt+P` | Next / previous match after closing |
| `Ctrl+R` | Replace — pattern, replacement, then `y`/`n`/`a`/`q` stepping; `↓`/`↑` in the pattern prompt picks the starting match |
| `Ctrl+R` inside a Find/Replace prompt | Toggle regex mode |

### Overlays (browser, palette, pickers)

Type to fuzzy-filter · `↑↓` navigate · `Enter` select · `←/→` move the
filter cursor (`←` at the start goes back to the palette in pickers) ·
`Esc` close · click rows, click outside to dismiss, wheel scrolls · the
active language/theme is marked `✓ current`; the theme picker previews
live and reverts unless you choose.

### File browser

`Enter` expands/collapses folders · double-click (or filter + `Enter`)
scopes into a folder, `▴ ..` climbs out · `＋ New File…`/`＋ New Folder…`
pre-fill the last-opened folder and accept any relative path ·
`Ctrl+D` / `fn+Delete` deletes the selection after a y/n confirm (clean tabs of
deleted files close; modified ones keep your work) · drag a file onto a
folder to move it, hold `Alt` to copy — open tabs follow moved files.

## Custom keybindings

Any command, any key. Create `keybindings.json` in the project directory
or `~/.config/otter/`:

```json
{
  "toggle-comment": ["ctrl+l", "f5"],
  "save-as": "ctrl+t",
  "find-next": "f8"
}
```

- **Command ids** are the palette names in kebab-case: `save`, `save-as`,
  `open-file`, `new-file`, `close-tab`, `next-tab`, `previous-tab`,
  `find`, `find-next`, `find-previous`, `replace`, `go-to-line`,
  `toggle-comment`, `toggle-regex-search`, `undo`, `redo`, `cut`, `copy`,
  `paste`, `select-all`, `delete-line`, `duplicate-line`, `move-line-up`,
  `move-line-down`, `format-document`, `trim-trailing-whitespace`,
  `copy-path`, `copy-relative-path`, `set-language`, `set-theme`,
  `toggle-line-numbers`, `toggle-auto-indent`, `toggle-auto-pairs`,
  `refresh-git-status`, `help`, `quit`
- **Keys**: `ctrl+<key>`, `alt+<key>` (`option+` also accepted),
  `f1`–`f12`, and modified `up down left right home end pgup pgdn
  delete insert`. One key or a list per command.
- Custom bindings run **before** defaults, so they can override any key.
  The palette shows your custom keys next to each command.
- Bad entries are skipped with a status-bar note — they never block
  startup. Keys starting with `_` are ignored (use them as comments).
- If a shortcut ever fails to arrive (terminal or OS reserves it), run
  `OTTER_DEBUG_KEYS=/tmp/keys.log otter` to see exactly what Otter
  receives, then rebind the command to a key that does.

See [`keybindings.json.example`](keybindings.json.example).

## Configuration

Optional — Otter runs fully zero-config. Lookup order: `--config <path>`,
then `./otter.toml` (project-local), then `~/.config/otter/otter.toml`
(honors `XDG_CONFIG_HOME`). Every option is optional; these are the
defaults:

```toml
theme = "otter"                  # otter | nord | dracula | gruvbox | monokai | solarized-light
tab_size = 4                     # 1–16
use_tabs = false                 # insert \t instead of spaces
line_numbers = true
mouse = true
auto_indent = true
auto_pairs = true                # auto-close brackets/quotes
highlight_current_line = true
trim_trailing_whitespace = false # trim on save
auto_save = false                # save on tab switch and quit
git = true                       # branch + gutter markers
syntax = true                    # highlighting (auto-off above 1 MiB)
scroll_margin = 2                # 0–10 lines kept around the cursor
scrollbars = true                # clickable scrollbars
```

A malformed config never blocks startup — Otter opens with defaults and
shows the parse error in the status bar. See
[`otter.toml.example`](otter.toml.example) for the annotated version.

## Use Otter as your default editor

```bash
export EDITOR=otter VISUAL=otter        # shell-wide (~/.zshrc / ~/.bashrc)
git config --global core.editor otter   # git commit messages, rebase todos
export KUBE_EDITOR=otter                # kubectl edit
export SUDO_EDITOR=otter                # sudoedit / sudo -e
```

Otter blocks until you quit (`Ctrl+Q`), which is exactly what these tools
expect: write the message, `Ctrl+S`, `Ctrl+Q`, done.

## Development

```bash
make build     # build ./otter
make test      # unit + simulation-screen integration tests
make vet
make release   # cross-compile all platforms + .gz artifacts
```

The test suite drives the complete application on tcell's simulation
screen: typing, saving, search, replace, palette, browser, tabs, mouse,
drag & drop, scrollbars, and bracketed paste. See
[CONTRIBUTING.md](CONTRIBUTING.md) for the project layout and guidelines,
and [CHANGELOG.md](CHANGELOG.md) for release history.

**Design notes** — tcell for the terminal layer (precise rendering,
mouse, paste); chroma for highlighting (pure Go keeps the binary static —
tree-sitter would require CGO); the git CLI for git info (zero deps,
degrades gracefully). Highlighting is disabled above 1 MiB and per-line
spans are cached per buffer version, so large files stay fast.

## Releases

Releases are cut by a manual GitHub Actions job (from `main` for stable,
`develop` for betas): it validates the version, runs the full test suite,
builds every platform, generates release notes, and only then creates the
tag and the GitHub release. Stable versions publish as **latest**;
`-beta.N` versions publish as **pre-releases**. Each release ships
binaries for linux/darwin (amd64 + arm64) and Windows, plus `.gz` copies
and the install/uninstall scripts. Install any specific version with
`install.sh --version <v>`.

## License & author

[MIT](LICENSE) © 2026 **Anish Shekh** — free to use, copy, modify, and
redistribute; keep the copyright notice to give credit.

- GitHub: [@anishhs-gh](https://github.com/anishhs-gh)
- LinkedIn: [/in/anishsh](https://www.linkedin.com/in/anishsh)
