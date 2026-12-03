package teamsync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// minuteMS is the wall step between the window tests' posts.
const minuteMS = 60_000

// spaced posts n of alice's messages in main, a minute apart, and gives each one's time.
func (w *world) spaced(n int) []int64 {
	w.t.Helper()
	ts := make([]int64, n)
	for i := range n {
		w.clk.StepWall(minuteMS)
		ts[i] = w.clk.WallMS()
		w.say(alice, human("post "+string(rune('a'+i))))
	}
	return ts
}

// latest is History's read of the latest limit items, each a history record.
func latest(ctx context.Context, tm *Team, room string, limit int) ([]records.History, error) {
	got, err := tm.History(ctx, team.HistoryQuery{Room: room, Limit: limit})
	if err != nil {
		return nil, err
	}
	hs := make([]records.History, 0, len(got))
	for _, r := range got {
		h, ok := r.(records.History)
		if !ok {
			return nil, fmt.Errorf("a %s record in a read of the latest items", r.Kind())
		}
		hs = append(hs, h)
	}
	return hs, nil
}

// windowOf splits a window read into its history items' texts and its closing window record.
func windowOf(t *testing.T, got []records.Record) ([]string, records.Window) {
	t.Helper()
	if len(got) == 0 {
		t.Fatal("a window read gave no records: its window record is missing")
	}
	win, ok := got[len(got)-1].(records.Window)
	if !ok {
		t.Fatalf("the last record is %T, want the window record", got[len(got)-1])
	}
	var texts []string
	for _, r := range got[:len(got)-1] {
		h, ok := r.(records.History)
		if !ok {
			t.Fatalf("a window item is %T, want history", r)
		}
		hm, ok := h.Item.(records.Human)
		if !ok {
			t.Fatalf("a window item holds %T, want human", h.Item)
		}
		texts = append(texts, hm.Text)
	}
	return texts, win
}

// R81: the coordinator reads main by time window across page boundaries (pages of two events),
// oldest first, every event in the window and none outside it.
func TestHistoryWindowReadsAcrossPages(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	tm.pages = pageBound{size: 2, max: 2}
	ts := w.spaced(7)
	w.agentText(coord, "after the window", user(me))
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[1], UntilMS: ts[4]})
	check(t, err)
	texts, win := windowOf(t, got)
	if strings.Join(texts, ",") != "post b,post c,post d,post e" {
		t.Errorf("window items %v, want b to e", texts)
	}
	if win.Items != 4 || win.More || win.NextSinceMS != nil || win.SinceMS != ts[1] || win.UntilMS != ts[4] || win.Room != proto.PurposeMain {
		t.Errorf("window record %+v", win)
	}
}

// R81, R94: the window's read goes on past an empty page with an end token
// (project_empty_page_end).
func TestHistoryWindowReadsPastAnEmptyPage(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	ts := w.spaced(3)
	w.emptyPageFirst(w.ids.Main)
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[0], UntilMS: ts[2]})
	check(t, err)
	if texts, win := windowOf(t, got); strings.Join(texts, ",") != "post a,post b,post c" || win.Items != 3 {
		t.Errorf("window items %v (%+v), want a to c past the empty page", texts, win)
	}
}

// R81: a window holding more than --limit gives the oldest, and its window record names the
// next page's start, the time of the first item not given.
func TestHistoryWindowPages(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	ts := w.spaced(5)
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 2, SinceMS: ts[0], UntilMS: ts[4]})
	check(t, err)
	texts, win := windowOf(t, got)
	if strings.Join(texts, ",") != "post a,post b" || win.Items != 2 || !win.More || win.NextSinceMS == nil || *win.NextSinceMS != ts[2] {
		t.Fatalf("first page %v %+v", texts, win)
	}
	got, err = tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 2, SinceMS: *win.NextSinceMS, UntilMS: ts[4]})
	check(t, err)
	texts, next := windowOf(t, got)
	if strings.Join(texts, ",") != "post c,post d" || !next.More {
		t.Errorf("second page %v %+v", texts, next)
	}
}

// R81: a window with no event in it gives only its window record, of none.
func TestHistoryWindowEmpty(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	ts := w.spaced(3)
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[0] + 1, UntilMS: ts[1] - 1})
	check(t, err)
	texts, win := windowOf(t, got)
	if len(texts) != 0 || win.Items != 0 || win.More {
		t.Errorf("empty window %v %+v", texts, win)
	}
}

// R81: a window whose start lies past the read's page bound is refused, naming the bound,
// never given as if the window were whole.
func TestHistoryWindowPastTheBoundIsRefused(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	tm.pages = pageBound{size: 2, max: 2}
	tm.windowPages = 2
	ts := w.spaced(7)
	_, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[0], UntilMS: ts[6]})
	if !isCode(err, exits.CodeUsage) || !strings.Contains(err.Error(), "4 events back") {
		t.Fatalf("a window past the bound: %v", err)
	}
}

// R81: the window is the coordinator's; a worker is refused by role, told why.
func TestHistoryWindowIsTheCoordinators(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	ts := w.spaced(2)
	_, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[0], UntilMS: ts[1]})
	if !isCode(err, exits.CodeRole) || !strings.Contains(err.Error(), "only the coordinator") {
		t.Fatalf("a worker's window read: %v", err)
	}
	if _, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 2}); err != nil {
		t.Errorf("a worker's latest read: %v", err)
	}
}

// R81: --shape gives every event of the room, a teamchat item or not, without its body: its
// type, time, sender and role, relation and size.
func TestHistoryShapeHasNoBody(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	root := w.say(alice, human("a secret body"))
	w.say(alice, reply("another secret body", root))
	w.agentText(peer, "a secret say", user(me))
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 3, Shape: true})
	check(t, err)
	if len(got) != 3 {
		t.Fatalf("shape %+v", got)
	}
	raw, err := json.Marshal(got)
	check(t, err)
	if strings.Contains(string(raw), "secret") {
		t.Fatalf("a shape record holds a body: %s", raw)
	}
	first, ok := got[0].(records.Shape)
	if !ok || first.ID != root || first.Type != proto.MessageType || first.Role != "human" || first.From != alice || first.Item == nil || *first.Item != records.KindHuman || first.Bytes < len("a secret body") || first.Rel != nil {
		t.Errorf("first shape %+v", got[0])
	}
	second, ok := got[1].(records.Shape)
	if !ok || second.Rel == nil || *second.Rel != "m.in_reply_to" || second.RelTo == nil || *second.RelTo != root {
		t.Errorf("reply shape %+v", got[1])
	}
	if third, ok := got[2].(records.Shape); !ok || third.Role != "worker" || third.Item == nil || *third.Item != records.KindPeer {
		t.Errorf("say shape %+v", got[2])
	}
}

// R81: a shape read in a window holds events of every type, a state event included, which the
// item read leaves out.
func TestHistoryShapeWindowHoldsEveryType(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	w.clk.StepWall(minuteMS)
	since := w.clk.WallMS()
	w.writeRoster(w.readRoster())
	w.say(alice, human("body"))
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: since, UntilMS: w.clk.WallMS(), Shape: true})
	check(t, err)
	var types []string
	for _, r := range got[:len(got)-1] {
		s, ok := r.(records.Shape)
		if !ok {
			t.Fatalf("a shape window item is %T", r)
		}
		types = append(types, s.Type)
		if s.Type == proto.RosterType && (s.Role != "admin" || s.Item != nil) {
			t.Errorf("roster shape %+v", s)
		}
	}
	if strings.Join(types, ",") != proto.RosterType+","+proto.MessageType {
		t.Errorf("shape types %v", types)
	}
}

// R81 review: a page never ends inside a millisecond, so paging by next_since_ms gives every
// item once even when several share one: a cut inside a run of one time moves back to its
// start, and a page that would hold only part of its first run holds the whole run.
func TestHistoryWindowPagesNeverSplitAMillisecond(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	w.clk.StepWall(minuteMS)
	first := w.clk.WallMS()
	w.say(alice, human("a"))
	w.clk.StepWall(minuteMS)
	for _, b := range []string{"b", "c", "d"} {
		w.say(alice, human(b))
	}
	w.clk.StepWall(minuteMS)
	w.say(alice, human("e"))
	until := w.clk.WallMS()
	var all []string
	since, pages := first, 0
	for ; pages < 5; pages++ {
		got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 2, SinceMS: since, UntilMS: until})
		check(t, err)
		texts, win := windowOf(t, got)
		all = append(all, texts...)
		if !win.More {
			break
		}
		since = *win.NextSinceMS
	}
	if strings.Join(all, ",") != "a,b,c,d,e" || pages != 2 {
		t.Errorf("paged %v in %d more pages, want a to e once each in pages a | b c d | e", all, pages)
	}
}

// R81 review: an event the window reads that does not read as its sender's is counted as
// left out, so the window record never claims every event was given.
func TestHistoryWindowCountsWhatItLeavesOut(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	ts := w.spaced(1)
	w.say(peer, human("not teamchat"))
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 100, SinceMS: ts[0], UntilMS: w.clk.WallMS()})
	check(t, err)
	texts, win := windowOf(t, got)
	if len(texts) != 1 || win.Items != 1 || win.LeftOut != 1 {
		t.Errorf("window %v %+v, want one item and one left out", texts, win)
	}
}

// R81 review: an event with no origin_server_ts is an error, never read as the epoch (which
// would end a window's read early).
func TestAnEventWithNoTimeIsRefused(t *testing.T) {
	if _, err := eventOf([]byte(`{"event_id":"$x","type":"m.room.message","sender":"@a:s","content":{}}`)); err == nil {
		t.Error("an event with no origin_server_ts was read")
	}
	ev, err := eventOf([]byte(`{"event_id":"$x","type":"m.room.message","sender":"@a:s","origin_server_ts":5,"content":{}}`))
	if err != nil || ev.TS != 5 {
		t.Errorf("an event with its time: %+v %v", ev, err)
	}
}
