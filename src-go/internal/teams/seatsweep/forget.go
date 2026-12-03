package seatsweep

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// forgetUsage is the grammar of `seats forget`.
const forgetUsage = `seats forget <team> [--allow-known-team <team>]`

// parseForget reads the arguments after `forget`: one team, and an override that repeats it.
func parseForget(args []string) (paths.TeamID, bool, error) {
	positional, reason, allow, err := scanAbandon(args)
	if err == nil && (len(positional) != 1 || reason != nil) {
		err = fmt.Errorf("%w: takes %s", errUsage, forgetUsage)
	}
	if err != nil {
		return paths.TeamID{}, false, err
	}
	team, err := paths.ParseTeamID(positional[0])
	if err != nil {
		return paths.TeamID{}, false, fmt.Errorf("%w: team %s: %w", errUsage, strconv.Quote(positional[0]), err)
	}
	if allow != nil && *allow != team.String() {
		return paths.TeamID{}, false, fmt.Errorf("%w: %s must repeat the team being forgotten (%s), not %s", errUsage, flagAllowKnow, team, strconv.Quote(*allow))
	}
	return team, allow != nil, nil
}

// forget is `seats forget` (Plan 00265 R75): every free pool seat of a retired team in the
// working directory's checkout taken out of the pool, on the owner's word that the team is
// retired, so no chooser offers it again. It contacts no server; which teams are retired is the
// owner's to say. One line per seat forgotten on stdout. Exit 64 for a usage error, 78 for no
// seat of the team here or a team a local source still knows (as `seats abandon` judges it),
// 75 when a seat is held (it is kept: release or abandon it first), 1 for any other failure.
func (c *Cmd) forget(ctx context.Context, args []string) term.ExitCode {
	team, allow, err := parseForget(args)
	if err != nil {
		return c.failAs("forget", err, term.ExitUsage)
	}
	store, key, home, err := system.Here(c.Getenv, c.Getwd)
	if err != nil {
		return c.failAs("forget", err, term.ExitFailure)
	}
	seats, err := system.PoolSeats(store, key, team)
	switch {
	case err != nil:
		return c.failAs("forget", err, term.ExitFailure)
	case len(seats) == 0:
		return c.failAs("forget", nothingHere(team, store.PoolTeam(key, team), "has no seat in this checkout's pool"), term.ExitConfig)
	}
	if !allow {
		if why, knownErr := c.knownBy(store, team); knownErr != nil || why != "" {
			return c.failAs("forget", refusalTo("forget", team, why, knownErr), term.ExitConfig)
		}
	}
	cfg := c.Parts
	cfg.StateHome, cfg.RuntimeDir, cfg.Checkout = home, c.Getenv("XDG_RUNTIME_DIR"), key
	s, err := c.Open(cfg)
	if err != nil {
		return c.failAs("forget", err, term.ExitFailure)
	}
	code := c.forgetEach(ctx, s, team, seats)
	if err := s.Close(); err != nil {
		return c.failAs("forget", err, term.ExitFailure)
	}
	return code
}

// forgetEach forgets each seat on its own: the worst outcome is the exit, 1 over 75 over 0.
func (c *Cmd) forgetEach(ctx context.Context, s Store, team paths.TeamID, seats []paths.SeatName) term.ExitCode {
	failed, busy := false, false
	for _, name := range seats {
		forgotten, err := s.Forget(ctx, seat.Seat{Team: team, Name: name})
		if forgotten {
			err = errors.Join(err, c.print(fmt.Sprintf("forgot seat %s of team %s\n", name, team)))
		}
		if err == nil {
			continue
		}
		if errors.Is(err, seat.ErrHeld) {
			busy = true
		} else {
			failed = true
		}
		if werr := c.sayVerb("forget", fmt.Errorf("seat %s of team %s: %w", name, team, err)); werr != nil {
			return term.ExitFailure
		}
	}
	switch {
	case failed:
		return term.ExitFailure
	case busy:
		return term.ExitBusy
	}
	return term.ExitOK
}
