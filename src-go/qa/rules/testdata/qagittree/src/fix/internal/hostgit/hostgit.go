// Package hostgit stands in for the main module's seam.
package hostgit

import "errors"

// TopLeveler asks git for the top level of the work tree it finds from dir.
type TopLeveler interface {
	TopLevel(dir string) (string, error)
}

// CheckTop refuses a directory that is not the top level.
func CheckTop(g TopLeveler, dir string) error {
	top, err := g.TopLevel(dir)
	if err == nil && top != dir {
		return errors.New("not the top level")
	}
	return err
}
