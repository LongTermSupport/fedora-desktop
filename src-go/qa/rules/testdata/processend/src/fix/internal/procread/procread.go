// Package procread holds readers and questions that the other fixtures call from outside.
package procread

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"
)

// File hands on the error of the read, whatever it is.
func File(proc fs.FS, name string) ([]byte, error) { // want File:"returns the error of a process's file"
	data, err := fs.ReadFile(proc, name)
	if err != nil {
		return nil, fmt.Errorf("/proc/%s: %w", name, err)
	}
	return data, nil
}

// Any reads from whatever root it is given.
func Any(root fs.FS, name string) ([]byte, error) { // want Any:"returns the error of a process's file"
	return fs.ReadFile(root, name)
}

// Settled gives one error for both ends.
func Settled(proc fs.FS, pid string) ([]byte, error) {
	data, err := fs.ReadFile(proc, pid+"/stat")
	if errors.Is(err, syscall.ESRCH) {
		return nil, fs.ErrNotExist
	}
	return data, err
}

// Answered has taken both ends before it hands an error on.
func Answered(proc fs.FS, pid string) ([]byte, error) {
	data, err := fs.ReadFile(proc, pid+"/stat")
	if Gone(err) {
		return nil, nil
	}
	return data, err
}

// AnsweredElse has too: it hands an error on where neither was found.
func AnsweredElse(proc fs.FS, pid string) ([]byte, error) {
	data, err := fs.ReadFile(proc, pid+"/stat")
	if err != nil && !Gone(err) {
		return nil, fmt.Errorf("reading: %w", err)
	}
	return data, nil
}

// Said hands on the error of a process that ended.
func Said(proc fs.FS, pid string) ([]byte, error) { // want Said:"returns the error of a process's file"
	data, err := fs.ReadFile(proc, pid+"/stat")
	if Gone(err) {
		return nil, fmt.Errorf("the process ended: %w", err)
	}
	return data, nil
}

// Absent asks for a missing path alone.
func Absent(err error) bool { // want Absent:"asks an error whether the path is missing"
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// Gone asks for both.
func Gone(err error) bool { // want Gone:"asks an error whether the path is missing and whether the process ended"
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}
