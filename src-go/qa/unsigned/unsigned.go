// Package unsigned finds the commits a push would add to a protected line that carry no
// signature. F44's repository rule refuses such a commit with "Commits must have verified
// signatures", but only at the push to the line itself, after a full CI run on the ci/ branch
// (issue 601, rule unsigned-commit-at-push). The pre-push gate (qa/pushgate) and CI's base job
// (qa/cmd/qa-unsigned-commits) both ask this package, so the two judge the same commits.
//
// A signature is the commit's gpgsig header. Whether GitHub can verify it is GitHub's to say; a
// commit with no header can never be verified, so it is the certain fault and the only one
// judged here. The commits are those reachable from the pushed head and from none of the
// protected lines' tips (the range F44's rule judges), read with git rev-list --format=raw, whose
// header block is unindented and whose message is indented, so a message that says "gpgsig" is
// not a signature.
package unsigned

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// RuleID is the identifier every refusal carries; CLAUDE/QA.md documents it.
const RuleID = "unsigned-commit-at-push"

const short = 12

// Commit is a commit with no signature header.
type Commit struct {
	SHA     string
	Subject string
	Merge   bool
}

// Find lists the commits reachable from head and from none of bases that have no signature,
// newest first. It refuses to walk with no base, which would be the whole history.
func Find(ctx context.Context, r proc.Runner, dir, head string, bases []string) ([]Commit, error) {
	if len(bases) == 0 {
		return nil, errors.New("no protected line's tip is known to judge signatures against: git fetch the remote first")
	}
	// The callers (the pre-push hook, CI's check of a push) judge the repository they run in,
	// from its top level (issue #752).
	tree, err := gittree.Open(ctx, r, filepath.EvalSymlinks, dir)
	if err != nil {
		return nil, err
	}
	args := append([]string{"rev-list", "--format=raw", head, "--not"}, bases...)
	res, err := r.Run(ctx, tree.Cmd(args...))
	switch {
	case err != nil:
		return nil, err
	case res.TimedOut || res.Leftover:
		return nil, fmt.Errorf("git rev-list: %w", res.CutShort())
	case res.Code != 0:
		return nil, fmt.Errorf("git rev-list: exit %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	return parse(res.Stdout), nil
}

// parse reads rev-list --format=raw: a "commit SHA" line, the header block, a blank line, then
// the message indented by four spaces.
func parse(raw string) []Commit {
	var out []Commit
	var cur *Commit
	var signed, inHeader bool
	var parents int
	flush := func() {
		if cur != nil && !signed {
			out = append(out, *cur)
		}
	}
	for line := range strings.Lines(raw) {
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "commit "):
			flush()
			cur, signed, inHeader, parents = &Commit{SHA: strings.TrimPrefix(line, "commit ")}, false, true, 0
		case cur == nil:
		case inHeader && line == "":
			inHeader = false
		case inHeader && strings.HasPrefix(line, "gpgsig"):
			signed = true
		case inHeader && strings.HasPrefix(line, "parent "):
			parents++
			cur.Merge = parents > 1
		case !inHeader && cur.Subject == "" && strings.HasPrefix(line, "    "):
			cur.Subject = strings.TrimSpace(line)
		}
	}
	flush()
	return out
}

// Lines is the refusal text for found: each commit named, and how to redo them signed from base.
func Lines(found []Commit, base string) []string {
	lines := []string{"✗ [" + RuleID + "]: " + plural(len(found)) + " no signature, which F44's repository rule refuses (\"Commits must have verified signatures\"):"}
	for _, c := range found {
		merge := ""
		if c.Merge {
			merge = " (merge)"
		}
		lines = append(lines, "    "+c.SHA[:short]+merge+"  "+c.Subject)
	}
	lines = append(lines,
		"  Sign them by rebuilding the range from the line's tip, keeping merges. Every rebuilt commit gets",
		"  new commit ids, so a branch built on these must be rebuilt on the new ones:",
		"    git rebase --rebase-merges -S "+base,
		"  See CLAUDE/QA.md#"+RuleID)
	return lines
}

func plural(n int) string {
	if n == 1 {
		return "a commit has"
	}
	return fmt.Sprintf("%d commits have", n)
}
