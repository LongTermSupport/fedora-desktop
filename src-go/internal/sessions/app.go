// Package sessions is ccy-sessions: the host command that lists every CCY and cc session,
// attaches, takes over or ends one, warns them all before a reboot, and brings them back after
// one. Every external effect goes through the App's seams, so each flow is tested against a
// scripted runner and a clock that only moves when the App waits.
package sessions

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccyenv"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/gitx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostcheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessprobe"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ttyecho"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

//go:embed usage.txt
var usage string

const (
	// launcher is what Ctrl-N runs; it is not overridable.
	launcher = "/var/local/claude-yolo/claude-yolo"
	// defaultLib is where the CCY libraries are installed.
	defaultLib = "/var/local/claude-yolo/lib"
	// containerWorkspace is where ccy mounts a project inside its container.
	containerWorkspace = ccyenv.Workspace
	// cmdReboot names the reboot subcommand, and the systemctl verb it ends in.
	cmdReboot = "reboot"
	// cmdDeclare names the subcommand that writes a record for a session that is not running.
	cmdDeclare = "declare"
	// flagDryRun is the flag that says what would be done and does none of it.
	flagDryRun = "--dry-run"
	// maxTries is how many refused picks end the picker.
	maxTries = 3
)

// Config is the environment the tool reads, parsed once per run.
type Config struct {
	CcyLib string
	// Minute is one "minute" of the reboot countdown; a test sets it to nothing.
	Minute time.Duration
	// Poll is how often verify-restore --wait and set-going look again.
	Poll time.Duration
	// SetGoingWait is the set-going lock wait and its prompt-wait deadline.
	SetGoingWait time.Duration
	// StartWindow is how long a typed input has to be taken.
	StartWindow time.Duration
	// SubmitDelay is the pause between typed text and Enter.
	SubmitDelay time.Duration
	// CPUSample is the length of the CPU sample; zero means the shortest possible.
	CPUSample          time.Duration
	TakeOverWaitTenths int
	PassphraseFile     string
	BootIDFile         string
	// ProcStatFile is where this boot's start time (btime) is read; empty means the kernel's.
	ProcStatFile string
}

// loadConfig reads the knobs, each a whole or fractional number of seconds. A value that is not
// one is refused, not guessed.
func loadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		CcyLib:         getenv("CCY_LIB"),
		PassphraseFile: getenv(unlockFileEnv), BootIDFile: getenv("CCY_BOOT_ID_FILE"),
		ProcStatFile: getenv("CCY_PROC_STAT_FILE"), TakeOverWaitTenths: 50,
	}
	if cfg.CcyLib == "" {
		cfg.CcyLib = defaultLib
	}
	knobs := []struct {
		name string
		def  time.Duration
		into *time.Duration
	}{
		{"CCY_SESSIONS_MINUTE_SECONDS", time.Minute, &cfg.Minute},
		{"CCY_SESSIONS_POLL_SECONDS", 5 * time.Second, &cfg.Poll},
		{"CCY_SESSIONS_SET_GOING_WAIT", 1200 * time.Second, &cfg.SetGoingWait},
		{"CCY_SESSIONS_START_WINDOW", 120 * time.Second, &cfg.StartWindow},
		{"CCY_SESSIONS_SUBMIT_DELAY", 200 * time.Millisecond, &cfg.SubmitDelay},
		{"CCY_CPU_SAMPLE_SECONDS", time.Second, &cfg.CPUSample},
	}
	for _, k := range knobs {
		d, err := seconds(getenv, k.name, k.def)
		if err != nil {
			return Config{}, err
		}
		*k.into = d
	}
	if raw := getenv("CCY_TMUX_TAKE_OVER_WAIT_TENTHS"); raw != "" {
		tenths, err := strconv.Atoi(raw)
		if err != nil || tenths < 0 {
			return Config{}, fmt.Errorf("CCY_TMUX_TAKE_OVER_WAIT_TENTHS is '%s', not a whole number of tenths of a second", raw)
		}
		cfg.TakeOverWaitTenths = tenths
	}
	return cfg, nil
}

// maxKnobSeconds is the longest a timing knob may be set to, a day: past it a knob is a
// mistake, and a number past a time.Duration would wrap negative.
const maxKnobSeconds = 86400

// seconds is the named variable as a duration; unset is def.
func seconds(getenv func(string) string, name string, def time.Duration) (time.Duration, error) {
	raw := getenv(name)
	if raw == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%s is '%s', not a number of seconds", name, raw)
	}
	if f > maxKnobSeconds {
		return 0, fmt.Errorf("%s is '%s', more than %d seconds", name, raw, maxKnobSeconds)
	}
	return time.Duration(f * float64(time.Second)), nil
}

// App is one run of ccy-sessions. Every external effect goes through a seam: Runner for the
// programs it runs, Execer for the one process replacement, the streams, the environment, the
// clock and the waits. A test sets those it cares about and wire fills in the rest.
type App struct {
	Runner execx.Runner
	Execer execx.Execer
	// Echo holds the terminal's echo off for the run, so keys typed between two screens are not
	// echoed over the next (ttyecho); nil holds nothing. NewApp runs Runner and Execer under it.
	Echo   *ttyecho.Hold
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// Unsetenv removes a variable from this process, so a child never inherits it.
	Unsetenv func(string) error

	Term *term.Term
	Tmux *tmuxccy.Tmux
	Git  *gitx.Git
	// Checkouts says whether the folder the picker runs in is a checkout ccy may start in (not
	// an LXC container's files seen from the host).
	Checkouts *hostcheckout.Finder
	Picker    *ui.Picker
	Probe     *sessprobe.Probe
	// Transcripts reads only what each polled transcript gained since the last look.
	Transcripts *transcript.Cache
	// Closer closes a session from its menu: /compact, then /exit (sessclose).
	Closer sessclose.Closing
	// WindDown compacts sessions before a planned reboot and leaves them running (sessclose).
	WindDown sessclose.WindingDown
	// Tokens judges a ccy record's --token as its launch would: the file it starts on and the
	// usage left on it (restore --check and declare, fedora-desktop#283).
	Tokens TokenReader
	// Teams says which teams each session is a seat of, and its role in each: the picker's
	// cards show them.
	Teams Memberships

	// Now is the clock. Pause waits d, or until a signal arrives on sig, and reports whether
	// it was interrupted. Signals starts listening for INT and TERM and returns the channel
	// and the function that stops listening.
	Now     func() time.Time
	Pause   func(d time.Duration, sig <-chan os.Signal) bool
	Signals func() (<-chan os.Signal, func())

	// IsTerminal says whether stdin or stdout is a terminal; InContainer whether this is a CCY
	// container; Executable whether a path may be executed; Getuid the effective user.
	IsTerminal  func(v any) bool
	InContainer func() bool
	Executable  func(path string) bool
	Getuid      func() int
	// Hostname is this host's name, as `hostname` prints it; LookPath finds a program on PATH.
	// restore --check asks them as a ccy launch would (fedora-desktop#284).
	Hostname func() (string, error)
	LookPath func(string) (string, error)
	// TeamStatus reads a teamchat team's status record, which names each seat's role, for the
	// restore's seat pass (Plan 00265 R89).
	TeamStatus func(paths.TeamID) (status.Record, bool, error)

	cfg      Config
	writeErr error // the first failed write to Stdout through out
}

// NewApp is the production App: the real OS and the process's own streams.
func NewApp() *App {
	echo := ttyecho.New(os.Stdin)
	a := &App{Echo: echo, Runner: echo.Runner(execx.OS{}), Execer: echo.Execer(execx.OS{})}
	a.wire()
	return a
}

// Run dispatches args (without the program name) and returns the exit code. Output that could
// not be written turns a success into a failure. The terminal's echo is held off for the run
// and its mode put back at the end.
func (a *App) Run(args []string) term.ExitCode {
	a.wire()
	var code term.ExitCode
	if err := a.Echo.Held(func() { code = a.run(args) }); err != nil {
		a.Term.PrintError(err.Error() + "; run reset to see what you type.")
		if code == term.ExitOK {
			code = term.ExitFailure
		}
	}
	return a.Term.Finish(code, a.writeErr)
}

// verb is one subcommand the dispatcher routes and the flow that runs it.
type verb struct {
	name string
	run  func(*App, context.Context, []string) term.ExitCode
}

// verbs is the dispatch table: every subcommand ccy-sessions routes.
var verbs = []verb{
	{"notify", (*App).notify},
	{cmdReboot, (*App).reboot},
	{"restore", (*App).runRestore},
	{"set-going", (*App).setGoing},
	{"verify-restore", (*App).verifyRestore},
	{cmdDeclare, (*App).declareSession},
	{cmdWindDown, (*App).windDownSessions},
	{cmdForget, (*App).forget},
	{cmdRetire, (*App).retireConversation},
}

// HelpVerbs is every verb path the dispatcher routes, each of which answers --help.
func HelpVerbs() [][]string {
	out := make([][]string, 0, len(verbs))
	for _, v := range verbs {
		out = append(out, []string{v.name})
	}
	return out
}

// findVerb is the table's row for name.
func findVerb(name string) (verb, bool) {
	i := slices.IndexFunc(verbs, func(v verb) bool { return v.name == name })
	if i < 0 {
		return verb{}, false
	}
	return verbs[i], true
}

func (a *App) run(args []string) term.ExitCode {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	_, isVerb := findVerb(sub)
	if isVerb && term.AsksHelp(args[1:]) {
		a.out(usage)
		return term.ExitOK
	}
	switch {
	case isVerb, sub == "":
	case sub == "-l" || sub == "--list":
		if len(args) > 1 {
			return a.usageError(fmt.Sprintf("'%s' takes no further arguments.", sub))
		}
	case sub == "-h" || sub == "--help":
		a.out(usage)
		return term.ExitOK
	default:
		return a.usageError(fmt.Sprintf("unknown option '%s'.", sub))
	}
	lib := a.Getenv("CCY_LIB")
	if lib == "" {
		lib = defaultLib
	}
	if !a.ccyInstalled(lib) {
		return term.ExitFailure
	}
	cfg, err := loadConfig(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	a.cfg = cfg
	a.wireProbe()
	rest := []string(nil)
	if len(args) > 1 {
		rest = args[1:]
	}
	return a.dispatch(context.Background(), sub, rest)
}

// wire fills every seam and adapter that is not set yet.
func (a *App) wire() {
	if a.Runner == nil {
		a.Runner = execx.OS{}
	}
	if a.Execer == nil {
		a.Execer = execx.OS{}
	}
	if a.Stdin == nil {
		a.Stdin = os.Stdin
	}
	if a.Stdout == nil {
		a.Stdout = os.Stdout
	}
	if a.Stderr == nil {
		a.Stderr = os.Stderr
	}
	if a.Getenv == nil {
		a.Getenv = os.Getenv
	}
	if a.Unsetenv == nil {
		a.Unsetenv = os.Unsetenv
	}
	a.wireSeams()
	if a.Term == nil {
		a.Term = &term.Term{Err: a.Stderr, IsTerminal: a.IsTerminal, Getenv: a.Getenv}
	}
	if a.Tmux == nil {
		a.Tmux = &tmuxccy.Tmux{Runner: a.Runner, Term: a.Term, Stdin: a.Stdin, Stdout: a.Stdout, Stderr: a.Stderr}
	}
	if a.Git == nil {
		a.Git = gitx.New(a.Runner)
	}
	if a.Checkouts == nil {
		a.Checkouts = &hostcheckout.Finder{Git: a.Git, ReadFile: os.ReadFile}
	}
	if a.Picker == nil {
		a.Picker = &ui.Picker{Runner: a.Runner, Stderr: a.Stderr, Plain: !a.Term.ColourOn(a.Stderr)}
	}
	if a.Transcripts == nil {
		a.Transcripts = transcript.NewCache()
	}
	a.wireCloser()
	a.wireTokens()
}

// wireCloser fills the close and the wind-down: one sessclose Closer for both.
func (a *App) wireCloser() {
	if a.Closer != nil && a.WindDown != nil {
		return
	}
	c := sessclose.New(a.Tmux, func() (*registry.Store, error) { return registry.Locate(a.Getenv) }, a.Getenv)
	c.Transcripts, c.Now = a.Transcripts, a.Now
	c.Sleep = func(d time.Duration) { a.Pause(d, nil) }
	if a.Closer == nil {
		a.Closer = c
	}
	if a.WindDown == nil {
		a.WindDown = c
	}
}

// wireTokens fills the token reader: ccy's own pool and usage reader.
func (a *App) wireTokens() {
	if a.Tokens == nil {
		a.Tokens = a.newLaunchTokens()
	}
	if a.Teams == nil {
		a.Teams = lookupTeams{getenv: a.Getenv, lookup: hot.Lookup{Teamchat: teamchatSeats(a.Getenv, a.Stderr)}}
	}
}

// wireSeams fills the clock, wait, signal and file-system seams.
func (a *App) wireSeams() {
	if a.Now == nil {
		a.Now = time.Now
	}
	if a.Pause == nil {
		a.Pause = pauseFor
	}
	if a.Signals == nil {
		a.Signals = notifySignals
	}
	if a.IsTerminal == nil {
		a.IsTerminal = term.FileIsTerminal
	}
	if a.InContainer == nil {
		a.InContainer = ccyenv.InContainer
	}
	if a.Executable == nil {
		a.Executable = isExecutable
	}
	if a.Getuid == nil {
		a.Getuid = os.Geteuid
	}
	if a.Hostname == nil {
		a.Hostname = os.Hostname
	}
	if a.LookPath == nil {
		a.LookPath = exec.LookPath
	}
	if a.TeamStatus == nil {
		a.TeamStatus = system.StatusRecord
	}
}

// wireProbe builds the host probe for the configured CPU sample length.
func (a *App) wireProbe() {
	if a.Probe != nil {
		return
	}
	a.Probe = &sessprobe.Probe{
		Tmux: a.Tmux, Runner: a.Runner, SampleFor: max(a.cfg.CPUSample, time.Nanosecond),
	}
}

func (a *App) dispatch(ctx context.Context, sub string, rest []string) term.ExitCode {
	if v, ok := findVerb(sub); ok {
		return v.run(a, ctx, rest)
	}
	switch sub {
	case "-l", "--list":
		return a.list(ctx)
	default:
		return a.picker(ctx)
	}
}

// ccyInstalled refuses to go on without the CCY libraries, saying why: inside a container
// ccy-sessions is simply in the wrong place.
func (a *App) ccyInstalled(lib string) bool {
	msg := ccyenv.Missing("ccy-sessions", lib, a.InContainer)
	if msg != "" {
		a.sayf("%s", msg)
	}
	return msg == ""
}

// usageError is a mistake in how the command was called: exit 64.
func (a *App) usageError(msg string) term.ExitCode {
	a.sayf("ccy-sessions: %s See ccy-sessions --help.\n", msg)
	return term.ExitUsage
}

// out writes to stdout, the tool's payload: the help text, the table and the verify report.
// The first failed write is kept and Run turns it into a failure exit.
func (a *App) out(s string) {
	if _, err := io.WriteString(a.Stdout, s); err != nil && a.writeErr == nil {
		a.writeErr = err
	}
}

// say writes a status line to stderr.
func (a *App) sayf(format string, args ...any) { a.Term.Printf(format, args...) }

// fail prints an ERROR: line.
func (a *App) fail(msg string) { a.Term.PrintError(msg) }

func (a *App) failErr(err error) { a.Term.PrintError(err.Error()) }

// failed is a run's exit on err, printing err unless it was reported where it happened.
func (a *App) failed(err error) term.ExitCode {
	if !errors.Is(err, errReported) {
		a.failErr(err)
	}
	return term.ExitFailure
}

// pauseFor waits d, or until a signal arrives on sig, and reports whether one did.
func pauseFor(d time.Duration, sig <-chan os.Signal) bool {
	if d <= 0 {
		select {
		case <-sig:
			return true
		default:
			return false
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return false
	case <-sig:
		return true
	}
}

// notifySignals listens for INT and TERM until the returned function is called.
func notifySignals() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	return ch, func() { signal.Stop(ch) }
}

// isExecutable reports whether the path may be executed by this user.
func isExecutable(path string) bool {
	const execute = 1
	return syscall.Access(filepath.Clean(path), execute) == nil
}

var errReported = errors.New("already reported")
