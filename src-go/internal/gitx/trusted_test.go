package gitx_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
)

// trustFile writes a trusted-remotes list and is its path.
func trustFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trusted-remotes")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// helperPairs is the command-scope credential.* keys and values of c, in order.
func helperPairs(t *testing.T, c execx.Cmd) [][2]string {
	t.Helper()
	env := map[string]string{}
	var order []string
	for _, kv := range c.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
			if strings.HasPrefix(k, "GIT_CONFIG_KEY_") {
				order = append(order, strings.TrimPrefix(k, "GIT_CONFIG_KEY_"))
			}
		}
	}
	var out [][2]string
	for _, n := range order {
		if key := env["GIT_CONFIG_KEY_"+n]; strings.HasPrefix(key, "credential.") {
			out = append(out, [2]string{key, env["GIT_CONFIG_VALUE_"+n]})
		}
	}
	return out
}

// T1: the host's credential helpers are named only for the https remotes the host's trusted list
// names, so git asks them only when the URL it really reaches (after every rewrite the checkout
// configures) is one of those; a host helper scoped to a URL is kept only where the two meet.
func TestHostHelpersAreScopedToTrustedRemotes(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, listing(
		[3]string{"system", "credential.helper", "cache"},
		[3]string{"global", "credential.https://github.com.helper", ""},
		[3]string{"global", "credential.https://github.com.helper", "!gh auth git-credential"},
		[3]string{"global", "credential.https://other.example.com.helper", "store"},
		[3]string{"local", "remote.origin.url", "https://github.com/o/r.git"},
	))
	file := trustFile(t, "# the owner's", "https://github.com/o/r.git", "", "https://github.com/team/")
	if err := gitx.NewTrusting(f, file).FetchUpstream(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{
		{"credential.helper", ""},
		{"credential.https://github.com/o/r.git.helper", "cache"},
		{"credential.https://github.com/o/r.git.helper", ""},
		{"credential.https://github.com/o/r.git.helper", "!gh auth git-credential"},
		{"credential.https://github.com/team/.helper", "cache"},
		{"credential.https://github.com/team/.helper", ""},
		{"credential.https://github.com/team/.helper", "!gh auth git-credential"},
	}
	if got := helperPairs(t, last(f)); !slices.Equal(got, want) {
		t.Fatalf("credential pairs\n got %q\nwant %q", got, want)
	}
}

// T2: with no trusted https remote, no host helper is named at all: only the reset.
func TestNoTrustedRemoteNamesNoHelper(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, listing(
		[3]string{"global", "credential.helper", "store"},
		[3]string{"local", "remote.origin.url", "https://example.com/private.git"},
	))
	if err := gitx.NewTrusting(f, filepath.Join(t.TempDir(), "absent")).FetchUpstream(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range helperPairs(t, last(f)) {
		if p[1] != "" {
			t.Fatalf("a helper was named with no trusted remote: %q", helperPairs(t, last(f)))
		}
	}
}

// T3: the ssh git runs is the gate, ending in the real ssh command; GIT_SSH_COMMAND and GIT_SSH
// are removed from git's environment (each outranks or replaces the gate) and the variant is
// fixed to OpenSSH's argument form, which the gate reads.
func TestSSHRunsThroughTheGate(t *testing.T) {
	f := probed()
	f.On([]string{"git"}, execx.Result{})
	if err := gitx.NewTrusting(f, trustFile(t, "git@example.com:o/r.git")).FetchUnattended(context.Background(), dir, "ssh -o BatchMode=yes"); err != nil {
		t.Fatal(err)
	}
	c := last(f)
	ssh := hardenedPairs(t, c)["core.sshCommand"]
	if !strings.HasSuffix(ssh, "exec ssh -o BatchMode=yes") || !strings.Contains(ssh, "git-upload-pack") {
		t.Fatalf("core.sshCommand %q is not the gate over the real ssh", ssh)
	}
	for _, name := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		if !slices.Contains(c.Unset, name) {
			t.Errorf("%s not unset: %v", name, c.Unset)
		}
	}
	if !slices.Contains(c.Env, "GIT_SSH_VARIANT=ssh") {
		t.Errorf("env %q lacks GIT_SSH_VARIANT=ssh", c.Env)
	}
}

// T4: a trusted list that names anything but an https or ssh remote is an error, and no git
// reaches a remote: a list the host cannot read is not taken as "trust nothing" or "trust all".
func TestBadTrustedListRefusesTheFetch(t *testing.T) {
	for _, bad := range []string{
		"http://example.com/r.git", "file:///srv/r.git", "/srv/r.git", "./r", "ext::sh -c x",
		"https://example.com/a/../b.git", "git@example.com:a/../b", "https://", "git@example.com:",
		"https://example.com/a b.git", "ssh://[::1]/r.git",
	} {
		f := probed()
		f.On([]string{"git"}, execx.Result{})
		err := gitx.NewTrusting(f, trustFile(t, bad)).FetchUpstream(context.Background(), dir)
		if err == nil || !strings.Contains(err.Error(), "trusted") {
			t.Errorf("%q: got %v, want a refusal of the list", bad, err)
		}
		if slices.ContainsFunc(f.Calls(), func(c execx.Cmd) bool { return len(c.Args) > 0 && c.Args[0] == "fetch" }) {
			t.Errorf("%q: fetched after a bad list", bad)
		}
	}
}
