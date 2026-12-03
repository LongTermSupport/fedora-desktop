package registry

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tokens"
)

// CheckoutRefusal says what makes dir no checkout a session starts in, "" when it is one, and an
// error when that cannot be told now (Plan 00266 Task B.2). A checkout is a git work tree (dir or
// one above it holds .git), not a symbolic link itself, and not the home directory or one above
// it, which would give the session every checkout and the owner's credentials. It is judged where
// its path resolves, so a link higher up cannot carry it to the home directory, and the .git walk
// stops below the home directory, so a HOME that is itself a repository makes no directory under
// it a checkout. Restore (ccy-sessions) and the seat sweep (ccy-teams) both ask it.
func CheckoutRefusal(dir, home string) (string, error) {
	if home == "" {
		return "", errors.New("could not be judged: HOME is not set")
	}
	info, err := os.Lstat(dir)
	switch {
	case err != nil:
		return "", fmt.Errorf("could not be read: %w", err)
	case info.Mode()&fs.ModeSymlink != 0:
		return "is a symbolic link; a session starts only in the checkout itself", nil
	}
	at, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("could not be resolved: %w", err)
	}
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		resolvedHome = filepath.Clean(home)
	}
	if at == resolvedHome || at == "/" || strings.HasPrefix(resolvedHome, at+"/") {
		return "is the home directory or above it; a session starts only in a checkout", nil
	}
	for ; at != resolvedHome; at = filepath.Dir(at) {
		_, err := os.Lstat(filepath.Join(at, ".git"))
		if err == nil {
			return "", nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("could not be told a git work tree: %w", err)
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	return "is not in a git work tree", nil
}

// RecordedToken is the --token value of a recorded launch: the last one among the launcher's own
// arguments (before any --), whatever it is; a --token with nothing after it is none.
func RecordedToken(args []string) (string, bool) {
	own := args
	if end := slices.Index(args, "--"); end >= 0 {
		own = args[:end]
	}
	token, found := "", false
	for i, word := range own {
		if word == "--token" && i+1 < len(own) {
			token, found = own[i+1], true
		}
	}
	return token, found
}

// TokenNameRefusal is the record's --token and why it is no token's name in the pool (a path, or
// any other word tokens.ValidName refuses); why is "" when it names none or names a pool name
// (Plan 00266 Task B.2): a restore starts a session only on a token of the pool.
func TokenNameRefusal(rec Record) (token, why string) {
	token, found := RecordedToken(rec.Args)
	if !found {
		return "", ""
	}
	if err := tokens.ValidName(token); err != nil {
		return token, err.Error()
	}
	return "", ""
}
