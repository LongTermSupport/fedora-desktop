package admin

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// serveAdd is member serve's add request for the test team's prefix.
const serveAdd = `{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":["2"],"human_text":true}`

// SPEC-seat-add S15, S17: member serve's add runs member add --seat next with the request's
// avoid, the prefix's type as the kind and a password credential, and answers member add's
// document; its reissue runs member reissue for the handle with a password.
func TestMemberServeRunsTheAddAndTheReissue(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	w.ok(t, "", addArgs("1", "password")...)
	d := decodeDoc(t, w.ok(t, serveAdd, "member", "serve"))
	if d.Handle != "myrepo.3+desk.podman" || d.Bundle == nil || !w.signsIn(t, d.Handle, d.Bundle.Secret) {
		t.Fatalf("serve add avoiding 2: %+v, want seat 3 issued with a password", d)
	}
	r := decodeDoc(t, w.ok(t, `{"v":1,"op":"reissue","team":"alpha","handle":"myrepo.3+desk.podman"}`, "member", "serve"))
	if r.Handle != d.Handle || r.Bundle == nil || r.Bundle.Secret == d.Bundle.Secret || !w.signsIn(t, r.Handle, r.Bundle.Secret) {
		t.Fatalf("serve reissue: %+v", r)
	}
	if w.signsIn(t, d.Handle, d.Bundle.Secret) {
		t.Fatal("the old credential still signs in after the reissue")
	}
}

// The list op is in the request's schema now and answered by Task 3.1's member list; until
// then a valid list request fails 1, naming what is missing, and prints nothing.
func TestMemberServeListWaitsForMemberList(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	out := w.verb(`{"v":1,"op":"list","team":"alpha","prefix":"myrepo+host.host"}`, "member", "serve")
	if out.code != term.ExitFailure || out.stdout != "" || !strings.Contains(out.stderr, "member list") {
		t.Fatalf("serve list: %+v", out)
	}
}

// SPEC-seat-add S16: every malformed request, and any argument, is 64 before any work: one
// line naming the fault, nothing on stdout, nothing issued.
func TestMemberServeRefusesAllButTheThreeRequests(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	big := `{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","human_text":true,"avoid":["` + strings.Repeat("1", 5000) + `"]}`
	for name, c := range map[string]struct {
		stdin string
		args  []string
		says  string
	}{
		"an argument":         {serveAdd, []string{"--team", "alpha"}, "no arguments"},
		"empty stdin":         {"", nil, "request"},
		"over the cap":        {big, nil, "4096"},
		"not JSON":            {"{v:1}", nil, "request"},
		"content after":       {serveAdd + " {}", nil, "request"},
		"repeated key":        {`{"v":1,"v":1,"op":"list","team":"alpha","prefix":"myrepo+desk.podman"}`, nil, "request"},
		"version 2":           {`{"v":2,"op":"list","team":"alpha","prefix":"myrepo+desk.podman"}`, nil, "v"},
		"unknown op":          {`{"v":1,"op":"retire","team":"alpha","handle":"myrepo.1+desk.podman"}`, nil, "op"},
		"unknown key":         {`{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":[],"human_text":true,"credential":"token"}`, nil, "credential"},
		"key of another op":   {`{"v":1,"op":"list","team":"alpha","prefix":"myrepo+desk.podman","handle":"myrepo.1+desk.podman"}`, nil, "handle"},
		"missing key":         {`{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":[]}`, nil, "human_text"},
		"bad team":            {`{"v":1,"op":"list","team":"Not A Team","prefix":"myrepo+desk.podman"}`, nil, "team"},
		"lxc prefix":          {`{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.lxc","avoid":[],"human_text":true}`, nil, "podman or host"},
		"lxc handle":          {`{"v":1,"op":"reissue","team":"alpha","handle":"myrepo.1+desk.lxc"}`, nil, "podman or host"},
		"the probe":           {`{"v":1,"op":"reissue","team":"alpha","handle":"teamchat.probe+desk.host"}`, nil, "handle"},
		"bad avoid":           {`{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":["x y"],"human_text":true}`, nil, "avoid"},
		"human_text a string": {`{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":[],"human_text":"yes"}`, nil, "human_text"},
	} {
		out := w.verb(c.stdin, append([]string{"member", "serve"}, c.args...)...)
		if out.code != term.ExitUsage || out.stdout != "" || !strings.Contains(out.stderr, c.says) || strings.Count(strings.TrimSpace(out.stderr), "\n") != 0 {
			t.Errorf("%s: %+v, want 64 naming %q in one line", name, out, c.says)
		}
	}
	if d := decodeDoc(t, w.ok(t, `{"v":1,"op":"add","team":"alpha","prefix":"myrepo+desk.podman","avoid":[],"human_text":false}`, "member", "serve")); d.Handle != "myrepo.1+desk.podman" {
		t.Fatalf("a refused request issued a seat: the first add answered %q", d.Handle)
	}
}
