package board

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// A machine that only runs some of a v2 team's seats has the team's ccy sessions and their
// records, but no status directory for the team (that is on the machine that hosts its
// homeserver): lts-agentic-ccy#65.

// writeSeatRecord is a ccy session record joining checkout dir to team seat ref.
func writeSeatRecord(t *testing.T, h rig, name, dir, ref string) {
	t.Helper()
	teamtest.MustWrite(t, filepath.Join(h.Root, "home/.local/state/ccy/sessions", name),
		"ccy-session-record 1\nname="+name+"\ndir="+dir+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\narg=--teams\narg="+ref+"\n")
}

// seatsOnly is a machine with no team of its own and one ccy session whose record joins the v2
// team teamtest.V2Team, with no status directory for it.
func seatsOnly(t *testing.T) rig {
	t.Helper()
	h := newRig(t)
	h.WriteHostVars(t, "agent_bus_address: 192.0.2.10\n")
	h.On("systemctl list-units", "", 0)
	h.OnDeclare("status", "")
	h.On("tmux -L ccy list-sessions", "ccy-seat 0 "+h.Checkout()+"\n", 0)
	h.OnNotARepository()
	writeSeatRecord(t, h, "ccy-seat", h.Checkout(), "1@"+teamtest.V2Team)
	return h
}

func TestASeatsOnlyMachineShowsTheV2TeamAndItsSeats(t *testing.T) {
	h := seatsOnly(t)
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	if !slices.Equal(s.V2Teams, []string{teamtest.V2Team}) || !s.IsV2(teamtest.V2Team) {
		t.Fatalf("v2 teams %q", s.V2Teams)
	}
	var team, seat Row
	for _, r := range s.Rows {
		switch {
		case r.Team == teamtest.V2Team && r.Kind == KindTeam:
			team = r
		case r.Team == teamtest.V2Team && r.Kind == KindCcy:
			seat = r
		}
	}
	if !team.V2 || !strings.Contains(team.Where, "teamchat (v2)") || !strings.Contains(team.Where, "seats of this machine only") {
		t.Fatalf("team row %+v", team)
	}
	if !seat.V2 || seat.Member != "1" || seat.Session != "ccy-seat" || seat.Dir != h.Checkout() || seat.Restore != "yes" {
		t.Fatalf("seat row %+v", seat)
	}
	if h.ErrOut.Len() != 0 {
		t.Fatalf("the pass complained (no homeserver unit is asked about here): %s", h.ErrOut.String())
	}
}

// remoteBase is the member URL of the homeserver the remote team's seat.json names (a loopback
// URL needs no pinned CA, so the bundle stays small).
const remoteBase = "http://127.0.0.1:8448"

// placeStoreSeat gives the owner's seat store a pool seat of team in the checkout (a letter, as
// holdIn names one), with the seat.json its placement writes, naming its homeserver at base.
func placeStoreSeat(t *testing.T, h rig, checkout, team, base string) {
	t.Helper()
	id, err := paths.ParseTeamID(team)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := paths.ParseDigest("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	server := paths.ServerName(id)
	b := seat.Bundle{
		V: seat.BundleVersion, Team: id, ServerName: server, UserID: "@" + v2Host + ":" + server,
		AdminID: "@admin:" + server, MainRoom: "!abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ", BaseURL: base,
		DeviceID: paths.SeatDevice, IssuedMS: 1_700_000_000_000, Issuer: issuer,
	}
	data, err := b.Encode()
	if err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, filepath.Join(seatStoreOf(t, h).Pool(), strings.Repeat(checkout, 32), team, v2Host, "seat.json"), string(data))
}

// remoteOnly is a machine with no team of its own, no status directory and no ccy session
// record: only the owner's seat store holds a pool seat of the v2 team, whose homeserver runs
// on another machine (lts-agentic-ccy#114).
func remoteOnly(t *testing.T) rig {
	t.Helper()
	h := newRig(t)
	h.WriteHostVars(t, "agent_bus_address: 192.0.2.10\n")
	h.On("systemctl list-units", "", 0)
	h.OnDeclare("status", "")
	h.On("tmux -L ccy list-sessions", "", 0)
	h.OnNotARepository()
	placeStoreSeat(t, h, "b", teamtest.V2Team, remoteBase)
	return h
}

// lts-agentic-ccy#114: a v2 team this machine holds seats of in the owner's seat store is a row
// of the board, marked remote with what can be read of it, though no status directory and no
// session record names it.
func TestATeamOnlyTheSeatStoreHoldsIsARemoteRow(t *testing.T) {
	h := remoteOnly(t)
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	if !slices.Equal(s.V2Teams, []string{teamtest.V2Team}) || !s.V2SeatsOnly[teamtest.V2Team] {
		t.Fatalf("v2 teams %q, seats-only %v", s.V2Teams, s.V2SeatsOnly)
	}
	var team *Row
	for i, r := range s.Rows {
		if r.Team == teamtest.V2Team && r.Kind == KindTeam {
			team = &s.Rows[i]
		}
	}
	if team == nil || !team.V2 {
		t.Fatalf("no v2 team row: %+v", s.Rows)
	}
	for _, want := range []string{"teamchat (v2)", "its homeserver is on another machine", remoteBase, "1 pool seat in 1 checkout of this machine"} {
		if !strings.Contains(team.Where, want) {
			t.Fatalf("team row lacks %q: %+v", want, team)
		}
	}
	if h.ErrOut.Len() != 0 {
		t.Fatalf("the pass complained: %s", h.ErrOut.String())
	}
}

// A seat.json that cannot be read is said on the row, never a homeserver guessed, and the team
// is still shown.
func TestARemoteTeamWhoseSeatJSONCannotBeReadSaysSo(t *testing.T) {
	h := remoteOnly(t)
	teamtest.MustWrite(t, filepath.Join(seatStoreOf(t, h).Pool(), strings.Repeat("b", 32), teamtest.V2Team, v2Host, "seat.json"), "{")
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Rows {
		if r.Team == teamtest.V2Team && r.Kind == KindTeam {
			if strings.Contains(r.Where, remoteBase) || !strings.Contains(r.Where, "seat.json") {
				t.Fatalf("team row %+v", r)
			}
			return
		}
	}
	t.Fatalf("no v2 team row: %+v", s.Rows)
}

// A team the seat store holds that is also a v1 team of this machine, or that has a status
// directory here, is not a second, remote team.
func TestASeatStoreTeamWithAStatusDirectoryIsNotRemote(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	placeStoreSeat(t, h, "b", teamtest.V2Team, remoteBase)
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.V2Teams, []string{teamtest.V2Team}) || s.V2SeatsOnly[teamtest.V2Team] {
		t.Fatalf("v2 teams %q, seats-only %v", s.V2Teams, s.V2SeatsOnly)
	}
}

// A record naming a v1 team of this machine, or a name that is no team id, adds no v2 team.
func TestARecordOfAV1TeamOrABadNameIsNoV2Team(t *testing.T) {
	h := populated(t)
	writeSeatRecord(t, h, "ccy-bad", h.Checkout(), "1@Not_A_Team!")
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.V2Teams) != 0 {
		t.Fatalf("v2 teams %q", s.V2Teams)
	}
}

// The seat is shown on a status-directory machine too, once, under the team the status record
// gives: a team with a status directory is not also a seats-only team.
func TestATeamWithAStatusDirectoryIsNotSeatsOnlyToo(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	writeSeatRecord(t, h, "ccy-seat2", h.Checkout(), "2@"+teamtest.V2Team)
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.V2Teams, []string{teamtest.V2Team}) {
		t.Fatalf("v2 teams %q", s.V2Teams)
	}
	for _, r := range s.Rows {
		if r.Team == teamtest.V2Team && r.Kind == KindTeam && strings.Contains(r.Where, "seats of this machine only") {
			t.Fatalf("a team with a status record was said to be seats-only: %+v", r)
		}
	}
}
