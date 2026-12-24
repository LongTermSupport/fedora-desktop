// Package promptgit asks about the tree the shell stands in, whatever its top level is.
package promptgit

import "fix/internal/gitx"

func dirty(g *gitx.Git, dir string) (bool, error) { return g.Dirty(dir) }
