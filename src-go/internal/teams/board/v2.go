package board

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The words of a v2 team's rows (SPEC-team-close TC15).
const (
	wordStopped    = "offline: its container is stopped"
	wordNoBox      = "offline: its container is not on this host"
	wordV2         = "teamchat (v2)"
	wordV2Shadowed = "also a teamchat (v2) team of this name, which ccy-teams cannot show beside it (ccy-teams system refuses the name)"
	wordV2Unlisted = "the v2 teams could not be listed"
	wordSeatsOnly  = "seats of this machine only (its homeserver is on another machine)"
	wordOnBus      = "on the bus at the last health check"
	wordOffBus     = "off the bus at the last health check"
)

// v2Root is the directory a v2 team's status directory is in, under the teamchat root.
func (c *Collector) v2Root() string { return c.TeamchatRoot + paths.StatusRoot + "/teams" }

// addV2Teams notes the v2 (teamchat) teams: every directory of the status root whose name is a
// team id. One whose name is a v1 team's is that team's note, not a second team. A status root
// that is not there holds none; one that cannot be read is said, and the board goes on with
// the v1 teams.
func (c *Collector) addV2Teams(s *Snapshot, seen map[string]bool) {
	entries, err := os.ReadDir(c.v2Root())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		c.Term.PrintError(err.Error() + "; the v2 (teamchat) teams are left out.")
		s.Incomplete = wordV2Unlisted
		return
	}
	for _, e := range entries {
		if _, err := paths.ParseTeamID(e.Name()); err != nil || !e.IsDir() {
			continue
		}
		if seen[e.Name()] {
			s.V2Shadowed[e.Name()] = true
			continue
		}
		s.V2Teams = append(s.V2Teams, e.Name())
	}
}

// addSeatsOnlyTeams notes the v2 teams this machine knows only from its ccy session records or
// its owner's seat store: a record whose --teams joins a seat to a team, or a pool seat of a team
// in any checkout of the seat store (lts-agentic-ccy#114), that is neither a v1 team nor one with
// a status directory here (its homeserver is on another machine). Run after the sessions are read.
func (c *Collector) addSeatsOnlyTeams(s *Snapshot) {
	for _, k := range s.Seats.Keys() {
		if s.Seats.RecordedBy(k) == "" {
			continue
		}
		c.addSeatsOnlyTeam(s, k.Team)
	}
	for _, st := range c.storeTeams(s) {
		team := st.ID.String()
		c.addSeatsOnlyTeam(s, team)
		if s.V2SeatsOnly[team] {
			s.V2Store[team] = st
		}
	}
}

// addSeatsOnlyTeam notes team as a seats-only v2 team, unless it is a v1 team, a v2 team already
// noted, or no team id.
func (c *Collector) addSeatsOnlyTeam(s *Snapshot, team string) {
	if slices.Contains(s.Teams, team) || s.IsV2(team) {
		return
	}
	if _, err := paths.ParseTeamID(team); err != nil {
		return
	}
	s.V2Teams = append(s.V2Teams, team)
	s.V2SeatsOnly[team] = true
}

// storeTeams is the teams the owner's seat store holds pool seats of. A store that cannot be read
// is said once (seatPoolOf), and one whose teams cannot be listed is said and lists none.
func (c *Collector) storeTeams(s *Snapshot) []system.StoreTeam {
	p := c.seatPoolOf(s)
	if p.err != nil {
		return nil
	}
	teams, err := system.StoreTeams(p.store)
	if err != nil {
		c.Term.PrintError("the seat store's teams could not be listed (" + err.Error() + "); a team whose homeserver is on another machine may be left out.")
		return nil
	}
	return teams
}

// seatsOnlyWhere is a seats-only team's WHERE: what it is, that its homeserver is on another
// machine, and what the seat store says of it: its seats here and the homeserver its first
// seat's seat.json names, or why that could not be read.
func seatsOnlyWhere(s *Snapshot, team string) string {
	where := wordV2 + ", " + wordSeatsOnly
	st, inStore := s.V2Store[team]
	if !inStore {
		return where
	}
	b, err := system.ReadBundle(st.First)
	if err != nil {
		where += ", " + system.RemoteWords + " (" + err.Error() + ")"
	} else {
		where += ", " + system.RemoteWords + ", at " + b.BaseURL
	}
	return where + ", " + countWords(st.Seats, "pool seat") + " in " + countWords(st.Checkouts, "checkout") + " of this machine"
}

// countWords is n things in words: "1 seat", "2 seats".
func countWords(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

// addSeatsOnlyRows is a seats-only team's row, which says what it is and that only this
// machine's seats are shown, and a row for each of this machine's seats of it.
func (c *Collector) addSeatsOnlyRows(s *Snapshot, team string) {
	s.Rows = append(s.Rows, Row{
		Team: team, Member: wordV2, Kind: KindTeam, State: "-", Applied: "-", Session: "-", Restore: "-",
		Where: seatsOnlyWhere(s, team), Handle: "-", Dir: "-", V2: true,
	})
	for _, k := range s.Seats.Keys() {
		if k.Team != team || s.Seats.RecordedBy(k) == "" {
			continue
		}
		key := k.Dir + "|" + k.Ref()
		session := s.SeatSession[key]
		if _, live := s.Live[session]; !live {
			session += "(stopped)"
		}
		s.Rows = append(s.Rows, Row{
			Team: team, Member: k.Seat, Kind: KindCcy, State: "-", Applied: "-", Session: session, Record: s.SeatSession[key],
			Restore: restoreWord(s, key), Where: term.AbbrevHome(k.Dir, c.Home), Handle: "-", Dir: k.Dir, V2: true,
		})
	}
}

// addV2Rows appends a v2 team's row and its members' rows, read from its status record (the
// read teamchat-admin status makes) and its LXC record: files the owner group reads, and one
// systemctl for the homeserver unit's state. A seats-only team has neither: only its seats here.
func (c *Collector) addV2Rows(ctx context.Context, s *Snapshot, team string) {
	if s.V2SeatsOnly[team] {
		c.addSeatsOnlyRows(s, team)
		return
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return
	}
	rec, found, readErr := status.Read(c.TeamchatRoot+paths.StatusFile(id), id)
	view := status.Shown(rec, found, readErr, c.Now())
	where := []string{wordV2}
	if readErr != nil {
		where = append(where, readErr.Error())
	}
	for _, p := range view.TeamProblems() {
		where = append(where, p.What+" ("+p.Fix+")")
	}
	lxc, _, err := lxcstate.ReadRecord(c.TeamchatRoot, id)
	if err != nil {
		where = append(where, err.Error())
	}
	if s.Incomplete != "" {
		where = append(where, s.Incomplete+" (above)")
	}
	state, err := c.Systemd.UnitState(ctx, paths.ServerUnit(id))
	if err != nil {
		c.Term.PrintError(err.Error())
		state = declare.WordUnknown
	}
	s.Rows = append(s.Rows, Row{
		Team: team, Member: wordV2, Kind: KindTeam, State: state, Applied: "-", Session: "-", Restore: "-",
		Where: strings.Join(where, ", "), Handle: "-", Dir: "-", V2: true,
	})
	if !found {
		return
	}
	holders := c.v2Holders(s, id)
	for _, m := range view.Record.Members {
		row := v2MemberRow(team, m, lxc)
		c.liveLXC(ctx, s, &row, lxc)
		if held := holders[m.Handle]; len(held) > 0 && row.Kind != KindLxc {
			s.showHolder(&row, held)
		}
		s.Rows = append(s.Rows, row)
	}
	for _, h := range view.Record.Humans {
		s.Rows = append(s.Rows, v2HumanRow(team, h))
	}
}

// liveLXC puts an LXC member's container, read now, over the status record's reading of its
// session (Plan 00209 Task 7.4): a container that is stopped, or not on this host, is offline
// whatever the last health check recorded. A running container leaves the record's words, which
// say what the session was doing. The read is root's without a prompt: when sudo wants a
// password, or lxc cannot be asked, the record stands and the row says the container was not read.
func (c *Collector) liveLXC(ctx context.Context, s *Snapshot, row *Row, lxc lxcstate.Record) {
	if row.Kind != KindLxc || c.LXCContainers == nil {
		return
	}
	e, ok := lxc.ByHandle(row.Handle)
	if !ok {
		return
	}
	live := s.lxcLive
	if !live.asked {
		live.asked = true
		live.running, live.stopped, live.err = c.LXCContainers(ctx)
		if live.err != nil && !errors.Is(live.err, sudo.ErrNeedsPassword) {
			c.Term.PrintError(live.err.Error())
		}
		s.lxcLive = live
	}
	box := e.Container.String()
	switch {
	case live.err != nil && errors.Is(live.err, sudo.ErrNeedsPassword):
		row.Where += " (container state not read: sudo wants a password; this is the last health check's reading)"
	case live.err != nil:
		row.Where += " (container state not read: " + live.err.Error() + "; this is the last health check's reading)"
	case slices.Contains(live.stopped, box):
		row.State, row.Where = stoppedState(row.State, wordStopped), "container "+box+" is stopped (read now)"
	case !slices.Contains(live.running, box):
		row.State, row.Where = stoppedState(row.State, wordNoBox), "container "+box+" is not on this host (read now)"
	}
}

// stoppedState is the state with its health-check reading of the session replaced by the live one.
func stoppedState(state, live string) string {
	base, _, _ := strings.Cut(state, ", ")
	return base + ", " + live
}

// v2HumanRow is a v2 team's human, from the status record: its state in the roster and the sessions
// (devices) it had on the homeserver at the last health check, which is a record's reading and says so.
func v2HumanRow(team string, h status.Human) Row {
	return Row{
		Team: team, Member: h.Name, Kind: KindHuman, State: h.State, Applied: "-", Session: sessionWord(h.Devices), Restore: "-",
		Where: wordV2 + " person; sessions as of the last health check", Handle: "-", Dir: "-", V2: true,
	}
}

// sessionWord is a count of a person's sessions in words.
func sessionWord(n int64) string {
	switch n {
	case 0:
		return "none"
	case 1:
		return "1 session"
	}
	return strconv.FormatInt(n, 10) + " sessions"
}

// v2MemberRow is a v2 member's row: its handle, kind, role and state; an LXC member's also
// whether it is online, and its container from the LXC record.
func v2MemberRow(team string, m status.Member, lxc lxcstate.Record) Row {
	row := Row{
		Team: team, Member: m.Handle, Kind: Kind(m.Kind), State: m.State, Applied: "-", Session: "-", Restore: "-",
		Where: "-", Handle: m.Handle, Dir: "-", Role: m.Role, V2: true,
	}
	if m.Online == nil {
		return row
	}
	// online is the record's: whether the member was on the bus at health's last check, not a
	// live reading, so the words say so.
	online := *m.Online
	row.State += ", " + map[bool]string{true: wordOnBus, false: wordOffBus}[online]
	e, ok := lxc.ByHandle(m.Handle)
	switch {
	case !ok:
		row.Where = "no LXC record entry names it"
	case online:
		row.Where = "container " + e.Container.String() + ", its session " + wordOnBus
	case e.Why != "":
		row.Where = "container " + e.Container.String() + ", its session " + wordOffBus + " (" + e.Why + ")"
	default:
		row.Where = "container " + e.Container.String() + ", its session " + wordOffBus
	}
	return row
}

// IsV2 is whether team is a v2 (teamchat) team of the pass.
func (s *Snapshot) IsV2(team string) bool { return slices.Contains(s.V2Teams, team) }
