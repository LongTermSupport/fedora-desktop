package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunOverAPlainDirectoryIsAFault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	var out, errOut bytes.Buffer
	if code := run([]string{dir, "--changed"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "cannot judge the checkout") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	errOut.Reset()
	if code := run(nil, &out, &errOut); code != 64 {
		t.Fatalf("no arguments: exit %d", code)
	}
}

func TestHelpIsOnStdout(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "checkout-gate") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}
