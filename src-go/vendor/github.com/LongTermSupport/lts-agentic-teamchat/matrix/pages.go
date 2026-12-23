package matrix

import (
	"context"
	"errors"
	"fmt"
)

// Pager reads one page of a room's events: a *Client, or the part of one a reader is given.
type Pager interface {
	Messages(ctx context.Context, roomID string, req MessagesRequest) (MessagesPage, error)
}

// NoPageCap is a read with no page bound: one that persists each page and resumes, or one bound
// by something else (bytes, a time). It still refuses a page that does not move.
const NoPageCap = 0

// ErrPageStuck is a page whose end token is the token it was read from: a server that does not
// move would hold the read for ever.
var ErrPageStuck = errors.New("matrix: a page's end is the token it was read from")

// PageCapError is a read that reached its page cap before its own end: what lies past the cap
// was not read, so the read is not whole. Next is where it would go on. Each reader keeps its
// own cap and says what reaching it means for it; none ends there quietly
// (project_messages_loop).
type PageCapError struct {
	Room          string
	Pages, Events int
	Next          string
}

func (e *PageCapError) Error() string {
	return fmt.Sprintf("matrix: the read of room %s reached its cap of %d pages (%d events read) before its end", e.Room, e.Pages, e.Events)
}

// ReadPages is the one /messages read loop: room read from req.From in req.Dir, req.Limit a
// page, each page handed to visit, whose true ends the read. The read ends too on a page with
// no end token (the room's start backwards; the Matrix API's only "no more"); forwards, on a
// page with no events (the head). A page with no events and an end token is read past
// (project_empty_page_end). A page whose end is the token it was read from is ErrPageStuck,
// except a forward head. Past maxPages pages, unless maxPages is NoPageCap, the read is a
// *PageCapError. The token given is where a read would go on: the last page's end, or, at a
// forward head that names none, the token it was read from.
func ReadPages(ctx context.Context, p Pager, room string, req MessagesRequest, maxPages int, visit func(MessagesPage) (bool, error)) (string, error) {
	if maxPages < 0 {
		return "", invalid("a page cap is not negative")
	}
	pages, events := 0, 0
	for maxPages == NoPageCap || pages < maxPages {
		page, err := p.Messages(ctx, room, req)
		if err != nil {
			return "", err
		}
		pages++
		events += len(page.Chunk)
		stop, err := visit(page)
		if err != nil {
			return "", err
		}
		next, end := pageNext(req, page)
		if stop || end {
			return next, nil
		}
		if page.End == req.From {
			return "", fmt.Errorf("room %s: %w", room, ErrPageStuck)
		}
		req.From = page.End
	}
	return req.From, &PageCapError{Room: room, Pages: pages, Events: events, Next: req.From}
}

// pageNext is where a read goes on after page, read by req, and whether page ends the read: a
// page with no end token, or a forward page with no events (the head, whose end, if any, is the
// next read's token).
func pageNext(req MessagesRequest, page MessagesPage) (string, bool) {
	head := req.Dir == Forward && len(page.Chunk) == 0
	switch {
	case page.End == "" && head:
		return req.From, true
	case page.End == "" || head:
		return page.End, true
	}
	return page.End, false
}
