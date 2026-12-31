package toolchain

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// ccy-release-drift (CLAUDE/QA.md): what this repository records beside the pinned ccy release
// must be what that release ships. The pin's ccy_container_version and ccy_teamchat_version are
// the release tarball's Dockerfile LABEL claude-yolo-version and ARG TEAMCHAT_VERSION, which
// tasks/ccy-release-tree.yml refuses a tarball to differ from. This test holds both lines to be
// there in their form, and the teamchat the hosts install from teamchat-release.pin to be the one
// the release's image carries, or host seats and container seats run two teamchat releases side
// by side.

const (
	ccyReleaseDriftRule  = "ccy-release-drift"
	ccyContainerKey      = "ccy_container_version"
	ccyTeamchatKey       = "ccy_teamchat_version"
	teamchatReleasePin   = "files/usr/local/share/teamchat/teamchat-release.pin"
	containerVersionForm = `^[0-9]+\.[0-9]+\.[0-9]+$`
	teamchatVersionForm  = `^v[0-9]+\.[0-9]+\.[0-9]+$`
)

// ccyReleaseDriftFindings is one finding per record that differs from the pinned release.
func ccyReleaseDriftFindings(fsys fs.FS) ([]string, error) {
	data, err := fs.ReadFile(fsys, ccyReleasePin)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", ccyReleasePin, err)
	}
	var pin map[string]any
	if err := yaml.Unmarshal(data, &pin); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", ccyReleasePin, err)
	}
	var findings []string
	finding := func(format string, a ...any) {
		findings = append(findings, ccyReleaseDriftRule+": "+fmt.Sprintf(format, a...))
	}
	if _, ok := pinLine(pin, ccyContainerKey, containerVersionForm); !ok {
		finding("%s: %s is missing or not x.y.z; a bump sets it from the release tarball's Dockerfile LABEL claude-yolo-version", ccyReleasePin, ccyContainerKey)
	}
	teamchat, ok := pinLine(pin, ccyTeamchatKey, teamchatVersionForm)
	if !ok {
		finding("%s: %s is missing or not vX.Y.Z; a bump sets it from the release tarball's Dockerfile ARG TEAMCHAT_VERSION", ccyReleasePin, ccyTeamchatKey)
		return findings, nil
	}
	tcData, err := fs.ReadFile(fsys, teamchatReleasePin)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", teamchatReleasePin, err)
	}
	var tc struct {
		Version string `yaml:"teamchat_version"`
	}
	if err := yaml.Unmarshal(tcData, &tc); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", teamchatReleasePin, err)
	}
	if tc.Version != teamchat {
		finding("%s: teamchat_version is %q, but the pinned ccy release's image carries teamchat %s (%s %s)", teamchatReleasePin, tc.Version, teamchat, ccyReleasePin, ccyTeamchatKey)
	}
	return findings, nil
}

// pinLine is the pin's value for key when it is a string of the given form.
func pinLine(pin map[string]any, key, form string) (string, bool) {
	v, isString := pin[key].(string)
	if !isString || !regexp.MustCompile(form).MatchString(v) {
		return "", false
	}
	return v, true
}

func TestTheTreeRecordsWhatThePinnedCCYReleaseShips(t *testing.T) {
	findings, err := ccyReleaseDriftFindings(os.DirFS(filepath.Join("..", "..", "..")))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f + "; see CLAUDE/QA.md#" + ccyReleaseDriftRule)
	}
}

func ccyReleaseDriftWorld(pin, teamchat string) fstest.MapFS {
	return fstest.MapFS{
		ccyReleasePin:      {Data: []byte("ccy_version: v0.1.63\n" + pin)},
		teamchatReleasePin: {Data: []byte("teamchat_version: " + teamchat + "\n")},
	}
}

const driftPin = "ccy_container_version: 2.84.735\nccy_teamchat_version: v0.1.25\n"

func TestTheCCYReleaseDriftRule(t *testing.T) {
	for _, tc := range []struct {
		name  string
		world fstest.MapFS
		wants []string
	}{
		{"all agree", ccyReleaseDriftWorld(driftPin, "v0.1.25"), nil},
		{"the host teamchat is behind", ccyReleaseDriftWorld(driftPin, "v0.1.24"), []string{teamchatReleasePin + ": teamchat_version"}},
		{"the pin names no container", ccyReleaseDriftWorld("ccy_teamchat_version: v0.1.25\n", "v0.1.25"), []string{ccyContainerKey + " is missing"}},
		{"the pin names no teamchat", ccyReleaseDriftWorld("ccy_container_version: 2.84.735\n", "v0.1.25"), []string{ccyTeamchatKey + " is missing"}},
		{"a malformed container line", ccyReleaseDriftWorld("ccy_container_version: 2.84\nccy_teamchat_version: v0.1.25\n", "v0.1.25"), []string{ccyContainerKey + " is missing or not x.y.z"}},
		{"a malformed teamchat line", ccyReleaseDriftWorld("ccy_container_version: 2.84.735\nccy_teamchat_version: 0.1.25\n", "0.1.25"), []string{ccyTeamchatKey + " is missing or not vX.Y.Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := ccyReleaseDriftFindings(tc.world)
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
