// Package gitread is review 4's item 3: the prompt's git-fetch-age read a checkout's git
// directory by name, so a FIFO there hung the prompt and a sparse file was read whole.
package gitread

import (
	"errors"
	"os"
	"path/filepath"
)

// Config reads a git config by name: the defect.
func Config(dir string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dir, ".git", "config")) // want `os.ReadFile reads .git/config by name`
}

// GitFile reads the .git file through a local.
func GitFile(dir string) ([]byte, error) {
	dotGit := filepath.Join(dir, ".git")
	return os.ReadFile(filepath.Clean(dotGit)) // want `os.ReadFile reads .git by name`
}

// commonDir returns the git directory with two more results, as fetchage's did.
func commonDir(dir string) (string, bool, error) {
	dotGit := filepath.Join(dir, ".git")
	if dir == "" {
		return "", false, errors.New("no dir")
	}
	return dotGit, true, nil
}

// FromTuple reads a file of a directory one result of a package function names.
func FromTuple(dir string) ([]byte, error) {
	common, found, err := commonDir(dir)
	if err != nil || !found {
		return nil, err
	}
	return os.ReadFile(filepath.Join(common, "config")) // want `os.ReadFile reads .git/config by name`
}

// Head opens by a concatenation.
func Head(dir string) (*os.File, error) {
	return os.Open(dir + "/.git/HEAD") // want `os.Open reads .git/HEAD by name`
}

// Ignore reads .gitignore, which is no git directory: clean here.
func Ignore(dir string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dir, ".gitignore"))
}

// Hosts reads a host file: clean.
func Hosts() ([]byte, error) {
	return os.ReadFile("/etc/hosts")
}

// Found reads a result that is no path: clean.
func Found(dir string) ([]byte, error) {
	name, found, err := pick(dir)
	if err != nil || !found {
		return nil, err
	}
	return os.ReadFile(name)
}

// pick returns a name that holds no .git piece.
func pick(dir string) (string, bool, error) {
	if dir == "" {
		return "", false, errors.New("no dir")
	}
	return filepath.Join(dir, "notes"), true, nil
}
