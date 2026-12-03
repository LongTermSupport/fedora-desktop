package board

import (
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/holdings"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The words of a v2 host seat's SESSION when its holder cannot be taken for the seat's session.
const (
	wordHoldingUnreadable = "(holding unreadable)"
	wordHeldTwice         = "(held in more than one checkout)"
)

// seatPool is the owner's seat store and the checkouts with a pool in it, read once for a pass; err
// is why they could not be, said once when they were read.
type seatPool struct {
	store paths.Store
	keys  []paths.CheckoutKey
	err   error
}

// seatPoolOf is the pass's seat pool, read on the first ask. A pool entry that is no checkout's
// pool holds no seat of any row; shutdown and the seat sweep name it, and the board does not repeat
// it on every redraw.
func (c *Collector) seatPoolOf(s *Snapshot) *seatPool {
	if s.pool != nil {
		return s.pool
	}
	p := &seatPool{}
	s.pool = p
	var state string
	if state, p.err = paths.StateHome(c.Getenv("HOME"), c.Getenv("XDG_STATE_HOME")); p.err == nil {
		if p.store, p.err = paths.SeatStore(state); p.err == nil {
			p.keys, _, p.err = holdings.Checkouts(p.store)
		}
	}
	if p.err != nil {
		c.Term.PrintError("the seat store could not be read (" + p.err.Error() + "); no seat shows its session.")
	}
	return p
}

// v2Holders is the holdings of the team's host seats by member handle, as the seat store has them
// (holdings.OfTeam), a handle held in several checkouts having several. A store that cannot be
// read is said and shows no holder: a row's "-" then means unknown.
func (c *Collector) v2Holders(s *Snapshot, id paths.TeamID) map[string][]heldSeat {
	holders := map[string][]heldSeat{}
	p := c.seatPoolOf(s)
	if p.err != nil {
		return holders
	}
	held, err := holdings.OfTeam(p.store, p.keys, id)
	if err != nil {
		c.Term.PrintError("the seat store's holdings of " + id.String() + " could not be read (" + err.Error() + "); no seat of it shows its session.")
		return holders
	}
	for _, h := range held {
		hs := heldSeat{Holding: h}
		if h.Complete {
			hs.keeper, hs.keeperErr = seat.KeeperOf(p.store, h.Record.Session, id)
		}
		holders[h.Seat.Name.String()] = append(holders[h.Seat.Name.String()], hs)
	}
	return holders
}

// heldSeat is a holding and what its session's seat lock of the team says of its keeper: the
// holding alone is a leftover when the run that made it ended (seat.KeeperOf).
type heldSeat struct {
	seat.Holding

	keeper    seat.Keeper
	keeperErr error
}

// showHolder is row's SESSION, RESTORE and Record from the holdings of its seat. Only a holding
// whose seat lock is held names a session that runs, and only a session ccy's tmux lists can
// be acted on; a holding left by a run that ended never makes a later session of the same name
// the holder, so that name is shown "(ended)" and nothing acts on it. A conflict or a broken
// holding is shown as such, never as a free seat.
func (s *Snapshot) showHolder(row *Row, held []heldSeat) {
	if len(held) > 1 {
		sessions := make([]string, len(held))
		for i, h := range held {
			sessions[i] = h.Record.Session.String()
			if !h.Complete {
				sessions[i] = "(unreadable)"
			}
		}
		row.Session = wordHeldTwice
		row.Where = "its seat is held in more than one checkout of the seat store, by sessions " + strings.Join(sessions, ", ")
		return
	}
	h := held[0]
	name := h.Record.Session.String()
	_, live := s.Live[name]
	switch {
	case !h.Complete:
		row.Session = wordHoldingUnreadable
	case h.keeperErr != nil || h.keeper == seat.KeeperRefused:
		row.Session = name + "(seat lock unreadable)"
	case h.keeper == seat.KeeperRunning && !live:
		row.Session = name + "(not on ccy's tmux)"
	case h.keeper == seat.KeeperRunning:
		row.Session, row.Record, row.HolderRuns = name, name, true
		s.holderRestore(row)
	case live && h.keeper == seat.KeeperEnded:
		row.Session = name + "(ended)"
	case live:
		row.Session = name + "(not confirmed)"
	default:
		row.Session, row.Record = name+"(stopped)", name
		s.holderRestore(row)
	}
}

// holderRestore is the RESTORE word of the session row.Record, when its record has one.
func (s *Snapshot) holderRestore(row *Row) {
	if restores, recorded := s.SessionRestore[row.Record]; recorded {
		row.Restore = term.YesNo(restores)
	}
}
