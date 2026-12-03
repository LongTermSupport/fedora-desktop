package seatsweep

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/sweep"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// bootS is this boot's start in the judge's tests, Unix seconds; a hold since_ms below
// bootS*1000 predates it.
const bootS = 1_800_000_000

// refusals is the judge's restore seam: a record named in refused is refused with that error,
// and every record asked is counted.
type refusals struct {
	refused map[string]string
	failed  error
	asked   []string
}

func (r *refusals) record(n paths.SessionName) (registry.Record, error) {
	return registry.Record{Name: n.String(), Prefix: "cc"}, nil
}

func (r *refusals) refusal(rec registry.Record) (string, error) {
	r.asked = append(r.asked, rec.Name)
	if why := r.refused[rec.Name]; why != "" {
		return why, nil
	}
	return "", r.failed
}

func (w *world) judge(r *refusals) Judge {
	return Judge{Store: w.store, Boot: func() (int64, error) { return bootS, nil }, Record: r.record, Refusal: r.refusal}
}

// keeper makes the session's seat lock of the team: held (its keeper runs) while the test runs,
// or left free (the run that held it ended).
func (w *world) keeper(session, team string, running bool) {
	w.t.Helper()
	lock := w.store.SessionSeat(mustSession(w.t, session), mustTeam(w.t, team)).Lock()
	w.write(lock, "")
	if !running {
		return
	}
	f, err := os.OpenFile(lock, os.O_RDWR, 0)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() {
		if err := f.Close(); err != nil {
			w.t.Error(err)
		}
	})
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		w.t.Fatal(err)
	}
}

func heldSince(t *testing.T, team, name, session string, sinceMS int64) seat.Holding {
	t.Helper()
	return seat.Holding{
		Seat:     seat.Seat{Team: mustTeam(t, team), Name: mustSeat(t, name)},
		Record:   seat.HeldRecord{V: 1, Session: mustSession(t, session), SinceMS: sinceMS},
		Complete: true,
	}
}

// Plan 00266 Task B.4: a holding is stranded only when all three hold: its hold predates this
// boot, its session's keeper is not running, and a restore refuses its record. A session still
// starting this boot (B.7's gap), one running now, and one a restore would start keep the seat.
func TestJudgeStrandsOnlyAnEarlierBootsHoldWithNoKeeperAndARefusedRecord(t *testing.T) {
	const refused = "its directory is not there"
	before, after := int64(bootS*1000-1), int64(bootS*1000)
	for _, tc := range []struct {
		name    string
		since   int64
		keeper  string
		refuse  bool
		want    bool
		planned bool
	}{
		{name: "earlier boot, no lock, refused", since: before, keeper: "none", refuse: true, want: true, planned: true},
		{name: "earlier boot, ended, refused", since: before, keeper: "ended", refuse: true, want: true, planned: true},
		{name: "this boot", since: after, keeper: "none", refuse: true},
		{name: "keeper running", since: before, keeper: "running", refuse: true},
		{name: "a restore starts it", since: before, keeper: "none", planned: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			r := &refusals{refused: map[string]string{}}
			if tc.refuse {
				r.refused["s1"] = refused
			}
			if tc.keeper != "none" {
				w.keeper("s1", "ops", tc.keeper == "running")
			}
			why, got, err := w.judge(r).Stranded(t.Context(), heldSince(t, "ops", "repo.1+site.podman", "s1", tc.since))
			if err != nil || got != tc.want {
				t.Fatalf("Stranded = %q, %v, %v; want %v", why, got, err, tc.want)
			}
			if got && (!strings.Contains(why, refused) || !strings.Contains(why, "has not run since this boot")) {
				t.Errorf("why %q", why)
			}
			if (len(r.asked) > 0) != tc.planned {
				t.Errorf("the restore was asked %v", r.asked)
			}
		})
	}
}

// What the judge cannot tell (the boot time, the record) is its error, never a stranding.
func TestJudgeErrorsAreNeverAStranding(t *testing.T) {
	w := newWorld(t)
	boom := errors.New("boom")
	h := heldSince(t, "ops", "repo.1+site.podman", "s1", 1)
	j := w.judge(&refusals{})
	j.Boot = func() (int64, error) { return 0, boom }
	if _, got, err := j.Stranded(t.Context(), h); !errors.Is(err, boom) || got {
		t.Errorf("boot: %v %v", got, err)
	}
	j = w.judge(&refusals{})
	j.Record = func(paths.SessionName) (registry.Record, error) { return registry.Record{}, boom }
	if _, got, err := j.Stranded(t.Context(), h); !errors.Is(err, boom) || got {
		t.Errorf("record: %v %v", got, err)
	}
	j = w.judge(&refusals{failed: boom})
	if _, got, err := j.Stranded(t.Context(), h); !errors.Is(err, boom) || got {
		t.Errorf("restore could not tell: %v %v", got, err)
	}
}

// RestoreRefusal is a refusal only of what stays until a person acts: a directory that no longer
// exists, a prefix no launcher has, words a restore never replays, and conversation.StartPlan's
// definite refusals. A conversation record that cannot be read is an error, never a refusal, so
// the sweep keeps the seat and says why.
func TestRestoreRefusalIsOnlyADefiniteRefusal(t *testing.T) {
	getenv := func(k string) string { return map[string]string{"HOME": t.TempDir()}[k] }
	refusal := RestoreRefusal(getenv, func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil })
	checkout := gitDir(t)
	gone := filepath.Join(checkout, "gone")
	for name, rec := range map[string]registry.Record{
		"directory gone":   {Name: "ccy-a", Dir: gone, Prefix: "ccy"},
		"unknown prefix":   {Name: "zz-a", Dir: checkout, Prefix: "zz"},
		"no conversation":  {Name: "ccy-a", Dir: checkout, Prefix: "ccy"},
		"not a checkout":   {Name: "ccy-a", Dir: t.TempDir(), Prefix: "ccy", FreshIfNoConversation: true},
		"token not a name": {Name: "ccy-a", Dir: checkout, Prefix: "ccy", FreshIfNoConversation: true, Args: []string{"--token", "/x/y.token"}},
	} {
		why, err := refusal(rec)
		if err != nil || why == "" {
			t.Errorf("%s: %q, %v", name, why, err)
		}
	}
	if why, err := refusal(registry.Record{Name: "ccy-a", Dir: checkout, Prefix: "ccy", FreshIfNoConversation: true}); why != "" || err != nil {
		t.Errorf("a restorable record: %q, %v", why, err)
	}
	unreadable := registry.Record{Name: "ccy-b", Dir: gitDir(t), Prefix: "ccy"}
	if err := os.MkdirAll(filepath.Join(membership.SessionDir(unreadable.Dir, unreadable.Name), conversation.File), 0o700); err != nil {
		t.Fatal(err)
	}
	if why, err := refusal(unreadable); err == nil || why != "" {
		t.Errorf("unreadable: %q, %v", why, err)
	}
}

// RestoreRefusal asks the restore's own seat check (seatdecl): a record whose seats its checkout
// does not declare is refused, as `ccy-sessions restore` refuses it, and seats that cannot be
// judged are an error, so the seat is kept (Plan 00266 review of dc38de486..f40849da3).
func TestRestoreRefusalAsksTheRestoresSeatCheck(t *testing.T) {
	env := map[string]string{"HOME": t.TempDir(), "XDG_STATE_HOME": t.TempDir()}
	getenv := func(k string) string { return env[k] }
	rec := registry.Record{Name: "ccy-a", Dir: gitDir(t), Prefix: "ccy", FreshIfNoConversation: true, Args: []string{"--teams", "1@alpha"}}
	teamchat := func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, true, nil }
	why, err := RestoreRefusal(getenv, teamchat)(rec)
	if err != nil || !strings.Contains(why, "this checkout has no seat of team alpha") {
		t.Errorf("undeclared seat: %q, %v", why, err)
	}
	unreadable := func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{}, false, errors.New("status unreadable")
	}
	if why, err := RestoreRefusal(getenv, unreadable)(rec); err == nil || why != "" {
		t.Errorf("seats not judged: %q, %v", why, err)
	}
}

// gitDir is a fresh checkout: a directory holding .git.
func gitDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// `seats sweep` releases a stranded seat, with its notice, and says why on its line.
func TestSweepReleasesAStrandedSeatAndSaysWhy(t *testing.T) {
	w := newWorld(t)
	stranded := w.hold(w.key("/work/a"), "ops", "repo.1+site.podman", "s1")
	kept := w.hold(w.key("/work/a"), "dev", "repo.2+site.podman", "s2")
	w.live["s1"], w.live["s2"] = true, true
	r := &refusals{refused: map[string]string{"s1": "its checkout is gone"}}
	w.cmd.Stranded = func(paths.Store) sweep.Stranded { return w.judge(r) }
	if code := w.run("sweep"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}
	if exists(t, stranded.Held()) || !exists(t, kept.Held()) {
		t.Fatalf("held/: stranded %v kept %v", exists(t, stranded.Held()), exists(t, kept.Held()))
	}
	want := "released seat repo.1+site.podman of team ops (session s1): its session has not run since this boot began"
	if !strings.HasPrefix(w.out.String(), want) || !strings.Contains(w.out.String(), "its checkout is gone") {
		t.Fatalf("stdout %q", w.out.String())
	}
}
