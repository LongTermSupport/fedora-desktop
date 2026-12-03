package v2decl_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
)

func TestLoadReadsTheV2KeysOfAFixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host_vars.yml")
	text := "other: 1\nteamchat_teams:\n  - team: alpha\n    state: absent\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := v2decl.Load(path)
	if err != nil || len(d.Teams) != 1 || d.Teams[0].ID.String() != "alpha" {
		t.Fatalf("d = %+v, err = %v", d, err)
	}
}

func TestLoadNamesAMissingAndAMalformedFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := v2decl.Load(filepath.Join(dir, "none.yml")); err == nil || !strings.Contains(err.Error(), "read the host_vars") {
		t.Fatalf("missing: %v", err)
	}
	bad := filepath.Join(dir, "bad.yml")
	if err := os.WriteFile(bad, []byte("teamchat_teams: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := v2decl.Load(bad); err == nil || !strings.Contains(err.Error(), "bad.yml") {
		t.Fatalf("malformed: %v", err)
	}
}

func TestDeclaresIsWhetherTheTeamsEntryNamesTheTeam(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host_vars.yml")
	if err := os.WriteFile(path, []byte("teamchat_teams:\n  - team: alpha\n    state: absent\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for team, want := range map[string]bool{"alpha": true, "beta": false, "Not A Team": false} {
		if got, err := v2decl.Declares(path, team); err != nil || got != want {
			t.Errorf("Declares(%q) = %v, %v; want %v", team, got, err, want)
		}
	}
	if _, err := v2decl.Declares(filepath.Join(t.TempDir(), "none.yml"), "alpha"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v; want it to wrap os.ErrNotExist", err)
	}
}
