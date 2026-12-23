// Package goodread opens through an os.Root only in ways a FIFO cannot hold.
package goodread

import (
	"os"
	"syscall"
)

const nonblocking = os.O_RDONLY | syscall.O_NONBLOCK

// NonBlocking opens read-only with O_NONBLOCK, so a FIFO's open returns at once.
func NonBlocking(root *os.Root) (*os.File, error) {
	return root.OpenFile("in", os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}

// Constant spells O_NONBLOCK through a constant.
func Constant(root *os.Root) (*os.File, error) {
	return root.OpenFile("in", nonblocking, 0)
}

// ReadWrite opens O_RDWR, which never waits on a FIFO.
func ReadWrite(root *os.Root) (*os.File, error) {
	return root.OpenFile(".lock", os.O_RDWR, 0)
}

// Exclusive creates exclusively, which refuses anything already at the name.
func Exclusive(root *os.Root) (*os.File, error) {
	return root.OpenFile("new", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

// Self opens the root's own directory, which nothing can replace.
func Self(root *os.Root) (*os.File, error) {
	return root.Open(".")
}

// Given takes flags the body does not spell.
func Given(root *os.Root, flags int) (*os.File, error) {
	return root.OpenFile("in", flags, 0)
}
