package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/ghscopes"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(ghscopes.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(ghscopes.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// projectFile reads a file of the real repository by its path from this package.
func projectFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// realRun runs the gate with the real git and semgrep over a work tree holding the project's own
// rule and fixture plus files. A machine without semgrep fails here with the gate's own message.
func realRun(t *testing.T, files map[string]string) (ghscopes.ExitCode, string, string) {
	t.Helper()
	root := t.TempDir()
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: root})
	if err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	files[".semgrep/notice-stack.yml"] = projectFile(t, ".semgrep/notice-stack.yml")
	files[".semgrep/notice-stack.fixture"] = projectFile(t, ".semgrep/notice-stack.fixture")
	files["scripts/qa-trees.tsv"] = projectFile(t, "scripts/qa-trees.tsv")
	for _, rel := range ghscopes.NoticeStack.StillScannedFiles() {
		if _, given := files[rel]; !given {
			files[rel] = "nothing\n"
		}
	}
	for rel, text := range files {
		path := filepath.Join(root, rel)
		if mkErr := os.MkdirAll(filepath.Dir(path), 0o750); mkErr != nil {
			t.Fatal(mkErr)
		}
		if wrErr := os.WriteFile(path, []byte(text), 0o600); wrErr != nil {
			t.Fatal(wrErr)
		}
	}
	var stdout, stderr bytes.Buffer
	code := ghscopes.NoticeStack.Main([]string{"--root", root}, ghscopes.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}})
	return code, stdout.String(), stderr.String()
}

// The issue #565 shape (an OnFailure target with a start limit, a new notice each run) and the
// same unit passing its notice id back. The start limit is joined on so that this file is not
// itself a finding.
const (
	stackingUnit = "[Unit]\nDescription=x failed\nStartLimit" + "Burst=1\n\n[Service]\nType=oneshot\n" +
		"ExecStart=/usr/bin/notify-send --urgency=critical x\n"
	replacingUnit = "[Unit]\nDescription=x failed\nStartLimitBurst=1\n\n[Service]\nType=oneshot\n" +
		"ExecStart=/usr/bin/notify-send --print-id --replace-id=1 --urgency=critical x\n"
)

func TestTheRealEngineFindsTheStackingNoticeAndPassesTheReplacingOne(t *testing.T) {
	code, stdout, stderr := realRun(t, map[string]string{"files/good.service": replacingUnit, "files/bad.service": stackingUnit})
	if code != ghscopes.ExitFailed || !strings.Contains(stdout, "files/bad.service:1  repeated-notice-stacks") ||
		strings.Contains(stdout, "files/good.service") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = realRun(t, map[string]string{"files/good.service": replacingUnit})
	if code != ghscopes.ExitOK {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}
