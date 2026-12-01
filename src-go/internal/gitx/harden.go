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

// A checkout a container mounts is the container's to write, .git/config and .git/hooks
// included, and this package runs git on the host in such checkouts (Plan 00266 Phase A, "Git
// in a mounted checkout"). Two defences keep the checkout's config from starting a program:
//
//   - every git runs under hardening, command-scope configuration given through GIT_CONFIG_*,
//     which outranks the repository's own value for each key it names;
//   - a verb that can start a program under a name of the repository's choosing (a filter, a
//     diff or merge driver, a credential helper, another remote's upload-pack), which no
//     override can reach, first reads the repository's config and refuses one that names such
//     a program (checkedRun).
//
// The system and global config are the host's own files and are read as they are.

// plainSSH is the ssh a git runs when no config the host trusts names another.
const plainSSH = "ssh"

// hardening is the command-scope configuration every git this package starts runs under.
// core.sshCommand is set per run, so it is not here.
var hardening = [][2]string{
	{"core.fsmonitor", "false"},
	{"core.hooksPath", os.DevNull},
	{"core.pager", "cat"},
	{"core.editor", "false"},
	{"sequence.editor", "false"},
	{"core.askPass", ""},
	{"protocol.ext.allow", "never"},
	{"remote.origin.uploadpack", "git-upload-pack"},
	{"remote.origin.receivepack", "git-receive-pack"},
}

// command is the one execx.Cmd this package starts git with: args run in dir under hardening,
// with ssh as core.sshCommand.
func command(dir, ssh string, args ...string) execx.Cmd {
	pairs := append(slices.Clone(hardening), [2]string{"core.sshCommand", ssh})
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(pairs))}
	for i, p := range pairs {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+p[0], "GIT_CONFIG_VALUE_"+n+"="+p[1])
	}
	return execx.Cmd{Name: gitProgram, Args: args, Dir: dir, Env: env}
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

// repositoryConfig is every config entry git reads at dir, includes followed, in git's order.
func (g *Git) repositoryConfig(ctx context.Context, dir string) ([]configEntry, error) {
	res, err := g.run(ctx, dir, "config", "--list", "--show-scope", "-z", "--includes")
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

// checked is the ssh command a program verb runs with at dir, after refusing a repository whose
// own config names a program (trustedSSH).
func (g *Git) checked(ctx context.Context, dir string) (string, error) {
	entries, err := g.repositoryConfig(ctx, dir)
	if err != nil {
		return "", fmt.Errorf("could not read the git config of %s, so git will not run there: %w", dir, err)
	}
	ssh, set, err := trustedSSH(dir, entries)
	if err != nil {
		return "", err
	}
	if !set {
		return plainSSH, nil
	}
	return ssh, nil
}

// checkedRun runs a verb that can start a program, once checked allows it.
func (g *Git) checkedRun(ctx context.Context, dir string, args ...string) (execx.Result, error) {
	ssh, err := g.checked(ctx, dir)
	if err != nil {
		return execx.Result{}, err
	}
	return g.runCmd(ctx, command(dir, ssh, args...))
}

// runCmd runs a command built by command, naming git's arguments in its error.
func (g *Git) runCmd(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	res, err := g.runner.Run(ctx, c)
	if err != nil {
		return res, fmt.Errorf("git %s: %w", strings.Join(c.Args, " "), err)
	}
	return res, nil
}
