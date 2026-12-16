package health

import (
	"context"
	"errors"
	"fmt"
	"math"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// StatfsSpace is Space by statfs(2) of Path (/var/lib on the host): the blocks an unprivileged
// writer may still use, as Tuwunel's database and the backups are.
type StatfsSpace struct{ Path string }

// Space is Path's filesystem's free and total bytes.
func (s StatfsSpace) Space() (int64, int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(s.Path, &st); err != nil {
		return 0, 0, fmt.Errorf("statfs %s: %w", s.Path, err)
	}
	return spaceOf(s.Path, st)
}

// spaceOf is the free and total bytes of the filesystem st describes for path. statfs(2) counts
// its blocks in units of the fragment size, Frsize: Bsize is only the preferred size of an I/O,
// and sizing by it is wrong by the ratio of the two (issue 138).
func spaceOf(path string, st unix.Statfs_t) (int64, int64, error) {
	if st.Frsize <= 0 {
		return 0, 0, errors.New("statfs " + path + ": no fragment size")
	}
	frsize := uint64(st.Frsize)
	free, freeOK := bytesOf(st.Bavail, frsize)
	total, totalOK := bytesOf(st.Blocks, frsize)
	if !freeOK || !totalOK {
		return 0, 0, errors.New("statfs " + path + ": a size out of range")
	}
	return free, total, nil
}

// bytesOf is blocks of frsize bytes, false when that does not fit an int64.
func bytesOf(blocks, frsize uint64) (int64, bool) {
	if blocks > math.MaxInt64/frsize {
		return 0, false
	}
	n := blocks * frsize
	if n > math.MaxInt64 {
		return 0, false
	}
	return int64(n), true
}

// TeamLocks takes a team's lock in Dir (paths.AdminRunDir on the host) as the health tick.
type TeamLocks struct {
	Dir   string
	Clock Clock
}

// TryLock takes team's lock without waiting (C 3.4: the health timer never waits). It is
// unguarded: a recorded restore refuses only the tick's restart (HB3, RG3).
func (l TeamLocks) TryLock(ctx context.Context, team paths.TeamID) (Releaser, error) {
	return teamlock.Take(ctx, l.Dir, team, "health", 0, l.Clock, teamlock.Unguarded)
}
