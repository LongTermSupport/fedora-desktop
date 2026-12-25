package branchhygiene

import "time"

// CleanupWait is how long a push to the default branch gives its merged branches to go. A merged
// branch can be deleted only after the push that merges it, so a run that judged at once would
// fail on every landing. The workflow's own time limit must be longer (TestTheJobOutlastsTheWait).
const CleanupWait = 30 * time.Minute

// judge reads the branches and judges them.
func judge(env Env, root string, pol Policy) ([]Branch, []Finding, error) {
	branches, err := readBranches(env, root)
	if err != nil {
		return nil, nil, err
	}
	return branches, Evaluate(pol, branches, env.Now()), nil
}
