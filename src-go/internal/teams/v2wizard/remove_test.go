package v2wizard

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// retired is the fixture with its LXC member already declared absent and an Element entry.
var retired = strings.Replace(strings.Replace(fixture, "    seat: 1\n", "    seat: 1\n    state: absent\n", 1),
	"tail_key: kept\n", "teamchat_element_teams:\n  - team: alpha\ntail_key: kept\n", 1)

// noMembers is the fixture without its LXC member.
var noMembers = strings.Replace(fixture, "teamchat_lxc_members:\n  - team: alpha\n    container: box-1\n    user: agent\n    checkout: /srv/checkouts/thing\n    seat: 1\n", "", 1)

func TestRemoveFirstRetiresTheTeamsLXCMembers(t *testing.T) {
	r := newRig(t, fixture)
	r.s.confirms = []bool{true}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.LXC) != 1 || d.LXC[0].State != "absent" || d.Teams[0].State != "present" {
		t.Fatalf("declaration %+v %+v, %v", d.Teams, d.LXC, err)
	}
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "run remove again")
	has(t, strings.Join(r.s.questions, "\n"), "box-1")
}

func TestRemoveOnceTheMembersAreRetiredDeclaresTheTeamAbsent(t *testing.T) {
	r := newRig(t, retired)
	r.s.confirms = []bool{true, false} // take it down, no purge
	r.s.inputs = []string{"alpha"}     // its name, typed
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	got := r.file(t)
	d, err := hostvars.Read([]byte(got))
	if err != nil || d.Teams[0].State != "absent" || d.Teams[0].Purge || len(d.LXC) != 0 || len(d.Element) != 0 {
		t.Fatalf("declaration %+v, %v:\n%s", d, err, got)
	}
	has(t, got, "tail_key: kept", "$ANSIBLE_VAULT;1.1;AES256", "port: 8448")
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "needs no approval", "present again")
	has(t, strings.Join(r.s.questions, "\n"), "stops and disables", "brings the team back")
}

func TestRemoveWithPurgeSaysItCannotBeUndone(t *testing.T) {
	r := newRig(t, retired)
	r.s.confirms = []bool{true, true}
	r.s.inputs = []string{"alpha", "alpha"}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || !d.Teams[0].Purge || d.Teams[0].State != "absent" {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
	has(t, strings.Join(r.s.questions, "\n"), "cannot be undone")
}

func TestRemoveOfATeamWithNoMembersGoesStraightToTheTakeDown(t *testing.T) {
	r := newRig(t, noMembers)
	r.s.confirms = []bool{true, false}
	r.s.inputs = []string{"alpha"}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || d.Teams[0].State != "absent" {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
}

func TestRemoveDeclinedAtAnyQuestionWritesNothing(t *testing.T) {
	for name, confirms := range map[string][]bool{
		"the retire":    {false},
		"the take down": {false},
	} {
		text := fixture
		if name != "the retire" {
			text = retired
		}
		r := newRig(t, text)
		r.s.confirms = confirms
		if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK || r.file(t) != text {
			t.Errorf("%s declined: exit %d, file changed %v", name, code, r.file(t) != text)
		}
	}
}

func TestRemoveOfATeamAlreadyAbsentOrNotDeclared(t *testing.T) {
	r := newRig(t, strings.Replace(noMembers, "    state: present\n", "    state: absent\n", 1))
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "already declared absent", "./CLAUDE/Plan/meta-deploy.bash")
	r = newRig(t, fixture)
	if code := r.w.Remove(context.Background(), "nobody"); code != term.ExitFailure {
		t.Errorf("an undeclared team: exit %d", code)
	}
}

func recordHolding(state string, expires int64) func(paths.TeamID) (status.Record, bool, error) {
	return func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{ExpiresMS: expires, Members: []status.Member{{Handle: "thing.1+box.lxc", Kind: status.KindLXC, State: state}}}, true, nil
	}
}

func TestRemoveStepTwoIsRefusedWhileTheRecordShowsAMemberStillThere(t *testing.T) {
	for _, state := range []string{"enrolled", "lost"} {
		r := newRig(t, retired)
		r.w.Status = recordHolding(state, 5000)
		r.s.confirms = []bool{true, false}
		r.s.inputs = []string{"alpha"}
		if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitFailure || r.file(t) != retired {
			t.Errorf("%s: exit %d, file changed %v", state, code, r.file(t) != retired)
		}
		has(t, r.out.String(), "thing.1+box.lxc", state, "run the play")
	}
}

func TestRemoveStepTwoGoesAheadWhenTheRecordShowsTheMembersGoneOrParked(t *testing.T) {
	for _, state := range []string{"retired", "parked"} {
		r := newRig(t, retired)
		r.w.Status = recordHolding(state, 5000)
		r.s.confirms = []bool{true, false}
		r.s.inputs = []string{"alpha"}
		if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
			t.Errorf("%s: exit %d:\n%s", state, code, r.out)
		}
	}
}

func TestRemoveStepTwoRefusesARecordPastItsExpiryAndAnUnreadableOne(t *testing.T) {
	r := newRig(t, retired)
	r.w.Status = recordHolding("retired", 500)
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitFailure || r.file(t) != retired {
		t.Errorf("a stale record: exit %d", code)
	}
	has(t, r.out.String(), "past its expiry")
	r = newRig(t, retired)
	r.w.Status = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{}, false, errors.New("permission denied")
	}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitFailure || r.file(t) != retired {
		t.Errorf("an unreadable record: exit %d", code)
	}
	has(t, r.out.String(), "permission denied")
}

func TestTheTakeDownAndThePurgeNeedTheTeamsNameTyped(t *testing.T) {
	r := newRig(t, retired)
	r.s.confirms = []bool{true}
	r.s.inputs = []string{"wrong", "also wrong", "nope"}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK || r.file(t) != retired {
		t.Fatalf("a wrong name: exit %d, file changed %v", code, r.file(t) != retired)
	}
	has(t, r.out.String(), "Nothing was written")
	// The take-down goes ahead with the name, but a wrong name at the purge writes nothing at all.
	r = newRig(t, retired)
	r.s.confirms = []bool{true, true}
	r.s.inputs = []string{"alpha", "x", "y", "z"}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK || r.file(t) != retired {
		t.Fatalf("a wrong name at the purge: exit %d, file changed %v", code, r.file(t) != retired)
	}
}

func TestRemoveDiscardsKeysTypedAheadAndSaysWhatIsDropped(t *testing.T) {
	r := newRig(t, retired)
	r.s.confirms = []bool{true, false}
	r.s.inputs = []string{"alpha"}
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if r.drained != 1 || r.undrained != 1 {
		t.Errorf("destructive flows begun %d, ended %d; want 1 and 1", r.drained, r.undrained)
	}
	has(t, strings.Join(r.s.questions, "\n"), "Element", "LXC member entries")
	has(t, r.out.String(), "not brought back", "lxc-add", "teamchat_element_teams")
}

// A team another team's lightning_look_from names is not taken down by this wizard: the other
// team's declaration is not the wizard's to edit, so the refusal names it and nothing is written.
func TestTakeDownOfALookSourceIsRefusedNamingTheTeamThatReadsIt(t *testing.T) {
	text := strings.Replace(noMembers, "tail_key: kept\n", "  - team: beta\n    state: present\n    port: 8449\n"+
		"    description: \"Another team.\"\n    networks: [\"192.0.2.0/24\"]\n    humans: [alice]\n    trust:\n      kind: github\n      org: example-org\n      repos:\n        - repo: example-org/other\n          branches: [main]\n"+
		"teamchat_element_teams:\n  - team: alpha\n    client: lightning\n"+
		"  - team: beta\n    client: lightning\n    lightning_look_from: alpha\ntail_key: kept\n", 1)
	r := newRig(t, text)
	r.s.confirms = []bool{true, false}
	r.s.inputs = []string{"alpha"}
	if code := r.w.Remove(context.Background(), "alpha"); code == term.ExitOK {
		t.Fatalf("a look source was taken down:\n%s", r.out)
	}
	has(t, r.out.String(), "beta", "lightning_look_from")
	if r.file(t) != text {
		t.Fatalf("the file was written:\n%s", r.file(t))
	}
}
