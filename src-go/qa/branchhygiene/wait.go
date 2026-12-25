package branchhygiene

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
)

// CleanupWait is how long a push to the default branch gives its merged branches to go. A merged
// branch can be deleted only after the push that merges it, so a run that judged at once would
// fail on every landing. The workflow's own time limit must be longer (TestTheJobOutlastsTheWait).
const CleanupWait = 30 * time.Minute

// cleanupPoll is the pause between two looks at origin.
const cleanupPoll = time.Minute

// isLanding is whether GitHub started this run for a push to the default branch. Anything else, an
// unknown or missing value included, is judged at once.
func isLanding(getenv func(string) string) bool {
	return getenv("GITHUB_EVENT_NAME") == "push" && getenv("GITHUB_REF") == "refs/heads/"+defaultBranch
}

// judge reads the branches and judges them. On a landing it looks again, for CleanupWait at most,
// while the judgement holds a merged branch; the last judgement is the one returned, whole.
func judge(env Env, root string, pol Policy, errOut *emit.Emitter) ([]Branch, []Finding, error) {
	landing := isLanding(env.Getenv)
	start := env.Now()
	for {
		branches, err := readBranches(env, root)
		if err != nil {
			return nil, nil, err
		}
		now := env.Now()
		findings := Evaluate(pol, branches, now)
		left := mergedNames(findings)
		if !landing || len(left) == 0 || now.Sub(start) >= CleanupWait {
			return branches, findings, nil
		}
		errOut.Line("waiting for the clean-up after this landing: " + strings.Join(left, ", "))
		env.Sleep(cleanupPoll)
		if err := fetch(env, root); err != nil {
			return nil, nil, err
		}
	}
}

// mergedNames is the branches the judgement fails as merged and not deleted.
func mergedNames(findings []Finding) []string {
	var names []string
	for _, f := range findings {
		if f.Group == MergedNotDeleted {
			names = append(names, f.Branch)
		}
	}
	return names
}

// fetch brings origin's branches up to date and drops the ones that are gone.
func fetch(env Env, root string) error {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	tree, err := gittree.Open(ctx, env.Git, env.Eval, root)
	if err != nil {
		return err
	}
	res, err := git(env, tree, "fetch", "--prune", "--quiet", "origin")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("git fetch exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	return nil
}
