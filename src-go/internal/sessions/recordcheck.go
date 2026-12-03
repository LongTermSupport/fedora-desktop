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

// checkoutRefusal says what makes dir no checkout a session starts in, or "" when it is one.
func checkoutRefusal(dir, home string) string {
	info, err := os.Lstat(dir)
	switch {
	case err != nil:
		return "could not be read: " + err.Error()
	case info.Mode()&fs.ModeSymlink != 0:
		return "is a symbolic link; a session starts only in the checkout itself"
	}
	clean := filepath.Clean(dir)
	if home != "" {
		cleanHome := filepath.Clean(home)
		if clean == cleanHome || clean == "/" || strings.HasPrefix(cleanHome, clean+"/") {
			return "is the home directory or above it; a session starts only in a checkout"
		}
	}
	for at := clean; ; at = filepath.Dir(at) {
		_, err := os.Lstat(filepath.Join(at, ".git"))
		if err == nil {
			return ""
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "could not be told a git work tree: " + err.Error()
		}
		if at == filepath.Dir(at) {
			return "is not in a git work tree"
		}
	}
}
