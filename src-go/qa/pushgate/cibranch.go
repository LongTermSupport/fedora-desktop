package pushgate

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
)

// CIBranchRuleID is the identifier of a refused ci/ branch start; CLAUDE/QA.md documents it.
const CIBranchRuleID = "ci-branch-not-at-line-tip"

const ciPrefix = "refs/heads/ci/"

// lineTip is a protected line's tip as the checkout knows it on the remote.
type lineTip struct{ line, sha string }

// ciBranchStart refuses a push that creates a ci/ branch anywhere but a protected line's tip.
// GitHub diffs a new branch against the parent of the deepest commit the push carries, so a
// ci/ branch created at a commit the remote already holds (the work branch was pushed first)
// has no changed file in its push event. Started at a line's tip, the
// branch then moves to the commit as a fast-forward, which GitHub diffs against that tip.
func (g *gate) ciBranchStart(ctx context.Context, ref prepush.Ref) error {
	if ref.RemoteID != prepush.ZeroID || ref.Deletes() || !strings.HasPrefix(ref.RemoteRef, ciPrefix) {
		return nil
	}
	tips, err := g.lineTips(ctx)
	if err != nil {
		return err
	}
	for _, t := range tips {
		if t.sha == ref.LocalID {
			return nil
		}
	}
	held, moved, err := g.relateToLines(ctx, ref.LocalID, tips)
	if err != nil {
		return err
	}
	return &ciStartRefusal{ref: ref, tips: tips, held: held, moved: moved}
}

// relateToLines splits the lines that matter to a pushed commit: held are those that already
// contain it, moved those whose tip the commit lacks (the commit was built on an older tip, so a
// branch started at the new tip could not be fast-forwarded to it). A line the commit descends
// from is neither. The commit was built on the one line it is nearest to; when that is a line it
// descends from (a current tip), no line has moved on from it and none is named (issue 651).
func (g *gate) relateToLines(ctx context.Context, sha string, tips []lineTip) (held, moved []lineTip, err error) {
	var candidates []lineTip
	descended := map[string]bool{}
	for _, t := range tips {
		contains, err := g.isAncestor(ctx, sha, t.sha)
		if err != nil {
			return nil, nil, err
		}
		if contains {
			held = append(held, t)
			continue
		}
		descends, err := g.isAncestor(ctx, t.sha, sha)
		if err != nil {
			return nil, nil, err
		}
		descended[t.line] = descends
		candidates = append(candidates, t)
	}
	nearest, err := g.nearest(ctx, sha, candidates)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range nearest {
		if descended[t.line] {
			return held, nil, nil
		}
	}
	return held, nearest, nil
}

// nearest keeps, of the lines a commit lacks, those it is nearest to: it was built on one of
// several lines, and naming the others would send it to merge a line it never used.
func (g *gate) nearest(ctx context.Context, sha string, lines []lineTip) ([]lineTip, error) {
	if len(lines) < 2 {
		return lines, nil
	}
	var kept []lineTip
	best := -1
	for _, t := range lines {
		out, err := g.git(ctx, "rev-list", "--count", sha, "^"+t.sha)
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(out))
		if err != nil {
			return nil, fmt.Errorf("git rev-list --count: %q is no count: %w", strings.TrimSpace(out), err)
		}
		switch {
		case best < 0 || n < best:
			best, kept = n, []lineTip{t}
		case n == best:
			kept = append(kept, t)
		}
	}
	return kept, nil
}

// isAncestor is whether older is an ancestor of newer. Exit 1 of merge-base is "not an ancestor";
// any other failure cannot judge.
func (g *gate) isAncestor(ctx context.Context, older, newer string) (bool, error) {
	cmd, err := g.gitCmd(ctx, "merge-base", "--is-ancestor", older, newer)
	if err != nil {
		return false, err
	}
	res, err := g.env.Runner.Run(ctx, cmd)
	switch {
	case err != nil:
		return false, err
	case res.TimedOut || res.Leftover:
		return false, fmt.Errorf("git merge-base: %w", res.CutShort())
	case res.Code != 0 && res.Code != 1:
		return false, fmt.Errorf("git merge-base: exit %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	return res.Code == 0, nil
}

// lineTips is the tip of each protected line the checkout's remote-tracking refs know.
func (g *gate) lineTips(ctx context.Context) ([]lineTip, error) {
	pol, err := g.policy()
	if err != nil {
		return nil, err
	}
	args := []string{"for-each-ref", "--format=%(refname) %(objectname)"}
	for _, line := range pol.Exempt {
		args = append(args, "refs/remotes/"+g.remote+"/"+line)
	}
	listed, err := g.git(ctx, args...)
	if err != nil {
		return nil, err
	}
	var tips []lineTip
	for row := range strings.Lines(listed) {
		name, sha, ok := strings.Cut(strings.TrimSpace(row), " ")
		if ok {
			tips = append(tips, lineTip{line: strings.TrimPrefix(name, "refs/remotes/"+g.remote+"/"), sha: sha})
		}
	}
	return tips, nil
}

// git runs git in the checkout; anything but a clean exit is an error.
func (g *gate) git(ctx context.Context, args ...string) (string, error) {
	cmd, err := g.gitCmd(ctx, args...)
	if err != nil {
		return "", err
	}
	res, err := g.env.Runner.Run(ctx, cmd)
	switch {
	case err != nil:
		return "", err
	case res.TimedOut || res.Leftover:
		return "", fmt.Errorf("git %s: %w", args[0], res.CutShort())
	case res.Code != 0:
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], res.Code, strings.TrimSpace(res.Stderr))
	}
	return res.Stdout, nil
}

type ciStartRefusal struct {
	ref  prepush.Ref
	tips []lineTip
	// held are the lines that already contain the pushed commit.
	held []lineTip
	// moved are the lines whose tip the pushed commit lacks: it was built on an older tip.
	moved []lineTip
}

func (c *ciStartRefusal) Error() string {
	return "a new ci/ branch must start at a protected line's tip"
}

func (g *gate) ciStartRefused(c *ciStartRefusal) {
	ref := c.ref
	g.errOut.Line("✗ qa-push-gate [" + CIBranchRuleID + "]: " + ref.RemoteRef + " at " + ref.LocalID[:short] + ": " + c.Error() + ".")
	g.errOut.Line("  GitHub diffs a new branch against the parent of the deepest commit the push carries; a")
	g.errOut.Line("  commit the remote already holds carries none, so the push event lists no changed file and")
	g.errOut.Line("  there would be no QA run. Start the branch at the tip of the line the")
	g.errOut.Line("  commit is built on (the first push, one per line):")
	for _, t := range c.held {
		g.errOut.Line("  " + ref.LocalID[:short] + " is already in " + g.remote + "/" + t.line + " (tip " + t.sha[:short] +
			"): there is nothing of it to run QA on against that line.")
	}
	for _, t := range c.moved {
		g.errOut.Line("  " + t.line + " has moved on from " + ref.LocalID[:short] + " (now " + t.sha[:short] +
			"): git fetch " + g.remote + ", then merge or rebase " + ref.LocalID[:short] + " onto " + g.remote + "/" + t.line +
			", and start the branch from the new tip:")
	}
	if len(c.tips) == 0 {
		g.errOut.Line("    (no protected line's tip is known of " + g.remote + ": git fetch " + g.remote + ", then push again)")
	}
	for _, t := range c.tips {
		g.errOut.Line("    git push " + g.remote + " " + t.sha + ":" + ref.RemoteRef + "    (" + t.line + "'s tip)")
	}
	if len(c.moved) == 0 && len(c.held) == 0 {
		g.errOut.Line("  then, only once the branch exists (it is the push just refused, which works as a second step):")
		g.errOut.Line("    git push " + g.remote + " " + ref.LocalID + ":" + ref.RemoteRef)
	}
	g.errOut.Line("  See CLAUDE/QA.md#" + CIBranchRuleID)
}
