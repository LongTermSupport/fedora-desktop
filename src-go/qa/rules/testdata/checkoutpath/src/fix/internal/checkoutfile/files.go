// Package checkoutfile is the seam: it may name and open checkout paths.
package checkoutfile

import (
	"os"
	"path/filepath"
)

// Probe stats the checkout's ccy directory.
func Probe(dir string) error {
	_, err := os.ReadDir(filepath.Join(dir, ".claude/ccy"))
	return err
}
