package v2decl

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
)

// Load is the v2 declarations of the host_vars file at path, by the strict reader that reads only
// the v2 keys: a malformed declaration refuses, it never reads as no entry.
func Load(path string) (declare.Declaration, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return declare.Declaration{}, fmt.Errorf("read the host_vars: %w", err)
	}
	d, err := hostvars.Read(data)
	if err != nil {
		return declare.Declaration{}, fmt.Errorf("the host_vars %s: %w", path, err)
	}
	return d, nil
}
