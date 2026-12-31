// Package records is the member binary's output contract (Plan 00209 SPEC-n3 CL3, B 2.2.2):
// every record kind as a typed struct, written as JSON Lines with "kind" first and then "v":1,
// text only as JSON strings, so a body holding tabs, newlines or a forged marker is one harmless
// line. A multi-team verb's answer goes through WriteTeams (CL4, B 2.2.3).
package records

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// RecordVersion is the record version every record carries as "v".
const RecordVersion = 1

// The record kinds of B 2.2.2, B 2.2.3's team-failed, and version's own.
const (
	KindHuman      = "human"
	KindPeer       = "peer"
	KindPing       = "ping"
	KindTimeout    = "timeout"
	KindNotice     = "notice"
	KindFact       = "fact"
	KindOutbox     = "outbox"
	KindSent       = "sent"
	KindQueued     = "queued"
	KindPending    = "pending"
	KindQuestion   = "question"
	KindBump       = "bump"
	KindUnattached = "unattached"
	KindHistory    = "history"
	KindShape      = "shape"
	KindWindow     = "window"
	KindVerified   = "verified"
	KindMore       = "more"
	KindTeam       = "team"
	KindMember     = "member"
	KindRoom       = "room"
	KindRuntime    = "runtime"
	KindTeamFailed = "team-failed"
	KindVersion    = "version"
	KindReceipt    = "receipt"
	KindDropped    = "dropped"
	KindForgeHeld  = "forge-held"
	KindPermalink  = "permalink"
	KindWork       = "work"
	KindMedia      = "media"
	// KindMail is the kind of a mail the room seat is owed (Plan 00024 Task 1.6): an item and a record.
	KindMail = "mail"
)

// Kinds is every record kind.
var Kinds = []string{
	KindHuman, KindPeer, KindPing, KindTimeout, KindNotice, KindFact, KindOutbox, KindSent,
	KindQueued, KindPending, KindQuestion, KindBump, KindUnattached, KindHistory, KindShape, KindWindow, KindVerified, KindMore, KindTeam,
	KindMember, KindRoom, KindRuntime, KindTeamFailed, KindVersion, KindReceipt, KindDropped, KindForgeHeld,
	KindPermalink, KindWork, KindMedia, KindMail,
}

// QuestionNone is the `question` of a human post in the questions room that no question holds;
// a post in main has a null `question`, and one a question holds has its name, `Q<n>`.
const QuestionNone = "none"

// Record is one output record; only this package's types are records.
type Record interface {
	Kind() string
	record()
}

// List is a JSON array that is [] when empty, never null.
type List[T any] []T

// MarshalJSON writes the list, [] for none.
func (l List[T]) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return marshal([]T(l))
}

// Human is a HUMAN item. Question is null in main, `Q<n>` for a post a question holds and
// QuestionNone for one none holds; Headline is the holding question's, else null; Revises is the
// event it edits.
type Human struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	From     string       `json:"from"`
	FromID   string       `json:"from_id"`
	SentMS   int64        `json:"sent_ms"`
	Room     string       `json:"room"`
	Text     string       `json:"text"`
	Question *string      `json:"question"`
	Headline *string      `json:"headline"`
	Revises  *string      `json:"revises"`
	Restored bool         `json:"restored"`
}

// checkQuestionName refuses a `question` that is neither null, nor QuestionNone where that is
// allowed, nor A 2.2's `Q<n>`: the field is a string, so the type does not keep another out.
func checkQuestionName(kind string, question *string, allowNone bool) error {
	switch {
	case question == nil, allowNone && *question == QuestionNone, proto.ValidQuestion(*question):
		return nil
	}
	return fmt.Errorf("a %s record whose question is %q, not a question name", kind, *question)
}

// MarshalJSON writes the human record, refused when its question is not null, QuestionNone or
// `Q<n>`, or when it has a headline though no question holds it.
func (h Human) MarshalJSON() ([]byte, error) {
	if err := checkQuestionName(KindHuman, h.Question, true); err != nil {
		return nil, err
	}
	if h.Headline != nil && (h.Question == nil || *h.Question == QuestionNone) {
		return nil, errors.New("a human record with a headline though no question holds the post")
	}
	type plain Human
	return marshal(plain(h))
}

// Peer is a PEER item; CopyOf is the event it copies.
type Peer struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	From     string       `json:"from"`
	SentMS   int64        `json:"sent_ms"`
	Text     string       `json:"text"`
	CopyOf   *string      `json:"copy_of"`
	Restored bool         `json:"restored"`
}

// Mail is a mail item of the room seat: the text of a message the team's mail reader account posted in
// the mail-in room, outside text with no authority, so it carries no reply, link or verb.
type Mail struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	From     string       `json:"from"`
	SentMS   int64        `json:"sent_ms"`
	Text     string       `json:"text"`
	Restored bool         `json:"restored"`
}

// Ping is a PING item; Ref, Branch and Re are null where the verb has none.
type Ping struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	From     string       `json:"from"`
	SentMS   int64        `json:"sent_ms"`
	Verb     string       `json:"verb"`
	Ref      *string      `json:"ref"`
	Trust    string       `json:"trust"`
	Branch   *string      `json:"branch"`
	Re       *string      `json:"re"`
	Restored bool         `json:"restored"`
}

// Timeout is a TIMEOUT item. For a ping, Silent did not answer this member's ping ID in time and
// Verb and Ref are the ping's; for a reminder, Silent is `humans`, Question is the question's
// name and there is no Verb.
type Timeout struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	Silent   string       `json:"silent"`
	Question *string      `json:"question"`
	Verb     *string      `json:"verb"`
	Ref      *string      `json:"ref"`
	Restored bool         `json:"restored"`
}

// MarshalJSON writes the timeout record, refused when its question is not null or `Q<n>`.
func (t Timeout) MarshalJSON() ([]byte, error) {
	if err := checkQuestionName(KindTimeout, t.Question, false); err != nil {
		return nil, err
	}
	type plain Timeout
	return marshal(plain(t))
}

// Notice is a NOTICE item (A 7.4); Carried is A 7.7's carried object when there is one.
type Notice struct {
	Team    paths.TeamID `json:"team"`
	ID      string       `json:"id"`
	From    string       `json:"from"`
	SentMS  int64        `json:"sent_ms"`
	Event   string       `json:"event"`
	Subject string       `json:"subject"`
	Reason  *string      `json:"reason"`
	Carried *Carried     `json:"carried"`
}

// Carried is A 7.7's carried item; Verb and Ref only for a carried ping.
type Carried struct {
	Kind              string  `json:"kind"`
	Verb              *string `json:"verb"`
	Ref               *string `json:"ref"`
	From              string  `json:"from"`
	SentMS            int64   `json:"sent_ms"`
	V1Event           string  `json:"v1_event"`
	To                string  `json:"to"`
	Text              string  `json:"text"`
	PossibleDuplicate bool    `json:"possible_duplicate"`
}

// FactSummary names the fact that ends a liaison's read of the reports room (Plan 00004 Task 3.1):
// its Text is the open thread index and the reports read, as plain lines.
const FactSummary = "summary"

// Fact is one of A 13.1's trailing lines as a record. Text is set only by the summary fact and is
// left out of the line otherwise.
type Fact struct {
	Team  paths.TeamID `json:"team"`
	Fact  string       `json:"fact"`
	From  *string      `json:"from"`
	Count *int64       `json:"count"`
	ID    *string      `json:"id"`
	Text  *string      `json:"text,omitempty"`
}

// Outbox is one ping this member sent that expects or recently had an answer.
type Outbox struct {
	Team     paths.TeamID `json:"team"`
	ID       string       `json:"id"`
	Verb     string       `json:"verb"`
	Ref      *string      `json:"ref"`
	To       List[string] `json:"to"`
	DueMS    int64        `json:"due_ms"`
	Answers  List[Answer] `json:"answers"`
	TimedOut List[string] `json:"timed_out"`
}

// Answer is one answer recorded against an outbox ping; Verb and ID are null for an answer
// recorded before the link started (n3d-D8).
type Answer struct {
	From string  `json:"from"`
	Verb *string `json:"verb"`
	ID   *string `json:"id"`
	Late bool    `json:"late"`
}

// Sent is a send's event; ID is null exactly when the send is Queued (n3d-D2, n3d-D21). To is
// the addressees the send's names resolved to (handles on the team's server, else user IDs;
// none for a report or a questions post), so a sender sees who it reached (issue #422).
type Sent struct {
	Team   paths.TeamID
	ID     *string
	Room   string
	To     []string
	Queued bool
}

// MarshalJSON writes the sent record, refused unless its id is null exactly when it is queued.
func (s Sent) MarshalJSON() ([]byte, error) {
	if (s.ID == nil) != s.Queued {
		return nil, errors.New("a sent record whose id is not null exactly when it is queued")
	}
	to := s.To
	if to == nil {
		to = []string{}
	}
	return marshal(struct {
		Team   paths.TeamID `json:"team"`
		ID     *string      `json:"id"`
		Room   string       `json:"room"`
		To     []string     `json:"to"`
		Queued bool         `json:"queued"`
	}{s.Team, s.ID, s.Room, to, s.Queued})
}

// Queued is a send the link holds until its homeserver answers (n3d-D21): Send is text, ping or
// report, Room the room it is posted to, Verb the ping's, To the addressees' short names (none
// for a report).
type Queued struct {
	Team    paths.TeamID `json:"team"`
	Room    string       `json:"room"`
	Send    string       `json:"send"`
	Verb    *string      `json:"verb"`
	To      List[string] `json:"to"`
	SinceMS int64        `json:"since_ms"`
	Tried   bool         `json:"tried"`
}

// Pending is one pending item, listed without its body.
type Pending struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	From   string       `json:"from"`
	Item   string       `json:"item"`
	SentMS int64        `json:"sent_ms"`
}

// Question is one question in the questions room (A 10.4). N is null only for `ask-human
// --check`, which numbers nothing; ID and AskedMS are null while its send is queued; Redacted
// marks a number kept by a redacted question (QX7), which is closed and holds nothing else;
// RemindAfterS is null when there is no reminder; Unanswered is at most 16 ids and
// UnansweredMore the count past them. Why is the question's `why` word, For the short names of
// the seats it was asked for, WaitingSinceMS when it began to wait on a human (null when it does
// not), and Retitled, for `close` alone, whether the closed question's root was retitled.
type Question struct {
	Team           paths.TeamID `json:"team"`
	N              *int64       `json:"n"`
	State          string       `json:"state"`
	ID             *string      `json:"id"`
	Headline       string       `json:"headline"`
	AskedBy        List[string] `json:"asked_by"`
	Re             List[string] `json:"re"`
	AskedMS        *int64       `json:"asked_ms"`
	RemindAfterS   *int64       `json:"remind_after_s"`
	Unanswered     List[string] `json:"unanswered"`
	UnansweredMore int64        `json:"unanswered_more"`
	Redacted       bool         `json:"redacted"`
	Why            *string      `json:"why"`
	For            List[string] `json:"for"`
	WaitingSinceMS *int64       `json:"waiting_since_ms"`
	Retitled       *bool        `json:"retitled"`
}

// MarshalJSON writes the question record. A redacted question's text was redacted, so one that
// says so and still holds anything but its number (closed, with every other field null or
// empty) is refused rather than written.
func (q Question) MarshalJSON() ([]byte, error) {
	if q.Redacted && !holdsOnlyItsNumber(q) {
		return nil, errors.New("a redacted question record that holds more than its number, closed")
	}
	type plain Question
	return marshal(plain(q))
}

func holdsOnlyItsNumber(q Question) bool {
	return q.N != nil && q.State == proto.QuestionClosed && q.ID == nil && q.Headline == "" &&
		len(q.AskedBy) == 0 && len(q.Re) == 0 && q.AskedMS == nil && q.RemindAfterS == nil &&
		len(q.Unanswered) == 0 && q.UnansweredMore == 0 && q.Why == nil && len(q.For) == 0 &&
		q.WaitingSinceMS == nil
}

// Why a bump skipped a question (DESIGN-questions-v2 2.7): it waits on no human, or it began to
// wait more recently than --min-age.
const (
	BumpAnswered = "answered"
	BumpYoung    = "young"
)

// Bump is `bump`'s word on one question: Bumped when its post was sent (a sent record precedes
// it), else Why it was skipped.
type Bump struct {
	Team   paths.TeamID `json:"team"`
	Q      string       `json:"q"`
	Bumped bool         `json:"bumped"`
	Why    *string      `json:"why"`
}

// MarshalJSON writes the bump record, refused unless it names a question and says why exactly
// when it was skipped.
func (b Bump) MarshalJSON() ([]byte, error) {
	skipped := b.Why != nil && (*b.Why == BumpAnswered || *b.Why == BumpYoung)
	if !proto.ValidQuestion(b.Q) || b.Bumped == (b.Why != nil) || !b.Bumped && !skipped {
		return nil, errors.New("a bump record that names no question, or whose why is not given exactly when it was skipped")
	}
	type plain Bump
	return marshal(plain(b))
}

// Unattached is one human post in the questions room that no question holds and no agent has
// replied to.
type Unattached struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	From   string       `json:"from"`
	SentMS int64        `json:"sent_ms"`
}

// History is one item of the room received ("in") or sent ("out"), the item a record of its own
// kind. History reads the whole room, so To names the event's addressees (an agent item's `to`,
// a human's mentions, `@room`; handles on the team's server, else user IDs) and ForMe whether
// this member is one of them: an item not for it was overheard, never delivered, and cannot be
// replied to (issue #422).
type History struct {
	Team  paths.TeamID
	Dir   string
	To    []string
	ForMe bool
	Item  Record
}

// MarshalJSON writes the history record with its item encoded as a record.
func (h History) MarshalJSON() ([]byte, error) {
	if h.Item == nil {
		return nil, errors.New("a history record with no item")
	}
	item, err := Encode(h.Item)
	if err != nil {
		return nil, err
	}
	to := h.To
	if to == nil {
		to = []string{}
	}
	return marshal(struct {
		Team  paths.TeamID    `json:"team"`
		Dir   string          `json:"dir"`
		To    []string        `json:"to"`
		ForMe bool            `json:"for_me"`
		Item  json.RawMessage `json:"item"`
	}{h.Team, h.Dir, to, h.ForMe, item})
}

// Shape is one event of a room without its body (history --shape, Plan 00265 R81), for incident
// work that must not copy message text: its Matrix type, the teamchat item it reads as (null
// for none), its time, its sender (a handle on the team's server, else the user ID) and the
// sender's class, its relation (rel_type, or m.in_reply_to) and target, and the size in bytes
// of its content.
type Shape struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	Room   string       `json:"room"`
	Type   string       `json:"type"`
	Item   *string      `json:"item"`
	SentMS int64        `json:"sent_ms"`
	From   string       `json:"from"`
	Role   string       `json:"role"`
	Rel    *string      `json:"rel"`
	RelTo  *string      `json:"rel_to"`
	Bytes  int          `json:"bytes"`
}

// Window ends a history read by time window (Plan 00265 R81): the window read, the items given,
// the events in it left out as not reading as their sender's, and whether it holds more than
// were given; NextSinceMS, the time of the first item not given, is the next page's --since. A
// page never ends inside a millisecond, so no item is given twice.
type Window struct {
	Team        paths.TeamID `json:"team"`
	Room        string       `json:"room"`
	SinceMS     int64        `json:"since_ms"`
	UntilMS     int64        `json:"until_ms"`
	Items       int          `json:"items"`
	LeftOut     int          `json:"left_out"`
	More        bool         `json:"more"`
	NextSinceMS *int64       `json:"next_since_ms"`
}

// Verified is one event re-fetched from the homeserver, with its full text and its hash.
type Verified struct {
	Team       paths.TeamID `json:"team"`
	ID         string       `json:"id"`
	Item       string       `json:"item"`
	From       string       `json:"from"`
	Room       string       `json:"room"`
	Text       string       `json:"text"`
	BodySHA256 string       `json:"body_sha256"`
	SentMS     int64        `json:"sent_ms"`
	// Human is whether the sender is a declared team human; Question is the question the event
	// names, `Q<n>`, `none` (this member's index holds it attached to none), or null when this
	// member cannot tell; Headline is that question's headline, else null (R10).
	Human    bool    `json:"human"`
	Question *string `json:"question"`
	Headline *string `json:"headline"`
	// Link says plainly where the event sits ("top-level, no reply link" for none, never a bare
	// empty value); Re is the event it answers and Thread the thread root it is in, each null for
	// none, with the first line of each where this member could read it; Fallback is whether Re
	// is only the fallback the client named for a thread reply.
	Link        string  `json:"link"`
	Re          *string `json:"re"`
	ReQuote     *string `json:"re_quote"`
	Thread      *string `json:"thread"`
	ThreadQuote *string `json:"thread_quote"`
	Fallback    bool    `json:"fallback"`
}

// More ends a recv or wait that stopped at the caps; its team is null, as it counts all teams.
type More struct {
	Pending int64
}

// MarshalJSON writes the more record with its null team.
func (m More) MarshalJSON() ([]byte, error) {
	return marshal(struct {
		Team    *paths.TeamID `json:"team"`
		Pending int64         `json:"pending"`
	}{nil, m.Pending})
}

// Team is one of the session's teams as status shows it.
type Team struct {
	Team     paths.TeamID `json:"team"`
	Name     string       `json:"name"`
	Handle   string       `json:"handle"`
	Role     string       `json:"role"`
	About    string       `json:"about"`
	Trust    string       `json:"trust"`
	Delivery string       `json:"delivery"`
	// Live is whether the socket delivers now: socket delivery with the session's socket, token
	// and transcript all told (issue 73: a seat can show online and pending while not live).
	Live bool `json:"live"`
	// LiveGap is the first fact socket delivery lacks to be live, absent once it is live and for a
	// delivery that is not socket (issue 134).
	LiveGap string `json:"live_gap,omitempty"`
	Pending int64  `json:"pending"`
	// Awaiting is how many items were written to the session's socket and await the delivery's
	// proof, which pending does not count (issue 97). Absent for none.
	Awaiting int64      `json:"awaiting,omitempty"`
	Down     bool       `json:"down"`
	Counts   TeamCounts `json:"counts"`
	// Problems are what is wrong with this seat's team and what to run, absent for none: a bad
	// bundle (the team is stopped) and a missing forge login (Plan 00282 Task 2.10).
	Problems []TeamProblem `json:"problems,omitempty"`
}

// TeamProblem is one thing wrong with a team's seat and the next step.
type TeamProblem struct {
	What string `json:"what"`
	Fix  string `json:"fix"`
}

// TeamCounts are a team's events this link judged and did not deliver, by why (SPEC-n3 LN5,
// UH1), since the link started.
type TeamCounts struct {
	Ignored int64 `json:"ignored"`
	Dropped int64 `json:"dropped"`
	// DroppedBy splits Dropped by its reason (A 7.6), an object, empty for none (issue #422):
	// the link log has each drop's id.
	DroppedBy map[string]int64 `json:"dropped_by"`
	Unheard   int64            `json:"unheard"`
	Gaps      int64            `json:"gaps"`
	Redacted  int64            `json:"redacted"`
	// SeenTwice is P9's count of items recv already showed when a missing delivery is found
	// later; n3e's proof sets it, and until then it is 0.
	SeenTwice int64 `json:"seen_twice"`
	// Unsent are queued sends the current roster refused at their post (n3d-D27).
	Unsent int64 `json:"unsent"`
	// HumanOverLimit are a team human's posts delivered past recv_per_sender_minute (A 11.1): a
	// human is not flood-limited, and the link log names each one.
	HumanOverLimit int64 `json:"human_over_limit"`
	// Deliveries are the deliveries that woke this member's session (each is one model turn),
	// and DeliveredItems the items they carried: items over deliveries is how many messages a
	// turn answers (Plan 00008 D5). A delivery of facts alone is not counted.
	Deliveries     int64 `json:"deliveries"`
	DeliveredItems int64 `json:"delivered_items"`
}

// MarshalJSON writes the counts with `dropped_by` an object, empty for no drop.
func (c TeamCounts) MarshalJSON() ([]byte, error) {
	type plain TeamCounts
	if c.DroppedBy == nil {
		c.DroppedBy = map[string]int64{}
	}
	return marshal(plain(c))
}

// Member is one member of a team. Presence is the homeserver's Matrix presence for the account
// as `status` read it (A 6.6: display, not liveness): online while its link's sync runs,
// unavailable then offline by the server's timers once it stops, offline at a clean end, and
// unknown when none is recorded or the read failed. Present is Presence online. Kit is the
// member's highest kit seen since the link started (Plan 00267 C7): null for one not seen, 0
// for an older kit, which posts no receipt, so its delivery cannot be confirmed.
type Member struct {
	Team     paths.TeamID `json:"team"`
	Handle   string       `json:"handle"`
	Role     string       `json:"role"`
	Present  bool         `json:"present"`
	Presence string       `json:"presence"`
	Kit      *int64       `json:"kit"`
	// Nickname is the label the roster gives the seat (Plan 00023), absent for none. The handle
	// stays the identity.
	Nickname string `json:"nickname,omitempty"`
}

// Room is one of a team's side rooms. Check names the failed check of an untrusted room, or the
// errcode of a refused join, else it is null; Uncounted is the questions room's count of this member's own questions and thread
// posts whose echo was not counted (QX3), null for any other room. RoomID is the room's Matrix id,
// null where the roster names no such room, and Server the team's server name: with a message's
// id they make its matrix.to link (issue #450).
type Room struct {
	Team      paths.TeamID `json:"team"`
	Purpose   string       `json:"purpose"`
	State     string       `json:"state"`
	Check     *string      `json:"check"`
	Uncounted *int64       `json:"uncounted"`
	RoomID    *string      `json:"room_id"`
	Server    string       `json:"server"`
}

// Runtime is the session's resident cost (B40).
type Runtime struct {
	Keeper KeeperCost `json:"keeper"`
	Link   LinkCost   `json:"link"`
	// Unusable is the session's counts of inputs the link could not use (B 2.7.2, 2.8).
	Unusable Unusable `json:"unusable"`
}

// Unusable counts the hook payloads that were not usable and the delivery slots that failed to
// render.
type Unusable struct {
	HookStdin int64 `json:"hook_stdin"`
	Render    int64 `json:"render"`
}

// KeeperCost is the keeper's resident cost.
type KeeperCost struct {
	RSSKiB  int64 `json:"rss_kib"`
	CPUMS   int64 `json:"cpu_ms"`
	Wakeups int64 `json:"wakeups"`
	FDs     int64 `json:"fds"`
	UptimeS int64 `json:"uptime_s"`
}

// LinkCost is the link's resident cost.
type LinkCost struct {
	RSSKiB   int64 `json:"rss_kib"`
	CPUMS    int64 `json:"cpu_ms"`
	Wakeups  int64 `json:"wakeups"`
	FDs      int64 `json:"fds"`
	Conns    int64 `json:"conns"`
	Restarts int64 `json:"restarts"`
	UptimeS  int64 `json:"uptime_s"`
}

// TeamFailed is one team's failure in a multi-team verb's answer (B 2.2.3).
type TeamFailed struct {
	Team paths.TeamID  `json:"team"`
	Exit term.ExitCode `json:"exit"`
	Code string        `json:"code"`
}

// TeamFailedOf is the team-failed record of a team's error; one no verb named is internal.
func TeamFailedOf(team paths.TeamID, err error) TeamFailed {
	if e, ok := errors.AsType[*exits.Error](err); ok {
		return TeamFailed{Team: team, Exit: e.Exit, Code: e.Code}
	}
	return TeamFailed{Team: team, Exit: exits.ExitInternal, Code: exits.CodeInternal}
}

// ReceiptNone is a Receipt's state while its addressee has posted no receipt of the item.
const ReceiptNone = "none"

// Receipt is one addressee's latest receipt of an item this member sent, as `teamchat status
// <event-id>` and `--all-open` show it (Plan 00267 C5, C7). State is delivered, held, bounced,
// recorded, or none while no receipt was heard; Reason is a held or bounced state's reason and
// AtMS the receipt's time, both null for none. Kit is the addressee's highest kit seen since
// the link started: null for one not seen, 0 for an older kit that posts no receipt. Confirmable
// is false only for no receipt from an older kit: the item was accepted, and its delivery
// cannot be confirmed.
type Receipt struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	To     string       `json:"to"`
	SentMS int64        `json:"sent_ms"`
	State  string       `json:"state"`
	Reason *string      `json:"reason"`
	// Cause is an unresolved reason's cause (proto.ForgeCauses), absent for any other receipt.
	Cause *string `json:"cause,omitempty"`
	// CauseText is Cause as a person reads it (proto.ForgeCauseText), absent with it.
	CauseText   *string `json:"cause_text,omitempty"`
	AtMS        *int64  `json:"at_ms"`
	Kit         *int64  `json:"kit"`
	Confirmable bool    `json:"confirmable"`
}

// Dropped is one entry of this member's drop ledger, as `teamchat dropped` lists it (Plan 00267
// C6): an item addressed to it that it dropped, in Room from From, sent at SentMS and dropped at
// AtMS for Reason. Bounce is whether the bounced receipt to its sender is still owed or was
// posted.
type Dropped struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	Room   string       `json:"room"`
	From   string       `json:"from"`
	SentMS int64        `json:"sent_ms"`
	AtMS   int64        `json:"at_ms"`
	Reason string       `json:"reason"`
	// Cause is an unresolved reason's cause (proto.ForgeCauses), absent for any other drop.
	Cause string `json:"cause,omitempty"`
	// CauseText is Cause as a person reads it (proto.ForgeCauseText), absent with it.
	CauseText string `json:"cause_text,omitempty"`
	Bounce    string `json:"bounce"`
}

// ForgeHeld is a ping addressed to this member whose forge check did not pass: it is held, not
// delivered, and checked again until UntilMS, then bounced to its sender (issue 128, ask 2).
// Ref is the reference it carries, `-` when this link no longer knows it. Cause is the check's
// cause (proto.ForgeCauses) and CauseText as a person reads it, both absent when the forge gave
// none.
type ForgeHeld struct {
	Team      paths.TeamID `json:"team"`
	ID        string       `json:"id"`
	From      string       `json:"from"`
	Ref       string       `json:"ref"`
	Cause     string       `json:"cause,omitempty"`
	CauseText string       `json:"cause_text,omitempty"`
	UntilMS   int64        `json:"until_ms"`
}

// Permalink is `teamchat permalink`'s record (Plan 00271 Task 2.6): message ID's matrix.to link,
// URL, in the team's Room (main, questions or reports) named by this member's record of it.
type Permalink struct {
	Team paths.TeamID `json:"team"`
	ID   string       `json:"id"`
	Room string       `json:"room"`
	URL  string       `json:"url"`
}

// Media is `teamchat media`'s record: the file of event ID's media, downloaded to Path, its
// SHA-256 in lower-case hex and its size in bytes as downloaded. Mime is the type the event
// declared, null when it declared none that reads as one; it is the sender's word, not checked
// against the bytes.
type Media struct {
	Team   paths.TeamID `json:"team"`
	ID     string       `json:"id"`
	Path   string       `json:"path"`
	SHA256 string       `json:"sha256"`
	Size   int64        `json:"size"`
	Mime   *string      `json:"mime"`
}

// Work is one row of this seat's work ledger, as `teamchat work` prints it (issue 74): its id,
// what it is, the seat that owns it, what it waits on, its next check, links and status (open,
// waiting or blocked; done for the row a done closed). Overdue is a row still open whose next
// check is past.
type Work struct {
	Team        paths.TeamID `json:"team"`
	ID          string       `json:"id"`
	What        string       `json:"what"`
	Owner       *string      `json:"owner"`
	WaitsOn     *string      `json:"waits_on"`
	NextCheckMS *int64       `json:"next_check_ms"`
	Links       List[string] `json:"links"`
	Status      string       `json:"status"`
	OpenedMS    int64        `json:"opened_ms"`
	UpdatedMS   int64        `json:"updated_ms"`
	Overdue     bool         `json:"overdue"`
}

// Version is `teamchat version`'s record: the binary's source digest and its record version.
type Version struct {
	Digest  string `json:"digest"`
	Records int    `json:"records"`
}

// Kind is the record kind.
func (Human) Kind() string { return KindHuman }

// Kind is the record kind.
func (Peer) Kind() string { return KindPeer }

// Kind is the record kind.
func (Mail) Kind() string { return KindMail }

// Kind is the record kind.
func (Ping) Kind() string { return KindPing }

// Kind is the record kind.
func (Timeout) Kind() string { return KindTimeout }

// Kind is the record kind.
func (Notice) Kind() string { return KindNotice }

// Kind is the record kind.
func (Fact) Kind() string { return KindFact }

// Kind is the record kind.
func (Outbox) Kind() string { return KindOutbox }

// Kind is the record kind.
func (Sent) Kind() string { return KindSent }

// Kind is the record kind.
func (Queued) Kind() string { return KindQueued }

// Kind is the record kind.
func (Pending) Kind() string { return KindPending }

// Kind is the record kind.
func (Question) Kind() string { return KindQuestion }

// Kind is the record kind.
func (Bump) Kind() string { return KindBump }

// Kind is the record kind.
func (Unattached) Kind() string { return KindUnattached }

// Kind is the record kind.
func (History) Kind() string { return KindHistory }

// Kind is the record kind.
func (Shape) Kind() string { return KindShape }

// Kind is the record kind.
func (Window) Kind() string { return KindWindow }

// Kind is the record kind.
func (Verified) Kind() string { return KindVerified }

// Kind is the record kind.
func (More) Kind() string { return KindMore }

// Kind is the record kind.
func (Team) Kind() string { return KindTeam }

// Kind is the record kind.
func (Member) Kind() string { return KindMember }

// Kind is the record kind.
func (Room) Kind() string { return KindRoom }

// Kind is the record kind.
func (Runtime) Kind() string { return KindRuntime }

// Kind is the record kind.
func (TeamFailed) Kind() string { return KindTeamFailed }

// Kind is the record kind.
func (Version) Kind() string { return KindVersion }

// Kind is the record kind.
func (Receipt) Kind() string { return KindReceipt }

// Kind is the record kind.
func (Dropped) Kind() string { return KindDropped }

// Kind is the record kind.
func (ForgeHeld) Kind() string { return KindForgeHeld }

// Kind is the record kind.
func (Permalink) Kind() string { return KindPermalink }

// Kind is the record kind.
func (Work) Kind() string { return KindWork }

// Kind is the record kind.
func (Media) Kind() string { return KindMedia }

func (Human) record()      {}
func (Peer) record()       {}
func (Mail) record()       {}
func (Ping) record()       {}
func (Timeout) record()    {}
func (Notice) record()     {}
func (Fact) record()       {}
func (Outbox) record()     {}
func (Sent) record()       {}
func (Queued) record()     {}
func (Pending) record()    {}
func (Question) record()   {}
func (Bump) record()       {}
func (Unattached) record() {}
func (History) record()    {}
func (Shape) record()      {}
func (Window) record()     {}
func (Verified) record()   {}
func (More) record()       {}
func (Team) record()       {}
func (Member) record()     {}
func (Room) record()       {}
func (Runtime) record()    {}
func (TeamFailed) record() {}
func (Version) record()    {}
func (Receipt) record()    {}
func (Dropped) record()    {}
func (ForgeHeld) record()  {}
func (Permalink) record()  {}
func (Work) record()       {}
func (Media) record()      {}

// marshal is v as compact JSON with no HTML escaping, so text reads as it was written.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// Encode is r as one JSON object, "kind" and "v" spliced before its fields, with no newline.
func Encode(r Record) ([]byte, error) {
	body, err := marshal(r)
	if err != nil {
		return nil, fmt.Errorf("encoding a %s record: %w", r.Kind(), err)
	}
	out := fmt.Appendf(nil, `{"kind":%q,"v":%d`, r.Kind(), RecordVersion)
	if len(body) > 2 {
		out = append(out, ',')
	}
	return append(out, body[1:]...), nil
}

// Write writes r as one line; a record that does not encode writes nothing.
func Write(w io.Writer, r Record) error {
	line, err := Encode(r)
	if err != nil {
		return err
	}
	_, err = w.Write(append(line, '\n'))
	return err
}

// TeamResult is one team's part of a multi-team verb: its records, or its error.
type TeamResult struct {
	Team    paths.TeamID
	Records []Record
	Err     error
}

const partialMessage exits.Template = "{} of {} teams failed; read the team-failed records"

// WriteTeams writes a multi-team verb's answer (CL4, B 2.2.3): each team's records in order, or
// its team-failed record. With every team well it is 0; with some failed it is 5 `partial`;
// with every team failed nothing succeeded, so it is the first failure's own exit and object.
func WriteTeams(stdout, stderr io.Writer, results []TeamResult) term.ExitCode {
	var failed []error
	for _, r := range results {
		recs := r.Records
		if r.Err != nil {
			failed = append(failed, r.Err)
			recs = []Record{TeamFailedOf(r.Team, r.Err)}
		}
		for _, rec := range recs {
			if err := Write(stdout, rec); err != nil {
				return exits.Write(stderr, err)
			}
		}
	}
	switch {
	case len(failed) == 0:
		return term.ExitOK
	case len(failed) == len(results):
		return exits.Write(stderr, failed[0])
	}
	return exits.Write(stderr, exits.New(exits.CodePartial, nil, partialMessage,
		exits.Count(int64(len(failed))), exits.Count(int64(len(results)))))
}
