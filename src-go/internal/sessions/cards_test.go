package sessions

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/duty"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

var updateGolden = flag.Bool("update", false, "rewrite the picker's golden screens in testdata/")

// longSession is a seat's session name as long as a team seat's container name runs: past 60
// columns, so no row of a narrow terminal holds it whole.
var longSession = "session-a-" + strings.Repeat("x", 48) + "-seat-one"

// fakeTeams is a Memberships of a test: each session's teams, or the error reading them gives.
type fakeTeams struct {
	teams map[string][]TeamRole
	errs  map[string]error
	asked []string
}

func (f *fakeTeams) Of(session string) ([]TeamRole, error) {
	f.asked = append(f.asked, session)
	return f.teams[session], f.errs[session]
}

// twoTeams is the long session as a coordinator in one team and a worker in another.
func twoTeams() *fakeTeams {
	return &fakeTeams{teams: map[string][]TeamRole{longSession: {
		{Team: "team-x", Role: "coordinator"},
		{Team: "team-y", Role: "worker"},
	}}}
}

// cardWorld is the picker over two sessions at a terminal cols wide: the long one in a container
// on net-a with token-a and key-a, open in another terminal, and session-b with no container.
func cardWorld(t *testing.T, cols int, teams Memberships) *pickerRig {
	t.Helper()
	return cardWorldWith(t, cols, func(*harness) Memberships { return teams })
}

// cardWorldWith is cardWorld with the teams source made over the harness (its records, its
// runtime directory).
func cardWorldWith(t *testing.T, cols int, teamsOf func(*harness) Memberships) *pickerRig {
	t.Helper()
	h := newHarness(t)
	teams := teamsOf(h)
	h.fake.On([]string{"tput", "cols"}, execx.Result{Stdout: []byte(strconv.Itoa(cols) + "\n")})
	home := h.env["HOME"]
	h.sessions(longSession+" 1 "+home+"/src/project-a", "session-b 0 /srv/other dir")
	h.tmuxOut("list-panes", longSession+" 100\nsession-b 200\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte(strings.Join([]string{
		"100 1 bash -c trampoline", "110 100 podman run --rm -it --name container-a img claude",
		"120 1 /entrypoint.sh", "200 1 bash -c trampoline", "210 200 claude",
	}, "\n") + "\n")})
	h.fake.On([]string{"podman", "ps"}, execx.Result{Stdout: []byte("container-a|[net-a]|token-a|key-a\n")})
	h.fake.On([]string{"podman", "inspect"}, execx.Result{Stdout: []byte("container-a 120\n")})
	h.app.Teams = teams
	notInProject(h)
	rig := newPickerRig(h, "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if len(rig.args) != 1 {
		t.Fatalf("one screen, got %v", rig.argv)
	}
	return rig
}

// shownToFzf is what the picker hands fzf, as a person reads it: the header, then each card,
// each card's hidden tag left off.
func shownToFzf(t *testing.T, rig *pickerRig) (string, []string) {
	t.Helper()
	header := ""
	for _, a := range rig.args[0] {
		if h, ok := strings.CutPrefix(a, "--header="); ok {
			header = strings.TrimSuffix(h, "\n")
		}
	}
	if header == "" {
		t.Fatalf("no header in %q", rig.args[0])
	}
	var cards []string
	for item := range strings.SplitSeq(strings.TrimSuffix(rig.shown[0], "\x00"), "\x00") {
		if at := strings.LastIndex(item, "\t"); at >= 0 {
			item = item[:at]
		}
		cards = append(cards, item)
	}
	return header, cards
}

// checkGolden compares got with the golden file name in testdata/, which -update rewrites.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (go test -run %s -update writes it)", err, t.Name())
	}
	if got != string(want) {
		t.Fatalf("got:\n%s\nwant (%s):\n%s", got, golden, want)
	}
}

// The picker at 60, 80 and 120 columns: no line wider than what the frame leaves, nothing cut
// with fzf's "··", and every field of the long session there, its teams and roles included.
func TestThePickerShowsEverySessionWholeAtAnyWidth(t *testing.T) {
	for _, cols := range []int{60, 80, 120} {
		t.Run(strconv.Itoa(cols), func(t *testing.T) {
			rig := cardWorld(t, cols, twoTeams())
			header, cards := shownToFzf(t, rig)
			// fzf's --gap draws the blank line between two cards.
			got := "header:\n" + header + "\ncards:\n" + strings.Join(cards, "\n\n") + "\n"
			checkGolden(t, "picker-"+strconv.Itoa(cols)+".golden", got)
			if !strings.Contains(rig.argv[0], "--read0") || !strings.Contains(rig.argv[0], "--gap") {
				t.Fatalf("the sessions are not fed as cards: %s", rig.argv[0])
			}
			wholeAt(t, cols, got, cards)
		})
	}
}

// wholeAt checks a screen drawn cols wide: no line past what the frame leaves, no "··", and
// every field of both sessions on their cards.
func wholeAt(t *testing.T, cols int, got string, cards []string) {
	t.Helper()
	for l := range strings.SplitSeq(got, "\n") {
		if ui.Width(l) > cols-ui.RowChrome {
			t.Errorf("%q is %d wide: past the %d columns the frame leaves of %d", l, ui.Width(l), cols-ui.RowChrome, cols)
		}
		if strings.Contains(l, "··") {
			t.Errorf("%q carries fzf's truncation marker", l)
		}
	}
	long := strings.Join(strings.Fields(cards[0]), "")
	for _, field := range []string{
		longSession, "open elsewhere", "CPU", "~/src/project-a", "net-a", "token-a", "key-a",
		"team-x: coordinator", "team-y: worker",
	} {
		if !strings.Contains(long, strings.Join(strings.Fields(field), "")) {
			t.Errorf("the long session's card lacks %q:\n%s", field, cards[0])
		}
	}
	b := flat(cards[1])
	for _, field := range []string{"session-b", "detached", "in no team", "/srv/other dir", "no container"} {
		if !strings.Contains(b, field) {
			t.Errorf("session-b's card lacks %q:\n%s", field, cards[1])
		}
	}
}

// A long-named session's menu is cut nowhere at 60 columns either: its lines and header wrap,
// and its frame's label, which fzf never wraps, does not carry the name.
func TestALongSessionsMenuIsWholeOnANarrowTerminal(t *testing.T) {
	h := newHarness(t)
	h.fake.On([]string{"tput", "cols"}, execx.Result{Stdout: []byte("60\n")})
	h.sessions(longSession + " 0 /srv/a")
	h.tmuxOut("list-panes", "")
	h.app.Teams = twoTeams()
	notInProject(h)
	rig := newPickerRig(h, "|"+longSession, "|ABORT", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if len(rig.args) != 3 || !strings.Contains(rig.argv[1], "--read0") {
		t.Fatalf("the list, the menu as cards, the list again: %v", rig.argv)
	}
	menu := strings.ReplaceAll(rig.shown[1], "\x00", "\n")
	for _, a := range rig.args[1] {
		if h, ok := strings.CutPrefix(a, "--header="); ok {
			menu = h + menu
		}
		if strings.HasPrefix(a, "--border-label=") && strings.Contains(a, "xxxx") {
			t.Errorf("the frame's label carries the name: %q", a)
		}
	}
	for l := range strings.SplitSeq(menu, "\n") {
		if ui.Width(l) > 60-ui.RowChrome {
			t.Errorf("menu line %q is past the %d columns the frame leaves", l, 60-ui.RowChrome)
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(menu), ""), longSession+":whattodo") {
		t.Fatalf("the menu's header names the session in full:\n%s", menu)
	}
}

// The teams and roles a card shows are those its membership record gives, in its order, and
// the record is asked for by the session's own name.
func TestACardsTeamsAreTheSessionsMembershipRecord(t *testing.T) {
	teams := &fakeTeams{teams: map[string][]TeamRole{
		longSession: {{Team: "team-z", Role: "worker"}, {Team: "team-x", Role: "coordinator"}},
		"session-b": {{Team: "team-y", Role: ""}},
	}}
	_, cards := shownToFzf(t, cardWorld(t, 120, teams))
	if strings.Join(teams.asked, ",") != longSession+",session-b" {
		t.Fatalf("asked %v", teams.asked)
	}
	first := strings.Split(cards[0], "\n")
	if len(first) < 4 || flat(first[2]) != "team-z: worker" || flat(first[3]) != "team-x: coordinator" {
		t.Fatalf("the long session's teams:\n%s", cards[0])
	}
	if !strings.Contains(flat(cards[1]), " team-y: role not recorded ") {
		t.Fatalf("a seat with no duty recorded says so:\n%s", cards[1])
	}
}

// A record that cannot be read is said on the card, not passed off as no team.
func TestAnUnreadableMembershipIsSaidOnTheCard(t *testing.T) {
	teams := &fakeTeams{errs: map[string]error{"session-b": errors.New("desired.json: not JSON")}}
	_, cards := shownToFzf(t, cardWorld(t, 80, teams))
	if !strings.Contains(flat(cards[1]), "teams cannot be read: desired.json: not JSON") || strings.Contains(cards[1], "in no team") {
		t.Fatalf("session-b's card:\n%s", cards[1])
	}
}

// fakeSeats is a teamchat session's seats as the lookup's opener gives them: only its desired
// membership is read by the picker.
type fakeSeats struct {
	hot.TeamchatSeats
	desired state.Desired
}

func (f fakeSeats) Desired() state.Desired { return f.desired }

// teamchatDesired is a desired.json of the long session written at ms, with team-x's
// coordinator seat and team-y's worker seat.
func teamchatDesired(t *testing.T, ms int64) state.Desired {
	t.Helper()
	name, err := paths.ParseSessionName(longSession)
	if err != nil {
		t.Fatal(err)
	}
	return state.Desired{
		Session: name, Generation: 1, WrittenMS: ms, Farewell: []state.Farewell{}, Inbound: state.InboundAccept,
		Seats: []state.DesiredSeat{
			{Team: mustTeamID(t, "team-x"), Seat: "1", Duty: duty.Coordinator},
			{Team: mustTeamID(t, "team-y"), Seat: "2", Duty: duty.Worker},
		},
	}
}

func mustTeamID(t *testing.T, team string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(team)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// lookupWorld is a harness whose long session has a ccy record (launched with args) in a
// checkout, and a runtime directory; v1Seats, when not nil, is its agent-bus membership written
// at v1MS, with a keeper's report telling it coordinator of team-v1. teamchat is the lookup's
// teamchat opener, and opened counts its calls.
type lookupWorld struct {
	args     []string
	v1Seats  []membership.Seat
	v1MS     int64
	teamchat func(checkout, session string) (hot.TeamchatSeats, bool, error)
	opened   int
}

func (w *lookupWorld) teams(t *testing.T) func(*harness) Memberships {
	t.Helper()
	return func(h *harness) Memberships {
		t.Helper()
		checkout := filepath.Join(h.root, "home", "src", "project-a")
		runtime := filepath.Join(h.root, "run")
		h.env["XDG_RUNTIME_DIR"] = runtime
		recordOnly(t, h, registry.Record{Name: longSession, Dir: checkout, Launcher: "/l", Prefix: "ccy", Args: w.args})
		if w.v1Seats != nil {
			err := membership.Write(membership.Dir(runtime, longSession), membership.Desired{
				V: 1, Session: longSession, Kind: membership.KindCcy, Checkout: checkout, Generation: 1, WrittenMS: w.v1MS,
				Seats: w.v1Seats, Farewell: []membership.Farewell{},
			})
			if err != nil {
				t.Fatal(err)
			}
			h.write(strings.TrimPrefix(membership.ReportPath(checkout, longSession), h.root+"/"),
				`{"v":1,"generation":1,"seats":[{"team":"team-v1","seat":"3","handle":"project-a.3+box.podman","state":"held"}],"refused":[],`+
					`"told":{"generation":1,"roles":[{"team":"team-v1","handle":"project-a.3+box.podman","role":"coordinator"}]}}`)
		}
		return lookupTeams{getenv: h.app.Getenv, lookup: hot.Lookup{Teamchat: func(checkout, session, kind string) (hot.TeamchatSeats, bool, error) {
			if kind != membership.KindCcy {
				t.Errorf("the lookup opened %s as a %q session, want a ccy one", session, kind)
			}
			w.opened++
			return w.teamchat(checkout, session)
		}}}
	}
}

// teamchatMS is when teamchatFound's desired.json was written: after a v1 membership written at
// 1000, before one written at 3000.
const teamchatMS = 2000

// teamchatFound is an opener that finds the long session's desired.json written at teamchatMS.
func teamchatFound(t *testing.T) func(string, string) (hot.TeamchatSeats, bool, error) {
	t.Helper()
	return func(_, session string) (hot.TeamchatSeats, bool, error) {
		if session != longSession {
			return nil, false, nil
		}
		return fakeSeats{desired: teamchatDesired(t, teamchatMS)}, true, nil
	}
}

// teamLines is a card's team lines, flattened.
func teamLines(card string) []string {
	var out []string
	for l := range strings.SplitSeq(card, "\n") {
		if strings.HasPrefix(l, cardIndent+"team-") || strings.HasPrefix(l, cardIndent+"in no team") || strings.HasPrefix(l, cardIndent+"teams cannot") {
			out = append(out, flat(l))
		}
	}
	return out
}

// Register R51: the picker reads a session's teams through the shared lookup ccy-teams session
// list reads, so each card shows the teams and roles the list shows, for every bus.
func TestACardsTeamsComeFromTheSharedLookup(t *testing.T) {
	v1 := []membership.Seat{{Team: "team-v1", Seat: "3"}, {Team: "team-w", Seat: "1"}}
	cases := []struct {
		name  string
		world lookupWorld
		want  []string
	}{
		{
			"teamchat",
			lookupWorld{teamchat: teamchatFound(t)},
			[]string{"team-x: coordinator", "team-y: worker"},
		},
		{
			"agent-bus",
			lookupWorld{v1Seats: v1, v1MS: 1000, teamchat: func(string, string) (hot.TeamchatSeats, bool, error) { return nil, false, nil }},
			[]string{"team-v1: coordinator", "team-w: role not recorded"},
		},
		{
			"both, teamchat newer (R65)",
			lookupWorld{v1Seats: v1, v1MS: 1000, teamchat: teamchatFound(t)},
			[]string{"team-x: coordinator", "team-y: worker"},
		},
		{
			"both, agent-bus newer (R65)",
			lookupWorld{v1Seats: v1, v1MS: 3000, teamchat: teamchatFound(t)},
			[]string{"team-v1: coordinator", "team-w: role not recorded"},
		},
		{
			"launched off the bus beside an old desired.json",
			lookupWorld{args: []string{"--no-bus"}, v1Seats: v1, v1MS: 1000, teamchat: teamchatFound(t)},
			[]string{"in no team"},
		},
		{"teamchat unreadable", lookupWorld{teamchat: func(string, string) (hot.TeamchatSeats, bool, error) {
			return nil, false, errors.New("the desired membership: not JSON")
		}}, []string{"teams cannot be read: the desired membership: not JSON"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := tc.world
			_, cards := shownToFzf(t, cardWorldWith(t, 120, w.teams(t)))
			if got := teamLines(cards[0]); strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("the long session's teams %q, want %q:\n%s", got, tc.want, cards[0])
			}
			// session-b has no record, so no membership: nothing is opened for it.
			if got := teamLines(cards[1]); strings.Join(got, "|") != "in no team" {
				t.Fatalf("session-b's teams %q", got)
			}
			if slices.Contains(tc.world.args, "--no-bus") && w.opened != 0 {
				t.Fatalf("a launch off the bus had its desired.json opened %d times", w.opened)
			}
		})
	}
}

// The lookup's own failures are said on the card: no runtime directory, or a broken record.
func TestALookupThatCannotRunIsSaidOnTheCard(t *testing.T) {
	w := lookupWorld{teamchat: teamchatFound(t)}
	_, cards := shownToFzf(t, cardWorldWith(t, 120, func(h *harness) Memberships {
		m := w.teams(t)(h)
		h.env["XDG_RUNTIME_DIR"] = "run"
		return m
	}))
	if got := flat(cards[0]); !strings.Contains(got, "teams cannot be read: XDG_RUNTIME_DIR is not an absolute path") {
		t.Fatalf("a relative runtime directory:\n%s", cards[0])
	}
	_, cards = shownToFzf(t, cardWorldWith(t, 120, func(h *harness) Memberships {
		m := w.teams(t)(h)
		h.write("state/sessions/"+longSession, "not a record\n")
		return m
	}))
	if got := flat(cards[0]); !strings.Contains(got, "teams cannot be read:") {
		t.Fatalf("a broken record:\n%s", cards[0])
	}
	_, cards = shownToFzf(t, cardWorldWith(t, 120, func(h *harness) Memberships {
		m := w.teams(t)(h)
		h.env["CCY_STATE_DIR"] = "state"
		return m
	}))
	if got := flat(cards[0]); !strings.Contains(got, "teams cannot be read:") {
		t.Fatalf("no registry:\n%s", cards[0])
	}
}

// The default source is ccy-teams' own teamchat opener over the owner's seat store: a running
// teamchat session's desired.json, its teams and duties.
func TestTheDefaultTeamsAreReadThroughTheLookup(t *testing.T) {
	h := newHarness(t)
	checkout := filepath.Join(h.root, "home", "src", "project-a")
	if err := os.MkdirAll(checkout, 0o750); err != nil {
		t.Fatal(err)
	}
	h.env["XDG_RUNTIME_DIR"] = filepath.Join(h.root, "run")
	recordOnly(t, h, registry.Record{Name: longSession, Dir: checkout, Launcher: "/l", Prefix: "ccy"})
	store, err := paths.SeatStore(filepath.Join(h.env["HOME"], ".local/state"))
	if err != nil {
		t.Fatal(err)
	}
	d := teamchatDesired(t, 1)
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	rel := strings.TrimPrefix(store.DesiredFile(d.Session), h.root+"/")
	h.write(rel, string(data))
	got, err := h.app.Teams.Of(longSession)
	if err != nil || len(got) != 2 || got[0] != (TeamRole{Team: "team-x", Role: "coordinator"}) ||
		got[1] != (TeamRole{Team: "team-y", Role: "worker"}) {
		t.Fatalf("Of = %+v, %v", got, err)
	}
	if got, err := h.app.Teams.Of("session-b"); len(got) != 0 || err != nil {
		t.Fatalf("a session with no record is in no team: %+v, %v", got, err)
	}
	h.write(rel, "{")
	if _, err := h.app.Teams.Of(longSession); err == nil {
		t.Fatal("a broken record is an error")
	}
	if err = os.Remove(filepath.Join(h.root, rel)); err != nil {
		t.Fatal(err)
	}
	if got, err := h.app.Teams.Of(longSession); len(got) != 0 || err != nil {
		t.Fatalf("a session with no membership is in no team: %+v, %v", got, err)
	}
}

// name66 is a session name 66 columns wide: wider than any line a 60-column terminal holds.
var name66 = "session-a-" + strings.Repeat("x", 47) + "-seat-one"

// The End, Close and Take over questions at 60 columns: the question and its "Yes" row are
// wrapped, never cut, however long the session's name.
func TestTheYesNoQuestionsAreWholeAtSixtyColumns(t *testing.T) {
	if len(name66) != 66 {
		t.Fatalf("name66 is %d long", len(name66))
	}
	for _, tc := range []struct {
		name, golden, yes string
		attached          bool
		answers           []string
	}{
		{"End", "confirm-end-60.golden", "Yes, end '" + name66 + "'", false, []string{"ctrl-x|" + name66, "|EXIT", "|ABORT"}},
		{"Close", "confirm-close-60.golden", "Yes, close '" + name66 + "'", false, []string{"|" + name66, "|Close it:", "|EXIT", "|ABORT"}},
		{"Take over", "confirm-take-over-60.golden", "Yes, take over '" + name66 + "'", true, []string{"ctrl-t|" + name66, "|EXIT", "|ABORT"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.fake.On([]string{"tput", "cols"}, execx.Result{Stdout: []byte("60\n")})
			s := newServer(h)
			spec := name66
			if tc.attached {
				spec += ":/dev/pts/3"
			}
			s.listSessions("/srv/a", spec)
			notInProject(h)
			h.app.Closer = &closingFake{}
			h.app.Teams = &fakeTeams{}
			rig := newPickerRig(h, tc.answers...)
			exitCodeIs(t, h.run(), 0, h)
			if len(rig.args) != len(tc.answers) {
				t.Fatalf("screens %v", rig.argv)
			}
			// The question is the screen before the list comes back.
			header, rows := confirmScreen(t, rig, len(tc.answers)-2)
			got := "header:\n" + header + "\nrows:\n" + strings.Join(rows, "\n\n") + "\n"
			checkGolden(t, tc.golden, got)
			wholeConfirm(t, got, header, tc.name+" "+name66+"?", rows[0], tc.yes)
		})
	}
}

// confirmScreen is a yes/no screen's header and its records; the screen must be cards.
func confirmScreen(t *testing.T, rig *pickerRig, at int) (string, []string) {
	t.Helper()
	if !slices.Contains(rig.args[at], "--read0") {
		t.Fatalf("a yes row wider than the window is not a card: %q", rig.args[at])
	}
	header := ""
	for _, a := range rig.args[at] {
		if hd, ok := strings.CutPrefix(a, "--header="); ok {
			header = strings.TrimSuffix(hd, "\n")
		}
	}
	return header, strings.Split(strings.TrimSuffix(rig.shown[at], "\x00"), "\x00")
}

// wholeConfirm checks a yes/no screen drawn at 60 columns: no line past what the frame leaves,
// the question asked in full, and the yes row whole.
func wholeConfirm(t *testing.T, got, header, question, yesRow, yes string) {
	t.Helper()
	for l := range strings.SplitSeq(got, "\n") {
		if ui.Width(l) > 60-ui.RowChrome {
			t.Errorf("%q is %d wide: past the %d columns the frame leaves", l, ui.Width(l), 60-ui.RowChrome)
		}
	}
	unspaced := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if !strings.Contains(unspaced(header), unspaced(question)) {
		t.Errorf("the question %q is not whole in:\n%s", question, header)
	}
	if unspaced(yesRow) != unspaced(yes) {
		t.Errorf("the yes row %q is not %q whole", yesRow, yes)
	}
}
