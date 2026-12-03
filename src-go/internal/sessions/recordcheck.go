package sessions

import (
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tokens"
)

// recordRefusal is why a record's own fields are not ones a restore starts a session on (Plan
// 00266 Task B.2), asked before anything else of it is: its directory must be a checkout (a git
// work tree, its directory or one above it holding .git; not a symbolic link; not the home
// directory or one above it, which would give the session every checkout and the owner's
// credentials), its --token, when it names one, a token's name in the pool, never a path, and its
// teamchat seats ones its checkout declares, of its kind (seatsRefusal). planRestore asks it, so restore, restore --check and declare judge the same.
//
// A checkout that cannot be judged now (registry.CheckoutRefusal's error) is refused too: a
// restore starts nothing it has not judged.
func (a *App) recordRefusal(rec registry.Record, file string) restorePlan {
	why, err := registry.CheckoutRefusal(rec.Dir, a.Getenv("HOME"))
	if err != nil {
		why = err.Error()
	}
	if why != "" {
		return restorePlan{why: whyCheckoutRefused, sentence: "its directory " + rec.Dir + " " + why +
			keptAtAdvising(file, "; declare the session again in its checkout, or remove the record")}
	}
	if token, bad := registry.TokenNameRefusal(rec); bad != "" {
		return restorePlan{why: whyTokenNotAName, sentence: "its --token " + token + " is not a token's name (" + tokens.ErrBadName.Error() +
			"), and a restore starts a session only on a token of the pool. Declare it with a token's name" + keptAt(file)}
	}
	return a.seatsRefusal(rec, file)
}
