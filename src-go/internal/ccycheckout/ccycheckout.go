// Package ccycheckout is where ccy's host commands (ccy-teams, cc-project-dir) learn which
// fedora-desktop checkout installed them: the one line in File, written by
// play-claude-yolo.yml as root and readable by everyone.
//
// File is the one install-time link between ccy and the checkout. A ccy that is installed
// without that checkout drops this package, File and the play task that writes it.
package ccycheckout

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// File is the record of the checkout, in ccy's own install tree beside the launcher.
const File = "/var/local/claude-yolo/checkout"

// play is the play that writes File, named in every refusal.
const play = "playbooks/imports/play-claude-yolo.yml"

// Read is the checkout recorded in File: one absolute path. readFile is os.ReadFile and getenv
// os.Getenv in a run; getenv matters only to the parity suites' build (path_tagged.go). A
// record that is missing, empty, relative or longer than one line is refused, naming the play
// that writes it.
func Read(readFile func(string) ([]byte, error), getenv func(string) string) (string, error) {
	file := path(getenv)
	data, err := readFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s is not there; run %s, which records the checkout", file, play)
	}
	if err != nil {
		return "", fmt.Errorf("%s could not be read (%w); run %s, which records the checkout", file, err, play)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) > 1 {
		return "", fmt.Errorf("%s holds more than one line; run %s, which records the checkout", file, play)
	}
	checkout := strings.TrimSpace(lines[0])
	if checkout == "" {
		return "", fmt.Errorf("%s is empty; run %s, which records the checkout", file, play)
	}
	if !filepath.IsAbs(checkout) {
		return "", fmt.Errorf("%s holds '%s', which is not an absolute path; run %s, which records the checkout", file, checkout, play)
	}
	return checkout, nil
}
