package declare

import (
	"strings"
	"testing"
)

// Plan 00269 D2, SPEC-seat-add S9: a team served on another machine is declared by its route
// alone, beside team and state; it is never one of the teams this machine installs.
func TestServedByIsAcceptedAloneAndKeptOutOfTheInstalledTeams(t *testing.T) {
	d, err := Decode([]byte(`{"teamchat_teams":[` +
		`{"team":"far","state":"present","served_by":"serving-host_1.lan"},` +
		`{"team":"gone","state":"absent","served_by":"old-host"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Teams) != 0 {
		t.Fatalf("a team served elsewhere is among the teams installed here: %+v", d.Teams)
	}
	if len(d.Served) != 2 || d.Served[0].ID.String() != "far" || d.Served[0].Route != "serving-host_1.lan" ||
		d.Served[0].State != StatePresent || d.Served[1].State != StateAbsent || d.Served[1].Route != "old-host" {
		t.Fatalf("served teams: %+v", d.Served)
	}
	if len(d.Inputs()) != 0 {
		t.Fatalf("a team served elsewhere is an install input: %+v", d.Inputs())
	}
}

func TestServedByBesideAnInstallFieldIsRefusedNamingBoth(t *testing.T) {
	for _, key := range []string{"port", "networks", "humans", "coordinator", "description", "trust", "purge", "name", "url", "colour"} {
		_, err := Decode([]byte(`{"teamchat_teams":[{"team":"far","state":"present","served_by":"host-a","` + key + `":1}]}`))
		wantField(t, err, "teamchat_teams[0]."+key, "")
		if !strings.Contains(err.Error(), "served_by") {
			t.Errorf("%s: the refusal does not name served_by: %v", key, err)
		}
	}
}

func TestServedByMustBeOneSSHHostAliasToken(t *testing.T) {
	for _, bad := range []string{`""`, `"-oProxyCommand=x"`, `"a b"`, `"a/b"`, `"a;b"`, `3`, `"` + strings.Repeat("a", 65) + `"`, `"é"`} {
		_, err := Decode([]byte(`{"teamchat_teams":[{"team":"far","state":"present","served_by":` + bad + `}]}`))
		wantField(t, err, "teamchat_teams[0].served_by", "")
	}
}

func TestATeamServedElsewhereIsNotATeamDeclaredPresentHere(t *testing.T) {
	_, err := Decode([]byte(`{"teamchat_teams":[{"team":"far","state":"present","served_by":"host-a"}],` +
		`"teamchat_element_teams":[{"team":"far"}]}`))
	wantField(t, err, "teamchat_element_teams[0].team", "")
	_, err = Decode([]byte(`{"teamchat_teams":[{"team":"far","state":"present","served_by":"host-a"},` +
		`{"team":"far","state":"absent"}]}`))
	wantField(t, err, "teamchat_teams[1].team", "")
}
