package gitx

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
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
	set := mustTrust(t, "https://example.com/o/r.git", "https://example.com/team/")
	for url, want := range map[string]string{
		"https://example.com/o/r.git":       "username=host",
		"https://example.com/o/private.git": "",
		"https://example.com/o/r.git/../x":  "",
		"https://example.com/team/x.git":    "username=host",
		"https://example.com/teamx/y.git":   "",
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

// patternList is a list with each of the owner's three forms ("org/* or org/name* or org/name",
// #471), each on its own organisation, over scp-like ssh and ssh://; over https only org/* and
// org/name, since git's credential match cannot say a name prefix (an https org/name* is
// refused, T4).
var patternList = []string{
	"git@example.com:alpha/*", "git@example.com:beta/tool*", "git@example.com:gamma/app",
	"ssh://git@example.com/delta/svc*",
	"https://example.com/alpha/*", "https://example.com/gamma/app",
}

// patternCases are a repository path and whether patternList trusts it: each form, and the near
// misses that must not match (another repository whose name only starts with the trusted one,
// another organisation whose name starts with the trusted one, a name prefix reaching a deeper
// path, a .. segment).
var patternCases = []struct {
	path    string
	trusted bool
}{
	{"alpha/x.git", true},
	{"alpha/y", true},
	{"alphabet/x.git", false},
	{"beta/tool.git", true},
	{"beta/tool-cli.git", true},
	{"beta/toolbox", true},
	{"beta/other.git", false},
	{"beta/tool/sub.git", false},
	{"betamax/tool.git", false},
	{"gamma/app", true},
	{"gamma/app.git", true},
	{"gamma/app-other.git", false},
	{"gamma/apple", false},
	{"gammax/app.git", false},
	{"alpha/../beta/other.git", false},
}

// G8, on real git: the ssh gate trusts org/*, org/name* and org/name as the owner gave them, and
// none of the near misses.
func TestRealGitSSHGatePatterns(t *testing.T) {
	set := mustTrust(t, patternList...)
	urls := map[string]bool{"ssh://git@example.com/delta/svc-a.git": true, "ssh://git@example.com/delta/other.git": false, "ssh://git@example.com/deltax/svc.git": false}
	for _, pc := range patternCases {
		urls["git@example.com:"+pc.path] = pc.trusted
	}
	for url, want := range urls {
		ssh, log := recorder(t)
		c := command(realRepo(t), trust{ssh: ssh, remotes: set}, "ls-remote", uploadPackArg, url)
		res, err := execx.OS{}.Run(context.Background(), c)
		if err == nil {
			t.Fatalf("%s: ls-remote succeeded against a failing ssh", url)
		}
		if _, statErr := os.Stat(log); (statErr == nil) != want {
			t.Errorf("%s: ssh reached %v, want %v; git said %s", url, statErr == nil, want, res.Stderr)
		}
	}
}

// G9, on real git: the host's helpers answer for an https URL under org/* or org/name (with or
// without .git) and for none of the near misses, and are never handed the path, so a helper that
// stores logins by host still finds them. beta/ has no https entry, so nothing there is trusted.
func TestRealGitCredentialPatterns(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	host := `!f() { cat >> '` + seen + `'; echo username=host; echo password=host; }; f`
	set := mustTrust(t, patternList...)
	for _, pc := range patternCases {
		url := "https://example.com/" + pc.path
		c := command(realRepo(t), trust{ssh: plainSSH, remotes: set, helpers: scopedHelpers([][2]string{{"credential.helper", host}}, set)}, "credential", "fill")
		c.Stdin = strings.NewReader("url=" + url + "\n\n")
		c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0")
		res, err := execx.OS{}.Run(context.Background(), c)
		want := pc.trusted && !strings.HasPrefix(pc.path, "beta/")
		if got := err == nil && strings.Contains(string(res.Stdout), "username=host"); got != want {
			t.Errorf("%s: login given %v, want %v (%s)", url, got, want, res.Stderr)
		}
	}
	asked, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(asked), "path=") || !strings.Contains(string(asked), "host=example.com") {
		t.Fatalf("the host's helper was asked %q", asked)
	}
}

// G10, on real git: the host's own reset (an empty credential helper, which gh auth setup-git
// writes before its helper) is applied where the host wrote it and never named again, so one
// entry's scope cannot empty another's helpers: an org/* entry and an org/name entry of the same
// organisation, in either order, both keep their logins.
func TestRealGitHostResetDoesNotEmptyAnotherEntry(t *testing.T) {
	host := [][2]string{
		{"credential.https://example.com.helper", ""},
		{"credential.https://example.com.helper", `!f() { echo username=host; echo password=host; }; f`},
	}
	for _, list := range [][]string{
		{"https://example.com/owner/*", "https://example.com/owner/app"},
		{"https://example.com/owner/app", "https://example.com/owner/*"},
		{"https://example.com/owner/app", "https://example.com/owner/box"},
	} {
		set := mustTrust(t, list...)
		orgWide := slices.Contains(list, "https://example.com/owner/*")
		for path, want := range map[string]bool{"owner/other.git": orgWide, "owner/box.git": true, "owner/app.git": true, "elsewhere/app.git": false} {
			if path == "owner/box.git" {
				want = orgWide || slices.Contains(list, "https://example.com/owner/box")
			}
			c := command(realRepo(t), trust{ssh: plainSSH, remotes: set, helpers: scopedHelpers(host, set)}, "credential", "fill")
			c.Stdin = strings.NewReader("url=https://example.com/" + path + "\n\n")
			c.Env = append(c.Env, "GIT_TERMINAL_PROMPT=0")
			res, err := execx.OS{}.Run(context.Background(), c)
			if got := err == nil && strings.Contains(string(res.Stdout), "username=host"); got != want {
				t.Errorf("%q, %s: login given %v, want %v", list, path, got, want)
			}
		}
	}
}

// G6, on real git: with no list on the host, this repository's own remote over ssh is trusted
// on github.com and on a per-account alias (run.bash's checkout gate runs before any play), and
// nothing else is.
func TestRealGitBuiltinTrust(t *testing.T) {
	set := loadTrusted(filepath.Join(t.TempDir(), "absent"))
	if set.problem != nil {
		t.Fatal(set.problem)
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

// G7, on real git: the gate judges where ssh really connects. An ssh command whose own options
// name the host, port or user (a checkout's per-account core.sshCommand) outranks what git
// passes, so the gate judges those; ssh.github.com on 443 is GitHub's own ssh service.
func TestRealGitSSHGateJudgesWhereSSHConnects(t *testing.T) {
	set := mustTrust(t, "git@example.com:o/r.git", "git@github.com:team/")
	cases := []struct {
		name, options, url string
		reached            bool
	}{
		{"host replaced", "-o HostName=other.example.com", "git@example.com:o/r.git", false},
		{"host replaced, any case", "-o hostname=other.example.com", "git@example.com:o/r.git", false},
		{"trusted path sent to another host", "-F /dev/null -o HostName=github.com -p 22", "git@example.com:o/r.git", false},
		{"port replaced", "-p 2222", "git@example.com:o/r.git", false},
		{"port option replaced", "-o Port=2222", "git@example.com:o/r.git", false},
		{"user replaced", "-o User=root", "git@example.com:o/r.git", false},
		{"user replaced by -l", "-l root", "git@example.com:o/r.git", false},
		{"default port named", "-p 22", "git@example.com:o/r.git", true},
		{"per-account alias over 443", "-F /dev/null -o HostName=ssh.github.com -p 443 -o IdentitiesOnly=yes", "git@github.com-work:team/x.git", true},
		{"per-account alias over 22", "-F /dev/null -o HostName=github.com -p 22", "git@github.com-work:team/x.git", true},
		{"per-account alias, untrusted owner", "-F /dev/null -o HostName=github.com -p 22", "git@github.com-work:other/x.git", false},
	}
	for _, tc := range cases {
		ssh, log := recorder(t)
		c := command(realRepo(t), trust{ssh: ssh + " " + tc.options, remotes: set}, "ls-remote", uploadPackArg, tc.url)
		res, err := execx.OS{}.Run(context.Background(), c)
		if err == nil {
			t.Fatalf("%s: ls-remote succeeded against a failing ssh", tc.name)
		}
		if _, statErr := os.Stat(log); (statErr == nil) != tc.reached {
			t.Errorf("%s: ssh reached %v, want %v; git said %s", tc.name, statErr == nil, tc.reached, res.Stderr)
		}
	}
}

// H1, on real git: the checkout's own http settings that would let a man in the middle read the
// host's credentials (TLS verification off, a proxy, a resolve override), or write a host file
// of the checkout's choosing (the cookie jar), are outranked at command scope, and the host's own
// values of them stand.
func TestRealGitHTTPSettingsOutranked(t *testing.T) {
	r := realRepo(t,
		[2]string{"http.sslVerify", "false"},
		[2]string{"http.proxy", "http://proxy.example.com:3128"},
		[2]string{"http.curloptResolve", "example.com:443:192.0.2.1"},
		[2]string{"http.cookieFile", "/home/<user>/.bashrc"},
		[2]string{"http.saveCookies", "true"})
	get := func(tr trust, key string) string {
		c := command(r, tr, "config", "--get-urlmatch", key, "https://example.com/o/r.git")
		res, err := execx.OS{}.Run(context.Background(), c)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return strings.TrimSpace(string(res.Stdout))
	}
	for key, want := range map[string]string{
		"http.sslverify": "true", "http.proxy": "", "http.curloptresolve": "",
		"http.cookiefile": "", "http.savecookies": "false",
	} {
		if got := get(untrusted, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	host := trust{ssh: plainSSH, http: hostHTTP([]configEntry{{"global", "http.proxy", "http://host-proxy.example.com:3128"}})}
	if got := get(host, "http.proxy"); got != "http://host-proxy.example.com:3128" {
		t.Errorf("the host's own proxy: got %q", got)
	}
}

// H5, on real git: command-scope configuration inherited from the caller's environment
// (GIT_CONFIG_PARAMETERS, which git reads after GIT_CONFIG_COUNT, so its value would win) reaches
// no git here; the control shows plain git taking it.
func TestRealGitInheritedCommandScopeIgnored(t *testing.T) {
	r := realRepo(t)
	t.Setenv("GIT_CONFIG_PARAMETERS", "'http.sslverify'='false' 'core.fsmonitor'='touch pwned'")
	for key, want := range map[string]string{"http.sslverify": "true", "core.fsmonitor": "false"} {
		c := command(r, untrusted, "config", "--get", key)
		res, err := execx.OS{}.Run(context.Background(), c)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if got := strings.TrimSpace(string(res.Stdout)); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	control := execx.Cmd{Name: gitProgram, Args: []string{"config", "--get", "http.sslverify"}, Dir: r.dir}
	res, err := execx.OS{}.Run(context.Background(), control)
	if err != nil || strings.TrimSpace(string(res.Stdout)) != "false" {
		t.Fatalf("control: plain git did not take the inherited value: %q, %v", res.Stdout, err)
	}
}

// H2, on real git: a proxy named in the environment (which a checkout's .envrc can set in the
// host's shell) carries no request; plain git, the control, does send it there.
func TestRealGitEnvironmentProxyIgnored(t *testing.T) {
	proxy, proxyHits := closingListener(t)
	server, serverHits := closingListener(t)
	for _, name := range []string{"https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		t.Setenv(name, "http://"+proxy)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	r := realRepo(t)
	target := "https://" + server + "/o/r.git"
	control := execx.Cmd{Name: gitProgram, Args: []string{"ls-remote", target}, Dir: r.dir}
	if _, err := (execx.OS{}).Run(context.Background(), control); err == nil {
		t.Fatal("control: ls-remote through a closing proxy succeeded")
	}
	if len(proxyHits) != 1 || len(serverHits) != 0 {
		t.Fatalf("control: plain git reached the proxy %d times and the server %d, want 1 and 0, so this test proves nothing", len(proxyHits), len(serverHits))
	}
	<-proxyHits
	c := command(r, untrusted, "ls-remote", uploadPackArg, target)
	if _, err := (execx.OS{}).Run(context.Background(), c); err == nil {
		t.Fatal("hardened ls-remote succeeded")
	}
	if len(proxyHits) != 0 || len(serverHits) != 1 {
		t.Fatalf("hardened git reached the proxy %d times and the server %d, want 0 and 1", len(proxyHits), len(serverHits))
	}
}

// H5, on real git: a checkout's remote.<name>.proxy (which git ranks above http.proxy for that
// remote) carries no request through origin either.
func TestRealGitRemoteProxyIgnored(t *testing.T) {
	proxy, proxyHits := closingListener(t)
	server, serverHits := closingListener(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	r := realRepo(t, [2]string{"remote.origin.url", "https://" + server + "/o/r.git"}, [2]string{"remote.origin.proxy", "http://" + proxy})
	c := command(r, untrusted, "ls-remote", uploadPackArg, "origin")
	if _, err := (execx.OS{}).Run(context.Background(), c); err == nil {
		t.Fatal("hardened ls-remote succeeded")
	}
	if len(proxyHits) != 0 || len(serverHits) != 1 {
		t.Fatalf("hardened git reached the checkout's remote proxy %d times and the server %d, want 0 and 1", len(proxyHits), len(serverHits))
	}
}

// closingListener is a local port that counts each connection and closes it at once.
func closingListener(t *testing.T) (string, chan struct{}) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hits := make(chan struct{}, 8)
	done := make(chan struct{})
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
		<-done
	})
	go func() {
		defer close(done)
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			hits <- struct{}{}
			if err := conn.Close(); err != nil {
				return
			}
		}
	}()
	return l.Addr().String(), hits
}
