package gitx_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
)

var configList = []string{"git", "config", "--list", "--show-scope", "-z", "--includes"}

// listing is git config --list --show-scope -z: scope NUL key LF value NUL, per entry.
func listing(entries ...[3]string) execx.Result {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e[0] + "\x00" + e[1] + "\n" + e[2] + "\x00")
	}
	return execx.Result{Stdout: []byte(b.String())}
}

// hardenedPairs is the command-scope configuration a git ran under, from its GIT_CONFIG_*
// environment.
func hardenedPairs(t *testing.T, c execx.Cmd) map[string]string {
	t.Helper()
	env := map[string]string{}
	for _, kv := range c.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	n, err := strconv.Atoi(env["GIT_CONFIG_COUNT"])
	if err != nil {
		t.Fatalf("%s ran with no GIT_CONFIG_COUNT: env %q", c.Line(), c.Env)
	}
	pairs := map[string]string{}
	for i := range n {
		k, ok := env["GIT_CONFIG_KEY_"+strconv.Itoa(i)]
		if !ok {
			t.Fatalf("%s: GIT_CONFIG_COUNT=%d but no key %d", c.Line(), n, i)
		}
		pairs[k] = env["GIT_CONFIG_VALUE_"+strconv.Itoa(i)]
	}
	return pairs
}

// Every git the package starts outranks the repository's own config for each key that names a
// program the host would run (Plan 00266 Phase A, "Git in a mounted checkout").
func TestEveryGitRunsHardened(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{Stdout: []byte("true\n")})
	f.On(configList, listing(remotes...))
	ctx := context.Background()
	g := gitx.New(f)
	calls := []func() error{
		func() error { _, err := g.ProjectHere(ctx, dir); return err },
		func() error { _, err := g.TopLevel(ctx, dir); return err },
		func() error { _, err := g.ListFiles(ctx, dir); return err },
		func() error { _, err := g.Dirty(ctx, dir); return err },
		func() error { return g.CommitAll(ctx, dir, "m") },
		func() error { return g.FetchAll(ctx, dir) },
		func() error { return g.FetchUpstream(ctx, dir) },
		func() error { return g.FetchUnattended(ctx, dir, "ssh -o BatchMode=yes") },
	}
	for _, call := range calls {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{
		"core.fsmonitor": "false", "core.hooksPath": "/dev/null", "core.pager": "cat", "core.editor": "false", "sequence.editor": "false", "core.askPass": "",
		"core.alternateRefsCommand": "true", "credential.helper": "",
		"gpg.program": "false", "gpg.openpgp.program": "false", "gpg.x509.program": "false", "gpg.ssh.program": "false",
		"gpg.ssh.defaultKeyCommand": "false", "commit.gpgSign": "false", "tag.gpgSign": "false", "tag.forceSignAnnotated": "false",
		"push.gpgSign": "false", "log.showSignature": "false", "merge.verifySignatures": "false",
		"protocol.allow": "never", "protocol.git.allow": "never", "protocol.ext.allow": "never",
		"protocol.file.allow": "never", "protocol.http.allow": "never", "protocol.https.allow": "always", "protocol.ssh.allow": "always",
		"remote.origin.uploadpack": "git-upload-pack", "remote.origin.receivepack": "git-receive-pack",
		"submodule.recurse": "false", "fetch.recurseSubmodules": "false", "status.submoduleSummary": "false",
		"gc.auto": "0", "maintenance.auto": "false",
	}
	for _, c := range f.Calls() {
		got := hardenedPairs(t, c)
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s: %s=%q, want %q", c.Line(), k, got[k], v)
			}
		}
		if got["core.worktree"] != dir || got["core.bare"] != "false" {
			t.Errorf("%s: core.worktree %q core.bare %q, want %s and false", c.Line(), got["core.worktree"], got["core.bare"], dir)
		}
		envHolds(t, c, "GIT_DIR="+dir+"/.git/.", "GIT_COMMON_DIR="+dir+"/.git/.", "GIT_WORK_TREE="+dir,
			"GIT_PAGER=cat", "GIT_EDITOR=false", "GIT_SEQUENCE_EDITOR=false")
	}
}

// envHolds reports each of want missing from c's environment.
func envHolds(t *testing.T, c execx.Cmd, want ...string) {
	t.Helper()
	for _, e := range want {
		if !slices.Contains(c.Env, e) {
			t.Errorf("%s: no %s in env %q", c.Line(), e, c.Env)
		}
	}
}

// The repository's credential helpers, URL-scoped ones included, are emptied by a reset in the
// command scope, and only the host's own (system and global) are named again after it, in
// order, for the host's trusted remotes: the protection is in git's own command line, not in a
// read made before it.
func TestCredentialHelpersAreTheHostsOnly(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, listing(
		[3]string{"system", "credential.helper", "cache"},
		[3]string{"global", "credential.https://github.com.helper", ""},
		[3]string{"global", "credential.https://github.com.helper", "!gh auth git-credential"},
		[3]string{"global", "user.name", "u"},
	))
	if err := gitx.NewTrusting(f, trustFile(t, "https://github.com/o/r.git")).FetchUpstream(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	var keys []string
	env := last(f).Env
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "GIT_CONFIG_KEY_") {
			keys = append(keys, v)
		}
	}
	reset := slices.Index(keys, "credential.helper")
	tail := keys[reset:]
	scoped := "credential.https://github.com/o/r.git.helper"
	bare := "credential.https://github.com/o/r.helper"
	want := []string{"credential.helper", "credential.useHttpPath", scoped, scoped, scoped, bare, bare, bare}
	if reset < 0 || !slices.Equal(tail, want) {
		t.Fatalf("command-scope keys %q, want the reset then the host's three helpers last, for the trusted remote", keys)
	}
	pairs := hardenedPairs(t, last(f))
	if !strings.HasSuffix(pairs[scoped], "{ gh auth git-credential \"$@\"; }; }; gitx_cred") {
		t.Fatalf("the host's helper was not named again: %q", pairs)
	}
	run := &execx.Fake{}
	run.On([]string{"git"}, execx.Result{Stdout: []byte("/srv/proj\n")})
	if _, err := gitx.New(run).TopLevel(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if got := hardenedPairs(t, run.Calls()[0]); got["credential.helper"] != "" {
		t.Fatalf("a run with no read first: credential.helper=%q, want the reset", got["credential.helper"])
	}
}

// Every verb that reaches a remote names upload-pack on its own command line, which outranks
// remote.<name>.uploadpack for a remote of any name.
func TestRemoteVerbsNameUploadPack(t *testing.T) {
	ctx := context.Background()
	f := probed()
	f.On([]string{"git"}, execx.Result{Stdout: []byte(strings.Repeat("1", 40) + "\trefs/heads/F44\n")})
	f.On(configList, listing(remotes...))
	g := gitx.New(f)
	calls := []func() error{
		func() error { return g.FetchAll(ctx, dir) },
		func() error { return g.Unshallow(ctx, dir) },
		func() error { return g.FetchUpstream(ctx, dir) },
		func() error { return g.FetchUnattended(ctx, dir, "ssh") },
		func() error { return g.Clone(ctx, "https://example.com/r", "/srv/r") },
		func() error { _, err := g.RemoteBranchTip(ctx, "https://example.com/r", "F44"); return err },
		func() error { _, err := g.RemoteBranchExists(ctx, dir, "up", "F44"); return err },
	}
	for _, call := range calls {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range f.Calls() {
		if slices.Equal(append([]string{c.Name}, c.Args...), configList) {
			continue
		}
		if !slices.Contains(c.Args, "--upload-pack=git-upload-pack") {
			t.Errorf("%s names no upload-pack of its own", c.Line())
		}
	}
}

// A verb that can start a program by a name git cannot be told to ignore (a filter, a diff or
// merge driver, a credential helper, another remote's upload-pack) first asks git which keys
// the repository's own config holds, and refuses one that names such a program.
func TestProgramVerbsRefuseARepositoryProgram(t *testing.T) {
	ctx := context.Background()
	verbs := map[string]func(*gitx.Git) error{
		"status":    func(g *gitx.Git) error { _, err := g.Dirty(ctx, dir); return err },
		"changed":   func(g *gitx.Git) error { _, err := g.ChangedPaths(ctx, dir); return err },
		"add":       func(g *gitx.Git) error { return g.CommitAll(ctx, dir, "m") },
		"fetch":     func(g *gitx.Git) error { return g.FetchAll(ctx, dir) },
		"upstream":  func(g *gitx.Git) error { return g.FetchUpstream(ctx, dir) },
		"prompt":    func(g *gitx.Git) error { return g.FetchUnattended(ctx, dir, "ssh") },
		"merge":     func(g *gitx.Git) error { return g.FastForwardToOriginHead(ctx, dir) },
		"unshallow": func(g *gitx.Git) error { return g.Unshallow(ctx, dir) },
	}
	keys := []string{
		"filter.lfs.clean", "filter.X.smudge", "filter.x.process", "diff.x.textconv", "diff.x.command",
		"diff.external", "merge.x.driver", "credential.helper", "credential.https://h.example.com.helper",
		"remote.up.uploadpack", "remote.up.receivepack", "core.gitproxy", "core.alternaterefscommand",
	}
	for verb, run := range verbs {
		for _, key := range keys {
			for _, scope := range []string{"local", "worktree"} {
				f := &execx.Fake{}
				f.On([]string{"git"}, execx.Result{})
				f.On(configList, listing([3]string{scope, key, "evil"}))
				err := run(gitx.New(f))
				if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), dir) {
					t.Errorf("%s with %s %s: err %v, want a refusal naming the key and the checkout", verb, scope, key, err)
				}
				if n := len(f.Calls()); n != 1 {
					t.Errorf("%s with %s %s: %d git runs, want only the config probe", verb, scope, key, n)
				}
			}
		}
		f := &execx.Fake{}
		f.On([]string{"git"}, execx.Result{})
		host := [][3]string{
			{"global", "credential.helper", "!gh auth git-credential"},
			{"system", "filter.lfs.clean", "git-lfs clean -- %f"},
			{"command", "diff.x.textconv", "cat"},
		}
		f.On(configList, listing(append(host, remotes...)...))
		if err := run(gitx.New(f)); err != nil {
			t.Errorf("%s: the host's own config refused: %v", verb, err)
		}
	}
}

// A probe that cannot run, or whose answer cannot be read, refuses: unread is never clean.
func TestProgramProbeFailsClosed(t *testing.T) {
	ctx := context.Background()
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, gitFail("fatal: bad config line 1"))
	if _, err := gitx.New(f).Dirty(ctx, dir); err == nil {
		t.Fatal("a failed probe let status run")
	}
	f = &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, execx.Result{Stdout: []byte("local\x00no-newline-key\x00")})
	if _, err := gitx.New(f).Dirty(ctx, dir); err == nil || len(f.Calls()) != 1 {
		t.Fatalf("an unreadable probe: err %v, %d runs", err, len(f.Calls()))
	}
	if _, err := gitx.New(errRunner{}).Dirty(ctx, dir); err == nil {
		t.Fatal("git missing let status pass")
	}
}

// The repository's own core.sshCommand is used by a fetch only when it is the per-account shape
// play-github-cli-multi.yml writes (ssh, a key, a host and port, no other option); otherwise
// the fetch is refused. The host's own (global, system) value is used as it is.
func TestFetchSSHCommand(t *testing.T) {
	ctx := context.Background()
	perAccount := "ssh -F /dev/null -o HostName=ssh.github.com -p 443 -i /home/u/.ssh/github_work -o IdentitiesOnly=yes -o AddKeysToAgent=yes"
	cases := []struct {
		name    string
		entries [][3]string
		want    string // "" is not set: SSHCommand reports none, and a fetch runs plain ssh
		refused bool
	}{
		{"none", nil, "", false},
		{"global", [][3]string{{"global", "core.sshcommand", "ssh -i ~/.ssh/k -o ProxyJump=bastion"}}, "ssh -i ~/.ssh/k -o ProxyJump=bastion", false},
		{"per-account", [][3]string{{"local", "core.sshcommand", perAccount}}, perAccount, false},
		{"local beats global", [][3]string{{"global", "core.sshcommand", "ssh -v"}, {"local", "core.sshcommand", "ssh -p 22"}}, "ssh -p 22", false},
		{"command scope skipped", [][3]string{{"local", "core.sshcommand", "ssh -p 22"}, {"command", "core.sshcommand", "ssh"}}, "ssh -p 22", false},
		{"proxy", [][3]string{{"local", "core.sshcommand", "ssh -o ProxyCommand=evil"}}, "", true},
		{"config file", [][3]string{{"local", "core.sshcommand", "ssh -F .git/ssh_config"}}, "", true},
		{"not ssh", [][3]string{{"local", "core.sshcommand", "sh -c evil"}}, "", true},
		{"quoted", [][3]string{{"worktree", "core.sshcommand", "ssh -i 'a b'"}}, "", true},
		{"host shape", [][3]string{{"local", "core.sshcommand", "ssh -o HostName=a;b"}}, "", true},
		{"dangling", [][3]string{{"local", "core.sshcommand", "ssh -p"}}, "", true},
		{"option as key", [][3]string{{"local", "core.sshcommand", "ssh -i -oProxyCommand=evil"}}, "", true},
	}
	for _, tc := range cases {
		f := &execx.Fake{}
		f.On([]string{"git"}, execx.Result{})
		f.On(configList, listing(append(tc.entries, remotes...)...))
		got, set, err := gitx.New(f).SSHCommand(ctx, dir)
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), "core.sshCommand") {
				t.Errorf("%s: got %q, %v, want a refusal", tc.name, got, err)
			}
			if fetchErr := gitx.New(f).FetchAll(ctx, dir); fetchErr == nil {
				t.Errorf("%s: FetchAll ran", tc.name)
			}
			continue
		}
		if err != nil || got != tc.want || set != (tc.want != "") {
			t.Errorf("%s: got %q, %v, %v, want %q", tc.name, got, set, err, tc.want)
		}
		if err := gitx.New(f).FetchAll(ctx, dir); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		fetch := f.Calls()[len(f.Calls())-1]
		wantFetch := tc.want
		if wantFetch == "" {
			wantFetch = "ssh"
		}
		if fetch.Args[0] != "fetch" || !strings.HasSuffix(hardenedPairs(t, fetch)["core.sshCommand"], "; exec "+wantFetch) {
			t.Errorf("%s: %s ran with core.sshCommand %q, want the gate over %q", tc.name, fetch.Line(), hardenedPairs(t, fetch)["core.sshCommand"], wantFetch)
		}
	}
}

// A failed probe is an error carrying git's refusal, never "not set".
func TestSSHCommandRefusals(t *testing.T) {
	if _, _, err := gitx.New(errRunner{}).SSHCommand(context.Background(), dir); err == nil {
		t.Fatal("git missing read as not set")
	}
	f := &execx.Fake{}
	f.On(configList, gitFail("fatal: bad config"))
	var exitErr *execx.ExitError
	if _, _, err := gitx.New(f).SSHCommand(context.Background(), dir); !errors.As(err, &exitErr) {
		t.Fatalf("bad config: %v", err)
	}
}
