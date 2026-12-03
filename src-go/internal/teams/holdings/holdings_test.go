package holdings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

const (
	checkout = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	team     = "ops"
	handle   = "proj.9+local.podman"
)

func storeIn(t *testing.T) paths.Store {
	t.Helper()
	state, err := paths.StateHome(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func hold(t *testing.T, store paths.Store, session string) {
	t.Helper()
	held := filepath.Join(store.Pool(), checkout, team, handle, "held")
	if err := os.MkdirAll(held, 0o700); err != nil {
		t.Fatal(err)
	}
	record := `{"v":1,"session":"` + session + `","claim":"0123456789abcdef","since_ms":1760000000000}`
	if err := os.WriteFile(filepath.Join(held, "held.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A seat store with no pool holds no checkout and no seat.
func TestAStoreWithNoPoolHoldsNothing(t *testing.T) {
	keys, bad, err := Checkouts(storeIn(t))
	if err != nil || len(keys) != 0 || len(bad) != 0 {
		t.Fatalf("keys %v, bad %v, err %v", keys, bad, err)
	}
}

// A pool entry that is not a checkout's pool is named and the other checkouts are still read.
func TestAStrayPoolEntryIsNamedAndTheOthersAreRead(t *testing.T) {
	store := storeIn(t)
	hold(t, store, "ccy-one")
	if err := os.WriteFile(filepath.Join(store.Pool(), "stray"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	keys, bad, err := Checkouts(store)
	if err != nil || len(keys) != 1 || len(bad) != 1 || !strings.Contains(bad[0].Path, "stray") || bad[0].Why == "" {
		t.Fatalf("keys %v, bad %+v, err %v", keys, bad, err)
	}
}

// The holdings of a team are the seats of its pool whose held record names a session.
func TestTheHoldingsOfATeamNameTheirSessions(t *testing.T) {
	store := storeIn(t)
	hold(t, store, "ccy-one")
	keys, _, err := Checkouts(store)
	if err != nil {
		t.Fatal(err)
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OfTeam(store, keys, id)
	if err != nil || len(got) != 1 || !got[0].Complete || got[0].Seat.Name.String() != handle || got[0].Record.Session.String() != "ccy-one" {
		t.Fatalf("holdings %+v, err %v", got, err)
	}
	other, err := paths.ParseTeamID("dev")
	if err != nil {
		t.Fatal(err)
	}
	if none, err := OfTeam(store, keys, other); err != nil || len(none) != 0 {
		t.Fatalf("another team's holdings %+v, err %v", none, err)
	}
}
