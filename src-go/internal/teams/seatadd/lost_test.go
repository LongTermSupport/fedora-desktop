package seatadd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
)

func thisPrefix(t *testing.T) proto.Prefix {
	t.Helper()
	p, ok := proto.ParsePrefix("fedora-desktop+local.podman")
	if !ok {
		t.Fatal("prefix")
	}
	return p
}

const listDoc = `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[` +
	`{"handle":"fedora-desktop.1+local.podman","state":"enrolled","enrolled_ms":1000,"last_active_ms":null},` +
	`{"handle":"fedora-desktop.2+local.podman","state":"enrolled","enrolled_ms":2000,"last_active_ms":null},` +
	`{"handle":"fedora-desktop.3+local.podman","state":"enrolled","enrolled_ms":3000,"last_active_ms":4000},` +
	`{"handle":"fedora-desktop.4+local.podman","state":"parked","enrolled_ms":null,"last_active_ms":null},` +
	`{"handle":"fedora-desktop.5+local.podman","state":"removed","enrolled_ms":null,"last_active_ms":null}]}`

// otherPool gives another checkout on this machine a pool seat of team alpha.
func (w *world) otherPool(name string) {
	w.t.Helper()
	store, _, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		w.t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(w.checkout), "Other Checkout")
	key, err := paths.CheckoutKeyOf(other)
	if err != nil {
		w.t.Fatal(err)
	}
	seatName, err := paths.ParseSeatName(name)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.MkdirAll(store.PoolSeat(key, alpha(w.t), seatName).Dir(), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

// lost classifies listDoc against the world's pools.
func (w *world) lost() ([]Listed, error) {
	w.t.Helper()
	store, _, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		w.t.Fatal(err)
	}
	listed, err := enrolledListed([]byte(listDoc), alpha(w.t), thisPrefix(w.t))
	if err != nil {
		return nil, err
	}
	return lostHere(listed, store, alpha(w.t))
}

// S30: only an enrolled handle in no pool on this machine is lost; one this checkout holds and
// one another checkout holds are never offered, and a parked or removed one is not enrolled.
func TestLostHereIsOnlyAnEnrolledSeatNoPoolHolds(t *testing.T) {
	w := newWorld(t)
	w.pool("fedora-desktop.1+local.podman")
	w.otherPool("fedora-desktop.2+local.podman")
	lost, err := w.lost()
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) != 1 || lost[0].Handle.String() != "fedora-desktop.3+local.podman" {
		t.Fatalf("lost = %+v, want only seat 3", lost)
	}
	if lost[0].EnrolledMs == nil || *lost[0].EnrolledMs != 3000 || lost[0].LastActiveMs == nil || *lost[0].LastActiveMs != 4000 {
		t.Fatalf("times = %+v", lost[0])
	}
}

// S30: with no pool at all on this machine every enrolled handle is lost, in the list's order.
func TestLostHereWithNoPool(t *testing.T) {
	w := newWorld(t)
	lost, err := w.lost()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lost {
		got = append(got, l.Handle.Seat)
	}
	if strings.Join(got, ",") != "1,2,3" {
		t.Fatalf("lost seats = %v", got)
	}
	if lost[0].LastActiveMs != nil {
		t.Fatalf("a null last activity must stay unknown, got %v", *lost[0].LastActiveMs)
	}
}

// S29/S30: a list answer that is not this team's and this prefix's, or names a handle outside
// the prefix, is refused rather than classified.
func TestEnrolledListedRefusesAnotherAnswer(t *testing.T) {
	for name, doc := range map[string]string{
		"not a document":  `nope`,
		"version":         `{"v":2,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[]}`,
		"another team":    `{"v":1,"team":"beta","prefix":"fedora-desktop+local.podman","members":[]}`,
		"another prefix":  `{"v":1,"team":"alpha","prefix":"other+local.podman","members":[]}`,
		"handle outside":  `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[{"handle":"other.1+local.podman","state":"enrolled","enrolled_ms":1,"last_active_ms":null}]}`,
		"handle unparsed": `{"v":1,"team":"alpha","prefix":"fedora-desktop+local.podman","members":[{"handle":"x","state":"enrolled","enrolled_ms":1,"last_active_ms":null}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := enrolledListed([]byte(doc), alpha(t), thisPrefix(t)); err == nil {
				t.Fatal("want a refusal")
			}
		})
	}
}

// A seat a session holds keeps its pool record with the session's copy under held/, and a seat
// being placed (its claim directory) is held too: neither is lost, so neither is reissued.
func TestLostHereKeepsHeldAndBeingPlacedSeats(t *testing.T) {
	w := newWorld(t)
	w.otherPool("fedora-desktop.1+local.podman")
	store, _, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(filepath.Join(filepath.Dir(w.checkout), "Other Checkout"))
	if err != nil {
		t.Fatal(err)
	}
	one, err := paths.ParseSeatName("fedora-desktop.1+local.podman")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.PoolSeat(key, alpha(t), one).Held(), 0o700); err != nil {
		t.Fatal(err)
	}
	session, err := paths.ParseSessionName("ccy-session")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.SessionSeat(session, alpha(t)).Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	two, err := paths.ParseSeatName("fedora-desktop.2+local.podman")
	if err != nil {
		t.Fatal(err)
	}
	claim, err := paths.ParseClaimID("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.PoolClaim(key, alpha(t), two, claim).Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	lost, err := w.lost()
	if err != nil {
		t.Fatal(err)
	}
	if len(lost) != 1 || lost[0].Handle.Seat != "3" {
		t.Fatalf("lost = %+v, want only seat 3", lost)
	}
}

// A pool entry that is not a checkout's pool, or a team pool that cannot be read, is an error.
func TestLostHereFailsOnAStrangePool(t *testing.T) {
	for name, setup := range map[string]func(store paths.Store, key paths.CheckoutKey) error{
		"not a checkout key": func(store paths.Store, _ paths.CheckoutKey) error {
			return os.MkdirAll(filepath.Join(store.Pool(), "not a key!"), 0o700)
		},
		"team pool is a file": func(store paths.Store, key paths.CheckoutKey) error {
			if err := os.MkdirAll(store.PoolCheckout(key), 0o700); err != nil {
				return err
			}
			return os.WriteFile(store.PoolTeam(key, alphaID), []byte("a file"), 0o600)
		},
		"seat name unparsed": func(store paths.Store, key paths.CheckoutKey) error {
			return os.MkdirAll(filepath.Join(store.PoolTeam(key, alphaID), "not a seat!"), 0o700)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			store, key, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
			if err != nil {
				t.Fatal(err)
			}
			if err := setup(store, key); err != nil {
				t.Fatal(err)
			}
			if _, err := w.lost(); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

var alphaID = func() paths.TeamID {
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		panic(err)
	}
	return id
}()

// An unreadable pool is an error, never "no seat held" (which would offer a held seat).
func TestLostHereFailsOnAnUnreadablePool(t *testing.T) {
	w := newWorld(t)
	store, _, _, err := system.Here(w.getenv, func() (string, error) { return w.checkout, nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(store.Pool()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Pool(), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.lost(); err == nil {
		t.Fatal("want an error for a pool that cannot be read")
	}
}
