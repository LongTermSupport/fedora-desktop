package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const msgStoreRefused exits.Template = "the store of team {} does not decode; run status and tell a human"

// errNoStore is a write before the team's first Load made its store.
var errNoStore = errors.New("engine: the team has no store yet")

// clone is a deep copy of s, so a caller's change never reaches the engine's memory.
func clone(s state.Store) (state.Store, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return state.Store{}, fmt.Errorf("engine: copy the store: %w", err)
	}
	var out state.Store
	if err := json.Unmarshal(data, &out); err != nil {
		return state.Store{}, fmt.Errorf("engine: copy the store: %w", err)
	}
	return out, nil
}

// heldFor is t's held team for a team goroutine's call: ErrRemoved once removed (or never
// held), the store's refusal while refused.
func (e *Engine) heldFor(t paths.TeamID) (*held, error) {
	h := e.teams[t]
	switch {
	case h == nil || h.removed:
		return nil, team.ErrRemoved
	case h.refused:
		return nil, exits.New(exits.CodeStore, &t, msgStoreRefused, exits.Team(t))
	}
	return h, nil
}

// change is one store write of t's store: f changes a copy, and the copy is written and kept
// only when f says it changed and the write succeeded, so memory never runs ahead of the disk.
func (e *Engine) change(ctx context.Context, t paths.TeamID, f func(h *held, s *state.Store) (bool, error)) error {
	var out error
	if err := e.do(ctx, func() { out = e.changeLocked(t, f) }); err != nil {
		return err
	}
	return out
}

func (e *Engine) changeLocked(t paths.TeamID, f func(h *held, s *state.Store) (bool, error)) error {
	h, err := e.heldFor(t)
	if err != nil {
		return err
	}
	if h.store == nil {
		return errNoStore
	}
	s, err := clone(*h.store)
	if err != nil {
		return err
	}
	changed, err := f(h, &s)
	if err != nil || !changed {
		return err
	}
	if err := h.writer.Write(s); err != nil {
		return fmt.Errorf("engine: team %s: %w", t, err)
	}
	before, owed := h.store.Receipts, h.store.Outgoing
	h.store = &s
	h.tellReceipts(before, owed)
	e.publish()
	return nil
}

// Load is t's store, created for userID with this run when there is none yet (team.Engine).
func (e *Engine) Load(t paths.TeamID, userID string) (state.Store, error) {
	var (
		out     state.Store
		loadErr error
	)
	if err := e.do(context.Background(), func() { out, loadErr = e.loadLocked(t, userID) }); err != nil {
		return state.Store{}, err
	}
	return out, loadErr
}

func (e *Engine) loadLocked(t paths.TeamID, userID string) (state.Store, error) {
	h, err := e.heldFor(t)
	if err != nil {
		return state.Store{}, err
	}
	if h.store == nil {
		now := e.cfg.Clock.WallMS()
		bucket := proto.FullBucket(proto.DefaultLimits(), now)
		s := state.NewStore(t, userID, state.StoreRun{ID: e.cfg.Run, StartedMS: now},
			state.Gate{Credit: bucket.Credit, AtMS: bucket.AtMs, Recent: []state.GateKey{}})
		if err := h.writer.Write(s); err != nil {
			return state.Store{}, fmt.Errorf("engine: team %s: create the store: %w", t, err)
		}
		h.store = &s
		h.noteContact()
		if h.userID == "" {
			h.userID = userID
		}
		e.publish()
	}
	return clone(*h.store)
}

// View is what Judge reads of the store (gap 14, SY4a): which ids are pending or delivered,
// what the ledger and the outbox know of the related events, and this member's own pings.
func (e *Engine) View(t paths.TeamID, ids, relations []string, r proto.Roster) (team.View, error) {
	var (
		out     team.View
		viewErr error
	)
	if err := e.do(context.Background(), func() {
		h, err := e.heldFor(t)
		if err != nil {
			viewErr = err
			return
		}
		out = view(h, ids, relations, r)
	}); err != nil {
		return team.View{}, err
	}
	return out, viewErr
}

func view(h *held, ids, relations []string, r proto.Roster) team.View {
	v := team.View{SeenIDs: map[string]bool{}, Events: map[string]proto.Related{}, OwnPings: map[string]proto.OwnPing{}}
	if h.store == nil {
		return v
	}
	s := h.store
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	related := map[string]bool{}
	for _, id := range relations {
		related[id] = true
	}
	for _, p := range s.Pending {
		if want[p.ID] {
			v.SeenIDs[p.ID] = true
		}
	}
	for _, l := range s.Ledger {
		if want[l.ID] {
			v.SeenIDs[l.ID] = true
		}
		if related[l.ID] {
			v.Events[l.ID] = ledgerRelated(l, h.anchors.MainRoom, r)
		}
	}
	for _, p := range s.Outbox.Pings {
		v.OwnPings[p.ID] = proto.OwnPing{Verb: p.Verb, To: slices.Clone(p.To), OriginTs: p.SentMS}
		if related[p.ID] {
			v.Events[p.ID] = pingRelated(p, s.UserID, h.anchors.MainRoom, r)
		}
	}
	return v
}

// ledgerRelated is a delivered item as a later event's relation reads it.
func ledgerRelated(l state.Ledger, main string, r proto.Roster) proto.Related {
	rel := proto.Related{Sender: l.From, RoomID: roomID(main, r, l.Room), AddressedToSelf: true, AddressedToRosterAgent: true}
	if l.Verb != nil {
		rel.Verb = *l.Verb
	}
	return rel
}

// pingRelated is one of this member's outbox pings as a later event's relation reads it.
func pingRelated(p state.Ping, self, main string, r proto.Roster) proto.Related {
	return proto.Related{
		Sender: self, RoomID: main, Verb: p.Verb,
		AddressedToRosterAgent: slices.ContainsFunc(p.To, r.HumanReader),
	}
}

// roomID is the room id of a store's room purpose: main from the bundle, the side rooms from
// the roster; "" for a room neither names.
func roomID(main string, r proto.Roster, purpose string) string {
	switch purpose {
	case proto.PurposeMain:
		return main
	case proto.PurposeQuestions:
		return r.Rooms.Questions
	case proto.PurposeReports:
		return r.Rooms.Reports
	}
	return ""
}

// Persist is one store write of b (SY5): its position, floors and new items, its redactions
// removing items still pending or handed, and the outbox updates its echoes and answers made,
// expired pings pruned; then a wake of every wait and the TIMEOUT timer re-armed. It returns the
// store's main floor after the write. An item already pending or delivered is not added twice.
// A full pending list refuses the whole batch, loudly (B 2.3.2), so nothing is dropped and the
// batch is fetched again; but an agent item, which carries its overflow, a full agent share
// turns into a rate drop, its sender told when a bounce is owed (Plan 00267 C4). An answer in
// a refused batch is not counted until the batch is written (SY7 case 4).
func (e *Engine) Persist(ctx context.Context, b team.Batch) (state.Floor, error) {
	var (
		out   error
		floor state.Floor
	)
	if err := e.do(ctx, func() {
		defer e.arm()
		var (
			added      map[string]proto.Verdict
			overflowed []string
			withheld   []state.Drop
			unsent     []state.Outgoing
			notes      map[string][]answerNote
			unknown    []string
			pruned     []string
			lines      []proto.Answered
			dropped    questionsDrop
		)
		now := e.cfg.Clock.WallMS()
		out = e.changeLocked(b.Team, func(_ *held, s *state.Store) (bool, error) {
			a, err := apply(s, b, now)
			if err != nil {
				return false, err
			}
			added, overflowed, withheld, unsent = a.added, a.overflowed, a.withheld, a.unsent
			// An answer dropped for rate is never delivered, so it settles no own ping.
			b.Answered = slices.DeleteFunc(slices.Clone(b.Answered), func(a team.Answer) bool { return slices.Contains(overflowed, a.ID) })
			if dropped, err = applyQuestions(s, b); err != nil {
				return false, err
			}
			if dropped.relayed, err = queueRelays(s, b, now); err != nil {
				return false, err
			}
			floor, _ = s.Sync.Floor(proto.PurposeMain)
			notes, unknown = applyOutbox(s, b)
			lines = answeredLines(s, b)
			pruned = pruneOutbox(s, now)
			return true, nil
		})
		if out != nil {
			return
		}
		// Memory follows the disk: only a written batch's content, counts and answers are kept.
		h := e.teams[b.Team]
		maps.Copy(h.content, added)
		awaiting := awaitingIDs(h.store)
		for _, id := range b.Redacts {
			if !awaiting[id] {
				delete(h.content, id)
			}
		}
		e.afterQuestions(h, b.Team, dropped)
		h.keepUncounted(b)
		h.counts = h.counts.Add(b.Counts).Add(e.overflowCounts(b.Team, overflowed))
		e.logWithheld(b.Team, withheld)
		e.logUnsent(b.Team, unsent)
		b.HeldBack = heldBackWritten(b, overflowed)
		h.delivery.hold(b, lines)
		h.note(notes, pruned)
		for _, id := range unknown {
			e.logf("team %s: an answer to %s, which is not in the outbox, is ignored", b.Team, id)
		}
		e.wake()
	}); err != nil {
		return state.Floor{}, err
	}
	return floor, out
}

// overflowCounts are the rate drops a full agent share made of a written batch's items, each
// logged by its event (Plan 00267 C4).
func (e *Engine) overflowCounts(tm paths.TeamID, ids []string) team.Counts {
	var c team.Counts
	for _, id := range ids {
		c.Drop(proto.ReasonRate)
		e.logf("team %s: dropped %s: rate (pending's agent share is full)", tm, id)
	}
	return c
}

// logWithheld names each drop of a written batch whose owed bounce no queue could hold.
func (e *Engine) logWithheld(tm paths.TeamID, withheld []state.Drop) {
	for _, d := range withheld {
		e.logf("team %s: dropped %s: %s, its bounce withheld (one batch owed more bounces than the receipt queue holds)", tm, d.ID, d.Reason)
	}
}

// logUnsent names each recorded receipt of a written batch no queue could hold.
func (e *Engine) logUnsent(tm paths.TeamID, unsent []state.Outgoing) {
	for _, o := range unsent {
		e.logf("team %s: recorded %s, its receipt withheld (one batch owed more receipts than the receipt queue holds)", tm, o.Of)
	}
}

// heldBackWritten is b's HeldBack less the items a full agent share dropped for rate: the
// `held back:` line promises its items' delivery later.
func heldBackWritten(b team.Batch, overflowed []string) map[string]int64 {
	if len(overflowed) == 0 {
		return b.HeldBack
	}
	out := maps.Clone(b.HeldBack)
	for _, it := range b.Items {
		if it.HeldBack && slices.Contains(overflowed, it.Pending.ID) {
			if out[it.Pending.From]--; out[it.Pending.From] <= 0 {
				delete(out, it.Pending.From)
			}
		}
	}
	return out
}

// keepUncounted is a written batch's uncounted own posts kept for their hook line (QX3), as the
// store's count was raised; a demotion's write forgets them with the count.
func (h *held) keepUncounted(b team.Batch) {
	switch {
	case b.DropQuestions:
		h.uncounted = nil
	case b.Questions != nil:
		h.uncounted = append(h.uncounted, b.QuestionsUncounted...)
	}
}

// apply is b in a copy of its store (Plan 00267 C2, C4).
func apply(s *state.Store, b team.Batch, now int64) (applied, error) {
	added := map[string]proto.Verdict{}
	var overflowed []string
	if !b.Page {
		s.Sync.NextBatch, s.Sync.RestoreEpoch, s.Sync.Fresh = b.NextBatch, b.RestoreEpoch, b.Fresh
	}
	for room, f := range b.Floors {
		s.Sync.SetFloor(room, f)
	}
	// A batch meeting an empty queue that still overfills it owes more bounces than the queue
	// can ever hold: refusing it would refuse it again on every fetch. The judged drops go first,
	// so an `expired` ping keeps its bounce before a rate overflow does.
	dw := &dropWriter{s: s, spill: len(s.Outgoing) == 0}
	if err := owed(s, b, dw, now); err != nil {
		return applied{}, fmt.Errorf("engine: team %s: %w", b.Team, err)
	}
	known := map[string]bool{}
	for _, p := range s.Pending {
		known[p.ID] = true
	}
	for _, l := range s.Ledger {
		known[l.ID] = true
	}
	for _, it := range b.Items {
		if known[it.Pending.ID] {
			continue
		}
		p := it.Pending
		if verb := it.Verdict.Content.Ping.Verb; p.Item == records.KindPing && verb != "" {
			p.Verb = &verb // n3d-D30: a ping's verb from its verdict
		}
		err := s.AddPending(p)
		switch {
		case err == nil:
			added[it.Pending.ID] = it.Verdict
		case errors.Is(err, state.ErrFull) && it.Overflow != nil:
			if err := dw.overflow(*it.Overflow); err != nil {
				return applied{}, fmt.Errorf("engine: team %s: %w", b.Team, err)
			}
			overflowed = append(overflowed, it.Pending.ID)
		default:
			return applied{}, fmt.Errorf("engine: team %s: %w", b.Team, err)
		}
		known[it.Pending.ID] = true
	}
	if err := redact(s, b, dw, now); err != nil {
		return applied{}, fmt.Errorf("engine: team %s: %w", b.Team, err)
	}
	ownedFloors(s)
	return applied{added: added, overflowed: overflowed, withheld: dw.withheld, unsent: dw.unsent}, nil
}

// owed is b's drops in the ledger with their bounces, then the `recorded` receipt each answer b's
// judge recorded and did not show owes its sender (Plan 00267 row 37), all queued.
func owed(s *state.Store, b team.Batch, dw *dropWriter, now int64) error {
	for _, d := range b.Drops {
		if err := dw.add(d, b.Bounces); err != nil {
			return err
		}
	}
	for _, a := range b.Answered {
		if !a.Recorded {
			continue
		}
		if o, owed := s.Recorded(a.ID, a.From, now); owed {
			if err := dw.receipt(o); err != nil {
				return err
			}
		}
	}
	return nil
}

// redact takes the items b's admin redactions name out of pending, each a loss its sender is
// bounced for, `redacted` (Plan 00267 C2). An item the session may have read already (awaiting
// proof, in a delivery watched as missed, or handed to a recv) is settled by its proof, late
// find or ack, not by a redaction.
func redact(s *state.Store, b team.Batch, dw *dropWriter, now int64) error {
	awaiting := awaitingIDs(s)
	for _, m := range s.Missed {
		for _, id := range m.IDs {
			awaiting[id] = true
		}
	}
	var gone []string
	for _, p := range s.Pending {
		if !slices.Contains(b.Redacts, p.ID) || awaiting[p.ID] || p.Handed != nil {
			continue
		}
		if d, bounces, lost := s.Lost(p, proto.ReasonRedacted, now); lost {
			if err := dw.add(d, bounces); err != nil {
				return err
			}
		}
		gone = append(gone, p.ID)
	}
	s.Pending = slices.DeleteFunc(s.Pending, func(p state.Pending) bool { return slices.Contains(gone, p.ID) })
	return nil
}

// applied is what a batch's apply did beyond the store: the items added, with their verdicts,
// the agent items a full agent share dropped for rate, the drops whose bounce was withheld, and
// the recorded receipts withheld.
type applied struct {
	added      map[string]proto.Verdict
	overflowed []string
	withheld   []state.Drop
	unsent     []state.Outgoing
}

// dropWriter puts a batch's drops in the ledger and queues their bounces (C2, C6 of Plan
// 00267). With spill (the batch met an empty queue, so no drain could make room), a drop whose
// bounce finds the queue full is kept owing none, and withheld, rather than refusing the batch
// on every fetch.
type dropWriter struct {
	s        *state.Store
	spill    bool
	withheld []state.Drop
	unsent   []state.Outgoing
}

// receipt queues o, a receipt the batch owes beside its drops (a recorded answer's), outside the
// room kept for proofs and acks; with spill, one the queue cannot hold is withheld instead.
func (w *dropWriter) receipt(o state.Outgoing) error {
	if w.spill && !w.s.OutgoingRoom(1) {
		w.unsent = append(w.unsent, o)
		return nil
	}
	return w.s.AddBounce(o)
}

// overflow is an agent item's overflow in the ledger, its bounce queued when one is owed.
func (w *dropWriter) overflow(o team.Overflow) error {
	var bounces []state.Outgoing
	if o.Bounce != nil {
		bounces = append(bounces, *o.Bounce)
	}
	return w.add(o.Drop, bounces)
}

// add is d in the ledger and the bounces of it queued. A drop the ledger holds already was
// judged before, and its bounce queued then, so it adds nothing.
func (w *dropWriter) add(d state.Drop, bounces []state.Outgoing) error {
	s := w.s
	if slices.ContainsFunc(s.Drops, func(x state.Drop) bool { return x.ID == d.ID }) {
		return nil
	}
	if w.spill && d.Bounce == state.BounceOwed && !s.OutgoingRoom(1) {
		d.Bounce, bounces = state.BounceNone, nil
		w.withheld = append(w.withheld, d)
	}
	if err := s.AddDrop(d); err != nil {
		return err
	}
	for _, o := range bounces {
		if o.Of != d.ID {
			continue
		}
		if err := s.AddBounce(o); err != nil {
			return err
		}
	}
	return nil
}

// ownedFloors is B 2.3.2's floor rule: a room the store owes items in has its floor just below
// the oldest of them, so none is covered by its floor and each survives a restart (B44); a room it
// owes none in keeps the batch's high-water. B 2.3.2 counts `awaiting` too, whose entries carry
// ids only: whatever writes them must give them a sent time, or set the floor before moving
// items there. A TIMEOUT is not counted (fromServer).
func ownedFloors(s *state.Store) {
	for _, p := range s.Pending {
		if !fromServer(p) {
			continue
		}
		if floor, ok := s.Sync.Floor(p.Room); !ok || floor.Covers(p.SentMS, p.ID) {
			s.Sync.SetFloor(p.Room, state.Before(p.SentMS))
		}
	}
}

// raiseFloors is B 2.3.2's floor rule after items left pending outside a sync answer (an ack,
// a drop): each room they were in is raised to just below the oldest item it still owes, or,
// owing none, to the items that left (the newest millisecond, and those of them sent in it); a
// floor is never lowered here. It is main's floor, and whether that moved. A TIMEOUT is not
// counted (fromServer).
func raiseFloors(s *state.Store, left []state.Pending) (state.Floor, bool) {
	newest := map[string]state.Floor{}
	for _, p := range left {
		if fromServer(p) {
			newest[p.Room] = newest[p.Room].Raised(p.SentMS, p.ID)
		}
	}
	before, _ := s.Sync.Floor(proto.PurposeMain)
	for room, to := range newest {
		owes, oldest := false, int64(0)
		for _, p := range s.Pending {
			if p.Room == room && fromServer(p) && (!owes || p.SentMS < oldest) {
				owes, oldest = true, p.SentMS
			}
		}
		if owes {
			to = state.Before(oldest)
		}
		if floor, ok := s.Sync.Floor(room); !ok || floor.Below(to) {
			s.Sync.SetFloor(room, to)
		}
	}
	after, _ := s.Sync.Floor(proto.PurposeMain)
	return after, !after.Equal(before)
}

// fromServer is whether p is an event the server handed, which a floor must keep fetchable; a
// TIMEOUT is made by this member's clock and kept by the store alone, so a floor set by its time
// would refuse an outage's events, sent before it was made, when the server returns.
func fromServer(p state.Pending) bool {
	return p.Item != records.KindTimeout
}

// wake ends every wait's sleep and pokes the delivery loop; on the state goroutine.
func (e *Engine) wake() {
	for _, w := range e.waiters {
		close(w)
	}
	e.waiters = nil
	e.poke()
}

// ResetPosition is SY6: the position dropped and the new restore epoch stored.
func (e *Engine) ResetPosition(ctx context.Context, t paths.TeamID, epoch int64) error {
	return e.change(ctx, t, func(_ *held, s *state.Store) (bool, error) {
		s.Sync.NextBatch = ""
		s.Sync.RestoreEpoch = epoch
		return true, nil
	})
}

// SetEnded records the store's run's end (EN1, EN3).
func (e *Engine) SetEnded(ctx context.Context, t paths.TeamID, end state.RunEnd) error {
	return e.change(ctx, t, func(_ *held, s *state.Store) (bool, error) {
		s.Run.Ended = &end
		return true, nil
	})
}

// BeginRun makes the store's run this link's, ended null; nothing when it already is.
func (e *Engine) BeginRun(ctx context.Context, t paths.TeamID) error {
	return e.change(ctx, t, func(_ *held, s *state.Store) (bool, error) {
		if s.Run.ID == e.cfg.Run && s.Run.Ended == nil {
			return false, nil
		}
		e.returnEarlierRun(s)
		s.Run = state.StoreRun{ID: e.cfg.Run, StartedMS: e.cfg.Clock.WallMS()}
		return true, nil
	})
}

// SetHealth is a team goroutine's state, for status, status.json and the keeper's report; a
// health out of a stop or down clears a send-side stop (SD3-8c). It re-arms the TIMEOUT timer too, so one that slept through a suspend is corrected by the first
// sync after it (n3d-D7), and wakes the delivery loop and the team's sender, which posts once
// the team is up.
func (e *Engine) SetHealth(t paths.TeamID, hl team.Health) {
	if err := e.do(context.Background(), func() {
		if h := e.teams[t]; h != nil && !h.removed {
			if !hl.Down && hl.Stopped == "" && (h.health.Down || h.health.Stopped != "") {
				h.sendStop = ""
			}
			h.health = hl
			h.noteContact()
			// A stop told is told again only once the team has run and stopped anew (n3e-D13).
			if hl.Stopped == "" {
				h.delivery.stopTold = ""
			}
			e.publish()
			e.poke()
			h.pokeSender()
		}
		e.arm()
	}); err != nil {
		e.logf("team %s: health not recorded: %v", t, err)
	}
}
