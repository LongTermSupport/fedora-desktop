package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunRefusesArgumentsBeforeRunningGit(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	if code := run([]string{"origin"}, &out, &errOut); code != 64 || errOut.Len() == 0 {
		t.Fatalf("an argument: exit %d stderr %q", code, errOut.String())
	}
}

func TestRunAnswersHelpOnStdout(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "git-prompt-fetch") {
		t.Fatalf("--help: exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestRunFailsOutsideACheckout(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_SSH_COMMAND", "false")
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("outside a checkout: exit %d stderr %q", code, errOut.String())
	}
}
