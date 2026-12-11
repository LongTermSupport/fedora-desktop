package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// emptyDiffError says why an empty default diff (the working tree against HEAD) cannot be read
// as a pass, or returns nil when it can. A commit leaves the working tree equal to HEAD, so
// the work just committed diffs to nothing; that reads as "nothing to check" only while HEAD
// adds nothing to the protected lines. HEAD ahead of every protected line it could be judged
// against, or no protected line to judge it against, is a run that checked nothing, and a QA
// gate that checked nothing must not report a pass.
func (s *session) emptyDiffError(ctx context.Context) error {
	if s.opts.baseGiven || s.opts.explicit {
		return nil
	}
	if _, err := os.Stat(filepath.Join(s.root, branchhygiene.PolicyFile)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	policy, err := branchhygiene.ReadPolicy(os.ReadFile, s.root)
	if err != nil {
		return fmt.Errorf("nothing was checked: the branch policy cannot be read to tell whether HEAD is ahead of its line: %w", err)
	}
	var ahead []string
	for _, line := range policy.Exempt {
		ref := "refs/remotes/origin/" + line
		res, err := s.runCmd(ctx, proc.Cmd{Argv: []string{"git", "rev-parse", "--verify", "--quiet", ref + "^{commit}"}, Dir: s.root})
		if err != nil {
			return err
		}
		if res.Code != 0 {
			continue
		}
		anc, err := s.runCmd(ctx, proc.Cmd{Argv: []string{"git", "merge-base", "--is-ancestor", "HEAD", ref}, Dir: s.root})
		if err != nil {
			return err
		}
		if anc.Code == 0 {
			return nil
		}
		ahead = append(ahead, line)
	}
	if len(ahead) == 0 {
		return fmt.Errorf("nothing was checked: no protected line (%s) exists on origin to compare HEAD with; give --base REF", strings.Join(policy.Exempt, ", "))
	}
	return fmt.Errorf("nothing was checked: the working tree equals HEAD, but HEAD holds commits origin/%s does not; run with --base origin/%s to check them", ahead[0], ahead[0])
}
