package checkoutpin

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// ComposeFiles is V4, `ccy-teams internal checkout-pin compose-files <command> <private-dir>`,
// which the launcher runs before each try of `up -d` (Plan 00266 security review 2, S1 and S2):
// the compose files are read and their digest checked again (Store.Admitted: the approved
// content, or below pin level max the content V2 admitted), unasked (V2 has asked already), so a
// change made after the first check, or between two tries, is refused.
// Passed, it writes into private-dir (a directory only this user reaches, which the launcher
// made with mktemp -d) a private copy of the .env as checked (empty when there is none), a
// private copy of the compose files as checked, with the paths they resolve in the checkout
// made absolute (composecopy.go; Plan 00266 security review 3, item 3), and `args`: the words
// the launcher puts before `up -d`, each ended by NUL. They are `-f` for the copy of each
// compose file the engine would read unasked in the checkout, in its order, and `--env-file`
// for the .env's copy, so neither a .env's COMPOSE_FILE, nor a .env or compose file written
// after the check, reaches the engine. <command> is the compose command's first word:
// podman-compose reads every file of its list that is there; docker compose (docker,
// docker-compose) reads the first of its four names and the first of its four overrides. A
// refusal writes no args.
func (c Command) ComposeFiles(args []string) term.ExitCode {
	if len(args) != 2 || !slices.Contains([]string{"docker", "docker-compose", "podman-compose"}, args[0]) || !filepath.IsAbs(args[1]) {
		return c.usage(usageComposeFiles)
	}
	dir, err := c.checkout("")
	if err != nil {
		return c.fail(err)
	}
	read, digest, present, err := ComposeRead(dir)
	if err == nil && !present {
		err = errors.New("no compose file to start in " + dir)
	}
	if err != nil {
		return c.fail(err)
	}
	level, ok := c.level()
	if !ok {
		return term.ExitFailure
	}
	store, err := Locate(c.Getenv)
	if err != nil {
		return c.fail(err)
	}
	if err := store.Admitted(level, dir, KindCompose, digest); err != nil {
		return c.fail(err)
	}
	if err := privateDir(args[1]); err != nil {
		return c.fail(err)
	}
	tree, err := writeComposeCopy(dir, args[1], read)
	if err != nil {
		return c.fail(err)
	}
	words, env, err := composeWords(args[0], dir, tree, read, args[1])
	if err != nil {
		return c.fail(err)
	}
	if err := fsx.WriteAtomic(filepath.Join(args[1], composeEnv), "private copy of "+dir+"/.env", env, 0o600); err != nil {
		return c.fail(err)
	}
	text := strings.Join(words, "\x00") + "\x00"
	if err := fsx.WriteAtomic(filepath.Join(args[1], composeArgsFile), "compose arguments", []byte(text), 0o600); err != nil {
		return c.fail(err)
	}
	return term.ExitOK
}

// composeArgsFile is the file in the private directory ComposeFiles writes the words to.
const composeArgsFile = "args"

const usageComposeFiles = "usage: ccy-teams internal checkout-pin compose-files docker|docker-compose|podman-compose PRIVATE-DIR"

// The names each engine reads in the project directory when given no -f, in its order: compose-go's
// DefaultFileNames and DefaultOverrideFileNames (the first of each that is there), and
// podman-compose's COMPOSE_DEFAULT_LS (every one that is there).
var (
	dockerComposeNames     = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}
	dockerComposeOverrides = []string{"compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"}
	podmanComposeNames     = []string{
		"compose.yaml", "compose.yml", "compose.override.yaml", "compose.override.yml",
		"podman-compose.yaml", "podman-compose.yml", "docker-compose.yml", "docker-compose.yaml",
		"docker-compose.override.yml", "docker-compose.override.yaml",
		"container-compose.yml", "container-compose.yaml", "container-compose.override.yml", "container-compose.override.yaml",
	}
)

// composeWords is the -f and --env-file words for command over the files read (ComposeRead's,
// the .env among them), each -f naming the file's copy in tree, and the .env's bytes as read.
func composeWords(command, dir, tree string, read []PinnedFile, private string) (words []string, env []byte, err error) {
	here := map[string]bool{}
	for _, f := range read {
		here[f.Name] = true
		if f.Name == composeEnv {
			env = f.Content
		}
	}
	var names []string
	if command == "podman-compose" {
		for _, n := range podmanComposeNames {
			if here[n] {
				names = append(names, n)
			}
		}
	} else {
		names = slices.DeleteFunc([]string{firstHere(dockerComposeNames, here), firstHere(dockerComposeOverrides, here)}, func(n string) bool { return n == "" })
	}
	if len(names) == 0 || !slices.Contains(podmanComposeNames, names[0]) || strings.Contains(names[0], "override") {
		return nil, nil, errors.New("no compose file " + command + " reads is in " + dir)
	}
	for _, n := range names {
		words = append(words, "-f", filepath.Join(tree, n))
	}
	if env == nil {
		env = []byte{}
	}
	return append(words, "--env-file", filepath.Join(private, composeEnv)), env, nil
}

// firstHere is the first of names that is here, or "".
func firstHere(names []string, here map[string]bool) string {
	for _, n := range names {
		if here[n] {
			return n
		}
	}
	return ""
}

// privateDir refuses a directory another user could reach: not a directory itself (a link is
// refused), or open to the group or others.
func privateDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return errors.New(dir + " is not a private directory (mktemp -d makes one)")
	}
	return nil
}
