package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/anishhs-gh/otter/internal/config"
	"github.com/gdamore/tcell/v2"
)

// Custom keybindings: a JSON file mapping command ids to keys, e.g.
//
//	{
//	  "toggle-comment": "ctrl+l",
//	  "save-as": ["ctrl+e", "f12"]
//	}
//
// Lookup order matches the config file: ./keybindings.json, then
// keybindings.json next to the global otter.toml. Custom bindings are
// checked before the built-in ones, so they can override defaults.

// keybindingsPath returns the first keybindings.json that exists.
func keybindingsPath() string {
	if _, err := os.Stat("keybindings.json"); err == nil {
		return "keybindings.json"
	}
	if cfg := config.Path(); cfg != "" {
		p := filepath.Join(filepath.Dir(cfg), "keybindings.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// loadKeyBinds parses the bindings file into canonical key → command id.
// Problems never block startup; they come back as warnings.
func (a *App) loadKeyBinds() []string {
	path := keybindingsPath()
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return []string{fmt.Sprintf("keybindings.json: %v", err)}
	}

	known := map[string]bool{}
	for _, c := range a.commands() {
		known[c.id] = true
	}

	var warns []string
	a.keyBinds = map[string]string{}
	for id, v := range raw {
		if strings.HasPrefix(id, "_") {
			continue // underscore keys are comments (JSON has none)
		}
		if !known[id] {
			warns = append(warns, fmt.Sprintf("keybindings.json: unknown command %q", id))
			continue
		}
		var keys []string
		switch vv := v.(type) {
		case string:
			keys = []string{vv}
		case []any:
			for _, k := range vv {
				if s, ok := k.(string); ok {
					keys = append(keys, s)
				}
			}
		default:
			warns = append(warns, fmt.Sprintf("keybindings.json: %q must be a string or list", id))
			continue
		}
		for _, k := range keys {
			canon, err := parseKeyString(k)
			if err != nil {
				warns = append(warns, fmt.Sprintf("keybindings.json: %q: %v", id, err))
				continue
			}
			a.keyBinds[canon] = id
		}
	}
	return warns
}

// specialKeyNames maps bindable non-rune keys to their canonical names.
var specialKeyNames = map[tcell.Key]string{
	tcell.KeyUp:     "up",
	tcell.KeyDown:   "down",
	tcell.KeyLeft:   "left",
	tcell.KeyRight:  "right",
	tcell.KeyHome:   "home",
	tcell.KeyEnd:    "end",
	tcell.KeyPgUp:   "pgup",
	tcell.KeyPgDn:   "pgdn",
	tcell.KeyDelete: "delete",
	tcell.KeyInsert: "insert",
}

var specialKeyByName = func() map[string]tcell.Key {
	m := map[string]tcell.Key{}
	for k, n := range specialKeyNames {
		m[n] = k
	}
	return m
}()

// parseKeyString normalizes a user key spec ("Ctrl+L", "alt+n", "F12",
// "ctrl+pgup") to its canonical form, or errors if it can never fire.
func parseKeyString(s string) (string, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	var ctrl, alt, shift bool
	key := ""
	for _, p := range parts {
		switch strings.TrimSpace(p) {
		case "ctrl", "control":
			ctrl = true
		case "alt", "option", "meta":
			alt = true
		case "shift":
			shift = true
		case "":
			return "", fmt.Errorf("empty key in %q", s)
		default:
			if key != "" {
				return "", fmt.Errorf("more than one key in %q", s)
			}
			key = strings.TrimSpace(p)
		}
	}
	if key == "" {
		return "", fmt.Errorf("no key in %q", s)
	}

	isFKey := len(key) >= 2 && key[0] == 'f' && func() bool {
		for _, r := range key[1:] {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}()
	_, isSpecial := specialKeyByName[key]
	isRune := len([]rune(key)) == 1

	switch {
	case isFKey:
		// fine with any modifiers, including none
	case isSpecial:
		if !ctrl && !alt && !shift {
			return "", fmt.Errorf("%q would shadow cursor keys; add a modifier", s)
		}
	case isRune:
		if !ctrl && !alt {
			return "", fmt.Errorf("%q would shadow typing; add ctrl or alt", s)
		}
		// Shift never distinguishes letter chords (see normalizeCtrlRune).
		shift = false
		key = string(unicode.ToLower([]rune(key)[0]))
	default:
		return "", fmt.Errorf("unknown key %q", key)
	}

	var b strings.Builder
	if ctrl {
		b.WriteString("ctrl+")
	}
	if alt {
		b.WriteString("alt+")
	}
	if shift {
		b.WriteString("shift+")
	}
	b.WriteString(key)
	return b.String(), nil
}

// eventKeyString converts an incoming (already normalized) key event to
// its canonical binding string, or "" when the event is not bindable.
func eventKeyString(ev *tcell.EventKey) string {
	mods := ev.Modifiers()
	prefix := func(key string) string {
		var b strings.Builder
		if mods&tcell.ModCtrl != 0 {
			b.WriteString("ctrl+")
		}
		if mods&tcell.ModAlt != 0 {
			b.WriteString("alt+")
		}
		if mods&tcell.ModShift != 0 {
			b.WriteString("shift+")
		}
		b.WriteString(key)
		return b.String()
	}

	k := ev.Key()
	switch {
	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
		return "ctrl+" + string(rune('a'+k-tcell.KeyCtrlA))
	case k >= tcell.KeyF1 && k <= tcell.KeyF12:
		return prefix(fmt.Sprintf("f%d", k-tcell.KeyF1+1))
	case k == tcell.KeyRune:
		r := unicode.ToLower(ev.Rune())
		switch {
		case mods&tcell.ModCtrl != 0:
			return "ctrl+" + string(r)
		case mods&tcell.ModAlt != 0:
			return "alt+" + string(r)
		}
		return "" // plain text is never a binding
	}
	if name, ok := specialKeyNames[k]; ok && mods != tcell.ModNone {
		return prefix(name)
	}
	return ""
}
