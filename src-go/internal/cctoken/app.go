// Package cctoken is cc-token, host cc's named token (lts-agentic-ccy#118): `cc --token NAME`
// starts on that token of the pool ccy and cc share, with no chooser, as `ccy --token NAME`
// does, and the session's record keeps the --token so a restore replays it with nobody there.
//
// What it does, numbered as its tests are:
//
//   - K1. `cc-token args [words...]` takes cc's --token NAME out of a launch's words: stdout is
//     the name (an empty line for none), then every other word in order, one per line, then a
//     line ".", so a shell's $() keeps a last empty word.
//   - K2. A --token with no name after it (the end, or an option), --token=NAME, a second
//     --token, a name outside tokens.ValidName, or a word holding a newline: exit 64, naming it.
//   - K3. `cc-token file NAME`: stdout is the path of NAME's earliest-dated file in the pool
//     ($HOME/.claude-tokens/ccy/tokens), the one ccy's --token NAME starts on; the name's other
//     files are warned of on stderr.
//   - K4. No file of the name: exit 1, naming the token, the pool and how to make one.
//   - K5. A file that has expired or expires today: exit 1, naming the file and
//     `ccy --update-token=NAME`. Neither K4 nor K5 ever asks: a restore has nobody to answer.
//   - K6. `cc-token check FILE`: the file holds a token (sk-ant-oat01-, 90 to 120 bytes, a last
//     newline aside), else exit 1 naming the file and the fix. The value is never printed.
//   - K7. --help prints the usage, exit 0; any other call is the usage on stderr, exit 64.
//
// stdout is the payload (K1's words, K3's path); every message goes to stderr.
package cctoken

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tokens"
)

const (
	tool      = "cc-token"
	flagToken = "--token"
	// oatPrefix and the bounds are what a Claude OAuth token file holds (cc's own checks).
	oatPrefix = "sk-ant-oat01-"
	minBytes  = 90
	maxBytes  = 120
	usage     = "usage: cc-token args [words...]   cc's --token NAME taken out of a launch's words\n" +
		"       cc-token file NAME          the pool file a token name starts on\n" +
		"       cc-token check FILE         whether a token file holds a token\n"
)

// errUsage is a call cc never makes, or a launch word it refuses: exit 64.
var errUsage = errors.New("usage")

// App is one run; every field is a seam a test replaces.
type App struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Now            func() time.Time
}

// NewApp is the run on this process.
func NewApp() *App {
	return &App{Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv, Now: time.Now}
}

// Run is one call, its exit code.
func (a *App) Run(args []string) term.ExitCode {
	var p term.Printer
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		p.Print(a.Stdout, usage)
		return a.done(&p, term.ExitOK)
	}
	out, err := a.verb(args)
	switch {
	case errors.Is(err, errUsage):
		p.Print(a.Stderr, tool+": "+strings.TrimPrefix(err.Error(), errUsage.Error()+": ")+"\n"+usage)
		return a.done(&p, term.ExitUsage)
	case err != nil:
		p.Print(a.Stderr, tool+": "+err.Error()+"\n")
		return a.done(&p, term.ExitFailure)
	}
	p.Print(a.Stdout, out)
	return a.done(&p, term.ExitOK)
}

// done is code, or a failure when the output could not be written.
func (a *App) done(p *term.Printer, code term.ExitCode) term.ExitCode {
	if p.Err() != nil {
		return term.ExitFailure
	}
	return code
}

// verb runs one verb, its stdout.
func (a *App) verb(args []string) (string, error) {
	switch {
	case len(args) >= 1 && args[0] == "args":
		return splitArgs(args[1:])
	case len(args) == 2 && args[0] == "file":
		return a.file(args[1])
	case len(args) == 2 && args[0] == "check":
		return "", check(args[1])
	}
	return "", fmt.Errorf("%w: %s is not a call it answers", errUsage, strings.Join(append([]string{tool}, args...), " "))
}

// splitArgs is K1 and K2.
func splitArgs(words []string) (string, error) {
	name, given := "", false
	var rest []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case strings.Contains(w, "\n"):
			return "", fmt.Errorf("%w: a word holding a newline cannot be passed on", errUsage)
		case strings.HasPrefix(w, flagToken+"="):
			return "", fmt.Errorf("%w: %s is written %s NAME", errUsage, w, flagToken)
		case w != flagToken:
			rest = append(rest, w)
			continue
		case given:
			return "", fmt.Errorf("%w: %s is given once", errUsage, flagToken)
		case i+1 >= len(words) || strings.HasPrefix(words[i+1], "-"):
			return "", fmt.Errorf("%w: %s needs a token's name after it (ccy --list-tokens lists them)", errUsage, flagToken)
		}
		i++
		if err := tokens.ValidName(words[i]); err != nil {
			return "", fmt.Errorf("%w: %s %s: %w", errUsage, flagToken, words[i], err)
		}
		name, given = words[i], true
	}
	return strings.Join(append(append([]string{name}, rest...), "."), "\n") + "\n", nil
}

// pool is the token pool ccy and cc share.
func (a *App) pool() (string, error) {
	home := a.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return "", errors.New("HOME is not an absolute path, so the token pool cannot be found")
	}
	return filepath.Join(home, ".claude-tokens", "ccy", "tokens"), nil
}

// file is K3 to K5.
func (a *App) file(name string) (string, error) {
	if err := tokens.ValidName(name); err != nil {
		return "", fmt.Errorf("%w: %w", errUsage, err)
	}
	dir, err := a.pool()
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("the token pool %s could not be read: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	chosen, found := tokens.Earliest(names, name)
	if !found {
		return "", fmt.Errorf("no token named %s in %s, and cc will not choose another. Make it: ccy --create-token (ccy --list-tokens lists the pool)", name, dir)
	}
	if !tokens.IsValid(chosen, a.Now()) {
		return "", fmt.Errorf("token %s has expired or expires today, and cc will not start on it. Renew it: ccy --update-token=%s", chosen, name)
	}
	if warning := tokens.ShadowWarning(dir, chosen, tokens.Others(names, chosen)); warning != "" {
		var p term.Printer
		p.Print(a.Stderr, warning)
		if p.Err() != nil {
			return "", p.Err()
		}
	}
	return filepath.Join(dir, chosen) + "\n", nil
}

// check is K6.
func check(path string) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("the token file %s could not be read: %w", path, err)
	}
	value := strings.TrimRight(string(raw), "\n")
	if !strings.HasPrefix(value, oatPrefix) {
		return fmt.Errorf("invalid token format in file: %s. A token starts with '%s'", path, oatPrefix)
	}
	if n := len(value); n < minBytes || n > maxBytes {
		return fmt.Errorf("invalid token length in file: %s. Length: %d bytes (expected: %d-%d bytes); it appears truncated or corrupted. Recreate it with: ccy --create-token",
			path, n, minBytes, maxBytes)
	}
	return nil
}
