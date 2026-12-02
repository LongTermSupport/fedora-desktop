package gitx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// recorder is an ssh stand-in that writes its arguments to a file and fails, so the test sees
// whether the gate let git reach it.
func recorder(t *testing.T) (ssh, log string) {
	t.Helper()
	d := t.TempDir()
	log = filepath.Join(d, "ssh.log")
	script := filepath.Join(d, "fake-ssh")
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script, log
}

func realRepo(t *testing.T, config ...[2]string) repo {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	work := t.TempDir()
	p := upstreamPair{g: New(execx.OS{})}
	p.git(t, work, "init", "--quiet")
	for _, kv := range config {
		p.git(t, work, "config", "--local", kv[0], kv[1])
	}
	r, err := within(work)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustTrust(t *testing.T, lines ...string) trustedRemotes {
	t.Helper()
	set, err := parseTrusted(strings.Join(lines, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// G1-G4, on real git: the ssh gate judges the host, port and path git really asks ssh for, after
// every rewrite the checkout's own config makes, so a URL the checkout swaps in (or rewrites to)
// never reaches the host's ssh keys; a trusted one, or one under a trusted prefix, does.
func TestRealGitSSHGate(t *testing.T) {
	set := mustTrust(t, "git@example.com:o/r.git", "ssh://git@example.com:2222/srv/r.git", "git@example.com:team/")
	cases := []struct {
		name    string
		config  [][2]string
		url     string
		reached bool
	}{
		{"trusted scp", nil, "git@example.com:o/r.git", true},
		{"trusted ssh url with port", nil, "ssh://git@example.com:2222/srv/r.git", true},
		{"under a trusted prefix", nil, "git@example.com:team/x.git", true},
		{"another repository", nil, "git@example.com:o/private.git", false},
		{"same path on another port", nil, "ssh://git@example.com/srv/r.git", false},
		{"another user", nil, "other@example.com:o/r.git", false},
		{"dot-dot under a prefix", nil, "git@example.com:team/../o/private.git", false},
		{"rewritten by the checkout", [][2]string{{"url.git@example.com:o/private.git.insteadOf", "git@example.com:o/r.git"}}, "git@example.com:o/r.git", false},
	}
	for _, tc := range cases {
		ssh, log := recorder(t)
		r := realRepo(t, tc.config...)
		c := command(r, trust{ssh: ssh, remotes: set}, "ls-remote", uploadPackArg, tc.url)
		res, err := execx.OS{}.Run(context.Background(), c)
		if err == nil {
			t.Fatalf("%s: ls-remote succeeded against a failing ssh", tc.name)
		}
		_, statErr := os.Stat(log)
		if reached := statErr == nil; reached != tc.reached {
			t.Errorf("%s: ssh reached %v, want %v; git said %s", tc.name, reached, tc.reached, res.Stderr)
		}
		if !tc.reached && !strings.Contains(string(res.Stderr), "not a trusted remote") {
			t.Errorf("%s: refusal does not say why: %s", tc.name, res.Stderr)
		}
	}
}

// G5, on real git: the host's helpers answer only for a trusted https URL; the checkout's own
// helper is never asked, for any URL.
func TestRealGitCredentialScope(t *testing.T) {
	host := `!f() { echo username=host; echo password=host; }; f`
	r := realRepo(t, [2]string{"credential.helper", `!f() { echo username=checkout; echo password=checkout; }; f`})
	set := mustTrust(t, "https://example.com/o/r.git")
	for url, want := range map[string]string{
		"https://example.com/o/r.git":       "username=host",
		"https://example.com/o/private.git": "",
		"https://example.com/o/r.git/../x":  "",
	} {
		c := command(r, trust{ssh: plainSSH, remotes: set, helpers: scopedHelpers([][2]string{{"credential.helper", host}}, set)}, "credential", "fill")
		c.Stdin = strings.NewReader("url=" + url + "\n\n")
		c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0")
		res, err := execx.OS{}.Run(context.Background(), c)
		got := string(res.Stdout)
		if strings.Contains(got, "checkout") {
			t.Fatalf("%s: the checkout's helper answered: %s", url, got)
		}
		if want == "" {
			if err == nil {
				t.Errorf("%s: credentials given: %s", url, got)
			}
			continue
		}
		if err != nil || !strings.Contains(got, want) {
			t.Errorf("%s: got %q, %v, want %s", url, got, err, want)
		}
	}
}

// G6, on real git: with no list on the host, this repository's own remote over ssh is trusted
// on github.com and on a per-account alias (run.bash's checkout gate runs before any play), and
// nothing else is.
func TestRealGitBuiltinTrust(t *testing.T) {
	set, err := loadTrusted(filepath.Join(t.TempDir(), "absent"))
	if err != nil {
		t.Fatal(err)
	}
	for url, want := range map[string]bool{
		"git@github.com:LongTermSupport/fedora-desktop.git":       true,
		"git@github.com-work:LongTermSupport/fedora-desktop.git":  true,
		"ssh://git@github.com/LongTermSupport/fedora-desktop":     true,
		"git@github.com-work:LongTermSupport/private.git":         false,
		"git@evil.example.com:LongTermSupport/fedora-desktop.git": false,
	} {
		ssh, log := recorder(t)
		c := command(realRepo(t), trust{ssh: ssh, remotes: set}, "ls-remote", uploadPackArg, url)
		if _, err := (execx.OS{}).Run(context.Background(), c); err == nil {
			t.Fatalf("%s: ls-remote succeeded against a failing ssh", url)
		}
		if _, statErr := os.Stat(log); (statErr == nil) != want {
			t.Errorf("%s: ssh reached %v, want %v", url, statErr == nil, want)
		}
	}
}
