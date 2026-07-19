// Command otter is a modern terminal code editor: fast, familiar, and
// terminal-native.
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/anishhs-gh/otter/internal/app"
	"github.com/anishhs-gh/otter/internal/config"
	"github.com/anishhs-gh/otter/internal/syntax"
	"github.com/anishhs-gh/otter/internal/theme"
	"github.com/gdamore/tcell/v2"
)

// version is stamped by the release workflow via -X main.version.
var version = "1.0.0"

const usage = `otter — a modern terminal code editor

Usage:
  otter [flags] [file ...]        edit files
  otter [flags] [dir]             open the file browser in dir
  otter +N file                   open file at line N
  otter file:N                    open file at line N

Flags:
  --lang <name>      force syntax language (e.g. yaml, python)
  --theme <name>     color theme: %s
  --readonly         open read-only
  --format <file>    format the file in place and exit (no UI)
  --config <path>    use an alternate config file
  --version          print version
  --help             this help

Keys: Ctrl+P command palette · F1 in-app help · Ctrl+Q quit
Config: ~/.config/otter/otter.toml
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "otter:", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("otter", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, usage, strings.Join(theme.Names(), ", "))
	}
	lang := fs.String("lang", "", "")
	themeName := fs.String("theme", "", "")
	readonly := fs.Bool("readonly", false, "")
	formatFile := fs.String("format", "", "")
	configPath := fs.String("config", "", "")
	showVersion := fs.Bool("version", false, "")

	// Support "+N" line-number arguments anywhere before parsing.
	args := os.Args[1:]
	startLine := 0
	filtered := args[:0:0]
	for _, a := range args {
		if len(a) > 1 && a[0] == '+' {
			if n, err := strconv.Atoi(a[1:]); err == nil {
				startLine = n
				continue
			}
		}
		filtered = append(filtered, a)
	}
	if err := fs.Parse(filtered); err != nil {
		return err
	}

	if *showVersion {
		fmt.Println("otter", version)
		return nil
	}

	if *formatFile != "" {
		return headlessFormat(*formatFile, *lang)
	}

	cfg, cfgErr := config.Load(*configPath)

	paths := fs.Args()
	// Accept file:LINE suffixes.
	lineSuffix := regexp.MustCompile(`^(.+):(\d+)$`)
	for i, p := range paths {
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if m := lineSuffix.FindStringSubmatch(p); m != nil {
			if _, err := os.Stat(m[1]); err == nil || !fileExists(p) {
				paths[i] = m[1]
				if n, err := strconv.Atoi(m[2]); err == nil {
					startLine = n
				}
			}
		}
	}

	scr, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("cannot open terminal: %w", err)
	}
	if err := scr.Init(); err != nil {
		return fmt.Errorf("cannot init terminal: %w", err)
	}

	// Always restore the terminal, including on panic.
	defer func() {
		scr.Fini()
		if r := recover(); r != nil {
			panic(r)
		}
	}()

	a, err := app.New(scr, cfg, app.Options{
		ThemeName: *themeName,
		Language:  *lang,
		ReadOnly:  *readonly,
		Line:      startLine,
	}, paths)
	if err != nil {
		scr.Fini()
		return err
	}
	if cfgErr != nil {
		// Surface config trouble without refusing to start.
		defer fmt.Fprintln(os.Stderr, "otter: config error (defaults used):", cfgErr)
	}
	err = a.Run()
	return err
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// headlessFormat runs the detected formatter over a file in place.
func headlessFormat(path, lang string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lx := syntax.Detect(lang, path, string(data))
	if lx == nil {
		return fmt.Errorf("cannot detect language for %s (use --lang)", path)
	}
	out, err := app.FormatText(lx.Config().Name, string(data))
	if err != nil {
		return err
	}
	if out == string(data) {
		fmt.Println("already formatted:", path)
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(out), info.Mode().Perm()); err != nil {
		return err
	}
	fmt.Println("formatted:", path)
	return nil
}
