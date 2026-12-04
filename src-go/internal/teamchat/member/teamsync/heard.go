package teamsync

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// heardEvery is how often the receipts of this member's open sends are read from the reports
// room, which no sync filter names (Plan 00267 C5): a held item's next state is seen within it.
const heardEvery = 20 * time.Second

// maxHeardPages bounds each direction of one tick's read of the reports room: 10 pages of
// heardPage. A read that reaches it goes on from where it stopped at the next tick.
const maxHeardPages = 10

// heardPage is one page of a read of the reports room.
const heardPage = 100

// heardRead is where the receipts read of the reports room stands between ticks (Plan 00267
// Task 8.1), for the link's run: fwd is the forward token past the newest event read; back is
// where the backward catch-up goes on, down to an event older than backSince, done once there or
// at the room's start. It is begun again for another reports room or an older bound.
type heardRead struct {
	room      string
	begun     bool
	fwd       string
	back      string
	backDone  bool
	backSince int64
}

// msgHeardFar is a one-off read of the reports room (the `sent` verb's) that reached
// maxHeardPages with every event still at or after the bound asked for: the rest of the receipts
// lie beyond the cap, so the read is refused rather than answered in part (R94).
const msgHeardFar exits.Template = "team {}'s reports room holds more than {} events since the oldest send asked about, past what one receipts read takes, so no receipt is read; ask about newer sends only, or ask a human for an admin read of the homeserver"

// ReadReceipts is one read of the receipts to this member posted in the reports room at or after
// sinceMS, by the room's events' times, oldest first (Plan 00267 C5): each a member's
// teamchat.receipt that decodes and names this member in its `to`; each receipt's kit is noted
// for Kits. It is the `sent` verb's read, which keeps no position: one that reaches
// maxHeardPages before an event older than sinceMS is refused (msgHeardFar, R94). The loop's
// ticks read on from a kept position instead (readReceiptsOn). A reports room not joined yet,
// or none in the verified roster, is an error.
func (t *Team) ReadReceipts(ctx context.Context, sinceMS int64) ([]state.Heard, error) {
	s, r, err := t.heardReaderNow()
	if err != nil {
		return nil, err
	}
	at := heardRead{room: s.roster.Rooms.Reports, begun: true, backSince: sinceMS}
	out, err := r.back(ctx, s.c, &at)
	switch {
	case err != nil:
		return nil, t.verbErr(err)
	case !at.backDone:
		return nil, exits.New(exits.CodeUsage, &t.cfg.Team, msgHeardFar, exits.Team(t.cfg.Team), exits.Count(int64(maxHeardPages*heardPage)))
	}
	return out, nil
}

// readReceiptsOn is one tick's read of the receipts at or after sinceMS, oldest first, and the
// position it reached, which the caller keeps (keepHeard) only once the engine took the
// receipts, so a hand-over that fails reads them again at the next tick (Plan 00267 Task 8.1).
// The first tick notes the room's head and reads back from it to sinceMS; each later one reads
// forward from the kept position, and goes on with the read back if it is not done. Each
// direction reads at most maxHeardPages pages a tick and goes on from there at the next, so no
// tick is refused for the room's size.
func (t *Team) readReceiptsOn(ctx context.Context, sinceMS int64) ([]state.Heard, heardRead, error) {
	s, r, err := t.heardReaderNow()
	if err != nil {
		return nil, heardRead{}, err
	}
	room := s.roster.Rooms.Reports
	t.heardMu.Lock()
	at := t.heardAt
	t.heardMu.Unlock()
	if !at.begun || at.room != room || sinceMS < at.backSince {
		head, err := readHead(ctx, s.c, room)
		if err != nil {
			return nil, heardRead{}, t.verbErr(err)
		}
		at = heardRead{room: room, begun: true, fwd: head, backSince: sinceMS}
	}
	at.backSince = sinceMS
	older, err := r.back(ctx, s.c, &at)
	if err != nil {
		return nil, heardRead{}, t.verbErr(err)
	}
	newer, err := r.forward(ctx, s.c, &at)
	if err != nil {
		return nil, heardRead{}, t.verbErr(err)
	}
	return append(older, newer...), at, nil
}

// keepHeard keeps the position a tick reached, once its receipts were taken.
func (t *Team) keepHeard(at heardRead) {
	t.heardMu.Lock()
	defer t.heardMu.Unlock()
	t.heardAt = at
}

// heardReaderNow is the reports session and a reader judging its events now, or why there is
// none: no reports room in the verified roster, or one not joined yet.
func (t *Team) heardReaderNow() (reportsSess, heardReader, error) {
	s, err := t.reportsSession()
	if err != nil {
		return reportsSess{}, heardReader{}, err
	}
	room := s.roster.Rooms.Reports
	if t.ReportsRoom().State != team.ReportsJoined {
		return reportsSess{}, heardReader{}, errReportsNotJoined
	}
	judge := proto.Judge{
		Server: s.a.Server, Self: s.a.Self, RoomID: room, Purpose: proto.PurposeReports,
		Roster: s.roster, NowMs: t.cfg.Clock.WallMS(), Lookup: &memLookup{judged: map[string]bool{}}, Flood: &proto.Window{},
	}
	return s, heardReader{t: t, judge: judge, seen: map[string]bool{}}, nil
}

// readHead is the token from which a forward read gives the events after room's newest: the end
// of a backward page of one event, which names it; "" (the room's start) for a room with none.
func readHead(ctx context.Context, c matrix.Pager, room string) (string, error) {
	head := ""
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1}
	_, err := matrix.ReadPages(ctx, c, room, req, maxHeardPages, func(page matrix.MessagesPage) (bool, error) {
		head = page.End
		return len(page.Chunk) > 0, nil
	})
	return head, err
}

// errNoForwardEnd is a forward page with events and no end token: the read could not go on from
// it, and a position of "" would read the room again from its start.
var errNoForwardEnd = errors.New("teamsync: a forward page of the reports room's events has no end")

// heardReader is one call's reads: the receipts judged, each event taken once.
type heardReader struct {
	t     *Team
	judge proto.Judge
	seen  map[string]bool
}

// take is raw as a receipt to this member, once per event.
func (r heardReader) take(v proto.Value) (state.Heard, bool) {
	id := str(v, "event_id")
	if id != "" && r.seen[id] {
		return state.Heard{}, false
	}
	r.seen[id] = true
	return r.t.heardOf(r.judge, v)
}

// back goes on with the read back to at.backSince, oldest first; at its page bound it keeps its
// place for the next call, a resumed read and so no loss.
func (r heardReader) back(ctx context.Context, c matrix.Pager, at *heardRead) ([]state.Heard, error) {
	if at.backDone {
		return nil, nil
	}
	var out []state.Heard
	req := matrix.MessagesRequest{From: at.back, Dir: matrix.Backward, Limit: heardPage, Types: []string{proto.MessageType}}
	next, err := matrix.ReadPages(ctx, c, at.room, req, maxHeardPages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			v, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			if originTs(v) < at.backSince {
				return true, nil
			}
			if h, ok := r.take(v); ok {
				out = append(out, h)
			}
		}
		return false, nil
	})
	capped, resumed := errors.AsType[*matrix.PageCapError](err)
	switch {
	case resumed:
		at.back = capped.Next
	case err != nil:
		return nil, err
	default:
		at.back, at.backDone = next, true
	}
	slices.Reverse(out)
	return out, nil
}

// forward reads from at.fwd to the head, oldest first, and keeps the position; at its page bound
// it keeps its place for the next call, a resumed read and so no loss.
func (r heardReader) forward(ctx context.Context, c matrix.Pager, at *heardRead) ([]state.Heard, error) {
	var out []state.Heard
	req := matrix.MessagesRequest{From: at.fwd, Dir: matrix.Forward, Limit: heardPage, Types: []string{proto.MessageType}}
	next, err := matrix.ReadPages(ctx, c, at.room, req, maxHeardPages, func(page matrix.MessagesPage) (bool, error) {
		if held := len(page.Chunk); page.End == "" && held > 0 {
			return false, errNoForwardEnd
		}
		for _, raw := range page.Chunk {
			if v, err := proto.Parse(raw); err == nil {
				if h, ok := r.take(v); ok {
					out = append(out, h)
				}
			}
		}
		return false, nil
	})
	capped, resumed := errors.AsType[*matrix.PageCapError](err)
	switch {
	case resumed:
		next = capped.Next
	case err != nil:
		return nil, err
	}
	at.fwd = next
	return out, nil
}

// heardOf is event v of the reports room as a receipt to this member: a member's receipt that
// decodes (A 7.6's rule 05 decodes it onto its fault) and names this member.
func (t *Team) heardOf(judge proto.Judge, v proto.Value) (state.Heard, bool) {
	verdict := t.judge(judge, v)
	c := verdict.Content
	if verdict.Outcome != proto.Fault || c.Key != proto.KeyReceipt {
		return state.Heard{}, false
	}
	t.noteKit(verdict.Event.Sender, c.Kit)
	r := c.Receipt
	if !slices.Contains(r.To, judge.Self) {
		return state.Heard{}, false
	}
	return state.Heard{Of: r.Of, From: verdict.Event.Sender, State: r.State, Reason: r.Reason, AtMS: r.At}, true
}

// noteKit keeps the highest kit seen from member id since the link started (C7): 0 for an
// event of an older kit, which carries none.
func (t *Team) noteKit(id string, kit int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kits == nil {
		t.kits = map[string]int64{}
	}
	if seen, ok := t.kits[id]; !ok || kit > seen {
		t.kits[id] = kit
	}
}

// noteVerdictKit notes the kit of an agent's event that was delivered or recorded: its content
// decoded, so its `kit` was read.
func (t *Team) noteVerdictKit(v proto.Verdict) {
	if (v.Outcome == proto.Deliver || v.Outcome == proto.Record) && (v.Class == proto.SenderCoordinator || v.Class == proto.SenderWorker) {
		t.noteKit(v.Event.Sender, v.Content.Kit)
	}
}

// Kits is each member's highest kit seen since the link started, by user id (team.Team): 0 for
// a member seen only on an older kit; a member not seen is not in it.
func (t *Team) Kits() map[string]int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return maps.Clone(t.kits)
}

// heard reads the receipts of this member's open sends every heardEvery while any is open, and
// hands them to the engine; with none open it waits for the engine's next change. A failed read
// is said once until a read works again.
func (s *sess) heard(ctx context.Context) {
	t := s.t
	said := ""
	for {
		since, open, changed := t.cfg.Receipts.OpenSent(t.cfg.Team)
		var tick <-chan time.Time
		stop := func() bool { return false }
		if open {
			said = s.readHeard(ctx, since, said)
			tick, stop = t.cfg.Clock.Hold(heardEvery)
		}
		select {
		case <-changed:
		case <-tick:
		case <-ctx.Done():
			stop()
			return
		}
		stop()
	}
}

// readHeard is one read of the receipts since sinceMS, handed to the engine; said is the failure
// last said, and the result the one said now ("" once a read works).
func (s *sess) readHeard(ctx context.Context, sinceMS int64, said string) string {
	t := s.t
	hs, at, err := t.readReceiptsOn(ctx, sinceMS)
	if err == nil && len(hs) > 0 {
		err = t.cfg.Receipts.Heard(ctx, t.cfg.Team, hs)
	}
	switch {
	case err == nil:
		t.keepHeard(at)
		return ""
	case ctx.Err() != nil || err.Error() == said:
		return said
	}
	t.log.Printf("the receipts of this member's sends were not read; read again in %s: %v", heardEvery, err)
	return err.Error()
}
