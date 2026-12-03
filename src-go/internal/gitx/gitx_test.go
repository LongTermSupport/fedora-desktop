package gitx_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
)

const dir = "/srv/proj"

func gitFail(msg string) execx.Result {
	return execx.Result{Stderr: []byte(msg), ExitCode: 128}
}

func TestProjectHere(t *testing.T) {
	cases := []struct {
		name string
		res  execx.Result
		want bool
	}{
		{"inside", execx.Result{Stdout: []byte("true\n")}, true},
		{"bare repo", execx.Result{Stdout: []byte("false\n")}, false},
		{"not a repo", gitFail("fatal: not a git repository (or any of the parent directories): .git"), false},
	}
	for _, c := range cases {
		f := &execx.Fake{}
		f.On([]string{"git", "rev-parse", "--is-inside-work-tree"}, c.res)
		got, err := gitx.New(f).ProjectHere(context.Background(), dir)
		if err != nil || got != c.want {
			t.Fatalf("%s: got %v, %v", c.name, got, err)
		}
		if f.Calls()[0].Dir != dir {
			t.Fatalf("%s: dir %q", c.name, f.Calls()[0].Dir)
		}
		if !slices.Contains(f.Calls()[0].Env, "LC_ALL=C") {
			t.Fatalf("%s: env %q, want LC_ALL=C so git's refusal is in English", c.name, f.Calls()[0].Env)
		}
	}
}

// Only git's own not-a-repository refusal is false; any other refusal (a repository owned by
// another user, a corrupt one) is an error carrying git's words.
func TestProjectHereOtherRefusalIsAnError(t *testing.T) {
	cases := map[string]execx.Result{
		"dubious ownership": gitFail("fatal: detected dubious ownership in repository at '/srv/proj'"),
		"silent 128":        {ExitCode: 128},
		"exit 1":            {ExitCode: 1, Stderr: []byte("error: something else")},
	}
	for name, res := range cases {
		f := &execx.Fake{}
		f.On([]string{"git", "rev-parse", "--is-inside-work-tree"}, res)
		got, err := gitx.New(f).ProjectHere(context.Background(), dir)
		if err == nil || got {
			t.Fatalf("%s: got %v, %v; want an error", name, got, err)
		}
		if s := string(res.Stderr); s != "" && !strings.Contains(err.Error(), s) {
			t.Fatalf("%s: error %q does not carry git's stderr", name, err)
		}
	}
}

func TestProjectHereGitMissing(t *testing.T) {
	if _, err := gitx.New(errRunner{}).ProjectHere(context.Background(), dir); err == nil {
		t.Fatal("want error")
	}
}

func TestTopLevel(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse", "--show-toplevel"}, execx.Result{Stdout: []byte("/srv/proj\n")})
	got, err := gitx.New(f).TopLevel(context.Background(), dir)
	if err != nil || got != "/srv/proj" {
		t.Fatalf("got %q, %v", got, err)
	}
	if f.Calls()[0].Dir != dir {
		t.Fatalf("dir %q", f.Calls()[0].Dir)
	}
}

func TestTopLevelFails(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse", "--show-toplevel"}, gitFail("fatal: not a git repository"))
	if _, err := gitx.New(f).TopLevel(context.Background(), dir); err == nil {
		t.Fatal("want error")
	}
}

func TestRemoteURL(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "remote", "get-url", "origin"},
		execx.Result{Stdout: []byte("git@github.com:example-org/proj.git\n")})
	got, err := gitx.New(f).RemoteURL(context.Background(), dir)
	if err != nil || got != "git@github.com:example-org/proj.git" {
		t.Fatalf("got %q, %v", got, err)
	}
	if f.Calls()[0].Dir != dir {
		t.Fatalf("dir %q", f.Calls()[0].Dir)
	}
}

func TestRemoteURLNoOriginIsEmpty(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "remote", "get-url", "origin"}, gitFail("error: No such remote 'origin'"))
	got, err := gitx.New(f).RemoteURL(context.Background(), dir)
	if err != nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRemoteURLGitMissing(t *testing.T) {
	if _, err := gitx.New(errRunner{}).RemoteURL(context.Background(), dir); err == nil {
		t.Fatal("want error")
	}
}

func TestListFiles(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"},
		execx.Result{Stdout: []byte("a.bash\x00dir/b\x00a.bash\x00")})
	got, err := gitx.New(f).ListFiles(context.Background(), dir)
	if err != nil || len(got) != 2 || got[0] != "a.bash" || got[1] != "dir/b" {
		t.Fatalf("got %v, %v", got, err)
	}
	if f.Calls()[0].Dir != dir {
		t.Fatalf("ran in %q", f.Calls()[0].Dir)
	}
}

func TestListFilesGitFailure(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "ls-files"}, gitFail("fatal"))
	if _, err := gitx.New(f).ListFiles(context.Background(), dir); err == nil {
		t.Fatal("a failing git was not an error")
	}
}

func TestTrackedUnder(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "ls-files", "-z", "--", ".claude/ccy"},
		execx.Result{Stdout: []byte(".claude/ccy/.gitignore\x00.claude/ccy/a\nb\x00")})
	got, err := gitx.New(f).TrackedUnder(context.Background(), dir, ".claude/ccy")
	if err != nil || len(got) != 2 || got[0] != ".claude/ccy/.gitignore" || got[1] != ".claude/ccy/a\nb" {
		t.Fatalf("got %q, %v", got, err)
	}
	if f.Calls()[0].Dir != dir {
		t.Fatalf("ran in %q", f.Calls()[0].Dir)
	}
	f.On([]string{"git", "ls-files"}, execx.Result{})
	if got, err := gitx.New(f).TrackedUnder(context.Background(), dir, ".claude/ccy"); err != nil || got != nil {
		t.Fatalf("nothing tracked: got %q, %v", got, err)
	}
	f.On([]string{"git", "ls-files"}, execx.Result{Stderr: []byte("warning: odd\n")})
	if _, err := gitx.New(f).TrackedUnder(context.Background(), dir, ".claude/ccy"); err == nil {
		t.Fatal("a git that wrote to stderr was not an error")
	}
	f.On([]string{"git", "ls-files"}, gitFail("fatal: detected dubious ownership"))
	if _, err := gitx.New(f).TrackedUnder(context.Background(), dir, ".claude/ccy"); err == nil {
		t.Fatal("a failing git was not an error")
	}
}

func TestFileAtRef(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse", "--verify", "--quiet", "HEAD^{commit}"}, execx.Result{Stdout: []byte("abc\n")})
	f.On([]string{"git", "ls-tree", "--name-only", "HEAD", "--", "x.txt"}, execx.Result{Stdout: []byte("x.txt\n")})
	f.On([]string{"git", "show", "HEAD:x.txt"}, execx.Result{Stdout: []byte("body\n")})
	text, found, err := gitx.New(f).FileAtRef(context.Background(), dir, "HEAD", "x.txt")
	if err != nil || !found || text != "body\n" {
		t.Fatalf("got %q, %v, %v", text, found, err)
	}
}

func TestFileAtRefAbsentAtRef(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse"}, execx.Result{Stdout: []byte("abc\n")})
	f.On([]string{"git", "ls-tree"}, execx.Result{})
	_, found, err := gitx.New(f).FileAtRef(context.Background(), dir, "HEAD", "x.txt")
	if err != nil || found {
		t.Fatalf("got found=%v, %v", found, err)
	}
}

func TestFileAtRefBadRefIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse"}, gitFail(""))
	// A typo in the ref must not read as "nothing to compare with".
	if _, _, err := gitx.New(f).FileAtRef(context.Background(), dir, "HAED", "x.txt"); err == nil {
		t.Fatal("an unresolvable ref was not an error")
	}
}

// remotes are the https remotes a probed checkout's config names, which checkedRemote allows.
var remotes = [][3]string{{"local", "remote.origin.url", "https://example.com/r.git"}, {"local", "remote.up.url", "git@example.com:o/r.git"}}

// probed is a Fake that answers a program verb's config probe with a config naming only remotes.
func probed() *execx.Fake {
	f := &execx.Fake{}
	f.On(configList, listing(remotes...))
	return f
}

// last is the last command f ran: a program verb's own, after its probe.
func last(f *execx.Fake) execx.Cmd {
	calls := f.Calls()
	return calls[len(calls)-1]
}

type errRunner struct{}

func (errRunner) Run(context.Context, execx.Cmd) (execx.Result, error) {
	return execx.Result{}, errors.New("git: not installed")
}
