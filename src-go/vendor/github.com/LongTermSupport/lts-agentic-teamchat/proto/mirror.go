package proto

import (
	"errors"
	"fmt"
	"slices"
)

// MirrorType is the roster mirror (Plan 00024): a state event in each comms room, under key "",
// written by the admin alone. The reader and the sender are in no room with the roster, so this is
// how they learn the acting coordinator and the declared humans, and all they learn of it.
const MirrorType = "teamchat.roster_mirror"

// MirrorBoundMS is how old, by the homeserver's own stamp of the event, a mirror may be and still be
// acted on: one health tick (60 s), one missed tick and 30 s of slack. It is the longest a replaced
// coordinator can go unnoticed, and an owner's number; a caller may be given another.
const MirrorBoundMS int64 = 150_000

const mirrorVersion = 1

var (
	// ErrNoMirror is no admin mirror in the state read: absent, or only another sender's.
	ErrNoMirror = errors.New("the roster mirror is absent: no admin event of its type")
	// ErrStaleMirror is a mirror whose homeserver stamp is outside the bound, or is none.
	ErrStaleMirror = errors.New("the roster mirror is out of date by the homeserver's stamp")
)

// Mirror is what the mirror carries: the roster's revision, the acting coordinator ("" while the
// roster names none open), the declared humans and the time the admin wrote it by its own clock,
// which is informational and never trusted.
type Mirror struct {
	Rev         int64
	Coordinator string
	Humans      []string
	WrittenMS   int64
}

// MayRequest is whether sender may be taken as the coordinator whose request is acted on: only the
// exact account the mirror names. An empty coordinator, which the mirror carries while the roster
// names none open, permits a request from no one, and an empty sender is never the coordinator;
// neither is a wildcard or an unset default.
func (m Mirror) MayRequest(sender string) bool {
	return m.Coordinator != "" && sender == m.Coordinator
}

// Approves is whether sender is one of the declared humans, whose approval counts: only an exact
// account in the list. An empty list approves nothing, and an empty sender is no human.
func (m Mirror) Approves(sender string) bool {
	return sender != "" && slices.Contains(m.Humans, sender)
}

// MirrorContent is r's mirror content, written at writtenMS.
func MirrorContent(r Roster, writtenMS int64) Value {
	coordinator, open := r.Coordinator()
	if !open {
		coordinator = ""
	}
	humans := make([]Value, 0, len(r.Humans))
	for _, h := range sortedUnion(r.Humans, nil) {
		humans = append(humans, Str(h))
	}
	return Obj(
		M("v", Int(mirrorVersion)), M("rev", Int(r.Rev)), M("coordinator", Str(coordinator)),
		M("humans", Arr(humans...)), M("written_ms", Int(writtenMS)),
	)
}

// DecodeMirror reads a mirror's content strictly: exactly the five keys, each of its kind, the
// version this reader knows, and every user id well formed.
func DecodeMirror(content Value) (Mirror, error) {
	if content.Kind() != KindObject {
		return Mirror{}, errors.New("the roster mirror is not an object")
	}
	for _, m := range content.Members() {
		if !slices.Contains(mirrorKeys, m.Key) {
			return Mirror{}, fmt.Errorf("the roster mirror carries the unknown key %q", m.Key)
		}
	}
	var out Mirror
	for _, step := range []func(Value, *Mirror) error{mirrorVersionOf, mirrorRevOf, mirrorCoordinatorOf, mirrorHumansOf, mirrorWrittenOf} {
		if err := step(content, &out); err != nil {
			return Mirror{}, err
		}
	}
	return out, nil
}

// mirrorKeys are the five keys a mirror carries, and the only ones.
var mirrorKeys = []string{"v", "rev", "coordinator", "humans", "written_ms"}

// mirrorKey is the value under k, or the error that the mirror has none.
func mirrorKey(content Value, k string) (Value, error) {
	v, ok := content.Get(k)
	if !ok {
		return Value{}, fmt.Errorf("the roster mirror has no %q", k)
	}
	return v, nil
}

// mirrorCount is the non-negative integer under k.
func mirrorCount(content Value, k string) (int64, error) {
	v, err := mirrorKey(content, k)
	if err != nil {
		return 0, err
	}
	if v.Kind() != KindInt || v.Int() < 0 {
		return 0, fmt.Errorf("the roster mirror's %q is not a non-negative integer", k)
	}
	return v.Int(), nil
}

func mirrorVersionOf(content Value, _ *Mirror) error {
	v, err := mirrorKey(content, "v")
	if err != nil {
		return err
	}
	if v.Kind() != KindInt || v.Int() != mirrorVersion {
		return errors.New("the roster mirror is not a version this reader knows")
	}
	return nil
}

func mirrorRevOf(content Value, out *Mirror) (err error) {
	out.Rev, err = mirrorCount(content, "rev")
	return err
}

func mirrorWrittenOf(content Value, out *Mirror) (err error) {
	out.WrittenMS, err = mirrorCount(content, "written_ms")
	return err
}

func mirrorCoordinatorOf(content Value, out *Mirror) error {
	v, err := mirrorKey(content, "coordinator")
	if err != nil {
		return err
	}
	if v.Kind() != KindString || (v.Str() != "" && !userIDForm(v.Str())) {
		return errors.New("the roster mirror's coordinator is not a user id or empty")
	}
	out.Coordinator = v.Str()
	return nil
}

func mirrorHumansOf(content Value, out *Mirror) error {
	v, err := mirrorKey(content, "humans")
	if err != nil {
		return err
	}
	if v.Kind() != KindArray {
		return errors.New("the roster mirror's humans is not an array")
	}
	for _, h := range v.Items() {
		if h.Kind() != KindString || !userIDForm(h.Str()) {
			return errors.New("the roster mirror names a human that is not a user id")
		}
		out.Humans = append(out.Humans, h.Str())
	}
	return nil
}

// MirrorOf is the mirror the state read holds, judged for acting on at nowMS: the admin's event of
// the type under key "" (another sender's is ignored, as is every other type), its stamp, given by
// the homeserver as the event's origin_server_ts, within boundMS of nowMS either way, and its
// content well formed. Anything else is an error and the caller refuses: there is no fallback to a
// value kept from before. A time in the content is never read for this.
func MirrorOf(state []StateEvent, server string, nowMS, boundMS int64) (Mirror, error) {
	e, ok := adminFact(state, MirrorType, server)
	if !ok {
		return Mirror{}, ErrNoMirror
	}
	if e.OriginMS <= 0 {
		return Mirror{}, fmt.Errorf("%w: the event has no stamp", ErrStaleMirror)
	}
	if age := nowMS - e.OriginMS; age > boundMS || age < -boundMS {
		return Mirror{}, fmt.Errorf("%w: stamped %d ms from now, the bound is %d", ErrStaleMirror, age, boundMS)
	}
	return DecodeMirror(e.Content)
}
