package v2wizard

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestSettingsSavesTheEditedFieldsAndTellsTheNextStep(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Description", "People", "Save"}
	r.s.inputs = []string{"A new purpose.", "alice, carol"}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || d.Teams[0].Description != "A new purpose." || len(d.Teams[0].Humans) != 2 || d.Teams[0].Humans[1] != "carol" {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
	if d.Teams[0].Coordinator != "thing.1+desk.podman" || d.Teams[0].Port != 8448 {
		t.Errorf("a field that was not edited changed: %+v", d.Teams[0])
	}
	has(t, r.file(t), "tail_key: kept", "$ANSIBLE_VAULT;1.1;AES256")
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "teamchat_approve_teams", "never writes it")
	lacks(t, r.out.String(), "ansible-playbook")
}

func TestSettingsOfOnlyUngatedFieldsNeedsNoApproval(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Description", "Save"}
	r.s.inputs = []string{"Only words changed."}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "needs no approval")
}

func TestSettingsOffersOnlyTheFieldsV2Has(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{leave}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	for _, want := range []string{"Display name", "Description", "People", "GitHub owner", "Repositories", "Excluded repositories", "Path limit", "Networks"} {
		if !anyOption(r.s.options, want) {
			t.Errorf("the settings do not offer %s: %v", want, r.s.options)
		}
	}
	for _, not := range []string{"Listen", "Server name", "Forge API", "Removed people", "Port"} {
		if anyOption(r.s.options, not) {
			t.Errorf("the settings offer %s, which v2 has no field for", not)
		}
	}
}

func TestSettingsRefusesAnAnswerTheDeclarationRefusesAndAsksAgain(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"People", leave}
	r.s.inputs = []string{"", "alice, bob"}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if len(r.s.labels) != 2 || r.s.defaults[1] != "" {
		t.Errorf("asked %v with defaults %v; want the same question again with the refused answer", r.s.labels, r.s.defaults)
	}
	has(t, r.out.String(), "humans")
	if r.file(t) != fixture {
		t.Error("the file changed")
	}
}

func TestSettingsGivesUpAfterThreeRefusals(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"People", leave}
	r.s.inputs = []string{"", "", ""}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "Giving up after 3 tries")
}

func TestSettingsLeavingWithChangesAsksAndWritesNothing(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Description", leave}
	r.s.inputs = []string{"Words."}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if r.file(t) != fixture {
		t.Error("the file changed")
	}
	if len(r.s.questions) != 1 {
		t.Errorf("questions %v; want the one about losing the change", r.s.questions)
	}
}

func TestSettingsRefusesTheCoordinatorByName(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Coordinator", leave}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "coordinator", "owner")
	if r.file(t) != fixture {
		t.Error("the file changed")
	}
}

func TestSettingsKeepsABranchListedForAKeptRepository(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Repositories", "Save"}
	r.s.inputs = []string{"example-org/thing, example-org/other"}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.Teams[0].Trust.Repos) != 2 || d.Teams[0].Trust.Repos[0].Branches[0] != "main" {
		t.Fatalf("trust %+v, %v", d.Teams[0].Trust, err)
	}
}

func TestSettingsRefusesATeamThatIsNotDeclaredPresent(t *testing.T) {
	r := newRig(t, fixture)
	if code := r.w.Settings(context.Background(), "nobody"); code != term.ExitFailure {
		t.Errorf("exit %d for an undeclared team", code)
	}
	has(t, r.out.String(), "nobody")
}

func TestSettingsFailsWhenTheLeaveQuestionFails(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Description", leave}
	r.s.inputs = []string{"Words."}
	r.s.confirmErr = errors.New("gum is not installed")
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d; a failed question must fail the wizard:\n%s", code, r.out)
	}
	has(t, r.out.String(), "gum is not installed")
	if r.file(t) != fixture {
		t.Error("the file changed")
	}
}

func TestTheNextStepNamesTheQueueAndWhatTheRunDoes(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"Description", "Save"}
	r.s.inputs = []string{"Only words changed."}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "add playbooks/imports/play-teamchat.yml to CLAUDE/Plan/meta-deploy.list if it is not queued",
		"ask the host agent", "./CLAUDE/Plan/meta-deploy.bash", "runs every entry queued in that list, in order")
	if r.locked != 1 {
		t.Errorf("the write was made in %d holds of the play lock; want 1", r.locked)
	}
}

func TestADroppedCommentIsToldToThePerson(t *testing.T) {
	r := newRig(t, strings.Replace(fixture, "teamchat_teams:\n", "teamchat_teams: # about the teams\n", 1))
	r.s.picks = []string{"Description", "Save"}
	r.s.inputs = []string{"Words."}
	r.s.confirms = []bool{true}
	if code := r.w.Settings(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "comment", "about the teams")
}
