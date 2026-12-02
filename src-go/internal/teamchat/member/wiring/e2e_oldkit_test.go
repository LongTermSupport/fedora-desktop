package wiring

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 Task 6.3, old-kit interop (DESIGN C7, D's last row), end to end. peer stands for a
// member on a kit too old to know receipts: it has no link, and what it posts carries no `kit`.

// pShort is peer's short name, what C's --to names it by.
const pShort = "myrepo.3"

// oldKitText is peer's text to to with no `kit`, as a kit older than receipts sends it.
func oldKitText(w *world, to, text string) map[string]any {
	m := composed(w, text)
	obj := textObj(m)
	delete(obj, "kit")
	obj["to"] = []string{w.user(to)}
	return m
}

// postAs posts content m as local in main: its event id.
func (w *world) postAs(local string, m map[string]any) string {
	w.t.Helper()
	data, err := json.Marshal(m)
	check(w.t, err)
	id, err := w.client(local).Send(w.t.Context(), w.main, proto.MessageType, "", data)
	check(w.t, err)
	return id
}

// An old kit's text is delivered as any other, so C learns peer's kit is older (0); C's say to
// peer then has no receipt, and its status says so as "cannot confirm" (confirmable false),
// never delivered or bounced.
func TestE2EAnOldKitIsShownUnconfirmable(t *testing.T) {
	k := newWorld(t, fakeServer(t))
	cs := k.member(coord, coordSeat, "c").seated()
	cs.recvUntil(k.postAs(peer, oldKitText(k, coord, "from an old kit")))
	said := cs.posted(new("to the old kit\n"), "say", "--to", pShort, "--team", teamName)
	var got map[string]any
	eventually(t, func() bool {
		for _, r := range cs.records("status", said, "--team", teamName) {
			if r["kind"] == "receipt" && r["to"] == peer {
				got = r
			}
		}
		return got != nil && got["kit"] == float64(0)
	}, func() string { return describeRecords([]map[string]any{got}) })
	if got["state"] != "none" || got["confirmable"] != false {
		t.Fatalf("the old kit's receipt record: %v", got)
	}
}

// The loop guard against an old kit: a teamchat.receipt posted in main (where an old kit would
// have put it) is never bounced, whether or not it decodes, so a receipt cannot breed one; K's
// drop ledger, written in the batch that judged it, does not hold it. A text from the same
// sender after it, received, proves the receipt was judged first.
func TestE2EAReceiptInMainIsNeverBounced(t *testing.T) {
	k := newWorld(t, fakeServer(t))
	ks := k.seated()
	receipt := k.postAs(peer, map[string]any{
		"msgtype": "m.notice", "body": "a receipt",
		proto.KeyReceipt: map[string]any{"v": 1, "of": "$" + "nosucheventanywhere_aaaaaaaaaaaaaaaaaaaaaaa", "to": []string{k.user(me)}, "state": proto.ReceiptBounced, "reason": proto.ReasonRate, "at": 1},
	})
	ks.recvUntil(k.peerText("after the receipt"))
	for _, r := range ks.records("dropped", "--team", teamName) {
		if r["id"] == receipt {
			t.Fatalf("a receipt in main was bounced: %v", r)
		}
	}
}
