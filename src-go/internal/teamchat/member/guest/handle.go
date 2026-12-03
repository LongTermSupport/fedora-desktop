package guest

import (
	"errors"
	"io/fs"
	"strconv"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
)

const (
	msgHandleCheckout exits.Template = "teamchat seat handle takes --checkout DIR, an absolute, clean path"
	msgHandleNone     exits.Template = "no LXC seat of team {} is placed for this checkout: place one with member add --kind lxc piped into teamchat seat place-lxc"
	msgHandleSeveral  exits.Template = "{} LXC seats of team {} are placed for this checkout, so no one handle can be named: renew each on the homeserver's host, or remove the extra ones with teamchat guest remove"
	msgHandleBundle   exits.Template = "the seat of team {} placed for this checkout holds a seat.json that is not its own: place it again with teamchat seat place-lxc"
)

// HandleOffHost is `seat handle` (Plan 00269 decision 4.1-a part (c)): the handle of the LXC seat
// of team placed for checkout in this user's home by `seat place-lxc`, so the reissue pipe that
// gives it a new credential takes its handle from the container, never from a person (Plan 00265
// R90). The seat is found as place-lxc keyed it (team, checkout, seat number): every key a seat
// number can make is matched against the keyed seats here, and the one found must hold a seat.json
// of team whose handle has that seat number. None is not-found, several ambiguous; nothing is
// changed.
func HandleOffHost(h *Identity, team paths.TeamID, checkout string) (proto.Handle, error) {
	if !paths.ValidGuestPath(checkout) {
		return proto.Handle{}, exits.New(exits.CodeUsage, nil, msgHandleCheckout)
	}
	numbers := make(map[string]int, paths.MaxLXCSeat)
	for n := 1; n <= paths.MaxLXCSeat; n++ {
		numbers[paths.LXCSeatKey(team, checkout, n).String()] = n
	}
	entries, err := h.Root.Entries(h.Root.Path() + "/.config/" + paths.Product + "/lxc")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return proto.Handle{}, err
	}
	var found []proto.Handle
	for _, e := range entries {
		n, ok := numbers[e.Name]
		if !ok {
			continue
		}
		handle, placed, err := placedHandle(h, team, paths.LXCSeatKey(team, checkout, n), n)
		if err != nil {
			return proto.Handle{}, err
		}
		if placed {
			found = append(found, handle)
		}
	}
	switch len(found) {
	case 0:
		return proto.Handle{}, exits.New(exits.CodeNotFound, &team, msgHandleNone, exits.Name(team.String()))
	case 1:
		return found[0], nil
	}
	return proto.Handle{}, exits.New(exits.CodeAmbiguousMember, &team, msgHandleSeveral, exits.Name(strconv.Itoa(len(found))), exits.Name(team.String()))
}

// placedHandle is the handle of team's seat under key k, placed is false when it has no
// seat.json; one whose handle is not of seat number n and type lxc is refused.
func placedHandle(h *Identity, team paths.TeamID, k paths.SeatKey, n int) (proto.Handle, bool, error) {
	l, err := h.layout(k)
	if err != nil {
		return proto.Handle{}, false, err
	}
	f, err := h.Root.Read(l.Seat(team).Bundle(), seat.MaxBundle)
	if errors.Is(err, fs.ErrNotExist) {
		return proto.Handle{}, false, nil
	}
	if err != nil {
		return proto.Handle{}, false, err
	}
	b, err := seat.DecodeBundle(f.Data)
	if err != nil || b.Team != team {
		return proto.Handle{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	handle := b.Handle()
	if handle.Type != status.KindLXC || handle.Seat != strconv.Itoa(n) {
		return proto.Handle{}, false, exits.New(exits.CodeBundle, &team, msgHandleBundle, exits.Name(team.String()))
	}
	return handle, true, nil
}
