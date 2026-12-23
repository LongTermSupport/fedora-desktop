package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(commandclass.ExitCannotRun))
}

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(commandclass.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(commandclass.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// A checkout reached through a symlink is judged the same, and no message names the real path.
func TestASymlinkedRootIsJudgedTheSame(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"playbooks/play.yml":   "- hosts: x\n  tasks:\n    - ansible.builtin.copy:\n        src: a\n        dest: /usr/local/bin/fetch-age\n",
		commandclass.TablePath: "/usr/local/bin/fetch-age\tMACHINE\tgit\t-\t-\n",
	} {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := commandclass.Main([]string{"--root", link}, newEnv(&out, &errOut, t.TempDir()))
	if code != commandclass.ExitFailed || !strings.Contains(errOut.String(), "_git-") {
		t.Fatalf("exit %d, stdout %s, stderr %s", code, out.String(), errOut.String())
	}
	if strings.Contains(out.String()+errOut.String(), root) {
		t.Fatalf("a message names the checkout path: %s%s", out.String(), errOut.String())
	}
}
