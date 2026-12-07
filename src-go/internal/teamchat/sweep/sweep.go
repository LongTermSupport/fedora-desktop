// Package sweep is the owner's seat sweep of the v2 agent-team bus (Plan 00209 SPEC-n2e.md
// section 6, C 3.7.5, DC21, INT7): every pool seat the checkout holds is released when its
// session is over or no longer wants it, and otherwise kept, a disconnected notice posted once
// for a run that ended. Every judgement of the seat lock is the store's (seat.Store.Announce):
// the sweep reads nothing a container can write, takes the allocation lock only where a release
// and an announce take it, and makes no root call.
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package sweep

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
)

// Store is the part of the seat store (seat.Store) the sweep uses.
type Store interface {
	Holdings() ([]seat.Holding, error)
	Release(ctx context.Context, r seat.Release) error
	Announce(ctx context.Context, s seat.Seat, session paths.SessionName) error
}

// Desired answers whether a session still desires a seat (its desired.json, C 3.7.5), a file
// the owner writes and the container only reads.
type Desired interface {
	Desires(session paths.SessionName, s seat.Seat) (bool, error)
}

// Stranded judges a holding whose session's record is still there: whether that session can
// never come back to the seat (Plan 00266 Task B.4: a record a restore refuses would hold its
// seat for ever), and why. The judge is the owner's, host-side; a holding it cannot judge is an
// error, and the holding is kept.
type Stranded interface {
	Stranded(ctx context.Context, h seat.Holding) (why string, stranded bool, err error)
}

// Action is what the sweep did with a holding.
type Action string

const (
	// Released is a holding whose session is over, or whose held/ is incomplete.
	Released Action = "released"
	// Left is a holding whose session goes on without the seat: released, no notice due.
	Left Action = "left"
	// Kept is a holding its session still wants: announced if its run ended, and kept held.
	Kept Action = "kept"
)

// Result is one holding swept: its action, why a stranded one was released, and the error that
// stopped it.
type Result struct {
	Seat    seat.Seat
	Session paths.SessionName
	Action  Action
	Why     string
	Err     error
}

// Sweep passes over every holding of the store, each on its own (SW2): one's failure is in its
// Result and the others still run. A store that cannot list its holdings, or a cancelled
// context, is the sweep's error.
func Sweep(ctx context.Context, store Store, sessions seat.Sessions, desired Desired, stranded Stranded) ([]Result, error) {
	holdings, err := store.Holdings()
	if err != nil {
		return nil, fmt.Errorf("sweep: the holdings: %w", err)
	}
	out := make([]Result, 0, len(holdings))
	for _, h := range holdings {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		r := one(ctx, store, sessions, desired, stranded, h)
		r.Seat, r.Session = h.Seat, h.Record.Session
		out = append(out, r)
	}
	return out, nil
}

// one sweeps a holding. An incomplete held/ names no session; its release quarantines it. A
// stranded session's seat is released as its end is, with its notice, whether it still wants
// the seat or not: it will never run again to use it.
func one(ctx context.Context, store Store, sessions seat.Sessions, desired Desired, stranded Stranded, h seat.Holding) Result {
	if !h.Complete {
		return Result{Action: Released, Err: store.Release(ctx, seat.Release{Seat: h.Seat})}
	}
	session := h.Record.Session
	restorable, err := sessions.Restorable(session)
	if err != nil {
		return Result{Err: fmt.Errorf("sweep: the record of session %s: %w", session, err)}
	}
	if !restorable {
		return Result{Action: Released, Err: store.Release(ctx, seat.Release{Seat: h.Seat, Session: session})}
	}
	why, dead, err := stranded.Stranded(ctx, h)
	if err != nil {
		return Result{Err: fmt.Errorf("sweep: whether session %s can come back to its seat: %w", session, err)}
	}
	if dead {
		return Result{Action: Released, Why: why, Err: store.Release(ctx, seat.Release{Seat: h.Seat, Session: session})}
	}
	wanted, err := desired.Desires(session, h.Seat)
	if err != nil {
		return Result{Err: fmt.Errorf("sweep: what session %s desires: %w", session, err)}
	}
	if !wanted {
		return Result{Action: Left, Err: store.Release(ctx, seat.Release{Seat: h.Seat, Session: session, Leaving: true})}
	}
	return Result{Action: Kept, Err: store.Announce(ctx, h.Seat, session)}
}
