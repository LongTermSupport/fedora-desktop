package teamsync

import (
	"reflect"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// liveIndex is the team's index at the head, read through its compose hold.
func liveIndex(t *testing.T, tm *Team) *proto.QuestionIndex {
	t.Helper()
	var idx *proto.QuestionIndex
	_, err := tm.Questions(t.Context(), func(v team.QuestionsView) ([]team.Placement, error) {
		idx = v.Index
		return nil, nil
	})
	check(t, err)
	return idx
}

// coordPost sends what compose makes from the team's live index as the coordinator, straight
// to the questions room, and waits until the team has folded it.
func (w *world) coordPost(tm *Team, compose func(proto.Composer) (proto.Outgoing, error)) string {
	w.t.Helper()
	c := proto.Composer{Server: server, Self: user(coord), Token: w.tokens[coord], Roster: w.readRoster(), Questions: liveIndex(w.t, tm)}
	out, err := compose(c)
	check(w.t, err)
	id, err := w.client(coord).Send(w.t.Context(), w.qroom(), proto.MessageType, "", out.Content.Compact())
	check(w.t, err)
	w.batchWith(lastIs(id))
	return id
}

// coordEvents counts every event of the questions room, as the coordinator reads it.
func (w *world) coordEvents() int {
	w.t.Helper()
	page, err := w.client(coord).Messages(w.t.Context(), w.qroom(), matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1 << 20})
	check(w.t, err)
	return len(page.Chunk)
}

// foldedTo waits for the store write whose fold ends at id.
func (w *world) foldedTo(id string) {
	w.t.Helper()
	for !lastIs(id)(w.batch()) {
		continue
	}
}

// forgetStore empties the engine's store, as a seat directory made fresh by a new take leaves
// it (a container recreated).
func (e *fakeEngine) forgetStore() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store = nil
}

// QX1 after a lost store: a coordinator whose seat directory is made fresh (a container
// recreated, the seat taken again) builds its question index again from the questions room
// alone, with the same numbers, states, threads and attachments the lost store held.
func TestQX1AnEmptiedStoreRebuildsTheSameQuestions(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	w.inQuestions(alice, false)
	w.inQuestions(coord, false)
	first := w.newTeam(withIndexBuilder())
	b := watchBuilds(first)
	r := w.startTeam(first)
	b.ended(t)
	ask := func(text string) func(proto.Composer) (proto.Outgoing, error) {
		return func(c proto.Composer) (proto.Outgoing, error) {
			return c.Question(proto.QuestionPost{Text: text + "\nContext: the deploy moved hosts.\nQuestion: " + text + "\nWhy a human: decision on the deploy"})
		}
	}
	q1 := w.coordPost(first, ask("Which port?"))
	w.coordPost(first, func(c proto.Composer) (proto.Outgoing, error) {
		return c.Thread(proto.ThreadPost{N: 1, Text: "settled: port 8080", Close: true})
	})
	// Q2 is placed where a rebuild's pages meet: the room ends 100 events after the event
	// before Q2, so Q2 is the oldest event of the second-oldest backward page.
	beforeQ2 := w.coordEvents()
	w.coordPost(first, ask("Which host?"))
	q3 := w.coordPost(first, ask("Which user?"))
	answer := w.sayIn(w.qroom(), alice, inThread("use deploy", q3))
	w.batchWith(lastIs(answer))
	loose := w.sayIn(w.qroom(), alice, human("is anyone there?"))
	w.batchWith(lastIs(loose))
	w.coordPost(first, func(c proto.Composer) (proto.Outgoing, error) {
		return c.Thread(proto.ThreadPost{N: 2, Text: "still waiting on this"})
	})
	filler := w.seed(w.qroom(), beforeQ2+pageSize-w.coordEvents())
	w.foldedTo(filler[len(filler)-1])
	// The newest event is main's, so the rebuild's backward read from the team's position holds
	// every event of questions.
	w.agentText(peer, "status?", user(coord))
	if got := w.coordEvents(); got != beforeQ2+pageSize {
		t.Fatalf("the questions room holds %d events, want %d", got, beforeQ2+pageSize)
	}
	want := liveIndex(t, first).State()
	if len(want.Questions) != 3 || !want.Questions[0].Closed || want.Questions[0].EventID != q1 {
		t.Fatalf("the first run's index %+v, want Q1 closed, Q2 and Q3 open", want.Questions)
	}
	r.end()

	w.eng.forgetStore()
	second := w.newTeam(withIndexBuilder())
	b = watchBuilds(second)
	w.startTeam(second)
	b.ended(t)
	got := liveIndex(t, second).State()
	if !reflect.DeepEqual(got.Questions, want.Questions) {
		t.Errorf("questions rebuilt from the room:\n%+v\nwant the lost store's:\n%+v", got.Questions, want.Questions)
	}
	if got.Highest != want.Highest || !reflect.DeepEqual(got.Posts, want.Posts) || !reflect.DeepEqual(got.Unattached, want.Unattached) {
		t.Errorf("rebuilt highest %d posts %+v unattached %+v, want %d %+v %+v", got.Highest, got.Posts, got.Unattached, want.Highest, want.Posts, want.Unattached)
	}
}
