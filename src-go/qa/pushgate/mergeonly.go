package pushgate

import (
	"context"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// MergeRuleID is the identifier of a refused protected-line move that is not a merge commit;
// CLAUDE/QA.md documents it.
const MergeRuleID = "protected-move-not-merge-commit"

// mergeRefusal is a move of a protected line to a commit that is not a merge commit whose first
// parent is the line's old tip.
type mergeRefusal struct {
	ref     prepush.Ref
	branch  string
	parents []string
}

func (m *mergeRefusal) Error() string {
	switch len(m.parents) {
	case 0:
		return "the commit has no parent"
	case 1:
		return "the commit is not a merge commit"
	}
	return "the merge commit's first parent is " + m.parents[0][:short] + ", not the line's old tip " + m.ref.RemoteID[:short]
}

// mergeOnly refuses a move of a protected line to any commit but a merge commit whose first
// parent is the line's old tip: the owner's rule of 10 Dec (issue #622) is that work lands only as
// a signed merge commit, never as a fast-forward to a topic commit, a rebase, a squash or a
// cherry-pick. A line created new has no old tip, and a branch that is not a protected line (a
// ci/ branch carries the work and the merge alike) is not held to it.
func (g *gate) mergeOnly(ctx context.Context, ref prepush.Ref) error {
	if ref.Deletes() || ref.LocalID == ref.RemoteID || ref.RemoteID == prepush.ZeroID {
		return nil
	}
	pol, err := g.policy()
	if err != nil {
		return err
	}
	branch := protected(pol, ref.RemoteRef)
	if branch == "" {
		return nil
	}
	res, err := g.env.Runner.Run(ctx, proc.Cmd{Argv: []string{"git", "rev-list", "--parents", "-n", "1", ref.LocalID}, Dir: g.env.Cwd})
	switch {
	case err != nil:
		return err
	case res.TimedOut || res.Leftover || res.Code != 0:
		return fmt.Errorf("git rev-list: exit %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	fields := strings.Fields(res.Stdout)
	if len(fields) == 0 || fields[0] != ref.LocalID {
		return fmt.Errorf("git rev-list --parents answered %q for %s", strings.TrimSpace(res.Stdout), ref.LocalID)
	}
	parents := fields[1:]
	if len(parents) >= 2 && parents[0] == ref.RemoteID {
		return nil
	}
	return &mergeRefusal{ref: ref, branch: branch, parents: parents}
}

func (g *gate) mergeRefused(m *mergeRefusal) {
	ref := m.ref
	g.errOut.Line("✗ qa-push-gate [" + MergeRuleID + "]: " + ref.RemoteRef + " at " + ref.LocalID[:short] + ": " + m.Error() + ".")
	g.errOut.Line("  " + m.branch + " is protected: work lands on it only as a signed merge commit whose first parent is")
	g.errOut.Line("  its tip (never a fast-forward to a topic commit, a rebase, a squash or a cherry-pick). Make the")
	g.errOut.Line("  merge on a ci/ branch, so CI judges the merge commit itself:")
	g.errOut.Line("    git fetch " + g.remote)
	g.errOut.Line("    git push " + g.remote + " " + g.remote + "/" + m.branch + ":refs/heads/ci/<topic>")
	g.errOut.Line("    git switch --detach " + g.remote + "/" + m.branch + " && git merge --no-ff -S <topic>")
	g.errOut.Line("    git push " + g.remote + " HEAD:refs/heads/ci/<topic>")
	g.errOut.Line("    gh run watch --interval 60    (or: gh run list --workflow qa.yml)")
	g.errOut.Line("    git push " + g.remote + " <merge-sha>:" + m.branch)
	g.errOut.Line("  See CLAUDE/QA.md#" + MergeRuleID)
}
