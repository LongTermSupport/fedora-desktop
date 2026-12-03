package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
)

// cannedPages answers each read of /messages with the next of its pages, and an empty page
// with no end token once they run out.
type cannedPages struct{ pages []matrix.MessagesPage }

func (c *cannedPages) Messages(context.Context, string, matrix.MessagesRequest) (matrix.MessagesPage, error) {
	if len(c.pages) == 0 {
		return matrix.MessagesPage{Chunk: []json.RawMessage{}}, nil
	}
	page := c.pages[0]
	c.pages = c.pages[1:]
	return page, nil
}

// A restore's room read goes on past an empty page with an end token (project_empty_page_end):
// the event beyond it is read.
func TestRoomEventsReadsPastAnEmptyPage(t *testing.T) {
	c := &cannedPages{pages: []matrix.MessagesPage{
		{Chunk: []json.RawMessage{}, End: "t1"},
		{Chunk: []json.RawMessage{json.RawMessage(`{"type":"m.room.message","origin_server_ts":2000}`)}},
	}}
	got, cut, err := roomEvents(t.Context(), c, "!r", 1000, 1<<20, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ts != 2000 || cut {
		t.Fatalf("roomEvents past an empty page = %+v (cut %v), want the one event beyond it", got, cut)
	}
}

// A carry's tail reads past an empty page with an end token to the room's newest event.
func TestNewestEventReadsPastAnEmptyPage(t *testing.T) {
	c := &cannedPages{pages: []matrix.MessagesPage{
		{Chunk: []json.RawMessage{}, End: "t1"},
		{Chunk: []json.RawMessage{json.RawMessage(`{"event_id":"$a","type":"m.room.message","origin_server_ts":2000}`)}, End: "t2"},
	}}
	e, a := newestEvent(t.Context(), c, room{purpose: "main", id: "!r"})
	if a != nil {
		t.Fatalf("newestEvent past an empty page: %+v", *a)
	}
	if e.EventID != "$a" || e.TsMS != 2000 {
		t.Fatalf("newestEvent = %+v, want $a at 2000", e)
	}
}

// A page whose end token is the token it was read from is refused: a server that does not move
// would hold a read with no page bound for ever.
func TestRoomEventsRefusesAPageThatDoesNotMove(t *testing.T) {
	c := &cannedPages{pages: []matrix.MessagesPage{
		{Chunk: []json.RawMessage{}, End: "t1"},
		{Chunk: []json.RawMessage{}, End: "t1"},
	}}
	_, _, err := roomEvents(t.Context(), c, "!r", 1000, 1<<20, 10)
	if err == nil || !strings.Contains(err.Error(), "did not move") {
		t.Fatalf("roomEvents over a page that does not move: %v, want a refusal", err)
	}
}
