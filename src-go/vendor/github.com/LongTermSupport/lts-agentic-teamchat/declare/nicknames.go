package declare

import (
	"maps"
	"slices"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `nicknames` (Plan 00023, issue 160): a sparse map of agent handle to a short label a
// person reads in place of the handle. The handle stays the identity: a nickname decides no
// authority and no routing, so the field is not gated as `duties` is.

const keyNicknames = "nicknames"

// maxNicknames caps a team's `nicknames` entries. A label's own limits are proto.ValidNickname's.
const maxNicknames = 256

const nicknameMsg = "is not a nickname: 1 to 24 letters, digits, spaces, hyphens or underscores, " +
	"with no leading, trailing or doubled space"

// nicknames reads n as a `nicknames` object: at most maxNicknames agent handles, each to a
// nickname, no two alike apart from case; nil for an empty one.
func (n node) nicknames() (map[string]string, error) {
	if n.v.Kind() != proto.KindObject {
		return nil, n.fail("is not an object")
	}
	members := n.v.Members()
	if len(members) > maxNicknames {
		return nil, n.fail("holds more than " + strconv.Itoa(maxNicknames) + " entries")
	}
	var out map[string]string
	taken := map[string]string{}
	for _, m := range members {
		at := node{path: n.key(m.Key).path, v: m.Val}
		if !validHandle(m.Key) {
			return nil, at.fail(problemNotHandle)
		}
		nick, err := at.checked(proto.ValidNickname, nicknameMsg)
		if err != nil {
			return nil, err
		}
		folded := proto.NicknameKey(nick)
		if other, dup := taken[folded]; dup {
			return nil, at.fail("is worn by " + other + " already: a team's nicknames differ, apart from case")
		}
		taken[folded] = m.Key
		if out == nil {
			out = map[string]string{}
		}
		out[m.Key] = nick
	}
	return out, nil
}

// nicknamesValue is nicknames as a JSON object, keys in order.
func nicknamesValue(nicknames map[string]string) proto.Value {
	members := make([]proto.Member, 0, len(nicknames))
	for _, h := range slices.Sorted(maps.Keys(nicknames)) {
		members = append(members, proto.M(h, proto.Str(nicknames[h])))
	}
	return proto.Obj(members...)
}
