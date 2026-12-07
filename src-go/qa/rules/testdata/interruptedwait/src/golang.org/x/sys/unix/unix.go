// Package unix is a stand-in for golang.org/x/sys/unix, with the waits the rule names.
package unix

// Errno is a kernel error number.
type Errno uintptr

func (e Errno) Error() string { return "errno" }

// EINTR is a call interrupted by a signal.
const EINTR = Errno(4)

// PollFd is one descriptor of a poll.
type PollFd struct {
	Fd      int32
	Events  int16
	Revents int16
}

// FdSet is select's descriptor set.
type FdSet struct{ Bits [16]int64 }

// Timespec is a time for ppoll.
type Timespec struct{ Sec, Nsec int64 }

// Timeval is a time for select.
type Timeval struct{ Sec, Usec int64 }

// EpollEvent is one event of epoll_wait.
type EpollEvent struct{ Events uint32 }

// SigsetT is a signal mask (Sigset_t in the real package).
type SigsetT struct{ Val [16]uint64 }

// Poll waits on fds.
func Poll(_ []PollFd, _ int) (int, error) { return 0, nil }

// Ppoll waits on fds.
func Ppoll(_ []PollFd, _ *Timespec, _ *SigsetT) (int, error) { return 0, nil }

// Select waits on the sets.
func Select(_ int, _, _, _ *FdSet, _ *Timeval) (int, error) { return 0, nil }

// EpollWait waits on an epoll instance.
func EpollWait(_ int, _ []EpollEvent, _ int) (int, error) { return 0, nil }
