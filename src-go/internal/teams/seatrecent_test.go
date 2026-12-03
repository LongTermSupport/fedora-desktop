package teams

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

const (
	recentNowMS  = int64(1_793_000_000_000)
	recentBootMS = recentNowMS - 3_600_000
	recentHome   = "/home/<user>"
	recentTop    = recentHome + "/projects/proj"
	minuteMS     = int64(60_000)
)

var errRecent = errors.New("the store cannot be read")

// errPickLater is a first pass that only reads the rows the picker is given.
var errPickLater = errors.New("only the rows are read")

// recentRig is `seats recent` over a fake pool: team alpha has a podman coordinator that ran two
// hours ago, a podman seat never run and a host worker that ran ten minutes ago; team beta a
// podman seat a running session holds and one held by a session from before this boot.
type recentRig struct {
	c           *SeatRecent
	out, errOut bytes.Buffer
	exec        *execx.Fake
	specs       []ui.PickSpec
	heads       []ui.Heading
	pickTag     string
	pickErr     error
	poolErr     error
	lastRanErr  error
	bootErr     error
	checkoutErr error
	interactive bool
	pool        map[string][]seatchoice.Seat
	lastRan     map[string]int64
	prompts     map[string]string
}

func recentSeat(name, kind, role string) seatchoice.Seat {
	return seatchoice.Seat{Name: name, Handle: "proj." + name + "+local." + kind, Role: role}
}

func newRecentRig() *recentRig {
	r := &recentRig{exec: &execx.Fake{}, interactive: true}
	liveHeld := recentSeat("1", seatchoice.KindPodman, "worker")
	liveHeld.HeldBy, liveHeld.HeldSinceMS, liveHeld.Live = "proj-beta-1", recentBootMS+minuteMS, true
	stopped := recentSeat("2", seatchoice.KindPodman, "coordinator")
	stopped.HeldBy, stopped.HeldSinceMS = "proj-beta-2", recentBootMS-minuteMS
	r.pool = map[string][]seatchoice.Seat{
		"alpha/" + seatchoice.KindPodman: {recentSeat("1", seatchoice.KindPodman, "coordinator"), recentSeat("2", seatchoice.KindPodman, "worker")},
		"alpha/" + seatchoice.KindHost:   {recentSeat("3", seatchoice.KindHost, "worker")},
		"beta/" + seatchoice.KindPodman:  {liveHeld, stopped},
	}
	r.lastRan = map[string]int64{
		"alpha/1": recentNowMS - 120*minuteMS, "alpha/3": recentNowMS - 10*minuteMS,
		"beta/1": recentNowMS - 1440*minuteMS, "beta/2": recentNowMS - 3*1440*minuteMS,
	}
	r.prompts = map[string]string{"alpha/1": "fix the build"}
	r.c = &SeatRecent{
		Stdout: &r.out, Stderr: &r.errOut,
		Checkout: func(context.Context) (string, error) { return recentTop, r.checkoutErr },
		Home:     recentHome,
		Teams:    func() ([]string, error) { return []string{"alpha", "beta"}, nil },
		Pool: func(team, kind string) ([]seatchoice.Seat, error) {
			return slices.Clone(r.pool[team+"/"+kind]), r.poolErr
		},
		LastRan: func(checkout, team, seat string) (int64, string, error) {
			if checkout != recentTop {
				return 0, "", errors.New("asked of another checkout: " + checkout)
			}
			return r.lastRan[team+"/"+seat], r.prompts[team+"/"+seat], r.lastRanErr
		},
		NowMS:       func() int64 { return recentNowMS },
		BootMS:      func() (int64, error) { return recentBootMS, r.bootErr },
		Interactive: func() bool { return r.interactive },
		Choose: func(_ context.Context, h ui.Heading, spec ui.PickSpec) (ui.Picked, error) {
			r.specs, r.heads = append(r.specs, spec), append(r.heads, h)
			if r.pickErr != nil {
				return ui.Picked{}, r.pickErr
			}
			i := slices.Index(spec.Tags, r.pickTag)
			if i < 0 {
				return ui.Picked{}, errors.New("the test picked a tag not offered: " + r.pickTag)
			}
			return ui.Picked{Row: spec.Rows[i], Tag: r.pickTag}, nil
		},
		Exec: r.exec,
	}
	return r
}

// spec is the one picker shown.
func (r *recentRig) spec(t *testing.T) ui.PickSpec {
	t.Helper()
	if len(r.specs) != 1 {
		t.Fatalf("pickers shown: %d, want 1; stderr %q", len(r.specs), r.errOut.String())
	}
	return r.specs[0]
}

// choosing runs the command once to read the rows, then sets the pick to the row that says words
// and clears what the first run left.
func (r *recentRig) choosing(t *testing.T, words string) {
	t.Helper()
	r.pickErr = errPickLater
	r.c.Run(context.Background(), nil)
	spec := r.spec(t)
	i := slices.IndexFunc(spec.Rows, func(row string) bool { return strings.Contains(row, words) })
	if i < 0 {
		t.Fatalf("no row says %q: %q", words, spec.Rows)
	}
	r.pickTag, r.pickErr = spec.Tags[i], nil
	r.specs, r.heads = nil, nil
	r.out.Reset()
	r.errOut.Reset()
}

// noSeatToType holds rule project_seat_number_text: nothing printed names a seat to type.
func (r *recentRig) noSeatToType(t *testing.T) {
	t.Helper()
	texts := []string{r.out.String(), r.errOut.String()}
	for _, spec := range r.specs {
		texts = append(texts, spec.Rows...)
	}
	for _, text := range texts {
		if strings.Contains(text, "@") || strings.Contains(text, "+local.") {
			t.Fatalf("a seat to type was printed: %q", text)
		}
	}
}

// B.8: the seats that last ran here, of both kinds, newest first, in words with their launcher;
// a seat that never ran here is not listed.
func TestSeatsRecentListsTheSeatsThatRanHereNewestFirst(t *testing.T) {
	r := newRecentRig()
	r.pickErr = ui.ErrLeave
	if code := r.c.Run(context.Background(), nil); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut.String())
	}
	want := []string{
		"A worker of alpha: last ran 10 minutes ago · cc, on this machine",
		`The coordinator of alpha: last ran 2 hours ago, "fix the build" · ccy, in a container`,
		"Running now in session proj-beta-1 (a worker of beta): re-attach it · ccy, in a container",
		"Not running, held by session proj-beta-2 (the coordinator of beta): restore it · ccy, in a container",
	}
	if rows := r.spec(t).Rows; !slices.Equal(rows, want) {
		t.Fatalf("rows\n%q\nwant\n%q", rows, want)
	}
	if got := strings.Join(r.heads[0].Crumbs, " "); !strings.Contains(got, "Recent seats") {
		t.Fatalf("heading crumbs %q name no screen", got)
	}
	if len(r.exec.Execs()) != 0 {
		t.Fatalf("leaving the list started %v", r.exec.Execs())
	}
	r.noSeatToType(t)
}

// B.8: a free seat chosen is resumed by its own launcher in the checkout, by --teams with the
// seat, whose plain launch resumes the recorded conversation.
func TestSeatsRecentResumesAChosenSeatWithItsOwnLauncher(t *testing.T) {
	for _, tc := range []struct{ words, launcher, ref string }{
		{"coordinator of alpha", "ccy", "1@alpha"},
		{"worker of alpha", "cc", "3@alpha"},
	} {
		r := newRecentRig()
		r.choosing(t, tc.words)
		if code := r.c.Run(context.Background(), nil); code != term.ExitOK {
			t.Fatalf("%s: exit %d: %s", tc.words, code, r.errOut.String())
		}
		execs := r.exec.Execs()
		if len(execs) != 1 {
			t.Fatalf("%s: execs %v", tc.words, execs)
		}
		got := execs[0]
		if got.Name != tc.launcher || !slices.Equal(got.Args, []string{"--teams", tc.ref}) || got.Dir != recentTop {
			t.Fatalf("%s: exec %s %q in %q", tc.words, got.Name, got.Args, got.Dir)
		}
		if !strings.Contains(r.errOut.String(), "Resuming ") || !strings.Contains(r.errOut.String(), tc.words+" with "+tc.launcher+" in ~/projects/proj") {
			t.Fatalf("%s: stderr %q says not what is resumed", tc.words, r.errOut.String())
		}
		r.noSeatToType(t)
	}
}

// B.8 and S11: a held seat is not resumed; choosing it says its re-attach (running) or its
// restore (not running), and starts nothing.
func TestSeatsRecentNeverResumesAHeldSeat(t *testing.T) {
	for _, tc := range []struct{ words, says, not string }{
		{"proj-beta-1", "attach it with: ", "restore proj-beta-2"},
		{"proj-beta-2", "ccy-sessions restore proj-beta-2", "attach it with: "},
	} {
		r := newRecentRig()
		r.choosing(t, tc.words)
		if code := r.c.Run(context.Background(), nil); code != term.ExitBusy {
			t.Fatalf("%s: exit %d, want %d (held): %s", tc.words, code, term.ExitBusy, r.errOut.String())
		}
		if len(r.exec.Execs()) != 0 {
			t.Fatalf("%s: a held seat started %v", tc.words, r.exec.Execs())
		}
		if !strings.Contains(r.errOut.String(), tc.says) || strings.Contains(r.errOut.String(), tc.not) {
			t.Fatalf("%s: stderr %q, want %q and not %q", tc.words, r.errOut.String(), tc.says, tc.not)
		}
		r.noSeatToType(t)
	}
}

func TestSeatsRecentWithNothingRunHereSaysHowToStart(t *testing.T) {
	r := newRecentRig()
	r.lastRan = map[string]int64{}
	if code := r.c.Run(context.Background(), nil); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut.String())
	}
	if len(r.specs) != 0 || len(r.exec.Execs()) != 0 {
		t.Fatalf("nothing to resume, yet pickers %d execs %v", len(r.specs), r.exec.Execs())
	}
	for _, want := range []string{"No seat has run in this checkout (~/projects/proj) yet", "ccy --teams <team>", "cc --teams <team>"} {
		if !strings.Contains(r.errOut.String(), want) {
			t.Fatalf("stderr %q lacks %q", r.errOut.String(), want)
		}
	}
	r.noSeatToType(t)
}

// With no terminal nobody can choose: the list is printed, in words, and nothing starts.
func TestSeatsRecentWithNoTerminalPrintsTheList(t *testing.T) {
	r := newRecentRig()
	r.interactive = false
	if code := r.c.Run(context.Background(), nil); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut.String())
	}
	if len(r.specs) != 0 || len(r.exec.Execs()) != 0 {
		t.Fatalf("no terminal, yet pickers %d execs %v", len(r.specs), r.exec.Execs())
	}
	lines := strings.Split(strings.TrimSuffix(r.out.String(), "\n"), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "A worker of alpha: last ran 10 minutes ago") {
		t.Fatalf("stdout %q", r.out.String())
	}
	if !strings.Contains(r.errOut.String(), "at a terminal") {
		t.Fatalf("stderr %q does not say how to resume one", r.errOut.String())
	}
	r.noSeatToType(t)
}

func TestSeatsRecentFailuresStartNothing(t *testing.T) {
	for name, spoil := range map[string]func(*recentRig){
		"pool":     func(r *recentRig) { r.poolErr = errRecent },
		"last ran": func(r *recentRig) { r.lastRanErr = errRecent },
		"boot":     func(r *recentRig) { r.bootErr = errRecent },
		"checkout": func(r *recentRig) { r.checkoutErr = errRecent },
		"teams":    func(r *recentRig) { r.c.Teams = func() ([]string, error) { return nil, errRecent } },
		"picker":   func(r *recentRig) { r.pickErr = flow.Leave(term.ExitFailure) },
	} {
		r := newRecentRig()
		spoil(r)
		code := r.c.Run(context.Background(), nil)
		if code != term.ExitFailure || len(r.exec.Execs()) != 0 {
			t.Fatalf("%s: exit %d execs %v", name, code, r.exec.Execs())
		}
		if name != "picker" && !strings.Contains(r.errOut.String(), errRecent.Error()) {
			t.Fatalf("%s: stderr %q does not say why", name, r.errOut.String())
		}
	}
}

func TestSeatsRecentALaunchThatCannotStartIsAFailure(t *testing.T) {
	r := newRecentRig()
	r.choosing(t, "coordinator of alpha")
	r.exec.ExecError(&execx.NotInstalledError{Name: "ccy"})
	if code := r.c.Run(context.Background(), nil); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.errOut.String(), "ccy is not installed") {
		t.Fatalf("stderr %q", r.errOut.String())
	}
}

func TestSeatsRecentTakesNoArguments(t *testing.T) {
	r := newRecentRig()
	if code := r.c.Run(context.Background(), []string{"alpha"}); code != term.ExitUsage {
		t.Fatalf("exit %d", code)
	}
	if len(r.specs) != 0 || !strings.Contains(r.errOut.String(), "takes no arguments") {
		t.Fatalf("pickers %d stderr %q", len(r.specs), r.errOut.String())
	}
}

// `ccy-teams seats recent` is dispatched to it, wired to the real pool, conversations and launcher.
func TestDispatchSeatsRecent(t *testing.T) {
	h := newHarness(t)
	r := h.app.SeatRecent
	if r == nil || r.Checkout == nil || r.Teams == nil || r.Pool == nil || r.LastRan == nil || r.NowMS == nil ||
		r.BootMS == nil || r.Interactive == nil || r.Choose == nil || r.Exec == nil {
		t.Fatalf("seats recent is not wired: %+v", r)
	}
	r.Teams = func() ([]string, error) { return nil, nil }
	r.Checkout = func(context.Context) (string, error) { return recentTop, nil }
	if code := h.app.Run([]string{"seats", "recent"}); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.ErrOut.String(), "No seat has run in this checkout") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}
