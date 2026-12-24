// Package checkoutgate judges a directory it did not check is a top level.
package checkoutgate

import "fix/internal/gitx"

func judge(g *gitx.Git, dir string) (bool, error) {
	return g.Dirty(dir) // want `never calls hostgit.CheckTop`
}

// asked has the top level and does not compare it.
func asked(g *gitx.Git, dir string) (string, error) { return g.TopLevel(dir) }
