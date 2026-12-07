// Package badwait waits on descriptors with calls a signal can interrupt, some retrying EINTR and
// some reading it as their answer.
package badwait

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// Readable is the originating instance: an interrupted poll is read as "ready", so a live
// process's pidfd is taken for its end.
func Readable(fd int32) bool {
	fds := []unix.PollFd{{Fd: fd, Events: 1}}
	n, err := unix.Poll(fds, 0) // want `an interrupted wait \(EINTR\) is taken for its answer`
	return err != nil || n > 0
}

// Blocking fails its caller when a signal interrupts the wait.
func Blocking(fd int) error {
	var set unix.FdSet
	_, err := unix.Select(fd+1, &set, nil, nil, nil) // want `an interrupted wait \(EINTR\) is taken for its answer`
	return err
}

// Epoll fails its caller when a signal interrupts the wait.
func Epoll(epfd int) (int, error) {
	events := make([]unix.EpollEvent, 1)
	return unix.EpollWait(epfd, events, -1) // want `an interrupted wait \(EINTR\) is taken for its answer`
}

// Masked waits with ppoll and fails on an interruption.
func Masked(fds []unix.PollFd) error {
	_, err := unix.Ppoll(fds, nil, nil) // want `an interrupted wait \(EINTR\) is taken for its answer`
	return err
}

// Stdlib is the syscall package's select.
func Stdlib(fd int) error {
	var set syscall.FdSet
	_, err := syscall.Select(fd+1, &set, nil, nil, nil) // want `an interrupted wait \(EINTR\) is taken for its answer`
	return err
}

// Inner retries in its own body, but the literal it builds does not: the literal is judged
// alone.
func Inner(fds []unix.PollFd) (func() bool, error) {
	for {
		_, err := unix.Poll(fds, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return func() bool {
			n, perr := unix.Poll(fds, 0) // want `an interrupted wait \(EINTR\) is taken for its answer`
			return perr != nil || n > 0
		}, err
	}
}
