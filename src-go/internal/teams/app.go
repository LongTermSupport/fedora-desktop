// Package teams is ccy-teams: the host command that creates, applies and removes agent teams.
// It parses the command line, checks that CCY is installed here and hands the subcommand to the
// package that owns it:
//
//	board   the table of teams, seats and people, --list, and --graph (the same as a Mermaid flowchart)
//	picker  the interactive list (no argument), with the seats, login and create flows it calls
//	ops     apply, remove, backup and restore
//	create  the create wizard
//	lxcadd  lxc-add: an LXC container's agent joins a team
//	find    for-checkout: the teams that work on this checkout's repository
//	choose  choose-seat and describe-seats: the launcher's seat and role questions
//	chooser choose-teams: which team the launcher's session joins, then its seat through choose
//	shutdown shutdown: every session of a team sent /exit, and the team row's menu line
//	restart restart: a team's desktop sessions resume their conversations, and the menu line
//	winddown wind-down: a team's desktop sessions sent /goal clear and the wind-down, and the menu line
//	settings the team row's Edit settings: the team's entry edited, saved and applied
//	membership internal membership-init: the launcher writes a session's desired membership
//	containername internal claim-container-name: the launcher's container name, claimed atomically
//	gocache internal go-cache: the launcher's Go caches, on the host and bounded
//	discover the one lookup of which session names a seat (records and desired memberships)
//	hot     session list, add, remove, move, role and repair: a running session's teams and roles
//	system  system: which bus (agent-bus or teamchat) each team of a launch is live on
//	seatsweep seats sweep: the owner's teamchat seat sweep, and the user units that run it
//
// App only wires them over one host.Host and dispatches.
package teams

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/boottime"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutpin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lxcfreeze"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	teamdeclare "github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/sweep"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/choose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/chooser"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/containername"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/create"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/find"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/gocache"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/humanadmin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/login"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcadd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcsession"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/memberadmin"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/picker"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/restart"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatadd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatmodel"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seats"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatsweep"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/sessionname"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/settings"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/shutdown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamchatlaunch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2wizard"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/winddown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

//go:embed usage.txt
var usage string

// App is one run of ccy-teams: the host and the flows built over it.
type App struct {
	*host.Host

	Board *board.Collector
	Ops   *ops.Ops
	// V2Apply is apply over a v2 team: the verdict, read only.
	V2Apply *v2decl.Apply
	// V2Wizard is create --teamchat, settings, rename, lxc-add and remove over a v2 team: each writes
	// the declaration and says what to run next.
	V2Wizard *v2wizard.Wizard
	Login    *login.Login
	Seats    *seats.Seats
	Create   *create.Wizard
	Lxc      *lxcadd.Adder
	Find     *find.Find
	Choose   *choose.Choose
	// Chooser is choose-teams.
	Chooser *chooser.Chooser
	Picker  *picker.Picker
	// Shutdown ends every session of a team.
	Shutdown *shutdown.Shutdown
	// Restart restarts a team's desktop sessions, each resuming its conversation.
	Restart *restart.Restart
	// WindDown tells every desktop session of a team to wind down, its goal cleared first.
	WindDown *winddown.WindDown
	// Membership is `internal membership-init`, the launcher's.
	Membership *membership.Init
	// ContainerName is `internal claim-container-name`, the launcher's.
	ContainerName *containername.Claim
	// GoCache is `internal go-cache`, the launcher's.
	GoCache *gocache.Cache
	// Pin is `approve` (a person's) and `internal project-mounts` and `internal checkout-pin`
	// (the launcher's): checkout files the host applies, only as a person approved them.
	Pin checkoutpin.Command
	// Session is `ccy-teams session ...`, hot control of a running session.
	Session *hot.Hot
	// System is `ccy-teams system`, each team's live system, the launcher's.
	System *system.Cmd
	// Launch is the launcher's `internal launch-args`, `seat-check`, `seat-take` and
	// `bus-disconnected`, over both systems.
	Launch *teamchatlaunch.Verbs
	// Sweep is `ccy-teams seats`, the owner's teamchat seat sweep and its user units.
	Sweep *seatsweep.Cmd
	// SeatConversation is `ccy-teams seats conversation`, the id a seat's session recorded.
	SeatConversation *SeatConversation
	// SeatAdd is `ccy-teams seats add`, one teamchat seat issued and placed for this checkout.
	SeatAdd *seatadd.Cmd
	// SeatRenew is `ccy-teams seats renew`, this checkout's placed seats given a new credential.
	SeatRenew *seatadd.RenewCmd
	// SeatModel is `ccy-teams seats model`, the model a team's seats, or one seat, start on.
	SeatModel *seatmodel.Cmd
	// SeatRecent is `ccy-teams seats recent`, the seats that last ran here, one resumed by its launcher.
	SeatRecent *SeatRecent
	// SeatResume is `ccy-teams internal seat-resume`, the conversation a seated launch runs.
	SeatResume *SeatResume
	// Interrupted makes the run's context: Ctrl-C cancels it instead of ending the process,
	// so the sudo credential is still dropped (review L-A).
	Interrupted func(context.Context) (context.Context, context.CancelFunc)
}

// NewApp is the production App: the real OS and the process's own streams.
func NewApp(cfg config.Config) *App { return Wire(host.New(cfg)) }

// NewAppFor is NewApp for the command line args: a command whose stdout is a value its caller
// captures (choose-teams) is given a host that prints everything else on stderr, so a play's
// output cannot reach the value.
func NewAppFor(cfg config.Config, args []string) *App {
	if len(args) > 0 && (args[0] == subChooseTeams || args[0] == subLaunchSummary || args[0] == subSystem || args[0] == subSeats) ||
		len(args) > 1 && args[0] == subInternal && (args[1] == verbLaunchArgs || args[1] == verbSeatCheck || args[1] == verbSeatResume) {
		return Wire(host.NewDiverted(cfg))
	}
	return NewApp(cfg)
}

// subChooseTeams is the subcommand whose stdout is its payload.
const subChooseTeams = "choose-teams"

// subLaunchSummary is the launch summary, whose stdout is its payload too.
const subLaunchSummary = "launch-summary"

// subSystem is `ccy-teams system`, whose stdout is its payload too.
const subSystem = "system"

// subSeats is `ccy-teams seats`: the sweep, and the units text the play captures from stdout.
const subSeats = "seats"

// The launcher's verbs whose stdout is their payload: the run arguments and the canonical list.
const (
	verbLaunchArgs = "launch-args"
	verbSeatCheck  = "seat-check"
)

// subChooseSeat is the launcher's seat and role question.
const subChooseSeat = "choose-seat"

// subDescribeSeats names a launch's seats with their roles.
const subDescribeSeats = "describe-seats"

// Wire builds the flows over h, after h has built every adapter it was not given.
func Wire(h *host.Host) *App {
	h.Wire()
	kit := flow.New(h)
	b := board.Wired(h)
	o := ops.New(h, b.Statuses, b.Changed)
	l := login.New(h, kit, b, o)
	o.SignInGap = l.SignInGap
	s := seats.New(h, kit, o)
	c := create.New(h, o, l)
	x := lxcadd.New(h, kit, o)
	pick := choose.New(h, kit, s)
	down := shutdown.New(h, kit, b)
	list := picker.New(h, kit, b, o, c, l, s, x)
	list.Shutdown = down
	again := restart.New(h, kit, b)
	list.Restart = again
	calm := winddown.New(h, kit, b)
	list.WindDown = calm
	list.LxcSession = lxcsession.New(h, kit)
	list.Settings = settings.New(h, kit, o.ApplyTeams, o.Locked, s.ChangeRole)
	list.Humans = humanadmin.Admin{Sudo: h.Sudo}
	v2Wizard := newV2Wizard(h, kit, o.Locked)
	list.V2Wizards = v2Wizard
	session := hot.New(h, kit, s.Roles)
	o.SessionsIn, o.TakeOut = session.SessionsIn, session.TakeOut
	o.ForgetTeam = func(team string) error { return forgetTeam(h.Registry, team) }
	o.StoppedIn = func(team string) ([]string, error) { return stoppedOnBus(h.Registry, h.Getenv, team) }
	o.TakeStoppedOff = func(team string, names []string) error { return takeStoppedOffIn(h.Registry, team, names) }
	list.Session = session
	chosen := chooser.New(h, pick.PickSeat, c.RunForChooser, o.ApplyTeams, o.Locked)
	chosen.Probe = pick.Probe
	membershipInit := membership.New(h)
	sys := newSystem(h)
	adder := &seatadd.Adder{
		Getenv: h.Getenv, Where: teamWhere(h), HostVars: h.HostVars, SSH: h.Runner, Origin: h.Git.RemoteURL, Site: seatadd.HostVarsSite(h.HostVars),
		Issuer: seatadd.SudoIssuer{Sudo: h.Sudo}, Place: placeissued.Place,
		Interactive: func() bool { return h.IsTerminal(h.Stdin) && h.IsTerminal(h.Stderr) }, Pick: kit.Choose,
		Seats: renewSeats(sys), NowMS: nowMS,
	}
	chosen.Teamchat = &chooser.Teamchat{
		Live: sys.Live, SeatCount: sys.SeatCount, Handles: sys.Handles, Teams: sys.PoolTeams, Answers: sys.Answers,
		Pool: sys.PoolState, Reattach: chooser.TmuxReattach(h.Tmux, h.Getenv),
		LastRan: func(checkout, team, seat string) (int64, string, error) {
			ran, err := conversation.SeatRan(checkout, membership.Seat{Team: team, Seat: seat}, conversation.Here(h.Getenv))
			return ran.MS, ran.Prompt, err
		},
		NewSeat: adder.NewSeat(sys.Getwd, func(msg string) { h.Print(h.Stderr, msg+"\n") }),
	}
	pick.Teamchat = sys.Live
	launch := newLaunch(h, membershipInit, sys)
	session.Teamchat = func(checkout, name, kind string) (hot.TeamchatSeats, bool, error) {
		seats, found, err := launch.HotSeats(checkout, name, hot.MemberType(kind))
		if err != nil || !found {
			return nil, false, err
		}
		return seats, true, nil
	}
	session.Members = memberadmin.Admin{Sudo: h.Sudo}
	// restart finds a running session through the same lookup as session list and add (R51).
	again.Lookup = session.Lookup()
	return &App{
		V2Apply:  newV2Apply(h),
		V2Wizard: v2Wizard,
		Host:     h, Board: b, Ops: o, Login: l, Seats: s, Create: c, Lxc: x, Find: find.New(h), Choose: pick,
		Chooser: chosen,
		Picker:  list, Shutdown: down, Restart: again, WindDown: calm, Membership: membershipInit, ContainerName: containername.New(h), GoCache: gocache.New(h),
		Pin:     newPin(h),
		Session: session,
		System:  sys,
		Launch:  launch,
		Sweep:   newSweep(h),
		SeatConversation: &SeatConversation{
			Stdout: h.Payload, Stderr: h.Stderr, Getenv: h.Getenv, Getwd: os.Getwd, NowMS: nowMS,
		},
		SeatResume: &SeatResume{
			Stdout: h.Payload, Stderr: h.Stderr, Getenv: h.Getenv, Getwd: os.Getwd, NowMS: nowMS, NewID: NewConversationID,
		},
		SeatAdd: &seatadd.Cmd{
			Stdout: h.Payload, Stderr: h.Stderr, Getwd: os.Getwd, Adder: adder,
		},
		SeatRenew:  &seatadd.RenewCmd{Stderr: h.Stderr, Getwd: os.Getwd, Adder: adder},
		SeatModel:  newSeatModel(h),
		SeatRecent: newSeatRecent(h, kit, sys),
		Interrupted: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return signal.NotifyContext(ctx, os.Interrupt)
		},
	}
}

// newSeatRecent is `ccy-teams seats recent` over h: the working directory's checkout and pool,
// what each seat last ran (conversation.SeatRan, as the chooser reads it), the picker, and the
// installed launcher (registry.LauncherOf) exec'd with the terminal's mode put back (host.Exec).
func newSeatRecent(h *host.Host, kit *flow.Kit, sys *system.Cmd) *SeatRecent {
	return &SeatRecent{
		Stdout: h.Payload, Stderr: h.Stderr, Home: h.Home,
		Checkout: func(ctx context.Context) (string, error) {
			here, err := h.Checkouts.Find(ctx, "")
			if err != nil {
				return "", err
			}
			if here.Top == "" {
				return "", errors.New("the working directory is in no checkout: run it from the checkout whose seats it lists")
			}
			return here.Top, nil
		},
		Teams: sys.PoolTeams, Pool: sys.PoolState,
		LastRan: func(checkout, team, seat string) (conversation.Ran, error) {
			return conversation.SeatRan(checkout, membership.Seat{Team: team, Seat: seat}, conversation.Here(h.Getenv))
		},
		NowMS:       nowMS,
		BootMS:      func() (int64, error) { return boottime.ReadMS(boottime.Kernel) },
		Interactive: func() bool { return h.IsTerminal(h.Stdin) && h.IsTerminal(h.Stderr) },
		Choose:      kit.Choose,
		Launcher:    func(prefix string) (string, error) { return registry.LauncherOf(h.Getenv, prefix) },
		Exec:        h.Exec,
	}
}

// renewSeats is `seats renew`'s seats: checkout's pool seats of kind of team as a launch is
// offered them (sys.PoolState, for checkout rather than the working directory), each with when
// its conversation last ran there and its first prompt.
func renewSeats(sys *system.Cmd) func(context.Context, string, paths.TeamID, string) ([]seatchoice.Seat, error) {
	return func(_ context.Context, checkout string, team paths.TeamID, kind string) ([]seatchoice.Seat, error) {
		in := *sys
		in.Getwd = func() (string, error) { return checkout, nil }
		seats, err := in.PoolState(team.String(), kind)
		if err != nil {
			return nil, err
		}
		for i := range seats {
			ran, err := conversation.SeatRan(checkout, membership.Seat{Team: team.String(), Seat: seats[i].Name}, conversation.Here(sys.Getenv))
			if err != nil {
				return nil, err
			}
			seats[i].LastRanMS, seats[i].Prompt = ran.MS, ran.Prompt
		}
		return seats, nil
	}
}

// newSeatModel is `ccy-teams seats model` over the owner's seat store, a seat found in the working
// directory checkout's pool as a launch of its kind would find it.
func newSeatModel(h *host.Host) *seatmodel.Cmd {
	return &seatmodel.Cmd{
		Stdout: h.Payload, Stderr: h.Stderr,
		Store: func() (paths.Store, error) {
			store, _, _, err := system.Here(h.Getenv, os.Getwd)
			return store, err
		},
		Resolve: func(team paths.TeamID, seat, kind string) (paths.SeatName, error) {
			store, key, _, err := system.Here(h.Getenv, os.Getwd)
			if err != nil {
				return paths.SeatName{}, err
			}
			pool, err := system.PoolSeats(store, key, team)
			if err != nil {
				return paths.SeatName{}, err
			}
			return teamchatlaunch.ChooseSeat(pool, team.String(), seat, kind)
		},
	}
}

// Run dispatches args (without the program name) and returns the exit code. Output that could
// not be written turns a success into a failure.
//
// A run that made sudo ready drops the credential last (security audit H1): a launcher may
// start an agent's session on this terminal next, and it must not inherit the owner's sudo.
// A launcher started by exec takes its seats through `agent-bus seat take`, which drops it too.
//
// The terminal's echo is held off from the first screen (Host.Echo) and its mode put back
// before the credential is dropped, a panic included.
func (a *App) Run(args []string) term.ExitCode {
	ctx, stop := a.Interrupted(context.Background())
	var code term.ExitCode
	err := a.Echo.Held(func() { code = a.run(ctx, args) })
	stop()
	if err != nil {
		a.Term.PrintError(err.Error() + "; run reset to see what you type.")
		if code == term.ExitOK {
			code = term.ExitFailure
		}
	}
	if err := a.Sudo.Forget(context.Background()); err != nil {
		a.Term.PrintError("the sudo credential could not be dropped (" + err.Error() +
			"); run sudo -k before starting an agent on this terminal.")
		if code == term.ExitOK {
			code = term.ExitFailure
		}
	}
	if why := term.Explain(code); why != "" {
		a.Print(a.Stderr, "ccy-teams: "+why+".\n")
	}
	return a.Term.Finish(code, a.Out.Err())
}

func (a *App) run(ctx context.Context, args []string) term.ExitCode {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "", "create", "lxc-add", subApprove, "apply", "remove", subSettings, subRename, "backup", "restore", "shutdown", subRestart, subWindDown, "for-checkout", "record-seats",
		subChooseSeat, subDescribeSeats, subChooseTeams, subLaunchSummary, subInternal, subSession, subSystem, subSeats:
	case "-l", "--list", subGraph:
		if len(args) > 1 {
			return a.usageError(fmt.Sprintf("'%s' takes no further arguments.", sub))
		}
	case "-h", "--help":
		a.Print(a.Stdout, usage)
		return term.ExitOK
	default:
		return a.usageError(fmt.Sprintf("unknown option '%s'.", sub))
	}
	if !a.CcyInstalled() {
		return term.ExitFailure
	}
	switch sub {
	case subInternal:
		return a.internal(ctx, args[1:])
	case subSession:
		return a.Session.Run(ctx, args[1:])
	case subSystem:
		return a.System.Run(ctx, args[1:])
	case subSeats:
		return a.seats(ctx, args[1:])
	}
	return a.dispatch(ctx, sub, args[min(1, len(args)):])
}

// seats dispatches `ccy-teams seats <verb>`; with no verb it names, the sweep.
func (a *App) seats(ctx context.Context, rest []string) term.ExitCode {
	verb := ""
	if len(rest) > 0 {
		verb = rest[0]
	}
	switch verb {
	case verbSeatConversation:
		return a.SeatConversation.Run(rest[1:])
	case seatadd.Verb:
		return a.SeatAdd.Run(ctx, rest[1:])
	case seatadd.RenewVerb:
		return a.SeatRenew.Run(ctx, rest[1:])
	case seatmodel.Verb:
		return a.SeatModel.Run(rest[1:])
	case verbSeatRecent:
		return a.SeatRecent.Run(ctx, rest[1:])
	}
	return a.Sweep.Run(ctx, rest)
}

// dispatch hands the validated subcommand to the package that implements it.
func (a *App) dispatch(ctx context.Context, sub string, rest []string) term.ExitCode {
	switch sub {
	case subApprove:
		return a.Pin.Approve(ctx, rest)
	case "create":
		if i := slices.Index(rest, flagTeamchat); i >= 0 {
			if len(rest) != 1 {
				return a.usageError("'create --teamchat' takes no other argument.")
			}
			return a.V2Wizard.Create(ctx)
		}
		return a.inCheckout(func() term.ExitCode { return a.Create.Run(ctx, rest) })
	case subSettings, subRename:
		return a.v2Team(ctx, sub, rest)
	case "lxc-add":
		if v2, code, done := a.v2Route(rest); done {
			return code
		} else if v2 {
			return a.v2Team(ctx, sub, rest)
		}
		return a.inCheckout(func() term.ExitCode { return a.Lxc.Run(ctx, rest) })
	case "apply":
		if code, handled := a.V2Apply.Run(ctx, rest); handled {
			return code
		}
		return a.Ops.Apply(ctx, rest)
	case "remove":
		if v2, code, done := a.v2Route(rest); done {
			return code
		} else if v2 {
			return a.v2Team(ctx, sub, rest)
		}
		return a.Ops.Remove(ctx, rest)
	case "backup":
		return a.Ops.Backup(ctx, rest)
	case "restore":
		return a.Ops.Restore(ctx, rest)
	case "shutdown", subRestart, subWindDown:
		return a.teamSessions(ctx, sub, rest)
	case "for-checkout":
		return a.Find.Run(ctx, rest)
	case "record-seats":
		return a.Find.RecordSeats(ctx, rest)
	case subChooseTeams, subLaunchSummary, subChooseSeat, subDescribeSeats:
		return a.launchQuestions(ctx, sub, rest)
	case "-l", "--list", subGraph:
		return a.printBoard(ctx, sub)
	default:
		return a.Picker.Run(ctx)
	}
}

// launchQuestions is the commands the launcher asks of a person through: the summary, the team
// chooser, and the seat chooser and describer.
func (a *App) launchQuestions(ctx context.Context, sub string, rest []string) term.ExitCode {
	switch sub {
	case subLaunchSummary:
		return a.Chooser.Summary(ctx, rest)
	case subChooseSeat:
		return a.Choose.Seat(ctx, rest)
	case subDescribeSeats:
		return a.Choose.Describe(ctx, rest)
	}
	return a.Chooser.Run(ctx, rest)
}

// subGraph is `ccy-teams --graph`: the --list pass drawn as a Mermaid flowchart.
const subGraph = "--graph"

// printBoard is the two printouts of the board: the table (--list) or the flowchart (--graph).
func (a *App) printBoard(ctx context.Context, sub string) term.ExitCode {
	if sub == subGraph {
		return a.Board.Graph(ctx)
	}
	return a.Board.List(ctx)
}

// subRestart is `ccy-teams restart`, subWindDown `ccy-teams wind-down`.
const (
	subRestart  = "restart"
	subWindDown = "wind-down"
)

// teamSessions is the three commands that act on every desktop session of a team.
func (a *App) teamSessions(ctx context.Context, sub string, rest []string) term.ExitCode {
	switch sub {
	case subRestart:
		return a.Restart.Run(ctx, rest)
	case subWindDown:
		return a.WindDown.Run(ctx, rest)
	}
	return a.Shutdown.Run(ctx, rest)
}

// subApprove is `ccy-teams approve`, a person's approval of a checkout's mounts or compose files.
const subApprove = "approve"

// subInternal groups the commands only ccy's launcher runs; subSession is hot control.
const (
	subInternal = "internal"
	subSession  = "session"
)

// readRegistry reads every record of the session registry the launcher writes.
func (a *App) readRegistry() (registry.Reading, error) {
	store, err := registry.Locate(a.Getenv)
	if err != nil {
		return registry.Reading{}, err
	}
	return store.ReadAll()
}

// internal dispatches `ccy-teams internal <command>`.
func (a *App) internal(ctx context.Context, rest []string) term.ExitCode {
	if len(rest) > 0 {
		switch rest[0] {
		case "membership-init":
			return a.Membership.Run(ctx, rest[1:])
		case "restart-args":
			return a.Find.RestartArgs(ctx, rest[1:], a.Stdin, a.Payload)
		case "claim-container-name":
			return a.ContainerName.Run(ctx, rest[1:])
		case "go-cache":
			return a.GoCache.Run(ctx, rest[1:])
		case "project-mounts":
			return a.Pin.ProjectMounts(rest[1:])
		case "checkout-pin":
			if len(rest) > 1 && rest[1] == string(checkoutpin.KindCompose) {
				return a.Pin.Compose(ctx, rest[2:])
			}
			if len(rest) > 1 && rest[1] == string(checkoutpin.KindDockerfile) {
				return a.Pin.Dockerfile(ctx, rest[2:])
			}
			if len(rest) > 1 && rest[1] == "compose-files" {
				return a.Pin.ComposeFiles(rest[2:])
			}
		case "session-name":
			return sessionname.Command{
				Server: a.Host.Tmux, Records: a.readRegistry, Roles: a.System.SeatRoles, Stdout: a.Payload, Stderr: a.Stderr,
			}.Run(ctx, rest[1:])
		case verbSeatResume:
			return a.SeatResume.Run(rest[1:])
		case verbLaunchArgs, verbSeatCheck, "seat-take", "bus-disconnected", "cc-run":
			return a.Launch.Run(ctx, rest)
		}
	}
	return a.usageError("'internal' takes a command: internal membership-init [--kind=cc] <session> <checkout> <seats>, " +
		"internal restart-args <session>, internal claim-container-name <project> <suffix> <owner-pid>, " +
		"internal go-cache <project> [z], internal project-mounts, internal checkout-pin compose true|false, internal checkout-pin compose-files <command> <private-dir>, internal checkout-pin dockerfile true|false <dir>, internal session-name <ccy|cc> <project> <seats> <checkout>, " +
		"internal launch-args <session> <checkout> <seats> <Z or empty> -- <mounts...>, " +
		"internal seat-check <list> [--resolved], internal seat-take <list> [--no-prompt], " +
		seatResumeUsage + ", " +
		"internal bus-disconnected <status> <pingbus> <pingbus arguments>, " +
		"or internal cc-run <tmp> <checkout> <session or empty> <cc pid> <seats> <true|false> -- <claude args...>.")
}

// inCheckout runs a flow that needs to be in a checkout, or fails (NeedCheckout has said why).
func (a *App) inCheckout(run func() term.ExitCode) term.ExitCode {
	if err := a.NeedCheckout(); err != nil {
		return term.ExitFailure
	}
	return run()
}

func (a *App) usageError(msg string) term.ExitCode {
	a.Print(a.Stderr, "ccy-teams: "+msg+" See ccy-teams --help.\n")
	return term.ExitUsage
}

// newPin is the approval verbs over h: the question is asked only when stdin and stderr are a
// terminal, so a session or a pipe cannot approve.
func newPin(h *host.Host) checkoutpin.Command {
	pin := checkoutpin.Command{Getenv: h.Getenv, Getwd: os.Getwd, Stdout: h.Payload, Stderr: h.Stderr, Now: time.Now}
	if h.IsTerminal(h.Stdin) && h.IsTerminal(h.Stderr) {
		pin.Confirm = func(ctx context.Context, question string) (bool, error) {
			lines := &ui.Lines{In: h.Stdin, Out: h.Stderr, Prog: "ccy-teams"}
			answer, err := lines.YesNo(ctx, ui.Here("ccy-teams", "approve"), question, false)
			if closeErr := lines.Close(); err == nil {
				err = closeErr
			}
			return answer, err
		}
	}
	return pin
}

// newSystem is `ccy-teams system` over h: the declared v1 teams from the host_vars, the status
// records under the status root, the working directory as the checkout.
func newSystem(h *host.Host) *system.Cmd {
	return &system.Cmd{
		Getenv: h.Getenv, Getwd: os.Getwd, Stdout: h.Payload, Stderr: h.Stderr,
		Declared: func(ctx context.Context) ([]string, error) {
			teams, err := h.Declare.Declared(ctx)
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(teams))
			for _, t := range teams {
				names = append(names, t.Name)
			}
			return names, nil
		},
		Status:   system.StatusUnder(h.TeamchatRoot),
		Sessions: teamchatlaunch.RegistrySessions{Open: h.Registry},
		Life:     teamLife(h),
		Reach:    seat.VersionsReach{Clock: matrix.SystemClock()},
		Timers:   matrix.SystemTimers(),
		Served:   teamServed(h),
	}
}

// teamServed is whether the host_vars declare a team served_by another machine, so a launch
// naming it is a teamchat launch (Plan 00269 S38) and never v1's create wizard.
func teamServed(h *host.Host) func(paths.TeamID) (bool, error) {
	declared := seatadd.HostVarsTeams(h.HostVars)
	return func(team paths.TeamID) (bool, error) {
		entry, err := declared(team)
		return entry.Declared == system.DeclaredServed, err
	}
}

// teamLife is every pool seat chooser's judgement of a team's lifecycle on this machine: its
// status record, else what the host_vars' teamchat_teams declare (register R59).
func teamLife(h *host.Host) func(paths.TeamID) error {
	return lifeOf(h).Check
}

// teamWhere is where a team is served, as seats add chooses its issuer (Plan 00269).
func teamWhere(h *host.Host) func(paths.TeamID) (system.Where, error) {
	return lifeOf(h).Where
}

func lifeOf(h *host.Host) system.Life {
	return system.Life{Status: system.StatusUnder(h.TeamchatRoot), Declared: seatadd.HostVarsTeams(h.HostVars), HostVars: h.HostVars}
}

// newLaunch is the launcher's verbs over h: membership-init for agent-bus, and for teamchat the
// owner's seat store on the real machine (placeissued.OS's clock, credential and reach), ccy's
// session registry as its session records and area B's disconnected verb run in process.
func newLaunch(h *host.Host, membershipInit *membership.Init, sys *system.Cmd) *teamchatlaunch.Verbs {
	return &teamchatlaunch.Verbs{
		Stdout: h.Payload, Stderr: h.Stderr, Getenv: h.Getenv, Getwd: os.Getwd,
		Resolve: func(ctx context.Context, checkout string, teams []string) ([]system.Line, error) {
			in := *sys
			in.Getwd = func() (string, error) { return checkout, nil }
			return in.Lines(ctx, teams)
		},
		Membership: membershipInit.Prepare, Status: system.StatusUnder(h.TeamchatRoot), Life: teamLife(h), Exec: h.Echo.Execer(h.Execer),
		NowMS:  nowMS,
		BootMS: func() (int64, error) { return boottime.ReadMS(boottime.Kernel) },
		Parts:  storeParts(h),
		Taker: func(cfg seat.Config) teamchatlaunch.Taker {
			return teamchatlaunch.StoreTaker{Open: func() (*seat.Store, error) { return seat.Open(cfg) }}
		},
		Holder: func(cfg seat.Config) (teamchatlaunch.Holder, error) {
			store, err := seat.Open(cfg)
			if err != nil {
				return nil, err
			}
			return store, nil
		},
		Forget: func(session string) error {
			store, err := h.Registry()
			if err != nil {
				return err
			}
			return store.RemoveSession(session)
		},
		SyncSeats: func(launcher, checkout, session string) (conversation.Synced, error) {
			return conversation.SyncSession(launcher, checkout, session, conversation.Here(h.Getenv), nowMS())
		},
		SyncHostSeats: func(checkout, dir, session string) (conversation.Synced, error) {
			return conversation.SyncSessionIn(membership.KindCC, checkout, dir, session, conversation.Here(h.Getenv), nowMS())
		},
		HostSeats: func(checkout, dir, list string) (conversation.Seated, error) {
			return conversation.ForSeatsRecordedIn(membership.KindCC, checkout, dir, list, conversation.Here(h.Getenv))
		},
		CC: teamchatlaunch.HostCC, Foreground: execx.OS{},
	}
}

// storeParts is the owner's seat store on the real machine, as the launcher and the sweep use
// it: placeissued.OS's clock, credential and reach, ccy's session registry as its session
// records and area B's disconnected verb run in process.
func storeParts(h *host.Host) seat.Config {
	machine := placeissued.OS("", "", paths.CheckoutKey{})
	return seat.Config{
		Clock: machine.Clock, Credential: machine.Credential, Reach: machine.Reach,
		Sessions: teamchatlaunch.RegistrySessions{Open: h.Registry}, Announcer: teamchatlaunch.Announcer{},
	}
}

// newSweep is `ccy-teams seats` over h: the sweep of every checkout of the owner's seat store,
// and `seats abandon` over the working directory's checkout.
func newSweep(h *host.Host) *seatsweep.Cmd {
	return &seatsweep.Cmd{
		Stdout: h.Payload, Stderr: h.Stderr, Getenv: h.Getenv, Parts: storeParts(h), Open: seatsweep.OpenStore,
		Getwd: os.Getwd, Status: system.StatusUnder(h.TeamchatRoot), Who: seatsweep.CurrentUser,
		Stranded: func(store paths.Store) sweep.Stranded {
			return seatsweep.Judge{
				Store: store, Boot: func() (int64, error) { return boottime.Read(boottime.Kernel) },
				Record: func(n paths.SessionName) (registry.Record, error) {
					reg, err := h.Registry()
					if err != nil {
						return registry.Record{}, fmt.Errorf("open the session registry: %w", err)
					}
					return reg.Get(n.String())
				},
				Refusal: seatsweep.RestoreRefusal(h.Getenv, system.StatusUnder(h.TeamchatRoot)),
			}
		},
	}
}

// nowMS is the wall clock in milliseconds, the production clock of the commands that stamp records.
func nowMS() int64 { return time.Now().UnixMilli() }

// newV2Apply is `ccy-teams apply` over a v2 team: the host_vars' declaration, the team's status
// record, and whether the team is also a declared v1 team.
func newV2Apply(h *host.Host) *v2decl.Apply {
	return &v2decl.Apply{
		Stdout: h.Stdout, Stderr: h.Stderr,
		Declaration: func() (teamdeclare.Declaration, error) { return v2decl.Load(h.HostVars) },
		Status:      system.StatusRecord,
		V1Declared: func(ctx context.Context, team string) (bool, error) {
			teams, err := h.Declare.Declared(ctx)
			if err != nil {
				return false, err
			}
			return slices.ContainsFunc(teams, func(t declare.Team) bool { return t.Name == team }), nil
		},
		Now: time.Now,
	}
}

// The v2 wizards' own subcommands, and the flag that sends create to a teamchat team.
const (
	subSettings  = "settings"
	subRename    = "rename"
	flagTeamchat = "--teamchat"
)

// v2Route is how a one-team remove or lxc-add is routed: v2 when teamchat_teams names the team (a
// v1 team never touches the v2 declaration). A host_vars that cannot be read, or a missing one
// beside a status record of the team, could be hiding a v2 team, so it is a refusal by name, never
// the v1 flow quietly.
func (a *App) v2Route(args []string) (v2 bool, refused term.ExitCode, done bool) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return false, term.ExitOK, false
	}
	team := args[0]
	declared, err := v2decl.Declares(a.HostVars, team)
	switch {
	case err == nil:
		return declared, term.ExitOK, false
	case !errors.Is(err, os.ErrNotExist):
		return false, a.fail("team " + team + " may be a teamchat (v2) team, but the host_vars cannot be read: " + err.Error()), true
	}
	id, idErr := paths.ParseTeamID(team)
	if idErr != nil {
		return false, term.ExitOK, false
	}
	_, found, err := a.V2Apply.Status(id)
	switch {
	case err != nil:
		return false, a.fail("there is no host_vars, and the status record of team " + team + " could not be read to tell whether it is a teamchat (v2) team: " + err.Error()), true
	case found:
		return false, a.fail("team " + team + " has a teamchat status record but there is no host_vars to declare it in, so it is not changed as a v1 team"), true
	}
	return false, term.ExitOK, false
}

func (a *App) fail(msg string) term.ExitCode {
	a.Print(a.Stderr, "ccy-teams: "+msg+"\n")
	return term.ExitFailure
}

// v2Team runs the v2 wizard sub of one team: settings, rename [name], lxc-add or remove.
func (a *App) v2Team(ctx context.Context, sub string, args []string) term.ExitCode {
	switch {
	case sub == subRename && (len(args) == 1 || len(args) == 2) && !strings.HasPrefix(args[0], "-"):
		name := ""
		if len(args) == 2 {
			name = args[1]
		}
		return a.V2Wizard.Rename(ctx, args[0], name)
	case sub == subRename:
		return a.usageError("'rename' takes one team and, optionally, its new display name.")
	case len(args) != 1 || strings.HasPrefix(args[0], "-"):
		return a.usageError("'" + sub + "' takes one team.")
	}
	switch sub {
	case subSettings:
		return a.V2Wizard.Settings(ctx, args[0])
	case "lxc-add":
		return a.V2Wizard.LXCAdd(ctx, args[0])
	}
	return a.V2Wizard.Remove(ctx, args[0])
}

// newV2Wizard is the v2 wizards over the host_vars of h: prompts through the kit, LXC through
// the host's lister, the declaration written through declwrite.
func newV2Wizard(h *host.Host, kit *flow.Kit, locked func(ctx context.Context, purpose string, fn func(context.Context) error) error) *v2wizard.Wizard {
	return &v2wizard.Wizard{
		Writer:  declwrite.Writer{Path: h.HostVars, Hostname: teamdeclare.MachineHostname},
		Prompts: v2wizard.KitPrompts{Kit: kit},
		Lister:  &lxcfreeze.Lister{Sudo: h.Sudo, LookPath: h.LookPath},
		Ready:   h.Sudo.Ready,
		Stderr:  h.Stderr,
		Status:  system.StatusRecord, Now: time.Now, Destructive: h.Gum.Destructive, Locked: locked,
	}
}
