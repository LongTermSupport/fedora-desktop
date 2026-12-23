// Package absent tells a path that is not there from a path that could not be looked at.
package absent

import (
	"errors"
	"io/fs"
	"syscall"
)

// Is is whether err from a stat says the path is not there: it does not exist, or something
// along it is a file. Any other failure (a symlink loop, no permission above it, an I/O error)
// means the path could not be looked at, which is not an answer about the path.
func Is(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
