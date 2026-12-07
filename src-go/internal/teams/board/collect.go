package board

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostcheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lxcfreeze"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/discover"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcrecord"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatcheckouts"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamsystemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// errReported is a collection that failed after saying why on stderr.
var errReported = errors.New("already reported on stderr")

// Collector reads the machine into Snapshots. Every source is a field, so a test stands in for
// each.
type Collector struct {
	config.Config

	Systemd *teamsystemd.Systemd
	Declare *declare.Client
	Tmux    *tmuxccy.Tmux
	// Checkouts says whether the folder the command runs in is the host's checkout (its seats
	// are read) or an LXC container's (they are not: that checkout is the container's).
	Checkouts *hostcheckout.Finder
	Bus       *agentbus.Client
	Registry  func() (*registry.Store, error)

	Term   *term.Term
	Out    *term.Printer
	Stdout io.Writer
	Stderr io.Writer
	// NeedCheckout refuses, saying why, when the checkout ccy-teams was built from has gone.
	NeedCheckout func() error
	// Columns is how wide a terminal stream is, 0 when unknown: the table is laid out to fit it.
	Columns func(any) int
	// Now is the clock a health record's age is judged by.
	Now func() time.Time
	// Getenv is the environment: XDG_RUNTIME_DIR, where the sessions' desired memberships are.
	Getenv func(string) string
	// Parallel is how many agent-bus calls a pass runs at once; 0 is the default bound.
	Parallel int

	// devices is how many sessions each person has on the homeserver (from any client), by "<team>|<person>", read once and kept until
	// ForgetDevices: one sudo process per person is too much to pay on every redraw.
	devices map[string]int
	// workTree is the checkout the command was run in, asked once: why is set when whose
	// checkout it is could not be told, and it is then left out.
	workTree struct {
		asked bool
		here  hostcheckout.Checkout
		why   string
	}
	// startup is the read of the teams an open's start-up shares, while on (HoldTeams).
	startup startup
	// LXCContainers are the host's running and stopped LXC containers, asked as root without a
	// prompt (sudo.ErrNeedsPassword when it would want one); nil reads none, so an LXC member
	// shows the status record's reading only.
	LXCContainers func(ctx context.Context) (running, stopped []string, err error)
}

type startup struct {
	on   bool
	read *teamsRead
}

// New is the Collector of a host.
func New(h *host.Host) *Collector {
	return &Collector{
		Config: h.Config, Systemd: h.Systemd, Declare: h.Declare, Tmux: h.Tmux, Checkouts: h.Checkouts, Bus: h.Bus,
		Registry: h.Registry, Term: h.Term, Out: h.Out, Stdout: h.Stdout, Stderr: h.Stderr,
		NeedCheckout: h.NeedCheckout, Now: time.Now, Getenv: h.Getenv,
		Columns: func(v any) int { return h.Columns(v) },
		LXCContainers: func(ctx context.Context) ([]string, []string, error) {
			return (&lxcfreeze.Lister{Sudo: h.Sudo, LookPath: h.LookPath}).Containers(ctx)
		},
	}
}

// Wired is the Collector a run of ccy-teams uses, and the one wiring of it: New, told of every
// edit of the host_vars through h's declare client, since an edit may change what an open's
// start-up shares of the teams (SPEC-view.md V41).
func Wired(h *host.Host) *Collector {
	c := New(h)
	h.Declare.Edited = c.ForgetTeams
	return c
}

// Refresh is the teams and their applied state, read again: what apply and remove check
// before and after running the play.
func (c *Collector) Refresh(ctx context.Context) (*Snapshot, error) {
	s := NewSnapshot()
	if err := c.collectTeams(ctx, s); err != nil {
		return nil, err
	}
	return s, nil
}

// Statuses is Refresh's applied state of every team declared or built, for the flows that
// only need to know what is behind.
func (c *Collector) Statuses(ctx context.Context) (map[string]declare.Status, error) {
	s, err := c.Refresh(ctx)
	if err != nil {
		return nil, err
	}
	return s.Status, nil
}

// ForgetDevices drops what was read of each person's sessions on the homeserver, for team's people or, with
// no team, everyone's: reading each person costs a sudo process, so the list keeps a read until
// something that changes it is done (a password set, a team applied, removed or created).
func (c *Collector) ForgetDevices(team string) {
	if team == "" {
		clear(c.devices)
		return
	}
	for key := range c.devices {
		if strings.HasPrefix(key, team+"|") {
			delete(c.devices, key)
		}
	}
}

// teamsRead is one read of the teams: the homeserver units, the declaration and the APPLIED
// verdict.
type teamsRead struct {
	units    []teamsystemd.Unit
	declared []declare.Team
	states   []declare.Status
	clients  declare.Clients
}

// HoldTeams starts an open's start-up (SPEC-view.md V41): the next read of the teams is shared
// by every pass up to and including the first Collect, unless ForgetTeams is told in between.
func (c *Collector) HoldTeams() {
	c.startup = startup{on: true}
}

// ForgetTeams drops the read the start-up shares: something that changes the units, the
// declaration or the verdict (an apply, a remove, a create, an edit) has been done.
func (c *Collector) ForgetTeams() {
	c.startup.read = nil
}

// Changed is told after a flow that may have changed a team (ops' Changed): what was kept of who
// is signed in and the start-up's read of the teams are both read again.
func (c *Collector) Changed() {
	c.ForgetDevices("")
	c.ForgetTeams()
}

type seatAt struct {
	dir  string
	seat agentbus.Seat
}

// Collect is one pass over the machine: every source read once, the rows built. The agent-bus
// calls run together (read), and what they found is used in the order they were always made.
func (c *Collector) Collect(ctx context.Context) (*Snapshot, error) {
	s := NewSnapshot()
	err := c.collectTeams(ctx, s)
	c.startup = startup{}
	if err != nil {
		return nil, err
	}
	if err := c.collectSessions(ctx, s); err != nil {
		return nil, err
	}
	c.addSeatsOnlyTeams(s)
	if len(s.Teams) == 0 && len(s.V2Teams) == 0 {
		return s, nil
	}
	r := c.read(ctx, s)
	seats := c.seatsRead(s, r)
	for _, team := range s.Teams {
		c.addTeamRows(s, team, seats, r)
	}
	for _, team := range s.V2Teams {
		c.addV2Rows(ctx, s, team)
	}
	return s, nil
}

func (c *Collector) keepDevices(key string, count int) {
	if c.devices == nil {
		c.devices = map[string]int{}
	}
	c.devices[key] = count
}

// reportErr prints why something failed, as the tool that failed said it.
func (c *Collector) reportErr(err error) {
	c.Out.Print(c.Stderr, err.Error()+"\n")
}

// collectTeams fills Teams, Port, URL, Server, Loaded, Active and Status from the homeserver
// units, the declaration and the applied stamps.
func (c *Collector) collectTeams(ctx context.Context, s *Snapshot) error {
	if err := c.NeedCheckout(); err != nil {
		return err
	}
	read, err := c.readTeams(ctx)
	if err != nil {
		return err
	}
	for _, u := range read.units {
		s.Loaded[u.Team] = true
		s.Active[u.Team] = u.Active
	}
	s.Clients = read.clients
	seen := map[string]bool{}
	s.addDeclared(seen, read.declared)
	for _, u := range read.units {
		s.addTeam(seen, u.Team)
	}
	for _, st := range read.states {
		s.Status[st.Team] = st
	}
	if err := c.addStamped(s, seen); err != nil {
		return err
	}
	c.addV2Teams(s, seen)
	return nil
}

// readTeams is the start-up's shared read when there is one, else a new read, which the
// start-up then shares. The units come first because the status check is told which teams
// have one.
func (c *Collector) readTeams(ctx context.Context) (*teamsRead, error) {
	if c.startup.read != nil {
		return c.startup.read, nil
	}
	units, err := c.Systemd.HomeserverUnits(ctx)
	if err != nil {
		c.Term.PrintError(err.Error())
		return nil, errReported
	}
	installed := make([]string, 0, len(units))
	for _, u := range units {
		installed = append(installed, u.Team)
	}
	declared, states, err := c.Declare.Overview(ctx, c.RootDir, c.AppliedDir, installed)
	if err != nil {
		c.reportErr(err)
		c.Term.PrintError("the teams declared in " + c.HostVars + ", and whether each is applied as declared, could not be read (the reason is above).")
		return nil, errReported
	}
	clients, err := c.Declare.MatrixClients(ctx)
	if err != nil {
		c.reportErr(err)
		c.Term.PrintError("the Matrix client each team opens in could not be read from " + c.HostVars + " (the reason is above).")
		return nil, errReported
	}
	read := &teamsRead{units: units, declared: declared, states: states, clients: clients}
	if c.startup.on {
		c.startup.read = read
	}
	return read, nil
}

// addStamped notes a team whose stamp says it is built, though not declared present: it needs
// a decision.
func (c *Collector) addStamped(s *Snapshot, seen map[string]bool) error {
	stamps, err := os.ReadDir(c.AppliedDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.Term.PrintError("the applied-state directory " + c.AppliedDir + " could not be read: " + err.Error())
		return errReported
	}
	for _, e := range stamps {
		if team, ok := strings.CutSuffix(e.Name(), ".json"); ok && team != "" {
			s.addTeam(seen, team)
		}
	}
	return nil
}

// collectSessions fills Live, SeatSession, SeatRestore and Checkouts from tmux, the session
// registry and the working directory.
func (c *Collector) collectSessions(ctx context.Context, s *Snapshot) error {
	sessions, err := c.Tmux.List(ctx)
	if err != nil {
		c.Term.PrintError(err.Error())
		return errReported
	}
	for _, sess := range sessions {
		s.Live[sess.Name] = sess.Attached
		if prefix, _, ok := strings.Cut(sess.Name, "-"); ok && discover.IsLauncher(prefix) {
			s.addCheckout(sess.Path)
		}
	}
	store, err := c.Registry()
	if err != nil {
		c.Term.PrintError(err.Error())
		return errReported
	}
	listing, err := store.List()
	if err != nil {
		c.Term.PrintError(err.Error())
		return errReported
	}
	for _, file := range listing.UnreadableFiles {
		c.Term.PrintError("the session record " + file + " could not be read; its seats show no session.")
		s.Incomplete = "a session record is unreadable"
	}
	for _, rec := range listing.Records {
		s.addRecord(rec)
	}
	c.addDesired(s, listing.Records)
	c.addWorkTree(ctx, s)
	c.addSeatCheckouts(s, seatcheckouts.Of(store))
	return nil
}

// wordSeatListUnread is the board's note when the list of seat checkouts cannot be read or added
// to: a seat whose session has ended may be left out.
const wordSeatListUnread = "the list of seat checkouts is unreadable"

// addSeatCheckouts adds each checkout seen now that has a seat directory to the list of seat
// checkouts, then notes every checkout the list names: a seat is read in its checkout after its
// session has ended and no record names the checkout any more (Plan 00201 Task 2.29).
func (c *Collector) addSeatCheckouts(s *Snapshot, list *seatcheckouts.List) {
	listed, err := list.Read()
	if err != nil {
		c.Term.PrintError(err.Error() + "; a seat whose session has ended may be left out.")
		s.Incomplete = wordSeatListUnread
		return
	}
	for _, dir := range s.Checkouts {
		if slices.Contains(listed, dir) {
			continue
		}
		has, err := hasSeatDir(dir)
		if err != nil {
			c.Term.PrintError(err.Error() + "; its seats are left out once its session ends.")
			s.Incomplete = wordSeatListUnread
			continue
		}
		if !has {
			continue
		}
		if err := list.Add(dir); err != nil {
			c.Term.PrintError(err.Error() + "; its seats are left out once its session ends.")
			s.Incomplete = wordSeatListUnread
		}
	}
	for _, dir := range listed {
		s.addCheckout(dir)
	}
}

// hasSeatDir reports whether dir has a seat directory (what agent-bus seat list reads). One
// that cannot be looked at is an error, not a directory with none.
func hasSeatDir(dir string) (bool, error) {
	info, err := os.Stat(seatDir(dir))
	if err != nil {
		if fsx.Absent(err) {
			return false, nil
		}
		return false, fmt.Errorf("looking at the seat directory of %s: %w", dir, err)
	}
	return info.IsDir(), nil
}

func seatDir(dir string) string { return filepath.Join(dir, ".claude", "ccy", "pingbus", "seats") }

// addDesired notes the seats live sessions' desired memberships name (a hot add's, before or
// beside its record), each only while its session's own launch wrote it (records: B1 of the M6
// review, a reused name). With no runtime directory there are none to read.
func (c *Collector) addDesired(s *Snapshot, records []registry.Record) {
	runtime := ""
	if c.Getenv != nil {
		runtime = c.Getenv("XDG_RUNTIME_DIR")
	}
	if runtime == "" {
		return
	}
	desired, unreadable, err := discover.ReadDesired(runtime)
	if err != nil {
		unreadable = append(unreadable, err.Error())
	}
	for _, why := range unreadable {
		c.Term.PrintError(why + "; its seats show no session.")
		s.Incomplete = "a session membership is unreadable"
	}
	for _, d := range discover.Current(desired, records) {
		s.addDesired(d)
	}
}

// signedInWord is a person's SESSION column: how many sessions (devices) they have on the team's
// homeserver, whichever client made them; it does not say the team's own client is signed in.
func signedInWord(devices int) string {
	if devices == 0 {
		return WordNeverSignedIn
	}
	return strconv.Itoa(devices) + " signed in"
}

// addWorkTree notes the checkout the command was run in, if it is the host's. The folder does
// not change while the command runs, so it is asked about once, and a failure said once.
func (c *Collector) addWorkTree(ctx context.Context, s *Snapshot) {
	if !c.workTree.asked {
		here, err := c.Checkouts.Find(ctx, "")
		if err != nil {
			c.workTree.why = "this folder's checkout is unknown"
			c.Term.PrintError(err.Error() + "; its seats are left out.")
		}
		c.workTree.here, c.workTree.asked = here, true
	}
	if c.workTree.why != "" {
		s.Incomplete = c.workTree.why
	}
	if c.workTree.here.Host() {
		s.addCheckout(c.workTree.here.Top)
	}
}

// addMembers notes team's roster, and each person's sessions on the homeserver, as read as root without
// prompting. What could not be read is recorded as a reason, never skipped silently.
func (c *Collector) addMembers(s *Snapshot, team string, read *rosterRead) {
	read.said.play(c.Out)
	roster, err := read.roster, read.err
	switch {
	case err == nil:
		s.Members[team] = roster
	case errors.Is(err, sudo.ErrNeedsPassword):
		s.MembersUnknown[team] = WordNeedSudo
		s.NeedSudo += " " + team
		return
	default:
		if !agentbus.IsCommandError(err) {
			c.reportErr(err)
		}
		s.MembersUnknown[team] = "read failed (above)"
		return
	}
	for _, h := range roster.Humans {
		key := team + "|" + h.Name
		if count, kept := c.devices[key]; kept {
			s.setSessions(key, count)
			continue
		}
		person := read.devices[h.Name]
		person.said.play(c.Out)
		devices, err := person.devices, person.err
		switch {
		case err == nil:
			s.setSessions(key, len(devices))
			c.keepDevices(key, len(devices))
		case errors.Is(err, sudo.ErrNeedsPassword):
			s.SignedIn[key] = WordNeedSudo
			s.NeedSudo += " " + team
		default:
			if !agentbus.IsCommandError(err) {
				c.reportErr(err)
			}
			s.SignedIn[key] = declare.WordUnknown
		}
	}
}

// roomWord is whether a person is in the team's room, in words.
func roomWord(membership string) string {
	switch membership {
	case "join":
		return "in room"
	case "invite":
		return "invited"
	}
	return "not in room"
}

// seatsRead is every seat of the checkouts that have a seat directory, as read as the user, in
// the snapshot's order of checkouts.
func (c *Collector) seatsRead(s *Snapshot, r reads) []seatAt {
	var all []seatAt
	for _, dir := range s.Checkouts {
		read, asked := r.seats[dir]
		if !asked {
			continue
		}
		read.said.play(c.Out)
		seats, unreadable, err := read.seats, read.unreadable, read.err
		if err != nil || unreadable {
			if err != nil && !agentbus.IsCommandError(err) {
				c.reportErr(err)
			}
			c.Term.PrintError("agent-bus seat list could not read every seat in " + dir + " (above); those are left out.")
			s.Incomplete = "a seat is unreadable"
		}
		for _, seat := range seats {
			all = append(all, seatAt{dir: dir, seat: seat})
		}
	}
	return all
}

// addTeamRows appends the team's own row, then its seats, other members and people.
func (c *Collector) addTeamRows(s *Snapshot, team string, seats []seatAt, r reads) {
	state, where := c.teamState(s, team, r)
	if s.Loaded[team] {
		if words := healthWords(c.AppliedDir, team, c.Now()); words != "" {
			where += ", " + words
		}
	}
	if s.Incomplete != "" {
		where += ", " + s.Incomplete + " (above)"
	}
	if s.Status[team].State == declare.ApplyUnreadable {
		where += ", entry unreadable: " + s.Status[team].Detail
	}
	lxc, _, err := lxcrecord.Read(c.AppliedDir, team)
	if err != nil {
		where += ", " + err.Error()
	}
	s.LXC[team] = lxc
	if s.livenessUnreported(team) {
		where += ", " + unreportedLiveness
	}
	if s.V2Shadowed[team] {
		where += ", " + wordV2Shadowed
	}
	s.Rows = append(s.Rows, Row{
		Team: team, Member: s.aboutTeam(team), Kind: KindTeam, State: state, Applied: s.StatusWord(team),
		Session: "-", Restore: "-", Where: where, Handle: "-", Dir: "-",
	})
	s.addMemberRows(c, team, seats, lxc)
}

// teamState is a team's STATE and the start of its WHERE: its port, and why its members are
// not shown. It notes the members of a team that is up.
func (c *Collector) teamState(s *Snapshot, team string, r reads) (string, string) {
	port := s.Port[team]
	if port == "" {
		port = "unknown (not declared)"
	}
	where := "port " + port
	if !s.Loaded[team] {
		s.MembersUnknown[team] = wordNotInstalled
		if s.Status[team].State == declare.ApplyDecide {
			return wordNotInstalled, where + ", not declared present: ccy-teams remove " + team + " takes it down"
		}
		return wordNotInstalled, where + ", agent-bus (v1) teams are deactivated: ccy-teams remove " + team + " takes it down"
	}
	state := systemd.StateWord(s.Active[team])
	if s.up(team) {
		c.addMembers(s, team, r.rosters[team])
	} else {
		s.MembersUnknown[team] = "homeserver down"
	}
	if why := s.MembersUnknown[team]; why != "" {
		where += ", members: " + why
	}
	return state, where
}

// restoreWord is the RESTORE column for the seat at key: "-" when no session record names it.
func restoreWord(s *Snapshot, key string) string {
	restores, recorded := s.SeatRestore[key]
	if !recorded {
		return "-"
	}
	return term.YesNo(restores)
}

// seatRow is a seat's row, its KIND what the seat's handle says (ccy or cc): its session and
// RESTORE when a registry record names it, else
// the seat's own state.
func (c *Collector) seatRow(s *Snapshot, team string, sa seatAt, members map[string]agentbus.Member, unknown string) Row {
	key := sa.dir + "|" + sa.seat.Seat + "@" + team
	record, restore := s.SeatSession[key], restoreWord(s, key)
	session := record
	if record == "" {
		session, restore = "free", "-"
		if sa.seat.Held {
			session = "held"
		}
	} else if _, live := s.Live[record]; !live {
		session += "(stopped)"
	}
	state, live := unknown, agentbus.LiveUnreported
	if m, ok := members[sa.seat.Handle]; ok {
		state, live = memberState(m), m.Live
	}
	return Row{
		Team: team, Member: sa.seat.Seat, Kind: KindOf(sa.seat.Handle), State: state, Applied: "-", Session: session, Record: record,
		Restore: restore, Where: term.AbbrevHome(sa.dir, c.Home), Handle: sa.seat.Handle, Dir: sa.dir,
		Role: s.RoleOf(team, sa.seat.Handle), Held: sa.seat.Held, Live: live,
	}
}
