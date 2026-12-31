package health

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// SeatFacts is what the decision to suspend reads of one seat of the roster: its handle, its role
// as the roster spells it, and the model verdict of its report. A nil verdict is a launch with no
// floor or one the keeper has not judged yet.
type SeatFacts struct {
	Handle  string
	Role    string
	Verdict *string
}

// SeatsToSuspend is the handles, in order, of the seats the tick marks suspended (Plan 00003
// Task 3.3): those of a role that holds a floor whose report says the model is below it. A nil
// verdict, unverified, ok and a word not known decide nothing; the coordinator, the liaison, a
// probe, a seat already suspended and a role not known are never marked. It writes nothing and
// changes none of its input: the suspension is written through the one role writer.
func SeatsToSuspend(seats []SeatFacts) []string {
	var out []string
	for _, s := range seats {
		if s.Verdict == nil || *s.Verdict != state.VerdictBelow || !holdsAFloor(s.Role) {
			continue
		}
		out = append(out, s.Handle)
	}
	slices.Sort(out)
	return out
}

// SeatsWithAProblemVerdict is the handles, in order, of the seats of a role that holds a floor whose
// report says its link has no reading of the keeper: the word stale or unreadable. The tick tells the
// team of them as a problem. It decides no demotion (those words are no reading, never below), writes
// nothing and changes none of its input.
func SeatsWithAProblemVerdict(seats []SeatFacts) []string {
	var out []string
	for _, s := range seats {
		if s.Verdict == nil || !proto.ModelVerdictIsProblem(*s.Verdict) || !holdsAFloor(s.Role) {
			continue
		}
		out = append(out, s.Handle)
	}
	slices.Sort(out)
	return out
}

// verdictProblems is the tick's problem line for the seats whose verdict has no reading of their
// keeper: one line for the team, its handles in order, the fix naming the keeper's log. A view that
// did not read has no members and so raises none; a member of the record with no entry in the roster's
// roles reads as no role and raises none, which is the record and the roster disagreeing and decides
// nothing here; a seat with no verdict raises none either, since
// the report cannot tell a launch with no floor from a keeper that never judged (Plan 00003 Task 3.5).
func verdictProblems(v View) []status.Problem {
	seats := make([]SeatFacts, 0, len(v.Members))
	for _, m := range v.Members {
		f := SeatFacts{Handle: m.Handle, Role: v.Roles[m.Handle]}
		if word, ok := v.Verdicts[m.Handle]; ok {
			f.Verdict = &word
		}
		seats = append(seats, f)
	}
	handles := SeatsWithAProblemVerdict(seats)
	if len(handles) == 0 {
		return nil
	}
	return []status.Problem{{
		What: verdictLineText(handles),
		Fix:  "read the seat's keeper log in its run directory; a keeper that stopped is started again by a new session, one that cannot read its observation says so there",
	}}
}

// verdictLineMax keeps the line inside the 512 bytes a problem may hold, with room for the count: a
// record with a problem longer than that is refused whole, and the team would have no status.
const verdictLineMax = 480

// verdictLineText names the handles, in the order given, as many as fit verdictLineMax and counts
// the rest.
func verdictLineText(handles []string) string {
	const lead = "a seat's model verdict has no reading of its keeper: "
	line := lead
	for i, h := range handles {
		next := line + h
		if i > 0 {
			next = line + ", " + h
		}
		if len(next) > verdictLineMax {
			return fmt.Sprintf("%s and %d more", strings.TrimRight(line, " "), len(handles)-i)
		}
		line = next
	}
	return line
}

// holdsAFloor is whether a seat of this role is demoted for a model below its floor: the role's own
// contract says, and a role that is none holds none. A coordinator or a liaison holds none, so the
// team is not told of a link with no reading of the keeper for a seat the host never demotes.
func holdsAFloor(role string) bool {
	r, known := roles.Parse(role)
	if !known {
		return false
	}
	c, ok := roles.ContractOf(r)
	return ok && c.HoldsFloor
}
