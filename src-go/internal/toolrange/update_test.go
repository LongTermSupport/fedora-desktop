package toolrange_test

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

var errPlay = errors.New("the play failed")

// host records the plays and probes run, and what the lock file said while each ran.
type host struct {
	t           *testing.T
	path        string
	did         []string
	failInstall []string // versions whose play fails
	failProbe   []string
}

func (h *host) step(what string, e toolrange.Entry, fail []string) error {
	h.t.Helper()
	l, err := toolrange.ReadLock(h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.did = append(h.did, what+" "+e.Version.String()+" ("+at(l["teamchat"])+")")
	if slices.Contains(fail, e.Version.String()) {
		return errPlay
	}
	return nil
}

func (h *host) Install(_ context.Context, steps []toolrange.Step) error {
	h.t.Helper()
	if len(steps) != 1 || steps[0].Tool != "teamchat" {
		h.t.Fatalf("asked to install %+v", steps)
	}
	return h.step("install", steps[0].Entry, h.failInstall)
}

func (h *host) WriteLock(_ context.Context, path string, l toolrange.Lock) error {
	return writeLock(l, path)
}

func (h *host) Probe(_ context.Context, _ string, e toolrange.Entry) error {
	return h.step("probe", e, h.failProbe)
}

func (h *host) want(state string, steps ...string) {
	h.t.Helper()
	if got, want := strings.Join(h.did, "\n"), strings.Join(steps, "\n"); got != want {
		h.t.Errorf("did:\n%s\nwant:\n%s", got, want)
	}
	l, err := toolrange.ReadLock(h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	wantAt(h.t, l["teamchat"], state)
	h.did = nil
}

// on is a host with the given confirmed version ("" for none) and an updater for it.
func on(t *testing.T, w *world, version string) (*host, toolrange.Updater) {
	t.Helper()
	h := &host{t: t, path: filepath.Join(t.TempDir(), "lock.json")}
	u := toolrange.Updater{Resolver: toolrange.Resolver{Source: w, Verifier: fakeVerifier{}}, Host: h, Path: h.path}
	if version != "" {
		got, err := resolve(w, row(t, "^"+version), nil)
		if err != nil {
			t.Fatal(err)
		}
		e := got.Chosen.Entry()
		if err := writeLock(toolrange.Lock{"teamchat": {Confirmed: &e}}, h.path); err != nil {
			t.Fatal(err)
		}
	}
	return h, u
}

func TestAnUpdateInstallsProbesAndConfirms(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	h, u := on(t, w, "0.1.79")
	w.publish(spec{version: "0.1.80"})
	w.publish(spec{version: "0.1.81", sumsKey: otherKey})
	got, err := u.Update(context.Background(), row(t, "^0.1.72"))
	if err != nil || !got.Changed || len(got.Refused) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	h.want("0.1.80 - 0.1.79", "install 0.1.80 (0.1.79 0.1.80 -)", "probe 0.1.80 (0.1.79 0.1.80 -)")
	got, err = u.Update(context.Background(), row(t, "^0.1.72"))
	if err != nil || got.Changed {
		t.Fatalf("a second run: %+v %v", got, err)
	}
	h.want("0.1.80 - 0.1.79")
}

func TestAFailedPlayOrProbePutsTheOldVersionBack(t *testing.T) {
	for name, set := range map[string]func(*host){
		"play":  func(h *host) { h.failInstall = []string{"0.1.80"} },
		"probe": func(h *host) { h.failProbe = []string{"0.1.80"} },
	} {
		w := newWorld()
		w.publish(spec{version: "0.1.79"})
		h, u := on(t, w, "0.1.79")
		w.publish(spec{version: "0.1.80"})
		set(h)
		_, err := u.Update(context.Background(), row(t, "^0.1.72"))
		if !errors.Is(err, errPlay) || errors.Is(err, toolrange.ErrBroken) {
			t.Fatalf("%s: %v", name, err)
		}
		steps := []string{"install 0.1.80 (0.1.79 0.1.80 -)", "install 0.1.79 (0.1.79 0.1.79 -)", "probe 0.1.79 (0.1.79 0.1.79 -)"}
		if name == "probe" {
			steps = slices.Insert(steps, 1, "probe 0.1.80 (0.1.79 0.1.80 -)")
		}
		h.want("0.1.79 - -", steps...)
	}
}

// The lock then still shows an unfinished change, and the next run tries the old version again.
func TestAFailureToGoBackNamesBothVersions(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	h, u := on(t, w, "0.1.79")
	w.publish(spec{version: "0.1.80"})
	h.failInstall = []string{"0.1.80", "0.1.79"}
	_, err := u.Update(context.Background(), row(t, "^0.1.72"))
	if !errors.Is(err, toolrange.ErrBroken) || !strings.Contains(err.Error(), "0.1.80") || !strings.Contains(err.Error(), "0.1.79") {
		t.Fatalf("%v", err)
	}
	h.want("0.1.79 0.1.79 -", "install 0.1.80 (0.1.79 0.1.80 -)", "install 0.1.79 (0.1.79 0.1.79 -)")
	h.failInstall = nil
	if err := u.RollBack(context.Background(), row(t, "^0.1.72")); err != nil {
		t.Fatal(err)
	}
	h.want("0.1.79 - -", "install 0.1.79 (0.1.79 0.1.79 -)", "probe 0.1.79 (0.1.79 0.1.79 -)")
}

// The first install has nothing to go back to: it fails, and the host stays without the tool.
func TestAFailedFirstInstallLeavesNoEntry(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.80"})
	h, u := on(t, w, "")
	h.failInstall = []string{"0.1.80"}
	if _, err := u.Update(context.Background(), row(t, "^0.1.72")); !errors.Is(err, errPlay) {
		t.Fatalf("%v", err)
	}
	h.want("- - -", "install 0.1.80 (- 0.1.80 -)")
}

// A run cut short left 0.1.80 pending, perhaps half installed. The confirmed version goes back on
// before anything else is tried.
func TestARunCutShortIsSettledFirst(t *testing.T) {
	acts := map[string]func(toolrange.Updater) error{
		"update": func(u toolrange.Updater) error {
			_, err := u.Update(context.Background(), row(t, "^0.1.72"))
			return err
		},
		"rollback": func(u toolrange.Updater) error { return u.RollBack(context.Background(), row(t, "^0.1.72")) },
	}
	for _, name := range slices.Sorted(maps.Keys(acts)) {
		w := newWorld()
		w.publish(spec{version: "0.1.79"})
		h, u := on(t, w, "0.1.79")
		l, err := toolrange.ReadLock(h.path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := l["teamchat"].Propose(entry(t, "0.1.80"))
		l["teamchat"] = must(t, s, err)
		if err := writeLock(l, h.path); err != nil {
			t.Fatal(err)
		}
		if err := acts[name](u); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h.want("0.1.79 - -", "install 0.1.79 (0.1.79 0.1.79 -)", "probe 0.1.79 (0.1.79 0.1.79 -)")
	}
}

func TestARollbackGoesBackAndTheNextUpdateStaysThere(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	h, u := on(t, w, "0.1.79")
	w.publish(spec{version: "0.1.80"})
	if _, err := u.Update(context.Background(), row(t, "^0.1.72")); err != nil {
		t.Fatal(err)
	}
	h.did = nil
	if err := u.RollBack(context.Background(), row(t, "^0.1.72")); err != nil {
		t.Fatal(err)
	}
	h.want("0.1.79 - - held 0.1.80", "install 0.1.79 (0.1.80 0.1.79 0.1.79 held 0.1.80)", "probe 0.1.79 (0.1.80 0.1.79 0.1.79 held 0.1.80)")
	if got, err := u.Update(context.Background(), row(t, "^0.1.72")); err != nil || got.Changed {
		t.Fatalf("%+v %v", got, err)
	}
	h.want("0.1.79 - - held 0.1.80")
	if err := u.RollBack(context.Background(), row(t, "^0.1.72")); !errors.Is(err, toolrange.ErrNothing) {
		t.Fatalf("%v", err)
	}
}

// The entry before may have been banned since: a rollback does not put it back.
func TestARollbackDoesNotGoBackToAVersionNoLongerAllowed(t *testing.T) {
	good := row(t, "^0.1.72")
	revoked := good
	revoked.ReleaseKeys = []string{otherKey}
	for says, r := range map[string]toolrange.Row{
		"on the except list": row(t, "^0.1.72", "0.1.79"),
		"below the range":    row(t, "^0.1.80"),
		"no longer listed":   revoked,
	} {
		w := newWorld()
		w.publish(spec{version: "0.1.79"})
		h, u := on(t, w, "0.1.79")
		w.publish(spec{version: "0.1.80"})
		if _, err := u.Update(context.Background(), good); err != nil {
			t.Fatal(err)
		}
		h.did = nil
		if err := u.RollBack(context.Background(), r); !errors.Is(err, toolrange.ErrNotAllowed) || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", says, err)
		}
		h.want("0.1.80 - 0.1.79")
	}
}

func TestARefusedRunLeavesTheHostAlone(t *testing.T) {
	w := newWorld()
	w.publish(spec{version: "0.1.79"})
	h, u := on(t, w, "0.1.79")
	w.listErr = errNetwork
	if _, err := u.Update(context.Background(), row(t, "^0.1.72")); !errors.Is(err, errNetwork) {
		t.Fatalf("%v", err)
	}
	h.want("0.1.79 - -")
}

// A first lock made from the pin names some of the files. They are compared; the signed entry then
// takes its place, with nothing installed.
func TestAnEntryFromThePinIsReplacedByTheSignedOne(t *testing.T) {
	cases := map[string]struct {
		file, sum string
		want      error
	}{
		"the same file":   {"teamchat-linux-amd64", sum([]byte("binary 0.1.79")), nil},
		"another file":    {"teamchat-linux-amd64", sum([]byte("else")), toolrange.ErrResummed},
		"not in the sums": {"teamchat-linux-riscv", sum([]byte("binary 0.1.79")), toolrange.ErrResummed},
	}
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		tc := cases[name]
		w := newWorld()
		w.publish(spec{version: "0.1.79"})
		h, u := on(t, w, "")
		pinned := entry(t, "0.1.79")
		pinned.KeyID, pinned.Sums = toolrange.LegacyPin, map[string]string{tc.file: tc.sum}
		if err := writeLock(toolrange.Lock{"teamchat": {Confirmed: &pinned}}, h.path); err != nil {
			t.Fatal(err)
		}
		got, err := u.Update(context.Background(), row(t, "^0.1.72"))
		if !errors.Is(err, tc.want) || got.Signed != (tc.want == nil) || got.Changed {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
		h.want("0.1.79 - -")
		l, err := toolrange.ReadLock(h.path)
		if err != nil {
			t.Fatal(err)
		}
		if signed := l["teamchat"].Confirmed.KeyID != toolrange.LegacyPin; signed != (tc.want == nil) {
			t.Errorf("%s: the key is now %s", name, l["teamchat"].Confirmed.KeyID)
		}
	}
}
