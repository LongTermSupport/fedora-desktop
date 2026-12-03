package engine

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// LN4's caps: a recv or wait hands out at most 8 items and 12 KiB of record lines (each line's
// bytes and its newline), then a more record; the first item always goes, whatever its size,
// so an item over the cap is never stuck.
const (
	maxEntries = 8
	maxBytes   = 12 << 10
)

// maxRefetch bounds the restored items one turn re-fetches: a recv hands out no more than
// maxEntries, and a delivery's restored items past it stay pending, counted on its pending
// line, and are fetched on its next turn. A delivery has no count of entries (Plan 00267 Task
// 7.6); this bounds the homeserver calls one turn makes, not what a delivery holds.
const maxRefetch = maxEntries

// refetchWait bounds a restored item's re-fetch: a team whose homeserver does not answer in
// time keeps its items pending for the next recv, and every other team's items go now.
const refetchWait = 2 * time.Second

// waitRetry is how soon a wait looks again when every pending item it found could not be
// rendered yet (a restored item whose team did not answer its re-fetch).
const waitRetry = time.Second

// candidate is one pending item a recv may hand out.
type candidate struct {
	team  paths.TeamID
	id    string
	room  string
	sent  int64
	fetch bool
}

// plan is a recv's first, local look: the items not handed, oldest first, and the teams they
// are of.
type plan struct {
	cands []candidate
	teams map[paths.TeamID]team.Team
}

type fetched struct {
	v   proto.Verdict
	err error
}

type key struct {
	team paths.TeamID
	id   string
}

// handout is what a recv's hand-out gave: the records, in order, and what is still pending.
type handout struct {
	recs      []records.Record
	remaining int64
}

// eligible is whether h's items can be handed out: held, not removed, with a store.
func eligible(h *held, only *paths.TeamID) bool {
	return !h.removed && !h.refused && h.store != nil && (only == nil || *only == h.id)
}

func (e *Engine) plan(only *paths.TeamID) plan {
	p := plan{teams: map[paths.TeamID]team.Team{}}
	wall := e.cfg.Clock.WallMS()
	for _, id := range e.order() {
		h := e.teams[id]
		if !eligible(h, only) {
			continue
		}
		p.teams[id] = h.team
		for _, it := range h.store.Pending {
			// No item is handed before its slot (NotBefore), as no delivery is (C3, C4): an
			// item held by the receive rate or the budget, an unproven ping waiting for its
			// next forge check (a recv must not spend a check per call, Task 3.2a), and an item
			// kept to its retry (a refused bounce or receipt).
			_, known := h.content[it.ID]
			if it.Handed != nil || it.NotBefore > wall {
				continue
			}
			p.cands = append(p.cands, candidate{team: id, id: it.ID, room: it.Room, sent: it.SentMS, fetch: needsContent(it) && !known})
		}
	}
	slices.SortStableFunc(p.cands, func(a, b candidate) int { return cmp.Compare(a.sent, b.sent) })
	return p
}

// refetch re-fetches the restored items among the first maxRefetch candidates (B 2.7.3
// "Content"), each team on its own goroutine, its items in order until one fails transiently
// (an item that is gone is dropped by rejudgeAll and holds none after it); bounded by
// refetchWait, so one team that does not answer holds no other team's items.
func (e *Engine) refetch(ctx context.Context, p plan) map[key]fetched {
	byTeam := map[paths.TeamID][]candidate{}
	for _, c := range p.cands[:min(len(p.cands), maxRefetch)] {
		if c.fetch && p.teams[c.team] != nil {
			byTeam[c.team] = append(byTeam[c.team], c)
		}
	}
	out := map[key]fetched{}
	if len(byTeam) == 0 {
		return out
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := e.cfg.Clock.AfterFunc(refetchWait, cancel)
	defer stop()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for id, cands := range byTeam {
		tm := p.teams[id]
		wg.Go(func() {
			for _, c := range cands {
				v, err := tm.Refetch(ctx, c.room, c.id)
				mu.Lock()
				out[key{id, c.id}] = fetched{v: v, err: err}
				mu.Unlock()
				if err != nil && !errors.Is(err, team.ErrItemGone) {
					e.logf("team %s: restored item %s not re-fetched: %v", id, c.id, err)
					return
				}
			}
		})
	}
	wg.Wait()
	return out
}

// teamKits are each team's members' kits as last seen (C7), read off the state goroutine.
func teamKits(teams map[paths.TeamID]team.Team) map[paths.TeamID]map[string]int64 {
	out := map[paths.TeamID]map[string]int64{}
	for id, tm := range teams {
		if tm != nil {
			out[id] = tm.Kits()
		}
	}
	return out
}

// rosters are the teams' rosters, read off the state goroutine.
func rosters(teams map[paths.TeamID]team.Team) map[paths.TeamID]namer {
	out := map[paths.TeamID]namer{}
	for id, tm := range teams {
		n := namer{server: paths.ServerName(id)}
		if tm != nil {
			n.roster, n.verified = tm.Notices().Roster()
		}
		out[id] = n
	}
	return out
}

// handOut is the recv's hand-out, on the state goroutine: re-fetched items judged again (one
// that no longer passes, or is not newer than its room's floor, is dropped, B44), then the
// items chosen within the caps marked handed by ack, one write per store, before any record is
// sent.
func (e *Engine) handOut(p plan, got map[key]fetched, names map[paths.TeamID]namer, kits map[paths.TeamID]map[string]int64, ack string) handout {
	c := copies{e: e, stores: map[paths.TeamID]*state.Store{}, raised: map[paths.TeamID]state.Floor{}}
	e.rejudgeAll(got, &c)
	chosen, recs, total := e.choose(p, names, ack, &c)
	rows, receipts := e.chooseRows(chosen, kits, total)
	failed := e.commitCopies(&c)
	for id, floor := range c.raised {
		if !failed[id] {
			e.floorRaised(id, floor)
		}
	}
	out := handout{}
	for i, k := range chosen {
		if !failed[k.team] {
			out.recs = append(out.recs, recs[i])
		}
	}
	for _, r := range receipts {
		if !failed[r.Team] {
			out.recs = append(out.recs, r)
		}
	}
	for id := range failed {
		delete(rows, id)
	}
	if len(rows) > 0 {
		e.recvRows[ack] = rows
	}
	for id := range p.teams {
		if h := e.teams[id]; h != nil && eligible(h, nil) {
			out.remaining += unhanded(h.store)
		}
	}
	e.publish()
	return out
}

// copies are a hand-out's store copies, one per team touched, written together at its end;
// raised is each copy's main floor where a drop raised it, and settled each copy's answers
// recorded at a re-judge, for memory once the copy is written.
type copies struct {
	e       *Engine
	stores  map[paths.TeamID]*state.Store
	raised  map[paths.TeamID]state.Floor
	settled map[paths.TeamID]settledAnswers
}

// settledAnswers are the answer notes and answered: lines a copy's recorded answers owe memory.
type settledAnswers struct {
	notes map[string][]answerNote
	lines []proto.Answered
}

// commitCopies writes c's copies (commit), then gives memory the answers each written copy
// settled; it is the teams whose write failed.
func (e *Engine) commitCopies(c *copies) map[paths.TeamID]bool {
	failed := e.commit(c.stores)
	for id, a := range c.settled {
		if h := e.teams[id]; h != nil && !failed[id] {
			h.note(a.notes, nil)
			h.delivery.hold(team.Batch{Team: id}, a.lines)
		}
	}
	return failed
}

// settle keeps the answer notes and lines a recorded answer settled in team id's copy.
func (c *copies) settle(id paths.TeamID, notes map[string][]answerNote, lines []proto.Answered) {
	if c.settled == nil {
		c.settled = map[paths.TeamID]settledAnswers{}
	}
	a := c.settled[id]
	if a.notes == nil {
		a.notes = map[string][]answerNote{}
	}
	for ping, ns := range notes {
		a.notes[ping] = append(a.notes[ping], ns...)
	}
	a.lines = append(a.lines, lines...)
	c.settled[id] = a
}

func (c *copies) of(h *held) *state.Store {
	if s, ok := c.stores[h.id]; ok {
		return s
	}
	s, err := clone(*h.store)
	if err != nil {
		c.e.logf("team %s: %v", h.id, err)
		return nil
	}
	c.stores[h.id] = &s
	return &s
}

// rejudgeAll keeps each re-fetched item's verdict in memory, or drops the item from its copy:
// one that no longer passes, and one the server will never serve again (team.ErrItemGone).
func (e *Engine) rejudgeAll(got map[key]fetched, c *copies) {
	for k, f := range got {
		h := e.teams[k.team]
		gone := errors.Is(f.err, team.ErrItemGone)
		if (f.err != nil && !gone) || h == nil || !eligible(h, nil) {
			continue
		}
		if !gone && e.forgeHeld(h, k.id, f.v, c) {
			continue
		}
		if !gone && f.v.Outcome == proto.Record {
			e.settleRecorded(h, k.id, f.v, c)
			continue
		}
		var why, reason string
		if gone {
			why, reason = "it can no longer be fetched ("+f.err.Error()+")", proto.ReasonGone
		} else {
			why, reason = e.rejudge(h, k.id, f.v)
		}
		if why == "" {
			h.content[k.id] = f.v
			continue
		}
		dropped, err := c.drop(h, k.id, reason)
		switch {
		case err != nil:
			e.logf("team %s: restored item %s is kept: it no longer passes (%s), and its bounce was refused: %v", h.id, k.id, reason, err)
		case dropped:
			e.logf("team %s: restored item %s dropped: %s", h.id, k.id, why)
		}
	}
}

// drop takes the item id out of h's copy, its floor raised as B 2.3.2 says, bounced first with
// reason (Plan 00267 C2): listed in the drop ledger and a bounced receipt owed its sender, none
// for "" (no loss). False when the copy cannot be made or holds no such item; the store's
// refusal of the bounce is the error, and the item stays pending for the next re-fetch, so it is
// never lost unbounced.
func (c *copies) drop(h *held, id, reason string) (bool, error) {
	s := c.of(h)
	if s == nil {
		return false, nil
	}
	i := slices.IndexFunc(s.Pending, func(it state.Pending) bool { return it.ID == id })
	if i < 0 {
		return false, nil
	}
	left := s.Pending[i]
	if reason != "" {
		if err := bounceItem(s, left, reason, c.e.cfg.Clock.WallMS()); err != nil {
			return false, err
		}
	}
	s.Pending = slices.Delete(s.Pending, i, i+1)
	if floor, moved := raiseFloors(s, []state.Pending{left}); moved {
		c.raised[h.id] = floor
	}
	return true, nil
}

// choose marks the candidates within the caps handed by ack, in their copies, and is their
// keys and records in order, and the bytes the records take.
func (e *Engine) choose(p plan, names map[paths.TeamID]namer, ack string, c *copies) ([]key, []records.Record, int) {
	var (
		chosen []key
		recs   []records.Record
		total  int
	)
	for _, cand := range p.cands {
		if len(chosen) == maxEntries {
			break
		}
		s, i, r, ok := e.render(cand, names, c)
		if !ok {
			continue
		}
		line, err := records.Encode(r)
		if err != nil {
			e.logf("team %s: item %s could not be encoded as a record: %v", cand.team, cand.id, err)
			continue
		}
		if len(chosen) > 0 && total+len(line)+1 > maxBytes {
			break
		}
		total += len(line) + 1
		handed := ack
		s.Pending[i].Handed = &handed
		chosen = append(chosen, key{cand.team, cand.id})
		recs = append(recs, r)
	}
	return chosen, recs, total
}

// chooseRows are the unfetched receipt rows (Plan 00267 Task 7.2) of each team an item was
// chosen from, in team order, as receipt records within the bytes total leaves of the cap: a
// receipt never makes a recv of its own, and rides after the items. It is the rows' keys by
// team, for the ack to mark fetched, and their records.
func (e *Engine) chooseRows(chosen []key, kits map[paths.TeamID]map[string]int64, total int) (map[paths.TeamID][]state.SentKey, []records.Receipt) {
	rows := map[paths.TeamID][]state.SentKey{}
	var recs []records.Receipt
	var teams []paths.TeamID
	for _, k := range chosen {
		if !slices.Contains(teams, k.team) {
			teams = append(teams, k.team)
		}
	}
	slices.SortFunc(teams, compareTeams)
	for _, id := range teams {
		h := e.teams[id]
		if h == nil || !eligible(h, nil) {
			continue
		}
		for _, row := range h.store.Unfetched() {
			rec, ok := receiptRecords(id, []state.Sent{row}, kits[id])[0].(records.Receipt)
			line, err := records.Encode(rec)
			if !ok || err != nil {
				e.logf("team %s: receipt row %s could not be encoded as a record: %v", id, row.ID, err)
				continue
			}
			if total+len(line)+1 > maxBytes {
				return rows, recs
			}
			total += len(line) + 1
			rows[id] = append(rows[id], state.KeyOf(row))
			recs = append(recs, rec)
		}
	}
	return rows, recs
}

// render is a candidate's record, its copy and its index there; false when it can no longer
// go (its team gone, the item settled or dropped, or its content not in memory).
func (e *Engine) render(cand candidate, names map[paths.TeamID]namer, c *copies) (*state.Store, int, records.Record, bool) {
	h := e.teams[cand.team]
	if h == nil || !eligible(h, nil) {
		return nil, 0, nil, false
	}
	s := c.of(h)
	if s == nil {
		return nil, 0, nil, false
	}
	i := slices.IndexFunc(s.Pending, func(it state.Pending) bool { return it.ID == cand.id && it.Handed == nil })
	if i < 0 {
		return nil, 0, nil, false
	}
	v, known := h.content[cand.id]
	if needsContent(s.Pending[i]) && !known {
		return nil, 0, nil, false
	}
	return s, i, itemRecord(cand.team, s.Pending[i], v, itemQuestion(h, s.Pending[i], v), names[cand.team], s.Outbox.Pings), true
}

// commit writes each copy, keeping it in memory only once written; it is the teams whose write
// failed, whose items stay pending.
func (e *Engine) commit(stores map[paths.TeamID]*state.Store) map[paths.TeamID]bool {
	failed := map[paths.TeamID]bool{}
	for i, id := range slices.SortedFunc(maps.Keys(stores), compareTeams) {
		if i > 0 {
			e.hit(pointBetweenStoreWrite)
		}
		s, h := stores[id], e.teams[id]
		if err := h.writer.Write(*s); err != nil {
			e.logf("team %s: the hand-out was not persisted, its items stay pending: %v", id, err)
			failed[id] = true
			continue
		}
		before := receiptListsOf(h.store)
		h.store = s
		h.tellReceipts(before)
	}
	return failed
}

func unhanded(s *state.Store) int64 {
	n := int64(0)
	for _, it := range s.Pending {
		if it.Handed == nil {
			n++
		}
	}
	return n
}

// rejudge is why a re-fetched item no longer passes, "" when it passes, and the reason its
// sender is bounced: its verdict's, when that is a bounce reason; none for its room's floor,
// which covers an event already judged (B44), no loss.
func (e *Engine) rejudge(h *held, id string, v proto.Verdict) (string, string) {
	if v.Outcome != proto.Deliver {
		reason := ""
		if slices.Contains(proto.BounceReasons, v.Reason) {
			reason = v.Reason
		}
		return "it no longer passes: " + v.Reason, reason
	}
	i := slices.IndexFunc(h.store.Pending, func(it state.Pending) bool { return it.ID == id })
	if i < 0 {
		return "", ""
	}
	if floor, ok := h.store.Sync.Floor(h.store.Pending[i].Room); ok && floor.Covers(v.Event.OriginTs, id) {
		return "it is not newer than its room's floor", ""
	}
	return "", ""
}

// settleRecorded is a re-judged item recorded, not shown (an ack, or an answer stale at its
// re-check), settled in its copy as a sync settles it (Plan 00267 C2): its sender owed
// recorded, its answer applied to the outbox, and the item out of pending. A refused receipt
// keeps the item to ForgeRetryEveryMs on, for its next re-fetch, so it is never lost.
func (e *Engine) settleRecorded(h *held, id string, v proto.Verdict, c *copies) {
	s := c.of(h)
	if s == nil {
		return
	}
	i := slices.IndexFunc(s.Pending, func(it state.Pending) bool { return it.ID == id })
	if i < 0 {
		return
	}
	wall := e.cfg.Clock.WallMS()
	if err := owe(s, s.Pending[i], proto.ReceiptRecorded, "", wall); err != nil {
		s.Pending[i].NotBefore = wall + proto.ForgeRetryEveryMs
		e.logf("team %s: item %s is kept to its retry: it is now recorded, and its receipt was refused: %v", h.id, id, err)
		return
	}
	if v.Answer != nil {
		b := team.Batch{Team: h.id, Answered: []team.Answer{{
			Ping: v.Answer.Ping, From: v.Event.Sender, Verb: v.Answer.Verb, ID: v.Event.ID, OriginMS: v.Event.OriginTs,
		}}}
		notes, unknown := applyOutbox(s, b)
		for _, ping := range unknown {
			e.logf("team %s: an answer to %s, which is not in the outbox, is ignored", h.id, ping)
		}
		c.settle(h.id, notes, answeredLines(s, b))
	}
	if _, err := c.drop(h, id, ""); err != nil {
		e.logf("team %s: restored item %s is kept: it is now recorded, and it could not leave pending: %v", h.id, id, err)
		return
	}
	e.logf("team %s: item %s recorded, not shown: an answer to an own ping", h.id, id)
}

// forgeHeld is a re-judged item whose forge check failed (Plan 00267 Task 3.2), in its copy: a
// transient failure before its deadline (Pending.ForgeUntil, set now for an item never checked
// before) is kept, unproven, until its next check; at the deadline, or on a provenance answer,
// it is dropped into the drop ledger and bounced to its sender. False for any other verdict.
// An item whose bounce the store refuses is kept, so it is never lost.
func (e *Engine) forgeHeld(h *held, id string, v proto.Verdict, c *copies) bool {
	if v.Outcome != proto.Drop || !proto.ForgeTransient(v.Reason) && v.Reason != proto.ReasonProvenance {
		return false
	}
	s := c.of(h)
	if s == nil {
		return true
	}
	i := slices.IndexFunc(s.Pending, func(it state.Pending) bool { return it.ID == id })
	if i < 0 {
		return true
	}
	wall := e.cfg.Clock.WallMS()
	p := &s.Pending[i]
	until := p.ForgeUntil
	if until == 0 {
		until = wall + proto.ForgeRetryLimitMs
	}
	if proto.ForgeTransient(v.Reason) && wall < until {
		p.ForgeUntil, p.NotBefore = until, wall+proto.ForgeRetryEveryMs
		// Its held receipt, owed once per reason; a refused one is owed again at the next check.
		if err := owe(s, *p, proto.ReceiptHeld, v.Reason, wall); err != nil {
			e.logf("team %s: item %s: its held receipt was refused, the next check owes it: %v", h.id, id, err)
		}
		e.logf("team %s: item %s: its forge check gave %s; it is checked again until %s",
			h.id, id, v.Reason, time.UnixMilli(until).UTC().Format(time.RFC3339))
		return true
	}
	if _, err := c.drop(h, id, v.Reason); err != nil {
		// Kept to its next check, so a refused bounce spends one forge check per interval.
		p.NotBefore = wall + proto.ForgeRetryEveryMs
		e.logf("team %s: item %s is kept: its forge check gave %s, and its bounce was refused: %v", h.id, id, v.Reason, err)
		return true
	}
	e.logf("team %s: item %s dropped and bounced: its forge check gave %s", h.id, id, v.Reason)
	return true
}

// recv is LN4's recv: items handed and persisted, then their records, then more when items are
// still pending; the answer's ack is what Ack delivers them by.
func (e *Engine) recv(ctx context.Context, only *paths.TeamID, out RecordWriter) wire.Done {
	ack, err := wire.NewAck()
	if err != nil {
		return internal(err)
	}
	var p plan
	if err := e.do(ctx, func() { p = e.plan(only) }); err != nil {
		return internal(err)
	}
	if len(p.cands) == 0 {
		return wire.Done{}
	}
	names, kits := rosters(p.teams), teamKits(p.teams)
	got := e.refetch(ctx, p)
	var h handout
	if err := e.do(ctx, func() { h = e.handOut(p, got, names, kits, ack.Ack) }); err != nil {
		return internal(err)
	}
	if len(h.recs) == 0 {
		return wire.Done{}
	}
	e.hit(pointAfterHandOut)
	if err := e.write(out, h); err != nil {
		return internal(errors.Join(err, e.Return(context.WithoutCancel(ctx), ack.Ack)))
	}
	return wire.Done{Ack: ack.Ack}
}

func (e *Engine) write(out RecordWriter, h handout) error {
	if err := writeAll(out, h.recs); err != nil {
		return err
	}
	if h.remaining > 0 {
		if err := out.Record(records.More{Pending: h.remaining}); err != nil {
			return err
		}
	}
	return out.Flush()
}

// wait is LN4's wait: it sleeps until something is pending, then acts as recv; at its
// deadline with nothing handed it ends with no records, exit 4 timed-out (n3c-D7).
func (e *Engine) wait(ctx context.Context, only *paths.TeamID, out RecordWriter) wire.Done {
	defer e.runningWait()()
	for {
		var (
			woken   chan struct{}
			pending bool
		)
		if err := e.do(ctx, func() {
			pending = e.hasPending(only)
			woken = make(chan struct{})
			e.waiters = append(e.waiters, woken)
		}); err != nil {
			return done(ctx, err)
		}
		retry, release := (<-chan time.Time)(nil), func() bool { return false }
		if pending {
			if d := e.recv(ctx, only, out); d.Ack != "" || d.Exit != 0 {
				return d
			}
			retry, release = e.cfg.Clock.Hold(waitRetry)
		}
		select {
		case <-woken:
		case <-retry:
		case <-ctx.Done():
			release()
			return waitTimedOut()
		}
		release()
	}
}

// done is a wait's answer to err: timed-out at its own deadline, else internal.
func done(ctx context.Context, err error) wire.Done {
	if ctx.Err() != nil {
		return waitTimedOut()
	}
	return internal(err)
}

const msgWaitTimedOut exits.Template = "nothing arrived before wait's deadline"

// waitTimedOut is wait's end at its deadline with nothing handed: exit 4, no records.
func waitTimedOut() wire.Done {
	return doneOf(exits.New(exits.CodeTimedOut, nil, msgWaitTimedOut))
}

func (e *Engine) hasPending(only *paths.TeamID) bool {
	for _, h := range e.teams {
		if !eligible(h, only) {
			continue
		}
		if slices.ContainsFunc(h.store.Pending, func(it state.Pending) bool { return it.Handed == nil }) {
			return true
		}
	}
	return false
}

// inbox lists every item owed, handed ones included, without bodies; it consumes nothing.
func (e *Engine) inbox(ctx context.Context, only *paths.TeamID, out RecordWriter) wire.Done {
	var p plan
	if err := e.do(ctx, func() { p = e.plan(only) }); err != nil {
		return internal(err)
	}
	names := rosters(p.teams)
	var recs []records.Record
	if err := e.do(ctx, func() {
		for _, id := range e.order() {
			h := e.teams[id]
			if _, ok := p.teams[id]; !ok || !eligible(h, nil) {
				continue
			}
			for _, it := range h.store.Pending {
				recs = append(recs, records.Pending{Team: id, ID: it.ID, From: names[id].name(it.From), Item: it.Item, SentMS: it.SentMS})
			}
		}
	}); err != nil {
		return internal(err)
	}
	if err := writeAll(out, recs); err != nil {
		return internal(err)
	}
	if err := out.Flush(); err != nil {
		return internal(err)
	}
	return wire.Done{}
}

// Ack delivers the items a recv handed by ack (B 2.4.4): out of pending and into the ledger,
// one write per store. An ack for a removed team is ignored and recreates nothing (T2).
func (e *Engine) Ack(ctx context.Context, ack string) error {
	err := e.settle(ctx, ack, func(s *state.Store, it state.Pending, now int64) bool {
		s.AddLedger(state.LedgerOf(it, now))
		return true
	})
	return errors.Join(err, e.printed(ctx, ack, true))
}

// Return gives the items a recv handed by ack back to pending, marked repeat (no ack in 10 s,
// a closed connection, a failed write), one write per store; its receipt rows stay unfetched.
func (e *Engine) Return(ctx context.Context, ack string) error {
	err := e.settle(ctx, ack, func(_ *state.Store, _ state.Pending, _ int64) bool { return false })
	return errors.Join(err, e.printed(ctx, ack, false))
}

// printed settles the receipt rows a recv printed under ack (Plan 00267 Task 7.2): marked
// fetched, one write per store, when the ack says the records arrived; else left unfetched,
// to ride in a later delivery or recv.
func (e *Engine) printed(ctx context.Context, ack string, arrived bool) error {
	var errs []error
	if err := e.do(ctx, func() {
		rows := e.recvRows[ack]
		delete(e.recvRows, ack)
		if !arrived {
			return
		}
		for _, id := range slices.SortedFunc(maps.Keys(rows), compareTeams) {
			if h := e.teams[id]; h == nil || !eligible(h, nil) {
				continue
			}
			errs = append(errs, e.changeLocked(id, func(_ *held, s *state.Store) (bool, error) {
				return s.MarkRowsFetched(rows[id]), nil
			}))
		}
	}); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// settle applies an ack's end to every held team's items handed by it: deliver says whether
// an item leaves pending (into the ledger) or stays, marked repeat.
func (e *Engine) settle(ctx context.Context, ack string, deliver func(*state.Store, state.Pending, int64) bool) error {
	var errs []error
	if err := e.do(ctx, func() {
		now := e.cfg.Clock.WallMS()
		returned, wrote := false, false
		for _, id := range e.order() {
			if !eligible(e.teams[id], nil) {
				continue
			}
			changed, back, err := e.settleTeam(id, ack, now, wrote, deliver)
			wrote = wrote || changed
			returned = returned || back
			errs = append(errs, err)
		}
		// A wait that found every item handed sleeps until woken (N1).
		if returned {
			e.wake()
		}
	}); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// settleTeam is settle's one write of team id's store, the failpoint between two stores'
// writes hit before it when an earlier store was written; it is whether it wrote, and whether
// an item went back to pending.
func (e *Engine) settleTeam(id paths.TeamID, ack string, now int64, wrote bool, deliver func(*state.Store, state.Pending, int64) bool) (bool, bool, error) {
	var (
		floor          state.Floor
		moved, changed bool
		back           bool
	)
	var left []state.Pending
	err := e.changeLocked(id, func(_ *held, s *state.Store) (bool, error) {
		left, back = settleStore(s, ack, now, deliver)
		// An item a recv showed and its ack settled is delivered (Plan 00267 C2).
		for _, p := range left {
			if err := owe(s, p, proto.ReceiptDelivered, "", now); err != nil {
				return false, err
			}
		}
		floor, moved = raiseFloors(s, left)
		changed = len(left) > 0 || back
		if changed && wrote {
			e.hit(pointBetweenStoreWrite)
		}
		return changed, nil
	})
	if err != nil {
		return false, false, err
	}
	// Memory follows the disk: the delivered items' content is forgotten once the write holds.
	for _, p := range left {
		delete(e.teams[id].content, p.ID)
	}
	if moved {
		e.floorRaised(id, floor)
	}
	return changed, back, nil
}

// settleStore is settle in one store's copy; it is the items that left pending, and whether
// any went back to pending.
func settleStore(s *state.Store, ack string, now int64, deliver func(*state.Store, state.Pending, int64) bool) ([]state.Pending, bool) {
	var left []state.Pending
	back := false
	// An item awaiting proof is handed to its delivery's nonce; only its proof settles it.
	awaiting := awaitingIDs(s)
	kept := s.Pending[:0]
	for _, it := range s.Pending {
		if it.Handed == nil || *it.Handed != ack || awaiting[it.ID] {
			kept = append(kept, it)
			continue
		}
		if deliver(s, it, now) {
			left = append(left, it)
			continue
		}
		back = true
		it.Handed, it.Repeat = nil, true
		kept = append(kept, it)
	}
	s.Pending = kept
	return left, back
}

// floorRaised tells t's team goroutine its store's main floor rose outside a sync answer, once
// the store holds it, so the marker follows (SY10); on the state goroutine.
func (e *Engine) floorRaised(t paths.TeamID, floor state.Floor) {
	if h := e.teams[t]; h != nil && h.team != nil {
		h.team.FloorRaised(floor)
	}
}
