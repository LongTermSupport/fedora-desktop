package gitx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// A checkout a container mounts is the container's to write, .git/config, .git/info and
// .git/hooks included, and this package runs git on the host in such checkouts (Plan 00266
// Phase A, "Git in a mounted checkout"). The container can change the config at any moment,
// between any read of it and git's own, so the defence must not rest on a read made first:
//
//   - every git runs under hardening (command-scope configuration through GIT_CONFIG_*, and the
//     environment variables git ranks above any config), which outranks the repository's own
//     value of every key whose name is fixed and that starts a program: no read is involved;
//   - the credential helpers are reset to none and only the host's own (system and global
//     scope) are named again, after the reset (trust);
//   - the fetch verbs name upload-pack on their own command line (uploadPackArg), which
//     outranks every remote.<name>.uploadpack whatever the remote is called.
//
// What no override reaches is a key whose name the repository chooses: filter.<driver>.clean,
// .smudge and .process (named by an attribute in .gitattributes or .git/info/attributes,
// which rank above anything the command line can say), diff.<driver>.command and .textconv,
// and merge.<driver>.driver. Of the verbs here only status, add, commit and merge can reach a
// filter (a diff or merge driver is reached by none: no verb prints a diff or merges content),
// and for those checkedRun reads the config first and refuses one that names such a program.
// That read is a check, so a container writing the config between it and git's own read is
// not closed for filters; it is a residual (Plan 00266 review 2, S3). The second is the same
// race for https: an http.<url>.* key outranks every command-scope value (git ranks the longer
// URL match first), so checkedRemote's refusal of one (mitmHTTPKey) is a read before git's own
// (Plan 00266 review 5, owner question 3, open to the owner). Project rule
// project_git_unhardened holds that every verb able to reach one goes through the check.
//
// The system and global config are the host's own files and are read as they are.

// plainSSH is the ssh a git runs when no config the host trusts names another.
const plainSSH = "ssh"

// refusedProgram is the value of a program key that must start nothing: /usr/bin/false.
const refusedProgram = "false"

// hardening is the command-scope configuration every git this package starts runs under:
// every key with a fixed name that names a program git starts, or that makes a verb start one
// (signing and verifying run gpg.program, a submodule runs its own config, gc runs hooks). The
// credential helper reset and core.sshCommand are added per run (command), so they are not
// here. protocol.allow never with only https and ssh allowed closes every remote helper by name
// (ext::, remote.<name>.vcs, a url rewritten by url.<base>.insteadOf), git:// so core.gitProxy (a
// program per host pattern) has nothing to run for, and file (a local path or file://) and plain
// http, which the checkout's config could name to copy another of the host's repositories into
// it (review 5, B2; remote.go).
var hardening = [][2]string{
	{"core.fsmonitor", "false"},
	{"core.hooksPath", os.DevNull},
	{"core.pager", "cat"},
	{"core.editor", refusedProgram},
	{"sequence.editor", refusedProgram},
	{"core.askPass", ""},
	{"core.alternateRefsCommand", "true"},
	{"gpg.program", refusedProgram},
	{"gpg.openpgp.program", refusedProgram},
	{"gpg.x509.program", refusedProgram},
	{"gpg.ssh.program", refusedProgram},
	{"gpg.ssh.defaultKeyCommand", refusedProgram},
	{"commit.gpgSign", "false"},
	{"tag.gpgSign", "false"},
	{"tag.forceSignAnnotated", "false"},
	{"push.gpgSign", "false"},
	{"log.showSignature", "false"},
	{"merge.verifySignatures", "false"},
	{"protocol.allow", "never"},
	{"protocol.file.allow", "never"},
	{"protocol.http.allow", "never"},
	{"protocol.https.allow", "always"},
	{"protocol.ssh.allow", "always"},
	{"protocol.git.allow", "never"},
	{"protocol.ext.allow", "never"},
	{"remote.origin.uploadpack", "git-upload-pack"},
	{"remote.origin.receivepack", "git-receive-pack"},
	{"submodule.recurse", "false"},
	{"fetch.recurseSubmodules", "false"},
	{"status.submoduleSummary", "false"},
	{"gc.auto", "0"},
	{"maintenance.auto", "false"},
	// https: TLS verified, no proxy (an empty http.proxy also stops curl reading the *_proxy
	// variables) and no address override, unless the host's own config says otherwise (hostHTTP),
	// so a checkout cannot put a man in the middle of a request that carries the host's login.
	{"http.sslVerify", "true"},
	{"http.proxy", ""},
	{"http.curloptResolve", ""},
	// No cookie jar of the checkout's naming: a saved jar is a host file the fetch overwrites.
	{"http.cookieFile", ""},
	{"http.saveCookies", "false"},
	// git ranks remote.<name>.proxy above http.proxy; origin's is pinned here (and to the host's
	// own http.proxy by hostHTTP), any other remote's is refused by checkedRemote (mitmHTTPKey).
	{originProxy, ""},
}

// originProxy is the proxy key of the remote every verb here names.
const originProxy = "remote.origin.proxy"

// hostHTTPKeys are the plain http keys whose host value (system or global) is named again after
// hardening's own: the host's choice of these stands, the checkout's does not.
var hostHTTPKeys = []string{"http.sslverify", "http.proxy", "http.curloptresolve", "http.sslcainfo", "http.sslcapath", "http.cookiefile", "http.savecookies"}

// hostHTTP is every host-scope entry of hostHTTPKeys, in git's order.
func hostHTTP(entries []configEntry) [][2]string {
	var out [][2]string
	for _, e := range entries {
		if slices.Contains(hostScopes, e.scope) && slices.Contains(hostHTTPKeys, strings.ToLower(e.key)) {
			out = append(out, [2]string{e.key, e.value})
			if strings.EqualFold(e.key, "http.proxy") {
				out = append(out, [2]string{originProxy, e.value})
			}
		}
	}
	return out
}

// mitmHTTPKey is whether a repository-scope key (as git --list prints it) changes how an https
// request is verified or routed, or where its cookies are written, in a way command scope cannot
// outrank: any of hostHTTPKeys scoped
// to a URL (git ranks a longer URL match above every scope), and the CA file or directory, which
// has no neutral value to set. checkedRemote refuses them.
func mitmHTTPKey(key string) bool {
	section, rest, ok := strings.Cut(strings.ToLower(key), ".")
	if !ok {
		return false
	}
	name := rest[strings.LastIndexByte(rest, '.')+1:]
	if section == "remote" {
		return rest != name && (name == "proxy" || name == "proxyauthmethod")
	}
	if section != "http" {
		return false
	}
	if !slices.Contains(hostHTTPKeys, "http."+name) {
		return false
	}
	return rest != name || name == "sslcainfo" || name == "sslcapath"
}

// hardeningEnv is the environment git ranks above the config for the same choice.
var hardeningEnv = []string{"GIT_PAGER=cat", "GIT_EDITOR=" + refusedProgram, "GIT_SEQUENCE_EDITOR=" + refusedProgram}

// httpEnv are the variables git ranks above the config that turn TLS verification off, replace
// its CA, or write the https exchange (credentials included) to a file; a checkout's .envrc can
// set them in the host's shell.
var httpEnv = []string{"GIT_SSL_NO_VERIFY", "GIT_SSL_CAINFO", "GIT_SSL_CAPATH", "GIT_CURL_VERBOSE", "GIT_TRACE_CURL"}

// configEnv is inherited command-scope configuration: git reads GIT_CONFIG_PARAMETERS after
// GIT_CONFIG_COUNT, so its value of any key would outrank hardening's. GIT_CONFIG_GLOBAL and
// GIT_CONFIG_SYSTEM stay: they name the host's own files, which this package trusts.
var configEnv = []string{"GIT_CONFIG_PARAMETERS"}

// sshEnv are the variables that would replace the ssh gate: GIT_SSH_COMMAND outranks
// core.sshCommand, and GIT_SSH stands in when none is set.
var sshEnv = []string{"GIT_SSH_COMMAND", "GIT_SSH"}

// credentialReset is the credential.helper value that empties the helper list git has built
// so far, a URL-scoped helper (credential.<url>.helper) of the repository's included.
const credentialReset = ""

// uploadPackArg is the fetch verbs' own choice of upload-pack, which outranks the config of
// whichever remote they reach (git fetch, ls-remote and clone all take it).
const uploadPackArg = "--upload-pack=git-upload-pack"

// trust is what a git run takes from config the host owns: the ssh command, run only through the
// gate for remotes (the host's trusted list, trusted.go), the host's own credential helpers
// (system and global scope, in order) named again after the reset for those remotes only, and
// the host's own https settings (hostHTTP); config is the whole config checked read, for
// checkedRemote. localRemotes is a test's own git, which reaches repositories by path (never set
// outside tests: Git.localRemotes).
type trust struct {
	ssh          string
	helpers      [][2]string
	http         [][2]string
	config       []configEntry
	remotes      trustedRemotes
	localRemotes bool
}

// untrusted is a run that reads no config first: no credential helper, and an ssh gate that
// trusts no remote.
var untrusted = trust{ssh: plainSSH}

// repoEnv are the variables that name the repository a git works in; command sets the first three
// for a repository and removes all of them for nowhere, so neither the caller's environment nor
// the checkout chooses another.
var repoEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE"}

// command is the one execx.Cmd this package starts git with: args run in r's directory under
// hardening, with t's ssh as core.sshCommand, and only t's credential helpers, pinned to r's git
// directory, common directory and work tree (GIT_DIR, GIT_COMMON_DIR, GIT_WORK_TREE, and
// core.worktree and core.bare in the command scope), so no core.worktree, core.bare, commondir or
// .git file of the checkout's sends it to another directory (repo.go).
func command(r repo, t trust, args ...string) execx.Cmd {
	pairs := slices.Clone(hardening)
	if r.gitDir != "" {
		pairs = append(pairs, [2]string{"core.worktree", r.workTree}, [2]string{"core.bare", "false"})
	}
	ssh := sshGate(t.ssh, t.remotes)
	if t.localRemotes {
		ssh = t.ssh
	}
	pairs = append(pairs, t.http...)
	pairs = append(pairs, [2]string{"core.sshCommand", ssh}, [2]string{"credential.helper", credentialReset})
	pairs = append(pairs, t.helpers...)
	if t.localRemotes {
		pairs = append(pairs, [2]string{"protocol.file.allow", "always"})
	}
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(pairs))}
	for i, p := range pairs {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+p[0], "GIT_CONFIG_VALUE_"+n+"="+p[1])
	}
	// GIT_SSH_VARIANT fixes the argument form the ssh gate reads (trusted.go).
	env = append(env, hardeningEnv...)
	env = append(env, "GIT_SSH_VARIANT=ssh")
	c := execx.Cmd{Name: gitProgram, Args: args, Dir: r.dir, Env: env}
	if r.gitDir == "" {
		c.Unset = slices.Concat(repoEnv, sshEnv, httpEnv, configEnv)
		return c
	}
	c.Unset = slices.Concat(repoEnv[3:], sshEnv, httpEnv, configEnv)
	c.Env = append(c.Env, "GIT_DIR="+r.gitDir, "GIT_COMMON_DIR="+r.commonDir, "GIT_WORK_TREE="+r.workTree)
	return c
}

// hostScopes are the config scopes the host's own files are read under.
var hostScopes = []string{"system", "global"}

// credentialHelperKey is whether key (as git --list prints it) is credential.helper or
// credential.<url>.helper.
func credentialHelperKey(key string) bool {
	section, rest, ok := strings.Cut(key, ".")
	if !ok || !strings.EqualFold(section, "credential") {
		return false
	}
	return strings.EqualFold(rest[strings.LastIndexByte(rest, '.')+1:], "helper")
}

// hostHelpers is every credential helper entry of the host's own scopes, in git's order.
func hostHelpers(entries []configEntry) [][2]string {
	var out [][2]string
	for _, e := range entries {
		if slices.Contains(hostScopes, e.scope) && credentialHelperKey(e.key) {
			out = append(out, [2]string{e.key, e.value})
		}
	}
	return out
}

// repositoryScopes are the config scopes a container that mounts the checkout can write.
var repositoryScopes = []string{"local", "worktree"}

// programKey is whether a config key (as git --list prints it: section and name lower case)
// names a program git starts under a name of the repository's choosing.
func programKey(key string) bool {
	section, rest, ok := strings.Cut(strings.ToLower(key), ".")
	if !ok {
		return false
	}
	name := rest[strings.LastIndexByte(rest, '.')+1:]
	sub := rest != name
	switch section {
	case "filter":
		return sub && slices.Contains([]string{"clean", "smudge", "process"}, name)
	case "diff":
		return sub && (name == "command" || name == "textconv") || !sub && name == "external"
	case "merge":
		return sub && name == "driver"
	case "credential":
		return name == "helper"
	case "remote":
		return sub && (name == "uploadpack" || name == "receivepack")
	case "core":
		return !sub && (name == "gitproxy" || name == "alternaterefscommand")
	}
	return false
}

// configEntry is one line of git config --list --show-scope.
type configEntry struct{ scope, key, value string }

// repositoryConfig is every config entry git reads at r, includes followed, in git's order.
func (g *Git) repositoryConfig(ctx context.Context, r repo) ([]configEntry, error) {
	dir := r.dir
	res, err := g.runCmd(ctx, command(r, untrusted, "config", "--list", "--show-scope", "-z", "--includes"))
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(res.Stdout), "\x00")
	if last := len(fields) - 1; fields[last] == "" {
		fields = fields[:last]
	}
	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("git config --list in %s: an entry with no scope", dir)
	}
	var out []configEntry
	for i := 0; i < len(fields); i += 2 {
		key, value, ok := strings.Cut(fields[i+1], "\n")
		if !ok {
			return nil, fmt.Errorf("git config --list in %s: entry %q has no value line", dir, fields[i+1])
		}
		out = append(out, configEntry{scope: fields[i], key: key, value: value})
	}
	return out, nil
}

// ErrRepositoryProgram is a checkout whose own git config names a program the host's git
// would start; errors.Is matches every such refusal.
var ErrRepositoryProgram = errors.New("the checkout's own git config names a program")

// trustedSSH is the ssh command a git at dir may run, from the config read there: the last
// value outside the command scope (git's own precedence), where a value of the repository's
// own scope must be the per-account shape (perAccountSSH). It refuses a repository value of any
// other shape, and every other key that names a program (programKey) in the repository's scope.
func trustedSSH(dir string, entries []configEntry) (string, bool, error) {
	ssh, set := "", false
	for _, e := range entries {
		mine := slices.Contains(repositoryScopes, e.scope)
		switch {
		case e.scope == "command":
			continue
		case mine && programKey(e.key):
			return "", false, fmt.Errorf("%w: %s sets %s (its %s config), which the host's git would run; a container that mounts the checkout can write it: unset it there (git config --%s --unset %s) or run git there yourself",
				ErrRepositoryProgram, dir, e.key, e.scope, e.scope, e.key)
		case strings.EqualFold(e.key, "core.sshCommand"):
			if mine && !perAccountSSH(e.value) {
				return "", false, fmt.Errorf("%w: %s sets core.sshCommand to %q (its %s config); a repository's own may only be ssh with -F /dev/null, -p, -i and the -o options HostName, Port, User, IdentitiesOnly, AddKeysToAgent and BatchMode (play-github-cli-multi.yml's per-account shape)",
					ErrRepositoryProgram, dir, e.value, e.scope)
			}
			ssh, set = e.value, e.value != ""
		}
	}
	return ssh, set, nil
}

var (
	sshNumber  = regexp.MustCompile(`^[0-9]{1,5}$`)
	sshHost    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	sshKeyPath = regexp.MustCompile(`^[A-Za-z0-9_./~+-]+$`)
	sshOptions = map[string]*regexp.Regexp{
		"hostname":       sshHost,
		"port":           sshNumber,
		"user":           regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`),
		"identitiesonly": regexp.MustCompile(`^(?i:yes|no)$`),
		"addkeystoagent": regexp.MustCompile(`^(?i:yes|no|ask|confirm)$`),
		"batchmode":      regexp.MustCompile(`^(?i:yes|no)$`),
	}
)

// perAccountSSH is whether command is ssh with only options that name a host, a port, a user
// and a key: none of them runs a program or reads a config file the checkout could hold.
func perAccountSSH(command string) bool {
	words := strings.Fields(command)
	if len(words) == 0 || words[0] != plainSSH {
		return false
	}
	for i := 1; i < len(words); i += 2 {
		if i+1 >= len(words) {
			return false
		}
		if !sshOptionAllowed(words[i], words[i+1]) {
			return false
		}
	}
	return true
}

// sshOptionAllowed is whether one ssh flag and its value are of the per-account shape.
func sshOptionAllowed(flag, value string) bool {
	switch flag {
	case "-F":
		return value == os.DevNull
	case "-p":
		return sshNumber.MatchString(value)
	case "-i":
		return !strings.HasPrefix(value, "-") && sshKeyPath.MatchString(value)
	case "-o":
		name, v, ok := strings.Cut(value, "=")
		check, known := sshOptions[strings.ToLower(name)]
		return ok && known && check.MatchString(v)
	}
	return false
}

// checked is what a program verb at r may take from the host's own config (its ssh command and
// https settings), after refusing a repository whose own config names a program (trustedSSH).
// It names no credential helper and trusts no remote: the verbs that reach one take those from
// checkedRemote, so a verb that reaches none (the prompt's status) never reads the host's list.
func (g *Git) checked(ctx context.Context, r repo) (trust, error) {
	entries, err := g.repositoryConfig(ctx, r)
	if err != nil {
		return trust{}, fmt.Errorf("could not read the git config of %s, so git will not run there: %w", r.dir, err)
	}
	ssh, set, err := trustedSSH(r.dir, entries)
	if err != nil {
		return trust{}, err
	}
	if !set {
		ssh = plainSSH
	}
	return trust{ssh: ssh, http: hostHTTP(entries), config: entries}, nil
}

// checkedRun runs a verb that can start a program in the repository holding dir, once checked
// allows it.
func (g *Git) checkedRun(ctx context.Context, dir string, args ...string) (execx.Result, error) {
	r, err := within(dir)
	if err != nil {
		return execx.Result{}, err
	}
	return g.checkedRunIn(ctx, r, args...)
}

// checkedRunIn is checkedRun in a repository already found.
func (g *Git) checkedRunIn(ctx context.Context, r repo, args ...string) (execx.Result, error) {
	t, err := g.checked(ctx, r)
	if err != nil {
		return execx.Result{}, err
	}
	return g.runCmd(ctx, command(r, t, args...))
}

// runCmd runs a command built by command, naming git's arguments in its error.
func (g *Git) runCmd(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	res, err := g.runner.Run(ctx, c)
	if err != nil {
		return res, fmt.Errorf("git %s: %w", strings.Join(c.Args, " "), err)
	}
	return res, nil
}
