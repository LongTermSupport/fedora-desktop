// Package badend asks for a missing path alone after reading a process's file.
package badend

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"fix/internal/procread"
)

type app struct{ Proc fs.FS }

func joined(pid int) (string, error) { // want joined:"returns the error of a process's file"
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, fs.ErrNotExist) { // want `a process that ends .*`
		return "", nil
	}
	return string(data), err
}

func formatted(pid int) bool {
	_, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	return os.IsNotExist(err) // want `a process that ends .*`
}

func byParts(pid string) bool {
	path := filepath.Join("/proc", pid, "exe")
	_, err := os.Readlink(path)
	return errors.Is(err, os.ErrNotExist) // want `a process that ends .*`
}

func opened(pid string) bool {
	f, err := os.Open("/proc/" + pid + "/environ")
	if err != nil {
		return errors.Is(err, syscall.ENOENT) // want `a process that ends .*`
	}
	return f.Close() != nil
}

func listed(pid string) bool {
	_, err := os.ReadDir("/proc/" + pid + "/fd")
	return !errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func (a app) fromRoot(pid string) bool {
	_, err := fs.ReadFile(a.Proc, pid+"/stat")
	switch {
	case errors.Is(err, fs.ErrNotExist): // want `a process that ends .*`
		return false
	case err != nil:
		return false
	}
	return true
}

func heldRoot(pid string) bool {
	root := os.DirFS("/proc")
	_, err := fs.ReadFile(root, pid+"/stat")
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func (a app) uid(pid string) (string, error) { // want uid:"returns the error of a process's file"
	data, err := procread.File(a.Proc, pid+"/status")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a app) through(pid string) bool {
	_, err := a.uid(pid)
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func (a app) anyRoot(pid string) bool {
	_, err := procread.Any(a.Proc, pid+"/stat")
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func (a app) saidByReader(pid string) bool {
	_, err := procread.Said(a.Proc, pid)
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func (a app) byHelper(pid string) bool {
	_, err := procread.File(a.Proc, pid+"/stat")
	return procread.Absent(err) // want `a process that ends .*`
}

func inCondition(pid string) bool {
	if _, err := os.ReadFile("/proc/" + pid + "/comm"); errors.Is(err, fs.ErrNotExist) { // want `a process that ends .*`
		return true
	}
	return false
}

func setInABranch(pid string) bool {
	_, err := os.ReadFile("/etc/passwd")
	if err == nil {
		_, err = os.ReadFile("/proc/" + pid + "/comm")
	}
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

func threadOfOwn(tid string) bool {
	_, err := os.ReadFile("/proc/self/task/" + tid + "/stat")
	return errors.Is(err, fs.ErrNotExist) // want `a process that ends .*`
}

// The question about the second error is put to another read's error.
func askedOfAnother(pid string) bool {
	_, first := os.ReadFile("/proc/" + pid + "/comm")
	_, second := os.ReadFile("/proc/" + pid + "/stat")
	return errors.Is(first, fs.ErrNotExist) && errors.Is(second, syscall.ESRCH) // want `a process that ends .*`
}
