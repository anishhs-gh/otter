// Package gitinfo shells out to git for branch names and per-line diff
// status. Everything degrades to "no info" when git or a repository is
// absent.
package gitinfo

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// LineStatus classifies a line for the gutter.
type LineStatus int

const (
	Unchanged LineStatus = iota
	Added
	Modified
	// DeletedAfter marks a line below which lines were deleted.
	DeletedAfter
)

var hunkRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func run(dir string, args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimRight(string(out), "\n"), true
}

// Branch returns the current branch (or short commit hash when detached) for
// the repository containing dir.
func Branch(dir string) (string, bool) {
	if dir == "" {
		dir = "."
	}
	name, ok := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if !ok || name == "" {
		return "", false
	}
	if name == "HEAD" {
		if hash, ok := run(dir, "rev-parse", "--short", "HEAD"); ok {
			return hash, true
		}
	}
	return name, true
}

// DiffLines returns the gutter status for each changed line of file
// (1-based line numbers), comparing the working tree against HEAD. An
// untracked file inside a repo reports every line as Added.
func DiffLines(file string, lineCount int) (map[int]LineStatus, bool) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, false
	}
	dir := filepath.Dir(abs)

	if _, ok := run(dir, "rev-parse", "--git-dir"); !ok {
		return nil, false
	}

	// Untracked file: everything is new.
	if _, tracked := run(dir, "ls-files", "--error-unmatch", "--", abs); !tracked {
		st := make(map[int]LineStatus, lineCount)
		for i := 1; i <= lineCount; i++ {
			st[i] = Added
		}
		return st, true
	}

	out, ok := run(dir, "diff", "-U0", "--no-color", "HEAD", "--", abs)
	if !ok {
		return nil, false
	}
	return parseHunks(out), true
}

func parseHunks(diff string) map[int]LineStatus {
	st := map[int]LineStatus{}
	for _, line := range strings.Split(diff, "\n") {
		m := hunkRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		oldCount := atoiDefault(m[2], 1)
		newStart := atoiDefault(m[3], 0)
		newCount := atoiDefault(m[4], 1)

		switch {
		case newCount == 0:
			// Pure deletion: mark the line the deletion sits after.
			if newStart < 1 {
				newStart = 1
			}
			if st[newStart] == Unchanged {
				st[newStart] = DeletedAfter
			}
		case oldCount == 0:
			for i := newStart; i < newStart+newCount; i++ {
				st[i] = Added
			}
		default:
			for i := newStart; i < newStart+newCount; i++ {
				st[i] = Modified
			}
		}
	}
	return st
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
