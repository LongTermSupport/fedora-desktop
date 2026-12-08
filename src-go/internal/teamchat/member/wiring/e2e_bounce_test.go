package wiring

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 Task 6.1 (DESIGN D): each row of DESIGN A's verdict table marked "bounce" that a
// sender can reach, forced end to end. K (me) and C (the coordinator) each run their own link
// over fakehs; a row's event is posted raw, past the composer, by peer (an agent with no link of
// its own) or alice (a human), and the row asserts (a) the bouncer posted exactly one
// teamchat.receipt for the event, bounced with the row's reason, to its sender, in the reports
// room; (c) the bouncer's `dropped` lists it with that reason; and (d) no receipt of a receipt.
// (b), the sender's `status <id>`, needs a send the sender's own link made, so it is held by
// the rows a link's send reaches (TestE2EARedactedSendBouncesToItsSender and the removal row);
// `status` reads the receipts this table finds, as engine/sentstatus_test.go proves.

// bounceRow is one forced drop: who posts it, its content, who bounces it and why.
type bounceRow struct {
	name   string
	poster string
	// content is the event's content, built over the world (its users, a composed text).
	content func(w *world) map[string]any
	// bouncer is K (me) or C (coord).
	bouncer, reason string
}

// composed is peer's text to me as the composer makes it, decoded to a map to be broken.
func composed(w *world, text string) map[string]any {
	w.t.Helper()
	var m map[string]any
	check(w.t, json.Unmarshal(w.peerTextContent(text), &m))
	return m
}

// textObj is the teamchat.text object of content m.
func textObj(m map[string]any) map[string]any {
	obj, ok := m[proto.KeyText].(map[string]any)
	if !ok {
		panic("no " + proto.KeyText + " in the composed content")
	}
	return obj
}

// humanTo is a human message of msgtype with body, mentioning to.
func humanTo(msgtype, body string, to ...string) map[string]any {
	return map[string]any{"msgtype": msgtype, "body": body, "m.mentions": map[string]any{"user_ids": to}}
}

// pingTo is a raw ping object of verb to to, with the fields a composed ping carries.
func pingTo(verb string, to ...string) map[string]any {
	return map[string]any{
		"msgtype": "m.text", "body": "ping " + verb,
		proto.KeyPing: map[string]any{"v": 1, "verb": verb, "to": to},
	}
}

var bounceRows = []bounceRow{
	{name: "version", poster: peer, bouncer: me, reason: proto.ReasonVersion, content: func(w *world) map[string]any {
		m := composed(w, "a text from a newer major")
		textObj(m)["v"] = 2
		return m
	}},
	{name: "features", poster: peer, bouncer: me, reason: proto.ReasonVersion, content: func(w *world) map[string]any {
		m := composed(w, "a text with features")
		textObj(m)["features"] = []string{"x"}
		return m
	}},
	{name: "size", poster: peer, bouncer: me, reason: proto.ReasonSize, content: func(w *world) map[string]any {
		m := composed(w, "a text over the content cap")
		m["body"] = strings.Repeat("x", proto.MaxContent+1)
		return m
	}},
	{name: "edit", poster: peer, bouncer: me, reason: proto.ReasonEdit, content: func(w *world) map[string]any {
		m := composed(w, "a text that edits")
		m["m.new_content"] = map[string]any{"msgtype": "m.text", "body": "edited"}
		return m
	}},
	{name: "target", poster: peer, bouncer: me, reason: proto.ReasonTarget, content: func(w *world) map[string]any {
		m := composed(w, "a text to me and an outsider")
		textObj(m)["to"] = []string{"@outsider:" + w.team.server, w.user(me)}
		return m
	}},
	{name: "verb", poster: peer, bouncer: me, reason: proto.ReasonVerb, content: func(w *world) map[string]any {
		return pingTo("nosuchverb", w.user(me))
	}},
	{name: "role", poster: peer, bouncer: me, reason: proto.ReasonRole, content: func(w *world) map[string]any {
		return pingTo(proto.VerbHalt, w.user(me))
	}},
	{name: "relation", poster: peer, bouncer: me, reason: proto.ReasonSchema, content: func(w *world) map[string]any {
		return pingTo(proto.VerbAck, w.user(me))
	}},
	{name: "human type", poster: alice, bouncer: me, reason: proto.IgnoreType, content: func(w *world) map[string]any {
		return humanTo("m.emote", "waves", w.user(me))
	}},
	{name: "human size", poster: alice, bouncer: me, reason: proto.ReasonSize, content: func(w *world) map[string]any {
		return humanTo("m.text", strings.Repeat("y", proto.MaxHumanBody+1), w.user(me))
	}},
	{name: "unheard", poster: alice, bouncer: coord, reason: proto.ReasonUnheard, content: func(*world) map[string]any {
		return humanTo("m.text", "to no agent at all")
	}},
}

// TestE2EEveryBounceRowBouncesOnce is Task 6.1's table.
func TestE2EEveryBounceRowBouncesOnce(t *testing.T) {
	k, _, ks, cs := pair(t, fakeServer(t))
	ids := map[string]string{}
	for _, row := range bounceRows {
		data, err := json.Marshal(row.content(k))
		check(t, err)
		id, err := k.client(row.poster).Send(t.Context(), k.main, proto.MessageType, "", data)
		check(t, err)
		ids[row.name] = id
	}
	bouncers := map[string]*session{me: ks, coord: cs}
	for _, row := range bounceRows {
		t.Run(row.name, func(t *testing.T) {
			id, by := ids[row.name], bouncers[row.bouncer]
			want := receiptSeen{of: id, sender: k.user(row.bouncer), to: k.user(row.poster), reason: row.reason}
			eventually(t, func() bool { return slices.Contains(k.bounces(), want) }, func() string {
				return "the reports room's bounces " + describeReceipts(k.bounces()) + "\n" + by.describe()
			})
			if n := countOf(k.bounces(), id); n != 1 {
				t.Errorf("%d bounces of %s, want one: %s", n, id, describeReceipts(k.bounces()))
			}
			if !by.droppedLists(id, row.reason) {
				t.Errorf("%s's dropped does not list %s as %s: %v", row.bouncer, id, row.reason, by.records("dropped", "--team", teamName))
			}
		})
	}
	k.noReceiptOfAReceipt()
}

// TestE2EARedactedSendBouncesToItsSender is DESIGN A row 3 with all four of D's checks: C's say,
// pending at K, is redacted by the admin; K bounces it `redacted`, its `dropped` lists it, and C's
// `status <id>` shows K's bounce.
func TestE2EARedactedSendBouncesToItsSender(t *testing.T) {
	k, _, ks, cs := pair(t, fakeServer(t))
	said := cs.posted(new("to be redacted\n"), "say", "--to", kShort, "--team", teamName)
	eventually(t, func() bool { return ks.inboxHolds(said) }, ks.describe)
	_, err := k.hs.admin.Redact(t.Context(), k.main, said, "", "")
	check(t, err)
	cs.awaitStatus(said, proto.ReceiptBounced, proto.ReasonRedacted)
	if !ks.droppedLists(said, proto.ReasonRedacted) {
		t.Errorf("K's dropped: %v", ks.records("dropped", "--team", teamName))
	}
	if n := countOf(k.bounces(), said); n != 1 {
		t.Errorf("%d bounces of %s: %s", n, said, describeReceipts(k.bounces()))
	}
	k.noReceiptOfAReceipt()
}

// receiptSeen is a bounced teamchat.receipt as the reports room holds it, without its own event
// id, so a row can be compared.
type receiptSeen struct{ of, sender, to, reason string }

// bounces are the bounced receipts in the reports room.
func (w *world) bounces() []receiptSeen {
	w.t.Helper()
	var out []receiptSeen
	for _, r := range w.receipts() {
		if r.state == proto.ReceiptBounced {
			out = append(out, receiptSeen{of: r.of, sender: r.sender, to: r.to, reason: r.reason})
		}
	}
	return out
}

// heldReceipt is any teamchat.receipt in the meta room.
type heldReceipt struct{ id, of, sender, to, state, reason string }

// receipts are every teamchat.receipt the meta room holds, read as K (me), whose link has
// joined it; none while it has not. The reports room holds none (issue 528).
func (w *world) receipts() []heldReceipt {
	w.t.Helper()
	page, err := w.client(me).Messages(w.t.Context(), w.meta, matrix.MessagesRequest{Dir: matrix.Forward, Limit: 1 << 10, Types: []string{proto.MessageType}})
	if err != nil {
		return nil
	}
	var out []heldReceipt
	for _, raw := range page.Chunk {
		var ev struct {
			ID      string `json:"event_id"`
			Sender  string `json:"sender"`
			Content struct {
				Receipt *struct {
					Of     string   `json:"of"`
					To     []string `json:"to"`
					State  string   `json:"state"`
					Reason string   `json:"reason"`
				} `json:"teamchat.receipt"`
			} `json:"content"`
		}
		check(w.t, json.Unmarshal(raw, &ev))
		r := ev.Content.Receipt
		if r == nil {
			continue
		}
		out = append(out, heldReceipt{id: ev.ID, sender: ev.Sender, of: r.Of, to: strings.Join(r.To, ","), state: r.State, reason: r.Reason})
	}
	return out
}

// noReceiptOfAReceipt is D (d): no receipt in the reports room is of another receipt.
func (w *world) noReceiptOfAReceipt() {
	w.t.Helper()
	all := w.receipts()
	for _, r := range all {
		if slices.ContainsFunc(all, func(x heldReceipt) bool { return x.id == r.of }) {
			w.t.Errorf("a receipt of a receipt: %+v", r)
		}
	}
}

func countOf(rs []receiptSeen, of string) int {
	n := 0
	for _, r := range rs {
		if r.of == of {
			n++
		}
	}
	return n
}

func describeReceipts(rs []receiptSeen) string {
	parts := make([]string, 0, len(rs))
	for _, r := range rs {
		parts = append(parts, r.of+" "+r.sender+"->"+r.to+" "+r.reason)
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

// droppedLists is whether the session's `dropped` lists id with reason.
func (s *session) droppedLists(id, reason string) bool {
	s.w.t.Helper()
	return slices.ContainsFunc(s.records("dropped", "--team", teamName), func(r map[string]any) bool {
		return r["kind"] == "dropped" && r["id"] == id && r["reason"] == reason
	})
}

// inboxHolds is whether the session's inbox lists id.
func (s *session) inboxHolds(id string) bool {
	s.w.t.Helper()
	return slices.ContainsFunc(s.records("inbox", "--team", teamName), func(r map[string]any) bool { return r["id"] == id })
}

// awaitStatus waits until the session's `status <id>` shows K's (me's) receipt in state, with
// reason ("" for none).
func (s *session) awaitStatus(id, state, reason string) {
	const to = me
	s.w.t.Helper()
	var last []map[string]any
	eventually(s.w.t, func() bool {
		last = s.records("status", id, "--team", teamName)
		return slices.ContainsFunc(last, func(r map[string]any) bool {
			reasonIs := r["reason"] == reason || reason == "" && r["reason"] == nil
			return r["kind"] == "receipt" && r["id"] == id && r["to"] == to && r["state"] == state && reasonIs
		})
	}, func() string { return "status " + id + ": " + describeRecords(last) + "\n" + s.describe() })
}

func describeRecords(recs []map[string]any) string {
	data, err := json.Marshal(recs)
	if err != nil {
		return err.Error()
	}
	return string(data)
}
