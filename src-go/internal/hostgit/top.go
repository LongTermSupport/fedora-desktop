package hostgit

import (
	"context"
	"fmt"
	"os"
)

// TopLeveler asks git for the top level of the work tree it finds from dir; gitx's Git does.
type TopLeveler interface {
	TopLevel(ctx context.Context, dir string) (string, error)
}

// NotTopError is a directory git answers for from another tree.
type NotTopError struct {
	Dir, Top string
}

func (e *NotTopError) Error() string {
	return fmt.Sprintf("%s is not the top level of its work tree: git answers for %s there, which is another tree or the tree above it", e.Dir, e.Top)
}

// CheckTop is nil when git, run in dir, answers for the work tree whose top level dir is; a symlink
// to the top level is the top level. git finds its work tree by walking up, so in a copy inside
// another checkout every other question is answered for that checkout. A tool that judges or changes
// a checkout calls this before it asks anything else (rule project_qa_git_tree, issue #752).
func CheckTop(ctx context.Context, git TopLeveler, dir string) error {
	top, err := git.TopLevel(ctx, dir)
	if err != nil {
		return err
	}
	if top == dir {
		return nil
	}
	want, err := os.Stat(dir)
	if err != nil {
		return err
	}
	got, err := os.Stat(top)
	if err != nil {
		return err
	}
	if !os.SameFile(want, got) {
		return &NotTopError{Dir: dir, Top: top}
	}
	return nil
}
