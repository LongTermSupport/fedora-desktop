package seatadd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/placeissued"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// renewing is a world whose checkout's pool seats are seats (as the launch's PoolState answers
// them), each placement answering the seat its document names.
type renewing struct {
	*asking
	seats    []seatchoice.Seat
	seatsErr error
	asked    []string
	placings []string
}

func newRenewing(t *testing.T, interactive bool, seats ...seatchoice.Seat) *renewing {
	t.Helper()
	w := &renewing{asking: newAsking(t, ""), seats: seats}
	w.interactive = interactive
	w.answer = func(ui.PickSpec) (ui.Picked, error) {
		return ui.Picked{}, errors.New("a question was asked where none is expected")
	}
	return w
}

func (w *renewing) adder() *Adder {
	a := w.world.adder()
	a.Seats = func(_ context.Context, checkout string, team paths.TeamID, kind string) ([]seatchoice.Seat, error) {
		if checkout != w.checkout {
			w.t.Errorf("seats asked of %s, not the checkout", checkout)
		}
		w.asked = append(w.asked, team.String()+" "+kind)
		return w.seats, w.seatsErr
	}
	a.NowMS = func() int64 { return 1796205600000 }
	a.Place = func(_ context.Context, _ placeissued.Deps, doc io.Reader) (placeissued.Placed, error) {
		data, err := io.ReadAll(doc)
		if err != nil {
			return placeissued.Placed{}, err
		}
		var answer struct {
			Handle string `json:"handle"`
		}
		if err := json.Unmarshal(data, &answer); err != nil {
			return placeissued.Placed{}, err
		}
		w.placings = append(w.placings, answer.Handle)
		if w.placeErr != nil {
			return placeissued.Placed{}, w.placeErr
		}
		name, err := paths.ParseSeatName(answer.Handle)
		if err != nil {
			return placeissued.Placed{}, err
		}
		return placeissued.Placed{Team: alpha(w.t), Seat: name}, nil
	}
	return a
}

func (w *renewing) renew(args ...string) term.ExitCode {
	c := &RenewCmd{Stderr: &w.err, Getwd: func() (string, error) { return w.checkout, nil }, Adder: w.adder()}
	return c.Run(context.Background(), args)
}

func (w *renewing) reissued() []string {
	var handles []string
	for _, argv := range w.sudo.reissues {
		handles = append(handles, argAfter(argv, "--handle"))
	}
	return handles
}

func freeSeat(handle, role string) seatchoice.Seat {
	return seatchoice.Seat{Name: strings.SplitN(strings.SplitN(handle, ".", 2)[1], "+", 2)[0], Handle: handle, Role: role}
}

func heldSeat(handle, role, session string) seatchoice.Seat {
	s := freeSeat(handle, role)
	s.HeldBy = session
	return s
}

const (
	seat1 = "fedora-desktop.1+local.podman"
	seat2 = "fedora-desktop.2+local.podman"
)

// Headless, a renew gives every seat of the kind in this checkout's pool a new credential
// (member reissue through the same issuer an add uses) and places each, the old record replaced:
// no handle is typed, none is shown, and stdout stays empty.
func TestRenewHeadlessRenewsEverySeat(t *testing.T) {
	w := newRenewing(t, false, freeSeat(seat1, "coordinator"), freeSeat(seat2, "worker"))
	if code := w.renew("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if !slices.Equal(w.asked, []string{"alpha podman", "alpha podman", "alpha podman"}) {
		t.Errorf("seats asked %q", w.asked)
	}
	want := []string{paths.AdminBinaryPath, "member", "reissue", "--team", "alpha", "--handle", seat1, "--credential", "password"}
	if len(w.sudo.reissues) != 2 || !slices.Equal(w.sudo.reissues[0], want) || !slices.Equal(w.reissued(), []string{seat1, seat2}) {
		t.Errorf("reissues %q", w.sudo.reissues)
	}
	if !slices.Equal(w.placings, []string{seat1, seat2}) {
		t.Errorf("placed %q", w.placings)
	}
	if len(w.sudo.calls) != 0 || len(w.sudo.lists) != 0 {
		t.Errorf("an add or a list was run: %q %q", w.sudo.calls, w.sudo.lists)
	}
	if w.out.Len() != 0 {
		t.Errorf("stdout %q, want nothing", w.out.String())
	}
	for _, s := range []string{
		"Giving the coordinator of alpha a new credential on this machine...",
		"Giving a worker of alpha a new credential on this machine...",
		"The coordinator of alpha has a new credential.",
		"Launch them here: ccy --teams alpha",
	} {
		if !strings.Contains(w.err.String(), s) {
			t.Errorf("stderr does not say %q:\n%s", s, w.err.String())
		}
	}
	if strings.Contains(w.err.String(), seat1) || strings.Contains(w.err.String(), "1@alpha") {
		t.Errorf("a note names a seat:\n%s", w.err.String())
	}
	w.noSecretShown()
}

// --host renews the checkout's host seats; a team served over a route is renewed over it (the
// served_by route's member serve answers reissue).
func TestRenewHostSeatOverTheRoute(t *testing.T) {
	w := newRenewing(t, false, freeSeat("fedora-desktop.1+local.host", ""))
	w.found, w.route = false, route
	if code := w.renew("alpha", "--host"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if !slices.Equal(w.asked, []string{"alpha host", "alpha host"}) || len(w.sudo.reissues) != 0 {
		t.Errorf("asked %q, sudo reissues %q", w.asked, w.sudo.reissues)
	}
	if !slices.Equal(w.placings, []string{"fedora-desktop.1+local.host"}) {
		t.Errorf("placed %q", w.placings)
	}
	if !strings.Contains(w.err.String(), "on the serving host ("+route+")") || !strings.Contains(w.err.String(), "Launch it here: cc --teams alpha") {
		t.Errorf("stderr:\n%s", w.err.String())
	}
}

// A seat a running session holds is never renewed: its new credential would cut that session
// off. Headless, any held seat refuses the run (78) before anything is reissued, naming the
// session and the way on.
func TestRenewHeadlessRefusesAHeldSeat(t *testing.T) {
	w := newRenewing(t, false, freeSeat(seat1, "worker"), heldSeat(seat2, "coordinator", "ccy-alpha-repo"))
	if code := w.renew("alpha"); code != term.ExitConfig {
		t.Fatalf("exit %d, want 78: %s", code, w.err.String())
	}
	if len(w.sudo.reissues) != 0 || len(w.placings) != 0 {
		t.Errorf("reissued %q, placed %q", w.sudo.reissues, w.placings)
	}
	for _, s := range []string{"the coordinator of alpha is running now in session ccy-alpha-repo", "ccy-teams seats renew alpha"} {
		if !strings.Contains(w.err.String(), s) {
			t.Errorf("stderr does not say %q:\n%s", s, w.err.String())
		}
	}
}

// A seat a session takes while the question waits is not renewed: the seats are read again just
// before each reissue, and one now held refuses the run (78) with nothing reissued.
func TestRenewReadsTheHolderAgainBeforeEachReissue(t *testing.T) {
	w := newRenewing(t, true, freeSeat(seat1, "worker"))
	w.answer = func(s ui.PickSpec) (ui.Picked, error) {
		w.seats = []seatchoice.Seat{heldSeat(seat1, "worker", "ccy-alpha-repo")}
		return row(s.Rows[0])(s)
	}
	if code := w.renew("alpha"); code != term.ExitConfig || !strings.Contains(w.err.String(), "running now in session ccy-alpha-repo") {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if len(w.sudo.reissues) != 0 {
		t.Errorf("reissued %q", w.sudo.reissues)
	}
}

// At a terminal the free seats are asked about in words (seatchoice's rows, never a number or a
// handle), with a row for all of them; a held seat is not offered, and the header says why.
func TestRenewAsksWhichSeat(t *testing.T) {
	w := newRenewing(t, true, freeSeat(seat1, "coordinator"), freeSeat(seat2, "worker"), heldSeat("fedora-desktop.3+local.podman", "worker", "ccy-alpha-repo-3"))
	w.answer = row("A free worker seat of alpha")
	if code := w.renew("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if len(w.specs) != 1 {
		t.Fatalf("asked %d questions", len(w.specs))
	}
	wantRows := []string{"The coordinator of alpha: free, with nothing to resume", "A free worker seat of alpha", "Every free seat of alpha (2)"}
	if !slices.Equal(w.specs[0].Rows, wantRows) {
		t.Errorf("rows %q", w.specs[0].Rows)
	}
	for _, s := range []string{"Give which seat of team alpha in this checkout a new credential?", "1 running now is not offered"} {
		if !strings.Contains(w.specs[0].Header, s) {
			t.Errorf("header lacks %q:\n%s", s, w.specs[0].Header)
		}
	}
	for _, r := range w.specs[0].Rows {
		if strings.Contains(r, "fedora-desktop.") {
			t.Errorf("a row shows a handle: %q", r)
		}
	}
	if !slices.Equal(w.reissued(), []string{seat2}) {
		t.Errorf("reissued %q", w.reissued())
	}
}

// The row for every free seat renews each; leaving the question renews nothing (130).
func TestRenewAllAndLeave(t *testing.T) {
	w := newRenewing(t, true, freeSeat(seat1, ""), freeSeat(seat2, ""))
	w.answer = row("Every free seat of alpha (2)")
	if code := w.renew("alpha"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if !slices.Equal(w.reissued(), []string{seat1, seat2}) {
		t.Errorf("reissued %q", w.reissued())
	}
	left := newRenewing(t, true, freeSeat(seat1, ""))
	left.answer = func(ui.PickSpec) (ui.Picked, error) { return ui.Picked{}, ui.ErrLeave }
	if code := left.renew("alpha"); code != term.ExitCancelled {
		t.Errorf("leave: exit %d, want 130", code)
	}
	if len(left.sudo.reissues) != 0 {
		t.Errorf("leave reissued %q", left.sudo.reissues)
	}
}

// With every seat held, or none at all, there is nothing to renew: 78, naming the way on.
func TestRenewNothingToRenew(t *testing.T) {
	held := newRenewing(t, true, heldSeat(seat1, "", "ccy-alpha-repo"))
	if code := held.renew("alpha"); code != term.ExitConfig || !strings.Contains(held.err.String(), "running now in session ccy-alpha-repo") {
		t.Errorf("all held: exit %d: %s", code, held.err.String())
	}
	none := newRenewing(t, false)
	if code := none.renew("alpha", "--host"); code != term.ExitConfig ||
		!strings.Contains(none.err.String(), "this checkout has no host seat of team alpha") ||
		!strings.Contains(none.err.String(), "ccy-teams seats add alpha --host") {
		t.Errorf("none: exit %d: %s", code, none.err.String())
	}
	if len(held.sudo.reissues)+len(none.sudo.reissues) != 0 {
		t.Error("a seat was reissued")
	}
}

// The answer for another handle than the one asked is refused, and nothing is placed; a
// placement that fails after the reissue is S28's in words: the seat has a new credential that
// is not placed, and a renew again gives it another.
func TestRenewFailures(t *testing.T) {
	other := newRenewing(t, false, freeSeat(seat1, ""))
	other.sudo.reissueRes = execx.Result{Stdout: []byte(issuedAnswer(seat2) + "\n")}
	if code := other.renew("alpha"); code != term.ExitFailure || len(other.placings) != 0 {
		t.Errorf("another handle: exit %d, placed %q", code, other.placings)
	}
	other.noSecretShown()
	failed := newRenewing(t, false, freeSeat(seat1, "worker"), freeSeat(seat2, ""))
	failed.placeErr = errors.New("the seat store is busy")
	if code := failed.renew("alpha"); code != term.ExitFailure {
		t.Errorf("not placed: exit %d", code)
	}
	if !slices.Equal(failed.reissued(), []string{seat1}) {
		t.Errorf("went on after a failed placement: %q", failed.reissued())
	}
	for _, s := range []string{
		"a worker of alpha was given a new credential but it could not be placed here: the seat store is busy",
		"Run ccy-teams seats renew alpha again; it gives the seat another",
	} {
		if !strings.Contains(failed.err.String(), s) {
			t.Errorf("stderr does not say %q:\n%s", s, failed.err.String())
		}
	}
	if strings.Contains(failed.err.String(), seat1) {
		t.Errorf("the refusal names the handle:\n%s", failed.err.String())
	}
	listed := newRenewing(t, false)
	listed.seatsErr = errors.New("team alpha is removed")
	if code := listed.renew("alpha"); code != term.ExitFailure || !strings.Contains(listed.err.String(), "team alpha is removed") {
		t.Errorf("seats error: exit %d: %s", code, listed.err.String())
	}
}

// A team removed, or served nowhere this machine knows, is refused as an add refuses it (78).
func TestRenewRefusesATeamNotServed(t *testing.T) {
	w := newRenewing(t, false, freeSeat(seat1, ""))
	w.found = false
	if code := w.renew("alpha"); code != term.ExitConfig || !strings.Contains(w.err.String(), "served_by") {
		t.Errorf("exit %d: %s", code, w.err.String())
	}
}

func TestRenewUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"alpha", "beta"}, {"alpha", "--human-text"}, {"no such team!"}} {
		w := newRenewing(t, false)
		if code := w.renew(args...); code != term.ExitUsage || !strings.Contains(w.err.String(), "ccy-teams seats renew <team> [--host]") {
			t.Errorf("%q: exit %d: %s", args, code, w.err.String())
		}
	}
}
