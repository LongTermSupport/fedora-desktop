// Package matrix stands for teamchat's matrix package: its page, its client and its one read
// loop, which is where a /messages loop belongs.
package matrix

import (
	"context"
	"encoding/json"
)

// MessagesPage stands for matrix.MessagesPage.
type MessagesPage struct {
	Chunk []json.RawMessage
	End   string
}

// MessagesRequest stands for matrix.MessagesRequest.
type MessagesRequest struct{ From string }

// Client stands for *matrix.Client.
type Client struct{}

// Messages reads one page.
func (*Client) Messages(context.Context, string, MessagesRequest) (MessagesPage, error) {
	return MessagesPage{}, nil
}

// ReadPages is the one loop; inside package matrix a loop over Messages is not flagged.
func ReadPages(ctx context.Context, c *Client, room string, maxPages int, visit func(MessagesPage) bool) error {
	req := MessagesRequest{}
	for range maxPages {
		page, err := c.Messages(ctx, room, req)
		if err != nil || visit(page) || page.End == "" {
			return err
		}
		req.From = page.End
	}
	return nil
}
