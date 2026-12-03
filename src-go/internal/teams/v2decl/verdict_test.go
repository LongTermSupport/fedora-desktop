package v2decl_test

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/duty"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
)

func team(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func present(t *testing.T) declare.Team {
	t.Helper()
	return declare.Team{
		ID: team(t, "alpha"), State: declare.StatePresent, Name: "Alpha",
		Humans: []string{"ann", "bob"}, Coordinator: "lead",
	}
}

func record(t *testing.T) status.Record {
	t.Helper()
	return status.Record{
		Team: team(t, "alpha"), Name: "Alpha", Origin: status.OriginV2, ExpiresMS: 2000,
		Members: []status.Member{{Handle: "lead", Role: "coordinator", State: "enrolled"}},
		Humans:  []status.Human{{Name: "ann", State: "enrolled"}, {Name: "bob", State: "enrolled"}},
	}
}

func judge(t *testing.T, d declare.Declaration, rec status.Record, found bool) (v2decl.Verdict, error) {
	t.Helper()
	return v2decl.Judge(d, team(t, "alpha"), rec, found, time.UnixMilli(1000))
}

func TestCurrentTeamHasNoChanges(t *testing.T) {
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, record(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Changes) != 0 || !v.Built || v.Stale {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestUnbuiltTeamIsBuiltByThePlay(t *testing.T) {
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, status.Record{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Built || len(v.Changes) != 1 || !strings.Contains(v.Changes[0], "build") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestDifferencesAreNamed(t *testing.T) {
	tm := present(t)
	tm.Name = "Alpha two"
	tm.Humans = []string{"ann", "cat"}
	tm.Coordinator = "boss"
	d := declare.Declaration{Teams: []declare.Team{tm}, LXC: []declare.LXCMember{{Team: tm.ID, State: declare.StatePresent}}}
	v, err := judge(t, d, record(t), true)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(v.Changes, "\n")
	for _, want := range []string{`name`, `add person cat`, `person bob`, `coordinator`, `LXC member`} {
		if !strings.Contains(all, want) {
			t.Errorf("changes lack %q:\n%s", want, all)
		}
	}
}

func TestAbsentTeamStillBuiltIsTakenDownAndAbsentUnbuiltIsNothing(t *testing.T) {
	tm := present(t)
	tm.State = declare.StateAbsent
	d := declare.Declaration{Teams: []declare.Team{tm}}
	v, err := judge(t, d, record(t), true)
	if err != nil || len(v.Changes) != 1 || !strings.Contains(v.Changes[0], "take the team down") {
		t.Fatalf("built: %+v, %v", v, err)
	}
	v, err = judge(t, d, status.Record{}, false)
	if err != nil || len(v.Changes) != 0 {
		t.Fatalf("unbuilt: %+v, %v", v, err)
	}
}

func TestUndeclaredTeamIsRefusedByName(t *testing.T) {
	_, err := judge(t, declare.Declaration{}, record(t), true)
	if err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("err = %v", err)
	}
}

func TestStaleRecordIsFlagged(t *testing.T) {
	rec := record(t)
	rec.ExpiresMS = 500
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, rec, true)
	if err != nil || !v.Stale {
		t.Fatalf("verdict = %+v, %v", v, err)
	}
}

func TestAParkedCoordinatorIsNotAChangeButItsStateIsSaid(t *testing.T) {
	rec := record(t)
	rec.Members[0].State = "parked"
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, rec, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Changes) != 0 || !strings.Contains(strings.Join(v.Notes, "\n"), "lead is parked") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestAParkedLXCMemberIsHeldNotMissing(t *testing.T) {
	tm := present(t)
	rec := record(t)
	rec.Members = append(rec.Members, status.Member{Handle: "box-1", Kind: status.KindLXC, State: "lost"})
	d := declare.Declaration{Teams: []declare.Team{tm}, LXC: []declare.LXCMember{{Team: tm.ID, State: declare.StatePresent}}}
	v, err := judge(t, d, rec, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Changes) != 0 || !strings.Contains(strings.Join(v.Notes, "\n"), "box-1 is lost") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestADutyThatDiffersIsAChange(t *testing.T) {
	tm := present(t)
	tm.Duties = map[string]duty.Duty{"w-1": duty.Worker}
	rec := record(t)
	other := duty.Host
	rec.Members = append(rec.Members, status.Member{Handle: "w-1", State: "enrolled", Duty: &other})
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{tm}}, rec, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(v.Changes, "\n"), "duty of w-1") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestWhatTheRecordCannotSayIsListedAndAnUndeclaredCoordinatorIsSaid(t *testing.T) {
	tm := present(t)
	tm.Coordinator = ""
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{tm}}, record(t), true)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(v.NotCompared, " ")
	for _, want := range []string{"url", "connections per source", "carried from", "LXC members' container", "coordinator (none declared"} {
		if !strings.Contains(all, want) {
			t.Errorf("NotCompared lacks %q: %v", want, v.NotCompared)
		}
	}
}

func TestTheReportNeverSaysAsDeclared(t *testing.T) {
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, record(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if r := v.Report(); strings.Contains(r, "as declared") || !strings.Contains(r, "no difference") {
		t.Fatalf("report:\n%s", r)
	}
}

func TestUncomparedSettingsAreSaid(t *testing.T) {
	v, err := judge(t, declare.Declaration{Teams: []declare.Team{present(t)}}, record(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(v.NotCompared, " "), "port") {
		t.Fatalf("NotCompared = %v", v.NotCompared)
	}
}
