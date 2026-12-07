// Package shutdown is `ccy-teams shutdown <team>` and the team row's "Close every session of
// <team> (compact, then exit)" (Plan 00201 SPEC-shutdown.md). Every live ccy or cc session that a session record
// names for a seat of the team is closed through sessclose: /compact then /exit typed into its
// tmux pane (only /exit with --no-compact), stopped only when it has not ended in time, and left
// running, named as failed, when its compaction does not complete; each seat it held is then
// read again until it is free.
// An LXC member whose container runs is closed the same way in its session there, through
// `sudo lxc-attach` as its user (Plan 00257 SPEC-team-close.md TC1-TC14): its compaction's end is
// read from its pane, and it is never killed, nor its container or unit stopped; one that does
// not end is left running and named as failed. One with no session in its container has nothing
// to shut down. Members this host cannot reach (a session on another machine, a held seat no
// record names, a container lxc-attach cannot reach) are listed as not shut down, never acted on.
// An LXC member whose container is stopped, or that the last apply held back for it, is offline:
// named, with nothing to shut down, and never a failure.
//
// It is local only: it acts through tmux (in a container through lxc-attach), the session
// registry and `agent-bus seat list` as the user. Nothing goes on the bus, and nothing from the
// bus can start it.
package shutdown

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lxcfreeze"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcrecord"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Waits are the shutdown's own pause and bound, the seats' (SPEC-shutdown.md SD14); closing a
// session has its own, sessclose.Waits.
type Waits struct {
	// Poll is how often the seats are read again.
	Poll time.Duration
	// Release bounds the wait for a seat to be free once its session has ended.
	Release time.Duration
}

// DefaultWaits are the production waits.
var DefaultWaits = Waits{Poll: time.Second, Release: 30 * time.Second}

// Why a member is out of reach, in the words the preview and the result use.
const (
	whyHeld = "held by a session ccy-teams cannot name (a cc session started with --teams <team> alone, " +
		"or one outside ccy's tmux); attach it (ccy-sessions) and type /exit"
	whyElsewhere = "not a session on this host's ccy tmux (another machine, or a checkout ccy-teams " +
		"does not know); end it where it runs"
	whyNoSession = "no session running"
	wordParked   = "parked"
	kindLxc      = board.Kind("lxc")
)

// Shutdown is the flow. Every dependency is a field so a test stands in for each.
type Shutdown struct {
	Kit     *flow.Kit
	Collect func(context.Context) (*board.Snapshot, error)
	// Closer closes each session (SD10-SD13).
	Closer sessclose.Closing
	Bus    *agentbus.Client
	// Lxc says which containers run; Sudo is made ready for it; AppliedDir holds the play's LXC
	// member record.
	Lxc        Containers
	Sudo       *sudo.Sudo
	AppliedDir string
	// TeamchatRoot is the root a v2 team's LXC record is read under ("" on a host).
	TeamchatRoot string
	// SeatStore is the owner's teamchat seat store, whose holdings name the session holding each
	// v2 host seat.
	SeatStore func() (paths.Store, error)
	// Keeper is what a session's seat lock of a team says of its keeper (seat.KeeperOf).
	Keeper func(paths.Store, paths.SessionName, paths.TeamID) (seat.Keeper, error)

	Term   *term.Term
	Out    *term.Printer
	Stderr io.Writer
	// Payload is where --help prints.
	Payload    io.Writer
	Stdin      io.Reader
	IsTerminal func(any) bool
	Home       string

	Now   func() time.Time
	Sleep func(time.Duration)
	Waits Waits
}

// New is the Shutdown of a host, reading the machine through the table's collector.
func New(h *host.Host, kit *flow.Kit, b *board.Collector) *Shutdown {
	return &Shutdown{
		Kit: kit, Collect: b.Collect, Closer: sessclose.New(h.Tmux, h.Registry, h.Getenv), Bus: h.Bus,
		Lxc: &lxcfreeze.Lister{Sudo: h.Sudo, LookPath: h.LookPath}, Sudo: h.Sudo, AppliedDir: h.AppliedDir,
		TeamchatRoot: h.TeamchatRoot, Keeper: seat.KeeperOf,
		SeatStore: func() (paths.Store, error) {
			state, err := paths.StateHome(h.Getenv("HOME"), h.Getenv("XDG_STATE_HOME"))
			if err != nil {
				return paths.Store{}, err
			}
			return paths.SeatStore(state)
		},
		Term: h.Term, Out: h.Out, Stderr: h.Stderr, Payload: h.Payload, Stdin: h.Stdin, IsTerminal: h.IsTerminal, Home: h.Home,
		Now: time.Now, Sleep: time.Sleep, Waits: DefaultWaits,
	}
}

const helpText = `Usage: ccy-teams shutdown <team> [--yes] [--no-compact] [--retire]

Closes every ccy session of the team as a person would: /compact is typed into it, as if
typed, and once its transcript records the compaction, /exit; then it waits for each to
end. Compacting at close, while the session's prompt cache is warm, is cheap, and the next
resume starts from the small summary instead of the whole conversation. A session with
nothing to compact since its last compaction is sent /exit alone; so is every session with
--no-compact. A compaction that does not complete within 600 s fails that session: /exit
is not typed and it is left running, named. A session that has not ended within 60 s of
/exit is stopped (its tmux session killed), and its seat is released. Each session's
record is kept, with its conversation, however it ended, so ccy-sessions restore resumes
it; with --retire it is removed instead, as ccy-sessions' End removes it. The homeserver
keeps running. Without --yes it asks first. An LXC member whose container runs is closed
the same way in its session there, through sudo lxc-attach, and is never stopped: one
that does not end is left running and named, and its container and unit are untouched.
An LXC member whose container is stopped is offline, and a seat whose session has ended
(or a container with no session in it) has no session: each is named, with nothing to
shut down.

A v2 (teamchat) team is shut down the same way: each LXC seat of its LXC record whose
container runs is closed in its session on the seat's own tmux server (tmux -S), and each
ccy session on this host that holds a seat of the team (its holding record in the owner's
seat store names the session, and its seat lock of the team is held: its run is live) is
closed as above; its seat lock is checked again once the question is answered, just before
its close begins (/compact, then /exit, or /exit alone with --no-compact), and one no
longer held is not typed into (not reachable: changed while confirming). A v2 member whose
seat nothing holds is named: with nothing to shut down when its seat is in this host's seat
store, else as not reachable from here. A seat whose holder's seat lock is free, when no
live ccy session has the holder's name, has no session; the seat stays held in the seat
store until the seat sweep releases it. A holder whose seat lock is not there yet (a session
still starting), cannot be probed, or is free while a live ccy session has its name, a seat
held by a live session outside ccy's tmux, a seat whose holding record cannot be read, a
seat store pool entry that is not a checkout's pool, and an LXC member no entry of the
team's LXC record names are not reachable from here.

Exit codes:
  0   every session exited cleanly or stopped, or nothing was shut down on request
      (offline members and seats with no session included)
  1   a session failed (its compaction among them, or an LXC session that did not end),
      or a member is not reachable from here (another machine, a container lxc-attach
      cannot reach)
  64  usage error
`

// noCompactFlag sends /exit alone; retireFlag removes each session's record once it has ended.
const (
	noCompactFlag = "--no-compact"
	retireFlag    = "--retire"
)

// closing is how the sessions are closed: without compacting, and retired (their records
// removed) or kept for the restore.
type closing struct{ noCompact, retire bool }

// Run is `ccy-teams shutdown <team> [--yes] [--no-compact] [--retire]` (SD1).
func (s *Shutdown) Run(ctx context.Context, args []string) term.ExitCode {
	team, yes, how := "", false, closing{}
	for _, a := range args {
		switch {
		case a == "-h" || a == "--help":
			s.Out.Print(s.Payload, helpText)
			return term.ExitOK
		case a == "--yes":
			yes = true
		case a == noCompactFlag:
			how.noCompact = true
		case a == retireFlag:
			how.retire = true
		case strings.HasPrefix(a, "-"):
			return s.usageError("unknown shutdown option '" + a + "'.")
		case team == "":
			team = a
		default:
			return s.usageError("unexpected argument '" + a + "'.")
		}
	}
	if team == "" {
		return s.usageError("'shutdown' needs a team.")
	}
	return s.forTeam(ctx, team, yes, how)
}

// Offer is the team row's menu line (SD2): the same flow with the picker's yes/no, then back to
// the list once what it said has been read.
func (s *Shutdown) Offer(ctx context.Context, team string) (flow.Result, error) {
	if err := s.Kit.InPicker("ccy-teams shutdown "+team, s.forTeam(ctx, team, false, closing{})); err != nil {
		return flow.Done, err
	}
	s.Kit.BackToList(ctx)
	return flow.Done, nil
}

// forTeam reads the machine, shows what will be shut down, asks, and shuts it down.
func (s *Shutdown) forTeam(ctx context.Context, team string, yes bool, how closing) term.ExitCode {
	snap, err := s.Collect(ctx)
	if err != nil {
		return term.ExitFailure
	}
	var p plan
	switch {
	case slices.Contains(snap.Teams, team):
		p = planFor(snap, team)
		s.resolveLxc(ctx, team, &p)
	case snap.IsV2(team):
		p = s.planV2(ctx, snap, team)
	default:
		s.Term.PrintError("there is no team " + team + " on this machine; ccy-teams --list shows the teams.")
		return term.ExitFailure
	}
	if len(p.jobs) == 0 && len(p.unreached) == 0 && len(p.offline) == 0 && len(p.idle) == 0 {
		s.tell("Team " + team + " has no running session.")
		return term.ExitOK
	}
	s.preview(team, p, how)
	if len(p.jobs) == 0 {
		return s.report(team, p)
	}
	if code, proceed := s.confirm(ctx, team, len(p.jobs), yes); !proceed {
		return code
	}
	s.recheck(&p)
	if len(p.jobs) == 0 {
		return s.report(team, p)
	}
	s.stopAll(ctx, p.jobs, how)
	s.checkSeats(ctx, p.jobs)
	return s.report(team, p)
}

// confirm is the question, default No (SD8), or --yes; with no terminal only --yes (SD9).
func (s *Shutdown) confirm(ctx context.Context, team string, n int, yes bool) (term.ExitCode, bool) {
	if yes {
		return term.ExitOK, true
	}
	if !s.IsTerminal(s.Stdin) || !s.IsTerminal(s.Term.Err) {
		return s.usageError("shutting sessions down ends them: confirm it with --yes when there is no terminal."), false
	}
	sure, err := s.Kit.Confirm(ctx, flow.Here(team, "Close").About("team "+team+" · "+sessions(n)+" running"), "Close "+sessions(n)+" of "+team+"?", "close "+sessions(n), false)
	if err != nil {
		if code, ok := flow.ExitCodeOf(err); ok {
			return code, false
		}
		return term.ExitFailure, false
	}
	if !sure {
		s.tell("Nothing was shut down.")
		return term.ExitOK, false
	}
	return term.ExitOK, true
}

// seatRef is one seat a session holds.
type seatRef struct{ dir, seat, team string }

func (r seatRef) String() string { return r.seat + "@" + r.team }

// unreached is a member that cannot be shut down from here, and why.
type unreached struct{ member, why string }

// plan is what a shutdown acts on, what it cannot reach, what is offline and the seats with
// no session; lxc is the LXC member rows still to be resolved (resolveLxc).
type plan struct {
	jobs      []*job
	unreached []unreached
	offline   []unreached
	idle      []unreached
	lxc       []board.Row
}

// planFor is the team's live sessions, one job each, and its members out of reach (SD4, SD5).
func planFor(snap *board.Snapshot, team string) plan {
	var p plan
	for _, row := range snap.Rows {
		if row.Team != team {
			continue
		}
		switch {
		case row.Kind == board.KindTeam, row.Kind == board.KindHuman, row.State == wordParked:
		case row.Kind.IsSession() && row.Dir != "-":
			p.addSeat(snap, team, row)
		case row.Kind == kindLxc && row.State == lxcrecord.StatusDeferred:
			p.offline = append(p.offline, unreached{row.Member, whyLxcDeferred})
		case row.Kind == kindLxc:
			p.lxc = append(p.lxc, row)
		default:
			p.unreached = append(p.unreached, unreached{row.Handle, whyElsewhere})
		}
	}
	if why := snap.MembersUnknown[team]; why != "" {
		p.unreached = append(p.unreached, unreached{
			"the members of " + team,
			"the team's members could not be read (" + why + "), so members outside this host's checkouts are not listed",
		})
	}
	return p
}

// addSeat makes a job of the live session holding a seat row, once per session; a held seat no
// live session names is out of reach, and a free one no live session names has no session: it is
// named, and nothing to shut down (Plan 00201 Task 2.29).
func (p *plan) addSeat(snap *board.Snapshot, team string, row board.Row) {
	attached, live := snap.Live[row.Record]
	switch {
	case row.Record != "" && live:
		if slices.ContainsFunc(p.jobs, func(j *job) bool { return j.name == row.Record }) {
			return
		}
		p.jobs = append(p.jobs, &job{
			name: row.Record, dir: row.Dir, seat: row.Member, handle: row.Handle, attached: attached,
			seats: seatsOf(snap, row.Record, team),
		})
	case row.Held:
		p.unreached = append(p.unreached, unreached{row.Member + "@" + team + " (" + row.Handle + ")", whyHeld})
	default:
		p.idle = append(p.idle, unreached{row.Member + "@" + team + " (" + row.Handle + ")", whyNoSession})
	}
}

// seatsOf is every seat the session names (discover): the team's first, then the others by team.
func seatsOf(snap *board.Snapshot, name, team string) []seatRef {
	keys := snap.Seats.SeatsOf(name)
	refs := make([]seatRef, 0, len(keys))
	for _, k := range keys {
		refs = append(refs, seatRef{dir: k.Dir, seat: k.Seat, team: k.Team})
	}
	slices.SortFunc(refs, func(a, b seatRef) int {
		if (a.team == team) != (b.team == team) {
			if a.team == team {
				return -1
			}
			return 1
		}
		return strings.Compare(a.team+"@"+a.seat, b.team+"@"+b.seat)
	})
	return refs
}

// preview says what will be shut down and what cannot be (SD6).
func (s *Shutdown) preview(team string, p plan, how closing) {
	if len(p.jobs) > 0 {
		s.tell("Team " + team + ": " + sessions(len(p.jobs)) + " to shut down.")
	} else {
		s.tell("Team " + team + " has no running session.")
	}
	for _, j := range p.jobs {
		line := "  " + j.name + "   seat " + j.seat + " (" + j.handle + ") in " + term.AbbrevHome(j.dir, s.Home)
		if j.where != "" {
			line = "  " + j.name + "   " + j.where
		}
		if j.attached > 0 {
			line += ", open on a terminal"
		}
		var others []string
		for _, r := range j.seats {
			if r.team != team {
				others = append(others, r.team+" (seat "+r.seat+")")
			}
		}
		if len(others) > 0 {
			line += ", also on " + strings.Join(others, ", ")
		}
		s.tell(line)
	}
	s.listed("Not reachable from here, so not shut down:", p.unreached)
	s.listed("Offline, nothing to shut down:", p.offline)
	s.listed("No session running, nothing to shut down:", p.idle)
	if len(p.jobs) == 0 {
		return
	}
	w := s.Closer.Limits()
	first := "Each session is compacted (/compact, as if typed) and then sent /exit; one whose compaction has not " +
		"completed within " + sessclose.Seconds(w.Compact) + " is left running and named. "
	if how.noCompact {
		first = "Each session is sent /exit, as if typed, without compacting. "
	}
	inGuest := slices.ContainsFunc(p.jobs, func(j *job) bool { return j.guest != nil })
	where := sessclose.OnHost
	switch {
	case inGuest && slices.ContainsFunc(p.jobs, func(j *job) bool { return j.guest == nil }):
		where = sessclose.OnHostOrInContainer
	case inGuest:
		where = sessclose.InContainer
	}
	first += sessclose.TurnWait(w, where) + " "
	guests := ""
	if inGuest {
		guests = " A session in an LXC container is never stopped, nor its container or unit: one that does not end " +
			"is left running and named."
	}
	s.tell(first + "One that has not ended within " + sessclose.Seconds(w.Exit) +
		" of /exit is stopped (its tmux session killed)." + guests + " The homeserver keeps running.")
	if how.retire {
		s.tell("Each session's record is removed once it has ended (retired), as End removes it.")
		return
	}
	s.tell("Each session's record is kept, with its conversation, so ccy-sessions restore resumes it.")
}

// listed is a heading and one line per member under it, when there is any.
func (s *Shutdown) listed(heading string, members []unreached) {
	if len(members) == 0 {
		return
	}
	s.tell(heading)
	for _, u := range members {
		s.tell("  " + u.member + "   " + u.why)
	}
}

// report is one line per session and per member out of reach, then the count, and the exit
// code: success only when every session ended, every seat is free and nothing was out of reach
// (SD15, SD16).
func (s *Shutdown) report(team string, p plan) term.ExitCode {
	var exitedN, stoppedN, failedN int
	for _, j := range p.jobs {
		line := j.name + ": "
		switch j.result {
		case sessclose.Exited:
			exitedN++
			line += "exited cleanly"
			if j.note != "" {
				line += "; " + j.note
			}
		case sessclose.Stopped:
			stoppedN++
			line += "stopped: " + j.note
		case sessclose.Pending, sessclose.Failed, sessclose.Compacted, sessclose.Unfinished, sessclose.Skipped:
			failedN++
			line += "failed: " + j.note
		}
		if j.released && len(j.seats) > 0 {
			line += "; " + seatWords(j.seats) + " released"
		}
		s.tell(line)
	}
	for _, u := range p.unreached {
		s.tell(u.member + ": not shut down: " + u.why)
	}
	for _, u := range p.offline {
		s.tell(u.member + ": " + u.why + ", nothing to shut down")
	}
	for _, u := range p.idle {
		s.tell(u.member + ": " + u.why + ", nothing to shut down")
	}
	count := fmt.Sprintf("%s: %d exited cleanly, %d stopped, %d failed", team, exitedN, stoppedN, failedN)
	if n := len(p.unreached); n > 0 {
		count += "; " + strconv.Itoa(n) + " member" + plural(n) + " not reachable from here"
	}
	if n := len(p.offline); n > 0 {
		count += "; " + strconv.Itoa(n) + " member" + plural(n) + " offline"
	}
	s.tell(count + ".")
	if failedN > 0 || len(p.unreached) > 0 {
		return term.ExitFailure
	}
	return term.ExitOK
}

func seatWords(refs []seatRef) string {
	names := make([]string, len(refs))
	for i, r := range refs {
		names[i] = r.String()
	}
	return "seat" + plural(len(refs)) + " " + strings.Join(names, ", ")
}

func sessions(n int) string { return strconv.Itoa(n) + " session" + plural(n) }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (s *Shutdown) tell(msg string) { s.Out.Print(s.Stderr, msg+"\n") }

func (s *Shutdown) usageError(msg string) term.ExitCode {
	s.Out.Print(s.Stderr, "ccy-teams: "+msg+" See ccy-teams --help.\n")
	return term.ExitUsage
}
