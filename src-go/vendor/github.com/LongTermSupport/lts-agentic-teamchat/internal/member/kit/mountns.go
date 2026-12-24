package kit

import (
	"fmt"
	"io/fs"
	"strconv"
)

// mountNSLink is a process's mount namespace link, relative to a /proc tree.
const mountNSLink = "ns/mnt"

// CountOtherMountNamespaces is how many processes of the /proc tree are in a mount namespace other
// than the reader's own (self): the processes a path-based scan of this namespace cannot judge. A
// process that exits while it is read is skipped; any other failure to read a link is an error.
func CountOtherMountNamespaces(proc fs.FS) (int, error) {
	own, err := fs.ReadLink(proc, "self/"+mountNSLink)
	if err != nil {
		return 0, fmt.Errorf("read self/%s: %w", mountNSLink, err)
	}
	entries, err := fs.ReadDir(proc, ".")
	if err != nil {
		return 0, fmt.Errorf("list processes: %w", err)
	}
	other := 0
	for _, e := range entries {
		if pid, convErr := strconv.Atoi(e.Name()); convErr != nil || pid < 0 {
			continue
		}
		name := e.Name() + "/" + mountNSLink
		ns, err := fs.ReadLink(proc, name)
		if isGone(err) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", name, err)
		}
		if ns != own {
			other++
		}
	}
	return other, nil
}
