package badwait

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// Retried polls again when a signal interrupts the poll.
func Retried(fds []unix.PollFd) (bool, error) {
	for {
		n, err := unix.Poll(fds, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return n > 0, err
	}
}

// Compared tests the error by ==.
func Compared(fd int) error {
	var set unix.FdSet
	for {
		_, err := unix.Select(fd+1, &set, nil, nil, nil)
		if err != unix.EINTR {
			return err
		}
	}
}

// StdlibRetried retries the syscall package's select on its own EINTR.
func StdlibRetried(fd int) error {
	var set syscall.FdSet
	for {
		_, err := syscall.Select(fd+1, &set, nil, nil, nil)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

type poller struct{}

// Poll is a method of the same name on another type, which no signal interrupts.
func (poller) Poll(_ []unix.PollFd, _ int) (int, error) { return 0, nil }

// Method calls it.
func Method(fds []unix.PollFd) (int, error) { return poller{}.Poll(fds, 0) }
