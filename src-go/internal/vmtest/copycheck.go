package vmtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// guestLabDir is where the lab's guest scripts live in the repository.
const guestLabDir = "files/home/.local/share/vmtest"

// sha256RE is a hash as sha256sum prints it; anything else is no proof.
var sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// commitCopyURL is where the commit under test holds a lab script, as a raw file.
func (l *lab) commitCopyURL(commit, name string) string {
	return rawURL(l.repoURL, commit, guestLabDir+"/"+name)
}

// fileHash is a local file's name and sha256.
func fileHash(local string) (name, hash string, err error) {
	body, err := os.ReadFile(local)
	if err != nil {
		return "", "", failf("cannot read %s to prove it matches the commit: %v", local, err)
	}
	sum := sha256.Sum256(body)
	return filepath.Base(local), hex.EncodeToString(sum[:]), nil
}

// provenCopy is the hash of a lab script about to be sent into the guest, after the guest read the
// commit under test's copy of it from the raw-file URL and found the same bytes. The host's
// deployed copy stays authoritative on purpose, so a difference is a harness failure and never a
// choice of side: a checker taken from the tested commit would let a commit weaken its own
// acceptance test. The commit's copy is read by URL, not from the guest's checkout, which run.bash
// clones late and a failed run.bash never clones. The class this closes: a script the host sends to
// judge or prepare the guest, sent without proof that it is the commit's.
func (r *running) provenCopy(ctx context.Context, local string) (string, error) {
	name, host, err := fileHash(local)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	rc, err := r.g.stream(ctx, hashLimit, "set -o pipefail; curl -fsSL '"+r.l.commitCopyURL(r.commit, name)+"' | sha256sum", &out)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out.String())
	if !rc.ok() || len(fields) == 0 || !sha256RE.MatchString(fields[0]) {
		return "", failf("the guest could not read %s at commit %s, so the copy about to run cannot be proven to be that commit's (stage: harness): its read %s and printed %q; re-run %s on the host", name, r.commit[:12], rc, strings.TrimSpace(out.String()), playName)
	}
	if fields[0] != host {
		return "", failf("%s differs from the commit under test (stage: harness): host %s, commit %s; re-run %s on the host", name, host, fields[0], playName)
	}
	return host, nil
}

// fixtureMatchesCommit gives the scenario's fixture, when it ships one, the same pre-boot proof
// as the checker, so a stale fixture is refused before the hour-long provisioning and not after.
func (c *cli) fixtureMatchesCommit(ctx context.Context, l *lab, s scenarioFacts, commit string) error {
	script := l.at("guest-prepare-" + s.ID + ".bash")
	have, err := haveFile(script)
	if err != nil {
		return failf("%v", err)
	}
	if !have {
		return nil
	}
	return c.deployedMatchesCommit(ctx, l, script, commit)
}

// noteCopyEvidence records a proven script's hash where the judge reads evidence from.
func (r *running) noteCopyEvidence(key, hash string) {
	r.note(fmt.Sprintf("VMTEST-EVIDENCE %s=%s\n", key, hash))
}

// deployedMatchesCommit refuses a run, before anything boots, whose deployed lab script is not the
// commit under test's copy: the lab was not redeployed since the commit changed, and an acceptance
// run on it could not mean what its verdict says (Plan 00117 Task 2.1). It is the early half of
// provenCopy, which proves the same inside the guest.
func (c *cli) deployedMatchesCommit(ctx context.Context, l *lab, deployed, commit string) error {
	name, have, err := fileHash(deployed)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if _, err = c.env.Runner.Run(ctx, execx.Cmd{Name: "curl", Args: []string{"-fsSL", l.commitCopyURL(commit, name)}, Stdout: &body, Stderr: c.env.Stderr}); err != nil {
		return ctxErr(ctx, failf("could not fetch commit %s's %s, which vouches for the deployed copy (stage: harness): %v; once it can be fetched, re-run %s on the host", commit[:12], name, err, playName))
	}
	sum := sha256.Sum256(body.Bytes())
	if want := hex.EncodeToString(sum[:]); want != have {
		return failf("the deployed %s differs from the commit under test (stage: harness): deployed %s, commit %s; re-run %s on the host", name, have, want, playName)
	}
	return nil
}
