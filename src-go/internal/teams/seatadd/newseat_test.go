package seatadd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// launchWorld is a launch in a checkout with no seat of team alpha, which the host_vars declare
// served_by the route; answer is the person's pick, or the error leaving it gives.
type launchWorld struct {
	*world
	asked   []ui.PickSpec
	heading []ui.Heading
	answer  string
	pickErr error
	said    []string
}

func newLaunchWorld(t *testing.T, interactive bool) *launchWorld {
	t.Helper()
	w := &launchWorld{world: newWorld(t)}
	w.found, w.route, w.placeAs = false, route, "fedora-desktop.1+local.podman"
	return w.withTerminal(interactive)
}

func (w *launchWorld) withTerminal(interactive bool) *launchWorld {
	w.interactive = interactive
	w.pick = func(_ context.Context, h ui.Heading, s ui.PickSpec) (ui.Picked, error) {
		w.heading, w.asked = append(w.heading, h), append(w.asked, s)
		return ui.Picked{Row: w.answer}, w.pickErr
	}
	return w
}

func (w *launchWorld) launch() (string, term.ExitCode) {
	newSeat := w.adder().NewSeat(func() (string, error) { return w.checkout, nil }, func(s string) { w.said = append(w.said, s) })
	return newSeat(context.Background(), "alpha", "podman")
}

// SPEC-seat-add S37, S38: at a terminal, a launch with no seat of a team served elsewhere asks
// before issuing, in words, with the two named rows; "Fetch a seat" fetches and places it.
func TestNewSeatAsksBeforeFetchingFromTheServingHost(t *testing.T) {
	w := newLaunchWorld(t, true)
	w.answer = "Fetch a seat"
	got, code := w.launch()
	if code != term.ExitOK || got != "1@alpha" {
		t.Fatalf("%q %d; said %q", got, code, w.said)
	}
	if len(w.asked) != 1 || !slices.Equal(w.asked[0].Rows, []string{"Fetch a seat", "Cancel"}) ||
		!strings.Contains(w.asked[0].Header, "This checkout has no seat of team alpha. Fetch one from the serving host (serve-host)?") {
		t.Fatalf("asked %+v", w.asked)
	}
	if crumbs := w.heading[0].Crumbs; !slices.Equal(crumbs, []string{"New session", "Team alpha"}) {
		t.Errorf("heading %q", crumbs)
	}
	if n := len(w.remote.fake.Calls()); n != 4 {
		t.Errorf("%d ssh commands, want the check, the probe, the list and the issue", n)
	}
}

// Cancel, or leaving the question, is 130 with nothing issued.
func TestNewSeatCancelIssuesNothing(t *testing.T) {
	for _, tc := range []struct {
		answer string
		err    error
	}{{"Cancel", nil}, {"", ui.ErrLeave}} {
		w := newLaunchWorld(t, true)
		w.answer, w.pickErr = tc.answer, tc.err
		if _, code := w.launch(); code != term.ExitCancelled {
			t.Errorf("%q %v: exit %d, want 130", tc.answer, tc.err, code)
		}
		if len(w.remote.fake.Calls()) != 0 || w.placed != nil {
			t.Error("a seat was issued after a cancel")
		}
	}
	w := newLaunchWorld(t, true)
	w.pickErr = errors.New("fzf broke")
	if _, code := w.launch(); code != term.ExitFailure {
		t.Errorf("a question that failed: exit %d, want 1", code)
	}
}

// S38 headless: refused 78 naming the command that asks; nothing is asked or issued.
func TestNewSeatHeadlessRefusesNamingTheCommandThatAsks(t *testing.T) {
	w := newLaunchWorld(t, false)
	if _, code := w.launch(); code != term.ExitConfig {
		t.Fatalf("exit %d, want 78", code)
	}
	if !strings.Contains(strings.Join(w.said, "\n"), "ccy-teams seats add alpha") {
		t.Errorf("said %q", w.said)
	}
	if len(w.asked) != 0 || len(w.remote.fake.Calls()) != 0 {
		t.Error("a headless launch asked or issued")
	}
}

// A team served here is added as before, with no question, at a terminal or not.
func TestNewSeatAsksNothingForATeamServedHere(t *testing.T) {
	w := newLaunchWorld(t, true)
	w.found, w.placeAs = true, ""
	if _, code := w.launch(); code != term.ExitOK {
		t.Fatalf("exit %d; said %q", code, w.said)
	}
	if len(w.asked) != 0 {
		t.Errorf("asked %+v", w.asked)
	}
}
