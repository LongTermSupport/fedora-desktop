package proto

import (
	"errors"
	"fmt"
)

// ErrMailRoom is a room a mail account will not believe is its own: the check that failed is in the
// error's text. There is no fallback and no cached answer; the account refuses to act in it.
var ErrMailRoom = errors.New("not the team's mail room for this account")

func notMailRoom(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMailRoom, fmt.Sprintf(format, args...))
}

// checkMailRoomLevels holds a mail room's power levels to the account's: everyone not listed is at
// 0, and self is listed at exactly the level the design gives its kind. It reads each field for its
// kind itself and does not lean on the invariants check that runs before it, so it is held on its
// own, called with a malformed value.
func checkMailRoomLevels(content Value, self string, want int64) error {
	if def, set := content.Get("users_default"); !set || def.Kind() != KindInt || def.Int() != 0 {
		return notMailRoom("users_default is not 0")
	}
	users, set := content.Get("users")
	if !set || users.Kind() != KindObject {
		return notMailRoom("the power levels list no users")
	}
	level, listed := users.Get(self)
	if !listed || level.Kind() != KindInt || level.Int() != want {
		return notMailRoom("%s is not at level %d in the power levels", self, want)
	}
	return nil
}

// CheckMailRoom judges a room's state, read by a mail account, before the account believes anything
// in it (Plan 00024 Task 1.12). The bundle only names the room; these checks are what make it the
// team's. The reader and the sender are in no room with the roster, so they cannot learn the room
// from it, and a wrongly named or wrongly invited room must fail here and not be trusted for being
// named. kind is the bundle's, mail-in or mail-out, and self the account's own user id.
//
// It is true of the room when: the admin created it; the admin's power levels are in force and meet
// the general invariants (nothing but messages open to anyone below the highest level a member
// holds), everyone not listed is at 0, and self is at exactly the level the design gives the
// account of that kind; and the admin's link event says the room is the kind and the team the bundle
// names. Only events under state key "" count, and only the admin's. The roster mirror is judged
// separately, by MirrorOf, which takes only the admin's too.
func CheckMailRoom(state []StateEvent, server, team, self, kind string) error {
	var want int64
	switch kind {
	case PurposeMailIn:
		want = agentReportsLevel
	case PurposeMailOut:
		want = humanMainLevel
	default:
		return notMailRoom("the kind %q is neither mail-in nor mail-out", kind)
	}
	if _, ok := adminState(state, CreateType, server); !ok {
		return notMailRoom("no single create event from the admin")
	}
	power, ok := adminState(state, PowerLevelsType, server)
	if !ok {
		return notMailRoom("no power levels from the admin")
	}
	if rule := powerLevelsBroken(power.Content, server); rule != "" {
		return notMailRoom("the power levels break the design's invariants (%s)", rule)
	}
	if err := checkMailRoomLevels(power.Content, self, want); err != nil {
		return err
	}
	link, ok := adminState(state, LinkType, server)
	if !ok {
		return notMailRoom("no link event from the admin")
	}
	if got, set := link.Content.Get("purpose"); !set || got.Kind() != KindString || got.Str() != kind {
		return notMailRoom("the room's link does not say it is %s", kind)
	}
	if got, set := link.Content.Get("team"); !set || got.Kind() != KindString || got.Str() != team {
		return notMailRoom("the room's link does not name team %s", team)
	}
	return nil
}
