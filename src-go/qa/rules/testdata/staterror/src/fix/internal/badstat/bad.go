// Package badstat drops a stat's error.
package badstat

import (
	"errors"
	"os"
)

// For is the defect: any stat error is "not there".
func For(path string) (string, error) {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() { // want `os.Stat's error is dropped`
		return "", errors.New(path + " is not there")
	}
	return path, nil
}

// Exists drops it in the plain form.
func Exists(path string) bool {
	if _, err := os.Lstat(path); err != nil { // want `os.Lstat's error is dropped`
		return false
	}
	return true
}

// Before stats on the line before the if.
func Before(path string) bool {
	info, err := os.Stat(path) // want `os.Stat's error is dropped`
	if err != nil {
		return false
	}
	return info.IsDir()
}

// Else drops it in both branches.
func Else(path string) string {
	said := ""
	if _, err := os.Stat(path); err != nil { // want `os.Stat's error is dropped`
		said = "missing"
	} else {
		said = "there"
	}
	return said
}
