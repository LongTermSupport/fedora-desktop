package seatdecl

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
)

// world is a checkout with teamchat pool seats of team alpha under a scratch state home.
type world struct {
	checkout string
	env      map[string]string
	status   func(paths.TeamID) (status.Record, bool, error)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{checkout: t.TempDir(), env: map[string]string{"HOME": t.TempDir(), "XDG_STATE_HOME": t.TempDir()}}
	w.status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil }
	if err := os.Mkdir(filepath.Join(w.checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) check() Check {
	return Check{Getenv: func(k string) string { return w.env[k] }, Status: func(id paths.TeamID) (status.Record, bool, error) { return w.status(id) }}
}

// seat places pool seat handle of team alpha in the checkout.
func (w *world) seat(t *testing.T, handle string) {
	t.Helper()
	state, err := paths.StateHome(w.env["HOME"], w.env["XDG_STATE_HOME"])
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(w.checkout)
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(resolved)
	if err != nil {
		t.Fatal(err)
	}
	id, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	name, err := paths.ParseSeatName(handle)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.PoolSeat(key, id, name).Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (w *world) rec(prefix, teams string) registry.Record {
	args := []string{"--teams", teams}
	if prefix == "cc" {
		args = append(args, "--bus")
	}
	return registry.Record{Name: prefix + "-x", Dir: w.checkout, Prefix: prefix, Args: args}
}

// Refusal is the one seat check a restore and the seat sweep both ask (Plan 00266 Task B.2, and
// the review of dc38de486..f40849da3): each --teams seat must be one of the checkout's pool seats
// of the record's kind (podman for ccy, host for cc).
func TestRefusalJudgesEachSeatByThePoolAndTheKind(t *testing.T) {
	w := newWorld(t)
	w.seat(t, "repo.1+site.podman")
	w.seat(t, "repo.2+site.host")
	for _, c := range []struct {
		name, prefix, teams, why, says string
	}{
		{"declared podman seat", "ccy", "1@alpha", "", ""},
		{"team alone with a podman seat", "ccy", "alpha", "", ""},
		{"declared host seat for cc", "cc", "2@alpha", "", ""},
		{"host seat for ccy", "ccy", "2@alpha", WhyWrongKind, "its seat 2@alpha is a host seat (repo.2+site.host)"},
		{"podman seat for cc", "cc", "1@alpha", WhyWrongKind, "its seat 1@alpha is a podman seat"},
		{"undeclared seat", "ccy", "9@alpha", WhyNotDeclared, "its seat 9@alpha is not one of this checkout's seats of team alpha (it has: 1, 2)"},
		{"agent-bus team", "ccy", "1@beta", "", ""},
	} {
		why, says, err := w.check().Refusal(w.rec(c.prefix, c.teams))
		if err != nil || why != c.why || !strings.Contains(says, c.says) || (c.says == "") != (says == "") {
			t.Errorf("%s: why %q says %q err %v; want %q, %q", c.name, why, says, err, c.why, c.says)
		}
	}
}

// A record with no --teams, or launched without the bus, is not judged; a team with a status
// record but no pool seat here is seat-not-declared.
func TestRefusalOfRecordsWithNoPoolSeats(t *testing.T) {
	w := newWorld(t)
	for name, rec := range map[string]registry.Record{
		"no teams":     {Name: "ccy-x", Dir: w.checkout, Prefix: "ccy"},
		"cc no bus":    {Name: "cc-x", Dir: w.checkout, Prefix: "cc"},
		"ccy no bus":   {Name: "ccy-x", Dir: w.checkout, Prefix: "ccy", Args: []string{"--teams", "1@alpha", "--no-bus"}},
		"other prefix": {Name: "zz-x", Dir: w.checkout, Prefix: "zz", Args: []string{"--teams", "1@alpha"}},
	} {
		if why, says, err := w.check().Refusal(rec); why != "" || says != "" || err != nil {
			t.Errorf("%s: %q %q %v", name, why, says, err)
		}
	}
	w.status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, true, nil }
	why, says, err := w.check().Refusal(w.rec("ccy", "1@alpha"))
	if err != nil || why != WhyNotDeclared || !strings.Contains(says, "this checkout has no seat of team alpha") {
		t.Errorf("a status record and no pool seat: %q %q %v", why, says, err)
	}
}

// Two distinct sessions of one checkout and launcher naming one seat (the review of
// 781325d5f..bc60ad1b0, finding 1): an earlier record whose name is one the seat naming gives
// today (a second launch, a restorable session not yet restored, one still starting) is no
// earlier name, nor is a team named alone, whose name the seat naming never changed.
func TestTwoSessionsOfOneSeatAreNoRename(t *testing.T) {
	w := newWorld(t)
	later := w.rec("ccy", "1@alpha")
	later.Name = "ccy-alpha-proj-1-2"
	for name, earlierName := range map[string]string{
		"first copy":  "ccy-alpha-proj-1",
		"by its role": "ccy-alpha-proj-coordinator",
	} {
		earlier := w.rec("ccy", "1@alpha")
		earlier.Name = earlierName
		if got, err := Renamed(later, earlier, "1", "alpha"); err != nil || got {
			t.Errorf("%s: %v %v, want no rename", name, got, err)
		}
	}
	alone := w.rec("ccy", "alpha")
	alone.Name = "ccy-proj"
	if got, err := Renamed(later, alone, "1", "alpha"); err != nil || got {
		t.Errorf("a team named alone: %v %v, want no rename", got, err)
	}
}

// Renamed (Plan 00266 Task B.5): a session is another's earlier name when both records are of
// the same launcher in the same checkout (its path resolved), both name the seat, and the earlier
// record's name predates the seat naming (sessionname N8); any other pair is not, and a checkout
// that cannot be resolved is an error.
func TestRenamedIsTheSameLauncherCheckoutAndSeat(t *testing.T) {
	w := newWorld(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(w.checkout, link); err != nil {
		t.Fatal(err)
	}
	later := w.rec("ccy", "1@alpha,2@beta")
	for name, c := range map[string]struct {
		earlier registry.Record
		want    bool
	}{
		"same seat":      {w.rec("ccy", "1@alpha"), true},
		"team alone":     {w.rec("ccy", "alpha"), false},
		"through a link": {registry.Record{Name: "ccy-o", Dir: link, Prefix: "ccy", Args: []string{"--teams", "1@alpha"}}, true},
		"other seat":     {w.rec("ccy", "3@alpha"), false},
		"other launcher": {w.rec("cc", "1@alpha"), false},
		"other checkout": {registry.Record{Name: "ccy-o", Dir: t.TempDir(), Prefix: "ccy", Args: []string{"--teams", "1@alpha"}}, false},
		"no teams":       {registry.Record{Name: "ccy-o", Dir: w.checkout, Prefix: "ccy"}, false},
	} {
		got, err := Renamed(later, c.earlier, "1", "alpha")
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
	gone := w.rec("ccy", "1@alpha")
	gone.Dir = filepath.Join(w.checkout, "gone")
	if _, err := Renamed(later, gone, "1", "alpha"); err == nil {
		t.Errorf("a checkout that cannot be resolved: no error")
	}
	if got, err := Renamed(later, w.rec("ccy", "1@alpha"), "9", "alpha"); err != nil || got {
		t.Errorf("a seat the later record does not name: %v %v", got, err)
	}
}

// What cannot be read is an error naming the seats, never a verdict: the restore refuses on it
// and the sweep keeps the seat.
func TestRefusalThatCannotBeJudgedIsAnError(t *testing.T) {
	w := newWorld(t)
	w.status = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{}, false, errors.New("status unreadable")
	}
	why, says, err := w.check().Refusal(w.rec("ccy", "1@alpha"))
	if err == nil || why != "" || says != "" || !strings.Contains(err.Error(), "its seats 1@alpha could not be judged: status unreadable") {
		t.Errorf("status unreadable: %q %q %v", why, says, err)
	}
	w.status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, false, nil }
	w.seat(t, "not-a-handle")
	if why, _, err := w.check().Refusal(w.rec("ccy", "1@alpha")); err == nil || why != "" || !strings.Contains(err.Error(), "pool seat not-a-handle of team alpha is not a seat handle") {
		t.Errorf("a pool seat that is no handle: %q %v", why, err)
	}
	gone := w.rec("ccy", "1@alpha")
	gone.Dir = filepath.Join(w.checkout, "gone")
	if why, _, err := w.check().Refusal(gone); err == nil || why != "" {
		t.Errorf("checkout gone: %q %v", why, err)
	}
}
