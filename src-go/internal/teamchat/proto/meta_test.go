package proto

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

var metaRoom = "!" + strings.Repeat("A", 43)

// humanRooms is a team made before meta: its three human rooms only.
func humanRooms() RoomIDs {
	ids := allRooms()
	ids.Meta = ""
	return ids
}

// The room purposes split into two closed sets by audience, which together are every purpose.
func TestPurposesSplitByAudience(t *testing.T) {
	if !slices.Equal(HumanPurposes, []string{PurposeMain, PurposeReports, PurposeQuestions}) {
		t.Fatalf("human purposes %v", HumanPurposes)
	}
	if !slices.Equal(AgentPurposes, []string{PurposeMeta}) {
		t.Fatalf("agent purposes %v", AgentPurposes)
	}
	if !slices.Equal(Purposes(), slices.Concat(HumanPurposes, AgentPurposes)) {
		t.Fatalf("purposes %v", Purposes())
	}
	for _, p := range Purposes() {
		if HumanPurpose(p) == slices.Contains(AgentPurposes, p) {
			t.Fatalf("%s is in both sets or neither", p)
		}
	}
	if HumanPurpose("other") {
		t.Fatal("an unknown purpose is a human one")
	}
}

func TestRoomIDsListAndSlot(t *testing.T) {
	ids := allRooms()
	got := ids.List()
	want := []PurposeRoom{{PurposeMain, mainRoom}, {PurposeReports, reportsRoom}, {PurposeQuestions, questionsRoom}, {PurposeMeta, metaRoom}}
	if !slices.Equal(got, want) {
		t.Fatalf("list %v", got)
	}
	if len((&RoomIDs{Main: mainRoom}).Known()) != 1 {
		t.Fatal("Known lists a room not yet created")
	}
	var empty RoomIDs
	for _, p := range Purposes() {
		*empty.Slot(p) = "x" + p
	}
	if empty.Meta != "x"+PurposeMeta || empty.Reports != "x"+PurposeReports || empty.Slot("other") != nil {
		t.Fatalf("slots %+v", empty)
	}
}

// Meta is created last, after questions: re-running apply on a team that has the three human
// rooms asks for meta, and the roster is written only once it exists.
func TestDesiredAsksForMetaLast(t *testing.T) {
	r := testRoster(t)
	specs := Desired(testServer, r, humanRooms(), "", "")
	last := specs[len(specs)-1]
	if len(specs) != 4 || last.Purpose != PurposeMeta || last.RoomID != "" {
		t.Fatalf("a team without meta must ask for it: %+v", specs)
	}
	if hasState(specs[0], RosterType) {
		t.Fatal("the roster is written before meta exists")
	}
	main := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeMain)
	want := r
	want.Rooms = SideRooms{Reports: reportsRoom, Questions: questionsRoom, Meta: metaRoom}
	if !stateOf(t, main, RosterType).Equal(want.Encode()) || main.Invite == nil {
		t.Fatalf("roster in main = %s", stateOf(t, main, RosterType).Compact())
	}
}

// Meta is agents only: every member and no human, joined through main like reports, never invited.
func TestDesiredMetaIsAgentsOnly(t *testing.T) {
	r := testRoster(t)
	meta := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeMeta)
	agents := slices.Sorted(maps.Keys(r.Members))
	if !slices.Equal(meta.Members, agents) || meta.Invite != nil {
		t.Fatalf("meta members %v invite %v", meta.Members, meta.Invite)
	}
	cases := map[string]string{
		"m.room.name":       `{"name":"My team · agents · meta"}`,
		"m.room.join_rules": `{"join_rule":"restricted","allow":[{"type":"m.room_membership","room_id":"` + mainRoom + `"}]}`,
		"m.room.power_levels": `{"users":{},"users_default":10,"events_default":100,"state_default":100,` +
			`"invite":100,"kick":100,"ban":100,"redact":100,"notifications":{"room":100},"events":{"m.room.message":10}}`,
		LinkType: `{"v":1,"team":"myteam","purpose":"meta","main":"` + mainRoom + `"}`,
	}
	for typ, want := range cases {
		if got := string(stateOf(t, meta, typ).Compact()); got != want {
			t.Errorf("meta %s = %s\nwant %s", typ, got, want)
		}
	}
	if err := VerifySide(PurposeMeta, metaRoom, roomState(t, PurposeMeta, metaRoom), withMeta(r), anchors(workerID)); err != nil {
		t.Fatalf("meta's own spec does not verify: %v", err)
	}
}

func withMeta(r Roster) Roster {
	r.Rooms.Meta = metaRoom
	return r
}

// A team record from before meta still decodes, with no meta room; one with meta round-trips.
func TestRosterMetaIsOptional(t *testing.T) {
	r := testRoster(t)
	if r.Rooms.Meta != "" || strings.Contains(string(r.Encode().Compact()), `"meta"`) {
		t.Fatalf("a record without meta: %+v %s", r.Rooms, r.Encode().Compact())
	}
	back, err := DecodeRoster(withMeta(r).Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Rooms.Meta != metaRoom {
		t.Fatalf("a record with meta: %v %+v", err, back.Rooms)
	}
	for name, room := range map[string]string{"reports": reportsRoom, "questions": questionsRoom, "main": mainRoom, "grammar": "!short"} {
		bad := r
		bad.Rooms.Meta = room
		if err := bad.Validate(testServer, testTeam, mainRoom); rosterRule(err) != "rooms" {
			t.Errorf("meta %s: %v", name, err)
		}
	}
}

// Invites to meta are refused like reports': a member joins it through main.
func TestInviteToMetaRefused(t *testing.T) {
	r := withMeta(testRoster(t))
	if got := Invite(metaRoom, AdminID(testServer), AdminID(testServer), anchors(workerID), &r); got != InviteReject {
		t.Fatalf("invite to meta = %v", got)
	}
}

// Nothing but a report goes to the reports room: every other typed key is refused there, and a
// receipt is meta's alone.
func TestReportsRoomTakesReportsOnly(t *testing.T) {
	if !slices.Equal(ReportKeys, []string{KeyReport}) || !slices.Equal(MetaKeys, []string{KeyReceipt}) {
		t.Fatalf("reports keys %v meta keys %v", ReportKeys, MetaKeys)
	}
	content, err := ReceiptContent(Receipt{Of: "$" + strings.Repeat("e", 43), To: []string{workerID}, State: ReceiptDelivered, At: 1})
	if err != nil {
		t.Fatalf("receipt: %v", err)
	}
	if _, reason := DecodeContent(content, ReportKeys); reason == "" {
		t.Fatal("a receipt decodes as a reports room event")
	}
	if _, reason := DecodeContent(content, MetaKeys); reason != "" {
		t.Fatalf("a receipt does not decode in meta: %s", reason)
	}
}

// In meta, as in reports, every event is a fault no member acts on, owing no receipt; an
// agent's receipt is decoded onto its fault for the receipt reader.
func TestJudgeMeta(t *testing.T) {
	content, err := ReceiptContent(Receipt{Of: "$" + strings.Repeat("e", 43), To: []string{coordID}, State: ReceiptDelivered, At: 1})
	if err != nil {
		t.Fatalf("receipt: %v", err)
	}
	j := judge(t, coordID, PurposeMeta)
	v := j.Judge(mustParse(t, event(workerID, 1000, string(content.Compact()))))
	if v.Outcome != Fault || v.Content.Key != KeyReceipt || v.Content.Receipt.State != ReceiptDelivered {
		t.Fatalf("meta receipt verdict %+v", v)
	}
	if _, owes := j.Bounce(v); owes {
		t.Fatal("a meta event owes a bounce")
	}
}
