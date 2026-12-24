package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// fakeVet answers go vet by the module directory it runs in.
type fakeVet struct {
	replies map[string]proc.Result
	err     error
	argv    [][]string
}

func (f *fakeVet) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	f.argv = append(f.argv, c.Argv)
	return f.replies[c.Dir], f.err
}

func TestEachFindingIsOneReportLineAndNoFailure(t *testing.T) {
	vet := &fakeVet{replies: map[string]proc.Result{
		"/r/src-go": {Stdout: "# x/clean\n{\n\t\"x/clean\": {}\n}\n"},
		"/r/src-go/qa": {Stdout: `{"x/a": {"project_qa_git_tree": [{"posn": "/r/src-go/qa/a.go:3:21", "message": "git\ncommand"}]}}
{"x/b": {"project_qa_git_tree": [{"posn": "/r/src-go/qa/b.go:4:1", "message": "m"}]}}
`},
	}}
	var out, errOut strings.Builder
	if code := reportOver(t.Context(), vet, "/bin/self", "/r", &out, &errOut); code != 0 || errOut.String() != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	want := "REPORT project_qa_git_tree (blocks with #791): src-go/qa/a.go:3:21: git command\n" +
		"REPORT project_qa_git_tree (blocks with #791): src-go/qa/b.go:4:1: m\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
	if want := []string{"go", "vet", "-vettool=/bin/self", "-json", "./..."}; len(vet.argv) != 2 || !slices.Equal(vet.argv[0], want) {
		t.Errorf("ran %q, want %q once in each module", vet.argv, want)
	}
}

// go vet -json exits 0 on an analyzer that failed, so its answer is read for that too.
func TestARunThatProvesNothingIsNotAPass(t *testing.T) {
	for name, vet := range map[string]*fakeVet{
		"vet failed":           {replies: map[string]proc.Result{"/r/src-go": {Code: 1, Stderr: "BROKEN"}}},
		"vet timed out":        {replies: map[string]proc.Result{"/r/src-go": {TimedOut: true, Stderr: "BROKEN"}}},
		"vet left a process":   {replies: map[string]proc.Result{"/r/src-go": {Leftover: true, Stderr: "BROKEN"}}},
		"an analyzer failed":   {replies: map[string]proc.Result{"/r/src-go": {Stdout: `{"x/a": {"project_qa_git_tree": {"error": "BROKEN"}}}`}}},
		"no JSON":              {replies: map[string]proc.Result{"/r/src-go": {Stdout: "BROKEN"}}},
		"vet could not start":  {err: errors.New("BROKEN")},
		"an unknown diagnosis": {replies: map[string]proc.Result{"/r/src-go": {Stdout: `{"x/a": {"project_qa_git_tree": "BROKEN"}}`}}},
	} {
		var out, errOut strings.Builder
		if code := reportOver(t.Context(), vet, "/bin/self", "/r", &out, &errOut); code != 2 || !strings.HasPrefix(errOut.String(), "ERROR: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 2 and the reason", name, code, out.String(), errOut.String())
		}
	}
}

// brokenOut is a stdout nobody can write to.
type brokenOut struct{}

func (brokenOut) Write([]byte) (int, error) { return 0, errors.New("BROKEN") }

func TestAFindingThatCouldNotBePrintedIsNotAPass(t *testing.T) {
	vet := &fakeVet{replies: map[string]proc.Result{
		"/r/src-go": {Stdout: `{"x/a": {"project_qa_git_tree": [{"posn": "/r/src-go/a.go:3:21", "message": "m"}]}}`},
	}}
	var errOut strings.Builder
	if code := reportOver(t.Context(), vet, "/bin/self", "/r", brokenOut{}, &errOut); code != exitCannotRun || !strings.Contains(errOut.String(), "BROKEN") {
		t.Errorf("exit %d, stderr %q; want %d and the reason", code, errOut.String(), exitCannotRun)
	}
}
