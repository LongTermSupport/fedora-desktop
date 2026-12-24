// Package checkoutgate asks for the top level before it judges.
package checkoutgate

import "fix/internal/gitx"

func judge(g *gitx.Git, dir string) (bool, error) {
	top, err := g.TopLevel(dir)
	if err != nil || top != dir {
		return false, err
	}
	return g.Dirty(dir)
}
