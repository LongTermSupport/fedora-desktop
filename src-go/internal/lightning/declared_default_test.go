package lightning

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// declaration is a teamchat declaration with one present team and the given Element entries.
func declaration(t *testing.T, entries ...map[string]any) declare.Declaration {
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

// TestADeclaredLightningTeamWithoutTheKeyHasDiagnosticsOn holds the vendored reader's meaning of a
// missing lightning_diagnostics (#604): on for a Lightning team, the default the plays deploy,
// so a declaration read here and one deployed there mean one thing. An Element team has none.
func TestADeclaredLightningTeamWithoutTheKeyHasDiagnosticsOn(t *testing.T) {
	d := declaration(t, map[string]any{"team": "alpha", "client": "lightning"})
	if len(d.Element) != 1 || !d.Element[0].LightningDiagnostics {
		t.Fatalf("a Lightning team with no lightning_diagnostics must read as on, got %+v", d.Element)
	}
	off := declaration(t, map[string]any{"team": "alpha", "client": "lightning", "lightning_diagnostics": false})
	if off.Element[0].LightningDiagnostics {
		t.Fatal("an explicit false must stay false")
	}
	element := declaration(t, map[string]any{"team": "alpha"})
	if element.Element[0].LightningDiagnostics {
		t.Fatal("an Element team has no diagnostics")
	}
}
