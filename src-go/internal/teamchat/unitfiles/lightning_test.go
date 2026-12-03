package unitfiles

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/testfiles"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/v1names"
)

// The Lightning play installs these two user units, in this order, under the user's home.
func TestUserUnitsAreWhatTheLightningPlayInstalls(t *testing.T) {
	var got []string
	for _, f := range UserUnits() {
		got = append(got, f.Name)
		if f.Path != filepath.Join(UserUnitDir, f.Name) {
			t.Errorf("%s is placed at %q", f.Name, f.Path)
		}
		if !strings.HasSuffix(f.Text, "\n") || strings.HasSuffix(f.Text, "\n\n") {
			t.Errorf("%s: the text does not end in exactly one newline", f.Name)
		}
		if !strings.HasPrefix(f.Name, paths.Product+"-") {
			t.Errorf("%s does not start with the product name", f.Name)
		}
	}
	if want := []string{LightningWatchUnit, LightningCappedUnit}; !slices.Equal(got, want) {
		t.Errorf("units %q, want %q", got, want)
	}
}

func TestTheWatchUnitRunsTheV2CommandsWatchVerb(t *testing.T) {
	f, ok := LookupUserUnit(LightningWatchUnit)
	if !ok {
		t.Fatal("no watch unit")
	}
	want := []string{"%h/.local/libexec/" + LightningCommand + " watch"}
	if got := ExecBinaries(f.Text); len(got) != 1 || !strings.HasPrefix(want[0], got[0]) {
		t.Errorf("ExecStart names %q, want %q", got, want)
	}
	if !strings.Contains(f.Text, "ExecStart="+want[0]+"\n") || !strings.Contains(f.Text, "WantedBy=default.target") {
		t.Errorf("the watch unit:\n%s", f.Text)
	}
}

func TestTheCappedUnitNotifiesAndNeverRestarts(t *testing.T) {
	f, ok := LookupUserUnit(LightningCappedUnit)
	if !ok {
		t.Fatal("no capped unit")
	}
	if !strings.Contains(f.Text, "Type=oneshot") || !strings.Contains(f.Text, "notify-send") || strings.Contains(f.Text, "Restart=") {
		t.Errorf("the capped unit:\n%s", f.Text)
	}
}

func TestUserUnitsCarryTheSixV1Paths(t *testing.T) {
	for _, f := range UserUnits() {
		if !strings.Contains(f.Text, v1names.InaccessiblePaths+"\n") {
			t.Errorf("%s lacks the six v1 paths as inaccessible", f.Name)
		}
	}
}

func TestEachUserUnitIsItsGolden(t *testing.T) {
	for _, f := range UserUnits() {
		name := f.Name + ".golden"
		golden := strings.ReplaceAll(f.Text, v1names.InaccessiblePaths+"\n", sixPathsLine+"\n")
		if *update {
			if err := os.WriteFile(filepath.Join("testdata", name), []byte(golden), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if want := testfiles.Read(t, "testdata", name); !bytes.Equal([]byte(golden), want) {
			t.Errorf("%s differs from testdata/%s (go test -update rewrites it)", f.Name, name)
		}
	}
}
