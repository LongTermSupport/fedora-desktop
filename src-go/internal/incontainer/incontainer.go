// Package incontainer answers one question for the host tools that stay in this repository
// (setup-rclone, vault-list): is this process inside a CCY container, where a host tool has no
// business running. It is the stays-side twin of the ccy repository's own check, so these tools
// import nothing of ccy's `internal/` tree, which Go refuses to another module (Plan 00270 Task
// 1.6).
package incontainer

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// Workspace is where ccy mounts a project inside its container.
const Workspace = "/workspace"

// Here reports whether this process runs in a CCY container. It guards host tools, so a
// workspace that cannot be looked at is taken as the container, the refusing side; At has the
// cause for a caller that can carry it.
func Here() bool { return refusing(Workspace) }

// refusing is Here for a workspace at dir.
func refusing(dir string) bool {
	in, err := At(dir)
	return in || err != nil
}

// At reports whether dir is a mounted workspace. A directory that is not there, or lies below a
// file, is no container; any other failure to look at it is returned.
func At(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if fsx.Absent(err) {
			return false, nil
		}
		return false, fmt.Errorf("looking at the workspace %s: %w", dir, err)
	}
	return info.IsDir(), nil
}
