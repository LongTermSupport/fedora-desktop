package v2wizard

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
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
	r.s.confirms = []bool{true, true, false} // the play has run, take it down, no purge
	if code := r.w.Remove(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	got := r.file(t)
	d, err := hostvars.Read([]byte(got))
	if err != nil || d.Teams[0].State != "absent" || d.Teams[0].Purge || len(d.LXC) != 0 || len(d.Element) != 0 {
		t.Fatalf("declaration %+v, %v:\n%s", d, err, got)
	}
	has(t, got, "tail_key: kept", "$ANSIBLE_VAULT;1.1;AES256", "port: 8448")
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "needs no approval", "state: present")
	has(t, strings.Join(r.s.questions, "\n"), "stops and disables", "brings the team back")
}

func TestRemoveWithPurgeSaysItCannotBeUndone(t *testing.T) {
	r := newRig(t, retired)
	r.s.confirms = []bool{true, true, true}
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
		"the play run":  {false},
		"the take down": {true, false},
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
