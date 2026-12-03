// Package reader stands for the readers of a room's /messages pages.
package reader

import (
	"context"

	"messagesloop/matrix"
)

// Pager stands for a reader's own interface over the client.
type Pager interface {
	Messages(ctx context.Context, room string, req matrix.MessagesRequest) (matrix.MessagesPage, error)
}

// Recovery is the originating shape: the loop ends at its cap and returns what it read.
func Recovery(ctx context.Context, c *matrix.Client) []string {
	var out []string
	req := matrix.MessagesRequest{}
	for range 5 {
		page, err := c.Messages(ctx, "!r", req) // want `a /messages read loops outside matrix.ReadPages \(project_messages_loop\)`
		if err != nil || page.End == "" {
			break
		}
		out = append(out, page.End)
		req.From = page.End
	}
	return out
}

// Counted is a three-clause loop through an interface.
func Counted(ctx context.Context, p Pager) {
	for i := 0; i < 10; i++ {
		if _, err := p.Messages(ctx, "!r", matrix.MessagesRequest{}); err != nil { // want `a /messages read loops outside matrix.ReadPages \(project_messages_loop\)`
			return
		}
	}
}

// Forever is a loop with no bound at all.
func Forever(ctx context.Context, p Pager) {
	for {
		page, err := p.Messages(ctx, "!r", matrix.MessagesRequest{}) // want `a /messages read loops outside matrix.ReadPages \(project_messages_loop\)`
		if err != nil || page.End == "" {
			return
		}
	}
}

// InitOnce reads one page in a for statement's init, which runs once: no page loop.
func InitOnce(ctx context.Context, p Pager) int {
	n := 0
	for page, err := p.Messages(ctx, "!r", matrix.MessagesRequest{}); err == nil && n < len(page.Chunk); n++ {
	}
	return n
}

// Shared is the fix: the one read loop, its visit a closure that is no loop.
func Shared(ctx context.Context, c *matrix.Client) error {
	return matrix.ReadPages(ctx, c, "!r", 5, func(p matrix.MessagesPage) bool { return p.End == "" })
}

// OnePage reads one page, in no loop: a verb's newest page.
func OnePage(ctx context.Context, p Pager) (matrix.MessagesPage, error) {
	return p.Messages(ctx, "!r", matrix.MessagesRequest{})
}

// PerRoom reads one page of each room: the loop is over rooms, and the call is in a closure
// called once per room, which is no page loop either.
func PerRoom(ctx context.Context, p Pager, rooms []string) {
	newest := func(room string) {
		_, _ = p.Messages(ctx, room, matrix.MessagesRequest{})
	}
	for _, r := range rooms {
		newest(r)
	}
}

// Other has a Messages method that reads no Matrix page.
type Other struct{}

// Messages is not a /messages read.
func (Other) Messages() []string { return nil }

// NotAPage loops over a method of the same name that is no page read.
func NotAPage(o Other) {
	for range 3 {
		_ = o.Messages()
	}
}
