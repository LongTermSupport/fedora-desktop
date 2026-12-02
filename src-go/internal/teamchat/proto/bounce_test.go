package proto

import (
	"slices"
	"testing"
)

// bounceCase is one event judged by self in purpose's room, and the bounce self owes for it:
// none (to empty), or a bounced receipt to these ids with this reason.
type bounceCase struct {
	self, purpose, event string
	unheard              bool
	to                   []string
	reason               string
}

// TestBounceSelection is C2 and the order note of section A (Plan 00267): a member bounces only
// what was addressed to it, read best-effort from the raw object when the content does not
// decode; the coordinator bounces an agent event with no readable `to`, any loss in the questions
// room, and a human post no agent heard. Nobody bounces an outsider, the admin, a receipt, or
// an event that is not a loss.
func TestBounceSelection(t *testing.T) {
	outsider := UserID("mallory", testServer)
	badVerb := pingContent("frobnicate", []string{workerID}, "", "")
	v2Ping := `{"msgtype":"m.notice","body":"x","teamchat.ping":{"v":2,"verb":"review","to":["` + workerID + `"]}}`
	noTo := `{"msgtype":"m.notice","body":"x","teamchat.ping":{"v":2,"verb":"review"}}`
	untyped := `{"msgtype":"m.notice","body":"x"}`
	receipt := `{"msgtype":"m.notice","body":"x","teamchat.receipt":{"v":2,"of":"` + pingEvent + `","to":["` + workerID + `"]}}`
	empty := `{"msgtype":"m.text","body":""` + mention(workerID) + `}`
	toSelfPost := replyTo(selfEvent)
	atRoom := `,"m.mentions":{"room":true}`
	cases := map[string]bounceCase{
		"an unknown verb, judged by its addressee": {
			self: workerID, purpose: PurposeMain, event: event(coordID, 0, badVerb), to: []string{coordID}, reason: ReasonVerb,
		},
		"an unknown verb, judged by a member it does not name": {self: lxcWorkerID, purpose: PurposeMain, event: event(coordID, 0, badVerb)},
		"a newer major, its to read raw, by its addressee": {
			self: workerID, purpose: PurposeMain, event: event(coordID, 0, v2Ping), to: []string{coordID}, reason: ReasonVersion,
		},
		"a newer major, by a member it does not name": {self: lxcWorkerID, purpose: PurposeMain, event: event(coordID, 0, v2Ping)},
		"no readable to: the coordinator bounces it": {
			self: coordID, purpose: PurposeMain, event: event(workerID, 0, noTo), to: []string{workerID}, reason: ReasonVersion,
		},
		"no readable to: a worker does not":        {self: lxcWorkerID, purpose: PurposeMain, event: event(workerID, 0, noTo)},
		"no typed key at all: the coordinator":     {self: coordID, purpose: PurposeMain, event: event(workerID, 0, untyped), to: []string{workerID}, reason: ReasonSchema},
		"an outsider is never bounced":             {self: coordID, purpose: PurposeMain, event: event(outsider, 0, noTo)},
		"the admin is software, never bounced":     {self: coordID, purpose: PurposeMain, event: event(adminID, 0, untyped)},
		"a receipt is never given a receipt":       {self: workerID, purpose: PurposeMain, event: event(coordID, 0, receipt)},
		"a receipt with no to, to the coordinator": {self: coordID, purpose: PurposeMain, event: event(workerID, 0, `{"msgtype":"m.notice","body":"x","teamchat.receipt":{}}`)},
		"a delivered ping is no loss":              {self: workerID, purpose: PurposeMain, event: event(coordID, 0, pingContent("review", []string{workerID}, commitRef, ""))},
		"an agent post not to self is no loss":     {self: lxcWorkerID, purpose: PurposeMain, event: event(coordID, 0, pingContent("review", []string{workerID}, commitRef, ""))},
		"a human to a member without human text": {
			self: lxcWorkerID, purpose: PurposeMain, event: event(aliceID, 0, humanContent(mention(lxcWorkerID))), to: []string{aliceID}, reason: ReasonSender,
		},
		"a human post that mentions another member": {self: lxcWorkerID, purpose: PurposeMain, event: event(aliceID, 0, humanContent(mention(workerID)))},
		"an empty human post that mentions self": {
			self: workerID, purpose: PurposeMain, event: event(aliceID, 0, empty), to: []string{aliceID}, reason: IgnoreEmpty,
		},
		"an empty human post UH1 calls unheard, to self": {
			self: workerID, purpose: PurposeMain, event: event(aliceID, 0, empty), unheard: true, to: []string{aliceID}, reason: IgnoreEmpty,
		},
		"an empty human post UH1 calls unheard, coordinator": {self: coordID, purpose: PurposeMain, event: event(aliceID, 0, empty), unheard: true},
		"an empty human post, another member":                {self: coordID, purpose: PurposeMain, event: event(aliceID, 0, empty)},
		"a human post no agent heard, coordinator":           {self: coordID, purpose: PurposeMain, event: event(aliceID, 0, humanContent("")), unheard: true, to: []string{aliceID}, reason: ReasonUnheard},
		"a human post no agent heard, a worker":              {self: workerID, purpose: PurposeMain, event: event(aliceID, 0, humanContent("")), unheard: true},
		"a stale human reply to self's post": {
			self: workerID, purpose: PurposeMain, event: event(aliceID, 86_400_001, humanContent(toSelfPost)), to: []string{aliceID}, reason: ReasonStale,
		},
		"a stale human reply to another's post": {self: workerID, purpose: PurposeMain, event: event(aliceID, 86_400_001, humanContent(replyTo(otherEvent)))},
		"a stale @room post, a worker":          {self: workerID, purpose: PurposeMain, event: event(aliceID, 86_400_001, humanContent(atRoom))},
		"a stale @room post, the coordinator": {
			self: coordID, purpose: PurposeMain, event: event(aliceID, 86_400_001, humanContent(atRoom)), to: []string{aliceID}, reason: ReasonStale,
		},
		"an agent's post in questions, coordinator": {
			self: coordID, purpose: PurposeQuestions, event: event(workerID, 0, textContent([]string{coordID}, "")), to: []string{workerID}, reason: ReasonSender,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			j := judge(t, c.self, c.purpose)
			v := j.Judge(mustParse(t, c.event))
			b := Bouncer{Self: c.self, Server: testServer, Roster: j.Roster, Lookup: j.Lookup}
			got, ok := b.Bounce(v, c.purpose, c.unheard)
			if ok != (c.to != nil) {
				t.Fatalf("verdict %v %q: bounce %+v, owed %t; want owed %t", v.Outcome, v.Reason, got, ok, c.to != nil)
			}
			if !ok {
				return
			}
			if !slices.Equal(got.To, c.to) || got.Reason != c.reason {
				t.Fatalf("bounce = %+v, want to %v reason %q (verdict %v %q)", got, c.to, c.reason, v.Outcome, v.Reason)
			}
			if !slices.Contains(BounceReasons, got.Reason) {
				t.Fatalf("bounce reason %q is not a bounced receipt's", got.Reason)
			}
		})
	}
}

// TestRawTo is the best-effort `to` reader: the first typed object's `to` strings, whatever else
// in the object fails; nothing read when no typed object holds a list.
func TestRawTo(t *testing.T) {
	cases := map[string]struct {
		content string
		want    []string
		read    bool
	}{
		"a ping":           {pingContent("review", []string{workerID, coordID}, "", ""), []string{workerID, coordID}, true},
		"a newer major":    {`{"teamchat.text":{"v":9,"to":["` + workerID + `"],"zz":1}}`, []string{workerID}, true},
		"non-strings kept": {`{"teamchat.notice":{"to":[1,"` + workerID + `",null]}}`, []string{workerID}, true},
		"to not a list":    {`{"teamchat.ping":{"to":"` + workerID + `"}}`, nil, false},
		"no typed key":     {`{"body":"x","to":["` + workerID + `"]}`, nil, false},
		"typed not object": {`{"teamchat.ping":[1]}`, nil, false},
	}
	for name, c := range cases {
		got, read := RawTo(mustParse(t, c.content))
		if read != c.read || !slices.Equal(got, c.want) {
			t.Errorf("%s: RawTo = %v, %t; want %v, %t", name, got, read, c.want, c.read)
		}
	}
}
