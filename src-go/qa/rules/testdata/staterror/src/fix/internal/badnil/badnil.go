// Package badnil uses a stat's error only by comparing it with nil.
package badnil

import (
	"io/fs"
	"os"
)

// Exists says "not there" for a path it could not look at.
func Exists(path string) bool {
	_, err := os.Stat(path) // want `os.Stat's error is dropped`
	return err == nil
}

// IsDir is the helper shape: the error decides whether the path is a directory.
func IsDir(path string) bool {
	info, err := os.Stat(path) // want `os.Stat's error is dropped`
	return err == nil && info.IsDir()
}

// IsNotDir is the same, inverted.
func IsNotDir(path string) bool {
	info, err := os.Lstat(path) // want `os.Lstat's error is dropped`
	return err != nil || !info.IsDir()
}

// Init tests `== nil` in the if's init form.
func Init(path string) string {
	if _, err := os.Stat(path); err == nil { // want `os.Stat's error is dropped`
		return "there"
	}
	return "not there"
}

// Else drops it in the else too.
func Else(path string) string {
	said := ""
	if _, err := os.Lstat(path); err == nil { // want `os.Lstat's error is dropped`
		said = "there"
	} else {
		said = "missing"
	}
	return said
}

// Later tests the error some lines after the stat.
func Later(path string) int {
	info, err := os.Stat(path) // want `os.Stat's error is dropped`
	n := len(path)
	if err != nil {
		return n
	}
	return int(info.Size())
}

// Switch tests it in the cases of a switch.
func Switch(path string) string {
	switch _, err := os.Stat(path); { // want `os.Stat's error is dropped`
	case err == nil:
		return "there"
	case path == "":
		return "nothing asked"
	default:
		return "not there"
	}
}

// FS stats through an fs.FS.
func FS(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name) // want `io/fs.Stat's error is dropped`
	return err == nil
}

// Root stats through an os.Root.
func Root(root *os.Root, name string) bool {
	if _, err := root.Stat(name); err != nil { // want `\(\*os.Root\).Stat's error is dropped`
		return false
	}
	return true
}

// Entry stats a directory entry.
func Entry(e fs.DirEntry) bool {
	info, err := e.Info() // want `\(io/fs.DirEntry\).Info's error is dropped`
	return err == nil && info.Mode().IsRegular()
}
