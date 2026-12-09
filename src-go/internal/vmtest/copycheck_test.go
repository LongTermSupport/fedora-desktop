package vmtest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Plan 00117: a script the host sends into the guest to judge it must be the one the commit
// under test carries. The host's deployed copy is authoritative on purpose, so a difference is
// made loud, never resolved by picking a side.

const staleGuestHash = "1111111111111111111111111111111111111111111111111111111111111111"

// guestCopyIs makes the guest's checkout hold a different copy of the named lab script.
func guestCopyIs(k *kit, name, hash string) {
	k.gw.remote = func(remote string) (execx.Result, bool) {
		if strings.HasPrefix(remote, "sha256sum ") && strings.HasSuffix(remote, "/"+name) {
			return execx.Result{Stdout: []byte(hash + "  " + remote[len("sha256sum "):] + "\n")}, true
		}
		return execx.Result{}, false
	}
}

// A checker that differs from the guest checkout's copy of it ends the run as a harness
// failure naming both hashes and the remedy; the checker never runs and nothing is judged.
func TestE48CheckerDifferingFromTheCommitIsAHarnessFailure(t *testing.T) {
	k := runKit(t, "pass")
	guestCopyIs(k, "guest-acceptance-server.bash", staleGuestHash)
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{
		"guest-acceptance-server.bash",
		"host " + sum("checker\n"),
		"commit " + staleGuestHash,
		"re-run " + playName + " on the host",
	} {
		k.wantErr(want)
	}
	if k.count("bash /tmp/guest-acceptance.bash") != 0 {
		t.Fatal("the mismatched checker ran")
	}
	if k.count("judge_run") != 0 || strings.Contains(k.out.String(), "verdict=") {
		t.Fatalf("a harness failure reported a product verdict: %q", k.out.String())
	}
}

// A guest whose checkout lacks the file is the same fault: the copy cannot be proven.
func TestE48CheckerMissingFromTheCheckoutIsAHarnessFailure(t *testing.T) {
	k := runKit(t, "pass")
	k.gw.remote = func(remote string) (execx.Result, bool) {
		if strings.HasPrefix(remote, "sha256sum ") {
			return execx.Result{Stderr: []byte("sha256sum: No such file\n"), ExitCode: 1}, true
		}
		return execx.Result{}, false
	}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	k.wantErr("guest-acceptance-server.bash")
	if k.count("bash /tmp/guest-acceptance.bash") != 0 {
		t.Fatal("an unproven checker ran")
	}
}

// A matching checker runs, and its hash is in the transcript as evidence the judge carries.
func TestE48MatchingCheckerRunsAndItsHashIsEvidence(t *testing.T) {
	k := runKit(t, "pass")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitOK)
	want := "VMTEST-EVIDENCE acceptance_script_sha256=" + sum("checker\n") + "\n"
	if !strings.Contains(k.read("runs/"+runID+"/transcript.log"), want) {
		t.Fatalf("the transcript lacks %q", want)
	}
}

// sameCopy answers `sha256sum <path>` as a guest whose checkout holds exactly the lab's copy of
// the file: the default of every fake guest, so only a test that wants a difference sets one.
func (k *kit) sameCopy(remote string) (execx.Result, bool) {
	path, ok := strings.CutPrefix(remote, "sha256sum ")
	if !ok {
		return execx.Result{}, false
	}
	body, err := os.ReadFile(k.path(filepath.Base(path)))
	if err != nil {
		return execx.Result{Stderr: []byte("sha256sum: " + path + ": No such file\n"), ExitCode: 1}, true
	}
	return execx.Result{Stdout: []byte(sum(string(body)) + "  " + path + "\n")}, true
}

// The scenario's own fixture is sent into the guest too, and is held to the same proof.
func TestE48PrepareFixtureDifferingFromTheCommitIsAHarnessFailure(t *testing.T) {
	k, r := prepareFixture(t, "VMTEST-GUEST-PREPARE-DONE\n", 0)
	k.fake.OnFunc([]string{"ssh"}, func(c execx.Cmd) (execx.Result, error) {
		if strings.HasPrefix(c.Args[len(c.Args)-1], "sha256sum ") {
			return execx.Result{Stdout: []byte(staleGuestHash + "  x\n")}, nil
		}
		return execx.Result{}, nil
	})
	err := r.prepare(context.Background())
	if err == nil || !strings.Contains(err.Error(), "guest-prepare-scen.bash") || !strings.Contains(err.Error(), staleGuestHash) {
		t.Fatalf("got %v", err)
	}
	if k.count("bash /tmp/guest-prepare.bash") != 0 {
		t.Fatal("the mismatched fixture ran")
	}
}

// Task 2.1: a lab whose deployed checker is not the host checkout's copy is refused before
// anything boots, so no hour-long run starts whose verdict could not mean anything.
func TestE49StaleDeployedCheckerIsRefusedBeforeBooting(t *testing.T) {
	k := runKit(t, "pass")
	k.writeAbs(filepath.Join(filepath.Dir(k.home), guestLabDir, "guest-acceptance-server.bash"), "a newer checker\n")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{"guest-acceptance-server.bash", "differs from the checkout", "re-run " + playName + " on the host"} {
		k.wantErr(want)
	}
	if k.count("virt-install") != 0 || k.count("qemu-img") != 0 {
		t.Fatal("a stale lab booted a guest")
	}
}

// A checkout that lacks the checker cannot vouch for the deployed one: refused the same way.
func TestE49CheckoutWithoutTheCheckerIsRefused(t *testing.T) {
	k := runKit(t, "pass")
	if err := os.Remove(filepath.Join(filepath.Dir(k.home), guestLabDir, "guest-acceptance-server.bash")); err != nil {
		t.Fatal(err)
	}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	k.wantErr("guest-acceptance-server.bash")
	if k.count("virt-install") != 0 {
		t.Fatal("an unvouched lab booted a guest")
	}
}
