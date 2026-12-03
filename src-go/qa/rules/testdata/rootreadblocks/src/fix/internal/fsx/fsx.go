// Package fsx is the module's reader of a file in an untrusted directory.
package fsx

import (
	"io"
	"os"
)

// OpenRegularIn opens name under root without waiting on a FIFO.
func OpenRegularIn(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|0x800, 0)
}

// OpenDirIn opens a directory under root.
func OpenDirIn(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|0x800, 0)
}

// ReadUpTo reads r up to limit bytes.
func ReadUpTo(r io.Reader, name string, limit int64) ([]byte, error) {
	_ = name
	return io.ReadAll(io.LimitReader(r, limit+1))
}
