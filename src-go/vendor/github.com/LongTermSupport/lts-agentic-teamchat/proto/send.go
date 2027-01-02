package proto

import (
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/richtext"
)

// Outgoing is one composed event: the room it goes to (a purpose), its content, and the forge
// check its reference needs, which the sender runs before it posts (A 9.3). Admit then spends
// its flood budget.
type Outgoing struct {
	Purpose string
	// Room is the id of the breakout room the event goes to, when Purpose is PurposeBreakout; ""
	// for every room of the team's own.
	Room    string
	Content Value
	Forge   *ForgeCheck
	dupKey  string
	dedupe  bool
	report  bool
}

// DuplicateKey is the event's duplicate identity (A 11.2), for a sender that keeps its window
// by digest; "" for an event exempt from the window.
func (o Outgoing) DuplicateKey() string {
	if !o.dedupe {
		return ""
	}
	return o.dupKey
}

// QuestionPost is a question to compose (A 10.2): N is the admin's (a carried v1 question,
// D 5.6) and 0 for the coordinator, whose question takes the index's next number.
type QuestionPost struct {
	N            int64
	Text         string
	AskedBy, Re  []string
	RemindAfterS int64
	// Handoff hands the question to the team's active liaison; the post names it.
	Handoff bool
	// Quiet is refused: a question awaits the humans.
	Quiet bool
}

// ThreadPost is a coordinator's post in questions (A 10.3). With N it goes in Q<N>'s thread,
// answering the attached human post Answers when one is named; without N it is the reply to
// the unattached human post Answers. A post in the thread that answers nothing waits on the
// humans, `m.text` mentioning them all, unless it is a Note or a Close (quiet); a reply
// mentions only To, the human it answers ("" for none, quiet). Close closes Q<N>. Without N,
// Root is the thread an unattached post is in ("" for a top-level post, which becomes a new
// thread's root): a reply without N stays in the human's thread, never a plain reply in the
// room. With N and no Answers, Root is Q<N>'s event, which the question's own send answered:
// it lets a post open Q<N>'s thread before the index has folded the question's echo. Reopen
// puts a closed Q<N> back to open, quietly, and is refused on a question that is not closed.
// Quiet drops a reply's mention of To (Plan 00015); it is refused on a post that waits on the
// humans. Notify makes a Note mention every human, and is refused on any other post.
type ThreadPost struct {
	N                 int64
	Text              string
	Close, Note       bool
	Reopen            bool
	Quiet, Notify     bool
	Answers, To, Root string
}

// LinkPost is the link-back (A 10.3): the top-level reply to Post, a human post attached to Q<N>
// outside its thread, naming Link, the thread answer, by Permalink; it mentions To, Post's
// sender, unless Quiet.
type LinkPost struct {
	N                         int64
	Post, Link, To, Permalink string
	Quiet                     bool
}

// ThreadLinksPost is the message teamchat writes itself under a human's top-level Post (issue
// 159): it names the questions Qs, whose threads answer the post, and mentions To, the post's
// sender, unless Quiet. Room is the questions room, for the permalinks.
type ThreadLinksPost struct {
	Post, To, Room string
	Qs             []int64
	Quiet          bool
}

// RetitlePost is a coordinator's retitle of its own question Q<N> (A 10.4): Original is the
// question's root event as fetched, and Headline the new headline, which a closed question
// prefixes with ClosedTitle.
type RetitlePost struct {
	N        int64
	Headline string
	Original Event
}

// ClosedTitle is what a closed question's retitled headline starts with (the owner's v1 form).
const ClosedTitle = "✅ CLOSED — "

// editMarker starts an edit's fallback body, as Matrix clients write it.
const editMarker = "* "

// namedLink is a link a person reads as words; the address is bracketed, whatever it holds.
func namedLink(words, url string) string { return "[" + words + "](<" + url + ">)" }

// Permalink is the matrix.to link to an event of a room, which a link-back names.
func Permalink(roomID, eventID string) string { return "https://matrix.to/#/" + roomID + "/" + eventID }

// Composer builds what a sender posts, and refuses what a receiver would drop. Every composer
// refuses in one order, the first failure winning: the sender's class and role; what the
// content is built from (the question index's number and relation, `schema` and `target`; the
// body form of A 10.1-10.3, `body`); the receiver's own rules over the built content (decode,
// then the roster: `schema`, `size`, `target` and the rest); the secret check (`secret`); an
// open question asking the same (`duplicate`). The sender then runs the forge check and Admit
// spends the flood budget (the duplicate window, `rate`). Token is the sender's own access
// token (R43). Gate and Reports are the sender's flood state; the admin has neither (its posts
// are C's and D's, bounded by the change they record). Questions is the questions room's
// index, for the coordinator.
type Composer struct {
	Server, Self, Token string
	Roster              Roster
	Lookup              Lookup
	Gate                *SendGate
	Reports             *Window
	Questions           *QuestionIndex
	NowMs               int64
}

// Ping composes a ping (A 7.2, 8.1); answers is the ping it answers, "" for none. A worker's
// ping that names a human copies the coordinator (P21).
func (c Composer) Ping(p Ping, answers, display string) (Outgoing, error) {
	class, err := c.agent()
	if err != nil {
		return Outgoing{}, err
	}
	p.To = c.copyCoordinator(class, p.To)
	rel := Relation{}
	if answers != "" {
		rel = AnswerTo(answers)
	}
	obj := []Member{M("v", Int(WireMajor)), M("verb", Str(p.Verb)), M("to", strArray(p.To))}
	if p.Ref != "" {
		obj = append(obj, M("ref", Str(p.Ref)))
	}
	if p.Branch != "" {
		obj = append(obj, M("branch", Str(p.Branch)))
	}
	content := agentContent(MsgNotice, display, p.To, rel, KeyPing, kitted(obj))
	forge, err := c.checkMain(class, content)
	if err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(display); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(p.Verb, p.Ref, answers, p.To, "")
	return Outgoing{Purpose: PurposeMain, Content: content, Forge: forge, dupKey: key, dedupe: true}, nil
}

// Text composes agent text (A 7.3): `m.text` when it is to a human, so Element notifies them,
// else `m.notice`; replyTo is the event it replies to, "" for none.
func (c Composer) Text(t Text, replyTo, display string) (Outgoing, error) {
	class, err := c.agent()
	if err != nil {
		return Outgoing{}, err
	}
	t.To = c.copyCoordinator(class, t.To)
	msgtype, mentioned := MsgNotice, t.To
	if t.Quiet {
		mentioned = slices.DeleteFunc(slices.Clone(t.To), c.Roster.IsHuman)
	} else if slices.ContainsFunc(t.To, c.Roster.IsHuman) {
		msgtype = MsgText
	}
	rel := Relation{}
	if replyTo != "" {
		rel = ReplyTo(replyTo)
	}
	members := []Member{M("v", Int(WireMajor)), M("to", strArray(t.To)), M("text", Str(t.Text))}
	if r := t.Relay; r != nil {
		members = append(members, M("relay", Obj(M("room", Str(r.Room)), M("id", Str(r.ID)), M("q", Int(r.Q)))))
	}
	content := c.pilled(agentContent(msgtype, display, mentioned, rel, KeyText, kitted(members)), mentioned)
	if _, err := c.checkMain(class, content); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(t.Text, display); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey("text", "", replyTo, t.To, t.Text)
	return Outgoing{Purpose: PurposeMain, Content: content, dupKey: key, dedupe: true}, nil
}

// Notice composes a lifecycle notice (A 7.4): a member's own `left`, `disconnected`, `back` or `silent`,
// or the admin's `added`, `removed`, `parked`, `role` and `moved`, never about the probe. A
// notice is exempt from the duplicate window.
func (c Composer) Notice(n Notice, display string) (Outgoing, error) {
	obj := []Member{M("v", Int(WireMajor)), M("event", Str(n.Event))}
	if n.Subject != "" {
		obj = append(obj, M("subject", Str(n.Subject)))
	}
	if n.Reason != "" {
		obj = append(obj, M("reason", Str(n.Reason)))
	}
	if n.Role != "" {
		obj = append(obj, M("role", Str(n.Role)))
	}
	if n.Silent != nil {
		obj = append(obj, n.Silent.members()...)
	}
	obj = append(obj, M("to", strArray(sortedStrs(n.To))))
	content := agentContent(MsgNotice, display, n.To, Relation{}, KeyNotice, kitted(obj))
	if err := c.checkNotice(content); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(display); err != nil {
		return Outgoing{}, err
	}
	return Outgoing{Purpose: PurposeMain, Content: content, dupKey: DuplicateKey(KeyNotice, "", "", n.To, "")}, nil
}

// Carried composes the admin's carried item (A 7.7), to one current member; its text passes
// the secret check.
func (c Composer) Carried(k Carried, display string) (Outgoing, error) {
	if c.class() != SenderAdmin {
		return Outgoing{}, refused(ReasonSender, "only the admin carries")
	}
	obj := []Member{M("v", Int(WireMajor)), M("kind", Str(k.Kind))}
	if k.Kind == CarriedPing {
		obj = append(obj, M("verb", Str(k.Verb)))
		if k.Ref != "" {
			obj = append(obj, M("ref", Str(k.Ref)))
		}
	}
	obj = append(obj, M("from", Str(k.From)), M("sent_ms", Int(k.SentMs)), M("v1_event", Str(k.V1Event)),
		M("to", strArray([]string{k.To})), M("text", Str(k.Text)), M("possible_duplicate", Bool(k.PossibleDuplicate)))
	content := agentContent(MsgNotice, display, []string{k.To}, Relation{}, KeyCarried, Obj(obj...))
	dc, err := decodeSent(content, AdminMainKeys)
	if err != nil {
		return Outgoing{}, err
	}
	if reason := checkCarried(dc.Carried, c.Server); reason != "" {
		return Outgoing{}, refused(reason, "")
	}
	if _, member := c.Roster.Members[k.To]; !member {
		return Outgoing{}, refused(ReasonTarget, "a carried item goes to a current member")
	}
	if err := c.screen(k.Text, display); err != nil {
		return Outgoing{}, err
	}
	return Outgoing{Purpose: PurposeMain, Content: content}, nil
}

// Report composes a report (A 10.1): its text is the body, with no mentions, as `m.notice`.
func (c Composer) Report(text string) (Outgoing, error) {
	class, err := c.agent()
	switch {
	case err != nil:
		return Outgoing{}, err
	case class == SenderProbe:
		return Outgoing{}, refused(ReasonRole, "the probe sends pings only")
	}
	if _, err := ReportForm(text); err != nil {
		return Outgoing{}, err
	}
	content := formatted(Obj(M("msgtype", Str(MsgNotice)), M("body", Str(text)), M(keyMentions, Obj()), M(KeyReport, kitted([]Member{M("v", Int(WireMajor))}))))
	if _, err := decodeSent(content, ReportKeys); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(text); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(KeyReport, "", "", nil, text)
	return Outgoing{Purpose: PurposeReports, Content: content, dupKey: key, dedupe: true, report: true}, nil
}

// Question composes a question (A 10.2) as `m.text` mentioning every human: the coordinator's
// numbered by the index and refused `duplicate` when an open question asks the same, the
// admin's with its own number.
func (c Composer) Question(q QuestionPost) (Outgoing, error) {
	if q.Quiet {
		return Outgoing{}, refused(ReasonSchema, "--quiet contradicts ask-human: a question awaits the humans, so it always notifies them")
	}
	n, err := c.questionNumber(q.N)
	if err != nil {
		return Outgoing{}, err
	}
	body := QuestionName(int(n)) + " " + q.Text
	_, question, err := QuestionForm(n, body)
	if err != nil {
		return Outgoing{}, err
	}
	obj := []Member{M("v", Int(WireMajor)), M("n", Int(n)), M("asked_by", strArray(q.AskedBy)), M("re", strArray(q.Re))}
	if c.class() == SenderCoordinator {
		why, err := WhyOf(q.Text)
		if err != nil {
			return Outgoing{}, err
		}
		obj = append(obj, M("why", Str(why)))
	}
	if q.RemindAfterS != 0 {
		obj = append(obj, M("remind_after_s", Int(q.RemindAfterS)))
	}
	if q.Handoff {
		liaison, ok := c.Roster.Liaison()
		if !ok {
			return Outgoing{}, refused(ReasonTarget, "the team has no active liaison to hand the question to")
		}
		obj = append(obj, M("handoff", Str(liaison)))
	}
	content := c.pilled(agentContent(MsgText, body, c.Roster.Humans, questionRelation(q.Re), KeyQuestion, kitted(obj)), c.Roster.Humans)
	if _, err := decodeSent(content, QuestionKeys); err != nil {
		return Outgoing{}, err
	}
	for _, id := range q.AskedBy {
		if _, member := c.Roster.Members[id]; !member {
			return Outgoing{}, refused(ReasonTarget, "asked_by names members")
		}
	}
	if err := c.screen(q.Text); err != nil {
		return Outgoing{}, err
	}
	if open, dup := c.Questions.OpenDuplicate(question); dup && c.class() != SenderAdmin {
		return Outgoing{}, refused(ReasonDuplicate, QuestionName(int(open))+" is open with the same question")
	}
	key := DuplicateKey(KeyQuestion, "", "", nil, body)
	return Outgoing{Purpose: PurposeQuestions, Content: content, dupKey: key, dedupe: true}, nil
}

// questionRelation is a question root's relation: a room-level reply to the first post it
// answers (`--re`), so the human sees the link; no thread, which would make the root a member of
// that post's thread. None when the question answers no post. The `re` array keeps every post.
func questionRelation(re []string) Relation {
	if len(re) == 0 {
		return Relation{}
	}
	return ReplyTo(re[0])
}

// Thread composes the coordinator's post in questions (A 10.3): in a question's thread, its
// fallback reply the thread's latest event or the attached post it answers; or the reply to
// an unattached human post, which closes nothing.
func (c Composer) Thread(t ThreadPost) (Outgoing, error) {
	if c.class() == SenderLiaison {
		if err := liaisonThread(t); err != nil {
			return Outgoing{}, err
		}
	} else if class, err := c.agent(); err != nil || class != SenderCoordinator {
		return Outgoing{}, questionsRole(err)
	}
	if t.Reopen {
		if err := c.checkReopen(t); err != nil {
			return Outgoing{}, err
		}
	}
	rel, err := c.threadRelation(t)
	if err != nil {
		return Outgoing{}, err
	}
	body, err := threadText(t)
	if err != nil {
		return Outgoing{}, err
	}
	obj := []Member{M("v", Int(WireMajor))}
	if t.N > 0 {
		obj = append(obj, M("n", Int(t.N)))
	}
	if c.class() == SenderLiaison {
		obj = append(obj, M("liaison", Bool(true)))
	}
	if t.Close {
		obj = append(obj, M("close", Bool(true)))
	}
	if t.Reopen {
		obj = append(obj, M("reopen", Bool(true)))
	}
	msgtype, mentioned, waits, err := c.threadMention(t)
	if err != nil {
		return Outgoing{}, err
	}
	if waits {
		obj = append(obj, M("wait", Bool(true)))
	}
	content := c.pilled(agentContent(msgtype, body, mentioned, rel, KeyThread, kitted(obj)), mentioned)
	if _, err := decodeSent(content, QuestionKeys); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(body); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(KeyThread, "", rel.InReplyTo, nil, body)
	return Outgoing{Purpose: PurposeQuestions, Content: content, dupKey: key, dedupe: true}, nil
}

// liaisonThread is the one thread post a liaison makes (Plan 00004 Task 1.5): a quiet note in
// Q<N>'s thread. It waits on nobody, mentions nobody, answers, closes and reopens nothing, so it
// carries no authority and the coordinator, which drops every liaison post, is not touched by it.
func liaisonThread(t ThreadPost) error {
	switch {
	case t.N <= 0 || !t.Note:
		return refused(ReasonRole, "a liaison posts a quiet note in a question's thread only")
	case t.Notify || t.Close || t.Reopen || t.Answers != "" || t.To != "" || t.Root != "":
		return refused(ReasonRole, "a liaison's note neither notifies, answers, closes nor reopens")
	}
	return nil
}

// threadMention is who a thread post mentions and whether it waits on the humans: a reply
// mentions the human it answers; a post in Q<N>'s thread that answers nothing and is no note,
// close or reopen waits, mentioning them all; a note mentions them all only when Notify. Quiet
// leaves a reply with no mention, and is refused on a post that waits (Plan 00015).
func (c Composer) threadMention(t ThreadPost) (msgtype string, mentioned []string, waits bool, err error) {
	if err = checkThreadChoice(t); err != nil {
		return "", nil, false, err
	}
	switch {
	case t.Answers != "" && t.To != "" && !t.Quiet:
		if !c.Roster.IsHuman(t.To) {
			return "", nil, false, refused(ReasonTarget, "a reply mentions the human it answers")
		}
		return MsgText, []string{t.To}, false, nil
	case t.Answers == "" && t.N > 0 && t.Note && t.Notify && !t.Close && !t.Reopen:
		return MsgText, c.Roster.Humans, false, nil
	case t.Answers == "" && t.N > 0 && !t.Note && !t.Close && !t.Reopen:
		if t.Quiet {
			return "", nil, false, refused(ReasonSchema, "--quiet contradicts a thread post that waits on the humans; --note posts without notifying")
		}
		return MsgText, c.Roster.Humans, true, nil
	}
	return MsgNotice, nil, false, nil
}

// checkThreadChoice refuses the notify choice where it contradicts the post.
func checkThreadChoice(t ThreadPost) error {
	switch {
	case t.Quiet && t.Notify:
		return refused(ReasonSchema, "--quiet contradicts --notify")
	case t.Notify && (!t.Note || t.Close || t.Reopen || t.Answers != ""):
		return refused(ReasonSchema, "--notify applies to a thread --note only; any other post that answers a human already notifies")
	}
	return nil
}

// threadText is a thread post's body: its text, or for a blank reopen `Q<n> reopened.`.
func threadText(t ThreadPost) (string, error) {
	if t.Reopen && strings.TrimSpace(t.Text) == "" {
		return QuestionName(int(t.N)) + " reopened.", nil
	}
	return ThreadBody(t.N, t.Text, t.Close)
}

// checkReopen refuses a reopen that is not one: it names a question and nothing else (no close,
// no answered post), the question is kept and closed, and reopening it keeps the open questions
// within MaxOpenQuestions.
func (c Composer) checkReopen(t ThreadPost) error {
	if t.N == 0 || t.Close || t.Answers != "" {
		return refused(ReasonSchema, "a reopen names a question and neither closes nor answers a post")
	}
	q, ok := c.Questions.Question(t.N)
	switch {
	case !ok || q.Redacted():
		return refused(ReasonTarget, QuestionName(int(t.N))+" is not a question")
	case !q.Closed:
		return refused(ReasonTarget, QuestionName(int(t.N))+" is not closed")
	case c.Questions.Open() >= MaxOpenQuestions:
		return refused(ReasonTarget, "the team has "+strconv.Itoa(MaxOpenQuestions)+" open questions; close one before reopening "+QuestionName(int(t.N)))
	}
	return nil
}

// LinkBack composes the link-back (A 10.3): after the coordinator answered, in Q<N>'s thread,
// a human post attached to Q<N> outside it, one top-level reply to that post naming the
// answer, `m.text` mentioning the post's sender. It neither waits nor closes.
func (c Composer) LinkBack(l LinkPost) (Outgoing, error) {
	if class, err := c.agent(); err != nil || class != SenderCoordinator {
		return Outgoing{}, questionsRole(err)
	}
	if _, ok := c.Questions.Question(l.N); !ok {
		return Outgoing{}, refused(ReasonTarget, QuestionName(int(l.N))+" is not a question")
	}
	if attached, known := c.Questions.Attachment(l.Post); !known || attached != l.N {
		return Outgoing{}, refused(ReasonTarget, "the post linked back to is not attached to "+QuestionName(int(l.N)))
	}
	if !c.Roster.IsHuman(l.To) {
		return Outgoing{}, refused(ReasonTarget, "a link-back mentions the human whose post it answers")
	}
	body := QuestionName(int(l.N)) + ": answered in " + namedLink("its thread", l.Permalink)
	obj := kitted([]Member{M("v", Int(WireMajor)), M("n", Int(l.N)), M("link", Str(l.Link))})
	mentioned, msgtype := []string{l.To}, MsgText
	if l.Quiet {
		mentioned, msgtype = nil, MsgNotice
	}
	content := c.pilled(agentContent(msgtype, body, mentioned, ReplyTo(l.Post), KeyThread, obj), mentioned)
	if _, err := decodeSent(content, QuestionKeys); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(body); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(KeyThread, "", l.Post, nil, body)
	return Outgoing{Purpose: PurposeQuestions, Content: content, dupKey: key, dedupe: true}, nil
}

// ThreadLinks composes the one message an agent may leave under a human's top-level post (issue
// 159): a top-level reply to the post, written by teamchat from question numbers alone, each of
// which must name a question the team keeps. It is in the link form a link-back has (the first
// question's number and its root event), so an older kit reads it as it reads any link, and the
// body lists every thread's permalink. It neither waits nor closes.
func (c Composer) ThreadLinks(l ThreadLinksPost) (Outgoing, error) {
	if class, err := c.agent(); err != nil || class != SenderCoordinator {
		return Outgoing{}, questionsRole(err)
	}
	if len(l.Qs) == 0 {
		return Outgoing{}, refused(ReasonTarget, "name the question threads that answer the post")
	}
	if _, known := c.Questions.Attachment(l.Post); !known {
		return Outgoing{}, refused(ReasonTarget, "the post linked to is not a post this team holds")
	}
	if !c.Roster.IsHuman(l.To) {
		return Outgoing{}, refused(ReasonTarget, "the links mention the human whose post they answer")
	}
	names, links := make([]string, 0, len(l.Qs)), make([]string, 0, len(l.Qs))
	var first IndexedQuestion
	for i, n := range l.Qs {
		q, ok := c.Questions.Question(n)
		switch {
		case !ok || q.Redacted() || q.Provisional:
			return Outgoing{}, refused(ReasonTarget, QuestionName(int(n))+" is not a question")
		case slices.Contains(l.Qs[:i], n):
			return Outgoing{}, refused(ReasonTarget, QuestionName(int(n))+" is named twice")
		}
		if i == 0 {
			first = q
		}
		names, links = append(names, QuestionName(int(n))), append(links, namedLink("thread of "+QuestionName(int(n)), Permalink(l.Room, q.EventID)))
	}
	body := strings.Join(names, ", ") + ": answered in their threads: " + strings.Join(links, ", ")
	obj := kitted([]Member{M("v", Int(WireMajor)), M("n", Int(l.Qs[0])), M("link", Str(first.EventID))})
	mentioned, msgtype := []string{l.To}, MsgText
	if l.Quiet {
		mentioned, msgtype = nil, MsgNotice
	}
	content := c.pilled(agentContent(msgtype, body, mentioned, ReplyTo(l.Post), KeyThread, obj), mentioned)
	if _, err := decodeSent(content, QuestionKeys); err != nil {
		return Outgoing{}, err
	}
	if err := c.screen(body); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(KeyThread, "", l.Post, nil, body)
	return Outgoing{Purpose: PurposeQuestions, Content: content, dupKey: key, dedupe: true}, nil
}

// Retitle composes the coordinator's retitle of its own question (A 10.4): a quiet `m.replace`
// edit of the root whose new content is the root's own `teamchat.question` and sections under
// the new headline, `Q<n> ✅ CLOSED — <headline>` once the question is closed.
func (c Composer) Retitle(r RetitlePost) (Outgoing, error) {
	if class, err := c.agent(); err != nil || class != SenderCoordinator {
		return Outgoing{}, questionsRole(err)
	}
	q, ok := c.Questions.Question(r.N)
	switch {
	case !ok || q.Redacted() || q.Provisional:
		return Outgoing{}, refused(ReasonTarget, QuestionName(int(r.N))+" is not a question this index keeps")
	case r.Original.ID != q.EventID || r.Original.Sender != c.Self || q.From != c.Self:
		return Outgoing{}, refused(ReasonTarget, QuestionName(int(r.N))+" was asked by another seat; only its sender can edit it")
	}
	original, err := decodeSent(r.Original.Content, []string{KeyQuestion})
	if err != nil {
		return Outgoing{}, err
	}
	headline := strings.TrimPrefix(strings.TrimSpace(r.Headline), ClosedTitle)
	if strings.Contains(headline, "\n") {
		return Outgoing{}, refused(ReasonBody, "the headline is one line")
	}
	if q.Closed {
		headline = ClosedTitle + headline
	}
	body := QuestionName(int(r.N)) + " " + headline
	if _, rest, found := strings.Cut(original.Body, "\n"); found {
		body += "\n" + rest
	}
	if _, _, err := QuestionForm(r.N, body); err != nil {
		return Outgoing{}, err
	}
	obj := typedObject(r.Original.Content, KeyQuestion)
	newContent := formatted(agentContent(MsgText, body, c.Roster.Humans, Relation{}, KeyQuestion, obj))
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str(editMarker+body)), M(keyMentions, Obj()),
		M(keyNewContent, newContent), M(keyRelatesTo, Obj(M("rel_type", Str(relReplace)), M("event_id", Str(q.EventID)))))
	if _, reason := DecodeRetitle(content); reason != "" {
		return Outgoing{}, refused(reason, "")
	}
	if err := c.screen(headline); err != nil {
		return Outgoing{}, err
	}
	key := DuplicateKey(relReplace, "", q.EventID, nil, body)
	return Outgoing{Purpose: PurposeQuestions, Content: content, dupKey: key, dedupe: true}, nil
}

// Admit spends a composed event's flood budget, or refuses it having spent nothing: the report
// window (`report_per_hour`), then the duplicate window and the bucket (A 11.1, 11.2). The
// admin's posts are not limited.
func (c Composer) Admit(out Outgoing) error {
	if c.class() == SenderAdmin {
		return nil
	}
	limit := c.Roster.Limits.ReportPerHour
	if out.report && int64(c.Reports.Count(c.Self, ReportWindowMs, c.NowMs)) >= limit {
		return refused(ReasonRate, DetailReportPerHour)
	}
	if reason := c.Gate.Admit(c.Roster.Limits, out.dupKey, out.dedupe, c.NowMs); reason != "" {
		return refused(reason, "")
	}
	if out.report {
		c.Reports.Admit(c.Self, limit, ReportWindowMs, c.NowMs)
	}
	return nil
}

func (c Composer) class() SenderClass { return c.Roster.Sender(c.Self, c.Server) }

// agent is the sender's class when it is a coordinator, a worker or the probe; else `sender`.
func (c Composer) agent() (SenderClass, error) {
	switch class := c.class(); class {
	case SenderCoordinator, SenderWorker, SenderProbe:
		return class, nil
	case SenderNone, SenderAdmin, SenderHuman, SenderLiaison:
	}
	return SenderNone, refused(ReasonSender, "not an active agent member of the team")
}

// copyCoordinator is a worker's addressees with the coordinator added when they hold a human
// (P21), sorted.
func (c Composer) copyCoordinator(class SenderClass, to []string) []string {
	to = sortedStrs(to)
	coordinator, ok := c.Roster.Coordinator()
	if class == SenderWorker && ok && slices.ContainsFunc(to, c.Roster.IsHuman) && !slices.Contains(to, coordinator) {
		to = sortedStrs(append(to, coordinator))
	}
	return to
}

// checkMain is a member's main-room content judged as its receivers judge it (A 7.6 rule 08):
// the probe sends pings only, then the roster's rules; it gives the forge check a ping needs.
func (c Composer) checkMain(class SenderClass, content Value) (*ForgeCheck, error) {
	if _, ping := content.Get(KeyPing); class == SenderProbe && !ping {
		return nil, refused(ReasonRole, "the probe sends pings only")
	}
	dc, err := decodeSent(content, MainKeys)
	if err != nil {
		return nil, err
	}
	_, reason, forge := c.Roster.checkAgent(c.Self, class, dc, probeCheckOf(c.Lookup, c.Roster, dc))
	switch {
	case reason == "":
	case dc.Key == KeyPing && (reason == ReasonRef || reason == ReasonAllowlist || reason == ReasonExcluded):
		return nil, refused(reason, c.Roster.RefCause(dc.Ping))
	case dc.Key == KeyPing && reason == ReasonRole && probeOnly(dc.Ping.Verb):
		return nil, refused(reason, ProbeOnlyDetail(dc.Ping.Verb))
	default:
		return nil, refused(reason, "")
	}
	if err := c.addresseesTake(dc); err != nil {
		return nil, err
	}
	return forge, nil
}

// addresseesTake refuses the addressees a receiver would not take (issue #422): the sender
// itself, whose own event its receiver ignores, and, for a relay (a human's post passed on), an
// agent whose roster entry says `human_text: false`, which takes no human text (rule 08).
// Either would be "sent" and never seen.
func (c Composer) addresseesTake(dc Content) error {
	to := addressees(dc)
	if slices.Contains(to, c.Self) {
		return refused(ReasonTarget, "the addressees name this member itself, which never receives its own message")
	}
	if dc.Key != KeyText || dc.Text.Relay == nil {
		return nil
	}
	for _, id := range to {
		if _, agent := c.Roster.Members[id]; agent && !c.Roster.HumanText(id) {
			return refused(ReasonTarget, id+" takes no human text (its roster entry says human_text false), so it would drop this relayed human post")
		}
	}
	return nil
}

// checkNotice is a notice judged by the rules for its sender: the admin's under rule 06, never
// a member's own event and never about the probe; a member's under rule 08.
func (c Composer) checkNotice(content Value) error {
	if c.class() != SenderAdmin {
		class, err := c.agent()
		if err != nil {
			return err
		}
		_, err = c.checkMain(class, content)
		return err
	}
	dc, err := decodeSent(content, AdminMainKeys)
	if err != nil {
		return err
	}
	n := dc.Notice
	if MemberNotice(n.Event) || n.Subject != "" && c.Roster.Members[n.Subject].Role == RoleProbe {
		return refused(ReasonTarget, "the admin posts no notice about the probe or for a member's session")
	}
	if reason := c.Roster.checkAdminNotice(n); reason != "" {
		return refused(reason, "")
	}
	return nil
}

// questionNumber is the coordinator's next number (it names none) or the admin's own.
func (c Composer) questionNumber(n int64) (int64, error) {
	switch class := c.class(); {
	case class == SenderAdmin && n > 0:
		return n, nil
	case class == SenderAdmin || class == SenderCoordinator && n != 0:
		return 0, refused(ReasonSchema, "only the admin numbers a question")
	case class == SenderCoordinator:
		return c.Questions.Next(), nil
	}
	_, err := c.agent()
	return 0, questionsRole(err)
}

// threadRelation is a thread post's relation from the index: Q<N>'s thread, or the reply to an
// unattached human post in its thread (Root's, or a new one rooted at the post); else `target`.
func (c Composer) threadRelation(t ThreadPost) (Relation, error) {
	attached, known := c.Questions.Attachment(t.Answers)
	if t.N == 0 {
		switch {
		case t.Answers == "" || !known || attached != 0 || t.Close:
			return Relation{}, refused(ReasonTarget, "a reply without a question answers an unattached human post and closes nothing")
		case t.Root == "":
			return InThread(t.Answers, t.Answers, true), nil
		case t.Root == t.Answers || !ValidEventID(t.Root):
			return Relation{}, refused(ReasonTarget, "the thread root is another event than the post answered")
		}
		return InThread(t.Root, t.Answers, false), nil
	}
	q, ok := c.Questions.Question(t.N)
	switch {
	case !ok && t.Answers != "" && t.Root != "" && known && attached == 0 && ValidEventID(t.Root) && t.Root != t.Answers:
		// The closed window dropped the question, yet the human's post is in the thread rooted
		// at its event: the answer stays in that thread, naming its number.
		return InThread(t.Root, t.Answers, false), nil
	case !ok:
		return Relation{}, refused(ReasonTarget, QuestionName(int(t.N))+" is not a question")
	case t.Answers == "" && t.Root != "":
		return openerRelation(q, t.Root)
	case t.Answers == "" && q.EventID == "":
		return Relation{}, refused(ReasonTarget, QuestionName(int(t.N))+" is not posted yet")
	case t.Answers == "":
		return InThread(q.EventID, q.Latest, true), nil
	case !known || attached != t.N:
		return Relation{}, refused(ReasonTarget, "the post answered is not attached to "+QuestionName(int(t.N)))
	}
	return InThread(q.EventID, t.Answers, false), nil
}

// openerRelation is the thread form of a post in q's thread that names its root: the question's
// own send answered that id, so it stands for a question the index holds only provisionally (no
// echo folded yet, no event id); once the index knows the question, root must be its event.
func openerRelation(q IndexedQuestion, root string) (Relation, error) {
	switch {
	case !ValidEventID(root) || q.EventID != "" && q.EventID != root || q.EventID == "" && !q.Provisional:
		return Relation{}, refused(ReasonTarget, "the thread root is not "+QuestionName(int(q.N))+"'s event")
	case q.EventID == "":
		return InThread(root, root, true), nil
	}
	return InThread(q.EventID, q.Latest, true), nil
}

// screen is A 7.3's secret check over each free text the member posts, its own token included.
func (c Composer) screen(texts ...string) error {
	for _, text := range texts {
		if name, line, found := SecretLine(text, c.Token); found {
			return &RefusalError{Reason: ReasonSecret, Detail: name, Line: line}
		}
	}
	return nil
}

func questionsRole(err error) error {
	if err != nil {
		return err
	}
	return refused(ReasonRole, "only the coordinator posts in questions")
}

// decodeSent is DecodeContent as a refusal.
func decodeSent(content Value, keys []string) (Content, error) {
	c, reason := DecodeContent(content, keys)
	if reason != "" {
		return Content{}, refused(reason, "")
	}
	return c, nil
}

// formatted is content with its body's HTML added beside the body (A 7.1 `format`, Plan 00241
// Phase 3), for the posts a person reads as an agent wrote them: reports, questions, thread posts
// and agent text. The HTML is display only, so when it would take the content past MaxContent
// the content goes as it was, its plain body complete, rather than being refused for it.
func formatted(content Value) Value { return formattedAfter(content, "") }

// pilled is formatted with a pill, the link a Matrix client draws as a mention, on a last line of
// the HTML for each human of the team record among mentioned, so a client highlights the post
// whatever its text says. It goes last, never first: a client titles a thread by the first line,
// so a mention up front would title every thread with the human's name (issue 54). An id that is
// no human of the record gets none, and a post that mentions no human (a note, a close, a
// report) is as formatted makes it. The plain body is never changed.
func (c Composer) pilled(content Value, mentioned []string) Value {
	var tail strings.Builder
	for _, id := range sortedStrs(mentioned) {
		name, ok := Localpart(id, c.Server)
		if !ok || !c.Roster.IsHuman(id) {
			continue
		}
		tail.WriteString(`<br><a href="https://matrix.to/#/` + html.EscapeString(id) + `">` + html.EscapeString(name) + `</a>`)
	}
	return formattedAfter(content, tail.String())
}

// formattedAfter is formatted with tail, HTML, after the body's own.
func formattedAfter(content Value, tail string) Value {
	members := make([]Member, 0, len(content.Members())+2)
	for _, m := range content.Members() {
		members = append(members, m)
		if m.Key == "body" {
			members = append(members, M(keyFormat, Str(richtext.Format)), M(keyFormattedBody, Str(richtext.HTML(m.Val.Str())+tail)))
		}
	}
	if with := Obj(members...); with.Size() <= MaxContent {
		return with
	}
	return content
}

// kitted is a typed object of these members with this kit's `kit` last (A 7.1, C7 of Plan
// 00267), which an older kit ignores.
func kitted(members []Member) Value {
	return Obj(append(members, M("kit", Int(KitLevel)))...)
}

// typedObject is content's typed object under key, which the caller has decoded.
func typedObject(content Value, key string) Value {
	for _, m := range content.Members() {
		if m.Key == key {
			return m.Val
		}
	}
	return Obj()
}

// agentContent is A 7.1's shape: msgtype, body, the mentions of the addressees sorted, the
// relation when there is one, and the typed object.
func agentContent(msgtype, body string, mentioned []string, rel Relation, key string, obj Value) Value {
	mentions := Obj()
	if len(mentioned) > 0 {
		mentions = Obj(M("user_ids", strArray(sortedStrs(mentioned))))
	}
	members := []Member{M("msgtype", Str(msgtype)), M("body", Str(body)), M(keyMentions, mentions)}
	if rel.Kind != RelNone {
		members = append(members, M(keyRelatesTo, rel.Encode()))
	}
	return Obj(append(members, M(key, obj))...)
}
