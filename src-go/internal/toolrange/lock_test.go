package toolrange_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

func entry(t *testing.T, version string) toolrange.Entry {
	t.Helper()
	v, err := releasever.ParseVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	return toolrange.Entry{Version: v, Commit: commitA, KeyID: "SHA256:x", Sums: map[string]string{"tool": sum([]byte(version))}}
}

func writeLock(l toolrange.Lock, path string) error {
	text, err := l.Text()
	if err != nil {
		return err
	}
	return os.WriteFile(path, text, 0o600)
}

func must(t *testing.T, s toolrange.State, err error) toolrange.State {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// at is a state's versions: confirmed, pending, previous, then those held back.
func at(s toolrange.State) string {
	out := []string{}
	for _, e := range []*toolrange.Entry{s.Confirmed, s.Pending, s.Previous} {
		if e == nil {
			out = append(out, "-")
			continue
		}
		out = append(out, e.Version.String())
	}
	for _, v := range s.Held {
		out = append(out, "held "+v.String())
	}
	return strings.Join(out, " ")
}

func wantAt(t *testing.T, s toolrange.State, want string) {
	t.Helper()
	if got := at(s); got != want {
		t.Fatalf("%s, want %s", got, want)
	}
}

func TestAnUpdateIsPendingUntilItIsConfirmed(t *testing.T) {
	var s toolrange.State
	next, err := s.Propose(entry(t, "0.1.79"))
	s = must(t, next, err)
	wantAt(t, s, "- 0.1.79 -")
	next, err = s.Confirm()
	s = must(t, next, err)
	next, err = s.Propose(entry(t, "0.1.80"))
	s = must(t, next, err)
	wantAt(t, s, "0.1.79 0.1.80 -")
	if _, err = s.Propose(entry(t, "0.1.81")); !errors.Is(err, toolrange.ErrPending) {
		t.Fatalf("a second pending entry: %v", err)
	}
	wantAt(t, s.Drop(), "0.1.79 - -")
	next, err = s.Confirm()
	s = must(t, next, err)
	wantAt(t, s, "0.1.80 - 0.1.79")
	if _, err = s.Confirm(); !errors.Is(err, toolrange.ErrNothing) {
		t.Fatalf("nothing pending: %v", err)
	}
}

// Going back holds the version that was left, or the next update would install it again.
func TestARollbackGoesBackOneAndHoldsTheVersionLeft(t *testing.T) {
	now, before := entry(t, "0.1.80"), entry(t, "0.1.79")
	s := toolrange.State{Confirmed: &now, Previous: &before}
	next, err := s.RollBack()
	s = must(t, next, err)
	wantAt(t, s, "0.1.80 0.1.79 0.1.79 held 0.1.80")
	wantAt(t, s.Drop(), "0.1.80 - 0.1.79")
	next, err = s.Confirm()
	s = must(t, next, err)
	wantAt(t, s, "0.1.79 - - held 0.1.80")
	if _, err = s.RollBack(); !errors.Is(err, toolrange.ErrNothing) {
		t.Fatalf("nothing to go back to: %v", err)
	}
	wantAt(t, s.Hold(now.Version), "0.1.79 - - held 0.1.80")
	wantAt(t, s.Release(now.Version), "0.1.79 - -")
}

func TestAHeldVersionIsNotChosenAndDoesNotStepTheHostDown(t *testing.T) {
	w := newWorld()
	for _, v := range []string{"0.1.78", "0.1.79", "0.1.80"} {
		w.publish(spec{version: v})
	}
	got, err := resolve(w, row(t, "^0.1.79", "0.1.80"), nil)
	wantChosen(t, got, err, "0.1.79")
	on := toolrange.Entry{Version: got.Chosen.Version, Sums: got.Chosen.Sums}
	s := toolrange.State{Confirmed: &on, Held: []releasever.Version{entry(t, "0.1.80").Version}}
	got, err = resolve(w, row(t, "^0.1.72"), s.Locked())
	wantChosen(t, got, err, "0.1.79")
	s.Held = append(s.Held, on.Version)
	got, err = resolve(w, row(t, "^0.1.72"), s.Locked())
	wantChosen(t, got, err, "0.1.79")
	// The holds stay when the locked version is a bad one, and on a host with none.
	got, err = resolve(w, row(t, "^0.1.72", "0.1.79"), s.Locked())
	wantChosen(t, got, err, "0.1.78")
	s.Confirmed = nil
	got, err = resolve(w, row(t, "^0.1.72"), s.Locked())
	wantChosen(t, got, err, "0.1.78")
}

func TestTheLockFileReadsBackWhatWasWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock.json")
	empty, err := toolrange.ReadLock(path)
	if err != nil || len(empty) != 0 {
		t.Fatalf("a host with no lock yet: %v %v", empty, err)
	}
	now, before := entry(t, "0.1.80"), entry(t, "0.1.79")
	want := toolrange.Lock{"ccy": {Confirmed: &now, Previous: &before, Held: []releasever.Version{{Major: 0, Minor: 1, Patch: 81}}}}
	if err = writeLock(want, path); err != nil {
		t.Fatal(err)
	}
	got, err := toolrange.ReadLock(path)
	if err != nil || at(got["ccy"]) != "0.1.80 - 0.1.79 held 0.1.81" || got["ccy"].Confirmed.Sums["tool"] != now.Sums["tool"] {
		t.Fatalf("%v %v", got, err)
	}
}

func TestADamagedLockIsRefused(t *testing.T) {
	good := `{"ccy":{"confirmed":{"version":"0.1.80","commit":"` + commitA + `","key":"k","sums":{"tool":"` + sum(nil) + `"}}}}`
	path := filepath.Join(t.TempDir(), "lock.json")
	read := func(text string) error {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := toolrange.ReadLock(path)
		return err
	}
	if err := read(good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"cut short":       {`}}}}`, ``},
		"more after it":   {`}}}}`, `}}}}{}`},
		"unknown field":   {`"key"`, `"kee":"k","key"`},
		"null":            {good, `null`},
		"no version":      {`"version":"0.1.80",`, ``},
		"not a version":   {`0.1.80`, `0.1`},
		"a short commit":  {commitA, "aaaa"},
		"no key":          {`"key":"k"`, `"key":""`},
		"no sums":         {`{"tool":"` + sum(nil) + `"}`, `{}`},
		"a sum too short": {sum(nil), "ab"},
		"a sum of a path": {`"tool"`, `"../tool"`},
	} {
		text := strings.Replace(good, change[0], change[1], 1)
		if text == good {
			t.Fatalf("%s: the change did not apply", name)
		}
		if err := read(text); !errors.Is(err, toolrange.ErrLock) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := read(""); !errors.Is(err, toolrange.ErrLock) {
		t.Errorf("an empty file is not a host with no lock: %v", err)
	}
}
