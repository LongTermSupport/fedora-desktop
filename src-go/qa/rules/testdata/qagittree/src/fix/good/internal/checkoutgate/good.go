// Package checkoutgate checks the directory before it judges.
package checkoutgate

import (
	"fix/internal/gitx"
	"fix/internal/hostgit"
)

func judge(g *gitx.Git, dir string) (bool, error) {
	if err := hostgit.CheckTop(g, dir); err != nil {
		return false, err
	}
	return g.Dirty(dir)
}
