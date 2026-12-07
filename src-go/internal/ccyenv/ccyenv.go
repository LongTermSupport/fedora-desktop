// Package ccyenv answers the two questions every ccy host tool asks before it starts: is CCY
// installed here, and is this a CCY container (where a host tool has no business running).
package ccyenv

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
)

const (
	// SessionLib is the file of the CCY library that marks it installed.
	SessionLib = "tmux-session.bash"
	// Workspace is where ccy mounts a project inside its container.
	Workspace = "/workspace"
	// FlagTeams is the ccy launcher's flag that names the teams (and seats) a session joins.
	FlagTeams = "--teams"
)

// Missing is the refusal a tool prints when CCY cannot be used here, ending in a newline, or ""
// when the library in lib is installed. inContainer says whether this is a CCY container.
func Missing(tool, lib string, inContainer func() bool) string {
	return missingAt(tool, lib, Workspace, inContainer)
}

// missingAt is Missing for a workspace at workspace. inContainer true means a container or a
// workspace that could not be looked at (InContainer fails closed); the second look says which, so
// the refusal never states as a fact what was not found out.
func missingAt(tool, lib, workspace string, inContainer func() bool) string {
	file := filepath.Join(lib, SessionLib)
	info, err := os.Stat(file)
	if err != nil && !fsx.Absent(err) {
		return tool + ": cannot look at " + file + ": " + err.Error() + "\n"
	}
	if err == nil && info.Mode().IsRegular() {
		return ""
	}
	if inContainer() {
		if _, werr := InContainerAt(workspace); werr != nil {
			return tool + " runs on the host, and cannot tell whether this is a CCY container: " + werr.Error() + "\n"
		}
		return tool + " runs on the host, not inside a CCY container.\n"
	}
	return "CCY is not installed here (" + file + " missing). Run playbooks/imports/play-claude-yolo.yml.\n"
}

// InContainer reports whether this process runs in a CCY container. It guards host tools, so a
// workspace that cannot be looked at is taken as the container, the refusing side: the tool says
// it runs on the host, and InContainerAt has the cause for a caller that can carry it.
func InContainer() bool { return containerAt(Workspace) }

// containerAt is InContainer for a workspace at dir.
func containerAt(dir string) bool {
	in, err := InContainerAt(dir)
	return in || err != nil
}

// InContainerAt reports whether dir is a mounted workspace. A directory that is not there, or
// lies below a file, is no container; any other failure to look at it is returned.
func InContainerAt(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if fsx.Absent(err) {
			return false, nil
		}
		return false, fmt.Errorf("looking at the workspace %s: %w", dir, err)
	}
	return info.IsDir(), nil
}
