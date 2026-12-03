package watch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Pidfd is the real Signaller: the process held by a pidfd, its start time checked through it
// (a pid reused after the open belongs to another process, which the pidfd never reaches), then
// the signal sent through the pidfd.
type Pidfd struct{}

// Signal sends sig to pid only while pid is the run that started at start.
func (Pidfd) Signal(pid, start string, sig syscall.Signal) error {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 {
		return fmt.Errorf("signalling %q: not a pid", pid)
	}
	fd, err := unix.PidfdOpen(n, 0)
	if errors.Is(err, unix.ESRCH) {
		return fmt.Errorf("signalling pid %s: %w", pid, fs.ErrNotExist)
	}
	if err != nil {
		return fmt.Errorf("pidfd_open %s: %w", pid, err)
	}
	f := os.NewFile(uintptr(fd), "pidfd")
	return errors.Join(signalHeld(f, n, start, sig), f.Close())
}

// signalHeld checks the held process's start time, then signals it through the pidfd.
func signalHeld(f *os.File, pid int, start string, sig syscall.Signal) error {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return fmt.Errorf("signalling pid %d: %w", pid, err)
	}
	line := string(data)
	fields := strings.Fields(line[strings.LastIndex(line, ")")+1:])
	const startField = 22 - 3
	if len(fields) <= startField || fields[startField] != start {
		// Another process holds the pid now: the one meant has ended.
		return fmt.Errorf("pid %d is not the process that started at %s: %w", pid, start, fs.ErrNotExist)
	}
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var sendErr error
	if err := rc.Control(func(fd uintptr) { sendErr = unix.PidfdSendSignal(int(fd), sig, nil, 0) }); err != nil {
		return err
	}
	if errors.Is(sendErr, unix.ESRCH) {
		return fmt.Errorf("signalling pid %d: %w", pid, fs.ErrNotExist)
	}
	return sendErr
}
