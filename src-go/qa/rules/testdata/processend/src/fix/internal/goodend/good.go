// Package goodend takes both ends of a process, or reads a file that no process owns.
package goodend

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"syscall"

	"fix/internal/procread"
)

type app struct{ Proc, Etc fs.FS }

func both(pid string) bool {
	_, err := os.ReadFile("/proc/" + pid + "/stat")
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

func (a app) answeredByReader(pid string) bool {
	_, first := procread.Answered(a.Proc, pid)
	_, second := procread.AnsweredElse(a.Proc, pid)
	return errors.Is(first, fs.ErrNotExist) || errors.Is(second, fs.ErrNotExist)
}

func inTwoCases(pid string) (bool, error) {
	_, err := os.ReadFile("/proc/" + pid + "/stat")
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ESRCH):
		return false, nil
	case err != nil:
		return false, errors.Join(errors.New("reading"), err)
	}
	return true, nil
}

func (a app) byHelper(pid string) bool {
	_, err := procread.File(a.Proc, pid+"/stat")
	return procread.Gone(err)
}

func (a app) settledByReader(pid string) bool {
	_, err := procread.Settled(a.Proc, pid)
	return errors.Is(err, fs.ErrNotExist)
}

func handedOn(pid int) ([]byte, error) { // want handedOn:"returns the error of a process's file"
	return os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
}

func anyFailure(pid string) bool {
	_, err := os.ReadFile("/proc/" + pid + "/stat")
	return err == nil
}

func machine() bool {
	_, err := os.ReadFile("/proc/meminfo")
	return errors.Is(err, fs.ErrNotExist)
}

func kernelSetting(name string) bool {
	_, err := os.ReadFile("/proc/sys/kernel/" + name)
	return errors.Is(err, fs.ErrNotExist)
}

func own(name string) bool {
	_, err := os.ReadFile("/proc/self/" + name)
	return errors.Is(err, fs.ErrNotExist)
}

func (a app) constantName() bool {
	_, err := procread.File(a.Proc, "sys/kernel/yama/ptrace_scope")
	return errors.Is(err, fs.ErrNotExist)
}

func (a app) anotherRoot(name string) bool {
	_, err := procread.Any(a.Etc, name)
	return errors.Is(err, fs.ErrNotExist)
}

// The error asked about is the later read's.
func setAgain(pid, log string) bool {
	_, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return false
	}
	_, err = os.ReadFile(log)
	return errors.Is(err, fs.ErrNotExist)
}

func textOnly(pid string) error {
	_, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return errors.New("reading: " + err.Error())
	}
	return nil
}

func askedOfText(pid string) bool {
	return errors.Is(textOnly(pid), fs.ErrNotExist)
}
