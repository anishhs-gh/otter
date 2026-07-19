package app

import (
	"os/exec"
	"runtime"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// writeSystemClipboard pushes text to the system clipboard through OSC 52
// (works over SSH in supporting terminals) and, best-effort, a local
// clipboard tool.
func writeSystemClipboard(scr tcell.Screen, text string) {
	if scr != nil {
		scr.SetClipboard([]byte(text))
	}
	argv := copyCommand()
	if argv == nil {
		return
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(text)
	// Fire and forget: clipboard tools are fast, and failure is non-fatal.
	go cmd.Run()
}

// readSystemClipboard returns the system clipboard contents, or "" when no
// tool is available (callers fall back to the internal register).
func readSystemClipboard() string {
	argv := pasteCommand()
	if argv == nil {
		return ""
	}
	out, err := exec.Command(argv[0], argv[1:]...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func copyCommand() []string {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("pbcopy"); err == nil {
			return []string{"pbcopy"}
		}
		return nil
	}
	for _, c := range [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "-ib"},
		{"clip.exe"},
	} {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c
		}
	}
	return nil
}

func pasteCommand() []string {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("pbpaste"); err == nil {
			return []string{"pbpaste"}
		}
		return nil
	}
	for _, c := range [][]string{
		{"wl-paste", "-n"},
		{"xclip", "-selection", "clipboard", "-o"},
		{"xsel", "-ob"},
	} {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c
		}
	}
	return nil
}
