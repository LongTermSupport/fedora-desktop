package sessions

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/duty"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

var updateGolden = flag.Bool("update", false, "rewrite the picker's golden screens in testdata/")

// longSession is a seat's session name as long as a team seat's container name runs: past 60
// columns, so no row of a narrow terminal holds it whole.
var longSession = "session-a-" + strings.Repeat("x", 48) + "-seat-one"

// fakeTeams is a Memberships of a test: each session's teams, or the error reading them gives.
type fakeTeams struct {
	teams map[string][]TeamSeat
	errs  map[string]error
	asked []string
}

func (f *fakeTeams) Of(session string) ([]TeamSeat, error) {
	f.asked = append(f.asked, session)
	return f.teams[session], f.errs[session]
}

// twoTeams is the long session as a coordinator in one team and a worker in another.
func twoTeams() *fakeTeams {
	return &fakeTeams{teams: map[string][]TeamSeat{longSession: {
		{Team: "team-x", Seat: "1", Role: "coordinator"},
		{Team: "team-y", Seat: "2", Role: "worker"},
	}}}
}

// cardWorld is the picker over two sessions at a terminal cols wide: the long one in a container
// on net-a with token-a and key-a, open in another terminal, and session-b with no container.
func cardWorld(t *testing.T, cols int, teams Memberships) *pickerRig {
	t.Helper()
	h := newHarness(t)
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
		"team-x: seat 1 (coordinator)", "team-y: seat 2 (worker)",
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
	teams := &fakeTeams{teams: map[string][]TeamSeat{
		longSession: {{Team: "team-z", Seat: "9", Role: "worker"}, {Team: "team-x", Seat: "1", Role: "coordinator"}},
		"session-b": {{Team: "team-y", Seat: "3", Role: ""}},
	}}
	_, cards := shownToFzf(t, cardWorld(t, 120, teams))
	if strings.Join(teams.asked, ",") != longSession+",session-b" {
		t.Fatalf("asked %v", teams.asked)
	}
	first := strings.Split(cards[0], "\n")
	if len(first) < 4 || flat(first[2]) != "team-z: seat 9 (worker)" || flat(first[3]) != "team-x: seat 1 (coordinator)" {
		t.Fatalf("the long session's teams:\n%s", cards[0])
	}
	if !strings.Contains(flat(cards[1]), " team-y: seat 3 (role not recorded) ") {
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

// The default source is the session's teamchat membership record in the owner's seat store,
// desired.json: its teams, seats and duties.
func TestTheDefaultTeamsAreReadFromTheSeatStore(t *testing.T) {
	h := newHarness(t)
	name, err := paths.ParseSessionName(longSession)
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(filepath.Join(h.env["HOME"], ".local/state"))
	if err != nil {
		t.Fatal(err)
	}
	teamX, err := paths.ParseTeamID("team-x")
	if err != nil {
		t.Fatal(err)
	}
	teamY, err := paths.ParseTeamID("team-y")
	if err != nil {
		t.Fatal(err)
	}
	d := state.Desired{
		Session: name, Generation: 1, WrittenMS: 1, Farewell: []state.Farewell{}, Inbound: state.InboundAccept,
		Seats: []state.DesiredSeat{{Team: teamX, Seat: "1", Duty: duty.Coordinator}, {Team: teamY, Seat: "2", Duty: duty.Worker}},
	}
	data, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	rel := strings.TrimPrefix(store.DesiredFile(name), h.root+"/")
	h.write(rel, string(data))
	got, err := h.app.Teams.Of(longSession)
	if err != nil || len(got) != 2 || got[0] != (TeamSeat{Team: "team-x", Seat: "1", Role: "coordinator"}) ||
		got[1] != (TeamSeat{Team: "team-y", Seat: "2", Role: "worker"}) {
		t.Fatalf("Of = %+v, %v", got, err)
	}
	if got, err := h.app.Teams.Of("session-b"); len(got) != 0 || err != nil {
		t.Fatalf("a session with no record is in no team: %+v, %v", got, err)
	}
	h.write(rel, "{")
	if _, err := h.app.Teams.Of(longSession); err == nil {
		t.Fatal("a broken record is an error")
	}
}
