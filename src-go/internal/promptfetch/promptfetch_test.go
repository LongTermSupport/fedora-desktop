package promptfetch

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

var configGet = []string{"git", "config", "--list", "--show-scope", "-z", "--includes"}

// sshConfig is git's config listing with core.sshCommand set to command in scope.
func sshConfig(scope, command string) execx.Result {
	return execx.Result{Stdout: []byte(scope + "\x00core.sshcommand\n" + command + "\x00")}
}

var fetchArgv = []string{"git", "-c", "core.askPass=", "fetch", "--quiet", "--upload-pack=git-upload-pack"}

// notSet is what envValue gives for a variable the command does not set.
const notSet = "<not set>"

// world is a fake machine: the environment the command sees and the runner it calls.
type world struct {
	env  map[string]string
	fake *execx.Fake
}

func newWorld(env map[string]string) *world {
	w := &world{env: env, fake: &execx.Fake{}}
	w.fake.On(configGet, execx.Result{})
	w.fake.On(fetchArgv, execx.Result{})
	return w
}

func (w *world) run(t *testing.T, args []string) (term.ExitCode, string) {
	t.Helper()
	var errOut bytes.Buffer
	app := App{
		Dir:    "/work/repo",
		Getenv: func(k string) string { return w.env[k] },
		Runner: w.fake,
		Stderr: &errOut,
	}
	return app.Run(context.Background(), args), errOut.String()
}

func (w *world) fetch(t *testing.T) execx.Cmd {
	t.Helper()
	for _, c := range w.fake.Calls() {
		if slices.Equal(append([]string{c.Name}, c.Args...), fetchArgv) {
			return c
		}
	}
	t.Fatalf("no fetch run; calls: %v", w.fake.Calls())
	return execx.Cmd{}
}

// realSSH is the ssh command the fetch's ssh gate runs for a trusted remote: core.sshCommand
// (command scope, GIT_CONFIG_*) after its last "; exec ".
func realSSH(t *testing.T, c execx.Cmd) string {
	t.Helper()
	keys := map[string]string{}
	for _, kv := range c.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			keys[k] = v
		}
	}
	for k, v := range keys {
		if n, ok := strings.CutPrefix(k, "GIT_CONFIG_KEY_"); ok && v == "core.sshCommand" {
			gate := keys["GIT_CONFIG_VALUE_"+n]
			_, ssh, found := strings.Cut(gate, "; exec ")
			if !found || !strings.Contains(gate, "not a trusted remote") {
				t.Fatalf("core.sshCommand %q is not the trusted-remote gate", gate)
			}
			return ssh
		}
	}
	t.Fatalf("no core.sshCommand in %q", c.Env)
	return ""
}

func envValue(c execx.Cmd, key string) string {
	for _, kv := range c.Env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			return v
		}
	}
	return notSet
}

// F1: the fetch is git fetch --quiet in the checkout, with no askpass program and stdin from
// /dev/null (a nil Stdin), so nothing can be typed into it.
func TestFetchRunsInTheCheckoutWithNothingToReadFrom(t *testing.T) {
	w := newWorld(nil)
	if code, errOut := w.run(t, nil); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	c := w.fetch(t)
	if c.Dir != "/work/repo" || c.Stdin != nil {
		t.Fatalf("dir %q stdin %v", c.Dir, c.Stdin)
	}
}

// F2: no prompt of any kind: no terminal prompt, no askpass window, no ssh passphrase or
// host-key question.
func TestFetchCanAskForNothing(t *testing.T) {
	w := newWorld(nil)
	if code, errOut := w.run(t, nil); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	c := w.fetch(t)
	for key, want := range map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"SSH_ASKPASS_REQUIRE": "never",
	} {
		if got := envValue(c, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, name := range []string{"GIT_ASKPASS", "SSH_ASKPASS"} {
		if !slices.Contains(c.Unset, name) {
			t.Errorf("%s not unset: %v", name, c.Unset)
		}
	}
}

// F3: BatchMode is added to the ssh command git would have used, never in its place: the
// GIT_SSH_COMMAND of the environment, else the repository's core.sshCommand (a per-account
// key), else GIT_SSH as one quoted word, else ssh.
func TestBatchModeIsAddedToTheSshCommandGitWouldUse(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		config string
		want   string
	}{
		{"environment", map[string]string{"GIT_SSH_COMMAND": "ssh -i ~/.ssh/k", "GIT_SSH": "/x"}, "ssh -p 22", "ssh -i ~/.ssh/k -o BatchMode=yes"},
		{"repository config", nil, "ssh -F /dev/null -i /home/u/.ssh/github_work -o IdentitiesOnly=yes", "ssh -F /dev/null -i /home/u/.ssh/github_work -o IdentitiesOnly=yes -o BatchMode=yes"},
		{"GIT_SSH program", map[string]string{"GIT_SSH": "/opt/my ssh"}, "", "'/opt/my ssh' -o BatchMode=yes"},
		{"plain ssh", nil, "", "ssh -o BatchMode=yes"},
	}
	for _, c := range cases {
		w := newWorld(c.env)
		if c.config != "" {
			w.fake.On(configGet, sshConfig("local", c.config))
		}
		if code, errOut := w.run(t, nil); code != term.ExitOK {
			t.Fatalf("%s: exit %d, stderr %q", c.name, code, errOut)
		}
		if got := realSSH(t, w.fetch(t)); got != c.want {
			t.Errorf("%s: ssh %q, want %q", c.name, got, c.want)
		}
	}
}

// F4: a core.sshCommand lookup that fails other than "not set" (exit 1) is an error, and
// nothing is fetched with a guessed ssh command.
func TestConfigLookupFailureFetchesNothing(t *testing.T) {
	w := newWorld(nil)
	w.fake.On(configGet, execx.Result{ExitCode: 128, Stderr: []byte("fatal: bad config\n")})
	code, errOut := w.run(t, nil)
	if code != term.ExitFailure || !strings.HasPrefix(errOut, "git-prompt-fetch: ") {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
	if w.fake.Called("git -c") {
		t.Fatal("fetched after a failed lookup")
	}
	w = newWorld(nil)
	w.fake.OnFunc(configGet, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, errors.New("no git") })
	if code, errOut := w.run(t, nil); code != term.ExitFailure || errOut == "" {
		t.Fatalf("git not startable: exit %d stderr %q", code, errOut)
	}
}

// F7: the checkout's own config is the container's to write when a container mounts it, so a
// repository core.sshCommand of any shape but the per-account one, or a key there that names a
// program, is exit 1 and nothing is fetched.
func TestARepositoryProgramFetchesNothing(t *testing.T) {
	for name, listing := range map[string]execx.Result{
		"proxy command": sshConfig("local", "ssh -o ProxyCommand=evil"),
		"not ssh":       sshConfig("worktree", "sh -c evil"),
		"helper":        {Stdout: []byte("local\x00credential.helper\nevil\x00")},
	} {
		w := newWorld(nil)
		w.fake.On(configGet, listing)
		code, errOut := w.run(t, nil)
		if code != term.ExitFailure || !strings.HasPrefix(errOut, "git-prompt-fetch: ") {
			t.Errorf("%s: exit %d stderr %q", name, code, errOut)
		}
		if w.fake.Called("git -c") {
			t.Errorf("%s: fetched", name)
		}
	}
	w := newWorld(nil)
	w.fake.On(configGet, sshConfig("global", "ssh -o ProxyCommand=corkscrew"))
	if code, errOut := w.run(t, nil); code != term.ExitOK {
		t.Fatalf("the host's own ssh command refused: exit %d stderr %q", code, errOut)
	}
}

// F5: a fetch that fails is exit 1 with git's words on stderr.
func TestFailedFetchIsExitOne(t *testing.T) {
	w := newWorld(nil)
	w.fake.On(fetchArgv, execx.Result{ExitCode: 128, Stderr: []byte("Permission denied (publickey).\n")})
	code, errOut := w.run(t, nil)
	if code != term.ExitFailure || !strings.Contains(errOut, "Permission denied") {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
}

// F6: the command takes no arguments.
func TestArgumentsAreAUsageError(t *testing.T) {
	w := newWorld(nil)
	if code, errOut := w.run(t, []string{"origin"}); code != term.ExitUsage || errOut == "" {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("ran %v", w.fake.Calls())
	}
}

// F6: asking for help prints the usage on stdout and exits 0, and nothing runs.
func TestHelpRunsNothing(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}} {
		w := newWorld(nil)
		var out, errOut bytes.Buffer
		app := App{Dir: "/work/repo", Getenv: func(string) string { return "" }, Runner: w.fake, Stdout: &out, Stderr: &errOut}
		if code := app.Run(context.Background(), args); code != term.ExitOK ||
			!strings.HasPrefix(out.String(), "usage: git-prompt-fetch\n") || errOut.Len() != 0 || len(w.fake.Calls()) != 0 {
			t.Errorf("%q: exit %d stdout %q stderr %q ran %v", args, code, out.String(), errOut.String(), w.fake.Calls())
		}
	}
}

// deadlineRunner records whether the context of each command it runs has a deadline.
type deadlineRunner struct {
	execx.Runner
	bounded []bool
}

func (d *deadlineRunner) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	_, ok := ctx.Deadline()
	d.bounded = append(d.bounded, ok)
	return d.Runner.Run(ctx, c)
}

// F8: the whole run is bounded by FetchBound, so a remote that never answers cannot leave a
// fetch running into the next one bash-git-prompt starts.
func TestTheFetchIsBounded(t *testing.T) {
	w := newWorld(nil)
	d := &deadlineRunner{Runner: w.fake}
	var errOut bytes.Buffer
	app := App{Dir: "/work/repo", Getenv: func(string) string { return "" }, Runner: d, Stderr: &errOut}
	if code := app.Run(context.Background(), nil); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if len(d.bounded) == 0 || slices.Contains(d.bounded, false) {
		t.Fatalf("bounded runs %v, want every command under a deadline", d.bounded)
	}
	if FetchBound <= 0 || FetchBound >= 5*time.Minute {
		t.Fatalf("FetchBound %v: it must end before bash-git-prompt's next fetch (five minutes)", FetchBound)
	}
}
