package gitx_test

import (
	"context"
	"errors"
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
	// Each helper runs behind the entry's gate (its real command last); the reset stays empty.
	want := [][2]string{
		{"credential.helper", ""},
		{"credential.useHttpPath", "true"},
		{"credential.https://github.com/o/r.git.helper", "{ git credential-cache "},
		{"credential.https://github.com/o/r.git.helper", ""},
		{"credential.https://github.com/o/r.git.helper", "{ gh auth git-credential "},
		{"credential.https://github.com/o/r.helper", "{ git credential-cache "},
		{"credential.https://github.com/o/r.helper", ""},
		{"credential.https://github.com/o/r.helper", "{ gh auth git-credential "},
		{"credential.https://github.com/team/.helper", "{ git credential-cache "},
		{"credential.https://github.com/team/.helper", ""},
		{"credential.https://github.com/team/.helper", "{ gh auth git-credential "},
	}
	got := helperPairs(t, last(f))
	if len(got) != len(want) {
		t.Fatalf("credential pairs\n got %q\nwant %q", got, want)
	}
	for i, w := range want {
		if got[i][0] != w[0] || (w[1] == "") != (got[i][1] == "") || !strings.Contains(got[i][1], w[1]) {
			t.Errorf("pair %d: got %q, want %q", i, got[i], w)
		}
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

// T4: a trusted list that names anything but an https or ssh remote is not used, and is said to
// be: the host's logins reach only this repository's own remote (no list entry, no helper), the
// gate's refusal names the bad line, and a failed fetch says the list is why. A verb that reaches
// no remote (the prompt's status) does not read the list at all, so a bad list locks nothing
// out: not the prompt, and not run.bash's checkout gate, the route that writes the list again.
func TestBadTrustedListTrustsOnlyTheBuiltin(t *testing.T) {
	for _, bad := range []string{
		"http://example.com/r.git", "file:///srv/r.git", "/srv/r.git", "./r", "ext::sh -c x",
		"https://example.com/a/../b.git", "git@example.com:a/../b", "https://", "git@example.com:",
		"https://example.com/a b.git", "ssh://[::1]/r.git",
		"https://example.com/a*/b", "git@example.com:a/*b", "https://example.com/a/**", "git@example.com:*",
		"ssh://git@example.com/a/b*c", "https://example.com/*",
	} {
		list := trustFile(t, "https://example.com/r.git", "git@example.com:o/r.git", bad)
		f := probed()
		f.On([]string{"git"}, execx.Result{})
		if _, err := gitx.NewTrusting(f, list).Dirty(context.Background(), dir); err != nil {
			t.Errorf("%q: status refused over a bad list: %v", bad, err)
		}
		f = &execx.Fake{}
		f.OnError([]string{"git"}, &execx.ExitError{Code: 128, Stderr: "fatal: could not read Username"})
		f.On(configList, listing(append(remotes, [3]string{"global", "credential.helper", "store"})...))
		err := gitx.NewTrusting(f, list).FetchUpstream(context.Background(), dir)
		if err == nil || !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), "only this repository's own remote") {
			t.Errorf("%q: a failed fetch does not name the bad list: %v", bad, err)
		}
		c := last(f)
		if pairs := helperPairs(t, c); len(pairs) != 1 {
			t.Errorf("%q: helpers named over a bad list: %q", bad, pairs)
		}
		ssh := hardenedPairs(t, c)["core.sshCommand"]
		if strings.Count(ssh, "return 0") != strings.Count(ssh, "fedora-desktop") || !strings.Contains(ssh, "line 3") {
			t.Errorf("%q: gate %q", bad, ssh)
		}
	}
}

// T5: with no list on the host, a failed fetch says so and names the play that writes it, so a
// private remote that lost its login is not a silent failure; a fetch that works says nothing.
func TestMissingTrustedListIsNamedOnFailure(t *testing.T) {
	list := filepath.Join(t.TempDir(), "absent")
	f := &execx.Fake{}
	f.OnError([]string{"git"}, &execx.ExitError{Code: 128, Stderr: "fatal: could not read Username"})
	f.On(configList, listing(remotes...))
	err := gitx.NewTrusting(f, list).FetchUpstream(context.Background(), dir)
	if err == nil || !strings.Contains(err.Error(), list) || !strings.Contains(err.Error(), "play-git-configure-and-tools.yml") {
		t.Errorf("a failed fetch does not name the missing list: %v", err)
	}
	f = probed()
	f.On([]string{"git"}, execx.Result{})
	if err := gitx.NewTrusting(f, list).FetchUpstream(context.Background(), dir); err != nil {
		t.Errorf("a working fetch failed over a missing list: %v", err)
	}
}

// T6: the prompt's background fetch hands no checkout the host's https logins (the owner's
// answer to Q14, #471: a container can rewrite a checkout's https settings between the check and
// git reading them), only the reset; ssh still runs through the gate with the host's keys. A
// failed fetch of a checkout with an https remote says the login was skipped, why, and that an
// ssh remote works. The other fetches still name the helpers for a trusted https remote (T1).
func TestUnattendedFetchGivesHTTPSNoLogin(t *testing.T) {
	list := trustFile(t, "https://example.com/r.git", "git@example.com:o/r.git")
	config := listing(append(remotes, [3]string{"global", "credential.helper", "store"})...)
	f := &execx.Fake{}
	f.On([]string{"git"}, execx.Result{})
	f.On(configList, config)
	if err := gitx.NewTrusting(f, list).FetchUnattended(context.Background(), dir, "ssh -o BatchMode=yes"); err != nil {
		t.Fatal(err)
	}
	if pairs := helperPairs(t, last(f)); !slices.Equal(pairs, [][2]string{{"credential.helper", ""}}) {
		t.Fatalf("the unattended fetch named %q", pairs)
	}
	if ssh := hardenedPairs(t, last(f))["core.sshCommand"]; !strings.Contains(ssh, `'\''o/r.git'\'''`) {
		t.Fatalf("the trusted ssh remote is not in the gate: %q", ssh)
	}
	f = &execx.Fake{}
	f.OnError([]string{"git"}, &execx.ExitError{Code: 128, Stderr: "fatal: could not read Username"})
	f.On(configList, config)
	err := gitx.NewTrusting(f, list).FetchUnattended(context.Background(), dir, "ssh -o BatchMode=yes")
	for _, want := range []string{"could not read Username", "https://example.com/r.git", "no login", "rewrite", "ssh remote"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the failure does not say %q: %v", want, err)
		}
	}
	f = &execx.Fake{}
	f.OnError([]string{"git"}, &execx.ExitError{Code: 128, Stderr: "fatal: Permission denied"})
	f.On(configList, listing([3]string{"local", "remote.up.url", "git@example.com:o/r.git"}))
	if err := gitx.NewTrusting(f, list).FetchUnattended(context.Background(), dir, "ssh"); err == nil || strings.Contains(err.Error(), "no login") {
		t.Errorf("an ssh-only checkout's failure names the https skip: %v", err)
	}
}

// H3: a checkout's own http setting that command scope cannot outrank (one scoped to a URL, or
// its own CA) refuses every verb that reaches a remote; the plain keys hardening outranks do not.
func TestCheckoutHTTPSettingRefusesTheFetch(t *testing.T) {
	for key, refused := range map[string]bool{
		"http.https://example.com/.sslverify":       true,
		"http.https://example.com.proxy":            true,
		"http.https://*.example.com.curloptresolve": true,
		"http.sslcainfo":                            true,
		"http.sslcapath":                            true,
		"http.https://example.com.cookiefile":       true,
		"http.https://example.com.savecookies":      true,
		"http.cookiefile":                           false,
		"http.savecookies":                          false,
		"remote.up.proxy":                           true,
		"remote.origin.proxy":                       true,
		"http.sslverify":                            false,
		"http.proxy":                                false,
		"http.postbuffer":                           false,
		"http.https://example.com.extraheader":      false,
	} {
		f := &execx.Fake{}
		f.On([]string{"git"}, execx.Result{})
		f.On(configList, listing(append(remotes, [3]string{"local", key, "x"})...))
		err := gitx.New(f).FetchUpstream(context.Background(), dir)
		if refused != (err != nil) {
			t.Errorf("%s: got %v, want refused %v", key, err, refused)
		}
		if refused && !errors.Is(err, gitx.ErrRemoteTransport) {
			t.Errorf("%s: %v is not ErrRemoteTransport", key, err)
		}
	}
}

// H4: the variables that turn TLS verification off, replace the CA or log the exchange are
// removed from every git's environment.
func TestHTTPEnvironmentRemoved(t *testing.T) {
	f := probed()
	f.On([]string{"git"}, execx.Result{})
	if err := gitx.New(f).FetchUpstream(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"GIT_SSL_NO_VERIFY", "GIT_SSL_CAINFO", "GIT_SSL_CAPATH", "GIT_CURL_VERBOSE", "GIT_TRACE_CURL"} {
		if !slices.Contains(last(f).Unset, name) {
			t.Errorf("%s not unset", name)
		}
	}
}
