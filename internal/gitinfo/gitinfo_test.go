package gitinfo

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitAvailable() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "test@test"},
		{"config", "user.name", "test"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", name}, {"commit", "-m", "c", "--no-gpg-sign"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestBranch(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git not installed")
	}
	dir := initRepo(t)
	commitFile(t, dir, "a.txt", "hi\n")
	br, ok := Branch(dir)
	if !ok || br != "main" {
		t.Fatalf("Branch = %q, %v", br, ok)
	}
}

func TestBranchOutsideRepo(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git not installed")
	}
	if _, ok := Branch(t.TempDir()); ok {
		t.Fatal("no branch expected outside a repo")
	}
}

func TestDiffLinesModifiedAndAdded(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git not installed")
	}
	dir := initRepo(t)
	commitFile(t, dir, "f.txt", "one\ntwo\nthree\n")
	path := filepath.Join(dir, "f.txt")
	// Modify line 2, append line 4.
	os.WriteFile(path, []byte("one\nTWO\nthree\nfour\n"), 0o644)

	st, ok := DiffLines(path, 4)
	if !ok {
		t.Fatal("DiffLines failed")
	}
	if st[2] != Modified {
		t.Errorf("line 2 = %v, want Modified", st[2])
	}
	if st[4] != Added {
		t.Errorf("line 4 = %v, want Added", st[4])
	}
	if st[1] != Unchanged || st[3] != Unchanged {
		t.Errorf("lines 1/3 should be unchanged: %v", st)
	}
}

func TestDiffLinesDeletion(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git not installed")
	}
	dir := initRepo(t)
	commitFile(t, dir, "f.txt", "one\ntwo\nthree\n")
	path := filepath.Join(dir, "f.txt")
	os.WriteFile(path, []byte("one\nthree\n"), 0o644)

	st, ok := DiffLines(path, 2)
	if !ok {
		t.Fatal("DiffLines failed")
	}
	if st[1] != DeletedAfter {
		t.Errorf("line 1 = %v, want DeletedAfter", st[1])
	}
}

func TestDiffLinesUntracked(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git not installed")
	}
	dir := initRepo(t)
	commitFile(t, dir, "seed.txt", "x\n")
	path := filepath.Join(dir, "new.txt")
	os.WriteFile(path, []byte("a\nb\n"), 0o644)

	st, ok := DiffLines(path, 2)
	if !ok {
		t.Fatal("DiffLines failed for untracked file")
	}
	if st[1] != Added || st[2] != Added {
		t.Errorf("untracked lines should all be Added: %v", st)
	}
}

func TestParseHunks(t *testing.T) {
	diff := `--- a/f
+++ b/f
@@ -2 +2 @@
-two
+TWO
@@ -0,0 +4 @@
+four
@@ -6,2 +5,0 @@
-gone
-gone2
`
	st := parseHunks(diff)
	if st[2] != Modified {
		t.Errorf("line 2 = %v", st[2])
	}
	if st[4] != Added {
		t.Errorf("line 4 = %v", st[4])
	}
	if st[5] != DeletedAfter {
		t.Errorf("line 5 = %v", st[5])
	}
}
