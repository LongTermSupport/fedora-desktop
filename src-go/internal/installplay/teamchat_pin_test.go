package installplay

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"go.yaml.in/yaml/v3"
)

const (
	teamchatModule = "github.com/LongTermSupport/lts-agentic-teamchat"
	// teamchatPin is the release the plays install; its teamchat reads the declarations deployed.
	teamchatPin = "../../../files/usr/local/share/teamchat/teamchat-release.pin"
	// teamDefaults is this repository's one home of the defaults the plays deploy for a team
	// (play-teamchat-element.yml reads it).
	teamDefaults = "../lightning/team-defaults.json"
)

// TestTeamDefaultsDiagnosticsIsTeamchatsDocumentedDefault holds one default that is held twice
// (#673). team-defaults.json gives the plays' lightning_diagnostics, and teamchat documents its
// own for a Lightning team whose declaration names none: declare.DefaultLightningDiagnostics,
// "what a Lightning team's missing lightning_diagnostics means", at the version this module
// vendors, which the test below holds to the pinned release. If the two differ, one declaration
// means one thing to teamchat and another to the plays.
func TestTeamDefaultsDiagnosticsIsTeamchatsDocumentedDefault(t *testing.T) {
	data, err := os.ReadFile(teamDefaults)
	if err != nil {
		t.Fatal(err)
	}
	var defaults struct {
		Diagnostics *bool `json:"lightning_diagnostics"`
	}
	if err = json.Unmarshal(data, &defaults); err != nil {
		t.Fatalf("%s: %v", teamDefaults, err)
	}
	if defaults.Diagnostics == nil {
		t.Fatalf("%s names no lightning_diagnostics", teamDefaults)
	}
	if want := declare.DefaultLightningDiagnostics(); *defaults.Diagnostics != want {
		t.Fatalf("%s says lightning_diagnostics %v, teamchat reads a missing one as %v", teamDefaults, *defaults.Diagnostics, want)
	}
}

// TestTheVendoredTeamchatIsThePinnedRelease holds that the teamchat this module vendors, whose
// documented defaults the tests here read, is the release teamchat-release.pin installs.
func TestTheVendoredTeamchatIsThePinnedRelease(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	vendored := ""
	for line := range strings.Lines(string(mod)) {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == teamchatModule {
			vendored = f[1]
		}
	}
	if vendored == "" {
		t.Fatalf("go.mod requires no %s", teamchatModule)
	}
	raw, err := os.ReadFile(teamchatPin)
	if err != nil {
		t.Fatal(err)
	}
	var pin struct {
		Version string `yaml:"teamchat_version"`
	}
	if err = yaml.NewDecoder(bytes.NewReader(raw)).Decode(&pin); err != nil {
		t.Fatalf("%s: %v", teamchatPin, err)
	}
	if pin.Version != vendored {
		t.Fatalf("go.mod vendors teamchat %s, the plays install %s: bump both together", vendored, pin.Version)
	}
}
