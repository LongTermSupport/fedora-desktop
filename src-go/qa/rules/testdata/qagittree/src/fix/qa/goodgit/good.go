// Package goodgit asks git only through the seam, and names git otherwise only as data.
package goodgit

import (
	"strings"

	"fix/qa/internal/gittree"
)

// listing asks through a tree the seam confirmed.
func listing(t gittree.Tree) gittree.Cmd {
	return t.Cmd("ls-files", "-z")
}

// isGit compares a program with git: no command is built.
func isGit(argv []string) bool {
	return len(argv) > 0 && argv[0] == "git"
}

// mentions names git as an ordinary string argument.
func mentions(s string) bool {
	return strings.HasPrefix(s, "git")
}

// words is a list whose first word is not git.
func words() []string {
	return []string{"rev-parse", "git", "log"}
}
