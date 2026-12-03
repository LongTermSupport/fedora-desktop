package hot

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/duty"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// fakeMembers is teamchat-admin's member verbs on this machine.
type fakeMembers struct {
	calls    []string
	parkErr  error
	readyErr error
}

func (f *fakeMembers) Ready(context.Context) error {
	f.calls = append(f.calls, "ready")
	return f.readyErr
}

func (f *fakeMembers) Park(_ context.Context, team, handle string) error {
	f.calls = append(f.calls, "park "+team+" "+handle)
	return f.parkErr
}

// withDuty is a v2 rig whose seat of alpha has the duty, and the member verbs wired.
func withDuty(t *testing.T, d duty.Duty) (*rig, *fakeV2) {
	t.Helper()
	r, v2 := newV2Rig(t)
	v2.desired.Seats[0].Duty = d
	r.x.Members = &fakeMembers{}
	return r, v2
}

// membersOf is the rig's member verbs fake.
func membersOf(t *testing.T, r *rig) *fakeMembers {
	t.Helper()
	m, ok := r.x.Members.(*fakeMembers)
	if !ok {
		t.Fatalf("members %T", r.x.Members)
	}
	return m
}

// A seat's duty is the team's declared fact the session's desired membership carries: asking for
// the role it has is nothing to do, and a worker is a host seat's role too.
func TestAV2RoleThatTheSeatAlreadyHasIsNothingToDo(t *testing.T) {
	for _, tc := range []struct {
		have duty.Duty
		want string
	}{{duty.Worker, "worker"}, {duty.Host, "worker"}, {duty.Coordinator, "coordinator"}} {
		r, v2 := withDuty(t, tc.have)
		if code := r.run(t, "role", session, "alpha", tc.want, "--yes"); code != term.ExitOK {
			t.Fatalf("%s as %s: exit %d:\n%s", tc.have, tc.want, code, r.ErrOut.String())
		}
		if !strings.Contains(r.ErrOut.String(), "Nothing to do") || len(v2.calls) != 0 {
			t.Fatalf("%s as %s: calls %v:\n%s", tc.have, tc.want, v2.calls, r.ErrOut.String())
		}
	}
}

// A role the seat does not have is declared, not set: the refusal names the declaration and the
// play, not "not built", and nothing changes.
func TestAV2RoleChangeIsRefusedNamingTheDeclaration(t *testing.T) {
	for _, tc := range []struct {
		have duty.Duty
		want string
	}{{duty.Worker, "coordinator"}, {duty.Coordinator, "worker"}} {
		r, v2 := withDuty(t, tc.have)
		if code := r.run(t, "role", session, "alpha", tc.want, "--yes"); code != exitConfig {
			t.Fatalf("%s as %s: exit %d", tc.have, tc.want, code)
		}
		out := r.ErrOut.String()
		for _, w := range []string{"declared", "teamchat_teams", "role apply", "coordinator"} {
			if !strings.Contains(out, w) {
				t.Fatalf("%s as %s lacks %q:\n%s", tc.have, tc.want, w, out)
			}
		}
		if strings.Contains(out, "not built") || len(v2.calls) != 0 {
			t.Fatalf("calls %v:\n%s", v2.calls, out)
		}
	}
}

func TestAV2RoleOfASeatWithNoRecordedDutyIsRefusedSayingSo(t *testing.T) {
	r, v2 := withDuty(t, "")
	if code := r.run(t, "role", session, "alpha", "worker", "--yes"); code != exitConfig {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.ErrOut.String(), "records no duty") || len(v2.calls) != 0 {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
}

func TestAV2RoleInATeamTheSessionIsNotInChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "role", session, "beta", "worker", "--yes"); code == term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.ErrOut.String(), session+" is not in beta") || len(v2.calls) != 0 {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
}

// An add's --role=worker is what a seat the declaration does not name coordinator is; the
// coordinator role and the takeover of it are declared.
func TestAV2AddWithTheWorkerRoleAddsAndTheCoordinatorRoleIsRefused(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "add", session, "beta", "--role=worker", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Contains(v2.calls, "join 2@beta") {
		t.Fatalf("calls %v", v2.calls)
	}
	r, v2 = withDuty(t, duty.Worker)
	if code := r.run(t, "add", session, "beta", "--role=coordinator", "--yes"); code != exitConfig {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.ErrOut.String(), "declared") || len(v2.calls) != 0 {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
}

// A remove of a worker seat takes --coordinator in its stride (nothing to hand over); the
// coordinator's seat is refused before anything changes.
func TestAV2RemoveWithACoordinatorOptionActsForAWorkerAndRefusesTheCoordinator(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--coordinator=demote", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Contains(v2.calls, "leave alpha") || !strings.Contains(r.ErrOut.String(), "not the coordinator") {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
	r, v2 = withDuty(t, duty.Coordinator)
	if code := r.run(t, "remove", session, "alpha", "--coordinator=hand-to=2", "--yes"); code != exitConfig {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.ErrOut.String(), "declared") || len(v2.calls) != 0 {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
}

func TestAV2MoveWithACoordinatorOptionActsForAWorker(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "move", session, "alpha", "beta", "--coordinator=demote", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Contains(v2.calls, "leave alpha") {
		t.Fatalf("calls %v", v2.calls)
	}
}

// --park removes the seat, then parks its member through teamchat-admin; the handle is read from
// the seat store before the seat is released.
func TestAV2RemoveWithParkParksTheMemberAfterTheSeatIsReleased(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Equal(v2.calls, []string{"handle alpha", "leave alpha", "parked alpha"}) ||
		!slices.Equal(membersOf(t, r).calls, []string{"ready", "park alpha proj.1+local.podman"}) {
		t.Fatalf("calls %v, member calls %v", v2.calls, membersOf(t, r).calls)
	}
	if !strings.Contains(r.ErrOut.String(), "parked") {
		t.Fatalf("stderr:\n%s", r.ErrOut.String())
	}
}

// parkAgainLine is the way on of a park that did not finish: the same command, naming the session
// and the team, never a handle to type (Plan 00265 R90).
const parkAgainLine = "run ccy-teams session remove " + session + " alpha --park again"

// noHandleToType fails when out tells a person to type a member's handle.
func noHandleToType(t *testing.T, out string) {
	t.Helper()
	if strings.Contains(out, "--handle") || strings.Contains(out, "member park") {
		t.Fatalf("a handle to type:\n%s", out)
	}
}

func TestAV2ParkThatFailsSaysTheSeatIsRemovedAndTheCommandToFinish(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	membersOf(t, r).parkErr = errors.New("sudo is not ready")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	out := r.ErrOut.String()
	if !slices.Contains(v2.calls, "leave alpha") || !strings.Contains(out, "removed from alpha but not parked") ||
		!strings.Contains(out, parkAgainLine) {
		t.Fatalf("calls %v:\n%s", v2.calls, out)
	}
	noHandleToType(t, out)
}

// The same command again, once the session is out of the team, parks the member of the seat it
// left: the handle is read from the seat it left, never typed.
func TestAV2ParkAgainAfterTheSessionLeftParksTheSeatItLeft(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	membersOf(t, r).parkErr = errors.New("sudo is not ready")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	membersOf(t, r).parkErr = nil
	r.ErrOut.Reset()
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if got := membersOf(t, r).calls; got[len(got)-1] != "park alpha proj.1+local.podman" || !slices.Contains(v2.calls, "left alpha") {
		t.Fatalf("member calls %v, calls %v", got, v2.calls)
	}
	if !strings.Contains(r.ErrOut.String(), "Parked.") {
		t.Fatalf("stderr:\n%s", r.ErrOut.String())
	}
}

// A session out of the team after a plain remove: --park parks the member of the seat it left.
func TestAV2ParkAfterAPlainRemoveParksTheSeatItLeft(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	v2.released = nil
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Equal(membersOf(t, r).calls, []string{"ready", "park alpha proj.1+local.podman"}) {
		t.Fatalf("member calls %v", membersOf(t, r).calls)
	}
}

// The seat the session left is now another session's: its member is not parked, nothing changes.
func TestAV2ParkOfASeatAnotherSessionNowHoldsChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	v2.leftHeldBy, v2.released = "ccy-other", nil
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(membersOf(t, r).calls) != 0 || len(v2.released) != 0 || !strings.Contains(r.ErrOut.String(), "ccy-other") {
		t.Fatalf("member calls %v, released %v:\n%s", membersOf(t, r).calls, v2.released, r.ErrOut.String())
	}
}

// The seat the session left is still its own (its release did not finish): it is released first,
// then its member parked.
func TestAV2ParkAgainReleasesTheSeatStillHeldThenParks(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	v2.relErr = errors.New("store busy")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code == term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	v2.relErr, v2.leftHeldBy = nil, session
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Equal(v2.released, []string{"alpha"}) || !slices.Contains(membersOf(t, r).calls, "park alpha proj.1+local.podman") {
		t.Fatalf("released %v, member calls %v", v2.released, membersOf(t, r).calls)
	}
}

// A park that finished is recorded on the seat's farewell, so the same command again finds nothing
// left to park instead of asking teamchat-admin to park a parked member.
func TestAV2ParkAgainAfterAParkThatFinishedParksNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if !slices.Contains(v2.calls, "parked alpha") {
		t.Fatalf("calls %v", v2.calls)
	}
	r.ErrOut.Reset()
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if got := membersOf(t, r).calls; len(got) != 2 || !strings.Contains(r.ErrOut.String(), "Nothing to park") {
		t.Fatalf("member calls %v:\n%s", got, r.ErrOut.String())
	}
}

// A park whose record cannot be written says the member is parked and what is not recorded.
func TestAV2ParkWhoseRecordCannotBeWrittenSaysTheMemberIsParked(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	v2.parkedErr = errors.New("disk full")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if out := r.ErrOut.String(); !strings.Contains(out, "is parked") || !strings.Contains(out, "disk full") {
		t.Fatalf("stderr:\n%s", out)
	}
}

// Run again on a session out of the team: sudo not ready parks nothing, and a seat still held
// whose release fails parks nothing and says to run the same command again.
func TestAV2ParkAgainThatCannotProceedParksNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "alpha", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	membersOf(t, r).readyErr = errors.New("no terminal")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	membersOf(t, r).readyErr, v2.leftHeldBy, v2.relErr = nil, session, errors.New("store busy")
	r.ErrOut.Reset()
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code == term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if slices.Contains(membersOf(t, r).calls, "park alpha proj.1+local.podman") || !strings.Contains(r.ErrOut.String(), parkAgainLine) {
		t.Fatalf("member calls %v:\n%s", membersOf(t, r).calls, r.ErrOut.String())
	}
}

// A seat that cannot be read changes nothing and parks nothing.
func TestAV2ParkOfASessionOutWhoseLeftSeatCannotBeReadChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	v2.leftErr = errors.New("pool unreadable")
	if code := r.run(t, "remove", session, "beta", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(membersOf(t, r).calls) != 0 || !strings.Contains(r.ErrOut.String(), "pool unreadable") {
		t.Fatalf("member calls %v:\n%s", membersOf(t, r).calls, r.ErrOut.String())
	}
}

func TestAV2ParkWhoseHandleCannotBeReadChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	v2.handleErr = errors.New("store unreadable")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if slices.Contains(v2.calls, "leave alpha") || len(membersOf(t, r).calls) != 0 || !strings.Contains(r.ErrOut.String(), "store unreadable") {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
}

func TestAV2ParkWithNoMemberVerbsWiredChangesNothing(t *testing.T) {
	r, v2 := newV2Rig(t)
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != exitConfig {
		t.Fatalf("exit %d", code)
	}
	if len(v2.calls) != 0 || !strings.Contains(r.ErrOut.String(), "teamchat-admin") || !strings.Contains(r.ErrOut.String(), "nothing was changed") {
		t.Fatalf("calls %v:\n%s", v2.calls, r.ErrOut.String())
	}
	noHandleToType(t, r.ErrOut.String())
}

// The question of a remove with --park says the member is parked and its token revoked, not that
// it says goodbye and stays; a "no" removes nothing and parks nothing.
func TestAV2ParkQuestionSaysItParksAndANoChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	c := r.interactive(t, "NO")
	if code := r.run(t, "remove", session, "alpha", "--park"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	asked := strings.Join(c.Script.GumLog, "\n")
	if len(c.Script.GumLog) != 1 || !strings.Contains(asked, "park") || !strings.Contains(asked, "token") ||
		strings.Contains(asked, "stays in the team") {
		t.Fatalf("questions %q", c.Script.GumLog)
	}
	if slices.Contains(v2.calls, "leave alpha") || slices.Contains(membersOf(t, r).calls, "park alpha proj.1+local.podman") {
		t.Fatalf("calls %v, member calls %v", v2.calls, membersOf(t, r).calls)
	}
}

// A plain remove still says the member stays in the team.
func TestAV2PlainRemoveQuestionSaysTheMemberStays(t *testing.T) {
	r, _ := withDuty(t, duty.Worker)
	c := r.interactive(t, "NO")
	if code := r.run(t, "remove", session, "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(strings.Join(c.Script.GumLog, "\n"), "stays in the team") {
		t.Fatalf("questions %q", c.Script.GumLog)
	}
}

// sudo is made ready before the question and before the first write: a refusal changes nothing.
func TestAV2ParkWhoseSudoIsNotReadyChangesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	membersOf(t, r).readyErr = errors.New("no terminal")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if slices.Contains(v2.calls, "leave alpha") || slices.Contains(membersOf(t, r).calls, "park alpha proj.1+local.podman") ||
		!strings.Contains(r.ErrOut.String(), "no terminal") {
		t.Fatalf("calls %v, member calls %v:\n%s", v2.calls, membersOf(t, r).calls, r.ErrOut.String())
	}
}

// A seat left but not released is not parked here, and the command that finishes it is printed.
func TestAV2ParkAfterAFailedReleaseSaysItWasSkippedAndHowToFinish(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	v2.relErr = errors.New("store busy")
	if code := r.run(t, "remove", session, "alpha", "--park", "--yes"); code == term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	out := r.ErrOut.String()
	if slices.Contains(membersOf(t, r).calls, "park alpha proj.1+local.podman") || !strings.Contains(out, "not parked") ||
		!strings.Contains(out, parkAgainLine) {
		t.Fatalf("member calls %v:\n%s", membersOf(t, r).calls, out)
	}
	noHandleToType(t, out)
}

// A session that never left a seat of the team has nothing to remove and nothing to park.
func TestAV2ParkOfASessionThatLeftNoSeatOfTheTeamDoesNothing(t *testing.T) {
	r, v2 := withDuty(t, duty.Worker)
	if code := r.run(t, "remove", session, "beta", "--park", "--yes"); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	out := r.ErrOut.String()
	if !strings.Contains(out, "Nothing to park") || slices.Contains(v2.calls, "leave beta") || len(membersOf(t, r).calls) != 0 {
		t.Fatalf("calls %v:\n%s", v2.calls, out)
	}
	noHandleToType(t, out)
}
