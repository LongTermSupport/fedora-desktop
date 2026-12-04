package seatadd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/staterefusal"
)

const route = "serve-host"

var (
	routeCheckArgv = []string{"ssh", "-T", route, paths.AdminBinaryPath, "version"}
	ruleProbeArgv  = []string{"ssh", "-T", route, "sudo", "-n", "-l", paths.AdminBinaryPath, "member", "serve"}
	serveArgv      = []string{"ssh", "-T", route, "sudo", "-n", paths.AdminBinaryPath, "member", "serve"}
)

// sshWorld is a serving host reached over a fake ssh: the route check and the rule probe pass,
// and member serve's add answers seat 1 under the podman prefix unless serve is set; its list
// answers list (an empty list for the prefix asked when unset), its reissue the handle's issued
// answer. request is the last add's, requests every request's.
type sshWorld struct {
	fake     *execx.Fake
	request  []byte
	requests [][]byte
	list     string
	serve    func(req []byte) (execx.Result, error)
}

func newSSHWorld(t *testing.T) *sshWorld {
	t.Helper()
	w := &sshWorld{fake: &execx.Fake{}}
	w.fake.On(routeCheckArgv, execx.Result{Stdout: []byte("teamchat-admin 1\n")})
	w.fake.On(ruleProbeArgv, execx.Result{Stdout: []byte(paths.AdminBinaryPath + " member serve\n")})
	w.fake.OnFunc(serveArgv, func(c execx.Cmd) (execx.Result, error) {
		if c.Stdin == nil {
			return execx.Result{}, errors.New("member serve was given no request on stdin")
		}
		req, err := io.ReadAll(c.Stdin)
		if err != nil {
			return execx.Result{}, err
		}
		w.requests = append(w.requests, req)
		var asked struct{ Op, Team, Prefix, Handle string }
		if err := json.Unmarshal(req, &asked); err != nil {
			return execx.Result{}, err
		}
		switch {
		case asked.Op == "list" && w.list != "":
			return execx.Result{Stdout: []byte(w.list + "\n")}, nil
		case asked.Op == "list":
			return execx.Result{Stdout: []byte(`{"v":1,"team":"` + asked.Team + `","prefix":"` + asked.Prefix + `","members":[]}` + "\n")}, nil
		case asked.Op == "reissue":
			return execx.Result{Stdout: []byte(issuedAnswer(asked.Handle) + "\n")}, nil
		}
		w.request = req
		if w.serve != nil {
			return w.serve(req)
		}
		return execx.Result{Stdout: []byte(issuedAnswer("fedora-desktop.1+local.podman") + "\n")}, nil
	})
	return w
}

func mustPrefix(t *testing.T, s string) proto.Prefix {
	t.Helper()
	p, ok := proto.ParsePrefix(s)
	if !ok {
		t.Fatalf("prefix %q", s)
	}
	return p
}

func (w *sshWorld) issueAs(t *testing.T, is Issue) ([]byte, error) {
	t.Helper()
	return (&SSHIssuer{Runner: w.fake, Route: route}).Issue(context.Background(), is)
}

func (w *sshWorld) issue(t *testing.T) ([]byte, error) {
	t.Helper()
	return w.issueAs(t, Issue{Team: alpha(t), Prefix: mustPrefix(t, "fedora-desktop+local.podman"), Avoid: []string{"2", "5"}})
}

func (w *sshWorld) argvs() [][]string {
	var out [][]string
	for _, c := range w.fake.Calls() {
		out = append(out, append([]string{c.Name}, c.Args...))
	}
	return out
}

// SPEC-seat-add S12, S13, S14, S15: the route is checked, the rule probed, then member serve runs
// with exactly its argv (never ssh -t, nothing secret) and the request on stdin; the answer is
// returned in memory.
func TestSSHIssuerChecksProbesAndIssuesOverTheRoute(t *testing.T) {
	w := newSSHWorld(t)
	doc, err := w.issue(t)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(doc, []byte(answerMark)) {
		t.Errorf("the answer was not returned: %s", doc)
	}
	want := [][]string{routeCheckArgv, ruleProbeArgv, serveArgv}
	if got := w.argvs(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("ssh ran\n%q\nwant\n%q", got, want)
	}
	for _, argv := range w.argvs() {
		if slices.Contains(argv, "-t") {
			t.Errorf("ssh -t ran: %q", argv)
		}
	}
	wantReq := `{"v":1,"op":"add","team":"alpha","prefix":"fedora-desktop+local.podman","avoid":["2","5"],"human_text":false}`
	if string(w.request) != wantReq {
		t.Errorf("request\n%s\nwant\n%s", w.request, wantReq)
	}
}

// An empty avoid is still the key member serve requires, as an empty list.
func TestSSHIssuerSendsAnEmptyAvoid(t *testing.T) {
	w := newSSHWorld(t)
	if _, err := w.issueAs(t, Issue{Team: alpha(t), Prefix: mustPrefix(t, "fedora-desktop+local.host"), HumanText: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(w.request), `"avoid":[],"human_text":true`) {
		t.Errorf("request %s", w.request)
	}
}

// S12: a route that fails is ssh's last stderr line, naming the route; nothing else runs.
func TestSSHIssuerRefusesARouteDown(t *testing.T) {
	w := newSSHWorld(t)
	w.fake.On(routeCheckArgv, execx.Result{ExitCode: 255, Stderr: []byte("debug noise\nssh: connect to host serve-host port 22: Connection refused\n")})
	_, err := w.issue(t)
	if err == nil || errors.Is(err, ErrNoSudoRule) {
		t.Fatalf("err = %v", err)
	}
	want := "the serving host of team alpha could not be reached over ssh (serve-host): ssh: connect to host serve-host port 22: Connection refused"
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "debug noise") {
		t.Errorf("err = %v", err)
	}
	if n := len(w.fake.Calls()); n != 1 {
		t.Errorf("%d commands ran after the route failed", n)
	}
}

// S14: the probe's exit 255 is ssh's own failure (S12's refusal); any other non-zero is the
// missing rule, refused 78 quoting D1's rule; nothing is issued either way.
func TestSSHIssuerTellsTheMissingRuleByExitCode(t *testing.T) {
	for _, tc := range []struct {
		code   int
		noRule bool
	}{{255, false}, {1, true}} {
		w := newSSHWorld(t)
		w.fake.On(ruleProbeArgv, execx.Result{ExitCode: tc.code, Stderr: []byte("sudo: a password is required\n")})
		_, err := w.issue(t)
		if err == nil || errors.Is(err, ErrNoSudoRule) != tc.noRule {
			t.Fatalf("exit %d: err = %v", tc.code, err)
		}
		if tc.noRule && !strings.Contains(err.Error(), SudoersRule) {
			t.Errorf("the refusal does not quote the rule: %v", err)
		}
		if !tc.noRule && !strings.Contains(err.Error(), "could not be reached over ssh (serve-host)") {
			t.Errorf("exit 255 is not the route's refusal: %v", err)
		}
		if w.fake.Called(strings.Join(serveArgv, " ")) {
			t.Errorf("exit %d: member serve ran", tc.code)
		}
	}
}

// S19: a failed issue carries ssh's exit and the last stderr line, never stdout, and stdout is
// cleared.
func TestSSHIssuerFailureCarriesStderrOnlyAndClearsStdout(t *testing.T) {
	w := newSSHWorld(t)
	partial := []byte(`{"v":1,"handle":"fedora-desktop.1+local.podman","bundle":{"secret":"` + answerMark + `"}`)
	w.serve = func([]byte) (execx.Result, error) {
		return execx.Result{ExitCode: 70, Stdout: partial, Stderr: []byte("first line\nteamchat-admin: status refresh failed\n")}, nil
	}
	doc, err := w.issue(t)
	if err == nil || doc != nil {
		t.Fatalf("doc %q err %v", doc, err)
	}
	if !strings.Contains(err.Error(), "exited 70") || !strings.Contains(err.Error(), "teamchat-admin: status refresh failed") {
		t.Errorf("err = %v", err)
	}
	if strings.Contains(err.Error(), answerMark) || strings.Contains(err.Error(), "first line") {
		t.Errorf("the failure shows more than the last stderr line: %v", err)
	}
	if bytes.Contains(partial, []byte(answerMark)) {
		t.Error("stdout was not cleared")
	}
}

// S25 over the route: member serve's state refusal is the typed Refused.
func TestSSHIssuerReadsTheStateRefusal(t *testing.T) {
	w := newSSHWorld(t)
	w.serve = func([]byte) (execx.Result, error) {
		a := stateRefusal("fedora-desktop.1+local.podman", "enrolled")
		a.res.ExitCode = 70
		return a.res, nil
	}
	_, err := w.issue(t)
	refused, ok := errors.AsType[*staterefusal.Refused](err)
	if !ok || refused.State != "enrolled" {
		t.Fatalf("err = %v", err)
	}
}

// S18: D1's sudoers rule allows exactly the command member serve's argv runs under sudo -n. Its
// arguments are matched whole: no wildcard, and no `""`, which means "no arguments" only as a
// Cmnd's entire argument list, so after `member serve` it would match nothing.
func TestSudoersRuleIsTheServeArgv(t *testing.T) {
	cmd := sshServeArgv(route)[5:]
	want := `<owner-login> ALL=(root) NOPASSWD: ` + strings.Join(cmd, " ")
	if SudoersRule != want {
		t.Errorf("SudoersRule\n%s\nwant\n%s", SudoersRule, want)
	}
	for _, bad := range []string{"*", "?", "[", `""`} {
		if strings.Contains(SudoersRule, bad) {
			t.Errorf("the rule holds %s", bad)
		}
	}
}

// S18: the docs give the serving host's IaC exactly the rule the verb quotes in its refusal, and
// the exact command it runs, so a change to either reaches the docs.
func TestDocsGiveTheSudoersRuleAndTheServeArgv(t *testing.T) {
	doc, err := os.ReadFile("../../../../docs/agent-bus-cross-network.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{SudoersRule, strings.Join(sshServeArgv("<route>"), " ")} {
		if !bytes.Contains(doc, []byte(want)) {
			t.Errorf("docs/agent-bus-cross-network.md does not hold\n%s", want)
		}
	}
}
