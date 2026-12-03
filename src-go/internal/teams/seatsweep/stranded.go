package seatsweep

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// Judge is the sweep's stranded judge (sweep.Stranded, Plan 00266 Task B.4): a seat whose
// session's record is still in the registry, but which no restore would ever start, held its
// seat for ever, so a renamed or repaired launch was refused by its own past. A holding is
// stranded only when all three hold:
//
//  1. its hold predates this boot, so a session still starting now keeps its seat;
//  2. its session's keeper is not running (no seat lock, or a free one; a lock the probe would
//     not open says nothing, so it keeps the seat);
//  3. the restore's start decision refuses its record (Refusal; ccy-teams gives it
//     conversation.StartPlan, the decision every restore takes, rule project_start_decision).
//
// The checks run in that order, so the restore is asked only of a seat the first two leave.
type Judge struct {
	Store paths.Store
	// Boot is when this boot began, Unix seconds (boottime.Read).
	Boot func() (int64, error)
	// Record is the session's registry record.
	Record func(paths.SessionName) (registry.Record, error)
	// Refusal is why a restore would not start the record; nil when it would.
	Refusal func(registry.Record) error
}

// Stranded is whether the holding's session can never come back to its seat, and why.
func (j Judge) Stranded(_ context.Context, h seat.Holding) (string, bool, error) {
	boot, err := j.Boot()
	if err != nil {
		return "", false, err
	}
	if h.Record.SinceMS >= boot*1000 {
		return "", false, nil
	}
	session := h.Record.Session
	keeper, err := seat.KeeperOf(j.Store, session, h.Seat.Team)
	if err != nil {
		return "", false, fmt.Errorf("the seat lock of session %s: %w", session, err)
	}
	if keeper == seat.KeeperRunning || keeper == seat.KeeperRefused {
		return "", false, nil
	}
	rec, err := j.Record(session)
	if err != nil {
		return "", false, fmt.Errorf("the registry record of session %s: %w", session, err)
	}
	refusal := j.Refusal(rec)
	if refusal == nil {
		return "", false, nil
	}
	return "its session has not run since this boot began and a restore would not start it: " + refusal.Error(), true, nil
}
