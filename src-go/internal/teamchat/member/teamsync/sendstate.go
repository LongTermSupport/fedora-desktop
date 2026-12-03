package teamsync

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const (
	notOwnSend       exits.Template = "event {} is not a send of this member's in the team's main room; status <event-id> takes one of your own sends"
	msgNoReportsRoom exits.Template = "the roster of team {} names no reports room, where receipts come; tell a human"
)

// sendStatePage is the one backward page status reads of main (--all-open) and of the reports
// room: the newest sends and receipts.
const sendStatePage = 100

// SendStates is C5's link half (Plan 00267 Task 5.1): an own send's state at each addressee, from
// the receipts to this member in one backward page of the reports room. For id, that send; for
// nil, each own send in one backward page of main with an addressee not yet delivered, bounced
// or recorded, oldest first.
func (t *Team) SendStates(ctx context.Context, id *string) ([]records.SendState, error) {
	ss, err := t.sendStates(ctx, id)
	return ss, t.verbErr(err)
}

func (t *Team) sendStates(ctx context.Context, id *string) ([]records.SendState, error) {
	c, pair, err := t.current()
	if err != nil {
		return nil, err
	}
	a := anchorsOf(t.cfg.Team, pair)
	r, err := t.rosterFor(ctx, c, a)
	if err != nil {
		return nil, err
	}
	if r.Rooms.Reports == "" {
		return nil, exits.New(exits.CodeInternal, &t.cfg.Team, msgNoReportsRoom, exits.Team(t.cfg.Team))
	}
	sends, err := t.ownSends(ctx, c, a, r, id)
	if err != nil {
		return nil, err
	}
	page, err := c.Messages(ctx, r.Rooms.Reports, matrix.MessagesRequest{Dir: matrix.Backward, Limit: sendStatePage, Types: []string{proto.MessageType}})
	if err != nil {
		return nil, err
	}
	seen := receiptsTo(page.Chunk, r, a)
	// The kits judged (Task 5.3) count too: an addressee heard with a kit that sends receipts
	// but with none in the page is awaiting, as its member record shows its kit. Only the
	// classes whose receipts receiptsTo reads: a probe's kit is remembered for the roster view,
	// but a probe sends pings only, so a send to one is never awaiting a receipt.
	for sender, kit := range t.Notices().Kits() {
		if receipting(r.Sender(sender, a.Server)) {
			seen.kits[sender] = max(seen.kits[sender], kit)
		}
	}
	var out []records.SendState
	for _, m := range sends {
		states := t.statesOf(m, seen, a)
		if id != nil || slices.ContainsFunc(states, open) {
			out = append(out, states...)
		}
	}
	return out, nil
}

// ownSends is the send id names, refused when it is not this member's agent event in main; or
// for nil each own agent send with an addressee in main's last page, oldest first.
func (t *Team) ownSends(ctx context.Context, c *matrix.Client, a proto.Anchors, r proto.Roster, id *string) ([]message, error) {
	if id != nil {
		raw, err := c.GetEvent(ctx, a.MainRoom, *id)
		if errors.Is(err, matrix.ErrNotFound) {
			return nil, exits.New(exits.CodeNotFound, &t.cfg.Team, notInMain, exits.Name(*id))
		}
		if err != nil {
			return nil, err
		}
		m, ok := readMessage(raw, r, a.Server)
		if !ok || m.sender != a.Self || m.kind == records.KindHuman {
			return nil, exits.New(exits.CodeUsage, &t.cfg.Team, notOwnSend, exits.Name(*id))
		}
		return []message{m}, nil
	}
	page, err := c.Messages(ctx, a.MainRoom, matrix.MessagesRequest{Dir: matrix.Backward, Limit: sendStatePage, Types: []string{proto.MessageType}})
	if err != nil {
		return nil, err
	}
	var out []message
	for _, raw := range slices.Backward(page.Chunk) {
		if m, ok := readMessage(raw, r, a.Server); ok && m.sender == a.Self && m.kind != records.KindHuman && len(m.content.Addressees()) > 0 {
			out = append(out, m)
		}
	}
	return out, nil
}

// receipted is the receipts to this member read from the reports room: the latest of each
// (send, sender) by `at`, and the highest kit each sender was seen with.
type receipted struct {
	latest map[receiptKey]proto.Receipt
	kits   map[string]int64
}

type receiptKey struct{ of, from string }

// receiptsTo reads a page of the reports room: a coordinator's or worker's receipt that decodes
// and is to self. Anything else there (a human's post, a stranger's, a receipt to another) is not
// a receipt of this member's sends.
func receiptsTo(chunk []json.RawMessage, r proto.Roster, a proto.Anchors) receipted {
	seen := receipted{latest: map[receiptKey]proto.Receipt{}, kits: map[string]int64{}}
	for _, raw := range chunk {
		v, err := proto.Parse(raw)
		if err != nil || str(v, "type") != proto.MessageType {
			continue
		}
		sender := str(v, "sender")
		if !receipting(r.Sender(sender, a.Server)) {
			continue
		}
		c, reason := proto.DecodeContent(member(v, "content"), proto.ReportKeys)
		if reason != "" || c.Key != proto.KeyReceipt {
			continue
		}
		seen.kits[sender] = max(seen.kits[sender], c.Kit)
		rc := c.Receipt
		if !slices.Contains(rc.To, a.Self) {
			continue
		}
		k := receiptKey{rc.Of, sender}
		if old, ok := seen.latest[k]; !ok || rc.At > old.At {
			seen.latest[k] = rc
		}
	}
	return seen
}

// receipting is whether a sender of class c posts receipts: a coordinator or a worker.
func receipting(c proto.SenderClass) bool {
	return c == proto.SenderCoordinator || c == proto.SenderWorker
}

// statesOf is send m's state at each of its addressees: its receipt's, else awaiting from one
// seen with a kit that sends receipts, else unconfirmable.
func (t *Team) statesOf(m message, seen receipted, a proto.Anchors) []records.SendState {
	var out []records.SendState
	for _, to := range m.content.Addressees() {
		s := records.SendState{Team: t.cfg.Team, ID: m.id, SentMS: m.ts, To: to, State: records.SendUnconfirmable}
		if local, ok := proto.Localpart(to, a.Server); ok {
			s.To = local
		}
		if kit := seen.kits[to]; kit > 0 {
			s.Kit, s.State = &kit, records.SendAwaiting
		}
		if rc, ok := seen.latest[receiptKey{m.id, to}]; ok {
			s.State, s.AtMS, s.Reason = rc.State, &rc.At, optional(rc.Reason)
		}
		out = append(out, s)
	}
	return out
}

// open is a state a send may still leave: held, awaiting, unconfirmable.
func open(s records.SendState) bool {
	return s.State != records.SendDelivered && s.State != records.SendBounced && s.State != records.SendRecorded
}
