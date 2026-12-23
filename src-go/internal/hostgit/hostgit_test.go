package hostgit_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
)

// configList is the question gitx asks of a checkout's configuration.
var configList = []string{"git", "config", "--list", "--show-scope", "-z", "--includes"}

// fetchLine is the command line git is run with to fetch a checkout whose origin is an ssh remote
// of this repository. The fetch carries the gate over the trusted remotes (the host's list and the
// caller's own repositories), which ssh runs at connect time, so what the constructor trusts shows
// in that line.
func fetchLine(t *testing.T, newGit func(execx.Runner) *gitx.Git) string {
	t.Helper()
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, execx.Result{Stdout: []byte("local\x00remote.origin.url\ngit@github.com:" + hostgit.OwnRepository + ".git\x00")})
	if err := newGit(f).FetchAll(context.Background(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	calls := f.Calls()
	last := calls[len(calls)-1]
	return last.Line() + " " + strings.Join(last.Env, " ")
}

// A fetch through hostgit names the host's list and this repository in its gate; one through a
// bare gitx.New names neither, so every ssh remote would be refused. The constructor is what
// carries the trust.
func TestNewGatesTheFetchOnTheHostListAndTheOwnRepository(t *testing.T) {
	got := fetchLine(t, hostgit.New)
	for _, want := range []string{hostgit.TrustedRemotesFile, hostgit.OwnRepository} {
		if !strings.Contains(got, want) {
			t.Errorf("fetch %q does not name %q", got, want)
		}
	}
	bare := fetchLine(t, func(r execx.Runner) *gitx.Git { return gitx.New(r) })
	for _, absent := range []string{hostgit.TrustedRemotesFile, hostgit.OwnRepository} {
		if strings.Contains(bare, absent) {
			t.Errorf("a bare gitx.New already names %q: %q", absent, bare)
		}
	}
}
