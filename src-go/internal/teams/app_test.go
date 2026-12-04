package teams

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ttyecho"
)

// harness is the fake machine and the App wired over it.
type harness struct {
	*teamtest.World

	app *App
}

func newHarness(t *testing.T) harness {
	t.Helper()
	w := teamtest.New(t)
	return harness{World: w, app: Wire(w.Host)}
}

// world is the machine with team alpha declared, built and up.
func world(t *testing.T) harness {
	t.Helper()
	w := teamtest.Populated(t)
	return harness{World: w, app: Wire(w.Host)}
}

// Plan 00257 (owner): an LXC member's session starts only from its row's menu, so the picker
// is wired with the start.
func TestThePickerIsWiredToStartAnLxcMembersSession(t *testing.T) {
	h := newHarness(t)
	if h.app.Picker.LxcSession == nil || h.app.Picker.LxcSession.AppliedDir != h.Host.AppliedDir {
		t.Fatalf("picker LxcSession %+v", h.app.Picker.LxcSession)
	}
}

// Plan 00203 M5: the picker's Running sessions view changes a session through the very
// `ccy-teams session` command the App dispatches, so the picker and the command line cannot
// differ.
func TestThePickersRunningSessionsAreTheSessionCommand(t *testing.T) {
	h := newHarness(t)
	if h.app.Picker.Session != h.app.Session || h.app.Session == nil {
		t.Fatalf("picker hot control %v, session command %v", h.app.Picker.Session, h.app.Session)
	}
}

func TestHelpPrintsTheUsageToStdout(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		h := newHarness(t)
		if code := h.app.Run([]string{flag}); code != term.ExitOK {
			t.Fatalf("%s: exit %d", flag, code)
		}
		if !strings.Contains(h.Out.String(), "ccy-teams -l|--list") || strings.Contains(h.Out.String(), "set -euo") {
			t.Fatalf("%s: usage %q", flag, h.Out.String())
		}
	}
}

func TestUsageErrors(t *testing.T) {
	cases := map[string][]string{
		"ccy-teams: unknown option '--nope'. See ccy-teams --help.\n":              {"--nope"},
		"ccy-teams: '--list' takes no further arguments. See ccy-teams --help.\n":  {"--list", "x"},
		"ccy-teams: '-l' takes no further arguments. See ccy-teams --help.\n":      {"-l", "x"},
		"ccy-teams: '--graph' takes no further arguments. See ccy-teams --help.\n": {"--graph", "x"},
	}
	for want, args := range cases {
		h := newHarness(t)
		if code := h.app.Run(args); code != term.ExitUsage {
			t.Fatalf("%v: exit %d", args, code)
		}
		if h.ErrOut.String() != want {
			t.Fatalf("%v: stderr %q", args, h.ErrOut.String())
		}
	}
}

func TestMissingCcyLibRefusesBeforeAnySubcommand(t *testing.T) {
	h := newHarness(t)
	h.app.CcyLib = filepath.Join(t.TempDir(), "absent")
	if code := h.app.Run([]string{"--list"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "CCY is not installed here ("+h.app.CcyLib+"/tmux-session.bash missing)") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	if len(h.Fake.Calls()) != 0 {
		t.Fatalf("nothing runs without CCY: %v", h.Fake.Calls())
	}
}

func TestDispatchWithNoArgumentsIsThePicker(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run(nil); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "ccy-teams needs a terminal") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	if h.Out.String() != "" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestDispatchListIsTheBoard(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"--list"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.Out.String(), "TEAM ") || !strings.Contains(h.Out.String(), "up to date") {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestDispatchGraphIsTheBoardAsAFlowchart(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"--graph"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.Out.String(), "flowchart TB\n") || !strings.Contains(h.Out.String(), "applied: up to date") {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestHelpNamesTheGraph(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run([]string{"--help"}); code != term.ExitOK || !strings.Contains(h.Out.String(), "ccy-teams --graph") {
		t.Fatalf("exit %d, usage %q", code, h.Out.String())
	}
}

func TestDispatchForCheckoutIsTheFindFlow(t *testing.T) {
	h := world(t)
	h.On("git rev-parse --is-inside-work-tree", "true\n", 0)
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	h.On("git remote get-url origin", "git@github.com:example-org/proj.git\n", 0)
	h.WriteHostVars(t, teamtest.HostVarsAlpha+"    org: example-org\n")
	if code := h.app.Run([]string{"for-checkout"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "alpha\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestDispatchChooseTeamsIsTheChooserAndItsPayloadIsTheSeatList(t *testing.T) {
	h := world(t)
	teamtest.Interactive(t, h.World)
	if code := h.app.Run([]string{"choose-teams", "--type=podman", "2@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "2@alpha\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestChooseTeamsHasNoForCheckoutChooseAnyMore(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"for-checkout", "--choose"}); code != term.ExitUsage {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
}

func TestAChooseTeamsAppKeepsStdoutForThePayloadAlone(t *testing.T) {
	a := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"choose-teams", "--type=podman"})
	if a.Payload != os.Stdout || a.Stdout != os.Stderr || a.Ops.Stdout != os.Stderr {
		t.Fatalf("payload %v stdout %v ops %v", a.Payload, a.Stdout, a.Ops.Stdout)
	}
	b := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"--list"})
	if b.Payload != os.Stdout || b.Stdout != os.Stdout {
		t.Fatalf("a command whose stdout is its output keeps it: payload %v stdout %v", b.Payload, b.Stdout)
	}
}

func TestLaunchSummaryIsDispatchedAndKeepsStdoutForThePayload(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"launch-summary", "--type=lxc"}); code != term.ExitUsage {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.ErrOut.String(), "launch-summary") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	a := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"launch-summary", "--type=podman"})
	if a.Payload != os.Stdout || a.Stdout != os.Stderr {
		t.Fatalf("payload %v stdout %v", a.Payload, a.Stdout)
	}
}

func TestDispatchRecordSeatsIsTheFindFlow(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"record-seats", "one", "two", "three"}); code != term.ExitUsage {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.ErrOut.String(), "record-seats") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestDispatchChooseSeatAndDescribeSeatsAreTheChooseFlow(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"choose-seat"}); code != term.ExitUsage ||
		!strings.Contains(h.ErrOut.String(), "'choose-seat' takes one team") {
		t.Fatalf("choose-seat: exit %d: %s", code, h.ErrOut.String())
	}
	h = world(t)
	h.RemoveSeat(t, h.Checkout(), "alpha", "dev")
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	h.On(teamtest.SudoBus+"list alpha", "MEMBER\tproj.1+local.podman\tcoordinator\tjoin\tactive\n", 0)
	if code := h.app.Run([]string{"describe-seats", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("describe-seats: exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "1@alpha (coordinator)\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

// The launcher's exit 78 is said in words: the owner's prompt names no sysexits code and
// called agent-bus's 78 "Unknown error code".
func TestAnExitThePromptCannotNameIsSaidInWords(t *testing.T) {
	h := world(t)
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	h.OnErr("agent-bus seat choose alpha", "agent-bus: there is no team alpha on this host", 78)
	if code := h.app.Run([]string{"choose-seat", "alpha"}); code != term.ExitConfig {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasSuffix(h.ErrOut.String(), "ccy-teams: exit 78: something it needs is not set up on this host.\n") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
	h = newHarness(t)
	if code := h.app.Run([]string{"--nonsense"}); code != term.ExitUsage || strings.Contains(h.ErrOut.String(), "ccy-teams: exit") {
		t.Fatalf("a usage mistake needs no words for its code: exit %d: %s", code, h.ErrOut.String())
	}
}

func TestDispatchInternalMembershipInitIsTheMembershipCommand(t *testing.T) {
	h := newHarness(t)
	runtime := t.TempDir()
	h.Env["XDG_RUNTIME_DIR"] = runtime
	if code := h.app.Run([]string{"internal", "membership-init", "ccy-proj", "/c", "1@alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if want := filepath.Join(runtime, "ccy", "membership", "ccy-proj") + "\n"; h.Out.String() != want {
		t.Fatalf("stdout %q, want %q", h.Out.String(), want)
	}
}

func TestDispatchInternalLaunchArgsIsTheLaunchVerbsAndItsPayloadIsStdout(t *testing.T) {
	h := newHarness(t)
	runtime := t.TempDir()
	h.Env["XDG_RUNTIME_DIR"] = runtime
	if code := h.app.Run([]string{"internal", "launch-args", "ccy-proj", "/c", "", "Z", "--"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	dir := filepath.Join(runtime, "ccy", "membership", "ccy-proj")
	want := "/c/.claude/ccy/pingbus/seats\n-v\n" + dir + ":/run/ccy/membership:ro,Z\n-e\nPINGBUS_MEMBERSHIP=/run/ccy/membership\n"
	if h.Out.String() != want {
		t.Fatalf("stdout %q, want %q", h.Out.String(), want)
	}
	for _, verb := range []string{"launch-args", "seat-check"} {
		a := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"internal", verb})
		if a.Payload != os.Stdout || a.Stdout != os.Stderr || a.Launch.Stdout != os.Stdout {
			t.Fatalf("%s: payload %v stdout %v", verb, a.Payload, a.Stdout)
		}
	}
	if b := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"internal", "seat-take"}); b.Stdout != os.Stdout {
		t.Fatalf("seat-take's stdout is agent-bus's: %v", b.Stdout)
	}
}

func TestDispatchInternalRestartArgsPassesThroughForAnUnnamedLaunch(t *testing.T) {
	h := newHarness(t)
	h.app.Stdin = strings.NewReader("--no-ssh\x00")
	if code := h.app.Run([]string{"internal", "restart-args", ""}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "--no-ssh\x00" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestDispatchInternalClaimContainerNameIsTheClaimCommand(t *testing.T) {
	h := newHarness(t)
	h.Env["XDG_RUNTIME_DIR"] = t.TempDir()
	h.On("podman ps -a --format {{.Names}}", "proj_yolo\n", 0)
	if code := h.app.Run([]string{"internal", "claim-container-name", "proj", "yolo", strconv.Itoa(os.Getpid())}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "proj_yolo_1\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

func TestDispatchSystemIsTheSystemCommandAndItsPayloadIsStdout(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"system", "alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "alpha alpha agent-bus\n" {
		t.Fatalf("stdout %q", h.Out.String())
	}
	a := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"system", "alpha"})
	if a.Payload != os.Stdout || a.Stdout != os.Stderr {
		t.Fatalf("payload %v stdout %v", a.Payload, a.Stdout)
	}
}

// C 3.7.5, DC21: `ccy-teams seats` is the owner's seat sweep and the units that run it; the
// play captures the units' text, so stdout is kept for it.
func TestDispatchSeatsIsTheSweepCommandAndItsPayloadIsStdout(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run([]string{"seats", "units", "list"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.Out.String(), "teamchat-seats.service\t") {
		t.Fatalf("stdout %q", h.Out.String())
	}
	h = newHarness(t)
	if code := h.app.Run([]string{"seats", "sweep"}); code != term.ExitOK || h.Out.Len() != 0 {
		t.Fatalf("a sweep with no pool: exit %d: %q %q", code, h.Out.String(), h.ErrOut.String())
	}
	h = newHarness(t)
	if code := h.app.Run([]string{"seats"}); code != term.ExitUsage || !strings.Contains(h.ErrOut.String(), "seats sweep") {
		t.Fatalf("no verb: exit %d: %q", code, h.ErrOut.String())
	}
	a := NewAppFor(config.Config{RootDir: "/checkout"}, []string{"seats", "units", "list"})
	if a.Payload != os.Stdout || a.Stdout != os.Stderr {
		t.Fatalf("payload %v stdout %v", a.Payload, a.Stdout)
	}
}

func TestDispatchInternalGoCacheIsTheCacheCommand(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run([]string{"internal", "go-cache", "proj", "z"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.HasPrefix(h.Out.String(), "-v\n"+filepath.Join(h.Env["HOME"], ".cache", "ccy", "proj", "go")+":/var/cache/ccy-go:z\n") {
		t.Fatalf("stdout %q", h.Out.String())
	}
}

// The approval verbs reach the pin command: the launcher's two read the working directory (this
// package's, which holds neither file), and approve refuses with no terminal to ask at only at
// pin level max (issue #524).
func TestDispatchPinVerbs(t *testing.T) {
	h := newHarness(t)
	h.Env["CCY_STATE_DIR"] = t.TempDir()
	for _, run := range []struct {
		args []string
		code term.ExitCode
	}{
		{[]string{"internal", "project-mounts"}, term.ExitOK},
		{[]string{"internal", "checkout-pin", "compose", "true"}, term.ExitOK},
		{[]string{"internal", "checkout-pin", "compose", "maybe"}, term.ExitUsage},
		{[]string{"internal", "checkout-pin", "compose-files", "nerdctl", "/x"}, term.ExitUsage},
		{[]string{"approve", "mounts"}, term.ExitFailure},
	} {
		if code := h.app.Run(run.args); code != run.code {
			t.Errorf("%q: exit %d, want %d: %s", run.args, code, run.code, h.ErrOut.String())
		}
	}
	// At the default level running approve is the approval: no terminal is needed, and here it
	// fails only for want of a mounts file. At max it refuses with no terminal to ask at.
	if !strings.Contains(h.ErrOut.String(), "no .claude/ccy/mounts to approve") {
		t.Fatalf("approve at the default level said %q", h.ErrOut.String())
	}
	h.Env["CCY_PIN_LEVEL"] = "max"
	if code := h.app.Run([]string{"approve", "mounts"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "a person at a terminal") {
		t.Fatalf("approve at max without a terminal: exit %d, said %q", code, h.ErrOut.String())
	}
}

func TestDispatchInternalSessionNameIsTheNameCommand(t *testing.T) {
	h := newHarness(t)
	h.On("tmux -L ccy list-sessions", "ccy-alpha-proj-4 0 /elsewhere\n", 0)
	if code := h.app.Run([]string{"internal", "session-name", "ccy", "proj", "4@alpha", h.Root}); code != term.ExitOK ||
		h.Out.String() != "ccy-alpha-proj-4-2\n" {
		t.Fatalf("exit %d: %q %s", code, h.Out.String(), h.ErrOut.String())
	}
}

// The name command reads the session registry the launcher writes ($CCY_STATE_DIR/sessions), so a
// launch beside a declared record takes that record's name (R61).
func TestDispatchInternalSessionNameReadsTheRegistry(t *testing.T) {
	h := newHarness(t)
	state := t.TempDir()
	h.Env["CCY_STATE_DIR"] = state
	rec := registry.Record{
		Name: "ccy-fixed", Dir: h.Root, Launcher: "/l/claude-yolo", Prefix: "ccy", Restore: true,
		FreshIfNoConversation: true, Args: []string{"--teams", "4@alpha"},
	}
	if err := registry.New(filepath.Join(state, "sessions")).Write(rec); err != nil {
		t.Fatal(err)
	}
	h.On("tmux -L ccy list-sessions", "", 0)
	if code := h.app.Run([]string{"internal", "session-name", "ccy", "proj", "4@alpha", h.Root}); code != term.ExitOK ||
		h.Out.String() != "ccy-fixed yes\n" {
		t.Fatalf("exit %d: %q %s", code, h.Out.String(), h.ErrOut.String())
	}
	h.Env["CCY_STATE_DIR"] = "relative"
	if code := h.app.Run([]string{"internal", "session-name", "ccy", "proj", "4@alpha", h.Root}); code != term.ExitFailure {
		t.Fatalf("a registry with no location: exit %d: %s", code, h.ErrOut.String())
	}
}

// The name command names a seat by its role from the team's status record under the world's
// teamchat root, never the machine's own record (Plan 00265 R90 Q7; project_teamchat_root_read).
// A checkout that does not exist names no session: the launch's checkout is resolved, and fails.
func TestDispatchInternalSessionNameReadsRolesUnderTheTeamchatRoot(t *testing.T) {
	h := newHarness(t)
	checkout, err := filepath.EvalSymlinks(h.Root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(filepath.Join(h.Env["HOME"], ".local", "state"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(checkout)
	if err != nil {
		t.Fatal(err)
	}
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	handle := "proj.4+local.podman"
	if err := os.MkdirAll(filepath.Join(store.PoolTeam(key, team), handle), 0o700); err != nil {
		t.Fatal(err)
	}
	coordinator := teamtest.V2Member(handle, "podman", false)
	coordinator.Role = proto.RoleCoordinator
	h.WriteV2Status(t, "alpha", true, coordinator)
	h.On("tmux -L ccy list-sessions", "", 0)
	if code := h.app.Run([]string{"internal", "session-name", "ccy", "proj", "4@alpha", checkout}); code != term.ExitOK ||
		h.Out.String() != "ccy-alpha-proj-coordinator\n" {
		t.Fatalf("exit %d: %q %s", code, h.Out.String(), h.ErrOut.String())
	}
	h.Out.Reset()
	if code := h.app.Run([]string{"internal", "session-name", "ccy", "proj", "4@alpha", filepath.Join(h.Root, "gone")}); code != term.ExitFailure ||
		!strings.Contains(h.ErrOut.String(), "no session name could be chosen") {
		t.Fatalf("a checkout that is not there: exit %d: %q %s", code, h.Out.String(), h.ErrOut.String())
	}
}

func TestDispatchSessionIsTheHotCommand(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run([]string{"session", "frob"}); code != term.ExitUsage ||
		!strings.Contains(h.ErrOut.String(), "unknown session command 'frob'") {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	h = newHarness(t)
	if code := h.app.Run([]string{"session", "--help"}); code != term.ExitOK ||
		!strings.Contains(h.Out.String(), "Only sessions started through ccy's tmux") {
		t.Fatalf("help: exit %d: %s", code, h.Out.String())
	}
}

func TestInternalNeedsOneOfItsCommands(t *testing.T) {
	for _, args := range [][]string{{"internal"}, {"internal", "nope"}} {
		h := newHarness(t)
		if code := h.app.Run(args); code != term.ExitUsage {
			t.Fatalf("%v: exit %d", args, code)
		}
		if !strings.Contains(h.ErrOut.String(), "internal membership-init") ||
			!strings.Contains(h.ErrOut.String(), "internal claim-container-name") ||
			!strings.Contains(h.ErrOut.String(), "internal go-cache <project> [z]") {
			t.Fatalf("%v: stderr %q", args, h.ErrOut.String())
		}
	}
}

func TestUsageTextNamesTheLauncherSubcommandsAndTheCoordinator(t *testing.T) {
	h := newHarness(t)
	h.app.Run([]string{"--help"})
	wants := []string{
		"choose-seat", "describe-seats", "coordinator", "ccy-teams shutdown <team> [--yes] [--no-compact] [--retire]", "ccy-teams restart <team> [--yes]",
		"ccy-teams wind-down <team> [--yes]",
		"ccy-teams internal membership-init <session> <checkout> <seats>",
		"ccy-teams internal restart-args <session>", "ccy-teams session list",
		"ccy-teams internal claim-container-name <project> <suffix> <owner-pid>",
		"ccy-teams internal go-cache <project> [z]",
		"ccy-teams internal launch-args <session> <checkout> <seats> <Z or empty> -- <mounts...>",
		"ccy-teams internal seat-check <list> [--resolved]", "ccy-teams internal seat-take <list> [--no-prompt]",
		"ccy-teams internal bus-disconnected <status> <pingbus> seat disconnected --root <dir> --session <name> --since <ms>",
		"ccy-teams session add <session> <team> [--role=worker|coordinator] [--demote-current] [--yes]",
		"ccy-teams session remove <session> <team> [--coordinator=demote] [--park] [--yes]",
		"ccy-teams session move <session> <from-team> <to-team>",
		"ccy-teams session role <session>|<handle> <team> worker|coordinator [--demote-current] [--yes]",
		"ccy-teams session repair <session> [--yes]",
		"ccy-teams seats sweep", "ccy-teams seats units list", "ccy-teams seats units print <name>",
		`ccy-teams seats abandon <team> [<member>...] --reason "<text>" [--allow-known-team <team>]`,
		"checkout's pool, as when run from another directory (78);", "whose seat lock cannot be looked at (75)",
		"Only sessions started through ccy's tmux (listed by ccy-sessions), and cc sessions started with",
	}
	for _, want := range wants {
		if !strings.Contains(h.Out.String(), want) {
			t.Fatalf("usage lacks %q", want)
		}
	}
}

func TestSubcommandsReachTheirRealFlowsWithTheirUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"create", "--bogus"}, "ccy-teams: unknown create option '--bogus'. See ccy-teams --help."},
		{[]string{"apply"}, "ccy-teams: 'apply' takes one team, or --all. See ccy-teams --help."},
		{[]string{"remove"}, "ccy-teams: 'remove' takes one team (and no --yes: it always asks). See ccy-teams --help."},
		{[]string{"backup"}, "ccy-teams: 'backup' takes one team. See ccy-teams --help."},
		{[]string{"restore", "--nope"}, "unknown restore option '--nope'"},
		{[]string{"restore"}, "ccy-teams: "},
		{[]string{"shutdown"}, "ccy-teams: 'shutdown' needs a team. See ccy-teams --help."},
		{[]string{"shutdown", "alpha", "--now"}, "ccy-teams: unknown shutdown option '--now'. See ccy-teams --help."},
		{[]string{"restart"}, "ccy-teams: 'restart' needs a team. See ccy-teams --help."},
		{[]string{"restart", "alpha", "--now"}, "ccy-teams: unknown restart option '--now'. See ccy-teams --help."},
		{[]string{"wind-down"}, "ccy-teams: 'wind-down' needs a team. See ccy-teams --help."},
		{[]string{"wind-down", "alpha", "--now"}, "ccy-teams: unknown wind-down option '--now'. See ccy-teams --help."},
	}
	for _, c := range cases {
		h := newHarness(t)
		if code := h.app.Run(c.args); code != term.ExitUsage {
			t.Fatalf("%v: exit %d, stderr %q", c.args, code, h.ErrOut.String())
		}
		if !strings.Contains(h.ErrOut.String(), c.want) {
			t.Fatalf("%v: stderr %q, want %q", c.args, h.ErrOut.String(), c.want)
		}
	}
}

func TestCreateApplyAndRemoveRefuseWhenTheCheckoutHasGone(t *testing.T) {
	for _, sub := range []string{"create", "apply", "remove"} {
		h := newHarness(t)
		if err := os.Remove(filepath.Join(h.Root, "helpers", "agent_bus", "declare.py")); err != nil {
			t.Fatal(err)
		}
		args := []string{sub, "alpha"}
		if sub == "create" {
			args = []string{sub, "--yes"}
		}
		if code := h.app.Run(args); code != term.ExitFailure {
			t.Fatalf("%s: exit %d", sub, code)
		}
		if !strings.Contains(h.ErrOut.String(), "has gone") {
			t.Fatalf("%s: stderr %q", sub, h.ErrOut.String())
		}
	}
}

func TestDispatchLxcAddIsTheAdderAndTheUsageNamesIt(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"lxc-add"}); code != term.ExitUsage ||
		!strings.Contains(h.ErrOut.String(), "'lxc-add' takes one team: ccy-teams lxc-add <team>") {
		t.Fatalf("no team: exit %d: %s", code, h.ErrOut.String())
	}
	h = world(t)
	if code := h.app.Run([]string{"lxc-add", "alpha"}); code != term.ExitUsage ||
		!strings.Contains(h.ErrOut.String(), "asks its questions on a terminal") {
		t.Fatalf("no terminal: exit %d: %s", code, h.ErrOut.String())
	}
	h = newHarness(t)
	h.app.Run([]string{"--help"})
	for _, want := range []string{"ccy-teams lxc-add <team>", "agent_bus_lxc_members", "Add an LXC container's agent"} {
		if !strings.Contains(h.Out.String(), want) {
			t.Fatalf("usage lacks %q", want)
		}
	}
}

func TestLxcAddRefusesWhenTheCheckoutHasGone(t *testing.T) {
	h := newHarness(t)
	if err := os.Remove(filepath.Join(h.Root, "helpers", "agent_bus", "declare.py")); err != nil {
		t.Fatal(err)
	}
	if code := h.app.Run([]string{"lxc-add", "alpha"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "has gone") {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
}

func TestNewAppIsTheRealSystemOverTheConfig(t *testing.T) {
	a := NewApp(config.Config{RootDir: "/checkout"})
	if a.Runner == nil || a.Board == nil || a.Ops == nil || a.Login == nil || a.Seats == nil || a.Create == nil || a.Picker == nil {
		t.Fatalf("app %+v", a)
	}
	if a.RootDir != "/checkout" {
		t.Fatalf("config %+v", a.Config)
	}
}

// heldTerminal gives the app a hold over a fake terminal.
func heldTerminal(t *testing.T, a *App) *ttyecho.FakeModes {
	t.Helper()
	tty, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tty.Close(); err != nil {
			t.Error(err)
		}
	})
	var modes *ttyecho.FakeModes
	a.Echo, modes = ttyecho.Fake(tty)
	return modes
}

// A screen shown during the run holds the terminal's echo off, and the run's end leaves the
// terminal as it found it.
func TestARunPutsBackTheModeAScreenHeld(t *testing.T) {
	h := world(t)
	modes := heldTerminal(t, h.app)
	var echoWhileRunning []bool
	h.Fake.OnFunc([]string{"sudo", "-n", "-v"}, func(execx.Cmd) (execx.Result, error) {
		err := ttyecho.Screen(h.app.Echo)
		echoWhileRunning = append(echoWhileRunning, modes.Echo())
		return execx.Result{}, err
	})
	h.On("sudo -n /usr/local/sbin/agent-bus-install backup-now --team alpha", "backup 1 written\n", 0)
	if code := h.app.Run([]string{"backup", "alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if len(echoWhileRunning) == 0 || echoWhileRunning[0] || !modes.Echo() || modes.Sets != 2 {
		t.Fatalf("echo while running %v, after %v, %d sets", echoWhileRunning, modes.Echo(), modes.Sets)
	}
}

// A run that shows no screen (a listing piped to a pager) never touches the terminal.
func TestARunWithNoScreenLeavesTheTerminalAlone(t *testing.T) {
	h := world(t)
	modes := heldTerminal(t, h.app)
	h.On("sudo -n -v", "", 0)
	h.On("sudo -n /usr/local/sbin/agent-bus-install backup-now --team alpha", "backup 1 written\n", 0)
	if code := h.app.Run([]string{"backup", "alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if modes.Sets != 0 || len(modes.FDs) != 0 {
		t.Fatalf("%d sets, %d reads", modes.Sets, len(modes.FDs))
	}
}

func TestATerminalWhoseModeCannotBePutBackFailsTheRun(t *testing.T) {
	h := world(t)
	modes := heldTerminal(t, h.app)
	h.Fake.OnFunc([]string{"sudo", "-n", "-v"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, ttyecho.Screen(h.app.Echo)
	})
	h.Fake.OnFunc(strings.Fields("sudo -n /usr/local/sbin/agent-bus-install backup-now"), func(execx.Cmd) (execx.Result, error) {
		modes.SetErr = errors.New("EIO")
		return execx.Result{}, nil
	})
	if code := h.app.Run([]string{"backup", "alpha"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "put the terminal's mode back: EIO") {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
}

// Security audit H1: a launcher starts an agent's session on the terminal ccy-teams ran on, so
// a run that made sudo ready drops the credential before it ends.
func TestARunThatMadeSudoReadyDropsTheCredentialLast(t *testing.T) {
	h := world(t)
	h.On("sudo -n -v", "", 0)
	h.On("sudo -n /usr/local/sbin/agent-bus-install backup-now --team alpha", "backup 1 written\n", 0)
	if code := h.app.Run([]string{"backup", "alpha"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	calls := h.Fake.Calls()
	if calls[len(calls)-1].Line() != "sudo -k" {
		t.Fatalf("the last command is not sudo -k: %v", calls)
	}
}

// Review L-A: Ctrl-C after sudo was made ready must not kill ccy-teams before it drops the
// credential. Run takes its context from Interrupted; a run cut short through it still ends
// with sudo -k.
func TestARunInterruptedAfterSudoWasMadeReadyStillDropsTheCredential(t *testing.T) {
	h := world(t)
	var interrupt context.CancelFunc
	h.app.Interrupted = func(parent context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		interrupt = cancel
		return ctx, cancel
	}
	h.On("sudo -n -v", "", 0)
	h.Fake.OnFunc([]string{"sudo", "-n", "/usr/local/sbin/agent-bus-install", "backup-now"},
		func(execx.Cmd) (execx.Result, error) {
			interrupt()
			return execx.Result{ExitCode: 130}, nil
		})
	if code := h.app.Run([]string{"backup", "alpha"}); code == term.ExitOK {
		t.Fatal("an interrupted backup exited 0")
	}
	calls := h.Fake.Calls()
	if calls[len(calls)-1].Line() != "sudo -k" {
		t.Fatalf("the last command is not sudo -k: %v", calls)
	}
}

// The default Interrupted catches SIGINT as a cancelled context instead of letting it end the
// process. Without it this SIGINT ends the test binary, which is the red.
func TestTheDefaultInterruptedTurnsCtrlCIntoACancelledContext(t *testing.T) {
	h := newHarness(t)
	ctx, stop := h.app.Interrupted(context.Background())
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	<-ctx.Done()
}

func TestARunThatNeverMadeSudoReadyLeavesItAlone(t *testing.T) {
	h := world(t)
	if code := h.app.Run([]string{"--list"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Fake.Called("sudo -k") {
		t.Fatalf("sudo -k ran: %v", h.Fake.Calls())
	}
}

func TestACredentialThatCannotBeDroppedFailsTheRun(t *testing.T) {
	h := world(t)
	h.On("sudo -n -v", "", 0)
	h.On("sudo -n /usr/local/sbin/agent-bus-install backup-now --team alpha", "", 0)
	h.On("sudo -k", "", 1)
	if code := h.app.Run([]string{"backup", "alpha"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.ErrOut.String(), "the sudo credential could not be dropped") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestApplyOfADeclaredV2TeamPrintsTheVerdictAndRunsNothing(t *testing.T) {
	h := newHarness(t)
	h.WriteHostVars(t, "teamchat_address: 192.0.2.10\nteamchat_teams:\n  - team: gamma\n    state: absent\n")
	h.app.V2Apply.Status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil }
	if code := h.app.Run([]string{"apply", "gamma"}); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, h.ErrOut.String())
	}
	if !strings.Contains(h.Out.String(), "declared absent") || !strings.Contains(h.Out.String(), "play-teamchat.yml") {
		t.Fatalf("stdout %q", h.Out.String())
	}
	for _, c := range h.Fake.Calls() {
		if strings.Contains(c.Name, "play") || strings.Contains(c.Name, "ansible") {
			t.Fatalf("apply ran %s", c.Name)
		}
	}
}
