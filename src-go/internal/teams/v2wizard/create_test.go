package v2wizard

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestCreateWritesANewPresentTeamAndNeverACoordinator(t *testing.T) {
	r := newRig(t, fixture)
	// id, display name, description, people, port, networks, owner, repositories; then the yes.
	r.s.inputs = []string{"beta", "Beta Team", "The second team.", "carol, dave", "8449", "198.51.100.0/24", "example-org", ""}
	r.s.confirms = []bool{true}
	if code := r.w.Create(context.Background()); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.Teams) != 2 {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
	b := d.Teams[1]
	if b.ID.String() != "beta" || b.Name != "Beta Team" || b.Port != 8449 || len(b.Humans) != 2 || b.Trust.Org != "example-org" || b.Coordinator != "" {
		t.Fatalf("new team %+v", b)
	}
	if d.Teams[0].Coordinator != "thing.1+desk.podman" {
		t.Error("another team's coordinator changed")
	}
	has(t, r.file(t), "tail_key: kept", "$ANSIBLE_VAULT;1.1;AES256")
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "teamchat_approve_teams", "never writes it")
	has(t, strings.Join(r.s.questions, "\n"), "no coordinator")
	if r.s.defaults[4] != "8449" {
		t.Errorf("the port was offered as %q; want the next free one, 8449", r.s.defaults[4])
	}
}

// The `ccy --teams` chooser's "Create team X now": X is offered as the id, and taken by Enter.
func TestCreateNamedOffersTheNameAsTheId(t *testing.T) {
	r := newRig(t, fixture)
	r.s.inputs = []string{"", "", "The second team.", "carol", "", "", "example-org", ""}
	r.s.confirms = []bool{true}
	if code := r.w.CreateNamed(context.Background(), "beta"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if r.s.defaults[0] != "beta" {
		t.Errorf("the id was offered as %q, want beta", r.s.defaults[0])
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.Teams) != 2 || d.Teams[1].ID.String() != "beta" {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
}

func TestCreateAsksAgainForATakenIdAndAPortTaken(t *testing.T) {
	r := newRig(t, fixture)
	r.s.inputs = []string{"alpha", "beta", "", "The second team.", "carol", "8448", "8450", "", "example-org", ""}
	r.s.confirms = []bool{true}
	if code := r.w.Create(context.Background()); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.Teams) != 2 || d.Teams[1].ID.String() != "beta" || d.Teams[1].Port != 8450 {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
	has(t, r.out.String(), "team alpha is already declared", "another team's port")
}

func TestCreateOnAFileWithNoAddressAsksForTheURL(t *testing.T) {
	noAddress := strings.Replace(strings.Replace(fixture, "teamchat_address: 192.0.2.10\n", "", 1),
		"    port: 8448\n", "    port: 8448\n    url: https://192.0.2.10:8448\n", 1)
	r := newRig(t, noAddress)
	r.s.inputs = []string{"beta", "", "The second team.", "carol", "", "", "https://192.0.2.10:8449", "example-org", ""}
	r.s.confirms = []bool{true}
	if code := r.w.Create(context.Background()); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || d.Teams[1].URL != "https://192.0.2.10:8449" {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
}

func TestACreateOnAFileThatIsNotAValidDeclarationRefusesBeforeAsking(t *testing.T) {
	r := newRig(t, strings.Replace(fixture, "port: 8448", "port: yes", 1))
	if code := r.w.Create(context.Background()); code != term.ExitFailure || len(r.s.labels) != 0 {
		t.Fatalf("exit %d, asked %v", code, r.s.labels)
	}
	has(t, r.out.String(), "not a valid declaration")
}

func TestCreateWithoutAnOwnerNeedsARepository(t *testing.T) {
	r := newRig(t, fixture)
	r.s.inputs = []string{"beta", "", "The second team.", "carol", "", "", "", "example-org/thing"}
	r.s.confirms = []bool{true}
	if code := r.w.Create(context.Background()); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.Teams[1].Trust.Repos) != 1 {
		t.Fatalf("declaration %+v, %v", d.Teams, err)
	}
}

func TestCreateDeclinedOrCancelledWritesNothing(t *testing.T) {
	r := newRig(t, fixture)
	r.s.inputs = []string{"beta", "", "The second team.", "carol", "", "", "example-org", ""}
	r.s.confirms = []bool{false}
	if code := r.w.Create(context.Background()); code != term.ExitOK || r.file(t) != fixture {
		t.Fatalf("a No: exit %d, file changed %v", code, r.file(t) != fixture)
	}
	r = newRig(t, fixture)
	r.s.inputs = []string{"beta", cancel}
	if code := r.w.Create(context.Background()); code != term.ExitCancelled || r.file(t) != fixture {
		t.Fatalf("a cancel: exit %d, file changed %v", code, r.file(t) != fixture)
	}
}

func TestRenameChangesOnlyTheDisplayName(t *testing.T) {
	r := newRig(t, fixture)
	r.s.inputs = []string{"Alpha Renamed"}
	if code := r.w.Rename(context.Background(), "alpha", ""); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || d.Teams[0].Name != "Alpha Renamed" || d.Teams[0].ID.String() != "alpha" || d.Teams[0].Port != 8448 {
		t.Fatalf("declaration %+v, %v", d.Teams[0], err)
	}
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "needs no approval")
}

func TestRenameGivenTheNameAsksNothing(t *testing.T) {
	r := newRig(t, fixture)
	if code := r.w.Rename(context.Background(), "alpha", "Given Name"); code != term.ExitOK || len(r.s.labels) != 0 {
		t.Fatalf("exit %d, asked %v", code, r.s.labels)
	}
	if !strings.Contains(r.file(t), "Given Name") {
		t.Error("the name was not written")
	}
}
