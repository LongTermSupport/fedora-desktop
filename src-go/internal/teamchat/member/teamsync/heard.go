package teamsync

import (
	"context"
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

// maxHeardPages bounds one read of the reports room: 10 pages of 100 events, newest first.
const maxHeardPages = 10

// heardPage is one page of a read of the reports room.
const heardPage = 100

// msgHeardFar is a read of the reports room that reached maxHeardPages with every event still at
// or after the bound asked for: the rest of the receipts lie beyond the cap, so the read is
// refused rather than answered in part.
const msgHeardFar exits.Template = "team {}'s reports room holds more than {} events since the oldest send asked about, past what one receipts read takes, so no receipt is read; ask about newer sends only, or ask a human for an admin read of the homeserver"

// ReadReceipts is the receipts to this member posted in the reports room at or after sinceMS, by
// the room's events' times, oldest first (Plan 00267 C5): each a member's teamchat.receipt that
// decodes and names this member in its `to`; an empty page with an end token is read past. Each receipt's kit is noted for Kits. A reports
// room not joined yet, or none in the verified roster, is an error, and so is a read that reaches
// maxHeardPages before an event older than sinceMS (msgHeardFar, Plan 00265 R94).
func (t *Team) ReadReceipts(ctx context.Context, sinceMS int64) ([]state.Heard, error) {
	s, err := t.reportsSession()
	if err != nil {
		return nil, err
	}
	room := s.roster.Rooms.Reports
	if t.ReportsRoom().State != team.ReportsJoined {
		return nil, errReportsNotJoined
	}
	judge := proto.Judge{
		Server: s.a.Server, Self: s.a.Self, RoomID: room, Purpose: proto.PurposeReports,
		Roster: s.roster, NowMs: t.cfg.Clock.WallMS(), Lookup: &memLookup{judged: map[string]bool{}}, Flood: &proto.Window{},
	}
	var out []state.Heard
	from := ""
	read := 0
	for range maxHeardPages {
		page, err := s.c.Messages(ctx, room, matrix.MessagesRequest{From: from, Dir: matrix.Backward, Limit: heardPage, Types: []string{proto.MessageType}})
		if err != nil {
			return nil, t.verbErr(err)
		}
		read += len(page.Chunk)
		older := false
		for _, raw := range page.Chunk {
			v, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			if originTs(v) < sinceMS {
				older = true
				break
			}
			if h, ok := t.heardOf(judge, v); ok {
				out = append(out, h)
			}
		}
		if older || page.End == "" {
			slices.Reverse(out)
			return out, nil
		}
		from = page.End
	}
	return nil, exits.New(exits.CodeUsage, &t.cfg.Team, msgHeardFar, exits.Team(t.cfg.Team), exits.Count(int64(read)))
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
	hs, err := t.ReadReceipts(ctx, sinceMS)
	if err == nil && len(hs) > 0 {
		err = t.cfg.Receipts.Heard(ctx, t.cfg.Team, hs)
	}
	switch {
	case err == nil:
		return ""
	case ctx.Err() != nil || err.Error() == said:
		return said
	}
	t.log.Printf("the receipts of this member's sends were not read; read again in %s: %v", heardEvery, err)
	return err.Error()
}
