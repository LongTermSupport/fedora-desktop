package admin

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// listDoc is member list's answer (SPEC-seat-add S29).
type listDoc struct {
	V       int    `json:"v"`
	Team    string `json:"team"`
	Prefix  string `json:"prefix"`
	Members []struct {
		Handle      string `json:"handle"`
		State       string `json:"state"`
		EnrolledMS  *int64 `json:"enrolled_ms"`
		LastLoginMS *int64 `json:"last_login_ms"`
	} `json:"members"`
}

func decodeList(t *testing.T, out outcome) listDoc {
	t.Helper()
	if strings.Count(out.stdout, "\n") != 1 || !strings.HasSuffix(out.stdout, "\n") {
		t.Fatalf("stdout is not one line: %q", out.stdout)
	}
	dec := json.NewDecoder(strings.NewReader(out.stdout))
	dec.DisallowUnknownFields()
	var d listDoc
	if err := dec.Decode(&d); err != nil || d.V != 1 || d.Members == nil {
		t.Fatalf("answer %q: %v", out.stdout, err)
	}
	return d
}

// SPEC-seat-add S29: member list answers each handle under the prefix with its state, an
// enrolled handle's enrolment time (the roster's since_ms: when it last became enrolled) and its
// last login (null until PLAN.md decision 3.1-a), sorted, and no handle under another prefix.
func TestMemberListAnswersEachHandleUnderThePrefix(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	before := w.now().UnixMilli()
	w.ok(t, "", addArgs("1", "password")...)
	after := w.now().UnixMilli()
	w.ok(t, "", addArgs("2", "password")...)
	w.ok(t, "", "member", "park", "--team", "alpha", "--handle", "myrepo.2+desk.podman")
	w.ok(t, "", "member", "add", "--team", "alpha", "--prefix", "other+desk.podman", "--seat", "1",
		"--kind", "podman", "--human-text", "true", "--credential", "password")
	d := decodeList(t, w.ok(t, "", "member", "list", "--team", "alpha", "--prefix", prefix))
	if d.Team != "alpha" || d.Prefix != prefix || len(d.Members) != 2 {
		t.Fatalf("member list: %+v", d)
	}
	enrolled, parked := d.Members[0], d.Members[1]
	if enrolled.Handle != "myrepo.1+desk.podman" || enrolled.State != "enrolled" || enrolled.EnrolledMS == nil ||
		*enrolled.EnrolledMS <= before || *enrolled.EnrolledMS >= after || enrolled.LastLoginMS != nil {
		t.Fatalf("enrolled member: %+v, want enrolled between %d and %d, last login null", enrolled, before, after)
	}
	if parked.Handle != "myrepo.2+desk.podman" || parked.State != "parked" || parked.EnrolledMS != nil || parked.LastLoginMS != nil {
		t.Fatalf("parked member: %+v, want null times", parked)
	}
	empty := decodeList(t, w.ok(t, "", "member", "list", "--team", "alpha", "--prefix", "none+desk.podman"))
	if len(empty.Members) != 0 {
		t.Fatalf("an unused prefix: %+v", empty)
	}
}

// S29: the answer holds nothing secret: no credential, password or token.
func TestMemberListHoldsNoSecret(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	issued := decodeDoc(t, w.ok(t, "", addArgs("1", "password")...))
	out := w.ok(t, "", "member", "list", "--team", "alpha", "--prefix", prefix)
	if issued.Bundle == nil || strings.Contains(out.stdout, issued.Bundle.Secret) || strings.Contains(out.stdout, "secret") {
		t.Fatalf("member list carries a secret: %q", out.stdout)
	}
}

// member list's flags are --team and --prefix, both required, a prefix of its one form; any
// fault is 64 with nothing on stdout.
func TestMemberListRefusesItsBadFlags(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	for name, args := range map[string][]string{
		"no prefix":    {"--team", "alpha"},
		"no team":      {"--prefix", prefix},
		"bad prefix":   {"--team", "alpha", "--prefix", "myrepo.1+desk.podman"},
		"unknown flag": {"--team", "alpha", "--prefix", prefix, "--seat", "1"},
	} {
		out := w.verb("", append([]string{"member", "list"}, args...)...)
		if out.code != term.ExitUsage || out.stdout != "" {
			t.Errorf("%s: %+v", name, out)
		}
	}
}

// A team with no roster file here (never applied) is a failure naming it, nothing on stdout.
func TestMemberListOfATeamWithNoRoster(t *testing.T) {
	w := newWorld(t)
	out := w.verb("", "member", "list", "--team", "alpha", "--prefix", prefix)
	if out.code == term.ExitOK || out.stdout != "" || !strings.Contains(out.stderr, "roster") {
		t.Fatalf("member list of an unapplied team: %+v", out)
	}
}

// SG1 through member serve: the list it runs is judged by the carry gate as member list is, so a
// sealed team refuses it (70) either way.
func TestMemberServeListIsCarryGated(t *testing.T) {
	w := carriedWorld(t, paths.SealRecord)
	direct := w.runAs(ClassRoot, "member", "list", "--team", "alpha", "--prefix", prefix)
	served := w.verb(`{"v":1,"op":"list","team":"alpha","prefix":"`+prefix+`"}`, "member", "serve")
	for name, out := range map[string]outcome{"member list": direct, "member serve": served} {
		if out.code != ExitRefused || out.stdout != "" || !strings.Contains(out.stderr, w.root+paths.SealRecord(alpha(t))) {
			t.Errorf("%s on a sealed team: %+v", name, out)
		}
	}
}

// SPEC-seat-add S15, S29: member serve's list answers what member list answers.
func TestMemberServeListAnswersMemberList(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	w.ok(t, "", addArgs("1", "password")...)
	served := w.ok(t, `{"v":1,"op":"list","team":"alpha","prefix":"`+prefix+`"}`, "member", "serve")
	direct := w.ok(t, "", "member", "list", "--team", "alpha", "--prefix", prefix)
	if served.stdout != direct.stdout || len(decodeList(t, served).Members) != 1 {
		t.Fatalf("serve list %q, member list %q", served.stdout, direct.stdout)
	}
}
