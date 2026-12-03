package guest

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
)

const (
	msgHandleCheckout exits.Template = "teamchat seat handle takes --checkout DIR, an absolute, clean path"
	msgHandleNone     exits.Template = "no LXC seat of team {} is placed for this checkout: place one with member add --kind lxc piped into teamchat seat place-lxc"
	msgHandleSeveral  exits.Template = "{} LXC seats of team {} are placed for this checkout ({}): name the one to renew by its role with --role (coordinator or worker), or remove the extra ones with teamchat guest remove"
	msgHandleNoRole   exits.Template = "no LXC seat of team {} placed for this checkout is the {} ({}); a seat's role is known once its session has run"
	msgHandleSameRole exits.Template = "more than one LXC seat of team {} placed for this checkout is a {} ({}), so --role cannot choose one: remove the extra ones with teamchat guest remove"
	msgHandleRole     exits.Template = "teamchat seat handle takes --role coordinator, worker or probe"
	msgHandleBundle   exits.Template = "the seat of team {} placed for this checkout holds a seat.json that is not its own: place it again with teamchat seat place-lxc"
)

// roleUnknown is a placed seat whose role its roster cache does not name: one whose session has
// not run since it was placed.
const roleUnknown = ""

// placedSeat is a seat found placed for the checkout, with its role as its roster cache says.
type placedSeat struct {
	handle proto.Handle
	role   string
}

// HandleOffHost is `seat handle` (Plan 00269 decision 4.1-a parts (c) and (d)): the handle of the
// LXC seat of team placed for checkout in this user's home by `seat place-lxc`, so the reissue
// pipe that gives it a new credential takes its handle from the container, never from a person
// (Plan 00265 R90). The seat is found as place-lxc keyed it (team, checkout, seat number): every
// key a seat number can make is matched against the keyed seats here, and the one found must hold
// a seat.json of team whose handle has that seat number. With role, only the seats whose roster
// cache (the roster the running seat keeps) gives them that role count, so the caller chooses
// among several in words. None is not-found, several ambiguous, each refusal saying the seats'
// roles; nothing is changed.
func HandleOffHost(h *Identity, team paths.TeamID, checkout, role string) (proto.Handle, error) {
	if !paths.ValidGuestPath(checkout) {
		return proto.Handle{}, exits.New(exits.CodeUsage, nil, msgHandleCheckout)
	}
	if role != "" && role != proto.RoleCoordinator && role != proto.RoleWorker && role != proto.RoleProbe {
		return proto.Handle{}, exits.New(exits.CodeUsage, nil, msgHandleRole)
	}
	found, err := placedOffHost(h, team, checkout)
	if err != nil {
		return proto.Handle{}, err
	}
	if len(found) == 0 {
		return proto.Handle{}, exits.New(exits.CodeNotFound, &team, msgHandleNone, exits.Name(team.String()))
	}
	if role == "" {
		if len(found) == 1 {
			return found[0].handle, nil
		}
		return proto.Handle{}, exits.New(exits.CodeAmbiguousMember, &team, msgHandleSeveral,
			exits.Count(int64(len(found))), exits.Team(team), rolesInWords(found))
	}
	var chosen []proto.Handle
	for _, s := range found {
		if s.role == role {
			chosen = append(chosen, s.handle)
		}
	}
	switch len(chosen) {
	case 0:
		return proto.Handle{}, exits.New(exits.CodeNotFound, &team, msgHandleNoRole, exits.Team(team), exits.Words(role), rolesInWords(found))
	case 1:
		return chosen[0], nil
	}
	return proto.Handle{}, exits.New(exits.CodeAmbiguousMember, &team, msgHandleSameRole, exits.Team(team), exits.Words(role), rolesInWords(found))
}

// rolesInWords is the placed seats counted by role, such as "a coordinator, 2 workers"; no seat
// is named, by number or handle.
func rolesInWords(found []placedSeat) exits.Fill {
	var fills []exits.Fill
	for _, part := range roleCounts(found) {
		fills = append(fills, exits.Words(part))
	}
	return exits.Join(", ", fills...)
}

// roleCounts is each role's count among the placed seats, in words.
func roleCounts(found []placedSeat) []string {
	count := map[string]int{}
	for _, s := range found {
		count[s.role]++
	}
	var parts []string
	for _, role := range []string{proto.RoleCoordinator, proto.RoleWorker, proto.RoleProbe, roleUnknown} {
		n := count[role]
		switch {
		case n == 0:
			continue
		case role == roleUnknown && n == 1:
			parts = append(parts, "a seat whose role is not known yet")
		case role == roleUnknown:
			parts = append(parts, strconv.Itoa(n)+" seats whose role is not known yet")
		case n == 1:
			parts = append(parts, "a "+role)
		default:
			parts = append(parts, strconv.Itoa(n)+" "+role+"s")
		}
	}
	return parts
}

// placedOffHost is every LXC seat of team placed for checkout, with its role.
func placedOffHost(h *Identity, team paths.TeamID, checkout string) ([]placedSeat, error) {
	numbers := make(map[string]int, paths.MaxLXCSeat)
	for n := 1; n <= paths.MaxLXCSeat; n++ {
		numbers[paths.LXCSeatKey(team, checkout, n).String()] = n
	}
	entries, err := h.Root.Entries(h.Root.Path() + "/.config/" + paths.Product + "/lxc")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var found []placedSeat
	for _, e := range entries {
		n, ok := numbers[e.Name]
		if !ok {
			continue
		}
		s, placed, err := placedHandle(h, team, paths.LXCSeatKey(team, checkout, n), n)
		if err != nil {
			return nil, err
		}
		if placed {
			found = append(found, s)
		}
	}
	return found, nil
}

// placedHandle is team's seat under key k with its role, placed is false when it has no
// seat.json; one whose handle is not of seat number n and type lxc is refused.
func placedHandle(h *Identity, team paths.TeamID, k paths.SeatKey, n int) (placedSeat, bool, error) {
	l, err := h.layout(k)
	if err != nil {
		return placedSeat{}, false, err
	}
	f, err := h.Root.Read(l.Seat(team).Bundle(), seat.MaxBundle)
	if errors.Is(err, fs.ErrNotExist) {
		return placedSeat{}, false, nil
	}
	if err != nil {
		return placedSeat{}, false, err
	}
	b, err := seat.DecodeBundle(f.Data)
	if err != nil || b.Team != team {
		return placedSeat{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	handle := b.Handle()
	if handle.Type != status.KindLXC || handle.Seat != strconv.Itoa(n) {
		return placedSeat{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	role, err := cachedRole(h, l.Seat(team), b)
	return placedSeat{handle: handle, role: role}, true, err
}

// cachedRole is the role the seat's roster cache gives the seat's own user: roleUnknown when there
// is no cache (its session has not run since it was placed) or the cache is not this team's
// roster at its rev, so the seat is never chosen by a role it may not have. A cache file that
// cannot be read is an error.
func cachedRole(h *Identity, s paths.Seat, b seat.Bundle) (string, error) {
	c, err := state.Read(h.Root, s.RosterCache(), state.MaxRosterCache, state.DecodeRosterCache)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return roleUnknown, nil
	case err != nil:
		return roleUnknown, err
	}
	if r, ok := decodedRoster(c, b); ok {
		return r.Members[b.UserID].Role, nil
	}
	return roleUnknown, nil
}

// decodedRoster is the cache's roster, ok only when it is b's team's roster at the cache's rev.
func decodedRoster(c state.RosterCache, b seat.Bundle) (proto.Roster, bool) {
	v, perr := proto.Parse(c.Content)
	if perr == nil {
		r, derr := proto.DecodeRoster(v, b.ServerName, b.Team.String(), b.MainRoom)
		return r, derr == nil && r.Rev == c.Rev
	}
	return proto.Roster{}, false
}
