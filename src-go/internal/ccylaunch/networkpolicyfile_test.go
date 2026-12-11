package ccylaunch

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/netpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// F28 (Plan 00286 Task 2.5): `ccy --network-policy-file` prints the checkout's network policy
// file on the host, the one `_ccy-network-policy launch` reads, and nothing else.
func TestNetworkPolicyFilePrintsTheCheckoutsFile(t *testing.T) {
	r := newRun(install(t), networkPolicyFileFlag)
	r.front.Environ = []string{"HOME=/srv/owner-home", "PATH=/usr/bin"}
	r.front.Dir = "/srv/checkout"
	if code := r.start(t); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.stderr)
	}
	if want := netpolicy.HostFile("/srv/owner-home", "/srv/checkout") + "\n"; r.stdout.String() != want {
		t.Errorf("stdout %q, want %q", r.stdout, want)
	}
	if r.stderr.Len() != 0 || len(r.execer.Execs()) != 0 || len(r.runner.Calls()) != 0 {
		t.Errorf("stderr %q, execs %v, runs %v: want none", r.stderr, r.execer.Execs(), r.runner.Calls())
	}
}

func TestNetworkPolicyFileTakesNoArgument(t *testing.T) {
	r := newRun(install(t), networkPolicyFileFlag, "where").env("HOME=/srv/owner-home")
	if code := r.start(t); code != term.ExitUsage {
		t.Fatalf("exit %d, want %d", code, term.ExitUsage)
	}
	if r.stdout.Len() != 0 || !strings.Contains(r.stderr.String(), networkPolicyFileUsage) {
		t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
}

func TestNetworkPolicyFileNeedsAHome(t *testing.T) {
	r := newRun(install(t), networkPolicyFileFlag)
	r.front.Environ = []string{"PATH=/usr/bin"}
	r.front.Dir = "/srv/checkout"
	if code := r.start(t); code != term.ExitFailure {
		t.Fatalf("exit %d, want %d", code, term.ExitFailure)
	}
	if r.stdout.Len() != 0 || !strings.Contains(r.stderr.String(), "HOME") {
		t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
}

func TestNetworkPolicyFileUnderLegacyHandsOver(t *testing.T) {
	dir := install(t)
	r := newRun(dir, networkPolicyFileFlag).env("HOME=/srv/owner-home", LegacyEnv+"=1")
	r.start(t)
	r.handedOver(t, dir)
}
