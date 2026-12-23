package pushgate

import (
	"context"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/unsigned"
)

// unsignedRefusal is a push of commits with no signature to a branch that heads for a protected
// line, which that line's repository rule would refuse only at the last push.
type unsignedRefusal struct {
	ref   prepush.Ref
	found []unsigned.Commit
	base  string
}

func (u *unsignedRefusal) Error() string { return "commits with no signature" }

// unsignedCommits refuses a push to a ci/ branch or a protected line that adds a commit with no
// signature: F44's rule ("Commits must have verified signatures") refuses it at the push to F44,
// an hour of CI later and with every branch built on the commit to rebuild (issue 601). The
// commits are those the pushed commit has beyond the protected lines' tips, the range that rule
// judges; with no tip known, beyond the branch's own old tip. A work branch is a backup and is not
// judged. A push that is a line's own tip adds nothing.
func (g *gate) unsignedCommits(ctx context.Context, ref prepush.Ref) error {
	if ref.Deletes() || ref.LocalID == ref.RemoteID {
		return nil
	}
	pol, err := g.policy()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(ref.RemoteRef, ciPrefix) && protected(pol, ref.RemoteRef) == "" {
		return nil
	}
	tips, err := g.lineTips(ctx)
	if err != nil {
		return err
	}
	bases := make([]string, 0, len(tips)+1)
	for _, t := range tips {
		if t.sha == ref.LocalID {
			return nil
		}
		bases = append(bases, t.sha)
	}
	base := "<the line's tip>"
	switch {
	case len(bases) > 0:
		base = bases[0]
	case ref.RemoteID != prepush.ZeroID:
		bases, base = []string{ref.RemoteID}, ref.RemoteID
	}
	found, err := unsigned.Find(ctx, g.env.Runner, g.env.Cwd, ref.LocalID, bases)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	return &unsignedRefusal{ref: ref, found: found, base: base}
}

func (g *gate) unsignedRefused(u *unsignedRefusal) {
	g.errOut.Line("qa-push-gate: " + u.ref.RemoteRef + " at " + u.ref.LocalID[:short])
	for _, l := range unsigned.Lines(u.found, u.base) {
		g.errOut.Line(l)
	}
}
