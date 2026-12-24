// Package checkoutgate judges a directory it did not check is a top level.
package checkoutgate

import "fix/internal/gitx"

func judge(g *gitx.Git, dir string) (bool, error) {
	return g.Dirty(dir) // want `never asks for its top level`
}
