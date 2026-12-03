package seat

import (
	"context"
	"fmt"
)

// Forget takes a free pool seat out of the checkout's pool on the owner's word (Plan 00265 R75):
// for a seat of a team that was retired, so no chooser offers the team again. Under the
// allocation lock, the seat's pool directory is moved whole to the pool quarantine and its
// credential file unlinked there. It makes no call to any server. A seat with held/ is
// refused with ErrHeld and left as it is; a seat not in the pool is nothing to do (false). The
// caller judges whether the team is retired.
func (s *Store) Forget(ctx context.Context, seat Seat) (bool, error) {
	pool := s.store.PoolSeat(s.checkout, seat.Team, seat.Name)
	var forgotten bool
	err := s.underLock(ctx, func() error {
		there, err := s.root.exists(pool.Dir())
		if err != nil || !there {
			return err
		}
		held, err := s.root.exists(pool.Held())
		if err != nil {
			return err
		}
		if held {
			return fmt.Errorf("%w: seat %s of team %s; release it, or abandon it, first", ErrHeld, seat.Name, seat.Team)
		}
		if err := s.quarantine(seat, pool.Dir(), s.credentialName(seat)); err != nil {
			return err
		}
		forgotten = true
		return nil
	})
	return forgotten, err
}
