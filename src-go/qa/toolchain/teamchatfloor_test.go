package toolchain

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"
)

// teamchat-pin-floor (CLAUDE/QA.md): each teamchat pin of this repository, the hosts' and the one
// the pinned ccy release's image carries, is at or above teamchatFloor. An older teamchat cannot
// read a store the release after the floor writes, so that release is tagged only once every pin
// has passed the floor. ccy-release-drift holds the two pins equal; this rule judges each alone.

const (
	teamchatFloorRule = "teamchat-pin-floor"
	teamchatPinKey    = "teamchat_version"

	// teamchatFloor is from teamchat's own Plan 00002 (PIN-FLOOR-DRIFT-SPEC.md): the first release
	// that reads the store's optional coordinator key.
	teamchatFloor = "v0.1.72"
)

// teamchatFloorFindings is one finding per teamchat pin that is missing, no plain version or below
// the floor.
func teamchatFloorFindings(fsys fs.FS) ([]string, error) {
	var findings []string
	for _, rec := range []struct{ file, key string }{
		{teamchatReleasePin, teamchatPinKey},
		{ccyReleasePin, ccyTeamchatKey},
	} {
		data, err := fs.ReadFile(fsys, rec.file)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", rec.file, err)
		}
		var pin map[string]any
		if err := yaml.Unmarshal(data, &pin); err != nil {
			return nil, fmt.Errorf("cannot parse %s: %w", rec.file, err)
		}
		version, ok := pinLine(pin, rec.key, teamchatVersionForm)
		switch {
		case !ok:
			findings = append(findings, fmt.Sprintf("%s: %s: %s is missing or not vX.Y.Z", teamchatFloorRule, rec.file, rec.key))
		case semver.Compare(version, teamchatFloor) < 0:
			findings = append(findings, fmt.Sprintf("%s: %s: %s is %s, below the floor %s; pin that release or a later one", teamchatFloorRule, rec.file, rec.key, version, teamchatFloor))
		}
	}
	return findings, nil
}

func TestTheTeamchatPinsAreAtOrAboveTheFloor(t *testing.T) {
	findings, err := teamchatFloorFindings(os.DirFS(filepath.Join("..", "..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f + "; see CLAUDE/QA.md#" + teamchatFloorRule)
	}
}

func teamchatFloorWorld(host, image string) fstest.MapFS {
	return fstest.MapFS{
		teamchatReleasePin: {Data: []byte("teamchat_source: x\n" + host)},
		ccyReleasePin:      {Data: []byte("ccy_version: v0.1.63\n" + image)},
	}
}

func TestTheTeamchatPinFloorRule(t *testing.T) {
	const hostAt, imageAt = "teamchat_version: v0.1.72\n", "ccy_teamchat_version: v0.1.72\n"
	for _, tc := range []struct {
		name        string
		host, image string
		wants       []string
	}{
		{"both at the floor", hostAt, imageAt, nil},
		{"both above it", "teamchat_version: v0.2.0\n", "ccy_teamchat_version: v0.1.100\n", nil},
		{"the host pin is below", "teamchat_version: v0.1.71\n", imageAt, []string{teamchatReleasePin + ": teamchat_version is v0.1.71, below"}},
		{"the image's pin is below", hostAt, "ccy_teamchat_version: v0.1.71\n", []string{ccyReleasePin + ": ccy_teamchat_version is v0.1.71, below"}},
		{"numbers are compared, not text", "teamchat_version: v0.1.9\n", imageAt, []string{"is v0.1.9, below"}},
		{"both below are two findings", "teamchat_version: v0.1.70\n", "ccy_teamchat_version: v0.1.70\n", []string{teamchatReleasePin, ccyReleasePin}},
		{"a missing key", "", imageAt, []string{"teamchat_version is missing"}},
		{"an empty value", hostAt, "ccy_teamchat_version:\n", []string{"ccy_teamchat_version is missing"}},
		{"a pre-release is no plain version", "teamchat_version: v0.1.72-rc1\n", imageAt, []string{"teamchat_version is missing or not vX.Y.Z"}},
		{"a value that is no string", "teamchat_version: 0.1\n", imageAt, []string{"teamchat_version is missing or not vX.Y.Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := teamchatFloorFindings(teamchatFloorWorld(tc.host, tc.image))
			if err != nil {
				t.Fatal(err)
			}
			if len(findings) != len(tc.wants) {
				t.Fatalf("findings = %q, want %d naming %q", findings, len(tc.wants), tc.wants)
			}
			for i, want := range tc.wants {
				if !strings.Contains(findings[i], want) {
					t.Errorf("finding %q does not name %q", findings[i], want)
				}
			}
		})
	}
}

func TestAnUnreadableTeamchatPinIsAnError(t *testing.T) {
	for _, file := range []string{teamchatReleasePin, ccyReleasePin} {
		world := teamchatFloorWorld("teamchat_version: v0.1.72\n", "ccy_teamchat_version: v0.1.72\n")
		delete(world, file)
		if _, err := teamchatFloorFindings(world); err == nil {
			t.Errorf("without %s the rule passed", file)
		}
	}
}
