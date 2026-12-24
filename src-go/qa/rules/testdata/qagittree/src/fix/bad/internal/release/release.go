// Package release asks through an interface of its own and never for the top level.
package release

import "fix/internal/gitx"

// Git is what the package asks.
type Git interface {
	Dirty(dir string) (bool, error)
}

var _ Git = (*gitx.Git)(nil)

func judge(g Git, dir string) (bool, error) {
	return g.Dirty(dir) // want `never calls hostgit.CheckTop`
}
