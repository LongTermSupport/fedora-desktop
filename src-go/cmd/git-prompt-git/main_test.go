package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRefusesAVerbThePromptNeverRuns(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	if code := run([]string{"commit"}, &out, &errOut); code != 64 || errOut.Len() == 0 || out.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

// The real git runs, and with this test binary's own directory taken off PATH.
func TestRunRunsTheRealGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	// An empty .git is no repository to git: git's own refusal, exit 128.
	if code := run([]string{"rev-parse", "--show-toplevel"}, &out, &errOut); code != 128 || !strings.Contains(errOut.String(), "not a git repository") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}
