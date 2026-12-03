package teams

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatadd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// `ccy-teams seats add` is dispatched to the seat add verb, wired with every seam.
func TestDispatchSeatsAdd(t *testing.T) {
	h := newHarness(t)
	c := h.app.SeatAdd
	if c == nil || c.Getwd == nil || c.Adder == nil || c.Adder.Where == nil || c.Adder.Origin == nil ||
		c.Adder.Site == nil || c.Adder.Issuer == nil || c.Adder.SSH == nil || c.Adder.HostVars == "" || c.Adder.Place == nil ||
		c.Adder.Interactive == nil || c.Adder.Pick == nil {
		t.Fatalf("seats add is not wired: %+v", c)
	}
	// Plan 00269 S38: a team declared served_by is a teamchat launch; alpha has no teamchat entry.
	h.WriteHostVars(t, teamtest.HostVarsAlpha)
	if h.app.System.Served == nil {
		t.Fatal("the launch's served_by reader is not wired")
	}
	alpha, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if served, servedErr := h.app.System.Served(alpha); servedErr != nil || served {
		t.Errorf("alpha, no teamchat entry: served %v, %v", served, servedErr)
	}
	// Register R5: a launch with no free seat adds one through the same adder.
	if h.app.Chooser.Teamchat == nil || h.app.Chooser.Teamchat.NewSeat == nil {
		t.Fatal("the chooser's NewSeat is not wired, so a bare --teams <team> with no free seat ends at 78")
	}
	if code := h.app.Run([]string{"seats", "add"}); code != term.ExitUsage {
		t.Fatalf("exit %d, want 64: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.ErrOut.String(), "ccy-teams seats add <team>") {
		t.Errorf("stderr %q", h.ErrOut.String())
	}
}

// fakeIssuer records the seat it is asked to issue and answers a document naming seat 1 of the
// prefix asked, which the fake placement reads back.
type fakeIssuer struct{ asked []seatadd.Issue }

func (f *fakeIssuer) Issue(_ context.Context, is seatadd.Issue) ([]byte, error) {
	f.asked = append(f.asked, is)
	h, ok := is.Prefix.Numbered(1)
	if !ok {
		return nil, errors.New("no seat 1 under " + is.Prefix.String())
	}
	return json.Marshal(map[string]string{"handle": h.String()})
}

// Reissue is never reached here: the list names no seat to recover.
func (f *fakeIssuer) Reissue(context.Context, paths.TeamID, proto.Handle) ([]byte, error) {
	return nil, errors.New("no seat was offered to recover")
}

// List answers no seat under the prefix asked, so nothing is lost.
func (f *fakeIssuer) List(_ context.Context, team paths.TeamID, pre proto.Prefix) ([]byte, error) {
	return json.Marshal(map[string]any{"v": 1, "team": team.String(), "prefix": pre.String(), "members": []any{}})
}

// Register R5, through the App: a bare `choose-teams --type=podman <team>` on a teamchat team
// with no seat in this checkout runs the wired seatadd.Adder (its issue and placement faked), for
// the working directory's checkout, and the launch's payload is the new seat alone: the adder's
// notes reach stderr, never stdout.
func TestChooseTeamsAddsASeatThroughTheRealAdder(t *testing.T) {
	const team = "lts-v2"
	h := newHarness(t)
	teamtest.Interactive(t, h.World)
	h.On("git rev-parse --is-inside-work-tree", "true\n", 0)
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	h.On("git remote get-url origin", "git@github.com:example-org/proj.git\n", 0)
	h.WriteHostVars(t, teamtest.HostVarsAlpha)
	if err := os.MkdirAll(h.Checkout(), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(h.Checkout())
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	v2 := func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{Origin: status.OriginV2}, true, nil
	}
	h.app.System.Status = v2
	adder := h.app.SeatAdd.Adder
	issuer := &fakeIssuer{}
	var origins []string
	var placed []string
	adder.Where = func(paths.TeamID) (system.Where, error) { return system.Where{Here: true}, nil }
	adder.Issuer = issuer
	adder.Origin = func(_ context.Context, dir string) (string, error) {
		origins = append(origins, dir)
		return "git@github.com:example-org/proj.git", nil
	}
	adder.Site = func() (string, error) { return "", nil }
	adder.Place = func(_ context.Context, _ placeissued.Deps, doc io.Reader) (placeissued.Placed, error) {
		data, readErr := io.ReadAll(doc)
		if readErr != nil {
			return placeissued.Placed{}, readErr
		}
		var answer struct{ Handle string }
		if err := json.Unmarshal(data, &answer); err != nil {
			return placeissued.Placed{}, err
		}
		placed = append(placed, answer.Handle)
		name, parseErr := paths.ParseSeatName(answer.Handle)
		return placeissued.Placed{Seat: name}, parseErr
	}

	if code := h.app.Run([]string{"choose-teams", "--type=podman", team}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "1@"+team+"\n" {
		t.Fatalf("stdout %q, want the seat alone", h.Out.String())
	}
	if len(origins) != 1 || filepath.Clean(origins[0]) != filepath.Clean(wd) {
		t.Fatalf("the checkout asked of git: %v, want the working directory %s", origins, wd)
	}
	if len(issuer.asked) != 1 || issuer.asked[0].Prefix.String() != "proj+local.podman" || placed[0] != "proj.1+local.podman" || len(placed) != 1 {
		t.Fatalf("issued %+v, placed %v", issuer.asked, placed)
	}
	for _, note := range []string{"Issuing a new seat of team " + team + " on this machine", "Seat 1@" + team + " is in this checkout's pool", "This ccy launch takes seat 1@" + team + "."} {
		if !strings.Contains(h.ErrOut.String(), note) {
			t.Errorf("stderr lacks %q: %s", note, h.ErrOut.String())
		}
	}
	if strings.Contains(h.ErrOut.String(), "Launch it here") {
		t.Errorf("an automatic add tells the person to launch what is launching: %s", h.ErrOut.String())
	}
}

// lostIssuer lists one enrolled seat no pool here holds (seat 3 of the prefix asked), and gives
// it a new credential when asked; it never issues a new one.
type lostIssuer struct{ issued, reissued []string }

func (f *lostIssuer) Issue(_ context.Context, is seatadd.Issue) ([]byte, error) {
	f.issued = append(f.issued, is.Prefix.String())
	return nil, errors.New("a new seat was issued instead of the lost one recovered")
}

func (f *lostIssuer) Reissue(_ context.Context, _ paths.TeamID, h proto.Handle) ([]byte, error) {
	f.reissued = append(f.reissued, h.String())
	return json.Marshal(map[string]string{"handle": h.String()})
}

func (f *lostIssuer) List(_ context.Context, team paths.TeamID, pre proto.Prefix) ([]byte, error) {
	h, ok := pre.Numbered(3)
	if !ok {
		return nil, errors.New("no seat 3 under " + pre.String())
	}
	return json.Marshal(map[string]any{"v": 1, "team": team.String(), "prefix": pre.String(), "members": []any{
		map[string]any{"handle": h.String(), "state": "enrolled", "enrolled_ms": 1796205600000, "last_login_ms": nil},
	}})
}

// Plan 00269 Task 4.1, through the App: the launch's seat picker, finding no seat of the team in
// this checkout, goes to the wired adder, which offers the seat this checkout used before in
// words (S31) at the launch's heading; "Recover that seat" gives it a new credential and places
// it, and the launch takes it. No new seat is issued, and the question shows no handle.
func TestChooseTeamsRecoversALostSeatThroughTheRealAdder(t *testing.T) {
	const team = "lts-v2"
	w := teamtest.New(t)
	// The terminal comes first, so the wired adder's question is asked on it.
	console := teamtest.Interactive(t, w)
	h := harness{World: w, app: Wire(w.Host)}
	h.On("git rev-parse --is-inside-work-tree", "true\n", 0)
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	h.On("git remote get-url origin", "git@github.com:example-org/proj.git\n", 0)
	h.WriteHostVars(t, teamtest.HostVarsAlpha)
	if err := os.MkdirAll(h.Checkout(), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(h.Checkout())
	h.app.System.Status = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{Origin: status.OriginV2}, true, nil
	}
	adder := h.app.SeatAdd.Adder
	issuer := &lostIssuer{}
	var placed []string
	adder.Where = func(paths.TeamID) (system.Where, error) { return system.Where{Here: true}, nil }
	adder.Issuer = issuer
	adder.Origin = func(context.Context, string) (string, error) { return "git@github.com:example-org/proj.git", nil }
	adder.Site = func() (string, error) { return "", nil }
	adder.Place = func(_ context.Context, _ placeissued.Deps, doc io.Reader) (placeissued.Placed, error) {
		data, readErr := io.ReadAll(doc)
		if readErr != nil {
			return placeissued.Placed{}, readErr
		}
		var answer struct{ Handle string }
		if err := json.Unmarshal(data, &answer); err != nil {
			return placeissued.Placed{}, err
		}
		placed = append(placed, answer.Handle)
		name, parseErr := paths.ParseSeatName(answer.Handle)
		return placeissued.Placed{Seat: name}, parseErr
	}
	console.Script.Fzf = []string{"|Recover that seat"}

	if code := h.app.Run([]string{"choose-teams", "--type=podman", team}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if h.Out.String() != "3@"+team+"\n" {
		t.Fatalf("stdout %q, want the recovered seat alone", h.Out.String())
	}
	if len(issuer.issued) != 0 || len(issuer.reissued) != 1 || issuer.reissued[0] != "proj.3+local.podman" ||
		len(placed) != 1 || placed[0] != "proj.3+local.podman" {
		t.Fatalf("issued %v, reissued %v, placed %v", issuer.issued, issuer.reissued, placed)
	}
	// Each row's tag (after the tab) is the picker's own key, never shown.
	var shown []string
	for _, row := range console.Script.Rows[0] {
		shown = append(shown, strings.SplitN(row, "\t", 2)[0])
	}
	if len(console.Script.Rows) != 1 || !slices.Equal(shown, []string{"Recover that seat", "Add a new seat", "Exit"}) {
		t.Fatalf("the question's rows: %q", console.Script.Rows)
	}
	if heading := console.Script.Headings[0]; !strings.Contains(heading, "Team "+team) {
		t.Errorf("the question is not under the launch's heading: %q", heading)
	}
	if header := teamtest.Flat(console.HeaderOf(0)); strings.Contains(header, "proj.3") ||
		!strings.Contains(header, "its credential is not on this machine") {
		t.Errorf("the question: %q", header)
	}
}
