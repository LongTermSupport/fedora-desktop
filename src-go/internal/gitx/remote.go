package gitx

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A checkout's config names the remotes a fetch in it reaches (remote.<name>.url, a URL rewrite
// url.<base>.insteadOf, branch.<name>.remote), and a container that mounts the checkout writes
// that config. A local path or file:// URL there made the host's git copy another of the host's
// repositories into the checkout's objects, which the container reads (Plan 00266 review 5, B2).
// So every git that reaches a remote is built after checkedRemote, which refuses every remote it
// would reach that is not https or ssh, and git itself is told the same in the command scope
// (hardening: protocol.file.allow and protocol.http.allow never), which no read made first can
// race. A remote over https or ssh is fetched with the host's own credential helpers and ssh
// keys only when the host's trusted list names it (trusted.go), and an https request is verified
// and routed only as the host's own config says (hardening, mitmHTTPKey).

// ErrRemoteTransport is a remote the host's git will not reach; errors.Is matches every such
// refusal.
var ErrRemoteTransport = errors.New("not a remote the host's git reaches")

// remoteSchemes are the URL forms a host git reaches; an scp-like host:path is ssh as well.
var remoteSchemes = []string{"https://", "ssh://"}

// remoteTransportAllowed is whether url is https or ssh to a named host: never a local path,
// file://, a remote helper (<helper>::), another scheme, or a host that ssh would read as an
// option. Schemes are matched as git writes them, lower case.
func remoteTransportAllowed(url string) bool {
	for _, scheme := range remoteSchemes {
		if rest, ok := strings.CutPrefix(url, scheme); ok {
			if slash := strings.IndexByte(rest, '/'); slash >= 0 {
				rest = rest[:slash]
			}
			return namedHost(rest)
		}
	}
	if strings.Contains(url, "://") || strings.Contains(url, "::") {
		return false
	}
	colon := strings.IndexByte(url, ':')
	if colon <= 0 || strings.Contains(url[:colon], "/") {
		return false
	}
	return namedHost(url[:colon])
}

// namedHost is whether authority ([user@]host[:port]) names a host ssh will not read as an option.
func namedHost(authority string) bool {
	host := authority[strings.LastIndexByte(authority, '@')+1:]
	return host != "" && !strings.HasPrefix(host, "-")
}

// rewriteURL is url after git's url.<base>.insteadOf rewriting: the longest matching prefix, from
// any scope, is replaced by its base.
func rewriteURL(entries []configEntry, url string) string {
	best, base := "", ""
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.key, "url.")
		if !ok {
			continue
		}
		b, ok := strings.CutSuffix(rest, ".insteadof")
		if ok && strings.HasPrefix(url, e.value) && len(e.value) > len(best) {
			best, base = e.value, b
		}
	}
	if best == "" {
		return url
	}
	return base + strings.TrimPrefix(url, best)
}

// remoteURLs are the URLs of each remote the config names (remote.<name>.url), by name.
func remoteURLs(entries []configEntry) map[string][]string {
	out := map[string][]string{}
	for _, e := range entries {
		if name, ok := subsection(e.key, "remote", "url"); ok {
			out[name] = append(out[name], e.value)
		}
	}
	return out
}

// subsection is the middle of a key section.<sub>.name, when key has that section and name.
func subsection(key, section, name string) (string, bool) {
	rest, ok := strings.CutPrefix(key, section+".")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(rest, "."+name)
}

// defaultTargets are what a git naming no remote may reach: every remote the config names, and
// every branch.<name>.remote (a remote's name or a URL of its own).
func defaultTargets(entries []configEntry) []string {
	var out []string
	for _, e := range entries {
		if name, ok := subsection(e.key, "remote", "url"); ok {
			out = append(out, name)
		}
		if _, ok := subsection(e.key, "branch", "remote"); ok {
			out = append(out, e.value)
		}
	}
	return out
}

// checkedRemote is checked, then a refusal of every remote a git at r reaching targets (remote
// names or URLs; none is the git's own choice, defaultTargets) would reach that is not https or
// ssh after the config's URL rewrites, and of a remote helper named by remote.<name>.vcs.
func (g *Git) checkedRemote(ctx context.Context, r repo, targets ...string) (trust, error) {
	t, err := g.checked(ctx, r)
	if err != nil {
		return trust{}, err
	}
	for _, e := range t.config {
		if slices.Contains(repositoryScopes, e.scope) && mitmHTTPKey(e.key) {
			return trust{}, fmt.Errorf("%w: in %s, %s (its %s config) changes how an https request carrying the host's login is verified or routed, which a container that mounts the checkout can write; unset it there (git config --%s --unset-all %s), or set it in the host's own config",
				ErrRemoteTransport, r.dir, e.key, e.scope, e.scope, e.key)
		}
	}
	t.remotes = loadTrusted(g.trustedFile)
	t.helpers = scopedHelpers(hostHelpers(t.config), t.remotes)
	if g.localRemotes {
		t.localRemotes = true
		return t, nil
	}
	if len(targets) == 0 {
		targets = defaultTargets(t.config)
	}
	named := remoteURLs(t.config)
	for _, target := range targets {
		urls, isName := named[target]
		if !isName {
			urls = []string{target}
		}
		for _, u := range urls {
			if rewritten := rewriteURL(t.config, u); !remoteTransportAllowed(rewritten) {
				return trust{}, fmt.Errorf("%w: in %s, remote %q is %q, which is not https or ssh (a local path or file:// would copy another of the host's repositories into the checkout, whose config a container that mounts it can write); set that remote to its https or ssh URL there",
					ErrRemoteTransport, r.dir, target, rewritten)
			}
		}
	}
	for _, e := range t.config {
		if name, ok := subsection(e.key, "remote", "vcs"); ok && slices.Contains(targets, name) {
			return trust{}, fmt.Errorf("%w: in %s, remote %q names the remote helper %q", ErrRemoteTransport, r.dir, name, e.value)
		}
	}
	return t, nil
}
