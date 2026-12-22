package seat

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"

	memberstate "github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// claimTextLen is the length of a claim id's text, which ends a released directory's name.
const claimTextLen = 16

// ledgerName is the work ledger's file in a seat directory: the one file a take carries from a
// released directory to the new one.
const ledgerName = "work.json"

// releasedLedger is the work ledger a take carries into a session's new seat directory (issue
// 178): the work.json of the newest released seat directory of the same session and team that has
// one, by the ledger file's modification time, since a claim id is random and orders nothing. It
// is nil with no error when no released directory has a ledger, which leaves the ledger absent as
// it always was.
//
// A released directory is a copy a container could write to, so its ledger is untrusted input:
// opened through no link, read to the ledger's cap, and accepted only if it decodes as a ledger.
// The newest ledger is the one judged: falling back to an older one would hand the session an
// out-of-date record as though it were the latest.
//
// Two limits are accepted, not defended against. The ordering key is a time a container can set,
// so it can make any of its own released ledgers the newest, and only the decode gate stands
// between a crafted one and the session. And one planted link, or any one ledger that cannot be
// looked at, is the newest or fails the look, so it vetoes the carry for as long as it stays: the
// seat starts empty and the notice repeats until the owner removes or fixes the file.
//
// A ledger that cannot be carried does not stop the take: a seat that cannot start is worse than a
// ledger the owner can still recover from the released directory. The seat starts with an empty
// ledger, the file is left where it is, and the notice returned names it; the caller reports the
// notice through Taken.LedgerNotice. It is empty when nothing went wrong.
func (s *Store) releasedLedger(session paths.SessionName, team paths.TeamID) (data []byte, notice string) {
	parent := s.store.ReleasedSessions(session)
	names, err := s.root.entries(parent)
	if errors.Is(err, unix.ENOENT) {
		return nil, ""
	}
	if err != nil {
		return nil, ledgerNotice(parent, err)
	}
	dir, failedAt, err := s.newestLedgerDir(parent, names, team)
	if err != nil {
		return nil, ledgerNotice(failedAt, err)
	}
	if dir == "" {
		return nil, ""
	}
	path := dir + "/" + ledgerName
	data, err = s.root.read(path, memberstate.MaxWork)
	if err == nil {
		_, err = memberstate.DecodeWork(data)
	}
	if err != nil {
		return nil, ledgerNotice(path, err)
	}
	return data, ""
}

// ledgerNotice says that the ledger at path was not carried and why, and that the seat starts with
// an empty one while the file stays where it is for the owner to recover or remove.
func ledgerNotice(path string, err error) string {
	return fmt.Sprintf("teamchat: the released work ledger %s could not be carried (%v): the seat starts with an empty ledger, and the file is left where it is", path, err)
}

// newestLedgerDir is the released directory among names, of team, whose ledger file is the newest;
// empty when none has one. Of equal times the first by name wins, so the choice does not depend on
// the order the directory lists in. When a directory's ledger cannot be looked at, failedAt is its
// path.
func (s *Store) newestLedgerDir(parent string, names []string, team paths.TeamID) (dir, failedAt string, err error) {
	prefix := team.String() + "-"
	var newest string
	var newestAt time.Time
	for _, name := range names {
		claim, ok := strings.CutPrefix(name, prefix)
		if !ok || len(claim) != claimTextLen {
			continue
		}
		if _, err := paths.ParseClaimID(claim); err != nil {
			continue
		}
		candidate := parent + "/" + name
		at, found, err := s.root.modTime(candidate + "/" + ledgerName)
		if err != nil {
			return "", candidate + "/" + ledgerName, err
		}
		if found && (newest == "" || at.After(newestAt)) {
			newest, newestAt = candidate, at
		}
	}
	return newest, "", nil
}

// modTime is the modification time of what full names, a link read as the link itself, and whether
// there is anything: only a name that is absent has none. A directory that is a link, or not a
// directory, is an error and not an absence, so a planted link is reported and not skipped.
func (d *dir) modTime(full string) (time.Time, bool, error) {
	var at time.Time
	found := false
	err := d.inParent(full, func(parent int, name string) error {
		var st unix.Stat_t
		if err := unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		at, found = time.Unix(st.Mtim.Sec, st.Mtim.Nsec), true
		return nil
	})
	if errors.Is(err, unix.ENOENT) {
		return time.Time{}, false, nil
	}
	return at, found, err
}
