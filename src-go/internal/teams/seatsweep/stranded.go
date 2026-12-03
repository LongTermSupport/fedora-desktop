package seatsweep

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatdecl"
)

// Judge is the sweep's stranded judge (sweep.Stranded, Plan 00266 Task B.4): a seat whose
// session's record is still in the registry, but which no restore would ever start, held its
// seat for ever, so a renamed or repaired launch was refused by its own past. A holding is
// stranded only when all three hold:
//
//  1. its hold predates this boot, so a session still starting now keeps its seat;
//  2. its session's keeper is not running (no seat lock, or a free one; a lock the probe would
//     not open says nothing, so it keeps the seat);
//  3. a restore would refuse its record for good (Refusal; ccy-teams gives it RestoreRefusal).
//
// The checks run in that order, so the restore is asked only of a seat the first two leave. A
// record refused only for unapproved claude configuration (Plan 00266 Task A.7) keeps its seat:
// approving it makes the session restorable again.
type Judge struct {
	Store paths.Store
	// Boot is when this boot began, Unix seconds (boottime.Read).
	Boot func() (int64, error)
	// Record is the session's registry record.
	Record func(paths.SessionName) (registry.Record, error)
	// Refusal is why a restore would never start the record, "" when it would; an error when
	// that cannot be told now.
	Refusal func(registry.Record) (string, error)
}

// RestoreRefusal is the production Refusal: why a restore would never start rec, by the record
// refusals ccy-teams can judge without ccy-sessions: its directory is gone or is no checkout
// (registry.CheckoutRefusal), its --token is no pool name (registry.TokenNameRefusal), its
// --teams seats are not its checkout's pool seats of its kind (seatdecl, the restore's own seat
// check; teamStatus reads a team's status record), its prefix names no launcher, it holds words a restore never replays, or conversation.StartPlan (the decision every
// restore takes, rule project_start_decision) refuses it for good (conversation.Unresumable).
// What cannot be told now (a directory or a conversation record that could not be read, a
// launcher directory set wrongly) is an error, so the seat is kept.
func RestoreRefusal(getenv func(string) string, teamStatus func(paths.TeamID) (status.Record, bool, error)) func(registry.Record) (string, error) {
	return func(rec registry.Record) (string, error) {
		_, err := os.Stat(rec.Dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "its directory " + rec.Dir + " is not there", nil
		case err != nil:
			return "", err
		}
		if why, err := registry.CheckoutRefusal(rec.Dir, getenv("HOME")); err != nil {
			return "", err
		} else if why != "" {
			return "its directory " + rec.Dir + " " + why, nil
		}
		if token, why := registry.TokenNameRefusal(rec); why != "" {
			return "its --token " + token + " is not a token's name (" + why + ")", nil
		}
		if _, sentence, err := (seatdecl.Check{Getenv: getenv, Status: teamStatus}).Refusal(rec); err != nil {
			return "", err
		} else if sentence != "" {
			return sentence, nil
		}
		var unknown *registry.UnknownPrefixError
		if _, err := registry.Launcher(getenv, rec); errors.As(err, &unknown) {
			return err.Error(), nil
		} else if err != nil {
			return "", err
		}
		if why := replayRefusal(rec); why != "" {
			return why, nil
		}
		_, err = conversation.StartPlan(rec, conversation.Here(getenv))
		switch {
		case err == nil:
			return "", nil
		case conversation.Unresumable(err):
			return err.Error(), nil
		}
		return "", err
	}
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
	refusal, err := j.Refusal(rec)
	if err != nil {
		return "", false, fmt.Errorf("whether a restore would start session %s: %w", session, err)
	}
	if refusal == "" {
		return "", false, nil
	}
	return "its session has not run since this boot began and a restore would not start it: " + refusal, true, nil
}

// replayRefusal is registry.ReplayRefusal said: why a restore never replays rec's words, "" when
// it would.
func replayRefusal(rec registry.Record) string {
	refused := registry.ReplayRefusal(rec)
	if refused == nil {
		return ""
	}
	return refused.Error()
}
