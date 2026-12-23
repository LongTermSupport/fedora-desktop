package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/duration"
)

const maxSyncTimeout = 30 * time.Second

// RoomFilter is an inline sync filter that asks for rooms and nothing else: presence and
// account data empty, ephemeral and room account data empty (SPEC M21). A nil list is not
// sent (every room, every type); an empty one asks for none. A zero TimelineLimit is not sent.
type RoomFilter struct {
	Rooms           []string
	StateTypes      []string
	LazyLoadMembers bool
	TimelineTypes   []string
	TimelineLimit   int
}

// JSON is the filter as sent: compact, keys sorted.
func (f RoomFilter) JSON() string {
	none := map[string]any{"types": []string{}}
	state := map[string]any{"lazy_load_members": f.LazyLoadMembers}
	if f.StateTypes != nil {
		state["types"] = f.StateTypes
	}
	timeline := map[string]any{}
	if f.TimelineTypes != nil {
		timeline["types"] = f.TimelineTypes
	}
	if f.TimelineLimit != 0 {
		timeline["limit"] = f.TimelineLimit
	}
	rooms := map[string]any{"account_data": none, "ephemeral": none, "state": state, "timeline": timeline}
	if f.Rooms != nil {
		rooms["rooms"] = f.Rooms
	}
	return string(jsonBody(map[string]any{"account_data": none, "presence": none, "room": rooms}))
}

// SyncRequest is one /sync: Since empty for a first sync, Timeout the long-poll (0 to 30 s,
// whole milliseconds), SetPresence empty for the server's default. The filter is Filter (the
// admin side's) or FilterJSON, a JSON object sent byte for byte (a member's, proto's filter
// compacted, gap 5); at most one of the two, and neither for none.
type SyncRequest struct {
	Since       string
	Timeout     time.Duration
	Filter      *RoomFilter
	FilterJSON  json.RawMessage
	SetPresence string
}

// filterQuery is the request's filter as the query carries it, and whether it has one.
func (req SyncRequest) filterQuery() (string, bool, error) {
	switch raw := req.FilterJSON; {
	case req.Filter != nil && raw != nil:
		return "", false, invalid("a sync takes one filter, not two")
	case req.Filter != nil:
		return req.Filter.JSON(), true, nil
	case raw == nil:
		return "", false, nil
	case !json.Valid(raw) || raw[0] != '{' || raw[len(raw)-1] != '}':
		return "", false, invalid("a sync filter is one JSON object")
	}
	return string(req.FilterJSON), true, nil
}

// PresenceOnline is the specification's presence value for a client that is connected (SPEC M50).
const PresenceOnline = "online"

// presenceOK says p is a presence the specification names.
func presenceOK(p string) bool {
	return p == PresenceOnline || p == "offline" || p == "unavailable"
}

const detailBadPresence = "a presence is online, offline or unavailable"

// SetPresence sets the account's presence (SPEC M50): a link sets offline at a clean end.
func (c *Client) SetPresence(ctx context.Context, userID, presence string) error {
	if !presenceOK(presence) {
		return invalid(detailBadPresence)
	}
	path, err := pathf(clientPrefix+"/presence/%s/status", userID)
	if err != nil {
		return err
	}
	return c.empty(ctx, call{method: http.MethodPut, path: path, body: jsonBody(map[string]string{"presence": presence})})
}

// Presence reads an account's presence (SPEC M54): GET /presence/{u}/status, a direct request
// that touches no presence. found=false is a 404 M_NOT_FOUND (none recorded, or not visible
// to this account); any other 404 is ErrNotFound. An answer naming none of the three is
// malformed.
func (c *Client) Presence(ctx context.Context, userID string) (string, bool, error) {
	p, found, err := c.presence(ctx, userID)
	return p.Presence, found, err
}

// LastActiveAgo is how long ago an account was last active (SPEC M54a): the last_active_ago of
// the same GET as Presence, which the homeserver refreshes while the account syncs. found=false
// is none recorded, or an answer without one; a time below zero is malformed.
func (c *Client) LastActiveAgo(ctx context.Context, userID string) (time.Duration, bool, error) {
	p, found, err := c.presence(ctx, userID)
	if err != nil || !found || p.LastActiveAgo == nil {
		return 0, false, err
	}
	ago, err := duration.Times(int(*p.LastActiveAgo), time.Millisecond)
	if err != nil {
		return 0, false, fmt.Errorf("%w: last_active_ago: %w", ErrUnreachable, err)
	}
	return ago, true, nil
}

// Activity is what a presence read says of an account's activity. The homeserver gives
// currently_active and no last_active_ago while the account is active, and last_active_ago once
// it is not (issue 157), so each of the three states is its own: Now is active now, AgoKnown with
// Ago is how long ago it was last active, and neither is an answer that says nothing of it.
type Activity struct {
	Now      bool
	AgoKnown bool
	Ago      time.Duration
}

// Activity is an account's activity from the same GET as Presence. found=false is none recorded,
// or not visible to this account; a time below zero, or a currently_active that is not a boolean,
// is malformed.
func (c *Client) Activity(ctx context.Context, userID string) (Activity, bool, error) {
	p, found, err := c.presence(ctx, userID)
	if err != nil || !found {
		return Activity{}, false, err
	}
	var out Activity
	out.Now = p.CurrentlyActive != nil && *p.CurrentlyActive
	if p.LastActiveAgo != nil {
		ago, err := duration.Times(int(*p.LastActiveAgo), time.Millisecond)
		if err != nil {
			return Activity{}, false, fmt.Errorf("%w: last_active_ago: %w", ErrUnreachable, err)
		}
		out.AgoKnown, out.Ago = true, ago
	}
	return out, true, nil
}

// presenceAnswer is GET /presence/{u}/status's answer, as far as it is read.
type presenceAnswer struct {
	Presence        string `json:"presence"`
	LastActiveAgo   *int64 `json:"last_active_ago"`
	CurrentlyActive *bool  `json:"currently_active"`
}

// presence is M54's read: found=false for a 404 M_NOT_FOUND, malformed for a presence not of
// the three or a last_active_ago below zero.
func (c *Client) presence(ctx context.Context, userID string) (presenceAnswer, bool, error) {
	path, err := pathf(clientPrefix+"/presence/%s/status", userID)
	if err != nil {
		return presenceAnswer{}, false, err
	}
	cl := call{method: http.MethodGet, path: path}
	var out presenceAnswer
	err = c.object(ctx, cl, &out)
	if e, failed := errors.AsType[*Error](err); failed && errors.Is(err, ErrNotFound) && e.Errcode == "M_NOT_FOUND" {
		return presenceAnswer{}, false, nil
	}
	if err != nil {
		return presenceAnswer{}, false, err
	}
	if !presenceOK(out.Presence) || out.LastActiveAgo != nil && *out.LastActiveAgo < 0 {
		return presenceAnswer{}, false, cl.malformed()
	}
	return out, true, nil
}

// SyncResponse is a sync answer: the batch to sync from next, and per room the joined, invited
// and left rooms' updates. Events are raw JSON objects, for the caller to judge.
type SyncResponse struct {
	NextBatch string
	Join      map[string]RoomUpdate
	Invite    map[string]InvitedRoom
	Leave     map[string]RoomUpdate
}

// RoomUpdate is a joined or left room's state and timeline. Typing is the users typing in the room
// now, from its m.typing ephemeral event; TypingKnown is false when the answer holds none, which
// says nothing about typing (an empty Typing with TypingKnown says nobody is).
type RoomUpdate struct {
	State       []json.RawMessage
	Timeline    Timeline
	Typing      []string
	TypingKnown bool
}

// Timeline is a room's new events; when Limited, events were left out and PrevBatch reads them.
// A limited timeline with no events may have no PrevBatch (a timeline limit of 0).
type Timeline struct {
	Events    []json.RawMessage
	Limited   bool
	PrevBatch string
}

// InvitedRoom is the stripped state an invite carries.
type InvitedRoom struct {
	InviteState []json.RawMessage
}

type wireEvents struct {
	Events []json.RawMessage `json:"events"`
}

type wireRoom struct {
	State     *wireEvents `json:"state"`
	Ephemeral *wireEvents `json:"ephemeral"`
	Timeline  *struct {
		Events    []json.RawMessage `json:"events"`
		Limited   *bool             `json:"limited"`
		PrevBatch *string           `json:"prev_batch"`
	} `json:"timeline"`
}

type wireSync struct {
	NextBatch string `json:"next_batch"`
	Rooms     *struct {
		Join   map[string]wireRoom `json:"join"`
		Invite map[string]struct {
			InviteState *wireEvents `json:"invite_state"`
		} `json:"invite"`
		Leave map[string]wireRoom `json:"leave"`
	} `json:"rooms"`
}

// Sync is GET /sync (SPEC M20). Its time limit is the long-poll plus 15 s.
func (c *Client) Sync(ctx context.Context, req SyncRequest) (SyncResponse, error) {
	cl, err := c.syncCall(req)
	if err != nil {
		return SyncResponse{}, err
	}
	var out wireSync
	if err := c.object(ctx, cl, &out); err != nil {
		return SyncResponse{}, err
	}
	resp, ok := out.response()
	if !ok {
		return SyncResponse{}, cl.malformed()
	}
	return resp, nil
}

func (c *Client) syncCall(req SyncRequest) (call, error) {
	if req.Timeout < 0 || req.Timeout > maxSyncTimeout || req.Timeout%time.Millisecond != 0 {
		return call{}, invalid("a sync timeout is 0 to 30000 whole milliseconds")
	}
	query := url.Values{"timeout": {strconv.FormatInt(req.Timeout.Milliseconds(), 10)}}
	if req.Since != "" {
		if !isToken(req.Since) {
			return call{}, invalid("a batch token is not printable ASCII")
		}
		query.Set("since", req.Since)
	}
	filter, hasFilter, err := req.filterQuery()
	if err != nil {
		return call{}, err
	}
	if hasFilter {
		query.Set("filter", filter)
	}
	if req.SetPresence != "" {
		if !presenceOK(req.SetPresence) {
			return call{}, invalid(detailBadPresence)
		}
		query.Set("set_presence", req.SetPresence)
	}
	return call{method: http.MethodGet, path: clientPrefix + "/sync", query: query, limit: req.Timeout + syncGrace}, nil
}

func (w wireSync) response() (SyncResponse, bool) {
	resp := SyncResponse{NextBatch: w.NextBatch}
	if !isToken(w.NextBatch) {
		return resp, false
	}
	if w.Rooms == nil {
		return resp, true
	}
	var ok bool
	if resp.Join, ok = updates(w.Rooms.Join); !ok {
		return resp, false
	}
	if resp.Leave, ok = updates(w.Rooms.Leave); !ok {
		return resp, false
	}
	resp.Invite = make(map[string]InvitedRoom, len(w.Rooms.Invite))
	for id, room := range w.Rooms.Invite {
		var events []json.RawMessage
		if room.InviteState != nil {
			events = room.InviteState.Events
		}
		if !roomIDRE.MatchString(id) || !allObjects(events) {
			return resp, false
		}
		resp.Invite[id] = InvitedRoom{InviteState: events}
	}
	return resp, true
}

func updates(rooms map[string]wireRoom) (map[string]RoomUpdate, bool) {
	out := make(map[string]RoomUpdate, len(rooms))
	for id, room := range rooms {
		if !roomIDRE.MatchString(id) {
			return nil, false
		}
		update, ok := room.update()
		if !ok {
			return nil, false
		}
		out[id] = update
	}
	return out, true
}

// typingUserRE is a user id as a typing list names it.
var typingUserRE = regexp.MustCompile(`^@[\x21-\x7e]{1,254}$`)

// typingOf is the users an ephemeral list's m.typing event names, and whether it holds one; false
// for a list with an event that is not an object, or an m.typing without a list of user ids.
func typingOf(events []json.RawMessage) ([]string, bool, bool) {
	var (
		typing []string
		known  bool
	)
	for _, raw := range events {
		var ev struct {
			Type    string `json:"type"`
			Content *struct {
				UserIDs *[]string `json:"user_ids"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &ev); err != nil {
			return nil, false, false
		}
		if ev.Type != "m.typing" {
			continue
		}
		if ev.Content == nil || ev.Content.UserIDs == nil {
			return nil, false, false
		}
		typing, known = []string{}, true
		for _, id := range *ev.Content.UserIDs {
			if !typingUserRE.MatchString(id) {
				return nil, false, false
			}
			typing = append(typing, id)
		}
	}
	return typing, known, true
}

func (w wireRoom) update() (RoomUpdate, bool) {
	var out RoomUpdate
	if w.State != nil {
		out.State = w.State.Events
	}
	if w.Ephemeral != nil {
		typing, known, ok := typingOf(w.Ephemeral.Events)
		if !ok {
			return out, false
		}
		out.Typing, out.TypingKnown = typing, known
	}
	if tl := w.Timeline; tl != nil {
		out.Timeline.Events = tl.Events
		out.Timeline.Limited = tl.Limited != nil && *tl.Limited
		if tl.PrevBatch != nil {
			if !isToken(*tl.PrevBatch) {
				return out, false
			}
			out.Timeline.PrevBatch = *tl.PrevBatch
		}
	}
	// A limited timeline names where its gap starts, unless it holds no events: Tuwunel 1.9.4
	// answers a timeline limit of 0 limited with no prev_batch, and that sync wants no history.
	if out.Timeline.Limited && out.Timeline.PrevBatch == "" && len(out.Timeline.Events) > 0 {
		return out, false
	}
	return out, allObjects(out.State) && allObjects(out.Timeline.Events)
}
