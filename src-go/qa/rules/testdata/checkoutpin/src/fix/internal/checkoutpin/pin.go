// Package checkoutpin is the owner: it names the files it pins.
package checkoutpin

import (
	"os"
	"path/filepath"
)

// Mounts is the project mounts file.
const Mounts = ".claude/ccy/mounts"

// ComposeFiles are the compose files.
var ComposeFiles = []string{"docker-compose.yml", "compose.yaml", "podman-compose.override.yml"}

// ReadFile reads a checkout file, with no digest check.
func ReadFile(dir, rel string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, rel)) }

// MountsPresent is whether the checkout has a mounts file.
func MountsPresent(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, Mounts))
	return err == nil
}

// HasCompose is whether dir holds a compose file.
func HasCompose(dir string) bool {
	for _, name := range ComposeFiles {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}
