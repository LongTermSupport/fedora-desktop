package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
)

// pagedNotices answers each read of /messages with the next of its pages; nothing else of the
// notices is used.
type pagedNotices struct {
	team.Notices

	pages []matrix.MessagesPage
	froms []string
}

func (p *pagedNotices) Messages(_ context.Context, _ string, req matrix.MessagesRequest) (matrix.MessagesPage, error) {
	p.froms = append(p.froms, req.From)
	if len(p.pages) == 0 {
		return matrix.MessagesPage{Chunk: []json.RawMessage{}}, nil
	}
	page := p.pages[0]
	p.pages = p.pages[1:]
	return page, nil
}

// A recovery read reads past an empty page with an end token (project_empty_page_end): the
// event beyond it is read, from the empty page's end.
func TestRecoveryReadsPastAnEmptyPage(t *testing.T) {
	ev := json.RawMessage(`{"event_id":"$a","type":"m.room.message"}`)
	n := &pagedNotices{pages: []matrix.MessagesPage{
		{Chunk: []json.RawMessage{}, End: "t1"},
		{Chunk: []json.RawMessage{ev}},
	}}
	got, err := ownSince(t.Context(), n, "!main", ownRead{self: "@a:x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || string(got[0]) != string(ev) {
		t.Errorf("ownSince past an empty page = %s, want the event beyond it", got)
	}
	if want := []string{"", "t1"}; !slices.Equal(n.froms, want) {
		t.Errorf("read from %q, want %q", n.froms, want)
	}
}

// A recovery read that reaches its page cap before its anchor or its time bound is the
// *matrix.PageCapError: the sends it did not see are not taken as never posted (Plan 00267
// Task 8.1), so none is put again under a new token.
func TestRecoveryRefusesAtItsPageCap(t *testing.T) {
	ev := json.RawMessage(`{"event_id":"$a","type":"m.room.message","sender":"@a:x","origin_server_ts":5000000}`)
	n := &pagedNotices{}
	for i := range recoveryPages + 1 {
		n.pages = append(n.pages, matrix.MessagesPage{Chunk: []json.RawMessage{ev}, End: fmt.Sprintf("t%d", i)})
	}
	_, err := ownSince(t.Context(), n, "!main", ownRead{self: "@a:x", anchor: "$z", fromMS: 5000000})
	var capped *matrix.PageCapError
	if !errors.As(err, &capped) || capped.Pages != recoveryPages {
		t.Fatalf("ownSince past its cap = %v, want a *matrix.PageCapError of %d pages", err, recoveryPages)
	}
}
