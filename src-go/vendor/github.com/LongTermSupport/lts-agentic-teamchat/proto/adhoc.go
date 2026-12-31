package proto

import (
	"errors"
	"fmt"
)

// AdHocInviteError is the invitee an ad hoc room's invitation refuses, and why.
type AdHocInviteError struct {
	ID     string
	Reason string
}

func (e *AdHocInviteError) Error() string {
	return fmt.Sprintf("teamchat ad hoc room: cannot invite %q: %s", e.ID, e.Reason)
}

// CheckAdHocInvitees is whether every invitee may be invited to an ad hoc room: each is a
// declared human or a non-parked rostered member of own, or of one of others. others are the
// other teams' records as those teams wrote them; an invitee is never judged by what the
// inviter says of it. The result is the invitees, as given; none, a duplicate, the admin and
// anyone no record names are errors (an *AdHocInviteError, or an error for none).
func CheckAdHocInvitees(server string, own Roster, others []Roster, invitees []string) ([]string, error) {
	if len(invitees) == 0 {
		return nil, errors.New("teamchat ad hoc room: no one to invite")
	}
	seen := make(map[string]bool, len(invitees))
	rosters := append([]Roster{own}, others...)
	for _, id := range invitees {
		if seen[id] {
			return nil, &AdHocInviteError{ID: id, Reason: "named twice"}
		}
		seen[id] = true
		if reason := adHocRefusal(server, rosters, id); reason != "" {
			return nil, &AdHocInviteError{ID: id, Reason: reason}
		}
	}
	return append([]string(nil), invitees...), nil
}

func adHocRefusal(server string, rosters []Roster, id string) string {
	if id == AdminID(server) {
		return "the admin is no member"
	}
	if ClassifyUserID(id, server) == IDNone {
		return "not a user ID on this server"
	}
	for _, r := range rosters {
		if r.Sender(id, server) != SenderNone {
			return ""
		}
	}
	return "no team record names it, or it is parked"
}
