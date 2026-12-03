package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

// scripted answers each read with the next of its pages and records where each read was from.
type scripted struct {
	pages []MessagesPage
	froms []string
}

func (s *scripted) Messages(_ context.Context, _ string, req MessagesRequest) (MessagesPage, error) {
	s.froms = append(s.froms, req.From)
	if len(s.pages) == 0 {
		return MessagesPage{Chunk: []json.RawMessage{}}, nil
	}
	p := s.pages[0]
	s.pages = s.pages[1:]
	return p, nil
}

func chunkOf(n int) []json.RawMessage {
	out := make([]json.RawMessage, n)
	for i := range out {
		out[i] = json.RawMessage(`{}`)
	}
	return out
}

// countPages is a visit that counts the events and pages it is given and never stops.
func countPages(events, pages *int) func(MessagesPage) (bool, error) {
	return func(p MessagesPage) (bool, error) {
		*events += len(p.Chunk)
		*pages++
		return false, nil
	}
}

// A backward read goes on from each page's end, past a page with no events, and ends on the
// page with no end token; the token it gives is that page's (none: the room's start).
func TestReadPagesBackward(t *testing.T) {
	s := &scripted{pages: []MessagesPage{
		{Chunk: chunkOf(2), End: "t1"},
		{Chunk: chunkOf(0), End: "t2"},
		{Chunk: chunkOf(1)},
	}}
	events, pages := 0, 0
	end, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 2}, 5, countPages(&events, &pages))
	if err != nil || end != "" || events != 3 || pages != 3 {
		t.Fatalf("ReadPages = %q, %v, %d events in %d pages; want the room's start, 3 in 3", end, err, events, pages)
	}
	if want := []string{"", "t1", "t2"}; !slices.Equal(s.froms, want) {
		t.Errorf("read from %q, want %q", s.froms, want)
	}
}

// The visit's stop ends the read, and the token given is where it would go on.
func TestReadPagesStopsWhenTheVisitSays(t *testing.T) {
	s := &scripted{pages: []MessagesPage{{Chunk: chunkOf(1), End: "t1"}, {Chunk: chunkOf(1), End: "t2"}}}
	end, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 1}, 5, func(MessagesPage) (bool, error) { return true, nil })
	if err != nil || end != "t1" || len(s.froms) != 1 {
		t.Fatalf("ReadPages = %q, %v after %d reads; want t1 after one", end, err, len(s.froms))
	}
}

// A visit's error ends the read with that error.
func TestReadPagesVisitError(t *testing.T) {
	boom := errors.New("boom")
	s := &scripted{pages: []MessagesPage{{Chunk: chunkOf(1), End: "t1"}}}
	if _, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 1}, 5, func(MessagesPage) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Fatalf("ReadPages = %v, want the visit's error", err)
	}
}

// A read that reaches its page cap before its own end says so: a *PageCapError naming the room,
// the pages and the events read, and where the read would go on.
func TestReadPagesRefusesAtItsCap(t *testing.T) {
	s := &scripted{pages: []MessagesPage{{Chunk: chunkOf(3), End: "t1"}, {Chunk: chunkOf(2), End: "t2"}, {Chunk: chunkOf(1)}}}
	events, pages := 0, 0
	end, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 3}, 2, countPages(&events, &pages))
	var capped *PageCapError
	if !errors.As(err, &capped) {
		t.Fatalf("ReadPages past its cap = %q, %v; want a *PageCapError", end, err)
	}
	if *capped != (PageCapError{Room: "!r", Pages: 2, Events: 5, Next: "t2"}) || end != "t2" {
		t.Errorf("the cap error = %+v, end %q; want room !r, 2 pages, 5 events, next t2", *capped, end)
	}
	if capped.Error() != "matrix: the read of room !r reached its cap of 2 pages (5 events read) before its end" {
		t.Errorf("the cap error reads %q", capped.Error())
	}
}

// NoPageCap reads to the end however many pages it takes.
func TestReadPagesWithNoCap(t *testing.T) {
	var ps []MessagesPage
	for i := range 30 {
		ps = append(ps, MessagesPage{Chunk: chunkOf(1), End: "t" + string(rune('a'+i))})
	}
	ps = append(ps, MessagesPage{Chunk: chunkOf(1)})
	events, pages := 0, 0
	if _, err := ReadPages(t.Context(), &scripted{pages: ps}, "!r", MessagesRequest{Dir: Backward, Limit: 1}, NoPageCap, countPages(&events, &pages)); err != nil || pages != 31 {
		t.Fatalf("ReadPages with no cap = %v after %d pages, want 31 pages", err, pages)
	}
}

// A backward page whose end is the token it was read from would hold the read for ever: it is
// ErrPageStuck.
func TestReadPagesRefusesAPageThatDoesNotMove(t *testing.T) {
	s := &scripted{pages: []MessagesPage{{Chunk: chunkOf(1), End: "t1"}, {Chunk: chunkOf(0), End: "t1"}}}
	if _, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 1}, NoPageCap, func(MessagesPage) (bool, error) { return false, nil }); !errors.Is(err, ErrPageStuck) {
		t.Fatalf("ReadPages over a page that does not move = %v, want ErrPageStuck", err)
	}
}

// A forward read ends at the head, a page with no events; the token given is the head's end, or
// the token it was read from when the server sent none, so the next read goes on from there.
func TestReadPagesForwardEndsAtTheHead(t *testing.T) {
	s := &scripted{pages: []MessagesPage{{Chunk: chunkOf(2), End: "t1"}, {Chunk: chunkOf(0)}}}
	events, pages := 0, 0
	end, err := ReadPages(t.Context(), s, "!r", MessagesRequest{From: "t0", Dir: Forward, Limit: 2}, 5, countPages(&events, &pages))
	if err != nil || end != "t1" || events != 2 {
		t.Fatalf("ReadPages forward = %q, %v, %d events; want t1, 2 events", end, err, events)
	}
	s = &scripted{pages: []MessagesPage{{Chunk: chunkOf(0), End: "t5"}}}
	if end, err = ReadPages(t.Context(), s, "!r", MessagesRequest{From: "t5", Dir: Forward, Limit: 2}, 5, countPages(&events, &pages)); err != nil || end != "t5" {
		t.Fatalf("ReadPages forward at a head that names its token = %q, %v; want t5", end, err)
	}
}

// A read with a negative cap is refused before it asks the server anything.
func TestReadPagesRefusesANegativeCap(t *testing.T) {
	s := &scripted{}
	if _, err := ReadPages(t.Context(), s, "!r", MessagesRequest{Dir: Backward, Limit: 1}, -1, func(MessagesPage) (bool, error) { return false, nil }); !errors.Is(err, ErrInvalid) || len(s.froms) != 0 {
		t.Fatalf("ReadPages with a negative cap = %v after %d reads, want ErrInvalid and none", err, len(s.froms))
	}
}
