package state

import (
	"errors"
	"path/filepath"

	failed "github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/lock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// ErrNoLock is a StoreWriter asked for without a seat lock.
var ErrNoLock = errors.New("state: a store writer needs the seat lock")

// StoreWriter is the one writer of a seat's store.json (MS2): made only from the held
// *lock.SeatLock, it writes through the seat directory it opened, each change one atomic
// replace, and refuses once the lock is closed.
type StoreWriter struct {
	lock *lock.SeatLock
	dir  *homefs.Root
	team string
}

// NewStoreWriter opens l's seat directory below root, which must be the member's own, mode 0700.
func NewStoreWriter(root *homefs.Root, l *lock.SeatLock) (*StoreWriter, error) {
	if l == nil {
		return nil, ErrNoLock
	}
	if err := l.Held(); err != nil {
		return nil, err
	}
	seat := l.Seat()
	dir, err := root.Sub(seat.Dir(), homefs.Private)
	if err != nil {
		return nil, err
	}
	if err := l.LocksIn(dir); err != nil {
		return nil, errors.Join(err, dir.Close())
	}
	return &StoreWriter{lock: l, dir: dir, team: filepath.Base(seat.Dir())}, nil
}

// Load is the seat's store; a missing one is fs.ErrNotExist, and one of another team is
// refused (CodeSeat).
func (w *StoreWriter) Load() (Store, error) {
	s, err := Read(w.dir, w.lock.Seat().Store(), MaxStore, DecodeStore)
	if err != nil {
		return Store{}, err
	}
	if err := w.ownTeam(s); err != nil {
		return Store{}, err
	}
	return s, nil
}

// Write replaces the seat's store with s, while the lock is still held.
func (w *StoreWriter) Write(s Store) error {
	if err := w.lock.Held(); err != nil {
		return err
	}
	if err := w.ownTeam(s); err != nil {
		return err
	}
	data, err := s.encode()
	if err != nil {
		return err
	}
	return w.dir.Replace(w.lock.Seat().Store(), data, fileMode)
}

// AddFailures records failed deliveries in the seat's failures file, beside the store and never
// inside it, while the lock is still held; a record already there for its item and seat is kept
// as it is (Plan 00018). A failures file that does not read cleanly is kept aside and a fresh one
// started, so the record never stops a store write; aside names the kept file, "" when none was.
func (w *StoreWriter) AddFailures(nowMS int64, recs ...failed.Record) (aside string, err error) {
	if err := w.lock.Held(); err != nil {
		return "", err
	}
	team, err := paths.ParseTeamID(w.team)
	if err != nil {
		return "", err
	}
	_, aside, err = failed.Append(w.dir, w.lock.Seat(), team, nowMS, recs...)
	return aside, err
}

// Remove deletes the seat's store.json, and nothing else (seat.lock stays the same inode),
// syncing the directory, while the lock is still held (LN8; the keeper's deletion after a
// removal that timed out). A store already gone is fs.ErrNotExist.
func (w *StoreWriter) Remove() error {
	if err := w.lock.Held(); err != nil {
		return err
	}
	return w.dir.Unlink(w.lock.Seat().Store())
}

// Close closes the seat directory; the lock stays its holder's to close.
func (w *StoreWriter) Close() error { return w.dir.Close() }

// ownTeam refuses a store whose team is not the seat directory's.
func (w *StoreWriter) ownTeam(s Store) error {
	if s.Team.String() != w.team {
		return &InvalidError{File: storeFile, Code: CodeSeat, Rule: "the team is not the seat directory's"}
	}
	return nil
}
