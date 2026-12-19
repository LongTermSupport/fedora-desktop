package changed

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// realSession is a session over the repository's own routing, as the real-tree tests build one.
func realSession(t *testing.T) *session {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{
		env:     Env{Getenv: noEnv, Umask: keepUmask, Runner: &scriptedRunner{replies: map[string]proc.Result{}}, Stderr: &strings.Builder{}, Stdout: &strings.Builder{}},
		root:    root,
		scripts: filepath.Join(root, "scripts"),
		opts:    options{base: "HEAD"},
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	return s
}

// A runtime linker no routing row sends to the command-class check is named, so a change to
// the class table that adds one fails the check that runs when the table changes (issue #616).
func TestALinkerNoRoutingRowCoversIsNamedByTheCommandClassCheck(t *testing.T) {
	s := realSession(t)
	rows := []commandclass.Row{
		{Path: "/usr/local/bin/a", Runtime: "scripts/qa-docs.bash"},
		{Path: "/usr/local/bin/b", Runtime: "scripts/qa-docs.bash"},
	}
	got, err := s.uncoveredLinkers(context.Background(), rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "scripts/qa-docs.bash" {
		t.Fatalf("uncovered linkers %v, want the one linker once", got)
	}
}

func TestACoveredLinkerIsNotNamed(t *testing.T) {
	s := realSession(t)
	rows := []commandclass.Row{{Path: "/usr/local/bin/a", Runtime: "playbooks/playbook-main.yml"}, {Path: "/usr/local/bin/b"}}
	got, err := s.uncoveredLinkers(context.Background(), rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("uncovered linkers %v, want none", got)
	}
}

// A runtime column naming the pinned ccy release is judged by the pin file, so the pin file is
// the linker a routing row must send to the command-class check, never the word itself.
func TestTheCcyReleaseRuntimeIsCoveredThroughItsPinFile(t *testing.T) {
	s := realSession(t)
	rows := []commandclass.Row{{Path: "image:/usr/local/bin/a", Runtime: commandclass.ReleaseRuntime}}
	got, err := s.uncoveredLinkers(context.Background(), rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("uncovered linkers %v, want none: %s is routed to the command-class check", got, commandclass.CcyReleasePin)
	}
}

// Finding the uncovered linkers classifies files in the session's plan; the plan the real run
// built from the change is kept as it was.
func TestFindingUncoveredLinkersLeavesThePlanAsItWas(t *testing.T) {
	s := realSession(t)
	s.plan.goPackages = []string{"qa/changed"}
	before := s.plan
	if _, err := s.uncoveredLinkers(context.Background(), []commandclass.Row{{Path: "/usr/local/bin/a", Runtime: "scripts/qa-docs.bash"}}); err != nil {
		t.Fatal(err)
	}
	if s.plan != before || len(s.plan.goPackages) != 1 {
		t.Fatalf("the plan changed: %+v", s.plan)
	}
}

// The check runs the class gate when every linker is covered, and fails with the linkers named,
// without running it, when one is not.
func TestTheCommandClassCheckFailsOnAnUncoveredLinker(t *testing.T) {
	s := realSession(t)
	run := &scriptedRunner{replies: map[string]proc.Result{}}
	s.env.Runner = run
	res, err := runCommandClassOver(context.Background(), s, []commandclass.Row{{Path: "/usr/local/bin/a", Runtime: "scripts/qa-docs.bash"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.code == 0 || !strings.Contains(res.output, "scripts/qa-docs.bash") || !strings.Contains(res.output, "scripts/qa-routing.tsv") || len(run.calls) != 0 {
		t.Fatalf("code %d, output %q, calls %v", res.code, res.output, run.argv())
	}
	res, err = runCommandClassOver(context.Background(), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.code != 0 || len(run.calls) != 1 || !strings.HasSuffix(run.argv()[0], "qa-command-class.bash") {
		t.Fatalf("code %d, calls %v", res.code, run.argv())
	}
}
