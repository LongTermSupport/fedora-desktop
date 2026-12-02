package sessions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// Plan 00265 R85: a project's hooks daemon finds the sessions to warn by their context sidecars,
// so a ccy project with none is named before anything is signalled, never a bare exit 1 from
// the daemon in the middle of the delivery.

func TestACcyProjectWithNoContextSidecarIsNamedBeforeAnythingIsSignalled(t *testing.T) {
	h := newHarness(t)
	a, ccyOnly := h.project("a", true), h.project("ccy-only", true)
	h.noSidecars(ccyOnly)
	h.okCLI(a)
	h.sessions("cc-a 1 "+a, "ccy-c 0 "+ccyOnly)
	containerRoute(h)
	h.fake.On([]string{"podman", "exec"}, execx.Result{})
	if _, err := h.app.checkProjects(context.Background(), "reboot-warning"); !errors.Is(err, errReported) {
		t.Fatalf("got %v", err)
	}
	contains(t, "refusal", h.stderr(),
		"these live sessions cannot be warned: no session in their project has written a context sidecar",
		"  ccy-c  in "+ccyOnly+" (in container c_yolo)",
		"context_sidecar",
		"Nothing was signalled.")
	if h.count(cli(a)+" signal reboot-warning") != 0 {
		t.Fatal("nothing is signalled")
	}
}

func TestASidecarInTheProjectsOwnUntrackedTreeCounts(t *testing.T) {
	h := newHarness(t)
	ccyOnly := h.project("ccy-only", true)
	h.noSidecars(ccyOnly)
	h.sidecar(ccyOnly, "untracked/context-sidecar/s2.json")
	h.sessions("ccy-c 0 " + ccyOnly)
	containerRoute(h)
	h.fake.On([]string{"podman", "exec"}, execx.Result{})
	projects, err := h.app.checkProjects(context.Background(), "reboot-warning")
	if err != nil || len(projects) != 1 {
		t.Fatalf("the daemon's own checkout keeps its sidecars in untracked/: %+v %v", projects, err)
	}
}

func TestATempOrDotFileIsNotASidecar(t *testing.T) {
	h := newHarness(t)
	ccyOnly := h.project("ccy-only", true)
	h.noSidecars(ccyOnly)
	h.sidecar(ccyOnly, ".claude/hooks-daemon/untracked/context-sidecar/.s1.json")
	h.sidecar(ccyOnly, ".claude/hooks-daemon/untracked/context-sidecar/s1.json.tmp")
	h.sidecar(ccyOnly, ".claude/hooks-daemon/untracked/context-sidecar/s1.operator-signal")
	h.sidecar(ccyOnly, ".claude/hooks-daemon/untracked/context-sidecar/dir.json/x")
	h.sessions("ccy-c 0 " + ccyOnly)
	containerRoute(h)
	h.fake.On([]string{"podman", "exec"}, execx.Result{})
	if _, err := h.app.checkProjects(context.Background(), "reboot-warning"); !errors.Is(err, errReported) {
		t.Fatalf("only a regular <session>.json is a sidecar: %v", err)
	}
}

func TestACcOnlyProjectWithNoSidecarIsSaidAndLeftOutNotRefused(t *testing.T) {
	h := newHarness(t)
	a, b := h.project("a", true), h.project("b", true)
	h.noSidecars(b)
	h.okCLI(a)
	h.okCLI(b)
	h.sessions("cc-a 1 "+a, "cc-b 0 "+b)
	h.tmuxOut("list-panes", "")
	h.fake.On([]string{"ps"}, execx.Result{})
	projects, err := h.app.checkProjects(context.Background(), "reboot-warning")
	if err != nil || len(projects) != 1 || projects[0].Dir != a {
		t.Fatalf("a cc-only project with no sidecar has no session the daemon could reach: %+v %v", projects, err)
	}
	contains(t, "said", h.stderr(), "Not signalled: no session in "+b+" has written a context sidecar")
}

func TestAWithdrawalLeavesOutAProjectWithNoSidecar(t *testing.T) {
	h := newHarness(t)
	a, b := h.project("a", true), h.project("b", true)
	h.noSidecars(b)
	h.sessions("cc-a 1 "+a, "ccy-c 0 "+b)
	containerRoute(h)
	projects, err := h.app.checkProjects(context.Background(), "reboot-cancelled")
	if err != nil || len(projects) != 1 || projects[0].Dir != a {
		t.Fatalf("a project no warning reached has nothing to withdraw: %+v %v", projects, err)
	}
	contains(t, "said", h.stderr(), "Not signalled: no session in "+b+" has written a context sidecar")
}

func TestASidecarDirectoryThatCannotBeReadRefuses(t *testing.T) {
	h := newHarness(t)
	ccyOnly := h.project("ccy-only", true)
	h.noSidecars(ccyOnly)
	h.sidecar(ccyOnly, ".claude/hooks-daemon/untracked/context-sidecar")
	h.sessions("ccy-c 0 " + ccyOnly)
	containerRoute(h)
	h.fake.On([]string{"podman", "exec"}, execx.Result{})
	if _, err := h.app.checkProjects(context.Background(), "reboot-warning"); !errors.Is(err, errReported) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(h.stderr(), "could not be read") {
		t.Fatalf("an unreadable sidecar directory is not read as none:\n%s", h.stderr())
	}
}
