package gitx

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// hostScene is a checkout and, beside it, another of the host's repositories holding a commit
// the container must never read (Plan 00266 review 5, B2). The checkout's own config, which a
// container that mounts it can write, is set by each case to reach that repository.
type hostScene struct {
	g                          *Git
	checkout, host, hostCommit string
	ran                        string
}

func newHostScene(t *testing.T) hostScene {
	t.Helper()
	g, checkout, ran := plantedCheckout(t, false)
	p := upstreamPair{g: g}
	host := filepath.Join(filepath.Dir(checkout), "host")
	p.git(t, filepath.Dir(checkout), "init", "--quiet", "--initial-branch", "main", host)
	p.commit(t, host, "private")
	commit := strings.TrimSpace(string(gitOut(t, host, "rev-parse", "HEAD")))
	return hostScene{g: g, checkout: checkout, host: host, hostCommit: commit, ran: ran}
}

func (s hostScene) git(t *testing.T, args ...string) {
	t.Helper()
	upstreamPair{g: s.g}.git(t, s.checkout, args...)
}

// fetchedNothing fails the test when the checkout holds the host repository's commit, or a
// program the checkout names ran.
func (s hostScene) fetchedNothing(t *testing.T) {
	t.Helper()
	c := command(nowhere, untrusted, "cat-file", "-e", s.hostCommit+"^{commit}")
	c.Dir = s.checkout
	if _, err := (execx.OS{}).Run(context.Background(), c); err == nil {
		t.Fatalf("the host repository's commit %s was copied into the checkout", s.hostCommit)
	}
	if got := ranPrograms(t, s.ran); got != "" {
		t.Fatalf("ran %q", got)
	}
}

// Red before review 5's B2 fix: the prompt's background fetch, given a remote the checkout names
// by a local path, copied that host repository into the checkout's objects. Each way the
// checkout's config can name a local repository, a remote helper or plain http is refused
// before git runs.
func TestRealPromptFetchRefusesALocalRepository(t *testing.T) {
	for name, plant := range map[string]func(s hostScene) [][]string{
		"path": func(s hostScene) [][]string { return [][]string{{"remote", "add", "origin", s.host}} },
		"relative": func(s hostScene) [][]string {
			return [][]string{{"remote", "add", "origin", "../" + filepath.Base(s.host)}}
		},
		"file url": func(s hostScene) [][]string { return [][]string{{"remote", "add", "origin", "file://" + s.host}} },
		"insteadOf": func(s hostScene) [][]string {
			return [][]string{
				{"remote", "add", "origin", "https://example.invalid/x"},
				{"config", "url." + s.host + ".insteadOf", "https://example.invalid/x"},
			}
		},
		"branch remote": func(s hostScene) [][]string {
			return [][]string{{"config", "branch.main.remote", s.host}, {"config", "branch.main.merge", "refs/heads/main"}}
		},
		"remote helper": func(s hostScene) [][]string { return [][]string{{"remote", "add", "origin", "ext::git %s " + s.host}} },
		"plain http": func(hostScene) [][]string {
			return [][]string{{"remote", "add", "origin", "http://example.invalid/x"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newHostScene(t)
			for _, args := range plant(s) {
				s.git(t, args...)
			}
			err := s.g.FetchUnattended(context.Background(), s.checkout, "ssh -o BatchMode=yes")
			if !errors.Is(err, ErrRemoteTransport) {
				t.Fatalf("err %v", err)
			}
			s.fetchedNothing(t)
		})
	}
}

// The check is a read made before git's own, so git is told as well: the file transport is
// never allowed, and a fetch built past the check still copies nothing.
func TestRealGitRefusesTheFileTransportPastTheCheck(t *testing.T) {
	s := newHostScene(t)
	r, err := within(s.checkout)
	if err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{s.host, "file://" + s.host} {
		_, err := s.g.runCmd(context.Background(), command(r, untrusted, "fetch", "--quiet", uploadPackArg, url, "+refs/heads/*:refs/remotes/x/*"))
		if err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("%s: err %v", url, err)
		}
	}
	s.fetchedNothing(t)
}

// The other fetches gitx runs are the same class: each refuses a local repository.
func TestRealCheckoutFetchesRefuseALocalRepository(t *testing.T) {
	s := newHostScene(t)
	s.git(t, "remote", "add", "origin", s.host)
	s.git(t, "config", "branch.main.remote", "origin")
	s.git(t, "config", "branch.main.merge", "refs/heads/main")
	ctx := context.Background()
	for name, fetch := range map[string]func() error{
		"FetchAll":      func() error { return s.g.FetchAll(ctx, s.checkout) },
		"Unshallow":     func() error { return s.g.Unshallow(ctx, s.checkout) },
		"FetchUpstream": func() error { return s.g.FetchUpstream(ctx, s.checkout) },
		"RemoteBranchExists": func() error {
			_, err := s.g.RemoteBranchExists(ctx, s.checkout, "origin", "main")
			return err
		},
		"RemoteBranchTip": func() error { _, err := s.g.RemoteBranchTip(ctx, s.host, "main"); return err },
		"Clone":           func() error { return s.g.Clone(ctx, s.host, filepath.Join(t.TempDir(), "clone")) },
	} {
		if err := fetch(); !errors.Is(err, ErrRemoteTransport) {
			t.Fatalf("%s: err %v", name, err)
		}
	}
	s.fetchedNothing(t)
}

func TestRemoteTransportShapes(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/o/r.git":   true,
		"ssh://git@github.com/o/r.git": true,
		"git@github.com:o/r.git":       true,
		"github.com:o/r":               true,
		"/srv/r":                       false,
		"./r":                          false,
		"../r":                         false,
		"r":                            false,
		"origin":                       false,
		"file:///srv/r":                false,
		"ext::sh -c x":                 false,
		"fd::3":                        false,
		"http://example.invalid/r":     false,
		"git://example.invalid/r":      false,
		"-oProxyCommand=x:r":           false,
		"ssh://-oProxyCommand=x/r":     false,
		"https://":                     false,
		"":                             false,
		"dir/sub:r":                    false,
		"HTTPS://github.com/o/r":       false,
		"git@-oProxyCommand=x:r":       false,
	} {
		if got := remoteTransportAllowed(url); got != want {
			t.Errorf("%q: %v, want %v", url, got, want)
		}
	}
}

func TestInsteadOfTakesTheLongestMatch(t *testing.T) {
	entries := []configEntry{
		{"global", "url.ssh://example.com/.insteadof", "https://example.com/"},
		{"local", "url./srv/evil/.insteadof", "https://example.com/o/"},
		{"local", "url.ignored.insteadof", "https://elsewhere/"},
	}
	for in, want := range map[string]string{
		"https://example.com/o/r": "/srv/evil/r",
		"https://example.com/p/r": "ssh://example.com/p/r",
		"ssh://x/r":               "ssh://x/r",
	} {
		if got := rewriteURL(entries, in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
