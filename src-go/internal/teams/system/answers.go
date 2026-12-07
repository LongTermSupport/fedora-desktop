package system

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/state"
)

// AnswerLimit bounds Answers' probe of one team's homeserver: the team list waits at most this
// long for a bus that does not answer (issue 430).
const AnswerLimit = 5 * time.Second

// Answers is whether team's bus answers this machine's pool seats (issue 430): "" when it does,
// else the words of why not, which the team list shows: that no pool seat was found (nothing was
// asked), or that its bus does not answer, and how. It asks the homeserver that a pool seat's own
// seat.json names (this checkout's first seat, else the first of another checkout, so a team whose
// seats are all elsewhere is judged too, lts-agentic-ccy#114), with the CA pinned to it, as that
// seat's member would reach it at its take (seat.VersionsReach: the versions, no token, nothing
// changed there), bounded by AnswerLimit on Timers. A team retired here whose server is gone, or
// whose bus is stopped, does not answer. A seat.json that cannot be read, or a caller that ended,
// is an error: never a team called live or dead on no evidence.
func (c *Cmd) Answers(ctx context.Context, team string) (string, error) {
	if c.Reach == nil || c.Timers == nil {
		return "", errors.New("whether a team's bus answers cannot be judged: no probe or timers are wired")
	}
	b, found, err := c.firstBundle(team)
	if err != nil {
		return "", err
	}
	if !found {
		return "no pool seat of it was found in this machine's seat store, so its bus was not asked", nil
	}
	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := c.Timers.AfterFunc(AnswerLimit, cancel)
	defer stop()
	err = c.Reach.Reach(probeCtx, b)
	switch {
	case err == nil:
		return "", nil
	case ctx.Err() != nil:
		return "", fmt.Errorf("whether team %s's bus answers: %w", team, ctx.Err())
	case probeCtx.Err() != nil:
		return "its bus does not answer: its homeserver at " + b.BaseURL + " gave no answer within " + AnswerLimit.String(), nil
	}
	return "its bus does not answer: its homeserver at " + b.BaseURL + " refused the probe (" + err.Error() + ")", nil
}

// Remote is "" for a team whose homeserver runs on this machine (its status record is here), else
// the words the team list marks it with: its homeserver is on another machine, at the URL a pool
// seat's seat.json names (lts-agentic-ccy#114). A record or seat.json that cannot be read is an
// error, never a team shown unmarked.
func (c *Cmd) Remote(team string) (string, error) {
	if c.Status == nil {
		return "", errors.New("whether a team's homeserver runs here cannot be read: no status record reader is wired")
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return "", fmt.Errorf("team %s: %w", team, err)
	}
	_, here, err := c.Status(id)
	if err != nil {
		return "", fmt.Errorf("the status record of team %s: %w", team, err)
	}
	if here {
		return "", nil
	}
	b, found, err := c.firstBundle(team)
	if err != nil {
		return "", err
	}
	if !found {
		return RemoteWords, nil
	}
	return RemoteWords + ", at " + b.BaseURL, nil
}

// RemoteWords mark a v2 team whose homeserver runs on another machine, in the team list and on
// the board.
const RemoteWords = "its homeserver is on another machine"

// firstBundle is the seat.json of team's first pool seat in this checkout, else of the first in
// another checkout of the seat store; found is false when the store holds no seat of it.
func (c *Cmd) firstBundle(team string) (seat.Bundle, bool, error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return seat.Bundle{}, false, fmt.Errorf("team %s: %w", team, err)
	}
	store, key, _, err := Here(c.Getenv, c.Getwd)
	if err != nil {
		return seat.Bundle{}, false, err
	}
	names, err := PoolSeats(store, key, id)
	if err != nil {
		return seat.Bundle{}, false, err
	}
	if len(names) > 0 {
		b, err := ReadBundle(store.PoolSeat(key, id, names[0]))
		return b, true, err
	}
	teams, err := StoreTeams(store)
	if err != nil {
		return seat.Bundle{}, false, err
	}
	for _, st := range teams {
		if st.ID == id {
			b, err := ReadBundle(st.First)
			return b, true, err
		}
	}
	return seat.Bundle{}, false, nil
}

// ReadBundle is a pool seat's seat.json: the homeserver it logs in to. One that is missing or
// does not decode is an error naming it.
func ReadBundle(p paths.PoolSeat) (seat.Bundle, error) {
	path := p.Bundle()
	data, found, err := state.ReadFile(path, seat.MaxBundle)
	if err == nil && !found {
		err = errors.New("there is none")
	}
	if err == nil {
		var b seat.Bundle
		if b, err = seat.DecodeBundle(data); err == nil {
			return b, nil
		}
	}
	return seat.Bundle{}, fmt.Errorf("the seat.json of pool seat %s: %w", path, err)
}
