package toolrange_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

var installs = regexp.MustCompile(`(?m)^ +ccy_command_name: (\S+)\n +ccy_command_dest: "?([^"\n]+)"?$`)

// ccyPrograms is each program of the ccy release that ccy's play installs, by path, read from the
// play itself.
func ccyPrograms(t *testing.T) map[string]string {
	t.Helper()
	play, err := os.ReadFile("../../../playbooks/imports/play-claude-yolo.yml")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range installs.FindAllStringSubmatch(string(play), -1) {
		out[strings.Replace(m[2], "/home/{{ user_login }}/", "/home/<user>/", 1)] = m[1]
	}
	if named := strings.Count(string(play), "ccy_command_name:"); named == 0 || named != len(out) {
		t.Fatalf("read %d of the play's %d ccy programs", len(out), named)
	}
	return out
}

func (r *rig) putCcy() toolrange.Entry {
	r.t.Helper()
	e := entry(r.t, "0.1.73")
	e.Sums = map[string]string{}
	for path, name := range ccyPrograms(r.t) {
		maps.Copy(e.Sums, r.put(path, name+"-linux-amd64", "0.1.73").Sums)
	}
	return e
}

// Every program the play installs is looked at: one that is not the release's fails the probe. A
// program the probe asks for and the play does not install fails TestTheProbeOfCcy.
func TestEachProgramCcysPlayInstallsIsProbed(t *testing.T) {
	for _, path := range slices.Sorted(maps.Keys(ccyPrograms(t))) {
		r := newRig(t)
		e := r.putCcy()
		if err := os.WriteFile(filepath.Join(r.m.Files, path), []byte("else"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := r.m.Probe(context.Background(), "ccy", e); !errors.Is(err, toolrange.ErrProbe) || !strings.Contains(err.Error(), filepath.Base(path)) {
			t.Errorf("%s: %v", path, err)
		}
	}
}
