package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A /messages read in a loop outside package matrix is flagged: the recovery's capped loop that
// returned what it had (the originating shape), a three-clause loop through an interface, and an
// unbounded loop. The shared loop inside matrix, a closure handed to it, one page read outside a
// loop, a closure called per room and a Messages method that reads no page are not.
func TestMessagesLoop(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), MessagesLoop, "messagesloop/...")
}
