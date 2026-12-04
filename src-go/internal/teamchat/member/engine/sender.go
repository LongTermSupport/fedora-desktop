package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/failpoint"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// retryHold is how long a send that failed transiently waits before it is tried again, unless
// a newer sync comes first (n3d-D1).
const retryHold = 30 * time.Second

// A recovery reads a room's events by this member back in pages of recoveryPage, through a
// filter naming this member and the message type, until the last send recorded as posted (main's
// anchor), or an own event older than the oldest tried send's charge by more than recoverySkewMS
// (the server's clock may be behind the member's); the read serves every tried entry (n3d-D4).
// Past recoveryPages pages it is a *matrix.PageCapError, and the recovery fails: a send not found
// in a read that stopped short is never put again under a new token (Plan 00267 Task 8.1).
const (
	recoveryPage   = 100
	recoveryPages  = 20
	recoverySkewMS = int64(time.Hour / time.Millisecond)
)

const (
	msgLoginRefused exits.Template = "team {}'s homeserver refused this member's login at the send; tell a human"
	msgForbidden    exits.Template = "team {}'s homeserver forbids this member's send; tell a human"
)

// sendHold is why the sender waits with sends queued, after a transient failure: it posts again
// once a sync newer than afterSync was answered, or once its timer fired.
type sendHold struct {
	afterSync int64
	timer     <-chan time.Time
	stop      func() bool
	fired     bool
}

func (s *sendHold) release() {
	if s != nil && s.stop != nil {
		s.stop()
	}
}

// nextPost is the oldest send and what the sender posts it with, read on the state goroutine.
type nextPost struct {
	id         paths.TeamID
	entry      state.Sending
	tm         team.Team
	main, self string
	server     string
	cached     *proto.Roster
	lookup     storeLookup
}

// The sender's readings of its team: a send to post, nothing to post yet, a hold to set (the
// tried mark was not written), or the team gone.
const (
	sendIdle = iota
	sendGo
	sendRetry
	sendGone
)

// sendLoop is a team's sender (SD3, n3d-D1): it posts the team's sends oldest first, one at a
// time, off the state goroutine, until ctx ends. It posts nothing before the run's recovery,
// while the team is down or stopped, or while a hold stands; a poke (a charge, a health, the
// recovery) makes it look again.
func (e *Engine) sendLoop(ctx context.Context, h *held) {
	var hold *sendHold
	defer func() { hold.release() }()
	for {
		var (
			next    nextPost
			reading int
		)
		if err := e.do(ctx, func() { next, reading, hold = e.nextSend(h, hold) }); err != nil || reading == sendGone {
			return
		}
		if reading == sendGo {
			hold.release()
			hold = e.post(ctx, h, next)
			continue
		}
		var timer <-chan time.Time
		if hold != nil {
			timer = hold.timer
		}
		select {
		case <-h.poke:
		case <-timer:
			hold.fired, hold.timer = true, nil
		case <-ctx.Done():
			return
		}
	}
}

// nextSend is the sender's reading on the state goroutine, and its hold: the oldest send,
// marked tried in a store write before its PUT (n3d-D4).
func (e *Engine) nextSend(h *held, hold *sendHold) (nextPost, int, *sendHold) {
	if h.removed || e.teams[h.id] != h {
		return nextPost{}, sendGone, hold
	}
	if !h.mayPost(hold) {
		return nextPost{}, sendIdle, hold
	}
	entry := h.store.Outbox.Sending[0]
	if !entry.Tried {
		if err := e.changeLocked(h.id, func(_ *held, s *state.Store) (bool, error) {
			i := sendingIndex(s, entry.Txn)
			if i < 0 {
				return false, nil
			}
			s.Outbox.Sending[i].Tried = true
			return true, nil
		}); err != nil {
			e.logf("team %s: a send was not marked tried, so it waits: %v", h.id, err)
			hold.release()
			return nextPost{}, sendRetry, e.holdLocked(h)
		}
		entry.Tried = true
	}
	p := nextPost{
		id: h.id, entry: entry, tm: h.team, main: h.anchors.MainRoom, self: h.store.UserID,
		server: h.anchors.Server, lookup: lookupOf(h),
	}
	if h.roster != nil {
		r := *h.roster
		p.cached = &r
	}
	return p, sendGo, hold
}

// mayPost is whether the sender posts now: the run's recovery done, a send waiting, the team
// up and running with its sends not stopped, and no hold standing (a newer sync, or a fired
// timer, lifts one).
func (h *held) mayPost(hold *sendHold) bool {
	hl := h.shown()
	switch {
	case !h.recovered || h.team == nil || h.store == nil || len(h.store.Outbox.Sending) == 0:
		return false
	case hl.Down || hl.Stopped != "":
		return false
	}
	return hold == nil || hold.fired || hl.LastSyncOKMS > hold.afterSync
}

// holdLocked is a hold from now: past the last sync answered, or retryHold; on the state
// goroutine, so no sync can slip between the failure and it.
func (e *Engine) holdLocked(h *held) *sendHold {
	s := &sendHold{afterSync: h.health.LastSyncOKMS}
	s.timer, s.stop = e.cfg.Clock.Hold(retryHold)
	return s
}

// hold is holdLocked for a sender off the state goroutine; nil once the engine or ctx ended.
func (e *Engine) hold(ctx context.Context, h *held) *sendHold {
	var s *sendHold
	if err := e.do(ctx, func() { s = e.holdLocked(h) }); err != nil {
		return nil
	}
	return s
}

func sendingIndex(s *state.Store, txn string) int {
	return slices.IndexFunc(s.Outbox.Sending, func(x state.Sending) bool { return x.Txn == txn })
}

// post is one PUT of p's send by its txn, after the re-check against the current roster
// (n3d-D27), and what follows it: the hold the sender keeps, nil for none. It holds postMu, so
// no recovery runs meanwhile. A token other than the last recovery's is a new device, which
// the server does not know the txn by: the tried sends are recovered under it first (n3d-D4).
func (e *Engine) post(ctx context.Context, h *held, p nextPost) *sendHold {
	h.postMu.Lock()
	defer h.postMu.Unlock()
	n := p.tm.Notices()
	token := n.Token()
	under := sha256.Sum256([]byte(token))
	if under != h.recoveredUnder {
		if err := e.recoverLocked(ctx, h, n); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			e.logf("team %s: the token changed and the sends were not recovered under it, so they wait: %v", h.id, err)
			return e.hold(ctx, h)
		}
		return nil
	}
	var still bool
	if err := e.do(ctx, func() {
		still = h.recovered && h.store != nil && sendingIndex(h.store, p.entry.Txn) >= 0
	}); err != nil || !still {
		return nil
	}
	r, ok := n.Roster()
	switch {
	case ok:
	case p.cached != nil:
		r = *p.cached
	default:
		return e.hold(ctx, h)
	}
	room, held, stop := e.postRoom(ctx, h, p, token, r)
	if stop {
		return held
	}
	id, err := n.Send(ctx, room, p.entry.Type, p.entry.Txn, p.entry.Content)
	if err != nil {
		return e.sendFailed(ctx, h, p.entry, under, err)
	}
	failpoint.Hit(failpoint.LinkAfterSendBeforeRecord)
	recordOwn(n, p, id, r)
	var recErr error
	if err := e.do(ctx, func() { recErr = e.recordPosted(p.id, p.entry, id, e.cfg.Clock.WallMS()) }); err != nil {
		return nil
	}
	if recErr != nil {
		e.logf("team %s: a posted send could not be recorded; it is put again by its txn: %v", p.id, recErr)
		return e.hold(ctx, h)
	}
	return nil
}

// recordOwn lets the resolver know a posted main send as this member's before the op that made
// it is answered; a report is in a room the resolver never reads.
func recordOwn(n team.Notices, p nextPost, id string, r proto.Roster) {
	if p.entry.Room == proto.PurposeMain {
		n.RecordOwnSend(id, ownSend(p.self, p.main, p.entry.Content, r))
	}
}

// recheck composes the queued content again with roster r, so a send the team no longer
// allows (an addressee parked or gone, a role changed) is refused at its post; a send to a room
// this link does not post to is refused too.
func (e *Engine) recheck(p nextPost, token string, r proto.Roster) error {
	v, err := proto.Parse(p.entry.Content)
	if err != nil {
		return fmt.Errorf("engine: a queued send does not parse: %w", err)
	}
	switch p.entry.Room {
	case proto.PurposeMain:
		return e.recheckMain(p, token, r, v)
	case proto.PurposeReports:
		return e.recheckReport(p, token, r, v)
	case proto.PurposeQuestions:
		if c, ok := r.Coordinator(); !ok || c != p.self {
			return &proto.RefusalError{Reason: proto.ReasonRole, Detail: "only the coordinator posts in questions"}
		}
		return nil
	}
	return unknownRoom(p.id, p.entry.Room)
}

// unknownRoom refuses a queued send to a room this link does not post to.
func unknownRoom(t paths.TeamID, room string) error {
	return exits.New(exits.CodeInternal, &t, msgUnbuilt, exits.Name("a send to the "+room+" room"))
}

// recheckMain is recheck for a send to main: a text or a ping, composed again.
func (e *Engine) recheckMain(p nextPost, token string, r proto.Roster, v proto.Value) error {
	dc, reason := proto.DecodeContent(v, proto.MainKeys)
	if reason != "" {
		return &proto.RefusalError{Reason: reason, Detail: "the queued content does not decode"}
	}
	c := proto.Composer{
		Server: p.server, Self: p.self, Token: token, Roster: r, Lookup: p.lookup.with(r), NowMs: e.cfg.Clock.WallMS(),
	}
	if dc.Key == proto.KeyPing {
		answers := ""
		if dc.Relation.IsAnswer() {
			answers = dc.Relation.Root
		}
		_, err := c.Ping(dc.Ping, answers, dc.Body)
		return err
	}
	_, err := c.Text(dc.Text, dc.Relation.InReplyTo, dc.Body)
	return err
}

// unposted removes a send the re-check refused: logged, counted, and its waiting op answered
// with the refusal.
func (e *Engine) unposted(ctx context.Context, h *held, entry state.Sending, why error) *sendHold {
	reason := "it does not compose"
	if re, ok := errors.AsType[*proto.RefusalError](why); ok {
		reason = re.Reason
	}
	var s *sendHold
	if err := e.do(ctx, func() {
		s = e.dropSend(h, entry, sendResult{err: refusal(h.id, why)}, "a queued "+entry.Kind+" was not posted: "+reason)
	}); err != nil {
		return nil
	}
	return s
}

// dropSend removes entry unposted, logs why and answers its waiting op with r; a store that is
// not written keeps it, behind a transient hold. On the state goroutine.
func (e *Engine) dropSend(h *held, entry state.Sending, r sendResult, why string) *sendHold {
	if err := e.changeLocked(h.id, func(_ *held, s *state.Store) (bool, error) {
		i := sendingIndex(s, entry.Txn)
		if i < 0 {
			return false, nil
		}
		s.Outbox.Sending = slices.Delete(s.Outbox.Sending, i, i+1)
		return true, nil
	}); err != nil {
		e.logf("team %s: an unsent send was not removed: %v", h.id, err)
		return e.holdLocked(h)
	}
	e.logf("team %s: %s", h.id, why)
	h.unsent++
	e.answer(h, entry.Txn, r)
	e.publish()
	return nil
}

// answer gives a waiting op its result, once.
func (*Engine) answer(h *held, txn string, r sendResult) {
	if wait, ok := h.waiting[txn]; ok {
		wait <- r
		delete(h.waiting, txn)
	}
}

// sendFailed is a PUT made under the token whose digest is under that failed (SD3-8, the
// offline rule): a refused token or a forbidden send answers and removes only the sends an op
// waits on and stops the team's sends (SD3-8c), the queued ones kept until the team runs again;
// another refusal drops the send; any other failure is tried again later. A refusal of a token
// the team's sends no longer run under (a recovery under a new one started while the PUT was
// answered) stops nothing: the send is tried again under the new token (issue 159).
func (e *Engine) sendFailed(ctx context.Context, h *held, entry state.Sending, under [sha256.Size]byte, err error) *sendHold {
	code, msg := "", exits.Template("")
	switch {
	case errors.Is(err, matrix.ErrAuthRefused):
		code, msg = exits.CodeToken, msgLoginRefused
	case errors.Is(err, matrix.ErrForbidden):
		switch entry.Room {
		case proto.PurposeMain:
			code, msg = exits.CodeForbidden, msgForbidden
		case proto.PurposeReports, proto.PurposeQuestions:
			// A side room's post the homeserver forbids is that post's end alone (RP4, QS8); the
			// team's main sends go on.
			return e.droppedForbidden(ctx, h, entry)
		default:
			return e.unposted(ctx, h, entry, unknownRoom(h.id, entry.Room))
		}
	}
	if code != "" {
		// The check and the stop are one step on the state goroutine, as is a recovery's
		// clearing of the stop with its new token: either this step comes first and the
		// recovery clears the stop, or it comes after and finds the token changed.
		var stale bool
		if doErr := e.do(ctx, func() {
			if stale = h.sendsUnder != under; stale {
				return
			}
			e.refuseWaiting(h, exits.New(code, &h.id, msg, exits.Team(h.id)))
			h.sendStop = code
			h.noteContact()
			e.publish()
		}); doErr != nil {
			return nil
		}
		if stale {
			e.logf("team %s: a send was refused (%s) under a token the team no longer holds; it is tried again under the new one", h.id, code)
			return nil
		}
		e.logf("team %s: a send was refused (%s); the team's sends stop until it runs again", h.id, code)
		return nil
	}
	if me, ok := errors.AsType[*matrix.Error](err); ok && !me.Transient() {
		var s *sendHold
		if doErr := e.do(ctx, func() {
			s = e.dropSend(h, entry, sendResult{err: serverRefused(h.id, me)},
				fmt.Sprintf("the homeserver refused a %s, which is not posted: %v", entry.Kind, me))
		}); doErr != nil {
			return nil
		}
		return s
	}
	if ctx.Err() != nil {
		return nil
	}
	e.logf("team %s: a send was not answered; it is tried again by its txn: %v", h.id, err)
	return e.hold(ctx, h)
}

// refuseWaiting removes every send an op waits on and answers each with refused, in one store
// write; on the state goroutine. The queued sends no op waits on stay (the offline rule).
func (e *Engine) refuseWaiting(h *held, refused error) {
	var gone []string
	if err := e.changeLocked(h.id, func(_ *held, s *state.Store) (bool, error) {
		s.Outbox.Sending = slices.DeleteFunc(s.Outbox.Sending, func(x state.Sending) bool {
			if _, ok := h.waiting[x.Txn]; ok {
				gone = append(gone, x.Txn)
				return true
			}
			return false
		})
		return len(gone) > 0, nil
	}); err != nil {
		e.logf("team %s: the refused sends were not removed: %v", h.id, err)
		return
	}
	for _, txn := range gone {
		e.answer(h, txn, sendResult{err: refused})
	}
}

// recordPosted is a posted send in one store write: its entry removed, id kept as the last
// send posted, an answer-expecting ping added to the outbox (sent at sentMS, due its timeout
// later), expired pings pruned; then
// the TIMEOUT timer re-armed and the waiting op answered with id. On the state goroutine.
func (e *Engine) recordPosted(t paths.TeamID, entry state.Sending, id string, sentMS int64) error {
	var pruned, pushed []string
	now := e.cfg.Clock.WallMS()
	if err := e.changeLocked(t, func(_ *held, s *state.Store) (bool, error) {
		i := sendingIndex(s, entry.Txn)
		if i < 0 {
			return false, nil
		}
		s.Outbox.Sending = slices.Delete(s.Outbox.Sending, i, i+1)
		switch entry.Room {
		case proto.PurposeMain:
			// Only main's events bound a recovery's search (n3d-D4).
			s.Outbox.LastSent = &id
			pushed = trackSent(s, entry, id, sentMS)
		case proto.PurposeQuestions:
			// Posted and not yet echoed until the write that folds it (QX3).
			s.Outbox.QuestionsUnechoed = &id
		}
		if p := entry.Ping; p != nil {
			if err := s.AddPing(state.Ping{
				ID: id, Verb: p.Verb, Ref: p.Ref, To: slices.Clone(p.To), SentMS: sentMS, DueMS: sentMS + p.TimeoutMS,
				Answered: []int{}, Reported: []int{},
			}); err != nil {
				return false, err
			}
		}
		pruned = pruneOutbox(s, now)
		return true, nil
	}); err != nil {
		return err
	}
	h := e.teams[t]
	h.forget(pruned)
	for _, old := range pushed {
		e.logf("team %s: send %s, still waiting on a receipt, left the sent list for a newer send; status no longer shows it", t, old)
	}
	if entry.Room == proto.PurposeQuestions && h.team != nil {
		h.team.QuestionPosted(entry.Txn, id)
	}
	e.arm()
	e.answer(h, entry.Txn, sendResult{id: id})
	return nil
}

// trackSent adds a posted text or ping in main to s's sent list (Plan 00267 C5), a row per
// member it names: a human posts no receipt, and this member owes itself none. It is the open
// sends the list pushed out.
func trackSent(s *state.Store, entry state.Sending, id string, sentMS int64) []string {
	if entry.Kind != state.SendText && entry.Kind != state.SendPing {
		return nil
	}
	content, err := proto.Parse(entry.Content)
	if err != nil {
		return nil
	}
	server := paths.ServerName(s.Team)
	var to []string
	for _, u := range proto.RawAddressees(content) {
		if _, agent := proto.AgentHandle(u, server); agent && u != s.UserID {
			to = append(to, u)
		}
	}
	if len(to) == 0 {
		return nil
	}
	return s.AddSent(id, to, sentMS)
}

// ownSend is a posted send as the resolver's own-sends map holds it (SY4a): the flags the
// lookup gives this member's outbox pings.
func ownSend(self, main string, content json.RawMessage, r proto.Roster) proto.Related {
	rel := proto.Related{Sender: self, RoomID: main}
	v, err := proto.Parse(content)
	if err != nil {
		return rel
	}
	if dc := decoded(v); dc.Key == proto.KeyPing {
		rel.Verb = dc.Ping.Verb
	}
	rel.AddressedToRosterAgent = slices.ContainsFunc(contentTo(v), r.HumanReader)
	return rel
}

// recovery is what a recovery reads of its team on the state goroutine; anchor is the last
// send recorded as posted, "" for none.
type recovery struct {
	main, self, anchor string
	cached             *proto.Roster
	tried              []state.Sending
}

// recovered is a tried send found among main's events: its event id and origin_server_ts.
type recovered struct {
	entry  state.Sending
	id     string
	origin int64
}

// RecoverSends finds the team's tried sends among its own events in main and the reports room
// (n3d-D4, n3f-D16): the team
// calls it at a session's start under a pair other than the last recovery's (a restarted link,
// or a token reissued in the run). Until it is done the sender posts nothing and a send is
// answered queued; a send the server holds is recorded as posted at its origin time, never put
// again. It is the team's next run, so a send-side stop clears, and the team's sends run under
// n's token from that step on. A read that fails is returned, and the team calls again.
func (e *Engine) RecoverSends(ctx context.Context, t paths.TeamID, n team.Notices) error {
	var (
		h       *held
		heldErr error
	)
	under := sha256.Sum256([]byte(n.Token()))
	if err := e.do(ctx, func() {
		if h, heldErr = e.heldFor(t); heldErr == nil {
			h.recovered, h.sendStop, h.sendsUnder = false, "", under
			e.publish()
		}
	}); err != nil {
		return err
	}
	if heldErr != nil {
		return heldErr
	}
	h.postMu.Lock()
	defer h.postMu.Unlock()
	if err := e.recoverLocked(ctx, h, n); err != nil {
		return err
	}
	return e.do(ctx, func() {
		if e.teams[t] == h && !h.removed {
			h.recovered = true
			h.noteContact()
			h.pokeSender()
		}
	})
}

// recoverLocked is one recovery under the token n holds now, with postMu held; the token's
// digest is kept for the sender's check, and the team's sends run under it from its first step.
func (e *Engine) recoverLocked(ctx context.Context, h *held, n team.Notices) error {
	under := sha256.Sum256([]byte(n.Token()))
	var rc recovery
	if err := e.do(ctx, func() { rc, h.sendsUnder = recoveryOf(h), under }); err != nil {
		return err
	}
	if len(rc.tried) > 0 {
		if err := e.recoverTried(ctx, h.id, n, rc); err != nil {
			return err
		}
	}
	h.recoveredUnder = under
	return nil
}

// recoverTried finds the tried sends in the room each was put to, oldest first, and records each
// found as posted: main's read back to the anchor, so the anchor ends at the newest, and the
// reports room's (n3f-D16) read through recoverReports.
func (e *Engine) recoverTried(ctx context.Context, t paths.TeamID, n team.Notices, rc recovery) error {
	r, ok := n.Roster()
	if !ok && rc.cached != nil {
		r, ok = *rc.cached, true
	}
	var mains, reports, questions []state.Sending
	for _, s := range rc.tried {
		switch s.Room {
		case proto.PurposeMain:
			mains = append(mains, s)
		case proto.PurposeReports:
			reports = append(reports, s)
		case proto.PurposeQuestions:
			questions = append(questions, s)
		default:
			return fmt.Errorf("engine: team %s: tried send %s is to room %q, which no recovery reads", t, s.Txn, s.Room)
		}
	}
	if len(mains) > 0 {
		events, err := ownSince(ctx, n, rc.main, ownRead{self: rc.self, anchor: rc.anchor, fromMS: chargedFrom(mains)})
		if err != nil {
			return fmt.Errorf("engine: team %s: read main for the tried sends: %w", t, err)
		}
		p := nextPost{id: t, main: rc.main, self: rc.self}
		if err := e.recordFound(ctx, n, p, r, matchTried(events, mains, rc.self)); err != nil {
			return err
		}
	}
	for _, side := range []struct {
		purpose string
		tried   []state.Sending
	}{{proto.PurposeReports, reports}, {proto.PurposeQuestions, questions}} {
		if len(side.tried) == 0 {
			continue
		}
		if !ok {
			return fmt.Errorf("engine: team %s: no roster names the %s room to find the tried sends in", t, side.purpose)
		}
		found, err := recoverReports(ctx, n, roomID(rc.main, r, side.purpose), side.tried, rc.self)
		if err != nil {
			return fmt.Errorf("engine: team %s: read the %s room for the tried sends: %w", t, side.purpose, err)
		}
		if err := e.recordFound(ctx, n, nextPost{id: t, main: rc.main, self: rc.self}, r, found); err != nil {
			return err
		}
	}
	return nil
}

// recoverReports are the tried reports found in a side room: this member's events there read
// back with no anchor (a report sets none), to the oldest tried report's charge. A read the homeserver forbids
// finds nothing (this member is not in the room, so it cannot have posted there since), and the
// sender's verification of the room then refuses the report; a roster naming no reports room
// leaves nothing to read, and the sender holds the report until one is named.
func recoverReports(ctx context.Context, n team.Notices, room string, tried []state.Sending, self string) ([]recovered, error) {
	if room == "" {
		return nil, nil
	}
	events, err := ownSince(ctx, n, room, ownRead{self: self, fromMS: chargedFrom(tried)})
	if errors.Is(err, matrix.ErrForbidden) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return matchTried(events, tried, self), nil
}

// recordFound records each recovered send as posted at its origin time and lets the resolver know
// it through recordOwn, which knows main's sends only.
func (e *Engine) recordFound(ctx context.Context, n team.Notices, p nextPost, r proto.Roster, found []recovered) error {
	for _, f := range found {
		var recErr error
		if err := e.do(ctx, func() { recErr = e.recordPosted(p.id, f.entry, f.id, f.origin) }); err != nil {
			return err
		}
		if recErr != nil {
			return recErr
		}
		p.entry = f.entry
		recordOwn(n, p, f.id, r)
	}
	return nil
}

// ownRead is what a recovery read looks for: self's events newer than the anchor ("" for none)
// and sent no earlier than fromMS less recoverySkewMS.
type ownRead struct {
	self, anchor string
	fromMS       int64
}

// chargedFrom is the earliest charge of the tried sends: none was put before it.
func chargedFrom(tried []state.Sending) int64 {
	from := tried[0].SinceMS
	for _, s := range tried[1:] {
		from = min(from, s.SinceMS)
	}
	return from
}

// ownSince are room's events newer than r's anchor and its time bound, oldest first: read back
// through a filter naming self and the message type, so the read is of this member's own sends
// (a server that ignores the filter gives more, which matchTried passes over). A read that
// reaches recoveryPages first is the *matrix.PageCapError, never a short read taken as whole.
func ownSince(ctx context.Context, n team.Notices, room string, r ownRead) ([]json.RawMessage, error) {
	var newer []json.RawMessage
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: recoveryPage, Types: []string{proto.MessageType}, Senders: []string{r.self}}
	_, err := matrix.ReadPages(ctx, n, room, req, recoveryPages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			ev, err := proto.Parse(raw)
			if err == nil && r.anchor != "" && field(ev, "event_id").Str() == r.anchor {
				return true, nil
			}
			if err == nil && field(ev, "sender").Str() == r.self && field(ev, "origin_server_ts").Int() < r.fromMS-recoverySkewMS {
				return true, nil
			}
			newer = append(newer, raw)
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(newer)
	return newer, nil
}

func recoveryOf(h *held) recovery {
	rc := recovery{main: h.anchors.MainRoom, self: h.userID}
	if h.roster != nil {
		r := *h.roster
		rc.cached = &r
	}
	if h.store != nil {
		rc.self = h.store.UserID
		if last := h.store.Outbox.LastSent; last != nil {
			rc.anchor = *last
		}
		for _, s := range h.store.Outbox.Sending {
			if s.Tried {
				rc.tried = append(rc.tried, s)
			}
		}
	}
	return rc
}

// matchTried pairs each tried send with an event of events (oldest first) that is its: sent by
// self, a message, and either carrying its txn as unsigned.transaction_id (the server gives it
// to the device that sent it) or, with no transaction id (another device), content equal as
// JSON whatever its key order. An event with another txn is another send. Each event and each
// send pairs at most once, in order.
func matchTried(events []json.RawMessage, tried []state.Sending, self string) []recovered {
	want := make([]*proto.Value, len(tried))
	for i, s := range tried {
		if v, err := proto.Parse(s.Content); err == nil {
			want[i] = &v
		}
	}
	paired := make([]bool, len(tried))
	var out []recovered
	for _, raw := range events {
		m, ok := ownMessage(raw, self)
		if !ok {
			continue
		}
		for i, s := range tried {
			if paired[i] {
				continue
			}
			if m.txn != "" && m.txn == s.Txn || m.txn == "" && want[i] != nil && m.content.Equal(*want[i]) {
				out = append(out, recovered{entry: s, id: m.id, origin: m.origin})
				paired[i] = true
				break
			}
		}
	}
	return out
}

// own is a message event self sent, as a recovery reads it: txn is unsigned's transaction_id,
// "" when the server gives none.
type own struct {
	id, txn string
	origin  int64
	content proto.Value
}

// ownMessage is raw read as a message self sent; false for any other event.
func ownMessage(raw json.RawMessage, self string) (own, bool) {
	ev, err := proto.Parse(raw)
	if err != nil {
		return own{}, false // an event that does not parse is matched to nothing
	}
	content, ok := ev.Get("content")
	m := own{
		id: field(ev, "event_id").Str(), txn: field(field(ev, "unsigned"), "transaction_id").Str(),
		origin: field(ev, "origin_server_ts").Int(), content: content,
	}
	if !ok || m.id == "" || field(ev, "sender").Str() != self || field(ev, "type").Str() != proto.MessageType {
		return own{}, false
	}
	return m, true
}

// field is v's member key, the null value when it has none.
func field(v proto.Value, key string) proto.Value {
	if x, ok := v.Get(key); ok {
		return x
	}
	return proto.Null()
}
