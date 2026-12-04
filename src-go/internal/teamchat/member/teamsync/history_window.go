package teamsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// maxWindowPages bounds a history window's backward read: 200 pages of pageSize, 20,000 events
// between now and the window's start, so one read stays within the request's minute.
const maxWindowPages = 200

const (
	msgWindowRole exits.Template = "history --since reads team {}'s room by time window, which only the coordinator does; a worker reads the latest items with history --limit"
	msgWindowFar  exits.Template = "the window's start lies more than {} events back in team {}'s room, past what one history read takes; an admin read of the homeserver reaches it"
)

// relUnreadable is a shape's rel when the content's relation does not read as one.
const relUnreadable = "unreadable"

// roleNames are the sender classes as a shape record names them.
var roleNames = map[proto.SenderClass]string{
	proto.SenderNone: "none", proto.SenderAdmin: "admin", proto.SenderHuman: "human",
	proto.SenderCoordinator: "coordinator", proto.SenderWorker: "worker", proto.SenderProbe: "probe",
}

// item is one record of a history read and the time of the event it is of.
type item struct {
	rec records.Record
	ts  int64
}

// window is the coordinator's read of every event from q.SinceMS to q.UntilMS: the room read
// backwards until an event older than the window, the oldest q.Limit given, closed by a window
// record. A window whose start lies past windowPages is refused, never given as if whole.
func (t *Team) window(ctx context.Context, c *matrix.Client, roomID string, q team.HistoryQuery, a proto.Anchors, r proto.Roster, types []string) ([]records.Record, error) {
	if co, ok := r.Coordinator(); !ok || co != a.Self {
		return nil, exits.New(exits.CodeRole, &t.cfg.Team, msgWindowRole, exits.Team(t.cfg.Team))
	}
	raws, err := t.windowRead(ctx, c, roomID, q, types)
	if err != nil {
		return nil, err
	}
	items, err := t.itemsOf(raws, q, a, r)
	if err != nil {
		return nil, err
	}
	given := items[:pageEnd(items, max(q.Limit, 1))]
	out := make([]records.Record, 0, len(given)+1)
	for _, it := range given {
		out = append(out, it.rec)
	}
	w := records.Window{Team: t.cfg.Team, Room: q.Room, SinceMS: q.SinceMS, UntilMS: q.UntilMS, Items: len(given), LeftOut: len(raws) - len(items)}
	if len(given) < len(items) {
		next := items[len(given)].ts
		w.More, w.NextSinceMS = true, &next
	}
	return append(out, w), nil
}

// pageEnd is how many of items a page of at most limit gives: never ending inside a
// millisecond, so the next page's --since (the first item not given) repeats none. A cut inside
// a run of one time moves back to the run's start; a run that starts the page is given whole,
// past limit, so paging always moves on.
func pageEnd(items []item, limit int) int {
	if len(items) <= limit {
		return len(items)
	}
	end := limit
	for end > 0 && items[end-1].ts == items[end].ts {
		end--
	}
	if end > 0 {
		return end
	}
	end = limit
	for end < len(items) && items[end].ts == items[0].ts {
		end++
	}
	return end
}

// windowRead is the window's events, oldest first, read backwards a page at a time. A page with
// no events but an end token is read past: the end token, not an empty page, says there is no
// more.
func (t *Team) windowRead(ctx context.Context, c *matrix.Client, roomID string, q team.HistoryQuery, types []string) ([]json.RawMessage, error) {
	var in []json.RawMessage
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: t.pages.size, Types: types}
	_, err := matrix.ReadPages(ctx, c, roomID, req, t.windowPages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			ev, err := eventOf(raw)
			if err != nil {
				return false, err
			}
			if ev.TS < q.SinceMS {
				return true, nil
			}
			if ev.TS <= q.UntilMS {
				in = append(in, raw)
			}
		}
		return false, nil
	})
	var capped *matrix.PageCapError
	if errors.As(err, &capped) {
		return nil, exits.New(exits.CodeUsage, &t.cfg.Team, msgWindowFar, exits.Count(int64(t.windowPages)*int64(t.pages.size)), exits.Team(t.cfg.Team))
	}
	if err != nil {
		return nil, err
	}
	return oldestFirst(in), nil
}

// itemsOf is each event as q reads it: a shape, or a history record of an event that reads as
// its sender's.
func (t *Team) itemsOf(raws []json.RawMessage, q team.HistoryQuery, a proto.Anchors, r proto.Roster) ([]item, error) {
	out := make([]item, 0, len(raws))
	for _, raw := range raws {
		if q.Shape {
			s, err := t.shapeOf(raw, q.Room, a, r)
			if err != nil {
				return nil, err
			}
			out = append(out, item{s, s.SentMS})
			continue
		}
		if m, ok := readMessage(raw, r, a.Server); ok {
			out = append(out, item{t.historyOf(m, q.Room, a), m.ts})
		}
	}
	return out, nil
}

// event is the part of a room event a shape reads; its content is kept raw, only measured and
// searched for its relation.
type event struct {
	ID      string          `json:"event_id"`
	Type    string          `json:"type"`
	Sender  string          `json:"sender"`
	TS      int64           `json:"-"`
	RawTS   *int64          `json:"origin_server_ts"`
	Content json.RawMessage `json:"content"`
}

// relatesTo is an event content's m.relates_to.
type relatesTo struct {
	RelatesTo *struct {
		RelType   string `json:"rel_type"`
		EventID   string `json:"event_id"`
		InReplyTo *struct {
			EventID string `json:"event_id"`
		} `json:"m.in_reply_to"`
	} `json:"m.relates_to"`
}

func eventOf(raw json.RawMessage) (event, error) {
	var ev event
	if err := json.Unmarshal(raw, &ev); err != nil {
		return event{}, fmt.Errorf("teamsync: a room event the homeserver gave does not read as an event: %w", err)
	}
	if ev.RawTS == nil {
		return event{}, fmt.Errorf("teamsync: room event %q has no origin_server_ts", ev.ID)
	}
	ev.TS = *ev.RawTS
	return ev, nil
}

// shapeOf is raw as a shape record: never its body.
func (t *Team) shapeOf(raw json.RawMessage, room string, a proto.Anchors, r proto.Roster) (records.Shape, error) {
	ev, err := eventOf(raw)
	if err != nil {
		return records.Shape{}, err
	}
	from := ev.Sender
	if local, ok := proto.Localpart(ev.Sender, a.Server); ok {
		from = local
	}
	s := records.Shape{
		Team: t.cfg.Team, ID: ev.ID, Room: room, Type: ev.Type, SentMS: ev.TS, From: from,
		Role: roleNames[r.Sender(ev.Sender, a.Server)], Bytes: len(ev.Content),
	}
	if m, ok := readMessage(raw, r, a.Server); ok {
		s.Item = &m.kind
	}
	s.Rel, s.RelTo = relationOf(ev.Content)
	return s, nil
}

// relationOf is a content's relation and its target: its rel_type, else m.in_reply_to; none
// for a content that relates to nothing, relUnreadable for one whose relation does not read.
func relationOf(content json.RawMessage) (rel, to *string) {
	var r relatesTo
	if json.Unmarshal(content, &r) != nil {
		return optional(relUnreadable), nil
	}
	switch rt := r.RelatesTo; {
	case rt == nil:
		return nil, nil
	case rt.RelType != "":
		return optional(rt.RelType), optional(rt.EventID)
	case rt.InReplyTo != nil:
		return optional("m.in_reply_to"), optional(rt.InReplyTo.EventID)
	}
	return nil, nil
}

// oldestFirst is a backward read's events in time order.
func oldestFirst(raws []json.RawMessage) []json.RawMessage {
	out := slices.Clone(raws)
	slices.Reverse(out)
	return out
}
