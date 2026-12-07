package teamchatlaunch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/deactivated"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatways"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// AgentBusCommand is the v1 seat command the launcher ran before these verbs, which
// play-agent-bus.yml installs on every desktop.
const AgentBusCommand = "agent-bus"

// restartStatus is the container's exit status for a relaunch the supervisor asked for
// (ccy's CCY_RESTART_EXIT_STATUS, SPEC-n3 RS2).
const restartStatus = "75"

// The v1 membership mount (lib/agent-bus-membership.bash's, now printed from here).
const (
	v1MembershipMount = "/run/ccy/membership"
	v1SeatsRoot       = "/.claude/ccy/pingbus/seats"
)

// Holder is the part of the seat store the launcher's exit uses (seat.Store).
type Holder interface {
	Holdings() ([]seat.Holding, error)
	Release(ctx context.Context, r seat.Release) error
	Announce(ctx context.Context, s seat.Seat, session paths.SessionName) error
	Restarted(ctx context.Context, s seat.Seat, session paths.SessionName) error
	Close() error
}

// Verbs is the launcher's `ccy-teams internal` commands over both systems (LAUNCH-ccy.md):
// launch-args, seat-check, seat-take and bus-disconnected, and host cc's cc-run. For a launch on agent-bus each is what
// the bash did before; for teamchat each is the v2 launch's.
type Verbs struct {
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	Getwd  func() (string, error)
	// Resolve is each team's live system for a checkout (system.Cmd.Lines there).
	Resolve func(ctx context.Context, checkout string, teams []string) ([]system.Line, error)
	// Membership writes a v1 session's membership and is its directory (membership.Init.Prepare).
	Membership func(ctx context.Context, args []string) (string, term.ExitCode)
	Status     func(paths.TeamID) (status.Record, bool, error)
	// Life is every v2 launch's and join's judgement of a team's lifecycle (Launch.Life).
	Life  func(paths.TeamID) error
	NowMS func() int64
	// BootMS is when this boot began, Unix milliseconds (boottime.ReadMS): the ways on tell a
	// session starting up from one held since before a reboot (seatchoice S11).
	BootMS func() (int64, error)
	Exec   execx.Execer
	// Parts is the seat store's clock, credential, session records, announcer and reach; the
	// verbs fill in where the store is and whose checkout it allocates.
	Parts seat.Config
	// Taker takes a v2 launch's seats from the store of cfg.
	Taker func(cfg seat.Config) Taker
	// Holder opens the store of cfg for the exit.
	Holder func(cfg seat.Config) (Holder, error)
	// Forget removes a session's record (seam 54), before its seats are released.
	Forget func(session string) error
	// SyncSeats carries the conversation a session of launcher ended in into its seats' records
	// (conversation.SyncSession, issues 417 and 448), before its own state goes: a ccy session's
	// end. Host cc's end names the directory it ran in, through SyncHostSeats.
	SyncSeats func(launcher, checkout, session string) (conversation.Synced, error)
	// SyncHostSeats is SyncSeats for a host cc session run in dir (conversation.SyncSessionIn,
	// issue 444).
	SyncHostSeats func(checkout, dir, session string) (conversation.Synced, error)
	// HostSeats is the conversation a host cc launch run in dir resumes for the seats of list
	// (conversation.ForSeatsIn, issue 444).
	HostSeats func(checkout, dir, list string) (conversation.Seated, error)
	// RecordSeats gives host cc's session record the seats its launch took (registry SetCCTeams;
	// issue lts-agentic-ccy#117): cc writes the record before its chooser picks, so a bare --teams
	// would otherwise stay in it and the next boot could not restore the session.
	RecordSeats func(session, seats string) error
	// CC is what host cc's launch reads and starts (cc-run); Foreground runs its teamchat
	// session as a child.
	CC         CC
	Foreground execx.Foregrounder
	// Hostname is the machine's hostname (os.Hostname), from which a host seat's hooks daemon
	// hostname is made (daemonHostEnv).
	Hostname func() (string, error)
}

// errUsage is a call the launcher never makes: the reason is said, exit 64.
var errUsage = errors.New("usage")

const verbsUsage = "internal launch-args <session> <checkout> <seats> <Z or empty> -- <mounts...>, " +
	"internal seat-check <list> [--resolved], internal seat-take <list> [--no-prompt], " +
	"internal bus-disconnected <status> <pingbus> seat disconnected --root <dir> --session <name> --since <ms>, or " + ccRunUsage

// Run dispatches one of the five verbs.
func (v *Verbs) Run(ctx context.Context, args []string) term.ExitCode {
	if len(args) == 0 {
		return v.fail("internal", fmt.Errorf("%w: takes %s", errUsage, verbsUsage))
	}
	verb, rest := args[0], args[1:]
	var err error
	switch verb {
	case "launch-args":
		err = v.launchArgs(ctx, rest)
	case "seat-check", "seat-take":
		err = v.seat(ctx, verb, rest)
	case "bus-disconnected":
		err = v.busDisconnected(ctx, rest)
	case "cc-run":
		var code term.ExitCode
		if code, err = v.ccRun(ctx, rest); err == nil {
			return code
		}
	default:
		err = fmt.Errorf("%w: %q is not one of %s", errUsage, verb, verbsUsage)
	}
	if err != nil {
		return v.fail(verb, err)
	}
	return term.ExitOK
}

// fail says err, then the ways on it carries, and is its exit code.
func (v *Verbs) fail(verb string, err error) term.ExitCode {
	if _, werr := fmt.Fprintf(v.Stderr, "ccy-teams: internal %s: %v.\n", verb, err); werr != nil {
		return term.ExitFailure
	}
	if w, ok := errors.AsType[*waysError](err); ok {
		if _, werr := io.WriteString(v.Stderr, strings.Join(w.lines, "\n")+"\n"); werr != nil {
			return term.ExitFailure
		}
	}
	return codeOf(err)
}

// waysError is a refusal of a seat with the lines that name the checkout's seats of each team,
// which are held, and the command for each way on (issue 423).
type waysError struct {
	err   error
	lines []string
}

func (e *waysError) Error() string { return e.err.Error() }
func (e *waysError) Unwrap() error { return e.err }

// withWays is err with the ways on for each team of list in checkout, for a launch of kind, when
// err is a seat held or a seat not named; any other err is returned as it is. Holders that cannot
// be read are said in place of the ways, and never change the refusal.
func (v *Verbs) withWays(err error, checkout, list, kind string) error {
	if !errors.Is(err, seat.ErrHeld) && !errors.Is(err, ErrSeat) {
		return err
	}
	teams, ok := teamsOf(list)
	if !ok {
		return err
	}
	bootMS, berr := v.BootMS()
	var lines []string
	for _, team := range teams {
		pool, perr := v.poolState(checkout, team, kind)
		if perr == nil {
			perr = berr
		}
		if perr != nil {
			lines = append(lines, "  The seats could not be read, so no way on is named: "+perr.Error()+".")
			continue
		}
		lines = append(lines, seatways.WaysOn(kind, team, term.AbbrevHome(checkout, v.Getenv("HOME")), pool, v.NowMS(), bootMS)...)
	}
	return &waysError{err: err, lines: lines}
}

// poolState is checkout's pool seats of kind of team with their holders, judged by the store's
// session records (Parts.Sessions).
func (v *Verbs) poolState(checkout, team, kind string) ([]seatchoice.Seat, error) {
	if v.Parts.Sessions == nil {
		return nil, errors.New("no session records are wired")
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return nil, err
	}
	store, key, _, err := system.Here(v.Getenv, func() (string, error) { return checkout, nil })
	if err != nil {
		return nil, err
	}
	return system.PoolState(store, key, id, v.Parts.Sessions, kind)
}

// codeOf is the launcher's exit code for a refusal: 64 a list or call it cannot use, 75 a seat
// held or the store busy, 78 what stops the seats being had here, 1 anything else.
func codeOf(err error) term.ExitCode {
	switch {
	case errors.Is(err, errUsage), errors.Is(err, system.ErrRefused), errors.Is(err, ErrSeat):
		return term.ExitUsage
	case errors.Is(err, seat.ErrHeld), errors.Is(err, seat.ErrBusy):
		return term.ExitBusy
	case errors.Is(err, deactivated.ErrV1),
		errors.Is(err, system.ErrUndecided), errors.Is(err, system.ErrTeamGone), errors.Is(err, ErrMount), errors.Is(err, ErrHostKit), errors.Is(err, ErrNoSession), errors.Is(err, seat.ErrNoRecord), errors.Is(err, seat.ErrReturn),
		errors.Is(err, seat.ErrRetired), errors.Is(err, seat.ErrIncomplete), errors.Is(err, seat.ErrLeftover),
		execx.IsNotInstalled(err):
		return term.ExitConfig
	}
	return term.ExitFailure
}

// teamsOf is the team of each item of a --teams list (spaces dropped, as agent-bus drops them),
// and false when the list is empty or an item is not one a team could be (badList says so).
func teamsOf(list string) ([]string, bool) {
	if list == "" {
		return nil, false
	}
	var teams []string
	for item := range strings.SplitSeq(list, ",") {
		item = strings.Join(strings.Fields(item), "")
		_, team, found := strings.Cut(item, "@")
		if !found {
			team = item
		}
		if _, err := paths.ParseTeamID(team); err != nil {
			return nil, false
		}
		teams = append(teams, team)
	}
	return teams, true
}

// badList is the refusal of a --teams list that is not one (64).
func badList(list string) error {
	return fmt.Errorf("%w: the --teams list %q is not a list of team names separated by commas (ccy --teams <team>)", errUsage, list)
}

// v1Refused is the refusal of a launch on agent-bus (Plan 00282, the deactivation): a list no
// teamchat team of this checkout answers, or no list at all, which on agent-bus was a session
// carrying the v1 kit idle.
func v1Refused(list string) error {
	if list == "" {
		return deactivated.Refusal("a session on no team carries no agent-bus kit (cc --bus, and ccy launches from an older launcher, asked for one)")
	}
	return deactivated.Refusal("--teams " + list + " names no teamchat (v2) team of this checkout, so it would launch on agent-bus")
}

// systemOf is the one system of a list's teams in checkout: agent-bus for no list, the system
// Resolve decides for a list (which refuses a list on both), and a refusal of a malformed list.
func (v *Verbs) systemOf(ctx context.Context, checkout, list string) (string, error) {
	teams, ok := teamsOf(list)
	switch {
	case !ok && list == "":
		return system.AgentBus, nil
	case !ok:
		return "", badList(list)
	}
	lines, err := v.Resolve(ctx, checkout, teams)
	if err != nil {
		return "", err
	}
	for _, l := range lines {
		if l.System == system.Teamchat {
			return system.Teamchat, nil
		}
	}
	return system.AgentBus, nil
}

// launchArgs is `internal launch-args <session> <checkout> <seats> <Z or empty> -- <mounts...>`:
// the root the exit is given, then each argument podman run is given for the bus, one a line.
func (v *Verbs) launchArgs(ctx context.Context, args []string) error {
	if len(args) < 5 || args[4] != "--" || (args[3] != "" && args[3] != "Z") {
		return fmt.Errorf("%w: takes <session> <checkout> <seats> <Z or empty> -- <mounts...>", errUsage)
	}
	session, checkout, list, relabel, mounts := args[0], args[1], args[2], args[3] == "Z", args[5:]
	sys, err := v.systemOf(ctx, checkout, list)
	if err != nil {
		return err
	}
	if sys == system.AgentBus {
		return v1Refused(list)
	}
	name, err := paths.ParseSessionName(session)
	if err != nil {
		return fmt.Errorf("%w: the session %q: %w", errUsage, session, err)
	}
	store, key, state, err := system.Here(v.Getenv, func() (string, error) { return checkout, nil })
	if err != nil {
		return err
	}
	launch := &Launch{Store: store, Checkout: key, Kind: seatchoice.KindPodman, Taker: v.Taker(v.config(state, key)), Status: v.Status, Life: v.Life, NowMS: v.NowMS}
	taken, err := launch.Take(ctx, name, list, mounts, relabel)
	if err != nil {
		return v.withWays(err, checkout, list, seatchoice.KindPodman)
	}
	if err := v.retireV1(membership.KindCcy, session); err != nil {
		return err
	}
	if taken.Model.Model != "" {
		if err := v.note(taken.Model.Note()); err != nil {
			return err
		}
	}
	return v.print(append([]string{store.Control(name)}, taken.Args...)...)
}

// launchArgsV1 is launch-args on agent-bus: the membership mount. Dormant since the v1
// deactivation (no verb reaches it; launchArgs refuses), kept with its test until v1's code is
// deleted (Plan 00282 Phase 3).
func (v *Verbs) launchArgsV1(ctx context.Context, session, checkout, list string, relabel bool) (term.ExitCode, error) {
	dir, code := v.Membership(ctx, []string{session, checkout, list})
	if code != term.ExitOK {
		return code, nil
	}
	z := ""
	if relabel {
		z = ",Z"
	}
	return term.ExitOK, v.print(checkout+v1SeatsRoot, "-v", dir+":"+v1MembershipMount+":ro"+z, "-e", "PINGBUS_MEMBERSHIP="+v1MembershipMount)
}

// retireV1 removes the v1 membership directory an earlier launch of the session's name left
// (register R65: every no-team launch writes one), once a teamchat launch has taken its seats: the
// host's lookup reads a session by what is on disk, so a leftover one would make this teamchat
// session read as an agent-bus one.
func (v *Verbs) retireV1(kind, session string) error {
	runtime := v.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return fmt.Errorf("XDG_RUNTIME_DIR %q is not an absolute path, so the agent-bus membership an earlier launch of %s may have left cannot be removed", runtime, session)
	}
	dir := membership.DirOf(runtime, kind, session)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("the agent-bus membership %s, left by an earlier launch of %s, could not be removed, and the host would read this teamchat session as an agent-bus one: %w", dir, session, err)
	}
	return nil
}

// note is one line to the person, on stderr (stdout is the launcher's payload).
func (v *Verbs) note(line string) error {
	if _, err := io.WriteString(v.Stderr, line+"\n"); err != nil {
		return fmt.Errorf("could not write to stderr: %w", err)
	}
	return nil
}

// config is the seat store of the state home for checkout key.
func (v *Verbs) config(state string, key paths.CheckoutKey) seat.Config {
	cfg := v.Parts
	cfg.StateHome, cfg.RuntimeDir, cfg.Checkout = state, v.Getenv("XDG_RUNTIME_DIR"), key
	return cfg
}

func (v *Verbs) print(lines ...string) error {
	_, err := io.WriteString(v.Stdout, strings.Join(lines, "\n")+"\n")
	return err
}

// seat is `internal seat-check <list> [--resolved]` and `internal seat-take <list> [--no-prompt]`
// for a v2 list: check prints the canonical list and take does nothing, since launch-args took the
// seats. A list on agent-bus is refused.
func (v *Verbs) seat(ctx context.Context, verb string, args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return fmt.Errorf("%w: takes <list> and at most one option", errUsage)
	}
	if strings.TrimSpace(args[0]) == "" {
		return badList(args[0])
	}
	wd, err := v.Getwd()
	if err != nil {
		return fmt.Errorf("the working directory: %w", err)
	}
	sys, err := v.systemOf(ctx, wd, args[0])
	if err != nil {
		return err
	}
	if sys == system.AgentBus {
		return v1Refused(args[0])
	}
	if verb == "seat-take" {
		return nil
	}
	seats, err := membership.ParseSeats(strings.Join(strings.Fields(args[0]), ""))
	if err != nil {
		return v.withWays(fmt.Errorf("%w: a teamchat team named alone has its seat chosen by the launch at a terminal, and none chose one here (%w)", ErrSeat, err), wd, args[0], seatchoice.KindPodman)
	}
	items := make([]string, 0, len(seats))
	for _, s := range seats {
		items = append(items, s.Seat+"@"+s.Team)
	}
	return v.print(strings.Join(items, ","))
}

// seatV1 is seat-check and seat-take on agent-bus: agent-bus's own `seat check` or `seat take`.
// Dormant since the v1 deactivation, as launchArgsV1 is.
func (v *Verbs) seatV1(verb string, args []string) error {
	ran := v.Exec.Exec(execx.Cmd{Name: AgentBusCommand, Args: append([]string{"seat", strings.TrimPrefix(verb, "seat-")}, args...)})
	if execx.IsNotInstalled(ran) {
		return fmt.Errorf("%w; an agent-bus (v1) team needs it: install it with play-agent-bus.yml, or launch on teamchat teams only", ran)
	}
	return ran
}

// busDisconnected is `internal bus-disconnected <status> <pingbus> seat disconnected --root <dir>
// --session <name> --since <ms>`, the launcher's exit (seams 54, 27). A v1 root runs pingbus with
// those arguments, as before. A v2 session's root is its control directory; then status, the
// container's exit status (empty while it still ran: the launcher left on a signal), decides:
// 75, a relaunch, records each seat's ended run (SPEC-n3 RS3) and keeps it; another status ends
// the session, its record removed before its seats are released; none announces each seat and
// keeps it, as for a crash.
func (v *Verbs) busDisconnected(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("%w: takes <status> <pingbus> and pingbus's arguments", errUsage)
	}
	exitStatus, pingbus, rest := args[0], args[1], args[2:]
	root, session, err := rootAndSession(rest)
	if err != nil {
		return err
	}
	wd, err := v.Getwd()
	if err != nil {
		return fmt.Errorf("the working directory: %w", err)
	}
	store, key, state, err := system.Here(v.Getenv, func() (string, error) { return wd, nil })
	if err != nil {
		return err
	}
	synced := v.syncSeats(membership.KindCcy, wd, session)
	if filepath.Clean(root) != store.Control(session) {
		return errors.Join(synced, v.Exec.Exec(execx.Cmd{Name: pingbus, Args: rest}))
	}
	holder, err := v.Holder(v.config(state, key))
	if err != nil {
		return errors.Join(synced, err)
	}
	return errors.Join(synced, v.end(ctx, holder, session, exitStatus), holder.Close())
}

// syncSeats is the exit's first step (issue 417, register R4): the conversation the session ended
// in goes into its seats' records while its own state still names them, so ending it, which
// removes that state, loses nothing a later plain launch or restore needs. Nothing to carry (no
// seat, no conversation, none with a transcript) is said; a record that cannot be written is an
// error, and the session is still ended. launcher is the session's (ccy, or cc for host cc's end).
func (v *Verbs) syncSeats(launcher, checkout string, session paths.SessionName) error {
	got, err := v.SyncSeats(launcher, checkout, session.String())
	switch {
	case err != nil:
		return fmt.Errorf("the seats' conversation records of session %s: %w", session, err)
	case got.Nothing != "":
		_, werr := fmt.Fprintf(v.Stderr, "ccy-teams: the seats' conversation records of session %s are left as they were: %s.\n", session, got.Nothing)
		return werr
	}
	_, err = fmt.Fprintf(v.Stderr, "ccy-teams: the seats %s resume conversation %s on their next launch: %s\n", got.List, got.ID, membership.Launch(launcher, got.List))
	return err
}

// rootAndSession reads --root and --session from pingbus's arguments.
func rootAndSession(args []string) (string, paths.SessionName, error) {
	var root, session string
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--root":
			root = args[i+1]
		case "--session":
			session = args[i+1]
		}
	}
	if root == "" || session == "" {
		return "", paths.SessionName{}, fmt.Errorf("%w: pingbus's arguments name no --root and --session", errUsage)
	}
	name, err := paths.ParseSessionName(session)
	if err != nil {
		return "", paths.SessionName{}, fmt.Errorf("%w: the session %q: %w", errUsage, session, err)
	}
	return root, name, nil
}

// end acts on every complete holding of the session; each failure is said, and the others go on.
func (v *Verbs) end(ctx context.Context, holder Holder, session paths.SessionName, exitStatus string) error {
	holdings, err := holder.Holdings()
	if err != nil {
		return fmt.Errorf("the seats of session %s: %w", session, err)
	}
	_, numeric := strconv.Atoi(exitStatus)
	over := numeric == nil && exitStatus != restartStatus
	if over {
		if err := v.Forget(session.String()); err != nil {
			return fmt.Errorf("remove the record of session %s, so its seats are kept: %w", session, err)
		}
	}
	var errs []error
	for _, h := range seat.HeldBy(holdings, session) {
		var err error
		switch {
		case over:
			err = holder.Release(ctx, seat.Release{Seat: h.Seat, Session: session})
		case exitStatus == restartStatus:
			err = holder.Restarted(ctx, h.Seat, session)
		default:
			err = holder.Announce(ctx, h.Seat, session)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("seat %s of team %s: %w", h.Seat.Name, h.Seat.Team, err))
		}
	}
	for _, err := range errs {
		if _, werr := fmt.Fprintf(v.Stderr, "ccy-teams: internal bus-disconnected: %v.\n", err); werr != nil {
			return werr
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d seat(s) of session %s were not settled (each reason is above); the seat sweep tries again", len(errs), session)
	}
	return nil
}
