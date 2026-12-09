package lightning

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// restartWorld is a home, a fake /proc of Lightning processes, a signaller that ends a process
// it signals (unless told it hangs), a gio that launches or fails, and a desktop session.
type restartWorld struct {
	*world
	proc    fstest.MapFS
	mu      sync.Mutex
	signals []string // "pid start signal"
	hangs   map[string]bool
	run     *execx.Fake
	env     map[string]string
	session []string // the user manager's environment
	steps   int
	// gio launch of a team's launcher starts that team's instance as the next pid, on the
	// repository commit launchCommit, unless the team is in stayDown.
	teamOf       map[string]string // launcher -> team
	stayDown     map[string]bool
	launchCommit string
	nextPid      int
	// ctx is the run's context (Background when nil); step, when set, is the run's Step.
	ctx  context.Context
	step func() <-chan time.Time
	// procFS, when set, is the /proc the run sees instead of proc.
	procFS fs.FS
}

// faultyProc is a /proc whose listing fails when listing is set, and whose files named in
// unreadable stat as regular files but fail to read.
type faultyProc struct {
	fstest.MapFS
	listing    error
	unreadable map[string]bool
}

func (b faultyProc) ReadDir(name string) ([]fs.DirEntry, error) {
	if b.listing != nil {
		return nil, b.listing
	}
	return b.MapFS.ReadDir(name)
}

func (b faultyProc) ReadFile(name string) ([]byte, error) {
	if b.unreadable[name] {
		return nil, syscall.EIO
	}
	return b.MapFS.ReadFile(name)
}

// installed is the repository commit the fake gio launch starts a team's instance on.
const installed = "1111111111111111111111111111111111111111111111111111111111111111"

func newRestartWorld(t *testing.T) *restartWorld {
	t.Helper()
	r := &restartWorld{
		world: newWorld(t), proc: fstest.MapFS{}, hangs: map[string]bool{}, run: &execx.Fake{},
		env:    map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1000/bus"},
		teamOf: map[string]string{}, stayDown: map[string]bool{}, launchCommit: installed, nextPid: 5000,
		session: userSession,
	}
	r.run.OnFunc(desktopProbe, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{Stdout: []byte(strings.Join(r.session, "\x00") + "\x00")}, nil
	})
	r.run.OnFunc([]string{"systemd-cat"}, func(c execx.Cmd) (execx.Result, error) {
		team := r.teamOf[c.Args[len(c.Args)-1]]
		if team != "" && !r.stayDown[team] {
			pid := itoa(r.nextPid)
			r.nextPid++
			r.instance(pid, team, r.launchCommit, launchedEnv(c)...)
		}
		return execx.Result{}, nil
	})
	return r
}

// desktopProbe is how reopen reads the user manager's environment (desktopenv.Read).
var desktopProbe = []string{"systemd-run", "--user", "--pipe"}

// userSession is what the user manager of a desktop session hands a unit.
var userSession = []string{
	"XDG_RUNTIME_DIR=/run/user/1000", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus", "WAYLAND_DISPLAY=wayland-0",
	"QT_IM_MODULE=ibus", "QT_IM_MODULES=wayland;ibus", "XMODIFIERS=@im=ibus", "XDG_SESSION_TYPE=wayland", "DESKTOP_SESSION=gnome",
}

// launchedEnv is the environment a launched instance gets: the command's own with CleanEnv, else
// the caller's (an agent's, as a deploy's shell is) with the command's added.
func launchedEnv(c execx.Cmd) []string {
	if c.CleanEnv {
		return c.Env
	}
	return append([]string{"CLAUDE_CODE_MESSAGING_TOKEN=caller-token", "BASH_FUNC_tok%%=() { :; }"}, c.Env...)
}

// instance is team's Lightning running as pid in a sandbox of the repository commit commit,
// with env beside its own variables.
func (r *restartWorld) instance(pid, team, commit string, env ...string) {
	r.lightning(pid, euid, append([]string{"HOME=" + r.home, "XDG_CONFIG_HOME=" + filepath.Join(r.team(team), "config")}, env...)...)
	r.proc[pid+"/root/.flatpak-info"] = &fstest.MapFile{Data: []byte("[Application]\nname=org.lightning_matrix.Lightning\n\n" +
		"[Instance]\ninstance-id=123\nbranch=lts-local\napp-commit=" + commit + "\nruntime-commit=abc\n")}
}

// Signal is the fake pidfd: SIGTERM ends the process (its /proc entry goes) unless it hangs.
func (r *restartWorld) Signal(pid, start string, sig syscall.Signal) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signals = append(r.signals, pid+" "+start+" "+sig.String())
	if !r.hangs[pid] {
		for name := range r.proc {
			if strings.HasPrefix(name, pid+"/") {
				delete(r.proc, name)
			}
		}
	}
	return nil
}

// lightning adds a Lightning process of uid with the environment env.
func (r *restartWorld) lightning(pid string, uid int, env ...string) {
	r.proc[pid+"/comm"] = &fstest.MapFile{Data: []byte("lightning-matri\n")}
	r.proc[pid+"/cmdline"] = &fstest.MapFile{Data: []byte("lightning-matrix\x00")}
	r.proc[pid+"/status"] = &fstest.MapFile{Data: []byte("Name:\tlightning-matri\nUid:\t" + itoa(uid) + "\t" + itoa(uid) + "\t" + itoa(uid) + "\t" + itoa(uid) + "\n")}
	r.proc[pid+"/stat"] = &fstest.MapFile{Data: []byte(pid + " (lightning-matri) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 77" + pid + " 0 0\n")}
	r.proc[pid+"/environ"] = &fstest.MapFile{Data: []byte(strings.Join(env, "\x00") + "\x00")}
	r.proc[pid] = &fstest.MapFile{Mode: fs.ModeDir | 0o555}
}

// teamProcess is team's instance, running as pid, with a launcher of the given family.
func (r *restartWorld) teamProcess(pid, team, family string) {
	r.lightning(pid, euid, "HOME="+r.home, "XDG_CONFIG_HOME="+filepath.Join(r.team(team), "config"))
	r.write(launcherIn(r.home, family, team), "[Desktop Entry]\n")
	r.teamOf[launcherIn(r.home, family, team)] = team
}

func itoa(n int) string { return strconv.Itoa(n) }

func (r *restartWorld) record() string { return filepath.Join(r.home, "restart-record") }

func (r *restartWorld) verb(verb string, extra ...string) result {
	r.t.Helper()
	return r.args(append([]string{verb, "--record", r.record()}, extra...)...)
}

// args runs the command with exactly these arguments, in this world.
func (r *restartWorld) args(args ...string) result {
	r.t.Helper()
	var out, errOut bytes.Buffer
	app := r.app(args, "", &out, &errOut)
	app.V2 = &V2Env{}
	app.Restart = &RestartEnv{
		Ctx: context.Background(), Proc: r.proc, Signal: r, Run: r.run,
		Getenv: func(k string) string { return r.env[k] },
		Step: func() <-chan time.Time {
			r.steps++
			c := make(chan time.Time, 1)
			c <- time.Time{}
			return c
		},
	}
	if r.ctx != nil {
		app.Restart.Ctx = r.ctx
	}
	if r.step != nil {
		app.Restart.Step = r.step
	}
	if r.procFS != nil {
		app.Restart.Proc = r.procFS
	}
	code := app.Run()
	return result{code, out.String(), errOut.String()}
}

func (r *restartWorld) launches() []string {
	var out []string
	for _, c := range r.run.Calls() {
		if c.Name == "systemd-cat" {
			out = append(out, c.Line())
		}
	}
	return out
}

// L21 close quits each team instance with one SIGTERM through its pidfd, records each team's
// launcher first, and prints a CLOSED line per team.
func TestL21CloseQuitsEachTeamInstanceOnceAndRecordsIt(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	r.teamProcess("4200", "team-b", v1Family)
	res := r.verb("close")
	if res.code != term.ExitOK {
		t.Fatalf("%+v", res)
	}
	if want := "CLOSED\tteam-a\nCLOSED\tteam-b\n"; res.out != want {
		t.Errorf("stdout %q, want %q", res.out, want)
	}
	if want := []string{"4100 774100 terminated", "4200 774200 terminated"}; strings.Join(r.signals, ",") != strings.Join(want, ",") {
		t.Errorf("signals %q, want %q", r.signals, want)
	}
	rec := r.read(r.record())
	for _, line := range []string{
		"team-a\t" + launcherIn(r.home, "teamchat", "team-a") + "\n",
		"team-b\t" + launcherIn(r.home, v1Family, "team-b") + "\n",
	} {
		if !strings.Contains(rec, line) {
			t.Errorf("record %q lacks %q", rec, line)
		}
	}
	if !strings.Contains(res.errOut, "encrypted") {
		t.Errorf("no word on drafts before closing: %q", res.errOut)
	}
	if len(r.launches()) != 0 {
		t.Errorf("close launched %q", r.launches())
	}
}

// L21 With no Lightning running close changes nothing, needs no desktop, and passes.
func TestL21CloseWithNothingRunningIsANoOp(t *testing.T) {
	r := newRestartWorld(t)
	r.env = map[string]string{}
	r.lightning("4300", euid+1, "XDG_CONFIG_HOME=/elsewhere") // another user's
	res := r.verb("close")
	if res.code != term.ExitOK || res.out != "" || len(r.signals) != 0 || exists(r.record()) {
		t.Fatalf("%+v signals %q", res, r.signals)
	}
}

// L22 An instance still running after CloseBound fails the run by name; it is never sent a
// second signal or SIGKILL, and its team stays in the record.
func TestL22AnInstanceThatDoesNotQuitFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	r.hangs["4100"] = true
	res := r.verb("close")
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team-a (pid 4100) did not quit") {
		t.Fatalf("%+v", res)
	}
	if len(r.signals) != 1 {
		t.Errorf("signals %q, want one SIGTERM", r.signals)
	}
	if r.steps != int(CloseBound/CloseStep) {
		t.Errorf("waited %d steps, want %d", r.steps, int(CloseBound/CloseStep))
	}
	if !strings.Contains(r.read(r.record()), "team-a\t") {
		t.Error("the team that did not quit left the record")
	}
}

// L23 A Lightning not started from a team's instance, or a team with no launcher, is refused
// (78) by pid or team before anything is signalled or recorded.
func TestL23ARunningLightningCloseCannotReopenIsRefusedFirst(t *testing.T) {
	for name, set := range map[string]func(*restartWorld){
		"not a team instance": func(r *restartWorld) { r.lightning("4900", euid, "XDG_CONFIG_HOME="+filepath.Join(r.home, ".config")) },
		"no launcher": func(r *restartWorld) {
			r.lightning("4900", euid, "XDG_CONFIG_HOME="+filepath.Join(r.team("team-z"), "config"))
		},
		"no desktop session": func(r *restartWorld) { r.env = map[string]string{} },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRestartWorld(t)
			r.teamProcess("4100", "team-a", "teamchat")
			set(r)
			res := r.verb("close")
			if res.code != term.ExitConfig || len(r.signals) != 0 || exists(r.record()) {
				t.Fatalf("%+v signals %q", res, r.signals)
			}
			if name != "no desktop session" && !strings.Contains(res.errOut, "4900") {
				t.Errorf("the refusal does not name the process: %q", res.errOut)
			}
		})
	}
}

// L24 reopen launches each recorded team's launcher with gio launch, prints a REOPENED line
// per team, and removes the record.
func TestL24ReopenLaunchesEachRecordedTeam(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	r.teamProcess("4200", "team-b", v1Family)
	if res := r.verb("close"); res.code != term.ExitOK {
		t.Fatalf("close: %+v", res)
	}
	res := r.verb("reopen")
	if res.code != term.ExitOK || res.out != "REOPENED\tteam-a\nREOPENED\tteam-b\n" {
		t.Fatalf("%+v", res)
	}
	want := []string{
		launchLine(launcherIn(r.home, "teamchat", "team-a")),
		launchLine(launcherIn(r.home, v1Family, "team-b")),
	}
	if strings.Join(r.launches(), ",") != strings.Join(want, ",") {
		t.Errorf("launches %q, want %q", r.launches(), want)
	}
	if exists(r.record()) {
		t.Error("the record is still there")
	}
}

// launchArgv is how reopen starts a team from its launcher: gio launch in a user scope of its own,
// its output (and so the instance's) in the journal under the launcher's name, as a start from
// the desktop has it.
func launchArgv(launcher string) []string {
	return []string{
		"systemd-cat", "--identifier=" + strings.TrimSuffix(filepath.Base(launcher), ".desktop"),
		"systemd-run", "--user", "--scope", "--quiet", "--collect", "--", "gio", "launch", launcher,
	}
}

func launchLine(launcher string) string { return strings.Join(launchArgv(launcher), " ") }

// L24 gio launch returns while the team's instance runs on with gio's streams. A captured stream
// was a pipe the instance held: the run waited it out and failed although every team was back,
// and each instance then wrote into a pipe nobody read (Plan 00276, the 7 Dec run). So the
// streams the launch hands on are the journal's (systemd-cat connects them before gio runs), and
// what this process gives systemd-cat is /dev/null, never a pipe it owns. Success is the process
// check alone.
func TestL24ReopenLaunchesWithNoCapturedOutput(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	if res := r.verb("reopen"); res.code != term.ExitOK {
		t.Fatalf("%+v", res)
	}
	launches := 0
	for _, c := range r.run.Calls() {
		if c.Name != "systemd-cat" {
			continue
		}
		launches++
		if want := launchLine(c.Args[len(c.Args)-1]); c.Line() != want {
			t.Errorf("launch %q, want %q", c.Line(), want)
		}
		for name, w := range map[string]io.Writer{"stdout": c.Stdout, "stderr": c.Stderr} {
			if f, ok := w.(*os.File); !ok || f.Name() != os.DevNull {
				t.Errorf("%s: %s is %T, want /dev/null", c.Line(), name, w)
			}
		}
	}
	if launches != 2 {
		t.Fatalf("%d launches, want 2", launches)
	}
}

// L28 A team is reopened with the desktop session's environment, as the desktop starts it, and
// nothing of the caller's: a deploy runs reopen from an agent's shell, and an instance that
// inherited it carried the agent's messaging token and lacked the session's input method and
// session variables (issue #587). The launch is given the user manager's environment alone
// (CleanEnv), read once for the run.
func TestL28ReopenStartsTeamsWithTheSessionsEnvironmentOnly(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	if res := r.verb("reopen", "--commit", installed); res.code != term.ExitOK {
		t.Fatalf("%+v", res)
	}
	probes := 0
	for _, c := range r.run.Calls() {
		switch c.Name {
		case "systemd-run":
			probes++
		case "systemd-cat":
			if !c.CleanEnv || strings.Join(c.Env, "\n") != strings.Join(userSession, "\n") {
				t.Errorf("%s: CleanEnv %v, Env %q; want the user manager's environment alone", c.Line(), c.CleanEnv, c.Env)
			}
		}
	}
	if probes != 1 {
		t.Errorf("the user manager's environment was read %d times, want once", probes)
	}
	for _, pid := range []string{"5000", "5001"} {
		environ := string(r.proc[pid+"/environ"].Data)
		for _, want := range []string{"QT_IM_MODULE=ibus", "QT_IM_MODULES=wayland;ibus", "XMODIFIERS=@im=ibus", "XDG_SESSION_TYPE=wayland"} {
			if !strings.Contains(environ, want) {
				t.Errorf("pid %s lacks %s", pid, want)
			}
		}
		if strings.Contains(environ, "CLAUDE_CODE_") || strings.Contains(environ, "BASH_FUNC_") {
			t.Errorf("pid %s carries the caller's environment: %q", pid, environ)
		}
	}
}

// L28 A user manager that cannot give a desktop session's environment launches nothing: the run
// fails naming why and keeps the record.
func TestL28NoSessionEnvironmentLaunchesNothing(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.session = []string{"XDG_RUNTIME_DIR=/run/user/1000", "DBUS_SESSION_BUS_ADDRESS=unix:path=/x"}
	res := r.verb("reopen")
	if res.code == term.ExitOK || !strings.Contains(res.errOut, "WAYLAND_DISPLAY or DISPLAY") || len(r.launches()) != 0 || !exists(r.record()) {
		t.Fatalf("%+v launches %q", res, r.launches())
	}
}

// L28 A team that came back carrying an agent's variable fails by name: the check of the
// instance itself, whatever started it.
func TestL28ATeamBackWithTheCallersEnvironmentFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.run.OnFunc([]string{"systemd-cat"}, func(c execx.Cmd) (execx.Result, error) {
		pid := itoa(r.nextPid)
		r.nextPid++
		r.instance(pid, r.teamOf[c.Args[len(c.Args)-1]], installed, "CLAUDE_CODE_SESSION_ID=leaked")
		return execx.Result{}, nil
	})
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team team-a (runs with an agent's variable CLAUDE_CODE_SESSION_ID") {
		t.Fatalf("%+v", res)
	}
	if strings.Contains(res.errOut, "leaked") {
		t.Errorf("the variable's value was printed: %q", res.errOut)
	}
}

// L24 With no record reopen does nothing and passes; a failed launch fails by team and keeps
// only that team in the record; with no desktop session it is refused and the record kept.
func TestL24ReopenWithoutRecordAndOnFailure(t *testing.T) {
	r := newRestartWorld(t)
	if res := r.verb("reopen"); res.code != term.ExitOK || res.out != "" || len(r.launches()) != 0 {
		t.Fatalf("no record: %+v", res)
	}
	r.teamProcess("4100", "team-a", "teamchat")
	r.teamProcess("4200", "team-b", "teamchat")
	if res := r.verb("close"); res.code != term.ExitOK {
		t.Fatalf("close: %+v", res)
	}
	r.env = map[string]string{}
	if res := r.verb("reopen"); res.code != term.ExitConfig || len(r.launches()) != 0 || !exists(r.record()) {
		t.Fatalf("no desktop: %+v", res)
	}
	r.env = map[string]string{"DISPLAY": ":0", "DBUS_SESSION_BUS_ADDRESS": "unix:path=/x"}
	r.run.On(launchArgv(launcherIn(r.home, "teamchat", "team-a")), execx.Result{ExitCode: 1, Stderr: []byte("no")})
	res := r.verb("reopen")
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team-a") || res.out != "REOPENED\tteam-b\n" {
		t.Fatalf("%+v", res)
	}
	if rec := r.read(r.record()); !strings.Contains(rec, "team-a\t") || strings.Contains(rec, "team-b") {
		t.Errorf("record after a failed reopen %q", rec)
	}
}

// closeTwo is team-a and team-b running and then closed.
func (r *restartWorld) closeTwo() {
	r.t.Helper()
	r.teamProcess("4100", "team-a", "teamchat")
	r.teamProcess("4200", "team-b", v1Family)
	if res := r.verb("close"); res.code != term.ExitOK {
		r.t.Fatalf("close: %+v", res)
	}
}

// L26 reopen --commit passes only once every recorded team has a running instance again on
// that repository commit (its sandbox's .flatpak-info app-commit).
func TestL26ReopenPassesOnceEveryTeamRunsTheCommit(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitOK || res.out != "REOPENED\tteam-a\nREOPENED\tteam-b\n" {
		t.Fatalf("%+v", res)
	}
	if exists(r.record()) {
		t.Error("the record is still there")
	}
}

// L26 A team whose launch exits 0 and whose instance is not running ReopenBound later fails
// the run (1) by name, and stays in the record; the teams that came back do not.
func TestL26ATeamThatDoesNotComeBackFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.stayDown["team-a"] = true
	r.steps = 0
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team-a (not running") || res.out != "REOPENED\tteam-b\n" {
		t.Fatalf("%+v", res)
	}
	if r.steps != int(ReopenBound/CloseStep) {
		t.Errorf("waited %d steps, want %d", r.steps, int(ReopenBound/CloseStep))
	}
	if rec := r.read(r.record()); !strings.Contains(rec, "team-a\t") || strings.Contains(rec, "team-b") {
		t.Errorf("record %q", rec)
	}
}

// L26 A team back on another repository commit (the install did not take) fails the run by
// name and both commits.
func TestL26ATeamBackOnAnotherCommitFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.launchCommit = strings.Repeat("2", 64)
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team-a (running repository commit "+r.launchCommit+", not "+installed+")") {
		t.Fatalf("%+v", res)
	}
	if res.out != "" {
		t.Errorf("stdout %q", res.out)
	}
}

// L26 A sandbox whose .flatpak-info is missing or names no [Instance] app-commit is not on the
// commit, and the reason says which.
func TestL26SandboxCommitNeedsTheInstanceAppCommit(t *testing.T) {
	proc := fstest.MapFS{
		"7/root/.flatpak-info": &fstest.MapFile{Data: []byte("[Application]\napp-commit=" + installed + "\n")},
	}
	for _, pid := range []string{"7", "8"} {
		if got, err := sandboxCommit(proc, pid); err == nil || !strings.Contains(err.Error(), ".flatpak-info") {
			t.Errorf("pid %s: %q %v", pid, got, err)
		}
	}
}

// L26 --commit is reopen's only, and must be a 64-hex repository commit.
func TestL26CommitIsAReopenArgumentOfSixtyFourHex(t *testing.T) {
	r := newRestartWorld(t)
	for _, args := range [][]string{{"reopen", "--commit", "abc"}, {"close", "--commit", installed}, {"reopen", "--commit"}} {
		if res := r.verb(args[0], args[1:]...); res.code != term.ExitUsage {
			t.Errorf("%q: %+v", args, res)
		}
	}
}

// L27 A /proc file close or reopen reads that is not a regular file (a named pipe would block
// the read for ever) fails the run naming it, and nothing is signalled.
func TestL27AProcFileThatIsNotRegularFailsByName(t *testing.T) {
	for _, file := range []string{"comm", "status", "stat", "environ"} {
		t.Run(file, func(t *testing.T) {
			r := newRestartWorld(t)
			r.teamProcess("4100", "team-a", "teamchat")
			r.proc["4100/"+file] = &fstest.MapFile{Mode: fs.ModeNamedPipe}
			res := r.verb("close")
			if res.code != term.ExitFailure || !strings.Contains(res.errOut, "4100/"+file+": not a regular file") || len(r.signals) != 0 {
				t.Fatalf("%+v signals %q", res, r.signals)
			}
		})
	}
	r := newRestartWorld(t)
	r.closeTwo()
	r.launchCommit = installed
	r.run.OnFunc([]string{"systemd-cat"}, func(c execx.Cmd) (execx.Result, error) {
		pid := itoa(r.nextPid)
		r.nextPid++
		r.instance(pid, r.teamOf[c.Args[len(c.Args)-1]], installed)
		r.proc[pid+"/"+flatpakInfo] = &fstest.MapFile{Mode: fs.ModeNamedPipe}
		return execx.Result{}, nil
	})
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, flatpakInfo+": not a regular file") {
		t.Fatalf("reopen: %+v", res)
	}
}

// L21 A record left by a run whose reopen did not finish is kept and added to, never lost.
func TestL21CloseAddsToARecordLeftBehind(t *testing.T) {
	r := newRestartWorld(t)
	left := "team-old\t" + launcherIn(r.home, "teamchat", "team-old") + "\n"
	r.write(r.record(), left)
	r.teamProcess("4100", "team-a", "teamchat")
	if res := r.verb("close"); res.code != term.ExitOK {
		t.Fatalf("%+v", res)
	}
	if rec := r.read(r.record()); !strings.Contains(rec, left) || !strings.Contains(rec, "team-a\t") {
		t.Errorf("record %q", rec)
	}
}

// L25 close and reopen are the v2 command's only; on the v1 path they are a usage error, and
// the record must be named by an absolute path.
func TestL25CloseAndReopenAreV2VerbsWithAnAbsoluteRecord(t *testing.T) {
	w := newWorld(t)
	if r := w.run([]string{"close", "--record", "/x"}, ""); r.code != term.ExitUsage {
		t.Errorf("v1 close: %+v", r)
	}
	var out, errOut bytes.Buffer
	app := w.app([]string{"reopen", "--record", "relative"}, "", &out, &errOut)
	app.V2 = &V2Env{}
	app.Restart = &RestartEnv{}
	if code := app.Run(); code != term.ExitUsage {
		t.Errorf("a relative record: exit %d %q", code, errOut.String())
	}
	if _, err := os.Stat(w.root()); err == nil {
		t.Error("a refused run wrote the instance tree")
	}
}

// L26 A reopen whose wait is cancelled fails saying it was cancelled, with the context's error,
// never that a team is not running ReopenBound after its launch; the record is kept whole.
func TestL26ACancelledWaitSaysItWasCancelled(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.stayDown["team-a"] = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.ctx = ctx
	r.step = func() <-chan time.Time {
		cancel()
		return nil // never fires: only the cancel can end the wait
	}
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "cancelled") || !strings.Contains(res.errOut, context.Canceled.Error()) {
		t.Fatalf("%+v", res)
	}
	if strings.Contains(res.errOut, "not running") {
		t.Errorf("a cancelled wait blamed the team: %q", res.errOut)
	}
	if rec := r.read(r.record()); !strings.Contains(rec, "team-a\t") || !strings.Contains(rec, "team-b\t") {
		t.Errorf("record %q", rec)
	}
}

// L21 L26 A /proc that cannot be listed fails close before anything is signalled, and fails
// reopen's wait, naming the listing.
func TestL21L26AProcThatCannotBeListedFailsTheRun(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	r.procFS = faultyProc{MapFS: r.proc, listing: syscall.EACCES}
	if res := r.verb("close"); res.code != term.ExitFailure || !strings.Contains(res.errOut, "listing /proc") || len(r.signals) != 0 {
		t.Fatalf("close: %+v signals %q", res, r.signals)
	}
	r.procFS = nil
	if res := r.verb("close"); res.code != term.ExitOK {
		t.Fatalf("close: %+v", res)
	}
	r.procFS = faultyProc{MapFS: r.proc, listing: syscall.EACCES}
	res := r.verb("reopen")
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "listing /proc") || !exists(r.record()) {
		t.Fatalf("reopen: %+v", res)
	}
}

// L26 L27 A Lightning reopen's wait cannot read fails the run naming the file, and keeps the
// record.
func TestL26AnUnreadableProcessDuringTheWaitFailsTheRun(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.run.OnFunc([]string{"systemd-cat"}, func(c execx.Cmd) (execx.Result, error) {
		pid := itoa(r.nextPid)
		r.nextPid++
		r.instance(pid, r.teamOf[c.Args[len(c.Args)-1]], installed)
		r.proc[pid+"/comm"] = &fstest.MapFile{Mode: fs.ModeNamedPipe}
		return execx.Result{}, nil
	})
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "/comm: not a regular file") || !exists(r.record()) {
		t.Fatalf("%+v", res)
	}
}

// L27 A /proc file that is regular but cannot be read fails the run naming it.
func TestL27AProcFileThatCannotBeReadFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	r.procFS = faultyProc{MapFS: r.proc, unreadable: map[string]bool{"4100/environ": true}}
	res := r.verb("close")
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "/proc/4100/environ: "+syscall.EIO.Error()) || len(r.signals) != 0 {
		t.Fatalf("%+v signals %q", res, r.signals)
	}
}

// L21 A Lightning whose status or stat close cannot make sense of fails the run naming it.
func TestL21AProcessCloseCannotParseFailsByName(t *testing.T) {
	for name, tc := range map[string]struct{ file, data, says string }{
		"no Uid line": {"status", "Name:\tlightning-matri\n", "has no Uid line"},
		"bad Uid":     {"status", "Uid:\tx\n", "the Uid line of /proc/4100/status"},
		"short stat":  {"stat", "4100 (lightning-matri) S 1\n", "/proc/4100/stat is short"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRestartWorld(t)
			r.teamProcess("4100", "team-a", "teamchat")
			r.proc["4100/"+tc.file] = &fstest.MapFile{Data: []byte(tc.data)}
			res := r.verb("close")
			if res.code != term.ExitFailure || !strings.Contains(res.errOut, tc.says) || len(r.signals) != 0 {
				t.Fatalf("%+v signals %q", res, r.signals)
			}
		})
	}
}

// L21 L24 A record that is not a regular file, or holds a line that is not a team and its
// launcher, is refused by close and reopen alike; a team listed twice is launched once.
func TestL21L24ARecordThatIsNotARecordIsRefused(t *testing.T) {
	for name, set := range map[string]func(*restartWorld){
		"a directory":         func(r *restartWorld) { r.write(filepath.Join(r.record(), "x"), "") },
		"a bad line":          func(r *restartWorld) { r.write(r.record(), "team-a no-tab\n") },
		"a relative launcher": func(r *restartWorld) { r.write(r.record(), "team-a\trelative\n") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRestartWorld(t)
			set(r)
			if res := r.verb("reopen"); res.code != term.ExitConfig || len(r.launches()) != 0 {
				t.Fatalf("reopen: %+v", res)
			}
			r.teamProcess("4100", "team-a", "teamchat")
			if res := r.verb("close"); res.code != term.ExitConfig || len(r.signals) != 0 {
				t.Fatalf("close: %+v", res)
			}
		})
	}
	r := newRestartWorld(t)
	launcher := launcherIn(r.home, "teamchat", "team-a")
	r.teamOf[launcher] = "team-a"
	r.write(r.record(), "team-a\t"+launcher+"\n\nteam-a\t"+launcher+"\n")
	if res := r.verb("reopen"); res.code != term.ExitOK || len(r.launches()) != 1 {
		t.Fatalf("%+v launches %q", res, r.launches())
	}
}

// L26 reopen launches only a recorded team with no running instance: one already running (the
// teams an earlier reopen launched, or one the owner opened) is never launched again, only
// checked once, with no wait, on the commit; on another commit it fails by name and stays in the
// record. A team not running is launched, however often it was before.
func TestL26ATeamAlreadyRunningIsCheckedNeverLaunched(t *testing.T) {
	r := newRestartWorld(t)
	r.closeTwo()
	r.instance("6000", "team-a", strings.Repeat("2", 64))
	r.steps = 0
	res := r.verb("reopen", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team team-a (already running, not launched again: running repository commit 2222") {
		t.Fatalf("%+v", res)
	}
	if res.out != "REOPENED\tteam-b\n" {
		t.Errorf("stdout %q", res.out)
	}
	if want := []string{launchLine(launcherIn(r.home, v1Family, "team-b"))}; strings.Join(r.launches(), ",") != strings.Join(want, ",") {
		t.Errorf("launches %q, want %q", r.launches(), want)
	}
	if rec := r.read(r.record()); !strings.Contains(rec, "team-a\t") || strings.Contains(rec, "team-b") {
		t.Errorf("record %q", rec)
	}
	r.instance("6000", "team-a", installed)
	res = r.verb("reopen", "--commit", installed)
	if res.code != term.ExitOK || res.out != "REOPENED\tteam-a\n" || len(r.launches()) != 1 || r.steps != 0 {
		t.Fatalf("on the commit: %+v launches %q steps %d", res, r.launches(), r.steps)
	}
}

// teamOn is team's instance running as pid on the repository commit commit, with a launcher of
// the given family.
func (r *restartWorld) teamOn(pid, team, family, commit string) {
	r.t.Helper()
	r.teamProcess(pid, team, family)
	r.instance(pid, team, commit)
}

// previousCommit is a repository commit the installed one has replaced.
var previousCommit = strings.Repeat("2", 64)

// L29 skew names each running team instance current or skewed against a repository commit, in
// team order, changes nothing, and fails when any is skewed.
func TestL29SkewNamesEachInstanceCurrentOrSkewed(t *testing.T) {
	r := newRestartWorld(t)
	r.env = map[string]string{} // it needs no desktop session
	r.teamOn("4200", "team-b", "teamchat", previousCommit)
	r.teamOn("4100", "team-a", "teamchat", installed)
	res := r.args("skew", "--commit", installed)
	want := "CURRENT\tteam-a\nSKEW\tteam-b\trunning repository commit " + previousCommit + ", not " + installed + "\n"
	if res.code != term.ExitFailure || res.out != want {
		t.Fatalf("%+v, want stdout %q", res, want)
	}
	if !strings.Contains(res.errOut, "1 of 2 team instance(s) do not run repository commit "+installed) ||
		!strings.Contains(res.errOut, "restart --record <file> --commit "+installed) {
		t.Errorf("stderr %q does not say how many are skewed and the fix", res.errOut)
	}
	if len(r.signals) != 0 || len(r.launches()) != 0 || exists(r.record()) {
		t.Errorf("skew changed something: signals %q launches %q", r.signals, r.launches())
	}
}

// L29 With every instance on the commit, or none running, skew passes.
func TestL29SkewPassesWhenEveryInstanceIsCurrentOrNoneRuns(t *testing.T) {
	r := newRestartWorld(t)
	if res := r.args("skew", "--commit", installed); res.code != term.ExitOK || res.out != "" {
		t.Fatalf("none running: %+v", res)
	}
	r.teamOn("4100", "team-a", "teamchat", installed)
	if res := r.args("skew", "--commit", installed); res.code != term.ExitOK || res.out != "CURRENT\tteam-a\n" {
		t.Fatalf("current: %+v", res)
	}
}

// L29 An instance whose sandbox cannot be read is skewed, with the reason; it is not passed.
func TestL29AnInstanceWithNoSandboxInfoIsSkewed(t *testing.T) {
	r := newRestartWorld(t)
	r.teamProcess("4100", "team-a", "teamchat")
	res := r.args("skew", "--commit", installed)
	if res.code != term.ExitFailure || !strings.HasPrefix(res.out, "SKEW\tteam-a\t") || !strings.Contains(res.out, ".flatpak-info") {
		t.Fatalf("%+v", res)
	}
}

// L29 skew takes --commit and a 64-hex repository commit alone; anything else is a usage error.
func TestL29SkewTakesACommitAlone(t *testing.T) {
	r := newRestartWorld(t)
	for _, args := range [][]string{
		{"skew"}, {"skew", "--commit"}, {"skew", "--commit", "abc"},
		{"skew", "--record", r.record()}, {"skew", "--commit", installed, "--record", r.record()},
	} {
		if res := r.args(args...); res.code != term.ExitUsage {
			t.Errorf("%q: %+v", args, res)
		}
	}
}

// L29 A /proc that cannot be listed fails skew, naming /proc.
func TestL29AProcThatCannotBeListedFailsSkew(t *testing.T) {
	r := newRestartWorld(t)
	r.procFS = faultyProc{MapFS: r.proc, listing: syscall.EIO}
	res := r.args("skew", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "/proc") {
		t.Fatalf("%+v", res)
	}
}

// L30 restart closes and opens again only the instances not on the commit, and says which it
// left alone.
func TestL30RestartMovesOnlyTheSkewedInstances(t *testing.T) {
	r := newRestartWorld(t)
	r.teamOn("4100", "team-a", "teamchat", previousCommit)
	r.teamOn("4200", "team-b", "teamchat", installed)
	res := r.verb("restart", "--commit", installed)
	want := "CURRENT\tteam-b\nCLOSED\tteam-a\nREOPENED\tteam-a\n"
	if res.code != term.ExitOK || res.out != want {
		t.Fatalf("%+v, want stdout %q", res, want)
	}
	if got := strings.Join(r.signals, ","); got != "4100 774100 terminated" {
		t.Errorf("signals %q, want the skewed instance alone", got)
	}
	if got, want := strings.Join(r.launches(), ","), launchLine(launcherIn(r.home, "teamchat", "team-a")); got != want {
		t.Errorf("launches %q, want %q", got, want)
	}
	if exists(r.record()) {
		t.Error("the record is still there")
	}
	if !strings.Contains(res.errOut, "encrypted") {
		t.Errorf("no word on drafts before closing: %q", res.errOut)
	}
}

// L30 With every instance on the commit restart changes nothing and needs no desktop session.
func TestL30RestartWithNoSkewChangesNothing(t *testing.T) {
	r := newRestartWorld(t)
	r.env = map[string]string{}
	r.teamOn("4100", "team-a", "teamchat", installed)
	res := r.verb("restart", "--commit", installed)
	if res.code != term.ExitOK || res.out != "CURRENT\tteam-a\n" {
		t.Fatalf("%+v", res)
	}
	if len(r.signals) != 0 || len(r.launches()) != 0 || exists(r.record()) {
		t.Errorf("signals %q launches %q", r.signals, r.launches())
	}
}

// L30 A team that does not come back on the commit fails the run by name and stays recorded.
func TestL30ATeamThatDoesNotComeBackFailsByName(t *testing.T) {
	r := newRestartWorld(t)
	r.teamOn("4100", "team-a", "teamchat", previousCommit)
	r.stayDown["team-a"] = true
	res := r.verb("restart", "--commit", installed)
	if res.code != term.ExitFailure || !strings.Contains(res.errOut, "team-a (not running") {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(r.read(r.record()), "team-a\t") {
		t.Error("the team that did not come back left the record")
	}
}

// L30 With no desktop session a skewed instance is refused before anything is signalled.
func TestL30RestartWithNoDesktopSessionSignalsNothing(t *testing.T) {
	r := newRestartWorld(t)
	r.env = map[string]string{}
	r.teamOn("4100", "team-a", "teamchat", previousCommit)
	res := r.verb("restart", "--commit", installed)
	if res.code != term.ExitConfig || len(r.signals) != 0 || exists(r.record()) {
		t.Fatalf("%+v signals %q", res, r.signals)
	}
}

// L30 restart needs --commit, as a 64-hex repository commit.
func TestL30RestartNeedsACommit(t *testing.T) {
	r := newRestartWorld(t)
	for _, args := range [][]string{{"restart"}, {"restart", "--commit", "abc"}, {"restart", "--commit"}} {
		if res := r.verb(args[0], args[1:]...); res.code != term.ExitUsage {
			t.Errorf("%q: %+v", args, res)
		}
	}
}

// L30 A Lightning that is not a team's instance is refused before anything is signalled, as
// close refuses it.
func TestL30ALightningThatIsNotATeamsIsRefused(t *testing.T) {
	r := newRestartWorld(t)
	r.teamOn("4100", "team-a", "teamchat", previousCommit)
	r.lightning("4900", euid, "XDG_CONFIG_HOME="+filepath.Join(r.home, ".config"))
	res := r.verb("restart", "--commit", installed)
	if res.code != term.ExitConfig || len(r.signals) != 0 || !strings.Contains(res.errOut, "4900") {
		t.Fatalf("%+v signals %q", res, r.signals)
	}
}
