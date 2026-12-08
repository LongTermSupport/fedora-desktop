package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"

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
	before := receiptListsOf(h.store)
	h.store = &s
	h.tellReceipts(before)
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
// An agent item past pending's agent share is dropped `rate` (overflow), and its answer settles
// nothing; a HUMAN or TIMEOUT item past the whole list refuses the whole batch, loudly (B 2.3.2),
// so nothing is dropped and the batch is fetched again; an answer in a refused batch is not
// counted until it is (SY7 case 4).
func (e *Engine) Persist(ctx context.Context, b team.Batch) (state.Floor, error) {
	var (
		out   error
		floor state.Floor
	)
	if err := e.do(ctx, func() {
		defer e.arm()
		var (
			added   map[string]proto.Verdict
			notes   map[string][]answerNote
			unknown []string
			pruned  []string
			lines   []proto.Answered
			dropped questionsDrop
		)
		now := e.cfg.Clock.WallMS()
		absent := e.delivers() && !e.liveLocked()
		out = e.changeLocked(b.Team, func(_ *held, s *state.Store) (bool, error) {
			var err error
			var overflowed []string
			if added, overflowed, err = apply(s, b, now, absent); err != nil {
				return false, err
			}
			if dropped, err = applyQuestions(s, b, now); err != nil {
				return false, err
			}
			if dropped.relayed, err = queueRelays(s, b, now); err != nil {
				return false, err
			}
			floor, _ = s.Sync.Floor(proto.PurposeMain)
			// An answer whose item overflowed was bounced, never shown: it settles nothing.
			settling := withoutAnswers(b, overflowed)
			notes, unknown = applyOutbox(s, settling)
			lines = answeredLines(s, settling)
			pruned = pruneOutbox(s, now)
			return true, nil
		})
		if out != nil {
			out = e.afterRefusal(b, out, now, absent)
			return
		}
		// Memory follows the disk: only a written batch's content, counts and answers are kept.
		h := e.teams[b.Team]
		maps.Copy(h.content, added)
		seen := seenIDs(h.store)
		for _, id := range b.Redacts {
			if !seen[id] {
				delete(h.content, id)
			}
		}
		e.afterQuestions(h, b.Team, dropped)
		h.keepUncounted(b)
		h.counts = h.counts.Add(b.Counts)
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

// afterRefusal is what a refused write of b leaves (err, its refusal): the held(full) receipts a
// full pending list owes, the part a full receipt queue or drop ledger takes, and the error
// Persist answers, a team.PartWritten naming that part when one was written. On the state
// goroutine.
func (e *Engine) afterRefusal(b team.Batch, err error, now int64, absent bool) error {
	e.oweFull(b, err, now)
	if ids := e.writeFitting(b, err, now, absent); len(ids) > 0 {
		return &team.PartWritten{IDs: ids, Err: err}
	}
	return err
}

// oweFull is a batch the full pending list refused (refused, its write's error): it is fetched
// again, and meanwhile its items owe their senders held(full), in a write of their own (Plan
// 00267 C2); an item already pending or delivered owes nothing. On the state goroutine.
func (e *Engine) oweFull(b team.Batch, refused error, now int64) {
	var full *state.FullError
	if !errors.As(refused, &full) || full.List != "pending" {
		return
	}
	if err := e.changeLocked(b.Team, func(_ *held, s *state.Store) (bool, error) {
		n := len(s.Owed)
		for _, it := range b.Items {
			if slices.ContainsFunc(s.Pending, func(p state.Pending) bool { return p.ID == it.Pending.ID }) ||
				slices.ContainsFunc(s.Ledger, func(l state.Ledger) bool { return l.ID == it.Pending.ID }) {
				continue
			}
			if err := owe(s, it.Pending, proto.ReceiptHeld, proto.ReasonFull, now); err != nil {
				return false, err
			}
		}
		return len(s.Owed) != n, nil
	}); err != nil {
		e.logf("team %s: the held(full) receipts of a refused batch were not written; its next fetch owes them: %v", b.Team, err)
	}
}

// writeFitting is the part of b that fits, when a full receipt queue or drop ledger refused it
// (refused, its write's error): its items and bounces, in send order, up to the longest run the
// lists take, written as a page (no position, floors, counts or answers). The batch is still
// fetched again, and that fetch finds this part done, so it advances by the room the queue's
// posts have made, where before it was refused whole every time (Plan 00267 finding #3). A part
// already written is skipped by the next write (an item pending, a drop ledgered), so nothing is
// owed twice. It is the ids of the part written, none when nothing was. On the state goroutine.
func (e *Engine) writeFitting(b team.Batch, refused error, now int64, absent bool) []string {
	var full *state.FullError
	if !errors.As(refused, &full) || (full.List != "owed" && full.List != "dropped") {
		return nil
	}
	es := entriesOf(b)
	var (
		added map[string]proto.Verdict
		n     int
	)
	err := e.changeLocked(b.Team, func(_ *held, s *state.Store) (bool, error) {
		var err error
		if n, err = fitting(*s, b, es, now, absent); err != nil || n == 0 {
			return false, err
		}
		added, _, err = apply(s, partOf(b, es, n), now, absent)
		return err == nil, err
	})
	switch {
	case err != nil:
		e.logf("team %s: the part of a refused batch that fits was not written; its next fetch tries again: %v", b.Team, err)
	case n > 0:
		maps.Copy(e.teams[b.Team].content, added)
		e.logf("team %s: a batch owing more than its %s list holds: %d of its %d items and drops written, the rest once there is room", b.Team, full.List, n, len(es))
		e.wake()
		return takenIDs(e.teams[b.Team].store, b, es[:n])
	}
	return nil
}

// takenIDs are the ids of b's entries es that s now holds pending or delivered, in their order:
// what the batch's next fetch sees as taken (view), so the slots their judging took are kept. A
// bounce or an overflowed item is judged again on that fetch, and takes its slot there.
func takenIDs(s *state.Store, b team.Batch, es []entry) []string {
	var ids []string
	for _, x := range es {
		if !x.item {
			continue
		}
		id := b.Items[x.i].Pending.ID
		if slices.ContainsFunc(s.Pending, func(p state.Pending) bool { return p.ID == id }) ||
			slices.ContainsFunc(s.Ledger, func(l state.Ledger) bool { return l.ID == id }) {
			ids = append(ids, id)
		}
	}
	return ids
}

// entry is one of a batch's items (item) or bounces, by its index there and its send time.
type entry struct {
	item bool
	i    int
	sent int64
}

// entriesOf are b's items and bounces in send order.
func entriesOf(b team.Batch) []entry {
	es := make([]entry, 0, len(b.Items)+len(b.Bounces))
	for i, it := range b.Items {
		es = append(es, entry{item: true, i: i, sent: it.Pending.SentMS})
	}
	for i, x := range b.Bounces {
		es = append(es, entry{i: i, sent: x.SentMS})
	}
	slices.SortStableFunc(es, func(a, c entry) int { return cmp.Compare(a.sent, c.sent) })
	return es
}

// partOf is the page of b's first n entries es.
func partOf(b team.Batch, es []entry, n int) team.Batch {
	p := team.Batch{Team: b.Team, Page: true}
	for _, x := range es[:n] {
		if x.item {
			p.Items = append(p.Items, b.Items[x.i])
		} else {
			p.Bounces = append(p.Bounces, b.Bounces[x.i])
		}
	}
	return p
}

// fitting is how many of b's first entries es a write to s at now takes: the most whose page
// applies to a copy of s. More entries only add list entries, so the answer is found by halving.
func fitting(s state.Store, b team.Batch, es []entry, now int64, absent bool) (int, error) {
	var cloneErr error
	n := sort.Search(len(es), func(k int) bool {
		c, err := clone(s)
		if err != nil {
			cloneErr = err
			return true
		}
		_, _, err = apply(&c, partOf(b, es, k+1), now, absent)
		return err != nil
	})
	return n, cloneErr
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

// apply is b in a copy of its store at now, its bounces and receipts too (Plan 00267 C2): an
// item added held owes its sender held with the reason, or held(absent) when absent (a socket
// session not taking deliveries); a redacted item is bounced; a recorded answer owes recorded.
// It is the items added, with their verdicts, and those pending's full share bounced.
func apply(s *state.Store, b team.Batch, now int64, absent bool) (map[string]proto.Verdict, []string, error) {
	if !b.Page {
		s.Sync.NextBatch, s.Sync.RestoreEpoch, s.Sync.Fresh = b.NextBatch, b.RestoreEpoch, b.Fresh
	}
	for room, f := range b.Floors {
		s.Sync.SetFloor(room, f)
	}
	added, overflowed, err := addItems(s, b, now, absent)
	if err != nil {
		return nil, nil, err
	}
	if err := applyRedacts(s, b, now); err != nil {
		return nil, nil, err
	}
	if err := oweRecorded(s, b, now); err != nil {
		return nil, nil, fmt.Errorf("engine: team %s: %w", b.Team, err)
	}
	ownedFloors(s)
	return added, overflowed, applyBounces(s, b, now)
}

// overflow is item p, refused by pending's full agent share, dropped `rate` at now: bounced to
// its sender when it is owed a receipt (receiptTo), else, as an admin notice is, listed in the
// drop ledger alone, where `dropped --redeliver` reaches it. A full ledger or queue refuses.
func overflow(s *state.Store, p state.Pending, now int64) error {
	x := team.Bounce{ID: p.ID, Room: p.Room, From: p.From, SentMS: p.SentMS, Reason: proto.ReasonRate}
	if _, owed := receiptTo(s, p, proto.ReceiptBounced); owed {
		return bounce(s, x, now)
	}
	s.PruneDropped(now - state.DroppedKeepMS)
	_, err := s.AddDropped(state.Dropped{ID: x.ID, Room: x.Room, From: x.From, SentMS: x.SentMS, AtMS: now, Reason: x.Reason})
	return err
}

// withoutAnswers is b with no answer whose event is one of ids.
func withoutAnswers(b team.Batch, ids []string) team.Batch {
	if len(ids) == 0 {
		return b
	}
	b.Answered = slices.DeleteFunc(slices.Clone(b.Answered), func(a team.Answer) bool { return slices.Contains(ids, a.ID) })
	return b
}

// addItems is b's new items in s at now, each owing its held receipt (oweHeld); it is the items
// added, with their verdicts, and the ids of those bounced past pending's full share.
func addItems(s *state.Store, b team.Batch, now int64, absent bool) (map[string]proto.Verdict, []string, error) {
	added := map[string]proto.Verdict{}
	var overflowed []string
	known := map[string]bool{}
	for _, p := range s.Pending {
		known[p.ID] = true
	}
	for _, l := range s.Ledger {
		known[l.ID] = true
	}
	// A dropped event's sender was told bounced: fetched again (a refused batch's part already
	// written, a re-read), it is not delivered too. `dropped --redeliver` takes it off the ledger.
	for _, d := range s.Dropped {
		known[d.ID] = true
	}
	for _, it := range b.Items {
		if known[it.Pending.ID] {
			continue
		}
		p := it.Pending
		if verb := it.Verdict.Content.Ping.Verb; p.Item == records.KindPing && verb != "" {
			p.Verb = &verb // n3d-D30: a ping's verb from its verdict
		}
		known[it.Pending.ID] = true
		err := s.AddPending(p)
		switch {
		case err == nil && p.ForgeUntil != 0:
			// An unproven ping keeps no verdict, so it is re-fetched and checked again before it
			// is shown (Plan 00267 Task 3.2).
			err = oweHeld(s, p, it.Held, now, absent)
		case err == nil:
			added[it.Pending.ID] = it.Verdict
			err = oweHeld(s, p, it.Held, now, absent)
		case !state.Reserved(p.Item) && errors.Is(err, state.ErrFull):
			// An item past pending's agent share, held or not, bounces rate (Plan 00267 C4's
			// bound), so a full share never stalls the sync on it.
			overflowed = append(overflowed, p.ID)
			err = overflow(s, p, now)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("engine: team %s: %w", b.Team, err)
		}
	}
	return added, overflowed, nil
}

// applyRedacts removes b's redacted items from s, each bounced `redacted` to its sender at now.
// An item the session may have seen (seenIDs) is left: its proof or ack, not a redaction,
// settles it.
func applyRedacts(s *state.Store, b team.Batch, now int64) error {
	seen := seenIDs(s)
	var redacted []state.Pending
	s.Pending = slices.DeleteFunc(s.Pending, func(p state.Pending) bool {
		gone := slices.Contains(b.Redacts, p.ID) && !seen[p.ID]
		if gone {
			redacted = append(redacted, p)
		}
		return gone
	})
	if err := bounceItems(s, redacted, proto.ReasonRedacted, now); err != nil {
		return fmt.Errorf("engine: team %s: %w", b.Team, err)
	}
	return nil
}

// oweHeld is the held receipt an item just added owes: with its held reason, else held(absent)
// while the session is absent; none for an item neither holds.
func oweHeld(s *state.Store, p state.Pending, why string, now int64, absent bool) error {
	switch {
	case why != "":
		return owe(s, p, proto.ReceiptHeld, why, now)
	case absent:
		return owe(s, p, proto.ReceiptHeld, proto.ReasonAbsent, now)
	}
	return nil
}

// applyBounces is b's bounces in s at now (Plan 00267 C2, C6): each event once in the drop
// ledger, past its keep pruned first, and a bounced receipt owed to its sender when it is new
// there; a full list refuses the batch, never drops an entry.
func applyBounces(s *state.Store, b team.Batch, now int64) error {
	if len(b.Bounces) == 0 {
		return nil
	}
	for _, x := range b.Bounces {
		if err := bounce(s, x, now); err != nil {
			return fmt.Errorf("engine: team %s: %w", b.Team, err)
		}
	}
	return nil
}

// bounce is x in s at now: listed once in the drop ledger, past its keep pruned first, and a
// bounced receipt owed to its sender when it is new there; a full list refuses. A refused
// receipt takes the new entry out again, so a store written after the refusal (a re-judge's
// copy) does not list a drop whose bounce was never owed, which a retry would then skip.
func bounce(s *state.Store, x team.Bounce, now int64) error {
	s.PruneDropped(now - state.DroppedKeepMS)
	added, err := s.AddDropped(state.Dropped{ID: x.ID, Room: x.Room, From: x.From, SentMS: x.SentMS, AtMS: now, Reason: x.Reason})
	if err != nil || !added {
		return err
	}
	if err := oweTo(s, x.ID, x.From, proto.ReceiptBounced, x.Reason, now); err != nil {
		s.Dropped = slices.DeleteFunc(s.Dropped, func(d state.Dropped) bool { return d.ID == x.ID })
		return err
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
		e.logf("team %s: health could not be recorded: %v", t, err)
	}
}
