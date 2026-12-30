package vmtest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Plan 00117: a script the host sends into the guest to judge it must be the one the commit
// under test carries. The host's deployed copy is authoritative on purpose, so a difference is
// made loud, never resolved by picking a side. The commit's copy is read from its raw-file URL,
// by the host before anything boots and by the guest before the script runs, so the proof never
// depends on the guest having cloned anything.

const (
	staleGuestHash = "1111111111111111111111111111111111111111111111111111111111111111"
	// lacking as a commitCopies value means the commit holds no such file.
	lacking = "\x00lacking"
	// guestProofPrefix is how the guest is asked for the hash of a URL's body.
	guestProofPrefix = "set -o pipefail; curl -fsSL '"
	guestProofSuffix = "' | sha256sum"
)

// commitCopy is the body any commit holds at url, when it holds any: the lab's own copy unless
// a test says otherwise.
func (k *kit) commitCopy(url string) (string, bool) {
	at := strings.Index(url, "/"+guestLabDir+"/")
	if at < 0 || !strings.HasPrefix(url, "https://raw.githubusercontent.com/example/fedora-desktop/") {
		return "", false
	}
	name := url[at+len("/"+guestLabDir+"/"):]
	if body, set := k.commitCopies[name]; set {
		return body, body != lacking
	}
	body, err := os.ReadFile(k.path(name))
	return string(body), err == nil
}

// serveCommit makes the host's curl serve the commit's lab scripts, as raw-file URLs do.
func (k *kit) serveCommit() {
	k.fake.OnFunc([]string{"curl"}, func(c execx.Cmd) (execx.Result, error) {
		if body, ok := k.commitCopy(c.Args[len(c.Args)-1]); ok {
			return execx.Result{Stdout: []byte(body)}, nil
		}
		return execx.Result{Stderr: []byte("curl: (22) 404\n"), ExitCode: 22}, nil
	})
}

// sameCopy answers the guest's hash request as a guest that reads the commit's copy honestly: the
// default of every fake guest, so only a test that wants a difference sets one.
func (k *kit) sameCopy(remote string) (execx.Result, bool) {
	rest, ok := strings.CutPrefix(remote, guestProofPrefix)
	if !ok {
		return execx.Result{}, false
	}
	body, found := k.commitCopy(strings.TrimSuffix(rest, guestProofSuffix))
	if !found {
		return execx.Result{Stdout: []byte(sum("") + "  -\n"), Stderr: []byte("curl: (22) 404\n"), ExitCode: 22}, true
	}
	return execx.Result{Stdout: []byte(sum(body) + "  -\n")}, true
}

// guestCopyIs makes the guest read a different copy of the named lab script than the host does.
func guestCopyIs(k *kit, name, answer string) {
	k.gw.remote = func(remote string) (execx.Result, bool) {
		if strings.HasPrefix(remote, guestProofPrefix) && strings.Contains(remote, "/"+name+guestProofSuffix) {
			return execx.Result{Stdout: []byte(answer)}, true
		}
		return execx.Result{}, false
	}
}

// E75: a checker the guest finds differing from the commit's copy ends the run as a harness
// failure naming both hashes and the remedy; the checker never runs and nothing is judged.
func TestE75CheckerDifferingFromTheCommitIsAHarnessFailure(t *testing.T) {
	k := runKit(t, "pass")
	guestCopyIs(k, "guest-acceptance-server.bash", staleGuestHash+"  -\n")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{
		"guest-acceptance-server.bash",
		"host " + sum("checker\n"),
		"commit " + staleGuestHash,
		"(stage: harness)",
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

// E76: a hash that is not a sha256 is no proof: a guest whose answer cannot be read fails the run.
func TestE76UnreadableGuestHashIsAHarnessFailure(t *testing.T) {
	k := runKit(t, "pass")
	guestCopyIs(k, "guest-acceptance-server.bash", "garbage\n")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	k.wantErr("(stage: harness)")
	if k.count("bash /tmp/guest-acceptance.bash") != 0 {
		t.Fatal("an unproven checker ran")
	}
}

// E77: a matching checker runs, and its hash is in the transcript as evidence the judge carries.
func TestE77MatchingCheckerRunsAndItsHashIsEvidence(t *testing.T) {
	k := runKit(t, "pass")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitOK)
	want := "VMTEST-EVIDENCE acceptance_script_sha256=" + sum("checker\n") + "\n"
	if !strings.Contains(k.read("runs/"+runID+"/transcript.log"), want) {
		t.Fatalf("the transcript lacks %q", want)
	}
}

// E78: the guest is asked for the commit's copy by its raw-file URL, never for a path of its own
// checkout, which run.bash clones late and a failed run.bash never clones.
func TestE78GuestProofReadsTheCommitsRawFile(t *testing.T) {
	k := runKit(t, "pass")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitOK)
	want := "set -o pipefail; curl -fsSL '" +
		"https://raw.githubusercontent.com/example/fedora-desktop/" + testCommit +
		"/files/home/.local/share/vmtest/guest-acceptance-server.bash' | sha256sum"
	found := false
	for _, line := range k.lines("ssh ") {
		found = found || strings.HasSuffix(line, want)
	}
	if !found {
		t.Fatalf("no guest command was %q in %v", want, k.lines("ssh "))
	}
}

// E79: the scenario's own fixture is sent into the guest too, and is held to the same proof.
func TestE79PrepareFixtureDifferingFromTheCommitIsAHarnessFailure(t *testing.T) {
	k, r := prepareFixture(t, "VMTEST-GUEST-PREPARE-DONE\n", 0)
	k.fake.OnFunc([]string{"ssh"}, func(c execx.Cmd) (execx.Result, error) {
		if strings.HasPrefix(c.Args[len(c.Args)-1], guestProofPrefix) {
			return execx.Result{Stdout: []byte(staleGuestHash + "  -\n")}, nil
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

// E80: a lab whose deployed checker is not the tested commit's copy is refused before anything
// boots, so no hour-long run starts whose verdict could not mean anything.
func TestE80StaleDeployedCheckerIsRefusedBeforeBooting(t *testing.T) {
	k := runKit(t, "pass")
	k.commitCopies = map[string]string{"guest-acceptance-server.bash": "a newer checker\n"}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{"guest-acceptance-server.bash", "differs from the commit under test", "(stage: harness)", "re-run " + playName + " on the host"} {
		k.wantErr(want)
	}
	if k.count("virt-install") != 0 || k.count("qemu-img") != 0 {
		t.Fatal("a stale lab booted a guest")
	}
}

// E82: a scenario that reboots is sent a fixture too, and a stale one is refused before anything
// boots, not after the provisioning it would have followed.
func TestE82StaleFixtureIsRefusedBeforeBooting(t *testing.T) {
	k := runKit(t, "pass")
	k.scenario("server-fast-provision", map[string]string{"reboot_before_checks": "true"})
	k.write("guest-prepare-server-fast-provision.bash", "#!/usr/bin/bash\n")
	k.commitCopies = map[string]string{"guest-prepare-server-fast-provision.bash": "a newer fixture\n"}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{"guest-prepare-server-fast-provision.bash", "differs from the commit under test", "(stage: harness)"} {
		k.wantErr(want)
	}
	if k.count("virt-install") != 0 || k.count("qemu-img") != 0 {
		t.Fatal("a stale fixture booted a guest")
	}
}

// E76: a guest whose curl fails proves nothing, whatever hash its pipe printed.
func TestE76GuestCurlFailureIsNoProof(t *testing.T) {
	k := runKit(t, "pass")
	k.gw.remote = func(remote string) (execx.Result, bool) {
		if strings.HasPrefix(remote, guestProofPrefix) {
			return execx.Result{Stdout: []byte(sum("checker\n") + "  -\n"), ExitCode: 22}, true
		}
		return execx.Result{}, false
	}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	k.wantErr("could not read guest-acceptance-server.bash")
	k.wantErr("(stage: harness): its read exited 22 and printed ")
	if k.count("bash /tmp/guest-acceptance.bash") != 0 {
		t.Fatal("an unproven checker ran")
	}
}

// E81: a commit that lacks the checker cannot vouch for the deployed one: refused the same way.
func TestE81CommitWithoutTheCheckerIsRefused(t *testing.T) {
	k := runKit(t, "pass")
	k.commitCopies = map[string]string{"guest-acceptance-server.bash": lacking}
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	k.wantErr("guest-acceptance-server.bash")
	k.wantErr("(stage: harness)")
	if k.count("virt-install") != 0 {
		t.Fatal("an unvouched lab booted a guest")
	}
}

// E81: a fetch that fails says that it failed and why; it is no word on what the commit holds.
func TestE81AFailedFetchIsNotSaidAsAMissingChecker(t *testing.T) {
	k := runKit(t, "pass")
	k.fake.On([]string{"curl"}, execx.Result{ExitCode: 6})
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	for _, want := range []string{"could not fetch", "guest-acceptance-server.bash", "curl exited 6", "(stage: harness)"} {
		k.wantErr(want)
	}
	if strings.Contains(k.err.String(), "holds no") {
		t.Fatalf("stderr %q", k.err.String())
	}
}
