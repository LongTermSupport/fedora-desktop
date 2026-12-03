package gitx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/shellword"
)

// The host's logins (its ssh keys and agent, its credential helpers) reach only a remote the host
// itself names, never one a checkout's config chooses (Plan 00266 review 5, owner question 3):
// a container that mounts a checkout writes its remote URLs and URL rewrites, and a git the host
// runs there with the host's logins would copy any repository those logins can read into the
// checkout. The host's own list is TrustedRemotesFile, which play-git-configure-and-tools.yml
// writes root-owned from git_trusted_remotes; nothing a container mounts can write it.
//
// The list is not checked against the config before git runs (the container can change the
// config between that read and git's own): git itself is made to ask the list, at the moment it
// reaches the remote, with the URL it really reaches after every rewrite.
//
//   - https: the credential helpers are reset in the command scope and the host's own named
//     again only under credential.<trusted URL>.helper, which git matches against the URL of
//     the request (scheme, host and whole path segments), each behind a gate that judges the
//     request's host and path against the entry (credentialGate: org/name* is a name prefix,
//     which git's URL match cannot say); any other https remote is fetched with no credentials.
//   - ssh: core.sshCommand is a shell gate (sshGate) that reads the host, port and remote
//     command git passes ssh and runs the real ssh only for git-upload-pack of a trusted path;
//     anything else is refused before ssh starts. GIT_SSH_COMMAND and GIT_SSH are removed from
//     git's environment (either would replace the gate) and GIT_SSH_VARIANT fixes the argument
//     form the gate reads.

// TrustedRemotesFile is the host's list of remotes its logins may reach, one URL per line:
// https://host/path, ssh://[user@]host[:port]/path or [user@]host:path, the path in one of the
// forms listedPath reads (org/*, org/name*, org/name; org/, which a list the play wrote before
// it wrote org/* holds, is org/*, so a host keeps its logins until the play runs); blank lines and lines
// starting with # are ignored. A missing file is an empty list.
const TrustedRemotesFile = "/etc/git-trusted-remotes"

// A listed path is one of the owner's three forms (#471, "org/* or org/name* or org/name"):
//
//   - dirPath: org/* (or the older org/), every repository under org/, at any depth;
//   - namePath: org/name*, every repository in org/ whose name starts with name, at that depth
//     only (org/name/sub is not one);
//   - exactPath: org/name, that repository, with or without .git (org/name-other is not it).
const (
	exactPath = iota
	dirPath
	namePath
)

var errTrustedStar = errors.New("has a * that is not org/* or org/name* (one *, at the end, after a name or a /)")

// listedPath is path's form and base: for dirPath the path up to and with its last /, for
// namePath the path without the *, for exactPath the path itself.
func listedPath(path string) (string, int, error) {
	star := strings.Count(path, "*")
	switch {
	case star == 0 && strings.HasSuffix(path, "/"):
		return path, dirPath, nil
	case star == 0:
		return path, exactPath, nil
	case star > 1 || !strings.HasSuffix(path, "*"):
		return "", 0, errTrustedStar
	}
	base := strings.TrimSuffix(path, "*")
	dir := strings.TrimLeft(base, "/")
	if !strings.Contains(strings.TrimSuffix(dir, "/"), "/") && !strings.HasSuffix(dir, "/") || strings.Trim(dir, "/") == "" {
		return "", 0, errTrustedStar
	}
	if strings.HasSuffix(base, "/") {
		return base, dirPath, nil
	}
	return base, namePath, nil
}

// exactVariants are an exact path with and without .git: git names a repository either way.
func exactVariants(path string) []string {
	if trimmed, ok := strings.CutSuffix(path, ".git"); ok {
		return []string{path, trimmed}
	}
	return []string{path, path + ".git"}
}

// sshRemote is one trusted ssh remote as git passes it to ssh: the port (only when the URL names
// one), the [user@]host argument and the path git-upload-pack is given; prefix admits every path
// that starts with path, name every path in path's directory whose name starts with path's last
// segment, and hostPrefix every host that starts with host (builtinSSH only).
type sshRemote struct {
	port, host, path         string
	prefix, name, hostPrefix bool
}

// httpsRemote is one trusted https entry: the URLs its logins are scoped to
// (credential.<url>.helper), the host[:port] git names in a credential request, and the shell
// case on the request's path that admits it (credentialGate).
type httpsRemote struct {
	scopes    []string
	host      string
	pathCases string
}

// builtinSSH is this repository's own remote over ssh, trusted with no list: run.bash's checkout
// gate fetches it before any play has written the list. The host is github.com or one of the
// per-account aliases play-github-cli-multi.yml writes (github.com-<alias>). Over https the
// repository is public and needs no login.
var builtinSSH = func() []sshRemote {
	var out []sshRemote
	for _, repo := range []string{"LongTermSupport/fedora-desktop.git", "LongTermSupport/fedora-desktop"} {
		for _, path := range []string{repo, "/" + repo} {
			out = append(out,
				sshRemote{host: "git@github.com", path: path},
				sshRemote{host: "git@github.com-", hostPrefix: true, path: path})
		}
	}
	return out
}()

// trustedRemotes is the host's list, parsed: https URLs (prefixes keep their trailing /) and ssh
// remotes. problem is why the host's list is not in use (unreadable, or a line of the wrong form),
// nil when it is; missing is the list's path when there is none (the play has not written it), a
// state the gate keeps quiet about and a failed fetch names.
type trustedRemotes struct {
	https   []httpsRemote
	ssh     []sshRemote
	problem error
	missing string
}

// errTrusted is a trusted-remotes list the host cannot use; errors.Is matches every such refusal.
var errTrusted = errors.New("the host's trusted remotes list")

// loadTrusted is the list at file (TrustedRemotesFile when file is ""), with builtinSSH. A list
// that cannot be read or holds a line of the wrong form trusts nothing but builtinSSH, and says
// so (problem; gate refusals and noted name it): failing every verb instead would also stop
// run.bash's checkout gate, the route by which the play writes the list again.
func loadTrusted(file string) trustedRemotes {
	if file == "" {
		file = TrustedRemotesFile
	}
	data, err := os.ReadFile(filepath.Clean(file))
	var set trustedRemotes
	switch {
	case errors.Is(err, fs.ErrNotExist):
		set.missing = file
	case err != nil:
		set.problem = fmt.Errorf("%w %s: %w", errTrusted, file, err)
	default:
		set, err = parseTrusted(string(data))
		if err != nil {
			set = trustedRemotes{problem: fmt.Errorf("%s: %w", file, err)}
		}
	}
	set.ssh = append(set.ssh, builtinSSH...)
	return set
}

// noted is err with, when the host's list is not in use or not there, why: a fetch that failed
// for want of a login says which list to repair or write.
func (s trustedRemotes) noted(err error) error {
	switch {
	case err == nil:
		return nil
	case s.problem != nil:
		return fmt.Errorf("%w (the host's logins reach only this repository's own remote: %w; play-git-configure-and-tools.yml writes the list from git_trusted_remotes)", err, s.problem)
	case s.missing != "":
		return fmt.Errorf("%w (there is no trusted remotes list at %s, so the host's logins reach only this repository's own remote; play-git-configure-and-tools.yml writes it)", err, s.missing)
	}
	return err
}

// parseTrusted reads a list's text; any line that is not an https or ssh remote is an error.
func parseTrusted(text string) (trustedRemotes, error) {
	var set trustedRemotes
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := set.add(line); err != nil {
			return trustedRemotes{}, fmt.Errorf("%w, line %d %q: %w", errTrusted, i+1, line, err)
		}
	}
	return set, nil
}

var (
	errTrustedShape = errors.New("not https://host/path, ssh://[user@]host[:port]/path or [user@]host:path")
	errTrustedChars = errors.New("holds a space, a control character or a backslash")
	errTrustedDots  = errors.New("has a .. path segment")
)

// add parses one URL into the set.
func (s *trustedRemotes) add(url string) error {
	if strings.ContainsFunc(url, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' }) {
		return errTrustedChars
	}
	if rest, ok := strings.CutPrefix(url, "https://"); ok {
		host, path, ok := strings.Cut(rest, "/")
		if !ok || !namedHost(host) || strings.HasPrefix(host, "[") {
			return errTrustedShape
		}
		if dotSegment(path) {
			return errTrustedDots
		}
		r, err := parseHTTPSRemote(host, path)
		if err != nil {
			return err
		}
		s.https = append(s.https, r)
		return nil
	}
	rs, err := parseSSHRemote(url)
	if err != nil {
		return err
	}
	s.ssh = append(s.ssh, rs...)
	return nil
}

// parseHTTPSRemote is https://host/path in one of the listed forms (listedPath).
func parseHTTPSRemote(host, path string) (httpsRemote, error) {
	base, kind, err := listedPath(path)
	if err != nil {
		return httpsRemote{}, err
	}
	root := "https://" + host + "/"
	r := httpsRemote{host: host}
	switch kind {
	case exactPath:
		variants := exactVariants(base)
		quoted := make([]string, len(variants))
		for i, v := range variants {
			r.scopes = append(r.scopes, root+v)
			quoted[i] = shellword.Quote(v)
		}
		r.pathCases = strings.Join(quoted, "|") + `) ;; `
	case dirPath:
		r.scopes = []string{root + base}
		r.pathCases = shellword.Quote(base) + `*) ;; `
	default:
		r.scopes = []string{root + base[:strings.LastIndexByte(base, '/')+1]}
		r.pathCases = shellword.Quote(base) + `*/*) return 0;; ` + shellword.Quote(base) + `*) ;; `
	}
	return r, nil
}

// parseSSHRemote is an ssh:// or scp-like URL as git hands it to ssh: one remote, or for an
// exact path two (with and without .git).
func parseSSHRemote(url string) ([]sshRemote, error) {
	r, err := parseSSHURL(url)
	if err != nil {
		return nil, err
	}
	base, kind, err := listedPath(r.path)
	if err != nil {
		return nil, err
	}
	r.path = base
	switch kind {
	case dirPath:
		r.prefix = true
	case namePath:
		r.name = true
	default:
		out := []sshRemote{}
		for _, p := range exactVariants(base) {
			v := r
			v.path = p
			out = append(out, v)
		}
		return out, nil
	}
	return []sshRemote{r}, nil
}

// parseSSHURL is an ssh:// or scp-like URL's port, [user@]host and path.
func parseSSHURL(url string) (sshRemote, error) {
	var r sshRemote
	if rest, ok := strings.CutPrefix(url, "ssh://"); ok {
		authority, path, ok := strings.Cut(rest, "/")
		if !ok {
			return r, errTrustedShape
		}
		r.host, r.path = authority, "/"+path
		if at := strings.LastIndexByte(authority, '@'); strings.LastIndexByte(authority, ':') > at {
			colon := strings.LastIndexByte(authority, ':')
			r.host, r.port = authority[:colon], authority[colon+1:]
			if !sshNumber.MatchString(r.port) {
				return r, errTrustedShape
			}
		}
		if strings.HasPrefix(r.path, "/~") {
			r.path = r.path[1:]
		}
	} else {
		if strings.Contains(url, "://") || strings.Contains(url, "::") {
			return r, errTrustedShape
		}
		colon := strings.IndexByte(url, ':')
		if colon <= 0 || strings.Contains(url[:colon], "/") {
			return r, errTrustedShape
		}
		r.host, r.path = url[:colon], url[colon+1:]
	}
	if !namedHost(r.host) || strings.Contains(r.host, "[") || strings.Trim(r.path, "/") == "" {
		return r, errTrustedShape
	}
	if dotSegment(r.path) {
		return r, errTrustedDots
	}
	r.host, r.port = canonicalSSH(r.host, r.port)
	return r, nil
}

// defaultSSHPort is ssh's own port; naming it is the same as naming none.
const defaultSSHPort = "22"

// GitHub serves the same ssh service on ssh.github.com port 443 (play-github-cli-multi.yml's
// github_ssh_over_443), so that endpoint is judged as github.com.
const (
	githubSSHHost    = "github.com"
	githubSSH443Host = "ssh.github.com"
	githubSSH443Port = "443"
)

// canonicalSSH is [user@]host and port as the gate compares them: the default port as none, and
// GitHub's 443 endpoint as github.com. The gate applies the same rule (sshGate).
func canonicalSSH(host, port string) (string, string) {
	if port == defaultSSHPort {
		port = ""
	}
	user, name := "", host
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		user, name = host[:at+1], host[at+1:]
	}
	if name == githubSSH443Host && port == githubSSH443Port {
		return user + githubSSHHost, ""
	}
	return host, port
}

// sshArgFlags are ssh's flags that take a value as the next word.
const sshArgFlags = "BbcDEeFIiJLlmOoPpQRSWw"

// sshTarget is what an ssh command's own options say about where it connects: a host name, port
// or user each set only when the options name one.
type sshTarget struct{ host, port, user string }

// sshOverrides reads command's own -p, -l and -o HostName, Port and User. ssh takes the first
// value given for each, and its own options come before the ones git appends, so these outrank
// the host, port and user git asks for.
func sshOverrides(command string) sshTarget {
	var d sshTarget
	first := func(p *string, v string) {
		if *p == "" {
			*p = v
		}
	}
	words := strings.Fields(command)
	for i := 1; i < len(words); i++ {
		w := words[i]
		if len(w) != 2 || w[0] != '-' || !strings.ContainsRune(sshArgFlags, rune(w[1])) || i+1 >= len(words) {
			if opt, ok := strings.CutPrefix(w, "-o"); ok && opt != "" {
				d.option(opt, first)
			}
			continue
		}
		i++
		switch w {
		case "-p":
			first(&d.port, words[i])
		case "-l":
			first(&d.user, words[i])
		case "-o":
			d.option(words[i], first)
		}
	}
	return d
}

// option records one -o name=value of the three sshOverrides reads.
func (d *sshTarget) option(opt string, first func(*string, string)) {
	name, v, ok := strings.Cut(opt, "=")
	if !ok {
		return
	}
	switch strings.ToLower(name) {
	case "hostname":
		first(&d.host, v)
	case "port":
		first(&d.port, v)
	case "user":
		first(&d.user, v)
	}
}

// gateTarget is the shell that turns the host and port git passed ($h, $p) into where realSSH
// really connects (sshOverrides), then into canonicalSSH's form.
func gateTarget(realSSH string) string {
	d := sshOverrides(realSSH)
	var b strings.Builder
	b.WriteString(`case "$h" in *@*) u=${h%@*}@ n=${h##*@};; *) u= n=$h;; esac; `)
	if d.user != "" {
		b.WriteString("u=" + shellword.Quote(d.user+"@") + "; ")
	}
	if d.host != "" {
		b.WriteString("n=" + shellword.Quote(d.host) + "; ")
	}
	if d.port != "" {
		b.WriteString("p=" + shellword.Quote(d.port) + "; ")
	}
	b.WriteString(`if [ "$p" = ` + defaultSSHPort + ` ]; then p=; fi; `)
	b.WriteString(`if [ "$n" = ` + githubSSH443Host + ` ] && [ "$p" = ` + githubSSH443Port + ` ]; then n=` + githubSSHHost + ` p=; fi; `)
	b.WriteString(`h=$u$n; `)
	return b.String()
}

// dotSegment is whether path has a segment that is "..".
func dotSegment(path string) bool {
	return slices.Contains(strings.Split(path, "/"), "..")
}

// uploadPackWord is the remote command git asks ssh to run for path: git-upload-pack with the
// path in single quotes, as git quotes it; open leaves the closing quote off (a prefix).
func uploadPackWord(path string, open bool) string {
	w := "git-upload-pack '" + strings.ReplaceAll(path, "'", `'\''`)
	if open {
		return w
	}
	return w + "'"
}

// sshGate is the core.sshCommand that runs realSSH only for a remote in set. git runs it as
// sh -c '<gate> "$@"' with ssh's arguments ([-o option]... [-p port] [-4|-6] host command), so
// the gate's last word, exec realSSH, takes them all. The host and port judged are where realSSH
// really connects (gateTarget). Port, host and command are matched each on its own, so no
// pattern spans two of them.
func sshGate(realSSH string, set trustedRemotes) string {
	var checks strings.Builder
	for _, r := range set.ssh {
		host := shellword.Quote(r.host)
		if r.hostPrefix {
			host += "*"
		}
		open := r.prefix || r.name
		cmd := shellword.Quote(uploadPackWord(r.path, open))
		cases := cmd + `) return 0;; `
		switch {
		case r.name:
			cases = cmd + `*/*) ;; ` + cmd + `*) return 0;; `
		case r.prefix:
			cases = cmd + `*) return 0;; `
		}
		checks.WriteString(`[ "$p" = ` + shellword.Quote(r.port) + ` ] && case "$h" in ` + host + `) case "$c" in ` + cases + `esac;; esac; `)
	}
	why := "not a trusted remote of this host (" + TrustedRemotesFile + ", written from git_trusted_remotes by play-git-configure-and-tools.yml)"
	if set.problem != nil {
		why = "the host's list is not in use, so only this repository's own remote is trusted: " + set.problem.Error()
	}
	return `gitx_ssh_gate() { p= h= c=; while [ "$#" -gt 0 ]; do if [ "$1" = -p ]; then p=$2; shift 2 || return 1; continue; fi; h=$c; c=$1; shift; done; ` +
		gateTarget(realSSH) + `case "$c" in *..*) return 1;; esac; ` + checks.String() + `return 1; }; ` +
		`gitx_ssh_gate "$@" || { printf 'git: ssh to %s for %s refused: %s\n' "$h" "$c" ` + shellword.Quote(why) + ` >&2; exit 1; }; exec ` + realSSH
}

// scopedHelpers are the host's credential helpers (hostHelpers, in order) named again for each
// trusted https entry's URLs: a helper of no URL under that URL's key, one scoped to a URL under
// the more specific of the two when one contains the other, and none otherwise. Each is wrapped
// in the entry's credentialGate, and git is told to name the request's path (useHttpPath), which
// the gate judges and keeps from the host's helper. The host's resets (an empty helper) are
// applied here, to the helpers before them for that URL, and never named again: named under an
// entry's URL, one would empty the helpers of every other entry that URL covers.
func scopedHelpers(host [][2]string, set trustedRemotes) [][2]string {
	var out [][2]string
	for _, r := range set.https {
		for _, u := range r.scopes {
			var named [][2]string
			for _, h := range host {
				scope := helperScope(h[0])
				key := ""
				switch {
				case scope == "" || urlWithin(u, scope):
					key = "credential." + u + ".helper"
				case urlWithin(scope, u):
					key = h[0]
				default:
					continue
				}
				if h[1] == "" {
					named = nil
					continue
				}
				named = append(named, [2]string{key, credentialGate(r, h[1])})
			}
			out = append(out, named...)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return append([][2]string{{"credential.useHttpPath", "true"}}, out...)
}

// credentialGate is helper (a credential.helper value) run only for a request of r's host whose
// path r admits, and handed the request without its path, as the host's helper would have seen it
// with useHttpPath off. An empty helper is the reset, kept as it is. Any other request gets no
// answer from it, so git asks the next helper or, with none, gives no login.
func credentialGate(r httpsRemote, helper string) string {
	if helper == "" {
		return ""
	}
	cmd := helper[1:]
	switch {
	case helper[0] == '!':
	case filepath.IsAbs(helper):
		cmd = helper
	default:
		cmd = "git credential-" + helper
	}
	return `!gitx_cred() { r=$(cat); h=$(printf '%s\n' "$r" | grep '^host='); q=$(printf '%s\n' "$r" | grep '^path='); h=${h#host=}; q=${q#path=}; ` +
		`case "$q" in *..*) return 0;; esac; [ "$h" = ` + shellword.Quote(r.host) + ` ] || return 0; ` +
		`case "$q" in ` + r.pathCases + `*) return 0;; esac; ` +
		`printf '%s\n' "$r" | grep -v '^path=' | { ` + cmd + ` "$@"; }; }; gitx_cred`
}

// helperScope is the URL of a credential.<url>.helper key, "" for credential.helper.
func helperScope(key string) string {
	rest := key[len("credential."):]
	return strings.TrimSuffix(rest[:len(rest)-len("helper")], ".")
}

// urlWithin is whether url is scope or under it, at a whole path segment.
func urlWithin(url, scope string) bool {
	rest, ok := strings.CutPrefix(url, scope)
	return ok && (rest == "" || strings.HasSuffix(scope, "/") || strings.HasPrefix(rest, "/"))
}
