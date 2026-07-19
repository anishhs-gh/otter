package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatterMissingGivesInstallHint(t *testing.T) {
	if _, err := exec.LookPath("prettier"); err == nil {
		t.Skip("prettier is installed globally")
	}
	t.Chdir(t.TempDir()) // no node_modules here
	_, err := FormatText("JavaScript", "let x=1\n")
	if err == nil || !strings.Contains(err.Error(), "npm i") {
		t.Fatalf("want an install hint, got %v", err)
	}
}

func TestFormatterFindsProjectLocalPrettier(t *testing.T) {
	if _, err := exec.LookPath("prettier"); err == nil {
		t.Skip("prettier is installed globally; local resolution not exercised")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "node_modules", ".bin")
	os.MkdirAll(bin, 0o755)
	// Stand-in prettier that echoes stdin back unchanged.
	os.WriteFile(filepath.Join(bin, "prettier"), []byte("#!/bin/sh\ncat\n"), 0o755)
	t.Chdir(dir)
	out, err := FormatText("JavaScript", "let x = 1;\n")
	if err != nil || out != "let x = 1;\n" {
		t.Fatalf("project-local prettier should run: out=%q err=%v", out, err)
	}
}

func TestBuiltinJSONAndGoFormatters(t *testing.T) {
	out, err := formatJSONBuiltin(`{"b":1,"a":[1,2]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2\n  ]\n}\n"
	if out != want {
		t.Fatalf("json = %q, want %q", out, want)
	}
	if _, err := formatJSONBuiltin("{nope"); err == nil {
		t.Fatal("invalid JSON should error")
	}
	got, err := formatGoBuiltin("package main\nfunc  main( ){}\n")
	if err != nil || !strings.Contains(got, "func main() {}") {
		t.Fatalf("go = %q err=%v", got, err)
	}
}

func TestFormatJSONWorksWithoutAnyTools(t *testing.T) {
	t.Chdir(t.TempDir()) // no node_modules, and prettier may be missing
	out, err := FormatText("JSON", `{"x":1}`)
	if _, lookErr := exec.LookPath("prettier"); lookErr == nil {
		t.Skip("prettier installed; external path used")
	}
	if err != nil || !strings.Contains(out, "\"x\": 1") {
		t.Fatalf("JSON must format with zero tools installed: %q %v", out, err)
	}
}
