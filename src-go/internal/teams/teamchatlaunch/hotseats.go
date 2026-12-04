package teamchatlaunch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatmodel"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
)

// ErrNotJoined is a leave of a team the session's desired membership does not name.
var ErrNotJoined = errors.New("the session is not on the team")

// WriteDesired writes d as the session's desired.json, 0600 and atomically, its control
// directory made first: the one writer of the file, for the launch's generation 1 and every
// later one (C 3.7.5).
func WriteDesired(store paths.Store, d state.Desired) error {
	data, err := d.Encode()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(store.Control(d.Session), 0o700); err != nil {
		return fmt.Errorf("make the control directory: %w", err)
	}
	return fsx.WriteAtomic(store.DesiredFile(d.Session), "desired membership", data, 0o600)
}

// HotParts is what a running v2 session's seats are changed through: the launch's seat store
// and take, the store's session records (whose seats are held, for a seat not named), the
// store opened for a release, the probe of a seat lock's keeper, and stderr for a join's note.
type HotParts struct {
	Launch   *Launch
	Sessions seat.Sessions
	Holder   func() (Holder, error)
	Keeper   func(paths.Store, paths.SessionName, paths.TeamID) (seat.Keeper, error)
	Stderr   io.Writer
}

// HotSeats is a running v2 (teamchat) session's seats, changed while it runs (C 3.7.5, register
// R41): a join takes the seat as a launch takes it, then writes the next generation of the
// session's desired.json, which its keeper follows (RC1); a leave writes the next generation
// without the seat and with a released farewell, then releases the seat once the keeper has let
// it go. ccy-teams session add and remove are its callers.
type HotSeats struct {
	parts   HotParts
	session paths.SessionName
	desired state.Desired
}

// OpenHotSeats reads the session's desired.json; found is false when it has none, which is a
// session that was not launched on teamchat.
func OpenHotSeats(parts HotParts, session paths.SessionName) (*HotSeats, bool, error) {
	if err := parts.Launch.checkKind(); err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(parts.Launch.Store.DesiredFile(session))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read the desired membership of session %s: %w", session, err)
	}
	d, err := state.DecodeDesired(data)
	if err != nil {
		return nil, false, fmt.Errorf("the desired membership of session %s: %w", session, err)
	}
	return &HotSeats{parts: parts, session: session, desired: d}, true, nil
}

// HotSeats opens the seats of the running session in checkout, for ccy-teams session add and
// remove; found is false for a session with no v2 desired membership (a name v2 cannot give a
// session included). kind is the session's seat kind: podman for a ccy session, host for a cc one;
// any other is refused (ErrKind).
func (v *Verbs) HotSeats(checkout, session, kind string) (*HotSeats, bool, error) {
	name, ok := v2Session(session)
	if !ok {
		return nil, false, nil
	}
	store, key, home, err := system.Here(v.Getenv, func() (string, error) { return checkout, nil })
	if err != nil {
		return nil, false, err
	}
	cfg := v.config(home, key)
	parts := HotParts{
		Launch:   &Launch{Store: store, Checkout: key, Kind: kind, Taker: v.Taker(cfg), Status: v.Status, Life: v.Life, NowMS: v.NowMS},
		Sessions: cfg.Sessions,
		Holder:   func() (Holder, error) { return v.Holder(cfg) },
		Keeper:   seat.KeeperOf,
		Stderr:   v.Stderr,
	}
	return OpenHotSeats(parts, name)
}

// v2Session is the session's name, and false for one v2 never gives a session.
func v2Session(session string) (paths.SessionName, bool) {
	name, err := paths.ParseSessionName(session)
	return name, err == nil
}

// Kind is the seat kind the session's seats are taken as: podman for a ccy session, host for cc.
func (h *HotSeats) Kind() string { return h.parts.Launch.Kind }

// Desired is the generation last read or written.
func (h *HotSeats) Desired() state.Desired { return h.desired }

// Choose is the seat a join of team takes: given, which must be a pool seat of the checkout, or
// else the lowest free pool seat, as the launch's chooser offers it. It is the seat part and the
// handle; no pool seat to take is ErrSeat, naming how to add one. A team whose seats cannot be
// taken here (removed from this machine, register R59) is refused first, either way.
func (h *HotSeats) Choose(team, given string) (string, string, error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrSeat, err)
	}
	l := h.parts.Launch
	if err = l.life(id); err != nil {
		return "", "", err
	}
	if given != "" {
		pool, err := system.PoolSeats(l.Store, l.Checkout, id)
		if err != nil {
			return "", "", err
		}
		name, err := ChooseSeat(pool, team, given, l.Kind)
		if err != nil {
			return "", "", fmt.Errorf("team %s: %w", team, err)
		}
		return given, name.String(), nil
	}
	pool, err := system.PoolState(l.Store, l.Checkout, id, h.parts.Sessions, l.Kind)
	if err != nil {
		return "", "", err
	}
	free, ok := seatchoice.Default(pool)
	if !ok {
		return "", "", fmt.Errorf("%w: team %s has no free %s seat in this checkout; add one with %s", ErrSeat, team, l.Kind, seatchoice.AddCommand(team, l.Kind))
	}
	return free.Name, free.Handle, nil
}

// Join takes seat seatPart of team for the session, the way its launch took its seats (the pool
// seat, its roster state, under the allocation lock), then writes the next generation naming it.
// Nothing is written when the take fails; a generation that cannot be written releases the seat
// taken, so no seat stays held for a session that does not name it. A seat with a model is told
// first that the model is not used (modelNote); nothing is taken when that cannot be said.
func (h *HotSeats) Join(ctx context.Context, team, seatPart string) error {
	l := h.parts.Launch
	chosen, takes, err := l.choose(seatPart + "@" + team)
	if err != nil {
		return err
	}
	if err = h.modelNote(chosen[0]); err != nil {
		return err
	}
	takes[0].Session = h.session
	if err = l.Taker.TakeAll(ctx, takes); err != nil {
		return err
	}
	c := chosen[0]
	seats := append(slices.Clone(h.desired.Seats), state.DesiredSeat{Team: c.Team, Seat: c.Seat, Duty: c.Duty})
	if err = h.write(seats, h.without(c.Team, c.Seat)); err != nil {
		return h.releaseAfter(ctx, team, err)
	}
	return nil
}

// releaseAfter releases the seat a join took after writeErr kept its generation from being
// written, and returns writeErr with what the release found.
func (h *HotSeats) releaseAfter(ctx context.Context, team string, writeErr error) error {
	released, relErr := h.Release(ctx, team)
	if relErr != nil {
		return errors.Join(writeErr, fmt.Errorf("the seat taken is still held: %w", relErr))
	}
	if !released {
		return errors.Join(writeErr, errors.New("the seat taken was not found in the seat store to release"))
	}
	return fmt.Errorf("%w; the seat taken is released", writeErr)
}

// modelNote says on stderr that the joined seat's model (register R39: its own, else its team's)
// is not used: a join adds the seat to a claude already running on the model its launch gave it,
// and only a launch passes a model. A seat with no model is not said.
func (h *HotSeats) modelNote(c Chosen) error {
	models, err := seatmodel.Read(h.parts.Launch.Store)
	if err != nil {
		return err
	}
	pick := models.For([]seatmodel.Seat{{Team: c.Team, Name: c.Name}})
	if pick.Model == "" {
		return nil
	}
	line := "Model: " + pick.Model + " (seat " + c.Name.String() + " of team " + c.Team.String() +
		") is not used for this join: the session keeps the model it was launched on; relaunch it to start on a seat's model.\n"
	if _, err := io.WriteString(h.parts.Stderr, line); err != nil {
		return fmt.Errorf("could not write to stderr: %w", err)
	}
	return nil
}

// Leave writes the next generation without the session's seat of team and with a released
// farewell for it (the member posts its goodbye, B 2.10), and is the seat left.
func (h *HotSeats) Leave(team string) (state.DesiredSeat, error) {
	i := slices.IndexFunc(h.desired.Seats, func(s state.DesiredSeat) bool { return s.Team.String() == team })
	if i < 0 {
		return state.DesiredSeat{}, fmt.Errorf("%w: session %s is not on %s", ErrNotJoined, h.session, team)
	}
	left := h.desired.Seats[i]
	farewell := append(h.without(left.Team, left.Seat), state.Farewell{Team: left.Team, Seat: left.Seat, Reason: state.FarewellReleased})
	return left, h.write(slices.Delete(slices.Clone(h.desired.Seats), i, i+1), farewell)
}

// Put writes the next generation with seats, the farewells of seats it names dropped: a failed
// join put back.
func (h *HotSeats) Put(seats []state.DesiredSeat) error {
	farewell := slices.DeleteFunc(slices.Clone(h.desired.Farewell), func(f state.Farewell) bool {
		return slices.ContainsFunc(seats, func(s state.DesiredSeat) bool { return s.Team == f.Team && s.Seat == f.Seat })
	})
	return h.write(slices.Clone(seats), farewell)
}

// without is the current farewells less the seat's.
func (h *HotSeats) without(team paths.TeamID, seatPart string) []state.Farewell {
	return slices.DeleteFunc(slices.Clone(h.desired.Farewell), func(f state.Farewell) bool { return f.Team == team && f.Seat == seatPart })
}

func (h *HotSeats) write(seats []state.DesiredSeat, farewell []state.Farewell) error {
	next := h.desired
	next.Generation++
	next.WrittenMS = h.parts.Launch.NowMS()
	next.Seats, next.Farewell = seats, farewell
	if err := WriteDesired(h.parts.Launch.Store, next); err != nil {
		return err
	}
	h.desired = next
	return nil
}

// Applied is whether the session has joined seat seatPart of team at the generation last written:
// its keeper's seat lock held (seat.KeeperOf), its report.json naming the seat with that
// generation applied, and the link having had an answer from the team's homeserver
// (last_sync_ok_ms) with the team not down (register R60: a seat held is local proof only; a
// homeserver the session cannot reach is held and never joined). Until then why says what is
// missing; a team the link has down is named as one the session cannot reach, with its cause.
func (h *HotSeats) Applied(team, seatPart string) (bool, string, error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return false, "", err
	}
	store := h.parts.Launch.Store
	keeper, err := h.parts.Keeper(store, h.session, id)
	if err != nil {
		return false, "", fmt.Errorf("the seat lock of %s: %w", team, err)
	}
	data, err := os.ReadFile(store.SessionSeat(h.session, id).Report())
	if errors.Is(err, os.ErrNotExist) {
		return false, "the session's keeper has written no report of the seat", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("the report of %s: %w", team, err)
	}
	rep, err := state.DecodeReport(data)
	if err != nil {
		return false, "", fmt.Errorf("the report of %s: %w", team, err)
	}
	gen := h.desired.Generation
	switch {
	case rep.Desired.Generation < gen:
		return false, fmt.Sprintf("the session's keeper has reported generation %d, not %d yet", rep.Desired.Generation, gen), nil
	case rep.Desired.State != state.DesiredApplied:
		code := ""
		if rep.Desired.Code != nil {
			code = *rep.Desired.Code
		}
		return false, fmt.Sprintf("the session's keeper refused the desired membership (%s)", code), nil
	case rep.Seat.Seat != seatPart:
		return false, fmt.Sprintf("the session's report names seat %s, not %s", rep.Seat.Seat, seatPart), nil
	case keeper != seat.KeeperRunning:
		return false, "the seat lock is not held", nil
	case rep.Down != nil:
		return false, fmt.Sprintf("the session cannot reach team %s's homeserver: its link has the team down (%s)", team, *rep.Down), nil
	case rep.LastSyncOKMS == nil:
		return false, fmt.Sprintf("the session's link has had no answer from team %s's homeserver yet", team), nil
	}
	return true, "", nil
}

// Handle is the member handle of the seat the session holds in team, from the seat store: the one
// name teamchat-admin's member verbs take, which a release takes away with the holding.
func (h *HotSeats) Handle(_ context.Context, team string) (handle string, err error) {
	holder, err := h.parts.Holder()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, holder.Close()) }()
	holdings, err := holder.Holdings()
	if err != nil {
		return "", fmt.Errorf("the seats of session %s: %w", h.session, err)
	}
	for _, held := range seat.HeldBy(holdings, h.session) {
		if held.Seat.Team.String() == team {
			return held.Seat.Name.String(), nil
		}
	}
	return "", fmt.Errorf("the seat store holds no seat of %s for session %s", team, h.session)
}

// Left is the seat the session last left in team (the last released farewell of desired.json),
// found in the checkout's pool by its seat part and the session's kind: its member handle, and the
// session the seat store holds it for now ("" none). found is false when the session left no seat
// of team, or the pool no longer has it. `session remove --park` reads it, so a park that did not
// finish is finished by the same command, with no handle typed (Plan 00265 R90).
func (h *HotSeats) Left(team string) (handle, heldBy string, found bool, err error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return "", "", false, err
	}
	var farewell *state.Farewell
	for _, f := range slices.Backward(h.desired.Farewell) {
		if f.Team == id && f.Reason == state.FarewellReleased {
			farewell = &f
			break
		}
	}
	if farewell == nil {
		return "", "", false, nil
	}
	l := h.parts.Launch
	pool, err := system.PoolSeats(l.Store, l.Checkout, id)
	if err != nil {
		return "", "", false, err
	}
	name, inPool := leftInPool(pool, farewell.Seat, l.Kind)
	if !inPool {
		return "", "", false, fmt.Errorf("the seat session %s left in %s (seat %s) is no longer in this checkout's pool, so its member cannot be found here", h.session, team, farewell.Seat)
	}
	holder, err := h.parts.Holder()
	if err != nil {
		return "", "", false, err
	}
	defer func() { err = errors.Join(err, holder.Close()) }()
	holdings, err := holder.Holdings()
	if err != nil {
		return "", "", false, fmt.Errorf("the seats of %s: %w", team, err)
	}
	for _, held := range holdings {
		if held.Complete && held.Seat.Team == id && held.Seat.Name == name {
			heldBy = held.Record.Session.String()
		}
	}
	return name.String(), heldBy, true, nil
}

// Parked writes the next generation with the last released farewell of team marked parked: its
// member is parked, so Left no longer names it. The keeper reads a farewell only for a seat it is
// removing, so marking one it has let go changes nothing it does.
func (h *HotSeats) Parked(team string) error {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return err
	}
	farewell := slices.Clone(h.desired.Farewell)
	for i := len(farewell) - 1; i >= 0; i-- {
		if farewell[i].Team == id && farewell[i].Reason == state.FarewellReleased {
			farewell[i].Reason = state.FarewellParked
			return h.write(slices.Clone(h.desired.Seats), farewell)
		}
	}
	return fmt.Errorf("session %s has no released farewell of %s to mark parked", h.session, team)
}

// leftInPool is the pool seat of kind whose handle's seat part is seatPart; false for none.
func leftInPool(pool []paths.SeatName, seatPart, kind string) (paths.SeatName, bool) {
	for _, n := range pool {
		if h, ok := proto.ParseHandle(n.String()); ok && h.Seat == seatPart && h.Type == kind {
			return n, true
		}
	}
	return paths.SeatName{}, false
}

// Release releases the session's seat of team as a leave (no disconnected notice: the session
// goes on), waiting, bounded, for the keeper to let its seat lock go (C 3.7.3). released is false
// when the seat store holds no seat of team for the session, so nothing was released.
func (h *HotSeats) Release(ctx context.Context, team string) (released bool, err error) {
	holder, err := h.parts.Holder()
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, holder.Close()) }()
	holdings, err := holder.Holdings()
	if err != nil {
		return false, fmt.Errorf("the seats of session %s: %w", h.session, err)
	}
	for _, held := range seat.HeldBy(holdings, h.session) {
		if held.Seat.Team.String() == team {
			return true, holder.Release(ctx, seat.Release{Seat: held.Seat, Session: h.session, Leaving: true})
		}
	}
	return false, nil
}
