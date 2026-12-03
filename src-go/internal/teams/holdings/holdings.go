// Package holdings reads which session holds each pool seat of a teamchat (v2) team in the
// owner's seat store: the one record of a seat's holder, which the board's SESSION column and
// ccy-teams shutdown and restart both ask. It only reads: nothing is made, locked or changed.
package holdings

import (
	"errors"
	"io/fs"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// Bad is a pool entry that is not a checkout's pool directory, and why.
type Bad struct{ Path, Why string }

// Checkouts is the checkouts with a pool in the seat store, none when it has no pool, and each
// pool entry that is not a checkout's pool directory, named as not reachable. The pool is the
// owner's alone, so such an entry is never skipped silently; it is reported and the other
// checkouts are read, as the seat sweep judges it.
func Checkouts(store paths.Store) ([]paths.CheckoutKey, []Bad, error) {
	entries, err := os.ReadDir(store.Pool())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var keys []paths.CheckoutKey
	var bad []Bad
	for _, e := range entries {
		key, err := paths.ParseCheckoutKey(e.Name())
		if err == nil && !e.IsDir() {
			err = errors.New("not a directory")
		}
		if err != nil {
			bad = append(bad, Bad{
				store.Pool() + "/" + e.Name(),
				"not a checkout's pool (" + err.Error() + "), so no seat in it is read; the seat sweep reports it too",
			})
			continue
		}
		keys = append(keys, key)
	}
	return keys, bad, nil
}

// OfTeam is the holdings of the team's seats in the given checkouts of the seat store.
func OfTeam(store paths.Store, keys []paths.CheckoutKey, team paths.TeamID) ([]seat.Holding, error) {
	var out []seat.Holding
	for _, key := range keys {
		held, err := seat.ReadHoldings(store, key)
		if err != nil {
			return nil, err
		}
		for _, h := range held {
			if h.Seat.Team == team {
				out = append(out, h)
			}
		}
	}
	return out, nil
}
