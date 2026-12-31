package declare

import (
	"maps"
	"regexp"
	"slices"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `receipt_senders` (Plan 00013 Task 4.3, D5): a sparse map of agent handle to the
// localpart of the one account of the team's server whose restart receipt counts for that seat.
// The roster carries it on the seat's member as `receipt_sender`, and the roster's own check
// refuses a sender that is a member or a human of the team.

const keyReceiptSenders = "receipt_senders"

// maxReceiptSenders caps a team's `receipt_senders` entries.
const maxReceiptSenders = 256

var receiptLocalpartRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

const receiptSenderMsg = "is not an account localpart: 1 to 64 lower-case letters, digits, dots, " +
	"underscores or hyphens, starting with a letter or digit"

func validReceiptLocalpart(s string) bool { return receiptLocalpartRe.MatchString(s) }

// receiptSenders reads n as a `receipt_senders` object: at most maxReceiptSenders agent handles,
// each to a localpart; nil for an empty one.
func (n node) receiptSenders() (map[string]string, error) {
	if n.v.Kind() != proto.KindObject {
		return nil, n.fail("is not an object")
	}
	members := n.v.Members()
	if len(members) > maxReceiptSenders {
		return nil, n.fail("holds more than " + strconv.Itoa(maxReceiptSenders) + " entries")
	}
	var out map[string]string
	for _, m := range members {
		at := node{path: n.key(m.Key).path, v: m.Val}
		if !validHandle(m.Key) {
			return nil, at.fail(problemNotHandle)
		}
		sender, err := at.checked(validReceiptLocalpart, receiptSenderMsg)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]string{}
		}
		out[m.Key] = sender
	}
	return out, nil
}

// checkReceiptSenders refuses a receipt sender that is a declared human of the team. The roster
// refuses the same once the human is enrolled; until then a human's own account would count as
// the authority for a seat, so the declaration refuses it at once.
func checkReceiptSenders(humans []string, senders map[string]string, f fields) error {
	for _, h := range slices.Sorted(maps.Keys(senders)) {
		if slices.Contains(humans, senders[h]) {
			return f.at(keyReceiptSenders).fail("names the declared human " + senders[h] + " as the receipt sender of " + h)
		}
	}
	return nil
}

// receiptSendersValue is senders as a JSON object, keys in order.
func receiptSendersValue(senders map[string]string) proto.Value {
	members := make([]proto.Member, 0, len(senders))
	for _, h := range slices.Sorted(maps.Keys(senders)) {
		members = append(members, proto.M(h, proto.Str(senders[h])))
	}
	return proto.Obj(members...)
}
