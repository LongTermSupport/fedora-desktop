package toolrange_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

// probing is a pair whose probe says what the host's files are.
type probing struct {
	*pair
	says error
}

func (p probing) Probe(ctx context.Context, tool string, e toolrange.Entry) error {
	if e.KeyID == toolrange.LegacyPin {
		return p.says
	}
	return p.pair.Probe(ctx, tool, e)
}

// pinned is a host with no lock, on ccy 0.1.5 and teamchat 0.1.79 from the pins; the releases of
// both are out, and says is what its files are.
func pinned(t *testing.T, says error) *pair {
	t.Helper()
	p := started(t)
	l, err := toolrange.ReadLock(p.u.Path)
	if err != nil {
		t.Fatal(err)
	}
	p.u.Pins = map[string]toolrange.Entry{}
	for tool, s := range l {
		e := *s.Confirmed
		e.KeyID = toolrange.LegacyPin
		p.u.Pins[tool] = e
	}
	if err := os.Remove(p.u.Path); err != nil {
		t.Fatal(err)
	}
	p.u.Host = probing{p, says}
	return p
}

func TestAHostOnThePinsUpdatesFromThem(t *testing.T) {
	p := pinned(t, nil)
	p.run("status").want(t, term.ExitOK, "ccy: 0.1.5, from the pin", "teamchat: 0.1.79, from the pin")
	if _, err := os.Stat(p.u.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("status wrote a lock: %v", err)
	}
	p.run("update").want(t, term.ExitOK, "ccy 0.1.6: installed", "teamchat 0.1.80: installed")
	p.did = nil
	p.want("0.1.6 - 0.1.5", "0.1.80 - 0.1.79")
	// From here the lock is what counts, whatever the pins say.
	p.run("status").want(t, term.ExitOK, "ccy: 0.1.6, signed by", "teamchat: 0.1.80, signed by")
	p.run("rollback", "ccy").want(t, term.ExitOK, "ccy: 0.1.5", "teamchat: 0.1.79")
}

func TestAHostWithoutThePinnedToolsHasNone(t *testing.T) {
	p := pinned(t, fs.ErrNotExist)
	p.run("status").want(t, term.ExitOK, "ccy: not on this host")
	p.run("update").want(t, term.ExitOK)
	p.want("- - -", "- - -")
}

func TestFilesThatAreNotThePinnedOnesStopEveryVerb(t *testing.T) {
	for _, verb := range []string{"status", "check", "update"} {
		p := pinned(t, toolrange.ErrProbe)
		p.run(verb).want(t, term.ExitFailure, "not the pinned 0.1.5", "run its play first")
		p.want("- - -", "- - -")
	}
}

// Only a tool with none of its programs is absent: one of two is a broken install, whatever the
// other one holds.
func TestAHalfInstalledToolIsNotAnAbsentOne(t *testing.T) {
	for name, tc := range map[string]struct {
		gone   []string
		other  string // a program with other bytes
		absent bool
	}{
		"both gone":                {[]string{teamchatAdmin, teamchatFront}, "", true},
		"one gone":                 {[]string{teamchatAdmin}, "", false},
		"one gone, the other else": {[]string{teamchatFront}, teamchatAdmin, false},
	} {
		r := newRig(t)
		e := r.putTeamchat()
		if tc.other != "" {
			if err := os.WriteFile(filepath.Join(r.m.Files, tc.other), []byte("else"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, path := range tc.gone {
			if err := os.Remove(filepath.Join(r.m.Files, path)); err != nil {
				t.Fatal(err)
			}
		}
		err := r.m.Probe(context.Background(), "teamchat", e)
		if errors.Is(err, fs.ErrNotExist) != tc.absent || errors.Is(err, toolrange.ErrProbe) == tc.absent {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The two real pins are whole entries, and one that is not is refused.
func TestThePinsOfThisCheckoutAreEntries(t *testing.T) {
	const checkout = "../../.."
	pins, err := toolrange.ReadPins(checkout)
	if err != nil {
		t.Fatal(err)
	}
	ccy, teamchat := pins["ccy"], pins["teamchat"]
	if ccy.With["teamchat"] != teamchat.Version || ccy.KeyID != toolrange.LegacyPin || teamchat.KeyID != toolrange.LegacyPin {
		t.Errorf("ccy %+v, teamchat %+v", ccy, teamchat)
	}
	for _, fact := range []string{"ccy_lib_commands", "ccy_teamchat_version", "ccy_container_version", "ccy_image_go", "ccy_libs"} {
		if ccy.Facts[fact] == nil {
			t.Errorf("no fact %s", fact)
		}
	}
	if teamchat.Facts["teamchat_source_digest"] == nil || teamchat.Commit != "" {
		t.Errorf("teamchat %+v", teamchat)
	}

	path := filepath.Join(t.TempDir(), "lock.json")
	if err := writeLock(toolrange.Lock{"ccy": {Confirmed: &ccy}, "teamchat": {Confirmed: &teamchat}}, path); err != nil {
		t.Fatal(err)
	}
	if _, err := toolrange.ReadLock(path); err != nil {
		t.Errorf("a lock of the pins is not read back: %v", err)
	}
	bare := teamchat
	bare.Sums = nil
	if err := writeLock(toolrange.Lock{"teamchat": {Confirmed: &bare}}, path); err != nil {
		t.Fatal(err)
	}
	if _, err := toolrange.ReadLock(path); !errors.Is(err, toolrange.ErrLock) || !strings.Contains(err.Error(), "no sums") {
		t.Errorf("a pin's entry with no sums: %v", err)
	}
	teamchat.KeyID = "SHA256:signed"
	if err := writeLock(toolrange.Lock{"teamchat": {Confirmed: &teamchat}}, path); err != nil {
		t.Fatal(err)
	}
	if _, err := toolrange.ReadLock(path); !errors.Is(err, toolrange.ErrLock) || !strings.Contains(err.Error(), "commit") {
		t.Errorf("a signed entry with no commit: %v", err)
	}
}

func TestAPinWithAPartMissingIsRefused(t *testing.T) {
	for _, tc := range []struct{ pin, key, says string }{
		{"teamchat", "teamchat_source_digest", "teamchat_source_digest"},
		{"teamchat", "teamchat_version", "no release tag"},
		{"teamchat", "teamchat_sha256", "no sums"},
		{"ccy", "ccy_source_commit", "commit"},
		{"ccy", "ccy_teamchat_version", "ccy_teamchat_version"},
	} {
		root := t.TempDir()
		copyPins(t, root)
		at := filepath.Join(root, pinPath(tc.pin))
		data, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(strings.Replace(string(data), "\n"+tc.key+":", "\nother:", 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := toolrange.ReadPins(root); !errors.Is(err, toolrange.ErrPin) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("without %s: %v", tc.key, err)
		}
	}
}

func pinPath(tool string) string {
	return filepath.Join("files/usr/local/share", tool, tool+"-release.pin")
}

// copyPins gives root this checkout's two pins.
func copyPins(t *testing.T, root string) {
	t.Helper()
	for _, tool := range []string{"ccy", "teamchat"} {
		data, err := os.ReadFile(filepath.Join("../../..", pinPath(tool)))
		if err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(root, pinPath(tool))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
