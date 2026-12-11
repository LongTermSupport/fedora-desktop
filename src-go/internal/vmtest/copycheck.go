package vmtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// guestLabDir is where the lab's guest scripts live in a checkout, which the guest carries at the
// commit under test (Plan 00117).
const guestLabDir = "files/home/.local/share/vmtest"

// provenCopy is the hash of a lab script about to be sent into the guest, after the guest's own
// checkout (at the commit under test) was shown to hold the same bytes. The host's deployed copy
// stays authoritative on purpose, so a difference is a harness failure and never a choice of
// side: a checker taken from the tested commit would let a commit weaken its own acceptance test.
// The class this closes: a script the host sends to judge or prepare the guest, sent without
// proof that it is the commit's.
func (r *running) provenCopy(ctx context.Context, local string) (string, error) {
	name := filepath.Base(local)
	body, err := os.ReadFile(local)
	if err != nil {
		return "", failf("cannot read %s to prove it matches the commit: %v", local, err)
	}
	sum := sha256.Sum256(body)
	host := hex.EncodeToString(sum[:])
	var out bytes.Buffer
	rc, err := r.g.stream(ctx, hashLimit, "sha256sum "+consumerCheckout+"/"+guestLabDir+"/"+name, &out)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out.String())
	if rc != 0 || len(fields) == 0 {
		return "", failf("%s is not in the guest's checkout of commit %s, so the copy about to run cannot be proven to be that commit's (stage: harness): re-run %s on the host", name, r.commit[:12], playName)
	}
	if fields[0] != host {
		return "", failf("%s differs from the commit under test (stage: harness): host %s, commit %s; re-run %s on the host", name, host, fields[0], playName)
	}
	return host, nil
}

// noteCopyEvidence records a proven script's hash where the judge reads evidence from.
func (r *running) noteCopyEvidence(key, hash string) {
	r.note(fmt.Sprintf("VMTEST-EVIDENCE %s=%s\n", key, hash))
}

// deployedMatchesCheckout refuses a run, before anything boots, whose deployed lab script is
// not the host checkout's copy: the lab was not redeployed since the checkout changed, and an
// acceptance run on it could not mean what its verdict says (Plan 00117 Task 2.1). It is the
// cheap early half of provenCopy, which proves the same against the commit under test.
func (l *lab) deployedMatchesCheckout(deployed string) error {
	checkout, err := l.needCheckout()
	if err != nil {
		return err
	}
	name := filepath.Base(deployed)
	have, err := os.ReadFile(deployed)
	if err != nil {
		return failf("cannot read %s: %v", deployed, err)
	}
	want, err := os.ReadFile(filepath.Join(checkout, guestLabDir, name))
	if err != nil {
		return failf("the checkout %s has no %s to vouch for the deployed copy (stage: harness): %v; re-run %s on the host", checkout, name, err, playName)
	}
	if !bytes.Equal(have, want) {
		return failf("the deployed %s differs from the checkout's (stage: harness); re-run %s on the host", name, playName)
	}
	return nil
}
