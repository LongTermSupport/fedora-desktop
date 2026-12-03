package v2wizard

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestLXCAddWritesAMemberAndTellsTheNextStep(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"box-2", "dev"}
	r.s.inputs = []string{"/srv/checkouts/other", ""}
	r.s.confirms = []bool{false, false, true} // human_text no, service no, write yes
	if code := r.w.LXCAdd(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.LXC) != 2 {
		t.Fatalf("declaration %+v, %v", d.LXC, err)
	}
	m := d.LXC[1]
	if m.Container != "box-2" || m.User.String() != "dev" || m.Checkout != "/srv/checkouts/other" || m.Seat != 1 || m.HumanText || m.Service {
		t.Fatalf("member %+v", m)
	}
	has(t, r.file(t), "tail_key: kept", "$ANSIBLE_VAULT;1.1;AES256")
	has(t, r.out.String(), "./CLAUDE/Plan/meta-deploy.bash", "teamchat_approve_teams", "never writes it", "box-3")
	if !anyOption(r.s.options, "box-1") || anyOption(r.s.options, "box-3") {
		t.Errorf("containers offered %v; want the running ones only", r.s.options)
	}
}

func TestLXCAddOffersTheNextFreeSeatOfACheckout(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"box-1", "agent"}
	r.s.inputs = []string{"/srv/checkouts/thing", ""}
	r.s.confirms = []bool{true, false, true}
	if code := r.w.LXCAdd(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if r.s.defaults[1] != "2" {
		t.Errorf("the seat was offered as %q; want 2", r.s.defaults[1])
	}
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.LXC) != 2 || d.LXC[1].Seat != 2 || !d.LXC[1].HumanText {
		t.Fatalf("declaration %+v, %v", d.LXC, err)
	}
}

func TestLXCAddAsksAgainForACheckoutTheDeclarationRefuses(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"box-2", "agent"}
	r.s.inputs = []string{"relative/path", "/srv/checkouts/third", ""}
	r.s.confirms = []bool{true, true, true}
	if code := r.w.LXCAdd(context.Background(), "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	has(t, r.out.String(), "Checkout was refused")
	d, err := hostvars.Read([]byte(r.file(t)))
	if err != nil || len(d.LXC) != 2 || !d.LXC[1].Service {
		t.Fatalf("declaration %+v, %v", d.LXC, err)
	}
}

func TestLXCAddRefusesWhatIsNotThere(t *testing.T) {
	r := newRig(t, fixture)
	if code := r.w.LXCAdd(context.Background(), "nobody"); code != term.ExitFailure {
		t.Errorf("an undeclared team: exit %d", code)
	}
	r = newRig(t, fixture)
	r.w.Lister = lister{stopped: []string{"box-3"}}
	if code := r.w.LXCAdd(context.Background(), "alpha"); code != term.ExitFailure {
		t.Errorf("no running container: exit %d", code)
	}
	has(t, r.out.String(), "box-3")
	if r.file(t) != fixture {
		t.Error("the file changed")
	}
}

func TestLXCAddOfAMemberAlreadyDeclaredWritesNothing(t *testing.T) {
	r := newRig(t, fixture)
	r.s.picks = []string{"box-1", "agent"}
	r.s.inputs = []string{"/srv/checkouts/thing", "1", "1", "1"}
	if code := r.w.LXCAdd(context.Background(), "alpha"); code != term.ExitFailure {
		t.Fatalf("exit %d:\n%s", code, r.out)
	}
	if r.file(t) != fixture || !strings.Contains(r.out.String(), "repeats") {
		t.Errorf("the file changed or the refusal is unclear:\n%s", r.out)
	}
}
