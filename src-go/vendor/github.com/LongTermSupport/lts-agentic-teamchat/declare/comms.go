package declare

import (
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `comms` (Plan 00024 Task 1.8): the three accounts of the mail channel by handle, the
// reader that posts what arrives, the sender that sends what a human approves and the room seat
// that reads the proxy's short strings. Absent is the usual team with no channel. It is an approved
// field: adding it, changing any one handle and removing it are each a difference the owner
// approves, because it creates accounts that sit next to outside mail and decides who is kept out
// of the rooms the coordinator reads. It is checked here, before approval is asked for: three
// distinct agent handles, none the coordinator, a standby or the liaison. That each is a worker in
// the roster that is not parked or a failover seat is the roster's rule, which apply meets when it
// derives the roster.

const keyComms = "comms"

var commsKeys = []string{"reader", "sender", "room_seat"}

const (
	problemCommsRepeats      = "names one seat for two of its accounts: the reader, the sender and the room seat are three distinct seats"
	problemCommsCoordinator  = "names the team's coordinator, which must never be one of the accounts that handle outside mail"
	problemCommsStandby      = "names a standby, which may take the coordinator's place and so must never handle outside mail"
	problemCommsLiaison      = "names the team's liaison, which carries messages to the humans and so must never handle outside mail"
	problemCommsNeedsHandles = "is a reader, a sender and a room seat, each an agent handle"
)

// comms reads n as a `comms` object: exactly the three keys, each an agent handle. The rules that
// need the rest of the team are checkComms'.
func (n node) comms() (proto.Comms, error) {
	f, err := n.object(commsKeys)
	if err != nil {
		return proto.Comms{}, err
	}
	var handles [3]string
	for i, k := range commsKeys {
		if handles[i], err = f.at(k).checked(validHandle, problemNotHandle); err != nil {
			return proto.Comms{}, err
		}
	}
	return proto.Comms{Reader: handles[0], Sender: handles[1], RoomSeat: handles[2]}, nil
}

// checkComms holds a team's comms to its coordinator, standbys and duties.
func checkComms(c proto.Comms, coordinator string, standbys []string, duties map[string]duty.Duty, f fields) error {
	if c == (proto.Comms{}) {
		return nil
	}
	seats := []string{c.Reader, c.Sender, c.RoomSeat}
	at := f.at(keyComms)
	for i, h := range seats {
		switch {
		case slices.Contains(seats[:i], h):
			return at.fail(problemCommsRepeats)
		case h == coordinator:
			return at.fail(problemCommsCoordinator)
		case slices.Contains(standbys, h):
			return at.fail(problemCommsStandby)
		case duties[h] == duty.Liaison:
			return at.fail(problemCommsLiaison)
		}
	}
	return nil
}

// changeComms is `approve --only comms`: --set puts the channel at the value, adding it or changing
// any of its three handles, and --remove takes it away only when given the exact value approved
// now, so a removal is approved by what it removes. The value is the three handles in the order
// reader, sender, room seat, as the approval prints them.
func changeComms(cur proto.Comms, ch Change) (proto.Comms, error) {
	if ch.Op != OpSet && ch.Op != OpRemove {
		return proto.Comms{}, badOp(ch.Field, "--set or --remove")
	}
	parts := strings.Split(ch.Value, ",")
	if len(parts) != len(commsKeys) {
		return proto.Comms{}, badValue(ch.Field)
	}
	for i, p := range parts {
		if !validHandle(p) || slices.Contains(parts[:i], p) {
			return proto.Comms{}, badValue(ch.Field)
		}
	}
	given := proto.Comms{Reader: parts[0], Sender: parts[1], RoomSeat: parts[2]}
	switch {
	case ch.Op == OpSet && given != cur:
		return given, nil
	case ch.Op == OpRemove && cur != (proto.Comms{}) && given == cur:
		return proto.Comms{}, nil
	}
	return proto.Comms{}, noChange(ch.Field)
}

// commsObject is the comms as the approved file and the team file carry it.
func commsObject(c proto.Comms) proto.Value {
	return proto.Obj(proto.M("reader", proto.Str(c.Reader)), proto.M("sender", proto.Str(c.Sender)), proto.M("room_seat", proto.Str(c.RoomSeat)))
}

// commsText is the comms as the approval prints it: the three handles in order, `-` for none.
func commsText(c proto.Comms) string {
	if c == (proto.Comms{}) {
		return none
	}
	return c.Reader + "," + c.Sender + "," + c.RoomSeat
}
