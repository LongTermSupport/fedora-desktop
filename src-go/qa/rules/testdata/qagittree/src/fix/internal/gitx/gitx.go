// Package gitx stands in for the kit's git owner.
package gitx

// Git asks git.
type Git struct{}

// TopLevel is the top level of the work tree git finds from dir.
func (*Git) TopLevel(dir string) (string, error) { return dir, nil }

// Dirty is whether the work tree git finds from dir holds changes.
func (*Git) Dirty(string) (bool, error) { return false, nil }
