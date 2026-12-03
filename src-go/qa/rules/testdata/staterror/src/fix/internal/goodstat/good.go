// Package goodstat reads a stat's error.
package goodstat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Wrapped says the error.
func Wrapped(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Absent tells "not there" from a failure to look.
func Absent(path string) (bool, error) {
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// Old uses os.IsNotExist on the line after the stat.
func Old(path string) bool {
	_, err := os.Stat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	return false
}

// Present asks only whether it was found, and never says "not there" on its error.
func Present(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
