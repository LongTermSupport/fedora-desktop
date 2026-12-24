// Package release asks through an interface of its own, and checks the directory first.
package release

import (
	"fix/internal/gitx"
	"fix/internal/hostgit"
)

// Git is what the package asks.
type Git interface {
	TopLevel(dir string) (string, error)
	Dirty(dir string) (bool, error)
}

var _ Git = (*gitx.Git)(nil)

// Files is no git: gitx's Git does not satisfy it.
type Files interface {
	Read(dir string) string
}

func judge(g Git, f Files, dir string) (bool, error) {
	if err := hostgit.CheckTop(g, dir); err != nil || f.Read(dir) == "" {
		return false, err
	}
	return g.Dirty(dir)
}
