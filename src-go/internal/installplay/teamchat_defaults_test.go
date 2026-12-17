package installplay

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

const (
	teamchatModule = "github.com/LongTermSupport/lts-agentic-teamchat"
	// teamDefaultsFile is the defaults the teamchat and v1 Lightning plays deploy for a team that
	// names none (#677 tracks its move out of the frozen lightning tree; this path moves with it).
	teamDefaultsFile = "src-go/internal/lightning/team-defaults.json"
	// vendoredModules is what the build compiles: go mod vendor's record of each module's version.
	vendoredModules = "src-go/vendor/modules.txt"
)

// TestTeamchatReadsAMissingDiagnosticsAsTeamDefaultsDoes holds one default kept in two places
// (#673). team-defaults.json gives the lightning_diagnostics the plays deploy, and teamchat's
// declaration reader decides on its own what a Lightning team that names none means. A
// declaration with no such key is decoded by the vendored reader, which the test below holds to
// the release the plays install, and must read as team-defaults.json says, or one declaration
// means one thing to teamchat and another to the plays.
func TestTeamchatReadsAMissingDiagnosticsAsTeamDefaultsDoes(t *testing.T) {
	var defaults struct {
		Diagnostics *bool `json:"lightning_diagnostics"`
	}
	if err := json.Unmarshal(readRepo(t, teamDefaultsFile), &defaults); err != nil {
		t.Fatalf("%s: %v", teamDefaultsFile, err)
	}
	if defaults.Diagnostics == nil {
		t.Fatalf("%s names no lightning_diagnostics", teamDefaultsFile)
	}
	d := lightningDeclaration(t, map[string]any{"team": "alpha", "client": "lightning"})
	if len(d.Element) != 1 {
		t.Fatalf("teamchat read %d Element entries from one, want 1", len(d.Element))
	}
	if got := d.Element[0].LightningDiagnostics; got != *defaults.Diagnostics {
		t.Fatalf("teamchat reads a missing lightning_diagnostics as %v, %s says %v", got, teamDefaultsFile, *defaults.Diagnostics)
	}
}

// TestTheVendoredTeamchatIsThePinnedRelease holds that the teamchat this module compiles, whose
// reader the test above runs, is the release teamchat-release.pin installs.
func TestTheVendoredTeamchatIsThePinnedRelease(t *testing.T) {
	vendored := ""
	for line := range strings.Lines(string(readRepo(t, vendoredModules))) {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "#" && f[1] == teamchatModule {
			vendored = f[2]
		}
	}
	if vendored == "" {
		t.Fatalf("%s vendors no %s, or vendors it through a replace", vendoredModules, teamchatModule)
	}
	if pinned := loadReleasePin(t).Version; pinned != vendored {
		t.Fatalf("the build vendors teamchat %s, the plays install %s: bump both together", vendored, pinned)
	}
}

// lightningDeclaration is a teamchat declaration with one present team and the given Element entries.
func lightningDeclaration(t *testing.T, entries ...map[string]any) declare.Declaration {
	t.Helper()
	team := map[string]any{
		"team": "alpha", "state": "present", "port": 8448, "description": "A team.",
		"networks": []any{"192.0.2.0/24"}, "humans": []any{"alice"},
		"coordinator": "example-repo.1+example-host.podman",
		"trust": map[string]any{
			"kind": "github", "org": "example-org",
			"repos": []any{map[string]any{"repo": "example-org/thing", "branches": []any{"main"}}},
		},
	}
	listed := make([]any, 0, len(entries))
	for _, e := range entries {
		listed = append(listed, e)
	}
	raw, err := json.Marshal(map[string]any{
		"teamchat_address":       "192.0.2.10",
		"teamchat_teams":         []any{team},
		"teamchat_lxc_members":   []any{},
		"teamchat_element_teams": listed,
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := declare.Decode(raw)
	if err != nil {
		t.Fatalf("the declaration did not decode: %v", err)
	}
	return d
}
