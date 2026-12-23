// Package badread opens through an os.Root in a way that waits on a FIFO, every way the rule sees.
package badread

import (
	"errors"
	"os"
	"syscall"
)

// Pinned is the defect of readPinned: the name's type checked, then the name read, so a FIFO
// put there between the two makes the read wait for ever.
func Pinned(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return root.ReadFile(name) // want `os\.Root\.ReadFile can wait for ever`
}

// Opened is os.Root's Open, read-only and blocking.
func Opened(root *os.Root) (*os.File, error) {
	return root.Open("report.json") // want `os\.Root\.Open can wait for ever`
}

// ReadOnly spells O_RDONLY, with O_NOFOLLOW, which does not help.
func ReadOnly(root *os.Root) (*os.File, error) {
	return root.OpenFile("in", os.O_RDONLY|syscall.O_NOFOLLOW, 0) // want `os\.Root\.OpenFile can wait for ever`
}

// WriteOnly opens for writing without creating: a FIFO waits for a reader.
func WriteOnly(root *os.Root) (*os.File, error) {
	flags := os.O_WRONLY | os.O_TRUNC
	return root.OpenFile("out", flags, 0) // want `os\.Root\.OpenFile can wait for ever`
}

// Dir opens a directory by name: a FIFO put there blocks the open.
func Dir(root *os.Root) (*os.File, error) {
	return root.Open("records/team") // want `os\.Root\.Open can wait for ever`
}
