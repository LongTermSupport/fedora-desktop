package sessions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tokens"
)

// recordRefusal is why a record's own fields are not ones a restore starts a session on (Plan
// 00266 Task B.2), asked before anything else of it is: its directory must be a checkout (a git
// work tree, its directory or one above it holding .git; not a symbolic link; not the home
// directory or one above it, which would give the session every checkout and the owner's
// credentials), and its --token, when it names one, a token's name in the pool, never a path.
// planRestore asks it, so restore, restore --check and declare judge the same.
func (a *App) recordRefusal(rec registry.Record, file string) restorePlan {
	if why := checkoutRefusal(rec.Dir, a.Getenv("HOME")); why != "" {
		return restorePlan{why: whyCheckoutRefused, sentence: "its directory " + rec.Dir + " " + why +
			keptAtAdvising(file, "; declare the session again in its checkout, or remove the record")}
	}
	if token, found := recordedToken(rec.Args); found {
		if tokens.ValidName(token) != nil {
			return restorePlan{why: whyTokenNotAName, sentence: "its --token " + token + " is not a token's name (" + tokens.ErrBadName.Error() +
				"), and a restore starts a session only on a token of the pool. Declare it with a token's name" + keptAt(file)}
		}
	}
	return restorePlan{}
}

// checkoutRefusal says what makes dir no checkout a session starts in, or "" when it is one. The
// directory itself must not be a link; the place it is judged at is where its path resolves, so
// a link higher up cannot carry it to the home directory, and the .git walk stops below the home
// directory, so a HOME that is itself a repository makes no directory under it a checkout.
func checkoutRefusal(dir, home string) string {
	if home == "" {
		return "could not be judged: HOME is not set"
	}
	info, err := os.Lstat(dir)
	switch {
	case err != nil:
		return "could not be read: " + err.Error()
	case info.Mode()&fs.ModeSymlink != 0:
		return "is a symbolic link; a session starts only in the checkout itself"
	}
	at, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "could not be resolved: " + err.Error()
	}
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		resolvedHome = filepath.Clean(home)
	}
	if at == resolvedHome || at == "/" || strings.HasPrefix(resolvedHome, at+"/") {
		return "is the home directory or above it; a session starts only in a checkout"
	}
	for ; at != resolvedHome; at = filepath.Dir(at) {
		_, err := os.Lstat(filepath.Join(at, ".git"))
		if err == nil {
			return ""
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "could not be told a git work tree: " + err.Error()
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	return "is not in a git work tree"
}
