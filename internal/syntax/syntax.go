// Package syntax provides chroma-backed highlighting with per-buffer caching
// of per-line style spans.
package syntax

import (
	"sort"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/gdamore/tcell/v2"
)

// MaxHighlightBytes disables highlighting for very large files rather than
// stalling the editor on each keystroke.
const MaxHighlightBytes = 1 << 20 // 1 MiB

// Span styles the rune-column range [Start, End) of one line.
type Span struct {
	Start, End int
	Style      tcell.Style
}

// Highlighter tokenizes one buffer and caches the result until the buffer
// version changes.
type Highlighter struct {
	lexer      chroma.Lexer
	style      *chroma.Style
	baseStyle  tcell.Style
	styleCache map[chroma.TokenType]tcell.Style

	version int // buffer version the cache was built for; -1 = never
	lines   [][]Span
}

// New creates a highlighter using the named chroma style. baseStyle carries
// the theme's default fg/bg so token styles inherit them.
func New(chromaStyle string, baseStyle tcell.Style) *Highlighter {
	st := styles.Get(chromaStyle)
	if st == nil {
		st = styles.Fallback
	}
	return &Highlighter{
		style:      st,
		baseStyle:  baseStyle,
		styleCache: map[chroma.TokenType]tcell.Style{},
		version:    -1,
	}
}

// Detect picks a lexer from an override name, the file name, then content
// analysis. It returns nil when nothing matches (plain text).
func Detect(override, filename, contents string) chroma.Lexer {
	if override != "" {
		if lx := lexers.Get(override); lx != nil {
			return chroma.Coalesce(lx)
		}
	}
	if filename != "" {
		if lx := lexers.Match(filename); lx != nil {
			return chroma.Coalesce(lx)
		}
	}
	if contents != "" {
		sample := contents
		if len(sample) > 4096 {
			sample = sample[:4096]
		}
		if lx := lexers.Analyse(sample); lx != nil {
			return chroma.Coalesce(lx)
		}
	}
	return nil
}

// SetLexer switches the language and invalidates the cache.
func (h *Highlighter) SetLexer(lx chroma.Lexer) {
	h.lexer = lx
	h.version = -1
	h.lines = nil
}

// HasLexer reports whether a language is active (highlighting will run).
func (h *Highlighter) HasLexer() bool { return h.lexer != nil }

// Language returns the active language name for the status bar.
func (h *Highlighter) Language() string {
	if h.lexer == nil {
		return "Plain Text"
	}
	return h.lexer.Config().Name
}

// LanguageNames lists all selectable languages.
func LanguageNames() []string {
	names := lexers.Names(false)
	sort.Strings(names)
	return names
}

// LineSpans returns the style spans for line i, rebuilding the cache when the
// buffer content (identified by version) has changed.
func (h *Highlighter) LineSpans(content string, version, line int) []Span {
	if h.lexer == nil || len(content) > MaxHighlightBytes {
		return nil
	}
	if version != h.version {
		h.rebuild(content)
		h.version = version
	}
	if line < 0 || line >= len(h.lines) {
		return nil
	}
	return h.lines[line]
}

func (h *Highlighter) rebuild(content string) {
	h.lines = nil
	it, err := h.lexer.Tokenise(nil, content)
	if err != nil {
		return
	}
	nLines := strings.Count(content, "\n") + 1
	h.lines = make([][]Span, nLines)

	line, col := 0, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		style := h.tokenStyle(tok.Type)
		for _, seg := range strings.SplitAfter(tok.Value, "\n") {
			if seg == "" {
				continue
			}
			text := strings.TrimSuffix(seg, "\n")
			n := len([]rune(text))
			if n > 0 && line < nLines {
				h.lines[line] = append(h.lines[line], Span{Start: col, End: col + n, Style: style})
			}
			if strings.HasSuffix(seg, "\n") {
				line++
				col = 0
			} else {
				col += n
			}
		}
	}
}

func (h *Highlighter) tokenStyle(t chroma.TokenType) tcell.Style {
	if s, ok := h.styleCache[t]; ok {
		return s
	}
	entry := h.style.Get(t)
	s := h.baseStyle
	if entry.Colour.IsSet() {
		s = s.Foreground(tcell.NewHexColor(int32(entry.Colour)))
	}
	if entry.Bold == chroma.Yes {
		s = s.Bold(true)
	}
	if entry.Italic == chroma.Yes {
		s = s.Italic(true)
	}
	if entry.Underline == chroma.Yes {
		s = s.Underline(true)
	}
	h.styleCache[t] = s
	return s
}
