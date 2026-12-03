package guest

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// offHostCheckout is the checkout seatKey keys on, where an off-host seat is placed.
const offHostCheckout = "/srv/checkouts/thing"

// lxcBundle is team ops's seat with a handle of type lxc whose seat part is seatPart.
func (w *world) lxcBundle(seatPart string) seat.Bundle {
	w.t.Helper()
	b := w.bundle(1)
	b.UserID = "@thing." + seatPart + "+site.lxc:" + paths.ServerName(w.team)
	return b
}

func (w *world) placeOffHost(checkout string, data []byte) (paths.SeatKey, error) {
	return PlaceOffHost(w.t.Context(), w.home, checkout, w.clock, Input{Stdin: bytes.NewReader(data)})
}

// Issue 425 A1: an LXC container on another host places its issued token seat itself, as the
// lxc apply would: the bundle as the keyed seat (team, checkout, the handle's seat number), and a
// desired membership of that one seat for the key's session. The key is the answer, for the
// launcher's --key.
func TestPlaceOffHostPlacesTheKeyedSeat(t *testing.T) {
	w := newWorld(t)
	want := seatKey(t, 2)
	k, err := w.placeOffHost(offHostCheckout, w.issued(w.lxcBundle("2"), seat.KindToken, "syt_tok~1"))
	check(t, err)
	if k != want {
		t.Fatalf("key %s, want %s", k, want)
	}
	l, err := paths.LXCLayout(w.home.Root.Path(), paths.GuestRuntimeDir(k), k)
	check(t, err)
	if got := string(w.read(l.Seat(w.team).Token())); got != "syt_tok~1" {
		t.Fatalf("token %q", got)
	}
	d, err := state.DecodeDesired(w.read(l.DesiredFile()))
	check(t, err)
	if d.Session != paths.LXCSession(k) || len(d.Seats) != 1 || d.Seats[0].Team != w.team || d.Seats[0].Seat != "2" ||
		d.Inbound != state.InboundAccept || d.Generation < 1 {
		t.Fatalf("desired %+v", d)
	}
	// Placed again (a reissue): the same key, and a later generation, so a running session takes it.
	again, err := w.placeOffHost(offHostCheckout, w.issued(w.lxcBundle("2"), seat.KindToken, "syt_tok~2"))
	check(t, err)
	if again != k || string(w.read(l.Seat(w.team).Token())) != "syt_tok~2" {
		t.Fatalf("again %s", again)
	}
}

// What an off-host LXC seat cannot be is refused before anything is placed: a pool seat's
// password (its place is `seat place-issued`), a handle not of type lxc, a seat part that is not
// a seat number, a checkout the key cannot take, and a document that is not an issued seat.
func TestPlaceOffHostRefuses(t *testing.T) {
	cases := map[string]struct {
		checkout string
		data     func(w *world) []byte
		code     string
	}{
		"a password":     {offHostCheckout, func(w *world) []byte { return w.issued(w.lxcBundle("2"), seat.KindPassword, "pw-1") }, exits.CodeBundle},
		"a podman seat":  {offHostCheckout, func(w *world) []byte { return w.issued(w.bundle(2), seat.KindToken, "syt_tok~1") }, exits.CodeBundle},
		"a named seat":   {offHostCheckout, func(w *world) []byte { return w.issued(w.lxcBundle("probe"), seat.KindToken, "syt_tok~1") }, exits.CodeBundle},
		"seat 10000":     {offHostCheckout, func(w *world) []byte { return w.issued(w.lxcBundle("10000"), seat.KindToken, "syt_tok~1") }, exits.CodeBundle},
		"a relative one": {"thing", func(w *world) []byte { return w.issued(w.lxcBundle("2"), seat.KindToken, "syt_tok~1") }, exits.CodeUsage},
		"not a bundle":   {offHostCheckout, func(*world) []byte { return []byte(`{"v":1}`) }, exits.CodeBundle},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			_, err := w.placeOffHost(c.checkout, c.data(w))
			e, ok := errors.AsType[*exits.Error](err)
			if !ok || e.Code != c.code {
				t.Fatalf("error %v, want %s", err, c.code)
			}
			if w.exists(w.home.Root.Path() + "/.config") {
				t.Fatal("a refusal placed something")
			}
		})
	}
}

// Plan 00269 decision 4.1-a (c): the container names the handle of the LXC seat placed for its
// checkout in a team, so the reissue pipe types none (Plan 00265 R90).
func TestHandleOffHostNamesThePlacedSeat(t *testing.T) {
	w := newWorld(t)
	_, err := w.placeOffHost(offHostCheckout, w.issued(w.lxcBundle("2"), seat.KindToken, "syt_tok~1"))
	check(t, err)
	h, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{})
	check(t, err)
	if h.String() != "thing.2+site.lxc" {
		t.Fatalf("handle %s", h)
	}
}

// cacheRoster writes the roster cache a running member keeps in the LXC seat seatPart of the
// checkout, naming each of roles' seat parts with its role, at rev 3.
func (w *world) cacheRoster(seatPart string, roles map[string]string) {
	w.t.Helper()
	w.cacheRosterAt(seatPart, 3, roles)
}

// cacheRosterAt is cacheRoster at rev.
func (w *world) cacheRosterAt(seatPart string, rev int64, roles map[string]string) {
	w.t.Helper()
	n, err := strconv.Atoi(seatPart)
	check(w.t, err)
	members := map[string]proto.RosterMember{}
	for part, role := range roles {
		members[w.lxcBundle(part).UserID] = proto.RosterMember{Role: role, HumanText: true}
	}
	server := paths.ServerName(w.team)
	r := proto.Roster{
		Team: w.team.String(), Name: "Operations", Rev: rev, Humans: []string{"@alice:" + server}, Members: members,
		Rooms: proto.SideRooms{Questions: "!" + strings.Repeat("q", 43), Reports: "!" + strings.Repeat("r", 43)},
		Forge: proto.Forge{Kind: proto.ForgeGitHub, Org: "example-org"}, Limits: proto.DefaultLimits(),
	}
	l, err := paths.LXCLayout(w.home.Root.Path(), paths.GuestRuntimeDir(seatKey(w.t, n)), seatKey(w.t, n))
	check(w.t, err)
	check(w.t, state.Write(w.home.Root, l.Seat(w.team).RosterCache(), state.RosterCache{Rev: rev, Content: r.Encode().Compact()}))
}

// A coordinator handed over: each seat's role is read from the newest roster any seat caches, so
// a seat whose own cache predates the handover is not taken for the coordinator. A cache that
// does not decode is no cache, and one seat alone is named without reading any.
func TestHandleOffHostReadsTheNewestRoster(t *testing.T) {
	w := newWorld(t)
	for _, n := range []string{"2", "5"} {
		_, err := w.placeOffHost(offHostCheckout, w.issued(w.lxcBundle(n), seat.KindToken, "syt_tok~1"))
		check(t, err)
	}
	w.cacheRosterAt("2", 3, map[string]string{"2": proto.RoleCoordinator, "5": proto.RoleWorker})
	w.cacheRosterAt("5", 4, map[string]string{"2": proto.RoleWorker, "5": proto.RoleCoordinator})
	h, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Role: proto.RoleCoordinator})
	check(t, err)
	if h.String() != "thing.5+site.lxc" {
		t.Fatalf("the coordinator after the handover: %s", h)
	}
	one := newWorld(t)
	_, err = one.placeOffHost(offHostCheckout, one.issued(one.lxcBundle("2"), seat.KindToken, "syt_tok~1"))
	check(t, err)
	l, err := paths.LXCLayout(one.home.Root.Path(), paths.GuestRuntimeDir(seatKey(t, 2)), seatKey(t, 2))
	check(t, err)
	check(t, state.Write(one.home.Root, l.Seat(one.team).RosterCache(), state.RosterCache{Rev: 3, Content: []byte(`{"v":9}`)}))
	if h, err := HandleOffHost(one.home, one.team, offHostCheckout, Pick{}); err != nil || h.String() != "thing.2+site.lxc" {
		t.Fatalf("one seat with a bad cache: %s %v", h, err)
	}
	if _, err := HandleOffHost(one.home, one.team, offHostCheckout, Pick{Role: proto.RoleWorker}); err == nil {
		t.Fatal("a bad cache gave the seat a role")
	}
}

// Plan 00269 decision 4.1-a (d): with several LXC seats of a team placed for the checkout, the
// caller names the one to renew by its role, in words (R90), as the roster the running seats
// keep says; a role that names no seat or several is refused, saying each seat's role.
func TestHandleOffHostChoosesByRole(t *testing.T) {
	w := newWorld(t)
	for _, n := range []string{"2", "5", "7"} {
		_, err := w.placeOffHost(offHostCheckout, w.issued(w.lxcBundle(n), seat.KindToken, "syt_tok~1"))
		check(t, err)
	}
	roles := map[string]string{"2": proto.RoleWorker, "5": proto.RoleCoordinator, "7": proto.RoleWorker}
	for n := range roles {
		w.cacheRoster(n, roles)
	}
	h, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Role: proto.RoleCoordinator})
	check(t, err)
	if h.String() != "thing.5+site.lxc" {
		t.Fatalf("the coordinator's handle: %s", h)
	}
	for role, code := range map[string]string{"": exits.CodeAmbiguousMember, proto.RoleWorker: exits.CodeAmbiguousMember, proto.RoleProbe: exits.CodeUsage, "chef": exits.CodeUsage} {
		_, err := HandleOffHost(w.home, w.team, offHostCheckout, Pick{Role: role})
		e, ok := errors.AsType[*exits.Error](err)
		if !ok || e.Code != code {
			t.Errorf("role %q: %v, want %s", role, err, code)
			continue
		}
		if code != exits.CodeUsage && (!strings.Contains(err.Error(), "coordinator") || !strings.Contains(err.Error(), "2 workers") || strings.Contains(err.Error(), "thing.")) {
			t.Errorf("role %q: the refusal does not say the seats' roles in words: %v", role, err)
		}
	}
	// Seats whose sessions never ran have no roster: their roles are unknown, so none is chosen.
	fresh := newWorld(t)
	for _, n := range []string{"2", "5"} {
		_, err := fresh.placeOffHost(offHostCheckout, fresh.issued(fresh.lxcBundle(n), seat.KindToken, "syt_tok~1"))
		check(t, err)
	}
	_, err = HandleOffHost(fresh.home, fresh.team, offHostCheckout, Pick{Role: proto.RoleCoordinator})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeNotFound || !strings.Contains(err.Error(), "2 seats whose role is not known yet") {
		t.Errorf("seats with no roster yet: %v", err)
	}
}

// None placed for the checkout is not-found, several are ambiguous, and a checkout the key cannot
// take is usage: each refused, with nothing placed.
func TestHandleOffHostRefuses(t *testing.T) {
	none := newWorld(t)
	_, err := HandleOffHost(none.home, none.team, offHostCheckout, Pick{})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeNotFound {
		t.Errorf("none placed: %v", err)
	}
	two := newWorld(t)
	for _, n := range []string{"2", "5"} {
		_, err := two.placeOffHost(offHostCheckout, two.issued(two.lxcBundle(n), seat.KindToken, "syt_tok~1"))
		check(t, err)
	}
	_, err = HandleOffHost(two.home, two.team, offHostCheckout, Pick{})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeAmbiguousMember {
		t.Errorf("two placed: %v", err)
	}
	_, err = HandleOffHost(two.home, two.team, "thing", Pick{})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeUsage {
		t.Errorf("a relative checkout: %v", err)
	}
	other := newWorld(t)
	_, err = other.placeOffHost("/srv/checkouts/other", other.issued(other.lxcBundle("2"), seat.KindToken, "syt_tok~1"))
	check(t, err)
	_, err = HandleOffHost(other.home, other.team, offHostCheckout, Pick{})
	if e, ok := errors.AsType[*exits.Error](err); !ok || e.Code != exits.CodeNotFound {
		t.Errorf("another checkout's seat: %v", err)
	}
}
