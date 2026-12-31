package proto

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/richtext"
)

// The typed keys of A 7.1 and 7.7: exactly one is the meaning of an agent event.
const (
	KeyPing     = "teamchat.ping"
	KeyText     = "teamchat.text"
	KeyNotice   = "teamchat.notice"
	KeyReport   = "teamchat.report"
	KeyQuestion = "teamchat.question"
	KeyThread   = "teamchat.thread"
	KeyCarried  = "teamchat.carried"
	KeyReceipt  = "teamchat.receipt"
)

var typedKeys = []string{KeyPing, KeyText, KeyNotice, KeyReport, KeyQuestion, KeyThread, KeyCarried, KeyReceipt, KeyRestart, KeyRestartReceipt, KeyKitAnnounce, KeyModelVerdict, KeyTokens, KeyMailNotice}

// The typed keys a room takes from its senders (A 7.1): an agent's in main, the admin's in main
// (A 7.6 rule 06), and the side rooms'. The reports room, a human one, takes reports alone; the
// agents' meta room carries the receipts (A 7.8).
var (
	MainKeys      = []string{KeyPing, KeyText, KeyNotice, KeyTokens, KeyMailNotice}
	AdminMainKeys = []string{KeyNotice, KeyCarried}
	ReportKeys    = []string{KeyReport}
	MetaKeys      = []string{KeyReceipt, KeyRestart, KeyRestartReceipt, KeyKitAnnounce, KeyModelVerdict}
	QuestionKeys  = []string{KeyQuestion, KeyThread}
)

// The fixed limits of A 11.2, and the question form's bounds (A 10.2).
const (
	MaxContent      = 16384
	MaxPingObject   = 4096
	MaxPingTo       = 32
	MaxText         = 4096
	MaxTextTo       = 16
	MaxNoticeTo     = 17
	MaxMovedTo      = 64
	MaxHumanBody    = 16384
	MaxReportBody   = 1500
	MaxQuestionBody = 8000
	MaxThreadBody   = 4000
	MaxHeadline     = 120
	MaxCarriedText  = 4096
	MaxAskedBy      = 16
	MaxQuestionRe   = 16
	MinRemindS      = 600
	MaxRemindS      = 604800
	MaxQuestionN    = 999999999
)

// The message types of A 7.1's display table.
const (
	MsgText   = "m.text"
	MsgNotice = "m.notice"
)

// The message types of a human's media (Client-Server API): delivered as a description, never as
// the bytes.
var mediaTypes = []string{MsgImage, "m.file", "m.audio", "m.video"}

// MsgImage is a human's image message type.
const MsgImage = "m.image"

// IsMediaType is whether msgtype is a human's media type: m.image, m.file, m.audio or m.video.
func IsMediaType(msgtype string) bool { return slices.Contains(mediaTypes, msgtype) }

// IsMimeType is whether s is a media type as a media message's info declares it, `type/subtype`
// and nothing more (no parameter).
func IsMimeType(s string) bool { return mimeType.MatchString(s) }

// mimeType is the form of a declared media type, `type/subtype`; anything else is not shown.
var mimeType = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}$`)

const (
	keyRelatesTo  = "m.relates_to"
	keyInReplyTo  = "m.in_reply_to"
	keyNewContent = "m.new_content"
	keyMentions   = "m.mentions"
	relThread     = "m.thread"
	relReplace    = "m.replace"
)

// The pair that carries a body's HTML for Element (A 7.1 `format`, Plan 00241 Phase 3).
const (
	keyFormat        = "format"
	keyFormattedBody = "formatted_body"
)

// The notice events of A 7.4, in its table's order.
const (
	EventLeft         = "left"
	EventDisconnected = "disconnected"
	EventBack         = "back"
	EventAdded        = "added"
	EventRemoved      = "removed"
	EventParked       = "parked"
	EventRole         = "role"
	EventMoved        = "moved"
	EventSilent       = "silent"
)

var (
	// NoticeEvents is A 7.4's closed set: an unknown event is dropped `schema`.
	NoticeEvents = []string{EventLeft, EventDisconnected, EventBack, EventAdded, EventRemoved, EventParked, EventRole, EventMoved, EventSilent}
	// LeftReasons are a `left` notice's reasons.
	LeftReasons = []string{"exit", "logout", "released", "other"}
	// SilentReasons are a `silent` notice's reasons: the member's turn went unacknowledged, or its
	// hooks refused it.
	SilentReasons = []string{"unacknowledged", "hooks-refused"}
	// CarriedKinds are a carried item's kinds (A 7.7).
	CarriedKinds = []string{"ping", "text", "human", "timeout", "forwarded"}
)

// CarriedPing is the carried kind whose item has a verb and a reference.
const CarriedPing = "ping"

// MemberNotice is whether a member posts this event about itself; the admin posts the others.
func MemberNotice(event string) bool {
	return event == EventLeft || event == EventDisconnected || event == EventBack || event == EventSilent
}

// RelKind is the shape of an `m.relates_to` (A 7.1): none, a plain reply, or the thread form.
type RelKind int

// The relation shapes.
const (
	RelNone RelKind = iota
	RelReply
	RelThread
)

// Relation is a decoded `m.relates_to`. For the thread form Root is the thread root, InReplyTo
// the fallback reply and FallingBack its `is_falling_back`; a plain reply has InReplyTo only.
type Relation struct {
	Kind        RelKind
	Root        string
	InReplyTo   string
	FallingBack bool
}

// ReplyTo is the plain reply form.
func ReplyTo(id string) Relation { return Relation{Kind: RelReply, InReplyTo: id} }

// AnswerTo is the answer form of A 7.2: a reply in the ping's thread.
func AnswerTo(ping string) Relation { return InThread(ping, ping, true) }

// InThread is the thread form of A 10.3.
func InThread(root, inReplyTo string, fallingBack bool) Relation {
	return Relation{Kind: RelThread, Root: root, InReplyTo: inReplyTo, FallingBack: fallingBack}
}

// IsAnswer is whether this is the answer form: the thread form falling back to its own root.
func (r Relation) IsAnswer() bool {
	return r.Kind == RelThread && r.FallingBack && r.InReplyTo == r.Root
}

// Encode is the `m.relates_to` object of a reply or the thread form.
func (r Relation) Encode() Value {
	reply := M(keyInReplyTo, Obj(M("event_id", Str(r.InReplyTo))))
	if r.Kind == RelReply {
		return Obj(reply)
	}
	return Obj(M("rel_type", Str(relThread)), M("event_id", Str(r.Root)), M("is_falling_back", Bool(r.FallingBack)), reply)
}

// decodeRelation reads the two shapes by the keys it understands, every event ID in its grammar:
// a plain reply (`m.in_reply_to`) and the thread form (`rel_type`, `event_id`, `is_falling_back`,
// `m.in_reply_to`). A key a client adds beside them is ignored, so the link survives (issue 123);
// the `m.in_reply_to` object itself stays exact.
func decodeRelation(v Value) (Relation, bool) {
	if v.kind != KindObject {
		return Relation{}, false
	}
	f := readFields(v, ReasonSchema)
	if !f.has("rel_type") {
		id, ok := replyID(f)
		return ReplyTo(id), ok
	}
	if !f.has("is_falling_back") {
		return Relation{}, false
	}
	rel := f.str("rel_type", true, ReasonSchema)
	root := f.str("event_id", true, ReasonSchema)
	falling := f.boolean("is_falling_back", false, ReasonSchema)
	id, ok := replyID(f)
	return InThread(root, id, falling), ok && f.rule == "" && rel == relThread && ValidEventID(root)
}

func replyID(f *fields) (string, bool) {
	reply := f.need(keyInReplyTo, ReasonSchema)
	g := readFields(reply, ReasonSchema)
	id := g.str("event_id", true, ReasonSchema)
	return id, exactKeys(reply, "event_id") && g.rule == "" && ValidEventID(id)
}

// exactKeys is whether v is an object with exactly these keys.
func exactKeys(v Value, keys ...string) bool {
	if v.kind != KindObject || len(v.members) != len(keys) {
		return false
	}
	for _, m := range v.members {
		if !slices.Contains(keys, m.Key) {
			return false
		}
	}
	return true
}

func hasKeyDeep(v Value, key string) bool {
	for _, m := range v.members {
		if m.Key == key || hasKeyDeep(m.Val, key) {
			return true
		}
	}
	for _, item := range v.items {
		if hasKeyDeep(item, key) {
			return true
		}
	}
	return false
}

// relType is the content's `m.relates_to.rel_type`, empty when there is none.
func relType(content Value) string {
	if rel, ok := content.Get(keyRelatesTo); ok {
		if t, has := rel.Get("rel_type"); has && t.kind == KindString {
			return t.s
		}
	}
	return ""
}

// Content is a decoded agent event: its typed key, its `body`, its relation, and the typed
// object of that key. Each `to` is sorted. Kit is the typed object's `kit`, the sender kit's
// protocol level (A 7.1), 0 for an older kit that sends none.
type Content struct {
	Key      string
	Body     string
	Relation Relation
	Kit      int64
	Ping     Ping
	Text     Text
	Notice   Notice
	Question Question
	Thread   Thread
	Carried  Carried
	Receipt  Receipt
	Restart  RestartRequest
	// RestartReceipt is the host's answer to a restart request.
	RestartReceipt RestartReceipt
	// Tokens is a seat's answer to the coordinator's tokens ping (Plan 00017).
	Tokens TokensAnswer
	// MailNotice is the room seat's closed-form notice that mail waits in mail-in (Plan 00024).
	MailNotice MailNotice
	// ModelVerdict is a seat's keeper's model verdict, posted to the meta room (Plan 00003).
	ModelVerdict ModelVerdict
	// Retitles is the question root a coordinator's retitle edit replaces (A 10.4): Body is then
	// the new body, Question the new content's object.
	Retitles string
}

// Ping is `teamchat.ping` (A 7.2).
type Ping struct {
	Verb   string
	To     []string
	Ref    string
	Branch string
}

// Text is `teamchat.text` (A 7.3); Relay is the coordinator's relay of a human post, nil for
// none.
type Text struct {
	To    []string
	Text  string
	Relay *Relay
	// Quiet posts without the pill and without a human in m.mentions (Plan 00015); the post is
	// delivered as any other.
	Quiet bool
}

// Relay is a text's `relay` (A 7.3, 10.6): a human post in questions, by event ID, attached to
// Q<Q> by the coordinator's index. The number is the coordinator's claim; the receiver fetches
// the post itself.
type Relay struct {
	Room, ID string
	Q        int64
}

// Notice is `teamchat.notice` (A 7.4): Reason for `left` and `silent`, Role for `added` and `role`, no
// Subject for `moved`.
type Notice struct {
	Event, Subject, Reason, Role string
	To                           []string
	// Silent is a `silent` notice's detail, nil when the notice carries none.
	Silent *SilentDetail
}

// MaxSilentMin bounds a `silent` notice's ages, in minutes.
const MaxSilentMin = 1_000_000

// SilentDetail is a `silent` notice's optional structured detail: the seat's oldest unproven
// delivery (Oldest, a delivery's id, "" when none) and how many are unproven, how long it has been
// silent, and how long ago its transcript last grew, it last accepted a hook and it last ran a
// tool hook. Ages are whole minutes within 0..MaxSilentMin; NotSeen is an age the member has not
// seen since its link started.
type SilentDetail struct {
	Oldest                               string
	Unproven                             int64
	SilentMin, GrewMin, HookMin, ToolMin int64
}

// NotSeen is a SilentDetail age that was never seen.
const NotSeen = -1

// Question is `teamchat.question` (A 10.2); RemindAfterS 0 is none, Why "" none (the admin's
// carried questions).
type Question struct {
	N            int64
	AskedBy, Re  []string
	RemindAfterS int64
	Why          string
	// Handoff is the liaison the question was handed to, "" when it was not.
	Handoff string
}

// Thread is `teamchat.thread` (A 10.3); N 0 is the reply to an unattached human post. Wait is a
// post that waits on a human; Link is a link-back's thread answer, the post it names replied
// to at the top level. Reopen puts a closed question back to open, and is the only flag its post
// carries.
type Thread struct {
	N      int64
	Close  bool
	Reopen bool
	Wait   bool
	Link   string
	// Liaison marks the liaison's quiet note (Plan 00004 Task 1.5): a plain post that no index folds,
	// whoever the sender is now. It is on a note alone: no close, wait, reopen or link.
	Liaison bool
}

// Carried is `teamchat.carried` (A 7.7); Verb and Ref only for kind `ping`.
type Carried struct {
	Kind, Verb, Ref, From string
	SentMs                int64
	V1Event, To, Text     string
	PossibleDuplicate     bool
}

var objectDecoders = map[string]func(c *Content, obj Value) string{
	KeyPing:     decodePingObject,
	KeyText:     decodeTextObject,
	KeyNotice:   decodeNoticeObject,
	KeyReport:   func(*Content, Value) string { return "" },
	KeyQuestion: decodeQuestionObject,
	KeyThread:   decodeThreadObject,
	KeyCarried:  decodeCarriedObject,
	KeyReceipt:  decodeReceiptObject,

	KeyRestart:        decodeRestartObject,
	KeyRestartReceipt: decodeRestartReceiptObject,
	KeyKitAnnounce:    decodeKitAnnounceObject,
	KeyModelVerdict:   decodeModelVerdictObject,
	KeyTokens:         decodeTokensObject,
	KeyMailNotice:     decodeMailNoticeObject,
}

// DecodeContent decodes an agent event's content under A 7.1, given the typed keys its room and
// sender may use: the typed key, then the version (P26: before size or shape), the sizes, edits,
// `format`, `body`, the relation and the typed object. The reason is "" when it decodes; the
// roster's rules (addressing, verbs, references) are the verdict's.
func DecodeContent(content Value, keys []string) (Content, string) {
	key := typedKey(content, keys)
	if key == "" {
		return Content{}, ReasonSchema
	}
	f := readFields(content, ReasonSchema)
	obj := f.need(key, ReasonSchema)
	if f.rule != "" {
		return Content{}, ReasonSchema
	}
	if reason := version(obj); reason != "" {
		return Content{}, reason
	}
	if content.Size() > MaxContent || key == KeyPing && obj.Size() > MaxPingObject || key == KeyTokens && obj.Size() > MaxTokensObject {
		return Content{}, ReasonSize
	}
	if hasKeyDeep(content, keyNewContent) || relType(content) == relReplace {
		return Content{}, ReasonEdit
	}
	c := Content{Key: key, Body: f.str("body", true, ReasonSchema)}
	if c.Kit = readKit(obj); c.Kit < 0 || !formatPair(f) || f.rule != "" || !decodeContentRelation(f, &c) {
		return Content{}, ReasonSchema
	}
	if reason := objectDecoders[key](&c, obj); reason != "" {
		return Content{}, reason
	}
	if !relationAllowed(c) {
		return Content{}, ReasonSchema
	}
	return c, ""
}

// readKit is a typed object's `kit` (A 7.1): 0 when absent, -1 when it is not an integer from 1
// to MaxKit.
func readKit(obj Value) int64 {
	f := readFields(obj, ReasonSchema)
	kit := f.integer("kit", false, 0, ReasonSchema)
	if f.rule != "" || f.has("kit") && (kit < 1 || kit > MaxKit) {
		return -1
	}
	return kit
}

// formatPair is A 7.1's `format`: absent with `formatted_body`, or org.matrix.custom.html with
// a string `formatted_body`, which no receiver reads.
func formatPair(f *fields) bool {
	if !f.has(keyFormat) && !f.has(keyFormattedBody) {
		return true
	}
	format := f.str(keyFormat, true, ReasonSchema)
	f.str(keyFormattedBody, true, ReasonSchema)
	return format == richtext.Format
}

func decodeContentRelation(f *fields, c *Content) bool {
	if !f.has(keyRelatesTo) {
		return true
	}
	rel, ok := decodeRelation(f.need(keyRelatesTo, ReasonSchema))
	c.Relation = rel
	return ok
}

// typedKey is the content's one typed key when it is one of keys; "" otherwise.
func typedKey(content Value, keys []string) string {
	found := ""
	for _, k := range typedKeys {
		if _, ok := content.Get(k); ok {
			if found != "" {
				return ""
			}
			found = k
		}
	}
	if !slices.Contains(keys, found) {
		return ""
	}
	return found
}

// version is A 3.1 over a typed object: `v` an integer, then major 1 and no `features`.
func version(obj Value) string {
	v, ok := obj.Get("v")
	if !ok || v.kind != KindInt {
		return ReasonSchema
	}
	if _, features := obj.Get("features"); v.i != WireMajor || features {
		return ReasonVersion
	}
	return ""
}

// relationAllowed is each key's relation: text none or a reply; a question none or a reply; a
// thread post the thread form, or a reply when it has no `n`; a ping by its verb (the
// verdict's); the rest none.
func relationAllowed(c Content) bool {
	switch c.Key {
	case KeyPing:
		return true
	case KeyText:
		return c.Relation.Kind != RelThread && (c.Text.Relay == nil || c.Relation.Kind == RelNone)
	case KeyQuestion:
		// A question root answering a human's post is a room-level reply to it (issue 124);
		// never a thread member.
		return c.Relation.Kind != RelThread
	case KeyThread:
		t := c.Thread
		switch {
		case t.N > 0 && t.Link != "":
			return c.Relation.Kind == RelReply && !t.Close && !t.Wait && !t.Reopen
		case t.N > 0:
			return c.Relation.Kind == RelThread && (!t.Close || !t.Wait) && (!t.Reopen || !t.Close && !t.Wait)
		}
		return c.Relation.Kind == RelThread && !t.Close && !t.Wait && !t.Reopen && t.Link == ""
	case KeyTokens:
		return c.Relation.IsAnswer()
	}
	return c.Relation.Kind == RelNone
}

// DecodeRetitle decodes a coordinator's retitle edit of its question (A 10.4): `m.relates_to`
// exactly an `m.replace` of a question root, and `m.new_content` a `teamchat.question` content
// with no relation. The reason is ReasonEdit for any other edit; the index checks the rest
// (the same sender, `n`, `asked_by`, `re`, `why` and `Question:` hash).
func DecodeRetitle(content Value) (Content, string) {
	f := readFields(content, ReasonEdit)
	rel := readFields(f.need(keyRelatesTo, ReasonEdit), ReasonEdit)
	root := rel.str("event_id", true, ReasonEdit)
	newContent := f.need(keyNewContent, ReasonEdit)
	switch {
	case f.rule != "" || rel.rule != "" || !exactKeys(rel.obj, "rel_type", "event_id"):
		return Content{}, ReasonEdit
	case rel.str("rel_type", true, ReasonEdit) != relReplace || !ValidEventID(root) || content.Size() > MaxContent:
		return Content{}, ReasonEdit
	}
	if _, has := newContent.Get(KeyQuestion); !has {
		return Content{}, ReasonEdit
	}
	c, reason := DecodeContent(newContent, []string{KeyQuestion})
	if reason != "" {
		return Content{}, reason
	}
	c.Retitles = root
	return c, ""
}

func sortedStrs(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return out
}

func decodePingObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	c.Ping = Ping{
		Verb:   f.str("verb", true, ReasonSchema),
		To:     sortedStrs(f.strs("to", true, ReasonSchema)),
		Ref:    f.str("ref", false, ReasonSchema),
		Branch: f.str("branch", false, ReasonSchema),
	}
	return f.rule
}

func decodeTextObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	c.Text = Text{To: sortedStrs(f.strs("to", true, ReasonSchema)), Text: f.str("text", true, ReasonSchema)}
	if raw, ok := f.object("relay", false, ReasonSchema); ok {
		rf := readFields(raw, ReasonSchema)
		r := Relay{Room: rf.str("room", true, ReasonSchema), ID: rf.str("id", true, ReasonSchema), Q: rf.integer("q", true, 0, ReasonSchema)}
		if rf.rule != "" || r.Room != PurposeQuestions || !ValidEventID(r.ID) || r.Q < 1 {
			return ReasonSchema
		}
		c.Text.Relay = &r
	}
	switch {
	case f.rule != "" || c.Text.Text == "":
		return ReasonSchema
	case len(c.Text.Text) > MaxText:
		return ReasonSize
	}
	return ""
}

func decodeNoticeObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	n := Notice{Event: f.str("event", true, ReasonSchema), To: sortedStrs(f.strs("to", true, ReasonSchema))}
	switch n.Event {
	case EventMoved:
		if f.has("subject") {
			return ReasonSchema
		}
	default:
		n.Subject = f.str("subject", true, ReasonSchema)
	}
	switch n.Event {
	case EventLeft:
		n.Reason = f.str("reason", true, ReasonSchema)
		if !slices.Contains(LeftReasons, n.Reason) {
			return ReasonSchema
		}
	case EventSilent:
		n.Reason = f.str("reason", true, ReasonSchema)
		if !slices.Contains(SilentReasons, n.Reason) {
			return ReasonSchema
		}
		n.Silent = readSilentDetail(f)
	case EventAdded, EventRole:
		n.Role = f.str("role", true, ReasonSchema)
		if !slices.Contains([]string{RoleCoordinator, RoleWorker, RoleLiaison}, n.Role) {
			return ReasonSchema
		}
	}
	if n.Event != EventSilent && slices.ContainsFunc(silentDetailKeys, f.has) {
		return ReasonSchema
	}
	if f.rule != "" || !slices.Contains(NoticeEvents, n.Event) {
		return ReasonSchema
	}
	c.Notice = n
	return ""
}

func decodeQuestionObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	q := Question{
		N:            f.integer("n", true, 0, ReasonSchema),
		AskedBy:      f.strs("asked_by", false, ReasonSchema),
		Re:           f.strs("re", false, ReasonSchema),
		RemindAfterS: f.integer("remind_after_s", false, 0, ReasonSchema),
		Why:          f.str("why", false, ReasonSchema),
		Handoff:      f.str("handoff", false, ReasonSchema),
	}
	switch {
	case f.has("why") && !slices.Contains(WhyWords, q.Why):
		return ReasonSchema
	case f.has("handoff") && q.Handoff == "":
		return ReasonSchema
	case f.rule != "" || q.N < 1 || q.N > MaxQuestionN || !strings.HasPrefix(c.Body, QuestionName(int(q.N))+" "):
		return ReasonSchema
	case !distinctList(q.AskedBy, 0, MaxAskedBy, func(string) bool { return true }) || !distinctList(q.Re, 0, MaxQuestionRe, ValidEventID):
		return ReasonSchema
	case f.has("remind_after_s") && (q.RemindAfterS < MinRemindS || q.RemindAfterS > MaxRemindS):
		return ReasonSchema
	case len(c.Body) > MaxQuestionBody:
		return ReasonSize
	}
	c.Question = q
	return ""
}

func decodeThreadObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	c.Thread = Thread{
		N:      f.integer("n", false, 0, ReasonSchema),
		Close:  f.boolean("close", false, ReasonSchema),
		Reopen: f.boolean("reopen", false, ReasonSchema),
		Wait:   f.boolean("wait", false, ReasonSchema),
		Link:   f.str("link", false, ReasonSchema),
	}
	c.Thread.Liaison = f.boolean("liaison", false, ReasonSchema)
	switch {
	case f.rule != "" || c.Thread.Liaison && (c.Thread.N < 1 || c.Thread.Close || c.Thread.Reopen || c.Thread.Wait || c.Thread.Link != "") || f.has("n") && (c.Thread.N < 1 || c.Thread.N > MaxQuestionN):
		return ReasonSchema
	case f.has("link") && !ValidEventID(c.Thread.Link):
		return ReasonSchema
	case len(c.Body) > MaxThreadBody:
		return ReasonSize
	}
	return ""
}

func decodeCarriedObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	k := Carried{
		Kind:              f.str("kind", true, ReasonSchema),
		From:              f.str("from", true, ReasonSchema),
		SentMs:            f.integer("sent_ms", true, 0, ReasonSchema),
		V1Event:           f.str("v1_event", true, ReasonSchema),
		Text:              f.str("text", false, ReasonSchema),
		PossibleDuplicate: f.boolean("possible_duplicate", false, ReasonSchema),
	}
	to := f.strs("to", true, ReasonSchema)
	if k.Kind == CarriedPing {
		k.Verb = f.str("verb", true, ReasonSchema)
		k.Ref = f.str("ref", false, ReasonSchema)
	} else if f.has("verb") || f.has("ref") {
		return ReasonSchema
	}
	switch {
	case f.rule != "" || !slices.Contains(CarriedKinds, k.Kind) || k.SentMs < 0 || !ValidEventID(k.V1Event) || len(to) != 1:
		return ReasonSchema
	case len(k.Text) > MaxCarriedText:
		return ReasonSize
	}
	k.To = to[0]
	c.Carried = k
	return ""
}

// Human is what a member reads of a human's message (A 7.5): the body with any reply fallback
// removed, the mentions, the reply (never a thread's fallback reply), the thread root, and for
// an edit the original it revises, with the new body and the new content's mentions.
type Human struct {
	Body        string
	Mentions    []string
	MentionRoom bool
	ReplyTo     string
	ThreadRoot  string
	// FallbackTo is the message a thread reply's client named by `is_falling_back` (the user
	// chose none); never ReplyTo, which is a message the user chose.
	FallbackTo string
	Revises    string
	// Image is whether the post says it is an image (issue 151): an image message, or a media
	// message that declares an image mimetype. It is the sender's word; the member judges the bytes.
	Image bool
}

// replyFallbackRe is the reply fallback's first line, `> <@user:server> ...` (P37).
var replyFallbackRe = regexp.MustCompile(`^> <@[^\s>:]+:[^\s>]+> `)

// DecodeHuman reads a human's message: `m.text` or a media type (else ignore `type`), a string
// body of at most MaxHumanBody bytes as sent (else `schema`, `size`), and nothing left after the
// reply fallback (ignore `empty`). A media message's text describes the media (mediaText); an edit
// of one is ignored. An edit without a well-formed original ID or new content is `edit`. A
// human's mentions and relation are read leniently: a malformed part is no mention, no relation.
func DecodeHuman(content Value) (Human, string) {
	mt := msgtype(content)
	media := slices.Contains(mediaTypes, mt)
	if mt != MsgText && !media {
		return Human{}, IgnoreType
	}
	f := readFields(content, ReasonSchema)
	body := f.str("body", true, ReasonSchema)
	switch {
	case f.rule != "":
		return Human{}, ReasonSchema
	case len(body) > MaxHumanBody:
		return Human{}, ReasonSize
	}
	if relType(content) == relReplace {
		if media {
			return Human{}, IgnoreType
		}
		return decodeEdit(content)
	}
	h := Human{}
	h.Mentions, h.MentionRoom = mentions(content)
	rel := readFields(f.optObject(keyRelatesTo, ""), "")
	inReply := readFields(rel.optObject(keyInReplyTo, ""), "").str("event_id", false, "")
	if rel.str("rel_type", false, "") == relThread {
		h.ThreadRoot = validID(rel.str("event_id", false, ""))
		if rel.boolean("is_falling_back", false, "") {
			h.FallbackTo, inReply = validID(inReply), ""
		}
	}
	h.ReplyTo = validID(inReply)
	if media {
		info := readFields(readFields(content, "").optObject("info", ""), "")
		mime := info.str("mimetype", false, "")
		h.Image = mt == MsgImage || mimeType.MatchString(mime) && strings.HasPrefix(mime, "image/")
		return humanBody(h, mediaText(mt, body, content))
	}
	if h.ReplyTo != "" && replyFallbackRe.MatchString(body) {
		body = stripReplyFallback(body)
	}
	return humanBody(h, body)
}

// mediaText describes a media message for the agent: its kind, the declared type and size when
// each is well formed (an absent or malformed one is left out, never guessed), and the file name
// last, since it is the sender's text. The bytes are never read; the media is fetched by its event.
func mediaText(msgType, name string, content Value) string {
	info := readFields(readFields(content, "").optObject("info", ""), "")
	text := "media: " + strings.TrimPrefix(msgType, "m.")
	if mime := info.str("mimetype", false, ""); mimeType.MatchString(mime) {
		text += "; type: " + mime
	}
	if size := info.integer("size", false, -1, ""); size >= 0 {
		text += "; size: " + strconv.FormatInt(size, 10) + " bytes"
	}
	if strings.TrimSpace(name) != "" {
		text += "; file: " + name
	}
	return text
}

func humanBody(h Human, body string) (Human, string) {
	switch {
	case len(body) > MaxHumanBody:
		return Human{}, ReasonSize
	case strings.TrimSpace(body) == "":
		return Human{}, IgnoreEmpty
	}
	h.Body = body
	return h, ""
}

func decodeEdit(content Value) (Human, string) {
	f := readFields(content, ReasonEdit)
	newContent := f.need(keyNewContent, ReasonEdit)
	rel := readFields(f.need(keyRelatesTo, ReasonEdit), ReasonEdit)
	h := Human{Revises: rel.str("event_id", true, ReasonEdit)}
	body := readFields(newContent, ReasonEdit).str("body", true, ReasonEdit)
	if f.rule != "" || rel.rule != "" || !ValidEventID(h.Revises) || msgtype(newContent) != MsgText {
		return Human{}, ReasonEdit
	}
	h.Mentions, h.MentionRoom = mentions(newContent)
	return humanBody(h, body)
}

func validID(id string) string {
	if ValidEventID(id) {
		return id
	}
	return ""
}

func msgtype(content Value) string {
	if t, ok := content.Get("msgtype"); ok && t.kind == KindString {
		return t.s
	}
	return ""
}

// mentions are `m.mentions.user_ids` (its strings) and whether `m.mentions.room` is true.
func mentions(content Value) ([]string, bool) {
	m := readFields(readFields(content, "").optObject(keyMentions, ""), "")
	var ids []string
	if list, ok := m.obj.Get("user_ids"); ok {
		for _, item := range list.items {
			if item.kind == KindString {
				ids = append(ids, item.s)
			}
		}
	}
	return ids, m.boolean("room", false, "")
}

// stripReplyFallback removes the leading `>` lines and the one blank line after them (P37).
func stripReplyFallback(body string) string {
	lines := strings.Split(body, "\n")
	i := 0
	for i < len(lines) && strings.HasPrefix(lines[i], ">") {
		i++
	}
	if i < len(lines) && lines[i] == "" {
		i++
	}
	return strings.Join(lines[i:], "\n")
}
