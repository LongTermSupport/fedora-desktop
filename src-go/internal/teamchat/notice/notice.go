// Package notice posts A's `disconnected` notice for a member whose session ended unseen
// (Plan 00209 SPEC-n2e.md NT1-NT2; DESIGN-v2-C-host.md 3.7.5 and 3.11.2 step 6, DESIGN-v2-B-member.md
// 2.11): as the subject with its own token, unless its latest own lifecycle notice in main since
// the time the host knew the seat held is `left` or `disconnected`, with transaction id
// `tc-disc-<run id>` so the host's calls and the next link on the seat post it once. B's
// `seat disconnected` and the health tick's child call it. Everything the member or its room
// can cause is an Outcome; only a transient failure is an error.
package notice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// The page bound of the read backwards through main (B 2.11).
const (
	MaxPages = 10
	PageSize = 100
)

// ErrPageCap is a read backwards through main that reached MaxPages with every event still at or
// after the since time: the subject's notice may lie beyond the cap, so the read is refused
// rather than answered "none".
var ErrPageCap = errors.New("the read of main's lifecycle notices reached its page cap")

// Client is the part of the subject's member client the notice uses.
type Client interface {
	RoomState(ctx context.Context, roomID string) ([]json.RawMessage, error)
	Messages(ctx context.Context, roomID string, req matrix.MessagesRequest) (matrix.MessagesPage, error)
	Send(ctx context.Context, roomID, eventType, txnID string, content json.RawMessage) (string, error)
}

// Notice is what the notice is posted from: the team's anchors, the subject's handle and its
// own token (screened out of the body), the ended run and the time the host knew it held.
type Notice struct {
	Server, Team, MainRoom string
	Handle                 string
	Token                  string
	Run                    paths.RunID
	SinceMS                int64
}

// Outcome is the notice judged: posted (Found when the subject's own goodbye was already
// there), or not possible for good and why.
type Outcome struct {
	Posted, Found bool
	Why           string
}

// Why a notice cannot be posted, by class; never a value from the room.
const (
	whyToken      = "the subject's token was refused"
	whyForbidden  = "the homeserver forbade the post"
	whyRefused    = "the homeserver refused the call"
	whyUnverified = "the main room does not verify"
	whyInactive   = "the subject is not an active agent member of the roster"
	whyComposer   = "the notice does not compose"
	whyPageCap    = "main holds more events since the seat held than the read's page cap"
)

// TxnID is the notice's transaction id for the ended run.
func TxnID(run paths.RunID) string { return "tc-disc-" + run.String() }

// Disconnected posts the subject's `disconnected` (NT1-NT2).
func Disconnected(ctx context.Context, c Client, n Notice) (Outcome, error) {
	self := proto.UserID(n.Handle, n.Server)
	raw, err := c.RoomState(ctx, n.MainRoom)
	if err != nil {
		return judged(ctx, err)
	}
	roster, why := verify(raw, n, self)
	if why == "" && roster.Members[self].Role == proto.RoleProbe {
		why = whyInactive
	}
	if why != "" {
		return Outcome{Why: why}, nil
	}
	found, err := goodbye(ctx, c, n)
	switch {
	case errors.Is(err, ErrPageCap):
		return Outcome{Why: whyPageCap}, nil
	case err != nil:
		return judged(ctx, err)
	}
	if found {
		return Outcome{Posted: true, Found: true}, nil
	}
	content, composed := compose(roster, n, self)
	if !composed {
		return Outcome{Why: whyComposer}, nil
	}
	if _, err := c.Send(ctx, n.MainRoom, proto.MessageType, TxnID(n.Run), content); err != nil {
		return judged(ctx, err)
	}
	return Outcome{Posted: true}, nil
}

// verify is main's roster when main verifies under A 6.4 with the subject an unparked member,
// else why not.
func verify(raw []json.RawMessage, n Notice, self string) (proto.Roster, string) {
	r, err := proto.VerifyMain(proto.StateEvents(raw), proto.Anchors{Server: n.Server, Team: n.Team, MainRoom: n.MainRoom, Self: self})
	if te, ok := errors.AsType[*proto.TrustError](err); ok && te.Check == "member" {
		return proto.Roster{}, whyInactive
	}
	if err != nil {
		return proto.Roster{}, whyUnverified
	}
	return r, ""
}

// compose is the notice's content, built by A's composer, which refuses what a receiver drops.
func compose(r proto.Roster, n Notice, self string) (json.RawMessage, bool) {
	out, err := proto.Composer{Server: n.Server, Self: self, Token: n.Token, Roster: r}.Notice(
		proto.Notice{Event: proto.EventDisconnected, Subject: self, To: Addressees(r, self)}, display(n.Handle))
	if err != nil {
		return nil, false
	}
	return out.Content.Compact(), true
}

// judged is a failed call: transient (and a cancelled context) is an error, the rest an
// outcome by class.
func judged(ctx context.Context, err error) (Outcome, error) {
	me, isMatrix := errors.AsType[*matrix.Error](err)
	switch {
	case ctx.Err() != nil || !isMatrix || me.Transient() || errors.Is(err, matrix.ErrRateLimited) || errors.Is(err, matrix.ErrUnreachable):
		return Outcome{}, err
	case errors.Is(err, matrix.ErrAuthRefused):
		return Outcome{Why: whyToken}, nil
	case errors.Is(err, matrix.ErrForbidden):
		return Outcome{Why: whyForbidden}, nil
	}
	return Outcome{Why: whyRefused}, nil
}

// goodbye is whether the subject's latest own lifecycle notice since n.SinceMS is `left` or
// `disconnected`.
func goodbye(ctx context.Context, c Client, n Notice) (bool, error) {
	event, found, err := LatestOwn(ctx, c, n)
	return found && (event == proto.EventLeft || event == proto.EventDisconnected), err
}

// LatestOwn reads main backwards, at most MaxPages of PageSize, for the subject's latest own
// lifecycle notice since n.SinceMS: its event, and whether there is one. The read asks the
// server for the subject's own messages only (a `senders` and `types` filter, Plan 00267 Task
// 8.1), so other members' traffic does not count against the cap; a server that ignores the
// filter gives every event, which the scan passes over. A read that reaches the cap before an
// event older than n.SinceMS is ErrPageCap (Plan 00265 R94), never "none".
func LatestOwn(ctx context.Context, c Client, n Notice) (string, bool, error) {
	self := proto.UserID(n.Handle, n.Server)
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: PageSize, Types: []string{proto.MessageType}, Senders: []string{self}}
	var latest string
	found := false
	_, err := matrix.ReadPages(ctx, c, n.MainRoom, req, MaxPages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			ev, ok := lifecycle(raw)
			switch {
			case !ok:
			case ev.ts < n.SinceMS:
				return true, nil
			case ev.sender == self && ev.subject == self:
				latest, found = ev.event, true
				return true, nil
			}
		}
		return false, nil
	})
	if capped, ok := errors.AsType[*matrix.PageCapError](err); ok {
		return "", false, fmt.Errorf("%w of %d pages of %d events: %d events read, every one at or after %d ms", ErrPageCap, MaxPages, PageSize, capped.Events, n.SinceMS)
	}
	return latest, found, err
}

// event is a room event as the scan reads it; event and subject are set only for a lifecycle
// notice that decodes under A 7.1.
type event struct {
	sender, event, subject string
	ts                     int64
}

// lifecycle reads a timeline event: its sender and time, and when it is a member's lifecycle
// notice that decodes, its event and subject. ok is false for an event with no sender or time.
func lifecycle(raw []byte) (event, bool) {
	v, err := proto.Parse(raw)
	if err != nil || v.Kind() != proto.KindObject {
		return event{}, false
	}
	sender, okSender := v.Get("sender")
	ts, okTS := v.Get("origin_server_ts")
	if !okSender || sender.Kind() != proto.KindString || !okTS || ts.Kind() != proto.KindInt {
		return event{}, false
	}
	ev := event{sender: sender.Str(), ts: ts.Int()}
	typ, okType := v.Get("type")
	content, okContent := v.Get("content")
	if !okType || typ.Kind() != proto.KindString || typ.Str() != proto.MessageType || !okContent {
		return ev, true
	}
	if dc, reason := proto.DecodeContent(content, []string{proto.KeyNotice}); reason == "" && proto.MemberNotice(dc.Notice.Event) {
		ev.event, ev.subject = dc.Notice.Event, dc.Notice.Subject
	}
	return ev, true
}

// Roster is main's roster as a reads it, verified under A 6.4 (the ends' own check when the team
// goroutine has not verified yet).
func Roster(ctx context.Context, c Client, a proto.Anchors) (proto.Roster, error) {
	raw, err := c.RoomState(ctx, a.MainRoom)
	if err != nil {
		return proto.Roster{}, err
	}
	return proto.VerifyMain(proto.StateEvents(raw), a)
}

// Addressees are A 7.4's `to`: the humans and the coordinator when it is not parked, never the
// subject.
func Addressees(r proto.Roster, self string) []string {
	to := slices.Clone(r.Humans)
	if coordinator, open := r.Coordinator(); open && coordinator != self {
		to = append(to, coordinator)
	}
	slices.Sort(to)
	return slices.DeleteFunc(to, func(id string) bool { return id == self })
}

// display is the notice's body: the subject's handle and A 7.4's gloss.
func display(handle string) string { return handle + ": the member's session ended without a goodbye" }
