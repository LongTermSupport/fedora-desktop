package proto

import "slices"

// The drop reasons of A 7.6, a closed set: a new reason is a feature.
const (
	ReasonVersion    = "version"
	ReasonSchema     = "schema"
	ReasonSize       = "size"
	ReasonEdit       = "edit"
	ReasonSender     = "sender"
	ReasonRole       = "role"
	ReasonTarget     = "target"
	ReasonVerb       = "verb"
	ReasonRef        = "ref"
	ReasonAllowlist  = "allowlist"
	ReasonExcluded   = "excluded"
	ReasonStale      = "stale"
	ReasonRate       = "rate"
	ReasonForgeRate  = "forge-rate"
	ReasonUnresolved = "unresolved"
	ReasonProvenance = "provenance"
)

// The ignore reasons of A 7.6.
const (
	IgnoreType           = "type"
	IgnoreSeen           = "seen"
	IgnoreSelf           = "self"
	IgnoreAdmin          = "admin"
	IgnoreNotAddressed   = "not-addressed"
	IgnoreEmpty          = "empty"
	IgnoreNotCoordinator = "not-coordinator"
)

// The refusals only a send gives (A 7.6).
const (
	ReasonSecret    = "secret"
	ReasonBody      = "body"
	ReasonDuplicate = "duplicate"
)

var (
	// DropReasons is the closed set of drop reasons, in A 7.6's order.
	DropReasons = []string{
		ReasonVersion, ReasonSchema, ReasonSize, ReasonEdit, ReasonSender, ReasonRole, ReasonTarget,
		ReasonVerb, ReasonRef, ReasonAllowlist, ReasonExcluded, ReasonStale, ReasonRate,
		ReasonForgeRate, ReasonUnresolved, ReasonProvenance,
	}
	// IgnoreReasons is the closed set of ignore reasons.
	IgnoreReasons = []string{
		IgnoreType, IgnoreSeen, IgnoreSelf, IgnoreAdmin, IgnoreNotAddressed, IgnoreEmpty, IgnoreNotCoordinator,
	}
	// SendRefusals are the drop reasons and the three only a send gives.
	SendRefusals = append(append([]string(nil), DropReasons...), ReasonSecret, ReasonBody, ReasonDuplicate)
)

// The kinds of a delivered entry (A 13.3).
const (
	KindHuman      = "HUMAN"
	KindPeer       = "PEER"
	KindPing       = "PING"
	KindNotice     = "NOTICE"
	KindTimeout    = "TIMEOUT"
	KindMembership = "MEMBERSHIP"
)

// The trust a delivered ping's reference carries (A 9.3, 13.2): a class only ForgeCheck.Trust()
// decides, after the proof (rule project_trust_class_unproven). TrustUnproven is a reference
// nothing proved (history's), never a class and never on an envelope (Plan 00265 R16).
const (
	TrustTrusted  = "trusted"
	TrustExternal = "external"
	TrustUnproven = "unproven"
)

// Outcome is what the verdict decided (A 7.6).
type Outcome int

// The outcomes. Record is an answer recorded against one of this member's pings and not
// delivered (rule 09); Index a questions-room post for the question index (rule 03); Redact an
// admin redaction of an item still held (rule 01); Fault an event judged in the reports room,
// which no member reads (rule 05), with a decoded receipt in Content.
const (
	Deliver Outcome = iota + 1
	Ignore
	Drop
	Record
	Index
	Redact
	Fault
	// Fact is an agent's report in the reports room as the liaison, alone, takes it (Plan 00004
	// Task 3.1): its decoded body is in Content. Every other seat judges it a Fault.
	Fact
)

// Event is the part of a timeline event the verdict reads.
type Event struct {
	ID, Type, Sender string
	OriginTs         int64
	Content          Value
}

// Related is what the member's store knows of an earlier event of the team: its sender and
// room, a ping's verb, whether it was addressed to this member, and whether it was addressed to
// any agent of the roster that hears humans (ReachedNoAgent's edit rule, SY4a).
type Related struct {
	Sender, RoomID, Verb   string
	AddressedToSelf        bool
	AddressedToRosterAgent bool
}

// OwnPing is one of this member's own pings: its verb, its addressees and its
// origin_server_ts (B's local send time until its own event comes back, A 8.2).
type OwnPing struct {
	Verb     string
	To       []string
	OriginTs int64
}

// Lookup is the member's store as the verdict reads it.
type Lookup interface {
	Seen(id string) bool
	Event(id string) (Related, bool)
	OwnPing(id string) (OwnPing, bool)
}

// Answer is an answer to one of this member's pings (A 8.2): the ping, the verb, and whether its
// origin_server_ts is at or before the ping's deadline.
type Answer struct {
	Ping, Verb string
	OnTime     bool
}

// ForgeCheck is the forge check a ping's reference still needs (A 9.3), which the member runs
// with its own login before it delivers: the reference, its class, the ping's branch and, for
// a listed repository with branches, the branches that alone prove it.
type ForgeCheck struct {
	Ref      Ref
	Class    RefClass
	Branch   string
	Branches []string
}

// Trust is the `trust:` line of a proven reference: trusted for listed or org, else external.
func (f ForgeCheck) Trust() string {
	if f.Class == RefExternal {
		return TrustExternal
	}
	return TrustTrusted
}

// Verdict is the one judgement of an event (A 7.6). Content is set for an agent event, Human for
// a human's; Carried marks a carried item, delivered as a NOTICE.
type Verdict struct {
	Outcome Outcome
	Reason  string
	Kind    string
	Event   Event
	Class   SenderClass
	Content Content
	Human   Human
	// MailBody is the body of a delivered mail (KindMail), the reader's text as data.
	MailBody string
	Carried  bool
	Answer   *Answer
	Forge    *ForgeCheck
	Redacts  string
	// Relayed is the relay a human post in questions was delivered through (A 10.6), nil for
	// none.
	Relayed *Relayed
	// OverLimit marks a team human's post delivered past recv_per_sender_minute: a human is not
	// flood-limited (A 11.1), and the link counts and logs such a post, a runaway client's trace.
	OverLimit bool
	// NotBefore is when a delivered agent event may be shown, in wall milliseconds: NowMs within
	// the receive window, the window's next free slot past it (Plan 00267 C4).
	NotBefore int64
	// Late marks an addressed item delivered past its age limit because it was judged on replay
	// (Plan 00267 Task 3.2): staleness never drops it there, and its `late:` line says so.
	Late bool
	// Cause is why a forge check ended unresolved (ForgeCauses), "" otherwise; Final marks one
	// no retry changes, which is bounced at once and never held.
	Cause string
	Final bool
}

// Relayed is the relay's account of the human post it named: the coordinator who relayed it and
// the question it claims the post is attached to.
type Relayed struct {
	By string
	Q  int64
}

// Judge judges the events of one room for one member against the roster as it stands now
// (A 6.5). Flood is the member's receive window (A 11.1), which a delivery enters. Replay is
// set for an event judged on replay, the history a link reads again when its session starts:
// staleness never drops an addressed one (Plan 00267 Task 3.2).
type Judge struct {
	Server, Self, RoomID, Purpose string
	Roster                        Roster
	NowMs                         int64
	Lookup                        Lookup
	Flood                         *Window
	// Notices is the mail-in events the room seat has been taken to notice, for one notice per
	// event; nil keeps no memory (a judge that is asked one event).
	Notices *NoticeSet
	Replay  bool
}

func ignore(v Verdict, reason string) Verdict {
	v.Outcome, v.Reason = Ignore, reason
	return v
}

func drop(v Verdict, reason string) Verdict {
	v.Outcome, v.Reason = Drop, reason
	return v
}

// refuse is a drop or, for the reasons A 7.6 ignores, an ignore.
func refuse(v Verdict, reason string) Verdict {
	if slices.Contains(IgnoreReasons, reason) {
		return ignore(v, reason)
	}
	return drop(v, reason)
}

func deliver(v Verdict, kind string) Verdict {
	v.Outcome, v.Kind = Deliver, kind
	return v
}

// Judge is A 7.6's rules 01-10 over one raw event, in order; the first that decides wins.
func (j Judge) Judge(raw Value) Verdict {
	typ := stringMember(raw, "type")
	if typ != MessageType {
		return j.notMessage(raw, typ)
	}
	ev, ok := decodeEvent(raw)
	ev.Type = typ
	v := Verdict{Event: ev}
	switch {
	case !ok:
		return drop(v, ReasonSchema)
	case j.Lookup.Seen(ev.ID):
		return ignore(v, IgnoreSeen)
	}
	if j.Purpose == PurposeQuestions {
		if indexed, fed := j.questionIndex(v); fed {
			return indexed
		}
	}
	if ev.Sender == j.Self {
		return ignore(v, IgnoreSelf)
	}
	if !slices.Contains(ReadPurposes(j.Roster.Comms.KindOf(j.Self)), j.Purpose) {
		// A seat reads the rooms its kind reads and no other (Plan 00024 Task 1.6): the room seat
		// posts in main and need not read it, so the team's traffic never reaches a model that also
		// reads attacker-steered mail; a purpose no rule below names is no seat's to be delivered.
		return ignore(v, IgnoreNotAddressed)
	}
	v.Class = j.Roster.Sender(ev.Sender, j.Server)
	switch {
	case v.Class == SenderNone:
		return drop(v, ReasonSender)
	case j.Purpose == PurposeMailIn && j.Roster.Comms.KindOf(j.Self) == KindRoomSeat:
		return j.mailIn(v)
	case j.Purpose == PurposeMailIn || j.Purpose == PurposeMailOut:
		// No rule reads a mail room yet (Plan 00024 Task 1.6's open design): an event there is a
		// fault, logged and never delivered, so it cannot fall to the main rule below.
		v.Outcome = Fault
		return v
	case j.Purpose == PurposeReports:
		return j.reports(v)
	case j.Purpose == PurposeMeta:
		return j.meta(v)
	case j.Purpose == PurposeQuestions:
		return j.questions(v)
	}
	return j.main(v)
}

// reports is rule 05 in the reports room: every event is a fault, except an agent's report to the
// liaison, which is a fact decoded onto Content; a report that does not decode is dropped with its
// reason.
func (j Judge) reports(v Verdict) Verdict {
	v.Outcome = Fault
	agent := v.Class == SenderCoordinator || v.Class == SenderWorker || v.Class == SenderProbe
	if !agent || j.Roster.Sender(j.Self, j.Server) != SenderLiaison {
		return v
	}
	c, reason := DecodeContent(v.Event.Content, ReportKeys)
	if reason != "" {
		return drop(v, reason)
	}
	v.Outcome, v.Content = Fact, c
	return v
}

// ReportFact is a Fact verdict as the summary reads it: the sender's id, the report's text and
// the event's own origin_server_ts.
func (v Verdict) ReportFact() ReportFact {
	return ReportFact{Sender: v.Event.Sender, Body: v.Content.Body, Ms: v.Event.OriginTs}
}

// meta is rule 05 in the meta room, which no member syncs, as in the reports room: every event
// is a fault. A coordinator's or worker's receipt (A 7.8) is decoded onto its fault for the
// receipt reader, and a receipt that does not decode is dropped with its reason, never receipted.
func (j Judge) meta(v Verdict) Verdict {
	v.Outcome = Fault
	_, receipt := v.Event.Content.Get(KeyReceipt)
	_, restart := v.Event.Content.Get(KeyRestart)
	_, restartReceipt := v.Event.Content.Get(KeyRestartReceipt)
	_, announce := v.Event.Content.Get(KeyKitAnnounce)
	_, modelVerdict := v.Event.Content.Get(KeyModelVerdict)
	switch {
	case modelVerdict && v.Class != SenderCoordinator && v.Class != SenderWorker:
		return drop(v, ReasonRole)
	case announce && v.Class != SenderCoordinator && v.Class != SenderWorker:
		return drop(v, ReasonRole)
	case restart && v.Class != SenderCoordinator:
		return drop(v, ReasonRole)
	case restartReceipt:
		// The host posts a restart receipt from an identity that is no roster member, so a
		// sender this judge classifies at all is not the host: its restart receipt is a
		// forgery. The receipt's reader checks the host identity itself and decodes with
		// DecodeContent.
		return drop(v, ReasonRole)
	case restart, announce, modelVerdict:
	case !receipt || v.Class != SenderCoordinator && v.Class != SenderWorker:
		return v
	}
	c, reason := DecodeContent(v.Event.Content, MetaKeys)
	if reason != "" {
		return drop(v, reason)
	}
	v.Content = c
	return v
}

// notMessage is rule 01: an admin's redaction of a well-formed event ID is Redact; the rest
// are ignored `type`.
func (j Judge) notMessage(raw Value, typ string) Verdict {
	redacts := stringMember(readFields(raw, "").optObject("content", ""), "redacts")
	if typ == RedactionType && stringMember(raw, "sender") == AdminID(j.Server) && ValidEventID(redacts) {
		return Verdict{Outcome: Redact, Redacts: redacts}
	}
	return Verdict{Outcome: Ignore, Reason: IgnoreType}
}

func stringMember(v Value, key string) string {
	if m, ok := v.Get(key); ok && m.kind == KindString {
		return m.s
	}
	return ""
}

// DecodeEvent is an event fetched by id read by rule 02, as decodeEvent reads it: a retitle's
// root (A 10.4) is composed from it.
func DecodeEvent(raw Value) (Event, bool) { return decodeEvent(raw) }

// decodeEvent is rule 02: the event ID's grammar, no state key, not redacted, an object
// content, a non-negative origin_server_ts, and a sender.
func decodeEvent(raw Value) (Event, bool) {
	f := readFields(raw, ReasonSchema)
	ev := Event{
		ID:       f.str("event_id", true, ReasonSchema),
		Type:     MessageType,
		Sender:   f.str("sender", true, ReasonSchema),
		OriginTs: f.integer("origin_server_ts", true, -1, ReasonSchema),
		Content:  f.need("content", ReasonSchema),
	}
	unsigned := f.optObject("unsigned", ReasonSchema)
	if _, redacted := unsigned.Get("redacted_because"); redacted || f.has("state_key") {
		return ev, false
	}
	return ev, f.rule == "" && ValidEventID(ev.ID) && ev.OriginTs >= 0
}

// questionIndex is rule 03's exception: a question or thread post from any agent account, an
// agent's retitle edit (A 10.4), or a question from the admin, feeds the index once it
// decodes, and is judged no further.
func (j Judge) questionIndex(v Verdict) (Verdict, bool) {
	keys := QuestionKeys
	class := ClassifyUserID(v.Event.Sender, j.Server)
	if j.Roster.Sender(v.Event.Sender, j.Server) == SenderLiaison || liaisonMarked(v.Event.Content) {
		// The liaison's post is information only (Plan 00004 D4): it feeds no index, so it answers,
		// closes and renumbers nothing; the judge then drops or ignores it by its class. The mark
		// on a note holds under any roster, a replay's included.
		return v, false
	}
	if class == IDAdmin {
		keys = []string{KeyQuestion}
	}
	if class == IDAgent && isRetitle(v.Event.Content) {
		c, reason := DecodeRetitle(v.Event.Content)
		if reason != "" {
			return drop(v, reason), true
		}
		v.Outcome, v.Content = Index, c
		return v, true
	}
	if class != IDAgent && class != IDAdmin || !hasAnyKey(v.Event.Content, keys) {
		return v, false
	}
	c, reason := DecodeContent(v.Event.Content, keys)
	if reason != "" {
		return drop(v, reason), true
	}
	v.Outcome, v.Content = Index, c
	return v, true
}

// liaisonMarked is whether content carries the liaison's mark on its thread object, whatever the
// mark's value or the rest of the content: a post that names itself a liaison's feeds no index.
func liaisonMarked(content Value) bool {
	thread, ok := content.Get(KeyThread)
	if !ok {
		return false
	}
	_, marked := thread.Get("liaison")
	return marked
}

// isRetitle is an edit whose new content is a question: the one agent edit rule 03 reads.
func isRetitle(content Value) bool {
	newContent, ok := content.Get(keyNewContent)
	if !ok {
		return false
	}
	_, question := newContent.Get(KeyQuestion)
	return question
}

func hasAnyKey(content Value, keys []string) bool {
	for _, k := range keys {
		if _, ok := content.Get(k); ok {
			return true
		}
	}
	return false
}

// questions is rule 05 in the questions room: the coordinator reads humans only, and the liaison
// reads them without taking them.
func (j Judge) questions(v Verdict) Verdict {
	switch self := j.Roster.Sender(j.Self, j.Server); {
	case self == SenderLiaison && v.Class == SenderHuman:
		return j.readOnly(v)
	case self != SenderCoordinator:
		return ignore(v, IgnoreNotCoordinator)
	case v.Class == SenderHuman:
		return j.human(v, false)
	}
	return drop(v, ReasonSender)
}

// readOnly is a human post in the questions room as the liaison reads it: judged as the
// coordinator judges it, and kept with its decoded body so the fold attaches it to its question,
// but never delivered. A post the coordinator would not take is a bare ignore, with no body kept.
func (j Judge) readOnly(v Verdict) Verdict {
	read := j.human(v, false)
	if read.Outcome != Deliver {
		return ignore(v, IgnoreNotCoordinator)
	}
	read.Outcome, read.Reason, read.Kind = Ignore, IgnoreNotCoordinator, ""
	return read
}

// main is rules 06-08 in the main room.
func (j Judge) main(v Verdict) Verdict {
	switch {
	case v.Class == SenderAdmin:
		return j.admin(v)
	case v.Class == SenderLiaison:
		return drop(v, ReasonSender)
	case v.Class != SenderHuman:
		return j.agent(v)
	case !j.Roster.HumanText(j.Self):
		return drop(v, ReasonSender)
	}
	return j.human(v, true)
}

// human is the human path (A 7.5) to rule 10; in questions every message is addressed and
// none is stale. A carried item is the admin's alone (A 7.6 rule 05, 7.7).
func (j Judge) human(v Verdict, main bool) Verdict {
	if _, carried := v.Event.Content.Get(KeyCarried); carried {
		return drop(v, ReasonSender)
	}
	h, reason := DecodeHuman(v.Event.Content)
	if reason != "" {
		return refuse(v, reason)
	}
	v.Human = h
	original, ok := j.original(h, v.Event.Sender)
	switch {
	case !ok:
		return drop(v, ReasonEdit)
	case main && !j.humanAddressed(h, original):
		return ignore(v, IgnoreNotAddressed)
	case main && TextStale(v.Event.OriginTs, j.NowMs, j.Roster.Limits):
		if !j.Replay {
			return drop(v, ReasonStale)
		}
		v.Late = true
	}
	// A team human is not flood-limited (A 11.1): a human's words are never dropped for rate. A
	// post past the limit is delivered and marked, for the link to count and log.
	v.OverLimit = !j.admit(v.Event.Sender)
	return deliver(v, KindHuman)
}

// original is the message an edit revises, which must be in this room with the same sender
// (A 7.5); a message that is no edit has none and is fine.
func (j Judge) original(h Human, sender string) (Related, bool) {
	if h.Revises == "" {
		return Related{}, true
	}
	r, ok := j.Lookup.Event(h.Revises)
	return r, ok && r.RoomID == j.RoomID && r.Sender == sender
}

// humanAddressed is A 7.5's addressing: a mention, `@room`, a reply to this member's event, a
// thread this member started, or an edit of a message addressed to it.
func (j Judge) humanAddressed(h Human, original Related) bool {
	return slices.Contains(h.Mentions, j.Self) || h.MentionRoom || h.Revises != "" && original.AddressedToSelf ||
		j.sentBySelf(h.ReplyTo) || j.sentBySelf(h.ThreadRoot)
}

func (j Judge) sentBySelf(id string) bool {
	if id == "" {
		return false
	}
	r, ok := j.Lookup.Event(id)
	return ok && r.Sender == j.Self
}

// admit enters one event of sender in the receive flood window (A 11.1, P65); a refusal is not
// entered.
func (j Judge) admit(sender string) bool {
	return j.Flood.Admit(sender, j.Roster.Limits.RecvPerSenderMinute, ReceiveWindowMs, j.NowMs)
}

// admin is rule 06: the admin's notices other than a member's own, and its carried items. The
// admin is not flood-limited and its items are never stale (A 11.1).
func (j Judge) admin(v Verdict) Verdict {
	if !hasAnyKey(v.Event.Content, AdminMainKeys) {
		return ignore(v, IgnoreAdmin)
	}
	c, reason := DecodeContent(v.Event.Content, AdminMainKeys)
	if reason != "" {
		return drop(v, reason)
	}
	v.Content = c
	to := []string{c.Carried.To}
	if c.Key == KeyNotice {
		if MemberNotice(c.Notice.Event) {
			return ignore(v, IgnoreAdmin)
		}
		reason, to = j.Roster.checkAdminNotice(c.Notice), c.Notice.To
	} else {
		v.Carried = true
		reason = checkCarried(c.Carried, j.Server)
	}
	switch {
	case reason != "":
		return drop(v, reason)
	case !slices.Contains(to, j.Self):
		return ignore(v, IgnoreNotAddressed)
	}
	return deliver(v, KindNotice)
}

// agent is rules 08-10 for a coordinator, a worker or the probe.
func (j Judge) agent(v Verdict) Verdict {
	content := v.Event.Content
	if _, carried := content.Get(KeyCarried); carried {
		return drop(v, ReasonSender)
	}
	if _, ping := content.Get(KeyPing); v.Class == SenderProbe && !ping {
		return drop(v, ReasonRole)
	}
	c, reason := DecodeContent(content, MainKeys)
	if reason != "" {
		return drop(v, reason)
	}
	v.Content = c
	if seat := j.roomSeatSent(v.Event.Sender); c.Key == KeyMailNotice || seat {
		return j.mailNotice(v, seat)
	}
	if c.Key == KeyTokens {
		return j.tokensAnswer(v)
	}
	kind, reason, forge := j.Roster.checkAgent(v.Event.Sender, v.Class, c, j.probeCheck(c))
	switch {
	case reason != "":
		return drop(v, reason)
	case !slices.Contains(addressees(c), j.Self):
		return ignore(v, IgnoreNotAddressed)
	case c.Key == KeyText && c.Text.Relay != nil && !j.Roster.HumanText(j.Self):
		// human_text gates a human's words only (issue #422): a relay carries a human's post,
		// an agent's own text (PEER) is taken by any member it addresses.
		return drop(v, ReasonSender)
	}
	v.Forge = forge
	answer, stale, isAnswer := j.answer(v)
	if isAnswer && (answer.Verb == VerbAck || stale) {
		v.Outcome, v.Answer = Record, &answer
		return v
	}
	switch {
	case c.Key == KeyText && c.Text.Relay != nil:
		// A relay (A 10.6) is judged by its relay check, not by the window or its age: what it
		// delivers is a team human's post, fetched and verified, which a member takes once.
		// Dropped here, a relay is lost, as nothing sends it again.
	case j.stale(v) && !j.Replay:
		return drop(v, ReasonStale)
	case j.stale(v) && c.Key == KeyPing && WaitsOnSender(c.Ping.Verb):
		// Its sender has given up waiting, so the ping means nothing now: it is bounced, so the
		// sender is told, never shown late (Plan 00267 Task 3.2).
		return drop(v, ReasonExpired)
	default:
		// Judged on replay, a stale item is delivered marked late (Plan 00267 Task 3.2). Past the
		// receive window an agent's event is held to the window's next free slot (Plan 00267
		// C4), up to a bound (HoldBy): a slot past it is refused, unrecorded, and the event
		// dropped and bounced.
		v.Late = j.stale(v)
		by, deadline := HoldBy(c, v.Event.OriginTs, j.NowMs, j.Roster.Limits)
		at, ok := j.Flood.ReserveBy(v.Event.Sender, j.Roster.Limits.RecvPerSenderMinute, ReceiveWindowMs, j.NowMs, by)
		if !ok {
			return drop(v, HoldRefusal(deadline))
		}
		v.NotBefore = at
	}
	if isAnswer {
		v.Answer = &answer
	}
	return deliver(v, kind)
}

// tokensAnswer is a seat's `teamchat.tokens` answer (Plan 00017): taken only from a seat of the
// roster, and only as the answer to this member's own `tokens` ping to that sender. It is recorded,
// never shown to the session, and tracked as that ping's answer (as a done) so the ping is not
// timed out; the verdict keeps the decoded answer in Content for the gather.
func (j Judge) tokensAnswer(v Verdict) Verdict {
	if JudgeTokensAnswer(j.Roster, v.Event.Sender) != nil {
		return drop(v, ReasonSender)
	}
	root := v.Content.Relation.Root
	own, ok := j.Lookup.OwnPing(root)
	if !ok || own.Verb != VerbTokens || !slices.Contains(own.To, v.Event.Sender) {
		return ignore(v, IgnoreNotAddressed)
	}
	deadline, expects := PingDeadlineMs(own.OriginTs, own.Verb, j.Roster.Limits)
	v.Outcome = Record
	v.Answer = &Answer{Ping: root, Verb: VerbDone, OnTime: expects && AnswerOnTime(v.Event.OriginTs, deadline)}
	return v
}

// stale is rule 10's age for a ping (A 8.5) and agent text; a notice has none.
func (j Judge) stale(v Verdict) bool {
	switch v.Content.Key {
	case KeyPing:
		return PingStale(v.Event.OriginTs, v.Content.Ping.Verb, j.NowMs, j.Roster.Limits)
	case KeyText:
		return TextStale(v.Event.OriginTs, j.NowMs, j.Roster.Limits)
	}
	return false
}

// answer is the answer this ping gives to one of this member's own pings (A 8.2): an answer
// verb in the answer form, rooted at an own ping that addressed its sender; and whether it is
// stale.
func (j Judge) answer(v Verdict) (Answer, bool, bool) {
	p := v.Content.Ping
	if v.Content.Key != KeyPing || !IsAnswerVerb(p.Verb) || !v.Content.Relation.IsAnswer() {
		return Answer{}, false, false
	}
	own, ok := j.Lookup.OwnPing(v.Content.Relation.Root)
	if !ok || !slices.Contains(own.To, v.Event.Sender) {
		return Answer{}, false, false
	}
	deadline, expects := PingDeadlineMs(own.OriginTs, own.Verb, j.Roster.Limits)
	answer := Answer{Ping: v.Content.Relation.Root, Verb: p.Verb, OnTime: expects && AnswerOnTime(v.Event.OriginTs, deadline)}
	return answer, PingStale(v.Event.OriginTs, p.Verb, j.NowMs, j.Roster.Limits), true
}

// probeCheck is whether a ping answers the probe's own `check`, so the probe is addressable.
func (j Judge) probeCheck(c Content) bool { return probeCheckOf(j.Lookup, j.Roster, c) }

// probeCheckOf is probeCheck for the receiver and the sender alike.
func probeCheckOf(lookup Lookup, r Roster, c Content) bool {
	if c.Key != KeyPing || !c.Relation.IsAnswer() {
		return false
	}
	root, ok := lookup.Event(c.Relation.Root)
	return ok && root.Verb == VerbCheck && r.Members[root.Sender].Role == RoleProbe
}

// Addressees is the content's `to`, as rule 09 reads it.
func (c Content) Addressees() []string { return addressees(c) }

// addressees is the content's `to`.
func addressees(c Content) []string {
	switch c.Key {
	case KeyPing:
		return c.Ping.To
	case KeyText:
		return c.Text.To
	case KeyNotice:
		return c.Notice.To
	case KeyCarried:
		return []string{c.Carried.To}
	}
	return nil
}

// checkAgent is the roster's rules over an agent's main-room content, for the receiver and the
// sender alike: a ping by the verb table and section 9, a text's addressees, a notice about the
// sender itself. It gives the kind, or the reason it fails, and the forge check a ping needs.
func (r Roster) checkAgent(sender string, class SenderClass, c Content, probeCheck bool) (string, string, *ForgeCheck) {
	switch c.Key {
	case KeyPing:
		reason, forge := r.checkPing(class, c.Ping, c.Relation, probeCheck)
		return KindPing, reason, forge
	case KeyText:
		if c.Text.Relay != nil {
			return KindPeer, checkRelay(class, c.Text.To, r), nil
		}
		return KindPeer, checkTo(c.Text.To, MaxTextTo, func(id string) bool { return r.AddressableAgent(id) || r.IsHuman(id) }), nil
	}
	n := c.Notice
	if !MemberNotice(n.Event) || n.Subject != sender {
		return KindNotice, ReasonTarget, nil
	}
	return KindNotice, r.checkNoticeTo(n), nil
}

// checkPing is A 8.1 then A 9.1-9.2: the verb, its senders, its relation, its addressees and its
// reference.
func (r Roster) checkPing(class SenderClass, p Ping, rel Relation, probeCheck bool) (string, *ForgeCheck) {
	rule, known := Verbs[p.Verb]
	switch {
	case !known:
		return ReasonVerb, nil
	case !rule.SentBy(class):
		return ReasonRole, nil
	case !relationFits(rule.Relation, rel):
		return ReasonSchema, nil
	case p.Verb == VerbCheck && len(p.To) != 1:
		return ReasonTarget, nil
	}
	if reason := checkTo(p.To, MaxPingTo, func(id string) bool { return r.AddressableFor(p.Verb, id, probeCheck) }); reason != "" {
		return reason, nil
	}
	return r.checkRef(rule, p.Ref, p.Branch)
}

func relationFits(need Need, rel Relation) bool {
	switch need {
	case Required:
		return rel.IsAnswer()
	case Forbidden:
		return rel.Kind == RelNone
	case Optional:
	}
	return rel.Kind == RelNone || rel.IsAnswer()
}

// checkTo is a sorted `to` of 1 to most distinct addressees, each one ok: else `target`.
func checkTo(to []string, most int, ok func(string) bool) string {
	if len(to) < 1 || len(to) > most {
		return ReasonTarget
	}
	for i, id := range to {
		if i > 0 && to[i-1] == id || !ok(id) {
			return ReasonTarget
		}
	}
	return ""
}

// The causes of a reference refusal (`ref`, `allowlist`, `excluded`): a composer's refusal
// carries one as its Detail, so the sender's message can say what is wrong and what the
// reference must be (fedora-desktop#421).
const (
	// RefCauseMissing is a verb that needs a reference given none.
	RefCauseMissing = "missing"
	// RefCauseForbidden is a reference given to a verb that takes none.
	RefCauseForbidden = "forbidden"
	// RefCauseForm is a reference off A 9.1's grammar, or of a form the verb does not take.
	RefCauseForm = "form"
	// RefCauseBranch is a branch with no path or commit reference beside it, or off its grammar.
	RefCauseBranch = "branch"
	// RefCauseExcluded is a reference to a repository the team excludes.
	RefCauseExcluded = "excluded"
	// RefCauseNotListed is a reference outside the team's repositories, for a verb that takes
	// only the team's own.
	RefCauseNotListed = "not-listed"
	// RefCausePathPrefix is a path reference outside the team's path prefixes.
	RefCausePathPrefix = "path-prefix"
)

// refJudged is a reference judged for its verb: parsed when it passes, else the refusal's
// reason and cause.
type refJudged struct {
	parsed        Ref
	reason, cause string
}

func refRefused(reason, cause string) refJudged { return refJudged{reason: reason, cause: cause} }

// refShape is a reference's grammar for the verb (A 8.1, 9.1): required, forbidden or optional,
// its form, and a branch only beside a path or commit reference.
func refShape(rule VerbRule, ref, branch string) refJudged {
	if ref == "" {
		switch {
		case rule.Ref == Required:
			return refRefused(ReasonRef, RefCauseMissing)
		case branch != "":
			return refRefused(ReasonRef, RefCauseBranch)
		}
		return refJudged{}
	}
	parsed, ok := ParseRef(ref)
	switch {
	case rule.Ref == Forbidden:
		return refRefused(ReasonRef, RefCauseForbidden)
	case !ok || !rule.AllowsForm(parsed.Form):
		return refRefused(ReasonRef, RefCauseForm)
	case branch != "" && (parsed.Form != RefPath && parsed.Form != RefCommit || !ValidBranch(branch)):
		return refRefused(ReasonRef, RefCauseBranch)
	}
	return refJudged{parsed: parsed}
}

// refJudge is refShape, then the reference's trust class (A 9.2) and the path prefixes (A 9.1).
func (r Roster) refJudge(rule VerbRule, ref, branch string) refJudged {
	j := refShape(rule, ref, branch)
	if j.reason != "" || ref == "" {
		return j
	}
	class := r.Forge.Class(j.parsed)
	switch {
	case class == RefExcluded:
		return refRefused(ReasonExcluded, RefCauseExcluded)
	case class == RefExternal && !rule.External:
		return refRefused(ReasonAllowlist, RefCauseNotListed)
	case j.parsed.Form == RefPath && class != RefExternal && !PathAllowed(j.parsed.Path, r.Forge.PathPrefixes):
		return refRefused(ReasonAllowlist, RefCausePathPrefix)
	}
	return j
}

// checkRef is refJudge's reason, and the forge check a reference that passes needs.
func (r Roster) checkRef(rule VerbRule, ref, branch string) (string, *ForgeCheck) {
	j := r.refJudge(rule, ref, branch)
	if j.reason != "" || ref == "" {
		return j.reason, nil
	}
	p := j.parsed
	return "", &ForgeCheck{Ref: p, Class: r.Forge.Class(p), Branch: branch, Branches: r.Forge.ListedBranches(p)}
}

// RefCause is why p's reference is refused, one of the RefCause constants; "" for a reference
// that passes, or a verb A 8.1 does not name.
func (r Roster) RefCause(p Ping) string {
	rule, known := Verbs[p.Verb]
	if !known {
		return ""
	}
	return r.refJudge(rule, p.Ref, p.Branch).cause
}

// checkNoticeTo is a notice's addressees (A 7.4): the humans and the coordinator, never the
// subject; `moved` goes to agents only.
func (r Roster) checkNoticeTo(n Notice) string {
	if n.Event == EventMoved {
		return checkTo(n.To, MaxMovedTo, r.AddressableAgent)
	}
	return checkTo(n.To, MaxNoticeTo, func(id string) bool {
		m, member := r.Members[id]
		return id != n.Subject && (r.IsHuman(id) || member && !m.Parked && m.Role == RoleCoordinator)
	})
}

// checkAdminNotice is an admin notice's subject, a member (or, for `removed`, a former one),
// and its addressees.
func (r Roster) checkAdminNotice(n Notice) string {
	if _, member := r.Members[n.Subject]; !member && n.Event != EventMoved && n.Event != EventRemoved {
		return ReasonTarget
	}
	return r.checkNoticeTo(n)
}

// checkCarried is a carried item's `from`, a human or an agent of the server, and a carried
// ping's verb and reference by A 8.1 and 9.1; the reference is not forge-checked again.
func checkCarried(c Carried, server string) string {
	if class := ClassifyUserID(c.From, server); class != IDHuman && class != IDAgent {
		return ReasonSchema
	}
	if c.Kind != CarriedPing {
		return ""
	}
	rule, known := Verbs[c.Verb]
	if !known {
		return ReasonVerb
	}
	return refShape(rule, c.Ref, "").reason
}
