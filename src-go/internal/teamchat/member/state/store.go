package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// MaxStore is the seat store's file cap (B 2.3.2): the list caps' sum, rounded up to the next
// 256 KiB (n3d-D1), so a list cap always fires first. The sum is n3d's lists, about 3.0 MB, and
// the questions room's, about 1.1 MB (SPEC-n3f 12.6, QX6), with Plan 00267's drop ledger and
// receipts owed, about 0.24 MB: 4.25 MiB.
const MaxStore = 17 * 256 << 10

// B 2.3.2's caps: entries per list, and bytes per entry as the store writes it (writtenSize).
const (
	capPending = 2048
	// sizeLedger holds a TIMEOUT item keyed on the longest localpart (432 bytes) and a ping
	// item with its verb (n3d-D30); B's 320 holds neither. sizePending holds those and a relayed
	// HUMAN item with its account (A 10.6), its largest entry.
	sizePending    = 464
	pendingReserve = 256 // the last entries of pending, which only HUMAN and TIMEOUT items use
	capLedger      = 1024
	sizeLedger     = 448
	sizePing       = 3 << 10
	capReceipts    = 1024
	sizeReceipt    = 80
	capAwaiting    = 32
	sizeAwaiting   = 2252 // 2.2 KiB
	capMissed      = 16
	sizeMissed     = 640
	// n3d-D1: a send in flight carries its content, so B's 64 of 128 bytes are 32 of 20 KiB.
	sizeSending = 20 << 10
	// maxSendContent is A 11.2's cap on a composed content.
	maxSendContent = 16384
	// n3d-D24: one 60 s window at the limits' maxima allows 90 sends.
	capGateKeys = 96
	sizeGateKey = 96
	// Plan 00267 C6: the drop ledger, an entry its longest sender and reason; and the receipts
	// owed (C2), an entry a receipt to every id one may name.
	capDrops     = 256
	sizeDrop     = 320
	capOutgoing  = 128
	sizeOutgoing = 1200

	// capReports is the report limit's upper bound (n3f-D6); capRemindLate the cap on questions
	// not closed, since each number is an open question (n3f-D11).
	capReports    = 60
	capRemindLate = proto.MaxOpenQuestions

	maxNextBatch = 1024
	// maxFloorIDs bounds the events of one millisecond a floor names; 128 keeps the caps'
	// sum, with a relayed pending item's account and question, under the 4 MiB file cap.
	maxFloorIDs       = 128
	maxTranscriptPath = 1024
	// maxUserID is A4's bound on a user id, which the entry sizes assume.
	maxUserID = 128
)

// The send caps the store holds, which the engine refuses a send at before it reaches the store:
// pings awaiting answers in the outbox (B 2.3.2), a ping's addressees (n3d-D5) and sends in
// flight (n3d-D1).
const (
	MaxPings       = 256
	MaxPingTargets = 16
	MaxSending     = 32
)

const (
	storeFile = "store.json"
	keyOutbox = "outbox"
)

// listCap is one list's cap: its name, where it is, how many entries and how large each as
// written, and its entries in a store.
type listCap struct {
	name        string
	path        []string
	count, size int
	entries     func(s *Store) []any
}

// listCaps are every capped list of the store.
var listCaps = []listCap{
	{"pending", []string{"pending"}, capPending, sizePending, func(s *Store) []any { return anys(s.Pending) }},
	{"awaiting", []string{"awaiting"}, capAwaiting, sizeAwaiting, func(s *Store) []any { return anys(s.Awaiting) }},
	{"missed", []string{"missed"}, capMissed, sizeMissed, func(s *Store) []any { return anys(s.Missed) }},
	{"ledger", []string{"ledger"}, capLedger, sizeLedger, func(s *Store) []any { return anys(s.Ledger) }},
	{"receipts", []string{"receipts"}, capReceipts, sizeReceipt, func(s *Store) []any { return anys(s.Receipts) }},
	{"pings", []string{keyOutbox, "pings"}, MaxPings, sizePing, func(s *Store) []any { return anys(s.Outbox.Pings) }},
	{"sending", []string{keyOutbox, "sending"}, MaxSending, sizeSending, func(s *Store) []any { return anys(s.Outbox.Sending) }},
	{"gate keys", []string{keyOutbox, "gate", "recent"}, capGateKeys, sizeGateKey, func(s *Store) []any { return anys(s.Outbox.Gate.Recent) }},
	{"drops", []string{"drops"}, capDrops, sizeDrop, func(s *Store) []any { return anys(s.Drops) }},
	{"outgoing", []string{"outgoing"}, capOutgoing, sizeOutgoing, func(s *Store) []any { return anys(s.Outgoing) }},
}

// The closed sets of the store's string fields.
const (
	WrittenUnknown = "unknown"
	WrittenYes     = "yes"

	SendText   = "text"
	SendPing   = "ping"
	SendNotice = "notice"
	SendReport = "report"
	// The coordinator's questions posts (A 10.2-10.4): a question, a thread post (a link-back
	// too) and the retitle edit of its own question.
	SendQuestion = "question"
	SendThread   = "thread"
	SendRetitle  = "retitle"

	NoticeLeft         = "left"
	NoticeDisconnected = "disconnected"
	NoticeNone         = "none"

	StateAttempted = "attempted"
	StateSent      = "sent"
	StateSkipped   = "skipped"

	ReasonRestart      = "restart"
	ReasonLaunchFailed = "launch-failed"
)

var (
	storeRooms  = []string{proto.PurposeMain, proto.PurposeReports, proto.PurposeQuestions}
	storeItems  = []string{records.KindHuman, records.KindPeer, records.KindPing, records.KindNotice, records.KindTimeout}
	sendKinds   = []string{SendText, SendPing, SendNotice, SendReport, SendQuestion, SendThread, SendRetitle}
	endReasons  = []string{"exit", "logout", "other"}
	noneReasons = []string{ReasonRestart, ReasonLaunchFailed}
	nonceRe     = regexp.MustCompile(`^[0-9a-f]{8}$`)
	txnRe       = regexp.MustCompile(`^tc[0-9a-f]{32}$`)
	sha256Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	syncTokenRe = regexp.MustCompile(`^[\x21-\x7e]+$`)
)

// Store is a seat's store.json (B 2.3.2), the link's one snapshot of the seat's state.
type Store struct {
	V        int          `json:"v"`
	Team     paths.TeamID `json:"team"`
	Seat     string       `json:"seat"`
	UserID   string       `json:"user_id"`
	Sync     Sync         `json:"sync"`
	Pending  []Pending    `json:"pending"`
	Awaiting []Awaiting   `json:"awaiting"`
	Missed   []Missed     `json:"missed"`
	Ledger   []Ledger     `json:"ledger"`
	Receipts []Receipt    `json:"receipts"`
	// Drops and Outgoing are absent while empty, so a store a link before them wrote still reads.
	Drops    []Drop     `json:"drops,omitempty"`
	Outgoing []Outgoing `json:"outgoing,omitempty"`
	Outbox   Outbox     `json:"outbox"`
	// Questions is the room's question index, null for a seat with none (SPEC-n3f QX5).
	Questions *proto.QuestionsState `json:"questions"`
	// RemindedMS is the latest due time this seat has reminded; RemindLate the open questions a
	// build or catch-up found below it (n3f-D11).
	RemindedMS int64    `json:"reminded_ms"`
	RemindLate []int64  `json:"remind_late"`
	Run        StoreRun `json:"run"`
}

// Sync is the sync position, its restore epoch and the room floors.
type Sync struct {
	NextBatch    string           `json:"next_batch"`
	Fresh        bool             `json:"fresh"`
	RestoreEpoch int64            `json:"restore_epoch"`
	FloorMS      map[string]int64 `json:"floor_ms"`
	// FloorIDs are, per room, the events at its floor_ms already taken; a room absent here has
	// every event at its floor_ms taken (Floor).
	FloorIDs map[string][]string `json:"floor_ids,omitempty"`
}

// Pending is an item the store owes.
type Pending struct {
	ID       string  `json:"id"`
	Room     string  `json:"room"`
	Item     string  `json:"item"`
	SentMS   int64   `json:"sent_ms"`
	From     string  `json:"from"`
	Repeat   bool    `json:"repeat"`
	Held     bool    `json:"held"`
	Restored bool    `json:"restored"`
	Handed   *string `json:"handed"`
	// Verb is the ping's verb for an item "ping", null otherwise (n3d-D30).
	Verb *string `json:"verb"`
	// RelayedBy and Q are a relayed HUMAN item's account (A 10.6): the localpart of the
	// coordinator that relayed the post, on the team's server, and the question it attached
	// the post to; absent on every other item. The localpart, not the user id, keeps the entry
	// within sizePending.
	RelayedBy string `json:"relayed_by,omitempty"`
	Q         int64  `json:"q,omitempty"`
	// NotBefore and HeldWhy are an agent item held by a limit until its next free time (Plan
	// 00267 C3): rule 10's rate or the delivery budget; or held for a recheck after a transient
	// forge answer (Task 3.2), `unresolved` or `forge-rate`, which the item is never shown
	// before. Absent on every other item, so they fit sizePending beside the agent's largest
	// item, and a store an older link wrote reads.
	NotBefore int64  `json:"not_before,omitempty"`
	HeldWhy   string `json:"held_why,omitempty"`
	// Late is an item judged stale on replay, delivered marked late (Plan 00267 Task 3.2);
	// never a TIMEOUT, which the link makes itself.
	Late bool `json:"late,omitempty"`
	// Redelivered is a dropped item the member put back with `dropped --redeliver` (Plan 00267
	// C6): its room's floor, which passed it at the drop, never covers it at its rejudge.
	Redelivered bool `json:"redelivered,omitempty"`
}

// validHold is a hold on an agent item alone, its time and its limit (or forge recheck)
// together.
func validHold(p Pending) bool {
	if p.NotBefore == 0 && p.HeldWhy == "" {
		return true
	}
	why := p.HeldWhy == proto.ReasonRate || p.HeldWhy == proto.ReasonBudget || proto.ForgeHeld(p.HeldWhy)
	return !reserved(p.Item) && validMS(p.NotBefore) && p.NotBefore > 0 && why
}

// ForgeHeld is whether p waits for a forge recheck (Plan 00267 Task 3.2): it is shown only once
// the forge proves it.
func (p Pending) ForgeHeld() bool { return proto.ForgeHeld(p.HeldWhy) }

// OfQuestionsSync is whether p is an item of the questions room's own sync, which a member that
// no longer coordinates the room drops with it (QS9). A relayed item is not: it is a delivery
// of the main room's relay, owed to this member whatever its role, and dropping it would lose
// the human's answer, since main's floor is past the relay.
func (p Pending) OfQuestionsSync() bool {
	return p.Room == proto.PurposeQuestions && p.RelayedBy == ""
}

// Relay is a relayed item's account as the relay check gave it, nil for an item not relayed.
func (p Pending) Relay(server string) *proto.Relayed {
	if p.RelayedBy == "" {
		return nil
	}
	return &proto.Relayed{By: proto.UserID(p.RelayedBy, server), Q: p.Q}
}

// validRelay is a relay account on a HUMAN item of the questions room alone, by an agent of the
// team's server, on a question number A 7.3 allows; both keys or neither.
func validRelay(p Pending, server string) bool {
	if p.RelayedBy == "" {
		return p.Q == 0
	}
	id := proto.UserID(p.RelayedBy, server)
	return p.Room == proto.PurposeQuestions && p.Item == records.KindHuman && p.Q >= 1 && p.Q <= proto.MaxQuestionN &&
		validUser(id, server) && proto.ClassifyUserID(id, server) == proto.IDAgent
}

// Awaiting is a delivery whose proof is not settled.
type Awaiting struct {
	Nonce      string         `json:"nonce"`
	IDs        []string       `json:"ids"`
	Transcript TranscriptMark `json:"transcript"`
	AtMS       int64          `json:"at_ms"`
	Written    string         `json:"written"`
	StopMS     *int64         `json:"stop_ms"`
}

// TranscriptMark is a transcript and its size before a delivery was written.
type TranscriptMark struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
}

// Missed is a delivery declared missing, watched for a late find.
type Missed struct {
	Nonce  string   `json:"nonce"`
	IDs    []string `json:"ids"`
	Offset int64    `json:"offset"`
	AtMS   int64    `json:"at_ms"`
}

// Ledger is a delivered item.
type Ledger struct {
	ID     string  `json:"id"`
	Room   string  `json:"room"`
	Item   string  `json:"item"`
	Thread *string `json:"thread"`
	From   string  `json:"from"`
	AtMS   int64   `json:"at_ms"`
	// Verb is the ping's verb for an item "ping", null otherwise (n3d-D30).
	Verb *string `json:"verb"`
}

// Receipt is a read receipt still to send.
type Receipt struct {
	ID   string `json:"id"`
	Room string `json:"room"`
}

// The bounce of a drop: none owed, owed and queued in Outgoing, or posted.
const (
	BounceNone = "none"
	BounceOwed = "owed"
	BounceSent = "sent"
)

var bounceStates = []string{BounceNone, BounceOwed, BounceSent}

// Drop is an addressed event this member dropped or lost (C6 of Plan 00267): what `teamchat
// dropped` lists, and whether its bounce is owed or went.
type Drop struct {
	ID     string `json:"id"`
	Room   string `json:"room"`
	From   string `json:"from"`
	SentMS int64  `json:"sent_ms"`
	Reason string `json:"reason"`
	AtMS   int64  `json:"at_ms"`
	Bounce string `json:"bounce"`
}

// Outgoing is a `teamchat.receipt` this member owes (C2): queued in the write that decided it,
// so a restart still sends it. Reason is "" for a state that takes none.
type Outgoing struct {
	Of     string   `json:"of"`
	To     []string `json:"to"`
	State  string   `json:"state"`
	Reason string   `json:"reason"`
	AtMS   int64    `json:"at_ms"`
}

// Receipt is the receipt o posts.
func (o Outgoing) Receipt() proto.Receipt {
	return proto.Receipt{Of: o.Of, To: slices.Clone(o.To), State: o.State, Reason: o.Reason, At: o.AtMS}
}

// Txn is o's transaction id: the same for the same item, state and reason at every try and
// after a restart, so the homeserver takes the receipt once.
func (o Outgoing) Txn() string {
	sum := sha256.Sum256([]byte(o.Of + "\x00" + o.State + "\x00" + o.Reason))
	return "tc" + hex.EncodeToString(sum[:16])
}

// same is whether o and x are one receipt: its item, state and reason.
func (o Outgoing) same(x Outgoing) bool {
	return o.Of == x.Of && o.State == x.State && o.Reason == x.Reason
}

// Outbox is the sends: pings awaiting answers, sends in flight, the send gate, and the event
// id of the last send recorded as posted (null for none), which bounds a recovery's search
// (n3d-D4).
type Outbox struct {
	Pings    []Ping    `json:"pings"`
	Sending  []Sending `json:"sending"`
	Gate     Gate      `json:"gate"`
	LastSent *string   `json:"last_sent"`
	// Reports are the times of the reports of the last 3600 s (n3f-D6).
	Reports []int64 `json:"reports"`
	// QuestionsUnechoed is the event id of the coordinator's last questions post that is posted
	// and not yet folded, or null (QX3).
	QuestionsUnechoed *string `json:"questions_unechoed"`
	// QuestionsUncounted counts the own questions posts this term whose echo was not counted and
	// the hook lines said about them (QX3).
	QuestionsUncounted Uncounted `json:"questions_uncounted"`
	// QuestionsHandover is true while the line that a promotion's questions index is ready is
	// owed (QX1).
	QuestionsHandover bool `json:"questions_handover"`
}

// Folded is a write that folds the questions room's events ids (QX3): the own post awaiting
// its echo is echoed when ids holds it, and uncounted own echoes raise the count.
func (o *Outbox) Folded(ids []string, uncounted int64) {
	if o.QuestionsUnechoed != nil && slices.Contains(ids, *o.QuestionsUnechoed) {
		o.QuestionsUnechoed = nil
	}
	o.QuestionsUncounted.Count += uncounted
}

// Uncounted is the own questions posts whose echo was not counted, and how many of them have
// had their hook line said.
type Uncounted struct {
	Count int64 `json:"count"`
	Said  int64 `json:"said"`
}

// Ping is a sent ping awaiting its answers; Answered and Reported index into To.
type Ping struct {
	ID       string   `json:"id"`
	Verb     string   `json:"verb"`
	Ref      *string  `json:"ref"`
	To       []string `json:"to"`
	SentMS   int64    `json:"sent_ms"`
	DueMS    int64    `json:"due_ms"`
	Answered []int    `json:"answered"`
	Reported []int    `json:"reported"`
}

// Sending is a send whose transaction id is chosen and whose answer has not arrived, with what
// a restarted link re-sends it with (n3d-D1).
type Sending struct {
	Txn  string `json:"txn"`
	Room string `json:"room"`
	Kind string `json:"kind"`
	// SinceMS is the wall time of the charge.
	SinceMS int64 `json:"since_ms"`
	// Type is the event type, m.room.message.
	Type string `json:"type"`
	// Content is the composed content: a strict object of at most 16384 bytes (A 11.2).
	Content json.RawMessage `json:"content"`
	// Tried is a PUT that may have reached the server (n3d-D4).
	Tried bool `json:"tried"`
	// Ping is set for a ping whose verb expects an answer, else null.
	Ping *SendingPing `json:"ping"`
}

// SendingPing is what the outbox needs of an answer-expecting ping once it is posted.
type SendingPing struct {
	Verb string   `json:"verb"`
	Ref  *string  `json:"ref"`
	To   []string `json:"to"`
	// TimeoutMS is ack_timeout_s or halt_ack_timeout_s at the charge.
	TimeoutMS int64 `json:"timeout_ms"`
}

// Gate is the send gate: proto.Bucket's integer credit and the recent duplicate keys.
type Gate struct {
	Credit int64     `json:"credit"`
	AtMS   int64     `json:"at_ms"`
	Recent []GateKey `json:"recent"`
}

// GateKey is the SHA-256 of a duplicate key sent at AtMS.
type GateKey struct {
	Key  string `json:"key"`
	AtMS int64  `json:"at_ms"`
}

// StoreRun is the run that holds or last held the seat; Ended is null while it holds it.
type StoreRun struct {
	ID        paths.RunID `json:"id"`
	StartedMS int64       `json:"started_ms"`
	Ended     *RunEnd     `json:"ended"`
}

// RunEnd is the run's end notice (B 2.11).
type RunEnd struct {
	Notice string  `json:"notice"`
	Reason *string `json:"reason"`
	State  string  `json:"state"`
	Txn    *string `json:"txn"`
	AtMS   int64   `json:"at_ms"`
}

// NewStore is a fresh store for userID's seat of team: no position yet, every list empty. The
// seat is the handle's; a user id that is no agent's leaves it empty, which no write accepts.
func NewStore(team paths.TeamID, userID string, run StoreRun, gate Gate) Store {
	seat := ""
	if h, ok := proto.AgentHandle(userID, paths.ServerName(team)); ok {
		seat = h.Seat
	}
	gate.Recent = []GateKey{}
	return Store{
		V: Version, Team: team, Seat: seat, UserID: userID,
		Sync:    Sync{Fresh: true, FloorMS: map[string]int64{}},
		Pending: []Pending{}, Awaiting: []Awaiting{}, Missed: []Missed{}, Ledger: []Ledger{}, Receipts: []Receipt{},
		Outbox:     Outbox{Pings: []Ping{}, Sending: []Sending{}, Gate: gate, Reports: []int64{}},
		RemindLate: []int64{},
		Run:        run,
	}
}

// DecodeStore reads a store strictly, with every cap (MS1).
func DecodeStore(data []byte) (Store, error) {
	var s Store
	if err := decodeStrict(storeFile, data, MaxStore, &s, func(c *rules) { s.check(c) }); err != nil {
		return Store{}, err
	}
	return s, nil
}

func (s *Sync) check(c *rules) {
	c.need(s.Fresh == (s.NextBatch == ""), "next_batch is set exactly when the store is not fresh")
	c.need(s.NextBatch == "" || len(s.NextBatch) <= maxNextBatch && syncTokenRe.MatchString(s.NextBatch), "next_batch is not a sync token")
	c.need(s.RestoreEpoch >= 0 && s.FloorMS != nil, "restore_epoch is negative, or floor_ms is not an object")
	for room, floor := range s.FloorMS {
		c.need(slices.Contains(storeRooms, room) && validMS(floor), "floor_ms holds an unknown room or a floor that is not a time")
	}
	for room, ids := range s.FloorIDs {
		_, floored := s.FloorMS[room]
		c.need(floored && ids != nil && len(ids) <= maxFloorIDs && !slices.ContainsFunc(ids, func(id string) bool { return !proto.ValidEventID(id) }),
			"floor_ids holds a room with no floor_ms, too many ids, or one that is not an event id")
	}
}

func (a *Awaiting) check(c *rules) {
	c.need(nonceRe.MatchString(a.Nonce) && itemIDs(a.IDs) && validMS(a.AtMS), "an awaiting entry is not well formed")
	c.need(validTranscript(a.Transcript.Path) && a.Transcript.Offset >= 0, "an awaiting entry's transcript is not an absolute .jsonl path and an offset")
	c.need((a.Written == WrittenUnknown || a.Written == WrittenYes) && (a.StopMS == nil || validMS(*a.StopMS)), "an awaiting entry's written or stop_ms is not well formed")
}

func (o *Outbox) check(c *rules, server string) {
	c.need(o.Pings != nil && o.Sending != nil && o.Gate.Recent != nil && o.Reports != nil, "an outbox list is not a list")
	ids := make([]string, 0, len(o.Pings))
	for _, p := range o.Pings {
		p.check(c, server)
		ids = append(ids, p.ID)
	}
	c.need(distinct(ids), "the outbox holds a ping id twice")
	c.need(o.LastSent == nil || proto.ValidEventID(*o.LastSent), "last_sent is not an event id")
	for _, s := range o.Sending {
		s.check(c, server)
	}
	c.need(o.Gate.Credit >= 0 && validMS(o.Gate.AtMS), "the gate's credit is negative or its time is not a time")
	for _, k := range o.Gate.Recent {
		c.need(sha256Re.MatchString(k.Key) && validMS(k.AtMS), "a gate key is not a SHA-256 and a time")
	}
	o.checkQuestionsRoom(c)
}

// checkQuestionsRoom holds the outbox's keys of the questions room well formed: the report times
// (n3f-D6), the last questions post not yet folded and the own questions posts not counted
// (QX3). said counts the lines said about them, so it is never past count.
func (o *Outbox) checkQuestionsRoom(c *rules) {
	c.need(len(o.Reports) <= capReports, fmt.Sprintf("reports holds more than %d entries", capReports))
	for _, ms := range o.Reports {
		c.need(validMS(ms), "a report time is not a time")
	}
	c.need(o.QuestionsUnechoed == nil || proto.ValidEventID(*o.QuestionsUnechoed), "questions_unechoed is not an event id")
	u := o.QuestionsUncounted
	c.need(u.Said >= 0 && u.Said <= u.Count, "questions_uncounted is not counts with said at most count")
}

// ErrTooLarge is a send in flight whose entry, as the store writes it, is over its size: a
// content within A's 16384 bytes whose `<`, `>`, `&`, U+2028 or U+2029 make it larger in the
// file than a send in flight may be (n3d-D1).
var ErrTooLarge = errors.New("state: a send in flight is larger than the store holds")

// Fits is nil when s's entry, as the store writes it, is within a send in flight's size, and
// ErrTooLarge when it is not: the store's own rule (checkLists), asked before the charge.
func (s *Sending) Fits() error {
	n, err := writtenSize(s)
	if err != nil {
		return fmt.Errorf("state: size a send in flight: %w", err)
	}
	if n > sizeSending {
		return ErrTooLarge
	}
	return nil
}

func (s *Sending) check(c *rules, server string) {
	c.need(txnRe.MatchString(s.Txn) && slices.Contains(storeRooms, s.Room) && slices.Contains(sendKinds, s.Kind) &&
		validMS(s.SinceMS) && s.Type == proto.MessageType, "a send in flight is not well formed")
	content, err := proto.Parse(s.Content)
	c.need(err == nil && content.Kind() == proto.KindObject && content.Size() <= maxSendContent,
		fmt.Sprintf("a send in flight's content is not an object of at most %d bytes", maxSendContent))
	if s.Ping != nil {
		c.need(s.Kind == SendPing, "a send in flight that is not a ping has a ping")
		s.Ping.check(c, server)
	}
}

func (p *SendingPing) check(c *rules, server string) {
	rule, known := proto.Verbs[p.Verb]
	c.need(known && rule.ExpectsAnswer && p.TimeoutMS > 0, "a send in flight's ping is not an answer-expecting ping")
	ref := p.Ref != nil && validRef(*p.Ref)
	c.need(ref && rule.Ref != proto.Forbidden || p.Ref == nil && rule.Ref != proto.Required, "a send in flight's ref is not as its verb needs")
	c.need(len(p.To) >= 1 && len(p.To) <= MaxPingTargets && distinct(p.To) && !slices.ContainsFunc(p.To, func(id string) bool { return !validUser(id, server) }),
		fmt.Sprintf("a send in flight's ping is not to 1 to %d distinct users of the team's server", MaxPingTargets))
}

// validVerb is a verb exactly for an item "ping", and then one of A 8.1's (n3d-D30).
func validVerb(item string, verb *string) bool {
	if verb == nil {
		return item != records.KindPing
	}
	_, known := proto.Verbs[*verb]
	return item == records.KindPing && known
}

func (p *Ping) check(c *rules, server string) {
	rule, known := proto.Verbs[p.Verb]
	c.need(proto.ValidEventID(p.ID) && known && rule.ExpectsAnswer && validMS(p.SentMS) && p.SentMS <= p.DueMS && validMS(p.DueMS), "a ping is not well formed")
	ref := p.Ref != nil && validRef(*p.Ref)
	c.need(ref && rule.Ref != proto.Forbidden || p.Ref == nil && rule.Ref != proto.Required, "a ping's ref is not as its verb needs")
	c.need(len(p.To) >= 1 && len(p.To) <= MaxPingTargets && distinct(p.To), fmt.Sprintf("a ping is not to 1 to %d distinct ids", MaxPingTargets))
	for _, id := range p.To {
		c.need(validUser(id, server), "a ping's target is not a user of the team's server")
	}
	c.need(indexes(p.Answered, len(p.To)) && indexes(p.Reported, len(p.To)), "a ping's answered or reported are not ascending indexes into to")
}

func (r *StoreRun) check(c *rules) {
	c.need(validMS(r.StartedMS), "run.started_ms is not a time")
	e := r.Ended
	if e == nil {
		return
	}
	c.need(validMS(e.AtMS), "run.ended.at_ms is not a time")
	if e.Notice == NoticeNone {
		c.need(e.Reason != nil && slices.Contains(noneReasons, *e.Reason) && e.State == StateSkipped && e.Txn == nil, "a run that posts nothing is a skipped restart or launch failure with no txn")
		return
	}
	c.need(e.Notice == NoticeLeft || e.Notice == NoticeDisconnected, "run.ended.notice is not left, disconnected or none")
	c.need(e.Reason == nil || slices.Contains(endReasons, *e.Reason), "run.ended.reason is not exit, logout, other or null")
	c.need((e.State == StateAttempted || e.State == StateSent) && e.Txn != nil && txnRe.MatchString(*e.Txn), "run.ended is not attempted or sent with its txn")
}

// reserved is an item kind that may use the reserve of pending.
func reserved(item string) bool { return item == records.KindHuman || item == records.KindTimeout }

func validRef(s string) bool {
	_, ok := proto.ParseRef(s)
	return ok
}

// validUser is a user id on server (an agent, a human, the admin or a reserved account),
// within A4's bound.
func validUser(id, server string) bool {
	return len(id) <= maxUserID && proto.ClassifyUserID(id, server) != proto.IDNone
}

const reminderRule = "a reminder's key, `~humans`, is on a TIMEOUT in the questions room alone"

// reminderPlaced is whether an item with this id, room and kind keeps to A 10.5: a key that ends
// `~humans` (proto.ReminderKey) belongs to a TIMEOUT in the questions room, and only to it.
func reminderPlaced(id, room, item string) bool {
	if !strings.HasSuffix(id, "~"+proto.HumansWord) {
		return true
	}
	return room == proto.PurposeQuestions && item == records.KindTimeout
}

// validItemID is an item's id: an event id, or a TIMEOUT's key (proto.TimeoutKey) naming the
// silent addressee, or humans for a reminder (proto.ReminderKey).
func validItemID(id string) bool {
	event, local, timeout := strings.Cut(id, "~")
	if !timeout {
		return proto.ValidEventID(id)
	}
	_, handle := proto.ParseHandle(local)
	return proto.ValidEventID(event) && (handle || proto.ValidHumanName(local) || local == proto.HumansWord)
}

// validPendingID is a pending item's id: a TIMEOUT's key exactly for a TIMEOUT.
func validPendingID(id, item string) bool {
	return validItemID(id) && strings.Contains(id, "~") == (item == records.KindTimeout)
}

func itemIDs(ids []string) bool {
	return len(ids) > 0 && distinct(ids) && !slices.ContainsFunc(ids, func(id string) bool { return !validItemID(id) })
}

func distinct(ss []string) bool {
	sorted := slices.Clone(ss)
	slices.Sort(sorted)
	return len(slices.Compact(sorted)) == len(ss)
}

// indexes is a non-null, strictly ascending list of indexes below n.
func indexes(ix []int, n int) bool {
	if ix == nil {
		return false
	}
	for i, x := range ix {
		if x < 0 || x >= n || i > 0 && x <= ix[i-1] {
			return false
		}
	}
	return true
}

// ErrFull is a store list with no room for the entry an operation would add (B 2.3.2: the
// operation is refused loudly, never dropped).
var ErrFull = errors.New("state: a store list is full")

// FullError names the full list.
type FullError struct {
	List string
}

func (e *FullError) Error() string { return "state: the store's " + e.List + " list is full" }

// Is makes errors.Is(err, ErrFull) match.
func (e *FullError) Is(target error) bool { return target == ErrFull }

// grow appends item to *list unless it already holds limit entries.
func grow[T any](list *[]T, item T, limit int, name string) error {
	if len(*list) >= limit {
		return &FullError{List: name}
	}
	*list = append(*list, item)
	return nil
}

// roll appends item, dropping the oldest entries past limit.
func roll[T any](list []T, item T, limit int) []T {
	list = append(list, item)
	if len(list) > limit {
		list = slices.Delete(list, 0, len(list)-limit)
	}
	return list
}

// AddPending owes p. Agent items stop at the cap less the reserve, so a burst of agent
// traffic never stops human delivery; HUMAN and TIMEOUT items may use the whole cap.
func (s *Store) AddPending(p Pending) error {
	limit := capPending - pendingReserve
	if reserved(p.Item) {
		limit = capPending
	}
	return grow(&s.Pending, p, limit, "pending")
}

// AddAwaiting records a delivery being written.
func (s *Store) AddAwaiting(a Awaiting) error {
	return grow(&s.Awaiting, a, capAwaiting, "awaiting")
}

// AddReceipt queues a read receipt.
func (s *Store) AddReceipt(r Receipt) error { return grow(&s.Receipts, r, capReceipts, "receipts") }

// ReceiptRoom is whether the read receipt queue holds n more receipts beside one for each HUMAN
// item handed to an awaiting delivery or watched as missed, whose proof may still come (Plan
// 00267 Task 2.3): a delivery that would leave a proof no room is refused before it goes, so
// none is lost. An item a recv took is settled by its ack, which owes no receipt.
func (s *Store) ReceiptRoom(n int) bool {
	owed := 0
	for _, p := range s.Pending {
		awaiting := p.Handed != nil && slices.ContainsFunc(s.Awaiting, func(a Awaiting) bool { return a.Nonce == *p.Handed })
		if p.Item == records.KindHuman && (awaiting || s.missed(p)) {
			owed++
		}
	}
	return len(s.Receipts)+owed+n <= capReceipts
}

// AddPing records a sent ping.
func (s *Store) AddPing(p Ping) error { return grow(&s.Outbox.Pings, p, MaxPings, "pings") }

// AddSending records a send in flight.
func (s *Store) AddSending(x Sending) error {
	return grow(&s.Outbox.Sending, x, MaxSending, "sending")
}

// AddGateKey records a duplicate key in the gate.
func (s *Store) AddGateKey(k GateKey) error {
	return grow(&s.Outbox.Gate.Recent, k, capGateKeys, "gate keys")
}

// LedgerOf is the ledger entry of pending item p delivered at atMS: every field of p the ledger
// keeps, a ping's verb among them (n3d-D30). It is the one way an entry is built outside this
// package (project_ledger_built_by_hand), so no caller can drop a field the check requires.
func LedgerOf(p Pending, atMS int64) Ledger {
	return Ledger{ID: p.ID, Room: p.Room, Item: p.Item, From: p.From, AtMS: atMS, Verb: p.Verb}
}

// AddLedger records a delivered item; the oldest is dropped past the cap.
func (s *Store) AddLedger(l Ledger) { s.Ledger = roll(s.Ledger, l, capLedger) }

// AddMissed records a delivery declared missing; the oldest is dropped past the cap.
func (s *Store) AddMissed(m Missed) { s.Missed = roll(s.Missed, m, capMissed) }

// AddDrop records a drop in the ledger, once per event. A full ledger forgets its oldest drop
// whose bounce is not owed, and refuses the drop loudly when every entry still owes one: an
// owed bounce is never lost.
func (s *Store) AddDrop(d Drop) error {
	if slices.ContainsFunc(s.Drops, func(x Drop) bool { return x.ID == d.ID }) {
		return nil
	}
	if len(s.Drops) >= capDrops {
		i := slices.IndexFunc(s.Drops, func(x Drop) bool { return x.Bounce != BounceOwed })
		if i < 0 {
			return &FullError{List: "drops"}
		}
		s.Drops = slices.Delete(s.Drops, i, i+1)
	}
	s.Drops = append(s.Drops, d)
	return nil
}

// AddOutgoing queues a receipt owed, once; a full queue refuses it loudly.
func (s *Store) AddOutgoing(o Outgoing) error {
	if slices.ContainsFunc(s.Outgoing, o.same) {
		return nil
	}
	return grow(&s.Outgoing, o, capOutgoing, "outgoing")
}

// Delivered is the delivered receipt pending item p owes at its proof, at atMS (Plan 00267 Task
// 4.1), false for none.
// A HUMAN item's receipt is its m.read, a TIMEOUT is the link's own, and the admin's items are
// software's, so none of these owes one; nor does this member's own item.
func (s *Store) Delivered(p Pending, atMS int64) (Outgoing, bool) {
	if !agentItem(p) || p.From == s.UserID || p.From == proto.AdminID(paths.ServerName(s.Team)) {
		return Outgoing{}, false
	}
	return Outgoing{Of: p.ID, To: []string{p.From}, State: proto.ReceiptDelivered, AtMS: atMS}, true
}

// Recorded is the recorded receipt the answer id from sender from owes, at atMS (Plan 00267 row
// 37): an answer to an own ping recorded and not shown. False for the admin's event or this
// member's own.
func (s *Store) Recorded(id, from string, atMS int64) (Outgoing, bool) {
	if from == s.UserID || from == proto.AdminID(paths.ServerName(s.Team)) {
		return Outgoing{}, false
	}
	return Outgoing{Of: id, To: []string{from}, State: proto.ReceiptRecorded, AtMS: atMS}, true
}

// Lost is the drop of pending item p, lost after the judge delivered it (Plan 00267 C2: render,
// rejudge, removal, redaction), at atMS with reason, and the bounce its sender is owed: none for
// the admin's item or this member's own. False for a TIMEOUT, which no sender sent.
func (s *Store) Lost(p Pending, reason string, atMS int64) (Drop, []Outgoing, bool) {
	if p.Item == records.KindTimeout {
		return Drop{}, nil, false
	}
	d := Drop{ID: p.ID, Room: p.Room, From: p.From, SentMS: p.SentMS, Reason: reason, AtMS: atMS, Bounce: BounceNone}
	if p.From == s.UserID || p.From == proto.AdminID(paths.ServerName(s.Team)) {
		return d, nil, true
	}
	d.Bounce = BounceOwed
	return d, []Outgoing{{Of: p.ID, To: []string{p.From}, State: proto.ReceiptBounced, Reason: reason, AtMS: atMS}}, true
}

// agentItem is whether p is an item an agent sent: neither HUMAN nor a TIMEOUT.
func agentItem(p Pending) bool { return p.Item != records.KindHuman && p.Item != records.KindTimeout }

// OutgoingRoom is whether the outgoing queue holds n more receipts beside the delivered receipt
// each agent item handed (to a delivery or a recv) or watched as missed may owe at its proof or
// ack. Every agent item is counted, the admin's too, which owes none: a reserve too large waits
// for a drain, one too small would lose a receipt.
func (s *Store) OutgoingRoom(n int) bool {
	owed := 0
	for _, p := range s.Pending {
		if agentItem(p) && (p.Handed != nil || s.missed(p)) {
			owed++
		}
	}
	return len(s.Outgoing)+owed+n <= capOutgoing
}

// AddBounce queues a bounce, once, outside the room OutgoingRoom keeps for the receipts proofs
// and acks owe; a queue without that room refuses it loudly.
func (s *Store) AddBounce(o Outgoing) error {
	if !slices.ContainsFunc(s.Outgoing, o.same) && !s.OutgoingRoom(1) {
		return &FullError{List: "outgoing"}
	}
	return s.AddOutgoing(o)
}

// missed is whether p is in a delivery watched as missed.
func (s *Store) missed(p Pending) bool {
	return slices.ContainsFunc(s.Missed, func(m Missed) bool { return slices.Contains(m.IDs, p.ID) })
}

// OutgoingPosted takes the receipt o out of the queue once the homeserver has it, and a posted
// bounce settles its drop; false when the queue held no such receipt.
func (s *Store) OutgoingPosted(o Outgoing) bool {
	n := len(s.Outgoing)
	s.Outgoing = slices.DeleteFunc(s.Outgoing, o.same)
	if len(s.Outgoing) == n {
		return false
	}
	if len(s.Outgoing) == 0 {
		s.Outgoing = nil
	}
	if o.State == proto.ReceiptBounced {
		for i := range s.Drops {
			if s.Drops[i].ID == o.Of && s.Drops[i].Bounce == BounceOwed {
				s.Drops[i].Bounce = BounceSent
			}
		}
	}
	return true
}

// encode is the store's bytes, for the StoreWriter alone.
func (s *Store) encode() ([]byte, error) {
	out := *s
	out.V = Version
	return encode(storeFile, out, DecodeStore)
}

func (s *Store) check(c *rules) {
	server := paths.ServerName(s.Team)
	h, agent := proto.AgentHandle(s.UserID, server)
	c.need(agent && h.Seat == s.Seat && len(s.UserID) <= maxUserID, "user_id is not the agent of this seat on the team's server")
	s.Sync.check(c)
	c.need(s.Pending != nil && s.Awaiting != nil && s.Missed != nil && s.Ledger != nil && s.Receipts != nil, "a list is not a list")
	s.checkPending(c, server)
	s.checkDelivered(c, server)
	s.checkDrops(c, server)
	s.Outbox.check(c, server)
	s.checkQuestionsRoom(c, server)
	s.Run.check(c)
	s.checkLists(c)
}

// checkQuestionsRoom holds the top-level keys of the questions room well formed: the room's
// index by the codec's own rules (the store gives it the team's server), the reminder watermark
// and the numbers of the open questions found below it (n3f-D11). The index key's size follows
// from its caps (QX6), so no byte rule of its own is needed.
func (s *Store) checkQuestionsRoom(c *rules, server string) {
	if s.Questions != nil {
		if err := s.Questions.Check(server); err != nil {
			rule := "the key is not valid"
			if qe, ok := errors.AsType[*proto.QuestionsStateError](err); ok {
				rule = qe.Rule
			}
			c.need(false, "questions: "+rule)
		}
	}
	c.need(s.RemindedMS >= 0, "reminded_ms is not a time")
	c.need(s.RemindLate != nil, "remind_late is not a list")
	c.need(len(s.RemindLate) <= capRemindLate, fmt.Sprintf("remind_late holds more than %d entries", capRemindLate))
	c.need(questionNumbers(s.RemindLate), "remind_late is not distinct question numbers")
}

// questionNumbers is distinct question numbers: from 1, each once.
func questionNumbers(ns []int64) bool {
	seen := make(map[int64]bool, len(ns))
	for _, n := range ns {
		if n < 1 || seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}

// checkPending holds every pending entry well formed, each id once, and agent items within
// the cap less the reserve.
func (s *Store) checkPending(c *rules, server string) {
	seen := map[string]bool{}
	agent := 0
	for _, p := range s.Pending {
		c.need(validPendingID(p.ID, p.Item) && slices.Contains(storeRooms, p.Room) && slices.Contains(storeItems, p.Item) &&
			validMS(p.SentMS) && validUser(p.From, server) && (p.Handed == nil || nonceRe.MatchString(*p.Handed)) && validVerb(p.Item, p.Verb), "a pending entry is not well formed")
		c.need(validRelay(p, server), "a pending entry's relay account is not a coordinator's on a HUMAN item of questions")
		c.need(validHold(p), "a pending entry's hold is not a time and a limit on an agent item")
		c.need(!p.Late || p.Item != records.KindTimeout, "a TIMEOUT pending entry is marked late")
		c.need(reminderPlaced(p.ID, p.Room, p.Item), reminderRule)
		c.need(!seen[p.ID], "pending holds an id twice")
		seen[p.ID] = true
		if !reserved(p.Item) {
			agent++
		}
	}
	c.need(agent <= capPending-pendingReserve, fmt.Sprintf("pending holds more than %d agent items", capPending-pendingReserve))
}

// checkDelivered holds the awaiting, missed, ledger and receipt entries well formed.
func (s *Store) checkDelivered(c *rules, server string) {
	for _, a := range s.Awaiting {
		a.check(c)
	}
	for _, m := range s.Missed {
		c.need(nonceRe.MatchString(m.Nonce) && itemIDs(m.IDs) && m.Offset >= 0 && validMS(m.AtMS), "a missed entry is not well formed")
	}
	for _, l := range s.Ledger {
		l.check(c, server)
	}
	for _, r := range s.Receipts {
		c.need(proto.ValidEventID(r.ID) && slices.Contains(storeRooms, r.Room), "a receipt is not well formed")
	}
}

// checkDrops holds the drop ledger and the receipts owed well formed, each once, and every owed
// bounce queued: the one write that records a drop queues its bounce. An empty list is written
// absent, so the round trip refuses one present and empty.
func (s *Store) checkDrops(c *rules, server string) {
	ids := make([]string, 0, len(s.Drops))
	for _, d := range s.Drops {
		c.need(proto.ValidEventID(d.ID) && slices.Contains(storeRooms, d.Room) && validUser(d.From, server) && validMS(d.SentMS) &&
			validMS(d.AtMS) && slices.Contains(proto.BounceReasons, d.Reason) && slices.Contains(bounceStates, d.Bounce), "a drop is not well formed")
		ids = append(ids, d.ID)
		owed := func(o Outgoing) bool { return o.Of == d.ID && o.State == proto.ReceiptBounced }
		c.need(d.Bounce != BounceOwed || slices.ContainsFunc(s.Outgoing, owed), "a drop owes a bounce that is not queued")
	}
	c.need(distinct(ids), "drops holds an event twice")
	for i, o := range s.Outgoing {
		_, err := proto.ReceiptContent(o.Receipt())
		c.need(err == nil && !slices.ContainsFunc(o.To, func(id string) bool { return !validUser(id, server) }) && validMS(o.AtMS),
			"a receipt owed is not a receipt to users of the team's server")
		c.need(!slices.ContainsFunc(s.Outgoing[:i], o.same), "outgoing holds a receipt twice")
	}
}

func (l *Ledger) check(c *rules, server string) {
	c.need(validItemID(l.ID) && slices.Contains(storeRooms, l.Room) && slices.Contains(storeItems, l.Item) &&
		(l.Thread == nil || proto.ValidEventID(*l.Thread)) && validUser(l.From, server) && validMS(l.AtMS) && validVerb(l.Item, l.Verb), "a ledger entry is not well formed")
	c.need(reminderPlaced(l.ID, l.Room, l.Item), reminderRule)
}

func anys[T any](list []T) []any {
	out := make([]any, 0, len(list))
	for _, v := range list {
		out = append(out, v)
	}
	return out
}

// checkLists holds each list within its count and each entry within its size as the store
// writes it, through the writer's own encoder: an entry the compact form would pass is refused
// when `<`, `>`, `&`, U+2028 or U+2029 make it larger in the file (n3d-D1).
func (s *Store) checkLists(c *rules) {
	for _, l := range listCaps {
		entries := l.entries(s)
		c.need(len(entries) <= l.count, fmt.Sprintf("%s holds more than %d entries", l.name, l.count))
		for _, entry := range entries {
			n, err := writtenSize(entry)
			c.need(err == nil && n <= l.size, fmt.Sprintf("an entry of %s is over %d bytes", l.name, l.size))
		}
	}
}
