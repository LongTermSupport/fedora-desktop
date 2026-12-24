// Package gittree is the one place a QA gate builds a git command (rule project_qa_git_tree,
// issue #752).
//
// git answers for the work tree it finds from the directory it runs in, and that tree is the
// root's own only when the root is its top level. Open asks git for the top level of the root a
// gate was given, compares the two free of symlinks, and refuses a root that is not it: a copy of
// a commit placed inside another checkout, or a directory below a work tree's top. A gate
// given no root opens the directory it runs in, for the same reason: a hook and CI start it at the
// top, and anywhere else the tree git finds may be another checkout's.
// With GIT_DIR or GIT_WORK_TREE set git calls any directory the top level, and it sets GIT_DIR itself for
// a hook in a linked worktree. Open then asks again without them and refuses when git finds another
// repository.
// Only a Tree builds a command, so no gate asks git about a root nobody checked.
package gittree

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// program is the git a gate runs.
const program = "git"

// Tree is a root git confirmed is the top level of its work tree. Only Open makes one: the zero Tree
// is a root nobody checked, and its Cmd panics.
type Tree struct {
	top string
}

// NotTopLevelError is a root that is not the top level of the work tree git finds there.
type NotTopLevelError struct {
	Root, TopLevel string
}

func (e *NotTopLevelError) Error() string {
	return fmt.Sprintf("%s is not the top level of the work tree git finds there (%s): git would answer for that tree, so the gate cannot judge this root; give it the top level of its own work tree", e.Root, e.TopLevel)
}

// Open asks git, in root, for the top level of its work tree and returns the Tree when that is
// root, both resolved free of symlinks by eval.
func Open(ctx context.Context, run proc.Runner, eval rootpath.Eval, root string) (Tree, error) {
	top, err := topLevel(ctx, run, root)
	if err != nil {
		return Tree{}, err
	}
	if err := sameWithoutEnv(ctx, run, root); err != nil {
		return Tree{}, err
	}
	if top == root {
		return Tree{top: root}, nil
	}
	realTop, err := eval(top)
	if err != nil {
		return Tree{}, fmt.Errorf("the top level git names for %s, %s: %w", root, top, err)
	}
	realRoot, err := eval(root)
	if err != nil {
		return Tree{}, fmt.Errorf("the root %s: %w", root, err)
	}
	if realTop != realRoot {
		return Tree{}, &NotTopLevelError{Root: root, TopLevel: top}
	}
	return Tree{top: root}, nil
}

// topLevel asks git, in dir, for the top level of its work tree.
func topLevel(ctx context.Context, run proc.Runner, dir string) (string, error) {
	return ask(ctx, run, dir, program, "rev-parse", "--show-toplevel")
}

// sameWithoutEnv refuses a root for which the environment names another repository than the one git
// finds there by itself.
func sameWithoutEnv(ctx context.Context, run proc.Runner, root string) error {
	if os.Getenv("GIT_DIR") == "" && os.Getenv("GIT_WORK_TREE") == "" {
		return nil
	}
	where := []string{program, "rev-parse", "--show-toplevel", "--absolute-git-dir"}
	named, err := ask(ctx, run, root, where...)
	if err != nil {
		return err
	}
	found, err := ask(ctx, run, root, slices.Concat([]string{"env", "-u", "GIT_DIR", "-u", "GIT_WORK_TREE"}, where)...)
	if err != nil {
		return fmt.Errorf("GIT_DIR or GIT_WORK_TREE is set, and without them: %w", err)
	}
	if named != found {
		return fmt.Errorf("GIT_DIR or GIT_WORK_TREE names another repository than the one at %s: git would answer for that one, so the gate cannot judge this root", root)
	}
	return nil
}

// ask runs one question of git's in dir and returns the answer, which must be there.
func ask(ctx context.Context, run proc.Runner, dir string, argv ...string) (string, error) {
	what := strings.Join(argv, " ") + " in " + dir
	res, err := run.Run(ctx, proc.Cmd{Argv: argv, Dir: dir})
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	switch {
	case res.TimedOut:
		return "", fmt.Errorf("%s timed out", what)
	case res.Leftover:
		return "", fmt.Errorf("%s left a process holding its output", what)
	case res.Code != 0:
		return "", fmt.Errorf("%s exited %d: %s", what, res.Code, strings.TrimSpace(res.Stderr))
	}
	answer := strings.TrimSpace(res.Stdout)
	if answer == "" {
		return "", fmt.Errorf("%s printed no top level", what)
	}
	return answer, nil
}

// Top is the root as the gate gave it.
func (t Tree) Top() string { return t.top }

// Cmd is git run with args in the tree's top level. On the zero Tree it panics: with no directory git
// would run in the gate's own, the fault this package exists to stop.
func (t Tree) Cmd(args ...string) proc.Cmd {
	if t.top == "" {
		panic("gittree: git asked through a Tree that Open did not make")
	}
	return proc.Cmd{Argv: append([]string{program}, args...), Dir: t.top}
}
