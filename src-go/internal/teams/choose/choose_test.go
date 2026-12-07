package choose

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/coordinator"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatcheckouts"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seats"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const (
	seatChoose = "agent-bus seat choose alpha"
	setRole    = teamtest.SudoBus + "set-role alpha "
	handleOne  = "proj.1+local.podman"
	handleDev  = "proj.dev+local.podman"
	handleNew  = "proj.3+local.podman"
)

// rig is the fake machine on a terminal, and the chooser over it.
type rig struct {
	*teamtest.World
	*teamtest.Console

	c *Choose
}

// newRig offers seat 1 (free), dev (held) and 3 (new); the team's members are seat 1 and dev.
func newRig(t *testing.T) rig {
	t.Helper()
	w := teamtest.Populated(t)
	console := teamtest.Interactive(t, w)
	kit := flow.New(w.Host)
	b := board.New(w.Host)
	o := ops.New(w.Host, b.Statuses, func() { b.ForgetDevices("") })
	w.On(seatChoose, "CHOICE\t1\tfree\t"+handleOne+"\ta ccy seat\n"+
		"CHOICE\tdev\theld\t"+handleDev+"\ta ccy seat\n"+
		"CHOICE\t3\tnew\t"+handleNew+"\ta ccy seat\n"+
		"DEFAULT\t1\n", 0)
	w.On(teamtest.SudoBus+"list alpha", roster("worker", "worker"), 0)
	w.On("sudo -n -v", "", 0)
	w.On(setRole, "", 0)
	// The working directory is the populated checkout, whose seats are 1 (held) and dev.
	w.On("git rev-parse --show-toplevel", w.Checkout()+"\n", 0)
	return rig{World: w, Console: console, c: New(w.Host, kit, seats.New(w.Host, kit, o))}
}

func roster(oneIs, devIs string) string {
	return "HUMAN\towner\tjoin\n" +
		"MEMBER\t" + handleOne + "\t" + oneIs + "\tjoin\tactive\n" +
		"MEMBER\t" + handleDev + "\t" + devIs + "\tjoin\tactive\n"
}

func (h rig) seatRow(seat, state, handle string) string {
	return row(agentbus.Choice{Seat: seat, State: state, Handle: handle, Words: "a ccy seat"})
}

func (h rig) pickSeatOne() string { return "CHOOSE:" + h.seatRow("1", "free", handleOne) }

func (h rig) stdout() string { return h.Out.String() }

// gumHeader is the command line of gum call n, which carries the question it asked.
func (h rig) gumHeader(n int) string {
	if n >= len(h.Script.GumLog) {
		return ""
	}
	return h.Script.GumLog[n]
}

func TestChoosingASeatKeepingItsRolePrintsTheSeatAndChangesNothing(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + keepRole("worker")}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "1@alpha\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	if h.Fake.Called("sudo -n -v") || h.Fake.Called(setRole) {
		t.Fatalf("sudo ran though the role was kept: %v", h.Fake.Calls())
	}
	if !strings.Contains(h.ErrOut.String(), "Taking seat 1@alpha: "+handleOne+" (a ccy seat).") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	h.Script.HeadingAt(0, "New session › Team alpha · step 1/2 Seat\nteam alpha")
	h.Script.HeadingAt(1, "New session › Team alpha · step 2/2 Role\nteam alpha · seat 1 · "+handleOne)
}

func TestTheSeatAndRoleQuestionsCarryTheHeadingTheyAreGiven(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + keepRole("worker")}
	if ref, code := h.c.PickSeat(t.Context(), flow.LaunchTeam(2, 3, "alpha"), "alpha", ""); ref != "1@alpha" || code != term.ExitOK {
		t.Fatalf("%q %d: %s", ref, code, h.ErrOut.String())
	}
	h.Script.HeadingAt(0, "New session › Team 2 of 3: alpha · step 1/2 Seat\nteam alpha")
	h.Script.HeadingAt(1, "New session › Team 2 of 3: alpha · step 2/2 Role\nteam alpha · seat 1 · "+handleOne)
	if !strings.Contains(h.gumHeader(0), "--header Team alpha: which seat does this session take?") ||
		!strings.Contains(h.gumHeader(1), "--header Role of seat 1: ") {
		t.Fatalf("gum %q", h.Script.GumLog)
	}
}

func TestTheDefaultSeatIsTheOneTheWrapperNames(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + keepRole("worker")}
	h.c.Seat(t.Context(), []string{"alpha"})
	if len(h.Script.GumLog) == 0 || !strings.Contains(h.Script.GumLog[0], "--selected "+h.seatRow("1", "free", handleOne)) {
		t.Fatalf("gum %q", h.Script.GumLog)
	}
}

func TestChoosingMakeCoordinatorChangesTheRoleThroughTheSharedPath(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + coordinator.NoneChoice("alpha")}
	h.Script.Fzf = []string{"|YES"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !h.Fake.Called(setRole + handleOne + " --role=coordinator") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
	if h.stdout() != "1@alpha\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestMakeCoordinatorNamesTheHolderWhoBecomesAWorker(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", roster("worker", "coordinator"), 0)
	holder := coordinator.Holder{Handle: handleDev, Running: coordinator.Active}
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + coordinator.TakeoverChoice(holder)}
	h.Script.Fzf = []string{"|YES"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.gumHeader(1), "alpha's coordinator is "+handleDev+" (running)") {
		t.Fatalf("the role question does not name the holder and whether it runs: %q", h.gumHeader(1))
	}
	takeover := "alpha's coordinator is " + handleDev + " (running). A team has one coordinator. Remove " + handleDev +
		" as coordinator and make " + handleOne + " the coordinator instead?"
	if !strings.Contains(teamtest.Flat(h.HeaderOf(0)), takeover) || !strings.Contains(strings.Join(h.Script.FzfArgs[0], " "), "--bind=start:last") {
		t.Fatalf("the confirmation is not the takeover, defaulting to no: %q", h.HeaderOf(0))
	}
	if !h.Fake.Called(setRole+handleDev+" --role=worker") || !h.Fake.Called(setRole+handleOne+" --role=coordinator") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
}

func TestTheRoleChoicesKeepWorkerFirstAndNeverOfferAPlainCoordinator(t *testing.T) {
	for _, tc := range []struct {
		name, roster, want string
	}{
		{"none", roster("worker", "worker"), coordinator.NoneChoice("alpha")},
		{"takeover", roster("worker", "coordinator"), coordinator.TakeoverChoice(coordinator.Holder{Handle: handleDev, Running: coordinator.Active})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRig(t)
			h.On(teamtest.SudoBus+"list alpha", tc.roster, 0)
			h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + keepRole("worker")}
			if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
				t.Fatalf("exit %d: %s", code, h.ErrOut.String())
			}
			q := h.gumHeader(1)
			if !strings.Contains(q, "--selected "+keepRole("worker")) || !strings.HasSuffix(q, keepRole("worker")+" "+tc.want) {
				t.Fatalf("question %q, want the worker first and selected, then %q", q, tc.want)
			}
		})
	}
}

func TestTheCoordinatorCanStopBeingOne(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", roster("coordinator", "worker"), 0)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + stopRole}
	h.Script.Fzf = []string{"|YES"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !h.Fake.Called(setRole + handleOne + " --role=worker") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
}

func TestEscAtTheRoleQuestionLeavesTheRoleAndStillTakesTheSeat(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CANCEL"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "1@alpha\n" || h.Fake.Called("sudo -n -v") || h.Fake.Called(setRole) {
		t.Fatalf("stdout %q calls %v", h.stdout(), h.Fake.Calls())
	}
	if !strings.Contains(h.ErrOut.String(), "Its role is left as it is.") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestDecliningTheConfirmationLeavesTheRole(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + coordinator.NoneChoice("alpha")}
	h.Script.Fzf = []string{"|EXIT"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "1@alpha\n" || h.Fake.Called(setRole) {
		t.Fatalf("stdout %q calls %v", h.stdout(), h.Fake.Calls())
	}
}

func TestAChangeThatFailsFailsTheLaunchAndPrintsNoSeat(t *testing.T) {
	h := newRig(t)
	h.OnErr(setRole, "agent-bus: refused", 70)
	h.Script.Gum = []string{h.pickSeatOne(), "CHOOSE:" + coordinator.NoneChoice("alpha")}
	h.Script.Fzf = []string{"|YES"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitFailure {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "" {
		t.Fatalf("a failed launch printed a seat: %q", h.stdout())
	}
}

func TestANewSeatIsOfferedNoRoleAndSaysWhy(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{"CHOOSE:" + h.seatRow("3", "new", handleNew)}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "3@alpha\n" || len(h.Script.GumLog) != 1 {
		t.Fatalf("stdout %q gum %q", h.stdout(), h.Script.GumLog)
	}
	if !strings.Contains(h.ErrOut.String(), "Seat "+handleNew+" is new: it joins as a worker") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	if h.Fake.Called(teamtest.SudoBus + "list") {
		t.Fatal("read the team for a seat that is not in it")
	}
}

func TestASeatWithNoMemberYetIsNamedByItsHandle(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", "HUMAN\towner\tjoin\nMEMBER\t"+handleDev+"\tworker\tjoin\tactive\n", 0)
	h.Script.Gum = []string{h.pickSeatOne()}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if want := "Seat " + handleOne + " has no member in alpha yet: it joins as a worker."; !strings.Contains(h.ErrOut.String(), want) {
		t.Fatalf("stderr %q lacks %q", h.ErrOut.String(), want)
	}
}

func TestLeavingTheSeatChooserStartsNothing(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{"CANCEL"}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "" || !strings.Contains(h.ErrOut.String(), "No seat chosen; nothing started.") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.ErrOut.String())
	}
}

func TestWithoutGumItNamesTheInstallNotASeat(t *testing.T) {
	h := newRig(t)
	h.c.Kit.LookPath = func(name string) (string, error) {
		if name == "gum" {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + name, nil
	}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != 78 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "gum is not installed") || strings.Contains(h.ErrOut.String(), "1@alpha") {
		t.Fatalf("stderr %q: it names no seat to type (Plan 00265 R90), only the install", h.ErrOut.String())
	}
}

func TestAFailedLookForGumIsNotTakenAsNotInstalled(t *testing.T) {
	h := newRig(t)
	h.c.Kit.LookPath = func(name string) (string, error) {
		if name == "gum" {
			return "", &fs.PathError{Op: "stat", Path: "/opt/bin/gum", Err: fs.ErrPermission}
		}
		return "/usr/bin/" + name, nil
	}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code == term.ExitOK {
		t.Fatalf("exit %d: a failed look is not a seat chosen", code)
	}
	out := h.ErrOut.String()
	if !strings.Contains(out, "could not look for gum: ") || strings.Contains(out, "not installed") {
		t.Fatalf("stderr %q", out)
	}
}

func TestTheWrappersRefusalIsTheExitCode(t *testing.T) {
	h := newRig(t)
	h.OnErr(seatChoose, "agent-bus: team alpha is not running here", 78)
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != 78 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "the seats of team alpha could not be listed (agent-bus seat choose exited 78") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

// A code of agent-bus's that ccy-teams does not document (69, unreachable) is said, and the
// launch fails with 1 (term.FromChild).
func TestAWrapperCodeTheToolsDoNotDocumentIsAFailure(t *testing.T) {
	h := newRig(t)
	h.OnErr(seatChoose, "agent-bus: the homeserver did not answer", 69)
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "agent-bus seat choose exited 69") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestAnUnreadableTeamFailsBeforeAnyRoleIsOffered(t *testing.T) {
	h := newRig(t)
	h.OnErr(teamtest.SudoBus+"list alpha", "sudo: a password is required", 1)
	h.Script.Gum = []string{h.pickSeatOne()}
	if code := h.c.Seat(t.Context(), []string{"alpha"}); code != term.ExitFailure {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.stdout() != "" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestSeatTakesExactlyOneTeam(t *testing.T) {
	h := newRig(t)
	for _, args := range [][]string{nil, {"a", "b"}} {
		if code := h.c.Seat(t.Context(), args); code != term.ExitUsage {
			t.Fatalf("%v exit %d", args, code)
		}
	}
}

func TestDescribeNamesTheSeatAndItsRole(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", roster("coordinator", "worker"), 0)
	if code := h.c.Describe(t.Context(), []string{"1@alpha,dev@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if want := "1@alpha (coordinator), dev@alpha (worker)\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	if h.Fake.Called("sudo -n -v") {
		t.Fatal("asked for a password to describe a launch")
	}
}

func TestDescribeFollowsEachSeatWithItsTeamsDescription(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, "agent_bus_address: 192.0.2.10\nagent_bus_teams:\n"+
		"  - team: alpha\n    port: 6167\n    description: \"Builds the example site\"\n"+
		"  - team: beta\n    port: 6168\n")
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	h.On(teamtest.SudoBus+"list alpha", roster("worker", "worker"), 0)
	if code := h.c.Describe(t.Context(), []string{"1@alpha,3@beta"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	want := "1@alpha (worker): Builds the example site, 3@beta (new seat: it joins as a worker)\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
}

func TestDescribeStillNamesTheSeatsWhenTheDescriptionsCannotBeRead(t *testing.T) {
	h := newRig(t)
	// A host_vars the reader refuses: the descriptions cannot be read.
	h.WriteHostVars(t, "agent_bus_teams:\n  - team: alpha\n    port: port\n")
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	if code := h.c.Describe(t.Context(), []string{"1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.stdout(), "1@alpha (") || strings.Contains(h.stdout(), ": ") || !strings.Contains(h.ErrOut.String(), "declare: line 3: the port is not a number") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.ErrOut.String())
	}
}

func TestDescribeReadsEachTeamOnce(t *testing.T) {
	h := newRig(t)
	h.Spawned()
	h.c.Describe(t.Context(), []string{"1@alpha,dev@alpha"})
	if n := h.Spawned()["agent-bus list"]; n != 1 {
		t.Fatalf("read the team %d times", n)
	}
}

func TestDescribeSaysWhyARoleIsUnknown(t *testing.T) {
	h := newRig(t)
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	h.OnErr(teamtest.SudoBus+"list alpha", "sudo: a password is required", 1)
	if code := h.c.Describe(t.Context(), []string{"1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.stdout(), "1@alpha (role unknown: ") {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestDescribeAnUnusedSeatIsNew(t *testing.T) {
	h := newRig(t)
	h.RemoveSeat(t, h.Checkout(), "alpha", "1")
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	h.c.Describe(t.Context(), []string{"3@alpha"})
	if want := "3@alpha (new seat: it joins as a worker)\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
}

func TestDescribeWritesThePrefixFirstSoTheLauncherNeedsNoEcho(t *testing.T) {
	h := newRig(t)
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	h.On(teamtest.SudoBus+"list alpha", roster("coordinator", "worker"), 0)
	if code := h.c.Describe(t.Context(), []string{"--prefix", "  Team:    ", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if want := "  Team:    1@alpha (coordinator)\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	h = newRig(t)
	h.c.Describe(t.Context(), []string{"--prefix", "  Team:    ", ""})
	if want := "  Team:    none\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	h = newRig(t)
	if code := h.c.Describe(t.Context(), []string{"--prefix"}); code != term.ExitUsage {
		t.Fatalf("exit %d", code)
	}
}

// S-C4: the launch block names every team of the session with its seat, role and description.
func TestDescribeBlockNamesEveryTeamWithSeatRoleAndDescription(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, "agent_bus_address: 192.0.2.10\nagent_bus_teams:\n"+
		"  - team: alpha\n    port: 6167\n    description: \"Builds the example site\"\n"+
		"  - team: beta\n    port: 6168\n")
	h.On(teamtest.SudoBus+"list alpha", roster("coordinator", "worker"), 0)
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha,3@beta"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	want := "This session is on 2 teams:\n" +
		"  alpha  seat 1 (coordinator)  Builds the example site\n" +
		"  beta   seat 3 (new seat: it joins as a worker)  (no description)\n" +
		"Any human listed in these teams can direct this session as you can.\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
}

// Plan 00177 Task 12.1: a seat list agent-bus refused (here a checkout ccy never ran in) says
// nothing of whether a seat exists, so its seats are not called new.
func TestDescribeBlockOfAnUnreadSeatListSaysTheRoleIsUnknown(t *testing.T) {
	h := newRig(t)
	bare := filepath.Join(h.Root, "bare")
	if err := os.MkdirAll(bare, 0o700); err != nil {
		t.Fatal(err)
	}
	h.On("git rev-parse --show-toplevel", bare+"\n", 0)
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.stdout(), "  alpha  seat 1 (role unknown: the checkout's seats could not all be read (the reason is above))  ") ||
		!strings.Contains(h.ErrOut.String(), "agent-bus: "+bare+" has no .claude/ccy/") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.ErrOut.String())
	}
}

// Plan 00201 Task 2.29: the launch block, which follows every seat take, lists the session's
// checkout among the seat checkouts, so its seats are read there once the session has ended.
func TestDescribeBlockListsTheCheckoutAmongTheSeatCheckouts(t *testing.T) {
	h := newRig(t)
	store, err := h.Host.Registry()
	if err != nil {
		t.Fatal(err)
	}
	list := seatcheckouts.Of(store)
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	got, err := list.Read()
	if err != nil || !slices.Equal(got, []string{h.Checkout()}) {
		t.Fatalf("list %v, %v", got, err)
	}
	other := filepath.Join(h.Root, "other")
	if code := Block(t.Context(), h.Host, flow.New(h.Host), &strings.Builder{}, other, "1@alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if got, err = list.Read(); err != nil || !slices.Equal(got, []string{h.Checkout(), other}) {
		t.Fatalf("list %v, %v", got, err)
	}
}

func TestDescribeBlockFailsWhenTheCheckoutCannotBeListed(t *testing.T) {
	h := newRig(t)
	list := filepath.Join(h.Root, "home/.local/state/ccy/seat-checkouts")
	if err := os.MkdirAll(list, 0o700); err != nil {
		t.Fatal(err)
	}
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if h.stdout() != "" || !strings.Contains(h.ErrOut.String(), list) {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.ErrOut.String())
	}
}

// Plan 00209 Task 4.2: a teamchat team's seat is not on agent-bus, so its role is not read there
// (where it would read as a new seat); the block says which bus it is on. A team the launch could
// not resolve stops the block.
func TestDescribeBlockNamesATeamchatSeatWithoutAskingAgentBus(t *testing.T) {
	h := newRig(t)
	h.c.Teamchat = func(_ context.Context, team string) (bool, error) { return team == "beta", nil }
	h.On(teamtest.SudoBus+"list alpha", roster("coordinator", "worker"), 0)
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha,3@beta"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.stdout(), "  beta   seat 3 ("+teamchatSeatWords+")  ") || h.Fake.Called(teamtest.SudoBus+"list beta") {
		t.Fatalf("stdout %q", h.stdout())
	}
	h = newRig(t)
	h.c.Teamchat = func(context.Context, string) (bool, error) { return false, errors.New("undecided") }
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha"}); code != term.ExitFailure || h.stdout() != "" {
		t.Fatalf("exit %d, stdout %q", code, h.stdout())
	}
}

func TestDescribeBlockOfOneTeamSaysSo(t *testing.T) {
	h := newRig(t)
	h.RemoveSeat(t, h.Checkout(), "alpha", "1")
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	if code := h.c.Describe(t.Context(), []string{"--block", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.stdout(), "This session is on 1 team:\n  alpha  seat 1 ") ||
		!strings.HasSuffix(h.stdout(), "\nAny human listed in this team can direct this session as you can.\n") {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestDescribeBlockNeedsAListOfSeatsAndIsNotCombinedWithPrefix(t *testing.T) {
	for _, args := range [][]string{{"--block"}, {"--block", ""}, {"--block", "alpha"}, {"--block", "--prefix", "x", "1@a"}} {
		h := newRig(t)
		if code := h.c.Describe(t.Context(), args); code != term.ExitUsage {
			t.Fatalf("%v exit %d", args, code)
		}
		if h.stdout() != "" {
			t.Fatalf("%v stdout %q", args, h.stdout())
		}
	}
}

func TestDescribeNothingAndATeamAlone(t *testing.T) {
	h := newRig(t)
	h.c.Describe(t.Context(), []string{""})
	if h.stdout() != "none\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	h = newRig(t)
	h.c.Describe(t.Context(), []string{"alpha"})
	if h.stdout() != "alpha\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// TestBlockTextsKeepTheirBytes: the launch block's head and seat line, named for Plan 00201's
// m7_check (Task 2.24), are the lines they were before they were named.
func TestBlockTextsKeepTheirBytes(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{fmt.Sprintf(blockHead, 1, blockNounOne), "This session is on 1 team:"},
		{fmt.Sprintf(blockHead, 2, blockNounMany), "This session is on 2 teams:"},
		{fmt.Sprintf(blockLine, "a    ", "1", "worker", "about"), "  a      seat 1 (worker)  about"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
