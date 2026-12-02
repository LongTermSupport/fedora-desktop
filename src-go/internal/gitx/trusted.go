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
//     the request (scheme, host and whole path segments); any other https remote is fetched
//     with no credentials.
//   - ssh: core.sshCommand is a shell gate (sshGate) that reads the host, port and remote
//     command git passes ssh and runs the real ssh only for git-upload-pack of a trusted path;
//     anything else is refused before ssh starts. GIT_SSH_COMMAND and GIT_SSH are removed from
//     git's environment (either would replace the gate) and GIT_SSH_VARIANT fixes the argument
//     form the gate reads.

// TrustedRemotesFile is the host's list of remotes its logins may reach, one URL per line:
// https://host/path, ssh://[user@]host[:port]/path or [user@]host:path; a URL ending in / is a
// prefix (every repository under it); blank lines and lines starting with # are ignored. A
// missing file is an empty list.
const TrustedRemotesFile = "/etc/git-trusted-remotes"

// sshRemote is one trusted ssh remote as git passes it to ssh: the port (only when the URL names
// one), the [user@]host argument and the path git-upload-pack is given; prefix admits every path
// that starts with path, and hostPrefix every host that starts with host (builtinSSH only).
type sshRemote struct {
	port, host, path   string
	prefix, hostPrefix bool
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
// remotes.
type trustedRemotes struct {
	https []string
	ssh   []sshRemote
}

// errTrusted is a trusted-remotes list the host cannot use; errors.Is matches every such refusal.
var errTrusted = errors.New("the host's trusted remotes list")

// loadTrusted is the list at file (TrustedRemotesFile when file is ""), with builtinTrusted.
func loadTrusted(file string) (trustedRemotes, error) {
	if file == "" {
		file = TrustedRemotesFile
	}
	data, err := os.ReadFile(filepath.Clean(file))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = nil
	case err != nil:
		return trustedRemotes{}, fmt.Errorf("%w %s: %w", errTrusted, file, err)
	}
	set, err := parseTrusted(string(data))
	if err != nil {
		return trustedRemotes{}, fmt.Errorf("%s: %w", file, err)
	}
	set.ssh = append(set.ssh, builtinSSH...)
	return set, nil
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
		s.https = append(s.https, url)
		return nil
	}
	r, err := parseSSHRemote(url)
	if err != nil {
		return err
	}
	s.ssh = append(s.ssh, r)
	return nil
}

// parseSSHRemote is an ssh:// or scp-like URL as git hands it to ssh.
func parseSSHRemote(url string) (sshRemote, error) {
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
	r.prefix = strings.HasSuffix(r.path, "/")
	return r, nil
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
// the gate's last word, exec realSSH, takes them all. Port, host and command are matched each on
// its own, so no pattern spans two of them.
func sshGate(realSSH string, set trustedRemotes) string {
	var checks strings.Builder
	for _, r := range set.ssh {
		host := shellword.Quote(r.host)
		if r.hostPrefix {
			host += "*"
		}
		cmd := shellword.Quote(uploadPackWord(r.path, r.prefix))
		if r.prefix {
			cmd += "*"
		}
		checks.WriteString(`[ "$p" = ` + shellword.Quote(r.port) + ` ] && case "$h" in ` + host + `) case "$c" in ` + cmd + `) return 0;; esac;; esac; `)
	}
	return `gitx_ssh_gate() { p= h= c=; while [ "$#" -gt 0 ]; do if [ "$1" = -p ]; then p=$2; shift 2 || return 1; continue; fi; h=$c; c=$1; shift; done; ` +
		`case "$c" in *..*) return 1;; esac; ` + checks.String() + `return 1; }; ` +
		`gitx_ssh_gate "$@" || { printf 'git: ssh to %s for %s refused: not a trusted remote of this host (` + TrustedRemotesFile +
		`, written from git_trusted_remotes by play-git-configure-and-tools.yml)\n' "$h" "$c" >&2; exit 1; }; exec ` + realSSH
}

// scopedHelpers are the host's credential helpers (hostHelpers, in order) named again for each
// trusted https URL: a helper of no URL under that URL's key, one scoped to a URL under the more
// specific of the two when one contains the other, and none otherwise.
func scopedHelpers(host [][2]string, set trustedRemotes) [][2]string {
	var out [][2]string
	for _, u := range set.https {
		for _, h := range host {
			scope := helperScope(h[0])
			switch {
			case scope == "" || urlWithin(u, scope):
				out = append(out, [2]string{"credential." + u + ".helper", h[1]})
			case urlWithin(scope, u):
				out = append(out, h)
			}
		}
	}
	return out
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
