// Package gittree is the seam: it names git freely.
package gittree

// Cmd stands for qa/internal/proc's Cmd.
type Cmd struct {
	Argv []string
	Dir  string
}

// Tree is a top level git confirmed.
type Tree struct{ top string }

// Open asks git for the top level of root.
func Open(root string) Cmd {
	return Cmd{Argv: []string{"git", "rev-parse", "--show-toplevel"}, Dir: root}
}

// Cmd is a git command in the tree.
func (t Tree) Cmd(args ...string) Cmd {
	return Cmd{Argv: append([]string{"git"}, args...), Dir: t.top}
}
