package teamchatlaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// fakeHolder is the seat store the exit is given: its holdings, and every call made of it.
type fakeHolder struct {
	holdings []seat.Holding
	calls    []string
	released []seat.Release
	err      error
	listErr  error
	closed   bool
}

func (f *fakeHolder) Holdings() ([]seat.Holding, error) { return f.holdings, f.listErr }

func (f *fakeHolder) Release(_ context.Context, r seat.Release) error {
	f.calls = append(f.calls, "release "+r.Seat.Name.String()+" "+r.Session.String())
	f.released = append(f.released, r)
	return f.err
}

func (f *fakeHolder) Announce(_ context.Context, s seat.Seat, n paths.SessionName) error {
	f.calls = append(f.calls, "announce "+s.Name.String()+" "+n.String())
	return f.err
}

func (f *fakeHolder) Restarted(_ context.Context, s seat.Seat, n paths.SessionName) error {
	f.calls = append(f.calls, "restarted "+s.Name.String()+" "+n.String())
	return f.err
}

func (f *fakeHolder) Close() error {
	f.closed = true
	return nil
}

type verbsWorld struct {
	t        *testing.T
	verbs    *Verbs
	out, err *bytes.Buffer
	exec     *execx.Fake
	taker    *fakeTaker
	holder   *fakeHolder
	systems  map[string]string
	initArgs []string
	forgot   []string
	// recorded is each host session's record given its seats ("<session> <seats>"); recordErr
	// is the fake RecordSeats' failure.
	recorded  []string
	recordErr error
	synced    []string
	syncedBy  []string
	// forgotBeforeSync is how many records were forgotten when the seats were last synced.
	forgotBeforeSync int
	// runDir is where a host session ran (cc-run's working directory): the checkout unless set.
	runDir  string
	sync    conversation.Synced
	syncErr error
	// hostSeated and hostSeatedErr are the fake HostSeats' answer; by default no seat has a
	// record (CaseNoSession).
	hostSeated    conversation.Seated
	hostSeatedErr error
	hostAsked     []string
	checkout      string
	store         paths.Store
	key           paths.CheckoutKey
}

func newVerbs(t *testing.T) *verbsWorld {
	t.Helper()
	home := t.TempDir()
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(filepath.Join(home, ".local", "state"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(checkout)
	if err != nil {
		t.Fatal(err)
	}
	w := &verbsWorld{
		t: t, out: &bytes.Buffer{}, err: &bytes.Buffer{}, exec: &execx.Fake{}, taker: &fakeTaker{},
		holder: &fakeHolder{}, systems: map[string]string{"alpha": system.Teamchat, "v1team": system.AgentBus},
		checkout: checkout, store: store, key: key,
	}
	env := map[string]string{"HOME": home, "XDG_RUNTIME_DIR": filepath.Join(home, "run")}
	w.verbs = &Verbs{
		Stdout: w.out, Stderr: w.err, Getenv: func(k string) string { return env[k] },
		Getwd: func() (string, error) { return checkout, nil },
		Life:  func(paths.TeamID) error { return nil },
		Resolve: func(_ context.Context, wd string, teams []string) ([]system.Line, error) {
			if wd != checkout {
				t.Errorf("resolved in %s", wd)
			}
			var lines []system.Line
			for _, team := range teams {
				sys, ok := w.systems[team]
				if !ok {
					return nil, errors.New("no such team")
				}
				if sys == "" {
					return nil, system.ErrUndecided
				}
				lines = append(lines, system.Line{Given: team, ID: team, System: sys})
			}
			return lines, nil
		},
		Membership: func(_ context.Context, args []string) (string, term.ExitCode) {
			w.initArgs = args
			if args[0] == "refused" {
				return "", term.ExitUsage
			}
			return "/run/m/" + args[0], term.ExitOK
		},
		Status: func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil },
		NowMS:  func() int64 { return 7 },
		BootMS: func() (int64, error) { return 0, nil },
		Exec:   w.exec,
		Taker:  func(seat.Config) Taker { return w.taker },
		Holder: func(cfg seat.Config) (Holder, error) {
			if cfg.Checkout != key || cfg.RuntimeDir != env["XDG_RUNTIME_DIR"] {
				t.Errorf("the store of %+v", cfg)
			}
			return w.holder, nil
		},
		Forget: func(session string) error {
			w.forgot = append(w.forgot, session)
			w.holder.calls = append(w.holder.calls, "forget "+session)
			return nil
		},
		SyncSeats: w.syncSeats,
		RecordSeats: func(session, seats string) error {
			w.recorded = append(w.recorded, session+" "+seats)
			return w.recordErr
		},
	}
	w.runDir = checkout
	w.verbs.SyncHostSeats = w.syncHostSeats(t, checkout)
	w.hostSeatedErr = &conversation.SeatError{Case: conversation.CaseNoSession, Err: conversation.ErrNoSeatConversation}
	w.verbs.HostSeats = w.hostSeats(t, checkout)
	return w
}

// syncSeats is the fake SyncSeats: it records the session, its launcher and the records forgotten
// before it, and fails a sync made elsewhere than the checkout.
func (w *verbsWorld) syncSeats(launcher, wd, session string) (conversation.Synced, error) {
	if wd != w.checkout {
		w.t.Errorf("synced in %s", wd)
	}
	w.forgotBeforeSync = len(w.forgot)
	w.synced = append(w.synced, session)
	w.syncedBy = append(w.syncedBy, launcher)
	return w.sync, w.syncErr
}

// hostSeats is the fake HostSeats: it holds that it is asked in the checkout, for a session run
// in runDir, and notes the list asked.
func (w *verbsWorld) hostSeats(t *testing.T, checkout string) func(wd, dir, list string) (conversation.Seated, error) {
	t.Helper()
	return func(wd, dir, list string) (conversation.Seated, error) {
		if wd != checkout || dir != w.runDir {
			t.Errorf("host seats' conversation asked in %s, run in %s; want %s, %s", wd, dir, checkout, w.runDir)
		}
		w.hostAsked = append(w.hostAsked, list)
		return w.hostSeated, w.hostSeatedErr
	}
}

// syncHostSeats is the fake SyncHostSeats: it holds that the seats are synced in the checkout,
// for a session run there, before the session's end begins, and notes the session.
func (w *verbsWorld) syncHostSeats(t *testing.T, checkout string) func(wd, dir, session string) (conversation.Synced, error) {
	t.Helper()
	return func(wd, dir, session string) (conversation.Synced, error) {
		if wd != checkout || dir != w.runDir {
			t.Errorf("host seats synced in %s, run in %s; want %s, %s", wd, dir, checkout, w.runDir)
		}
		if len(w.holder.calls) != 0 || len(w.forgot) != 0 {
			t.Errorf("host seats synced after the session's end began: %q", w.holder.calls)
		}
		w.forgotBeforeSync = len(w.forgot)
		w.synced = append(w.synced, "host "+session)
		return w.sync, w.syncErr
	}
}

// Issue 417: the launcher's exit carries the conversation the session ended in into its seats'
// records, before its own record is forgotten, on both systems and whatever the status.
func TestBusDisconnectedRecordsTheSeatsConversationFirst(t *testing.T) {
	for _, v1 := range []bool{false, true} {
		w := newVerbs(t)
		w.sync = conversation.Synced{ID: "0f1e2d3c-4b5a-4968-8776-655443322110", List: "1@alpha"}
		w.verbs.SyncSeats = func(launcher, _, session string) (conversation.Synced, error) {
			if launcher != membership.KindCcy {
				t.Errorf("v1 %v: a ccy session's seats synced as %s's", v1, launcher)
			}
			if len(w.forgot) != 0 || len(w.exec.Execs()) != 0 {
				t.Errorf("v1 %v: the seats were synced after the session was ended", v1)
			}
			w.synced = append(w.synced, session)
			return w.sync, nil
		}
		var code term.ExitCode
		if v1 {
			code = w.run("bus-disconnected", "0", "/kit/pingbus", "seat", "disconnected", "--root", w.checkout+"/.claude/ccy/pingbus/seats", "--session", "s1", "--since", "5")
		} else {
			code = w.disconnect("0")
		}
		if code != term.ExitOK || !slices.Equal(w.synced, []string{"s1"}) || !strings.Contains(w.err.String(), "on their next launch: ccy --teams alpha\n") {
			t.Fatalf("v1 %v: exit %d, synced %q: %s", v1, code, w.synced, w.err)
		}
	}
}

// Nothing to carry is said and is not a failure; a record that cannot be written is, and the
// session is still ended.
func TestBusDisconnectedSaysWhatItCouldNotRecord(t *testing.T) {
	w := newVerbs(t)
	w.sync = conversation.Synced{List: "1@alpha", Nothing: "the session recorded no conversation (no transcript)"}
	if code := w.disconnect("0"); code != term.ExitOK || !strings.Contains(w.err.String(), "no transcript") {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	w = newVerbs(t)
	w.holder.holdings = []seat.Holding{holding(t, "s1", "repo.1+site.podman")}
	w.syncErr = errors.New("disk full")
	if code := w.disconnect("0"); code != term.ExitFailure || !strings.Contains(w.err.String(), "disk full") || len(w.forgot) != 1 {
		t.Fatalf("exit %d, forgot %q: %s", code, w.forgot, w.err)
	}
}

// pool places pool seat name in team alpha, the team every world's tests launch.
func (w *verbsWorld) pool(name string) {
	w.t.Helper()
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(w.store.PoolTeam(w.key, id), name), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

func (w *verbsWorld) run(args ...string) term.ExitCode {
	w.out.Reset()
	w.err.Reset()
	return w.verbs.Run(context.Background(), args)
}

func (w *verbsWorld) lines() []string {
	return strings.Split(strings.TrimSuffix(w.out.String(), "\n"), "\n")
}

func TestLaunchArgsOnAgentBusIsTheMembershipMount(t *testing.T) {
	w := newVerbs(t)
	for z, suffix := range map[string]string{"Z": ",Z", "": ""} {
		if code := w.run("launch-args", "s1", w.checkout, "1@v1team", z, "--", "-v", "/x:/y"); code != term.ExitOK {
			t.Fatalf("exit %d: %s", code, w.err)
		}
		want := []string{
			w.checkout + "/.claude/ccy/pingbus/seats",
			"-v", "/run/m/s1:/run/ccy/membership:ro" + suffix, "-e", "PINGBUS_MEMBERSHIP=/run/ccy/membership",
		}
		if !slices.Equal(w.lines(), want) || !slices.Equal(w.initArgs, []string{"s1", w.checkout, "1@v1team"}) {
			t.Fatalf("got %q (init %q)", w.lines(), w.initArgs)
		}
	}
	if code := w.run("launch-args", "s1", w.checkout, "", "", "--"); code != term.ExitOK || w.initArgs[2] != "" {
		t.Fatalf("no seats: exit %d, init %q", code, w.initArgs)
	}
	if code := w.run("launch-args", "refused", w.checkout, "", "", "--"); code != term.ExitUsage || w.out.Len() != 0 {
		t.Fatalf("a refused init: exit %d, printed %q", code, w.out)
	}
}

func TestLaunchArgsOnTeamchatTakesAndPrintsTheControlDirectory(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "Z", "--", "-v", "/x:/y"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	session := mustSession(t, "s1")
	want := append([]string{w.store.Control(session)}, RunArgs(w.store, session, true)...)
	if !slices.Equal(w.lines(), want) {
		t.Fatalf("got %q\nwant %q", w.lines(), want)
	}
	if len(w.taker.took) != 1 || w.initArgs != nil {
		t.Fatalf("took %+v, init %q", w.taker.took, w.initArgs)
	}
}

// leftoverV1 is an earlier launch's v1 membership directory under the session's name (register
// R65: a no-team launch writes an empty one), and its path.
func (w *verbsWorld) leftoverV1(dir string) string {
	w.t.Helper()
	writeTestFile(w.t, filepath.Join(dir, "membership.json"), `{"v":1,"seats":[]}`)
	return dir
}

func (w *verbsWorld) runtime() string { return w.verbs.Getenv("XDG_RUNTIME_DIR") }

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// Register R65: a teamchat launch retires the v1 membership an earlier launch of the same name
// left, once its take has succeeded, so no host reader finds the session on v1; a refused take
// changes nothing, and a launch on agent-bus (a no-team one too) keeps its own.
func TestLaunchArgsOnTeamchatRetiresTheNamesV1Membership(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	dir := w.leftoverV1(membership.Dir(w.runtime(), "s1"))
	w.taker.err = seat.ErrHeld
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitBusy || !exists(t, dir) {
		t.Fatalf("a refused take: exit %d, v1 membership kept %v", code, exists(t, dir))
	}
	w.taker.err = nil
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitOK || exists(t, dir) {
		t.Fatalf("exit %d, v1 membership left %v: %s", code, exists(t, dir), w.err)
	}
	other := w.leftoverV1(membership.Dir(w.runtime(), "s2"))
	for _, list := range []string{"", "1@v1team"} {
		if code := w.run("launch-args", "s2", w.checkout, list, "", "--"); code != term.ExitOK || !exists(t, other) {
			t.Fatalf("an agent-bus launch %q: exit %d, v1 membership kept %v", list, code, exists(t, other))
		}
	}
}

// A v1 membership that cannot be removed fails the launch, naming the directory.
func TestLaunchArgsOnTeamchatFailsWhenTheV1MembershipStays(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	dir := membership.Dir(w.runtime(), "s1")
	writeTestFile(t, filepath.Dir(dir), "not a directory")
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitFailure || w.out.Len() != 0 ||
		!strings.Contains(w.err.String(), dir) {
		t.Fatalf("exit %d, out %q: %s", code, w.out, w.err)
	}
}

func TestLaunchArgsRefusals(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	w.systems["later"] = ""
	for name, c := range map[string]struct {
		args []string
		want term.ExitCode
	}{
		"no separator":      {[]string{"s1", w.checkout, "1@alpha", "Z"}, term.ExitUsage},
		"a strange relabel": {[]string{"s1", w.checkout, "1@alpha", "z", "--"}, term.ExitUsage},
		"undecided":         {[]string{"s1", w.checkout, "1@later", "", "--"}, term.ExitConfig},
		"unknown":           {[]string{"s1", w.checkout, "1@nowhere", "", "--"}, term.ExitFailure},
		"a mount":           {[]string{"s1", w.checkout, "1@alpha", "", "--", "-v", w.store.Root() + ":/s"}, term.ExitConfig},
		"no such seat":      {[]string{"s1", w.checkout, "2@alpha", "", "--"}, term.ExitUsage},
		"a bad session":     {[]string{"../s", w.checkout, "1@alpha", "", "--"}, term.ExitUsage},
	} {
		if code := w.run(append([]string{"launch-args"}, c.args...)...); code != c.want || w.out.Len() != 0 || w.err.Len() == 0 {
			t.Errorf("%s: exit %d (want %d), out %q, err %q", name, code, c.want, w.out, w.err)
		}
	}
	for err, want := range map[error]term.ExitCode{
		seat.ErrHeld: term.ExitBusy, seat.ErrBusy: term.ExitBusy, seat.ErrRetired: term.ExitConfig,
		errors.New("disk"): term.ExitFailure,
	} {
		w.taker.err = err
		if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != want {
			t.Errorf("%v: exit %d, want %d", err, code, want)
		}
	}
}

// Register R55: ccy's launch takes a podman seat only; a host seat named for it is refused (64)
// naming its kind and cc, and the ways on name ccy's own seats and add.
func TestLaunchArgsRefusesAHostSeat(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.host")
	w.verbs.Parts.Sessions = recorded{}
	code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--")
	if code != term.ExitUsage || w.out.Len() != 0 || len(w.taker.took) != 0 {
		t.Fatalf("exit %d, out %q, took %+v", code, w.out, w.taker.took)
	}
	for _, want := range []string{"1@alpha is a host seat (repo.1+site.host)", "launch it with cc --teams alpha", "has no podman seat of alpha", "a new seat: ccy-teams seats add alpha, then ccy"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, w.err)
		}
	}
}

// fedora-desktop#393: a take for a session with no ccy session record (a launch from a pane
// already on ccy's tmux, or from no terminal) is refused with exit 78, naming the starts that
// write the record, so the sweep cannot release the seat a minute later.
func TestLaunchArgsRefusesASessionWithNoRecord(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	w.taker.err = fmt.Errorf("%w: s1", seat.ErrNoRecord)
	code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--")
	if code != term.ExitConfig || w.out.Len() != 0 {
		t.Fatalf("exit %d, out %q", code, w.out)
	}
	for _, want := range []string{"s1", "at a terminal outside ccy's tmux", "ccy-sessions declare", "ccy-sessions restore"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("stderr %q lacks %q", w.err, want)
		}
	}
}

func TestSeatCheckAndTakeHandAgentBusItsOwnCall(t *testing.T) {
	w := newVerbs(t)
	for _, args := range [][]string{
		{"seat-check", "1@v1team", "--resolved"},
		{"seat-check", ""},
		{"seat-check", " 1@v1team , X!"},
		{"seat-check", "1@v1team,,2@v1team"},
		{"seat-take", "1@v1team", "--no-prompt"},
	} {
		w.exec = &execx.Fake{}
		w.verbs.Exec = w.exec
		if code := w.run(args...); code != term.ExitOK {
			t.Fatalf("%q: exit %d: %s", args, code, w.err)
		}
		verb := strings.TrimPrefix(args[0], "seat-")
		want := append([]string{"seat", verb}, args[1:]...)
		got := w.exec.Execs()
		if len(got) != 1 || got[0].Name != AgentBusCommand || !slices.Equal(got[0].Args, want) {
			t.Fatalf("%q: exec %+v", args, got)
		}
	}
	w.exec.ExecError(&execx.NotInstalledError{Name: AgentBusCommand})
	if code := w.run("seat-take", "1@v1team"); code != term.ExitConfig {
		t.Fatalf("agent-bus missing: exit %d", code)
	}
}

// Only a list agent-bus has to answer needs agent-bus installed, and that refusal says how to
// install it; a teamchat list is checked and taken without it.
func TestOnlyAnAgentBusListNeedsAgentBusInstalled(t *testing.T) {
	w := newVerbs(t)
	w.exec.ExecError(&execx.NotInstalledError{Name: AgentBusCommand})
	for _, verb := range []string{"seat-check", "seat-take"} {
		w.err.Reset()
		if code := w.run(verb, "1@v1team"); code != term.ExitConfig {
			t.Fatalf("%s on agent-bus with it missing: exit %d", verb, code)
		}
		if msg := w.err.String(); !strings.Contains(msg, "agent-bus is not installed") || !strings.Contains(msg, "play-agent-bus.yml") {
			t.Fatalf("%s: the refusal does not say how to install it: %s", verb, msg)
		}
	}
	w.out.Reset()
	if code := w.run("seat-check", "1@alpha"); code != term.ExitOK || w.out.String() != "1@alpha\n" {
		t.Fatalf("a teamchat list with agent-bus missing: exit %d, %q: %s", code, w.out, w.err)
	}
	if code := w.run("seat-take", "1@alpha"); code != term.ExitOK {
		t.Fatalf("a teamchat take with agent-bus missing: exit %d: %s", code, w.err)
	}
}

func TestSeatCheckOnTeamchatPrintsTheCanonicalList(t *testing.T) {
	w := newVerbs(t)
	if code := w.run("seat-check", " 1@alpha ", "--resolved"); code != term.ExitOK || w.out.String() != "1@alpha\n" {
		t.Fatalf("exit %d, %q: %s", code, w.out, w.err)
	}
	if code := w.run("seat-check", "alpha"); code != term.ExitUsage || !strings.Contains(w.err.String(), "chosen by the launch at a terminal") {
		t.Fatalf("a team alone: exit %d, %s", code, w.err)
	}
	if code := w.run("seat-take", "1@alpha", "--no-prompt"); code != term.ExitOK || w.out.Len() != 0 {
		t.Fatalf("take: exit %d, %q", code, w.out)
	}
	if len(w.exec.Execs()) != 0 {
		t.Fatalf("agent-bus was run: %+v", w.exec.Execs())
	}
	w.systems["later"] = ""
	if code := w.run("seat-check", "1@later"); code != term.ExitConfig {
		t.Fatalf("undecided: exit %d", code)
	}
	for _, args := range [][]string{{"seat-check"}, {"seat-take", "a", "b", "c"}, {"nothing"}, {}} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}

// recorded is a fake of the session records: a name in it is restorable.
type recorded map[string]bool

func (r recorded) Restorable(n paths.SessionName) (bool, error) { return r[n.String()], nil }

// hold writes a complete held/ on alpha's pool seat name, naming session, as a take leaves it.
func (w *verbsWorld) hold(name, session string) {
	w.t.Helper()
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		w.t.Fatal(err)
	}
	seatName, err := paths.ParseSeatName(name)
	if err != nil {
		w.t.Fatal(err)
	}
	pool := w.store.PoolSeat(w.key, id, seatName)
	if err := os.MkdirAll(pool.Held(), 0o700); err != nil {
		w.t.Fatal(err)
	}
	rec := `{"v":1,"session":"` + session + `","claim":"0123456789abcdef","since_ms":1}`
	if err := os.WriteFile(pool.HeldRecord(), []byte(rec), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// Issue 423: with nobody to choose (a restore, a headless launch), a teamchat team named alone
// prompts nothing and is refused naming its seats, which are held, and the command for each way
// on; and a named seat a running session holds is refused (75) the same way, not with the bare
// "the seat is held".
func TestARefusalOnTeamchatNamesTheSeatsAndEachWayOn(t *testing.T) {
	w := newVerbs(t)
	w.pool("repo.1+site.podman")
	w.pool("repo.2+site.podman")
	w.hold("repo.1+site.podman", "ccy-repo")
	w.verbs.Parts.Sessions = recorded{"ccy-repo": true}
	if code := w.run("seat-check", "alpha", "--resolved"); code != term.ExitUsage || w.out.Len() != 0 {
		t.Fatalf("a team alone: exit %d, out %q", code, w.out)
	}
	for _, want := range []string{
		"chosen by the launch at a terminal", "Starting up in session ccy-repo", "take a free seat: run ccy --teams alpha at a terminal",
		"re-attach session ccy-repo, which holds a seat: it runs in tmux session ccy-repo", "ccy-teams seats add alpha",
	} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("a team alone: stderr lacks %q:\n%s", want, w.err)
		}
	}

	w.taker.err = fmt.Errorf("take seat repo.1+site.podman of team alpha: %w: by session ccy-repo", seat.ErrHeld)
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitBusy || w.out.Len() != 0 {
		t.Fatalf("a held seat: exit %d, out %q", code, w.out)
	}
	for _, want := range []string{"the seat is held", "take a free seat: run ccy --teams alpha", "re-attach session ccy-repo"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("a held seat: stderr lacks %q:\n%s", want, w.err)
		}
	}

	// After a reboot (the hold taken before this boot began) the holder is not starting: the ways
	// on say to restore it and name no tmux session to attach (seatchoice S11).
	w.err.Reset()
	w.verbs.BootMS = func() (int64, error) { return 5, nil }
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitBusy ||
		!strings.Contains(w.err.String(), "Not running, held by session ccy-repo: restore it") ||
		!strings.Contains(w.err.String(), "restore session ccy-repo, which holds a seat and is not running") ||
		strings.Contains(w.err.String(), "attach-session") {
		t.Errorf("a hold from before this boot: exit %d:\n%s", code, w.err)
	}
	w.verbs.BootMS = func() (int64, error) { return 0, errors.New("no btime") }
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitBusy ||
		!strings.Contains(w.err.String(), "The seats could not be read, so no way on is named: no btime") {
		t.Errorf("an unreadable boot time keeps the refusal and says so: exit %d:\n%s", code, w.err)
	}
	w.verbs.BootMS = func() (int64, error) { return 0, nil }

	w.verbs.Parts.Sessions = nil
	if code := w.run("launch-args", "s1", w.checkout, "1@alpha", "", "--"); code != term.ExitBusy ||
		!strings.Contains(w.err.String(), "The seats could not be read, so no way on is named") {
		t.Errorf("unreadable holders keep the refusal and say so: exit %d:\n%s", code, w.err)
	}
}

func holding(t *testing.T, session, name string) seat.Holding {
	t.Helper()
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return seat.Holding{
		Seat: seat.Seat{Team: team, Name: mustSeat(t, name)}, Complete: true,
		Record: seat.HeldRecord{Session: mustSession(t, session)},
	}
}

func TestBusDisconnectedOnAgentBusExecsPingbus(t *testing.T) {
	w := newVerbs(t)
	args := []string{"seat", "disconnected", "--root", w.checkout + "/.claude/ccy/pingbus/seats", "--session", "s1", "--since", "5"}
	if code := w.run(append([]string{"bus-disconnected", "0", "/kit/pingbus"}, args...)...); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	got := w.exec.Execs()
	if len(got) != 1 || got[0].Name != "/kit/pingbus" || !slices.Equal(got[0].Args, args) || w.holder.calls != nil {
		t.Fatalf("exec %+v, store %q", got, w.holder.calls)
	}
}

func (w *verbsWorld) disconnect(status string) term.ExitCode {
	session := mustSession(w.t, "s1")
	return w.run("bus-disconnected", status, "/kit/pingbus", "seat", "disconnected",
		"--root", w.store.Control(session), "--session", "s1", "--since", "5")
}

func TestBusDisconnectedOnTeamchatEndsTheSessionsSeats(t *testing.T) {
	for status, want := range map[string][]string{
		"0":   {"forget s1", "release repo.1+site.podman s1", "release repo.3+site.podman s1"},
		"137": {"forget s1", "release repo.1+site.podman s1", "release repo.3+site.podman s1"},
		"75":  {"restarted repo.1+site.podman s1", "restarted repo.3+site.podman s1"},
		"":    {"announce repo.1+site.podman s1", "announce repo.3+site.podman s1"},
	} {
		w := newVerbs(t)
		w.holder.holdings = []seat.Holding{
			holding(t, "s1", "repo.1+site.podman"), holding(t, "s2", "repo.2+site.podman"),
			holding(t, "s1", "repo.3+site.podman"),
			{Seat: holding(t, "s1", "repo.4+site.podman").Seat},
		}
		if code := w.disconnect(status); code != term.ExitOK {
			t.Fatalf("%q: exit %d: %s", status, code, w.err)
		}
		if !slices.Equal(w.holder.calls, want) || !w.holder.closed || len(w.exec.Execs()) != 0 {
			t.Errorf("%q: %q (closed %v)", status, w.holder.calls, w.holder.closed)
		}
	}
}

func TestBusDisconnectedOnTeamchatReportsEachFailure(t *testing.T) {
	w := newVerbs(t)
	w.holder.holdings = []seat.Holding{holding(t, "s1", "repo.1+site.podman"), holding(t, "s1", "repo.3+site.podman")}
	w.holder.err = errors.New("homeserver away")
	if code := w.disconnect("0"); code != term.ExitFailure || strings.Count(w.err.String(), "homeserver away") != 2 {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	w.holder.listErr = errors.New("unreadable pool")
	if code := w.disconnect("0"); code != term.ExitFailure || !strings.Contains(w.err.String(), "unreadable pool") {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	w.holder.listErr = nil
	w.holder.calls = nil
	w.verbs.Forget = func(string) error { return errors.New("registry gone") }
	if code := w.disconnect("0"); code != term.ExitFailure || len(w.holder.calls) != 0 {
		t.Fatalf("a failed forget released: exit %d, %q", code, w.holder.calls)
	}
	w.verbs.Holder = func(seat.Config) (Holder, error) { return nil, errors.New("no store") }
	if code := w.disconnect("0"); code != term.ExitFailure {
		t.Fatalf("no store: exit %d", code)
	}
	for _, args := range [][]string{
		{"bus-disconnected", "0"},
		{"bus-disconnected", "0", "/kit/pingbus", "seat", "disconnected", "--root"},
		{"bus-disconnected", "0", "/kit/pingbus", "seat", "disconnected", "--session", "../x", "--root", "/r"},
	} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}
