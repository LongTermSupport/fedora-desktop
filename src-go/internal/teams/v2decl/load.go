package v2decl

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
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

// Declares is whether teamchat_teams names team (present or absent): the test of which system a
// team is on. A team id that cannot be one is not declared.
func Declares(path, team string) (bool, error) {
	id, idErr := paths.ParseTeamID(team)
	d, err := Load(path)
	if err != nil {
		return false, err
	}
	return idErr == nil && declared(d, id), nil
}
