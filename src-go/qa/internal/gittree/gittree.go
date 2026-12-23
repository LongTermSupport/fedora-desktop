// Package gittree is the one place a QA gate builds a git command (rule project_qa_git_tree,
// issue #752).
//
// git answers for the work tree it finds from the directory it runs in, and that tree is the
// root's own only when the root is its top level. Open asks git for the top level of the root a
// gate was given, compares the two free of symlinks, and refuses a root that is not it: a copy of
// a commit placed inside another checkout, or a directory below a work tree's top. Find is for a
// gate given no root: its tree is the top level git names, the work tree's own by construction.
// Only a Tree builds a command, so no gate asks git about a root nobody checked.
package gittree

import (
	"context"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// program is the git a gate runs.
const program = "git"

// Tree is a root git confirmed is the top level of its work tree.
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

// Find is the tree whose top level git names for dir: for a gate given no root, which judges the
// work tree it was started in, from anywhere inside it.
func Find(ctx context.Context, run proc.Runner, dir string) (Tree, error) {
	top, err := topLevel(ctx, run, dir)
	if err != nil {
		return Tree{}, err
	}
	return Tree{top: top}, nil
}

// topLevel asks git, in dir, for the top level of its work tree.
func topLevel(ctx context.Context, run proc.Runner, dir string) (string, error) {
	res, err := run.Run(ctx, proc.Cmd{Argv: []string{program, "rev-parse", "--show-toplevel"}, Dir: dir})
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel in %s: %w", dir, err)
	}
	switch {
	case res.TimedOut:
		return "", fmt.Errorf("git rev-parse --show-toplevel in %s timed out", dir)
	case res.Leftover:
		return "", fmt.Errorf("git rev-parse --show-toplevel in %s left a process holding its output", dir)
	case res.Code != 0:
		return "", fmt.Errorf("git rev-parse --show-toplevel in %s exited %d: %s", dir, res.Code, strings.TrimSpace(res.Stderr))
	}
	top := strings.TrimSpace(res.Stdout)
	if top == "" {
		return "", fmt.Errorf("git rev-parse --show-toplevel in %s printed no top level", dir)
	}
	return top, nil
}

// Top is the root as the gate gave it, or the top level git named.
func (t Tree) Top() string { return t.top }

// Cmd is git run with args in the tree's top level.
func (t Tree) Cmd(args ...string) proc.Cmd {
	return proc.Cmd{Argv: append([]string{program}, args...), Dir: t.top}
}
