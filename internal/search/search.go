// Package search implements plain-text and regex search over a buffer,
// including replacement text expansion.
package search

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/anishhs-gh/otter/internal/buffer"
)

// Options control how a query is interpreted.
type Options struct {
	Regex         bool
	CaseSensitive bool
}

// Match is one occurrence: [Start, End) in rune-column positions.
type Match struct {
	Start buffer.Position
	End   buffer.Position
	// groups holds byte-offset submatch pairs into the line for regex
	// replacement expansion; nil for plain-text matches.
	groups []int
	line   string
}

// Query is a compiled search ready to run against buffer lines.
type Query struct {
	opts    Options
	literal string
	re      *regexp.Regexp
}

// Compile prepares a query. An invalid regex returns the error from the
// regexp package; an empty pattern yields a query that matches nothing.
func Compile(pattern string, opts Options) (*Query, error) {
	q := &Query{opts: opts}
	if pattern == "" {
		return q, nil
	}
	if opts.Regex {
		expr := pattern
		if !opts.CaseSensitive {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, err
		}
		q.re = re
		return q, nil
	}
	q.literal = pattern
	return q, nil
}

// Empty reports whether the query matches nothing by construction.
func (q *Query) Empty() bool { return q.re == nil && q.literal == "" }

// FindLine returns all matches on the given line.
func (q *Query) FindLine(lineNum int, line []rune) []Match {
	if q.Empty() {
		return nil
	}
	s := string(line)
	var out []Match
	if q.re != nil {
		for _, idx := range q.re.FindAllStringSubmatchIndex(s, -1) {
			if idx[1] == idx[0] {
				continue // skip empty matches to avoid infinite stepping
			}
			out = append(out, Match{
				Start:  buffer.Position{Line: lineNum, Col: utf8.RuneCountInString(s[:idx[0]])},
				End:    buffer.Position{Line: lineNum, Col: utf8.RuneCountInString(s[:idx[1]])},
				groups: idx,
				line:   s,
			})
		}
		return out
	}

	needle := q.literal
	hay := s
	if !q.opts.CaseSensitive {
		needle = strings.ToLower(needle)
		hay = strings.ToLower(hay)
	}
	nl := utf8.RuneCountInString(needle)
	from := 0
	runesBefore := 0
	for {
		i := strings.Index(hay[from:], needle)
		if i < 0 {
			return out
		}
		runesBefore += utf8.RuneCountInString(hay[from : from+i])
		out = append(out, Match{
			Start: buffer.Position{Line: lineNum, Col: runesBefore},
			End:   buffer.Position{Line: lineNum, Col: runesBefore + nl},
		})
		runesBefore += nl
		from += i + len(needle)
	}
}

// FindAll returns every match in the buffer, in document order.
func (q *Query) FindAll(b *buffer.Buffer) []Match {
	if q.Empty() {
		return nil
	}
	var out []Match
	for i := 0; i < b.LineCount(); i++ {
		out = append(out, q.FindLine(i, b.Line(i))...)
	}
	return out
}

// Next returns the first match strictly after pos, wrapping to the start of
// the buffer. wrapped reports whether the search passed the end.
func Next(matches []Match, pos buffer.Position) (Match, bool, bool) {
	if len(matches) == 0 {
		return Match{}, false, false
	}
	for _, m := range matches {
		if pos.Less(m.Start) {
			return m, true, false
		}
	}
	return matches[0], true, true
}

// Prev returns the last match strictly before pos, wrapping to the end.
func Prev(matches []Match, pos buffer.Position) (Match, bool, bool) {
	if len(matches) == 0 {
		return Match{}, false, false
	}
	for i := len(matches) - 1; i >= 0; i-- {
		if matches[i].Start.Less(pos) {
			return matches[i], true, false
		}
	}
	return matches[len(matches)-1], true, true
}

// Expand produces the replacement text for a match. For regex queries, $1,
// ${name} etc. are expanded from capture groups; plain queries return repl
// verbatim.
func (q *Query) Expand(m Match, repl string) string {
	if q.re == nil || m.groups == nil {
		return repl
	}
	return string(q.re.ExpandString(nil, repl, m.line, m.groups))
}
