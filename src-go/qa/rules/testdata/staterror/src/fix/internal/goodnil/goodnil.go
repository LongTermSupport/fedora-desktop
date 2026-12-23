// Package goodnil reads a stat's error beyond comparing it with nil, or stats no path.
package goodnil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Returned hands the error on.
func Returned(path string) error {
	_, err := os.Stat(path)
	if err == nil {
		return nil
	}
	return err
}

// Told says which of the two it was.
func Told(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking at %s: %w", path, err)
	}
	return info.IsDir(), nil
}

// Old uses os.IsNotExist in the else.
func Old(path string) string {
	if _, err := os.Stat(path); err == nil {
		return "there"
	} else if os.IsNotExist(err) {
		return "not there"
	}
	return "could not look"
}

// Passed gives the error to a function.
func Passed(path string, report func(error)) {
	_, err := os.Stat(path)
	report(err)
}

// Stored keeps it.
type Stored struct{ err error }

// Keep stores the error beside a nil test.
func (s *Stored) Keep(path string) bool {
	_, err := os.Stat(path)
	s.err = err
	return err == nil
}

// Handle stats an open file, which names no path.
func Handle(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode().IsRegular()
}

// Reassigned reads the stat's error, then reuses the variable for another call: the nil test is
// of the other call.
func Reassigned(path string) bool {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = os.ReadFile(path)
	return err == nil
}
