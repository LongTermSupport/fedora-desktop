package state

import (
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// The recorded list (Plan 00267 finding F3): an entry is two event ids, as written with their
// keys. 512 fit in the file cap's slack, and past them the oldest goes (AddRecorded).
const (
	capRecorded  = 512
	sizeRecorded = 112
)

// Recorded is an answer Of, to the own ping Ping, whose recorded receipt this member owed: kept
// by its event, so the answer read again (a restart re-reads from its floor) owes nothing more,
// while a distinct answer from the same addressee still does.
type Recorded struct {
	Of   string `json:"of"`
	Ping string `json:"ping"`
}

// WasRecorded is whether answer of's recorded receipt was owed already.
func (s *Store) WasRecorded(of string) bool {
	return slices.ContainsFunc(s.Recorded, func(r Recorded) bool { return r.Of == of })
}

// AddRecorded keeps answer of, to ping, as recorded; one kept already is left as it is. Past
// the cap the oldest goes rather than the write being refused: an answer forgotten owes its
// receipt again only if read again, a duplicate and never a loss.
func (s *Store) AddRecorded(of, ping string) {
	if !s.WasRecorded(of) {
		s.Recorded = roll(s.Recorded, Recorded{Of: of, Ping: ping}, capRecorded)
	}
}

// PruneRecorded forgets the answers to pings not in the outbox, which owe nothing more.
func (s *Store) PruneRecorded() {
	s.Recorded = slices.DeleteFunc(s.Recorded, func(r Recorded) bool {
		return !slices.ContainsFunc(s.Outbox.Pings, func(p Ping) bool { return p.ID == r.Ping })
	})
}

// checkRecorded holds the recorded list well formed: two event ids, each answer once.
func (s *Store) checkRecorded(c *rules) {
	for i, r := range s.Recorded {
		c.need(proto.ValidEventID(r.Of) && proto.ValidEventID(r.Ping), "a recorded answer is not well formed")
		c.need(!slices.ContainsFunc(s.Recorded[:i], func(x Recorded) bool { return x.Of == r.Of }), "an answer is recorded twice")
	}
}
