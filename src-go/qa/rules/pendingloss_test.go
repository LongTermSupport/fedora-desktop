package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// An item taken out of a seat store's pending list by a function that neither bounces it nor
// owes its sender a receipt, directly or through a function of its own package, nor hands the
// removed items to its caller (the questions room's demotion drop, a remove reporting only a
// bool, a caller of a hand-off that drops what it is handed) is flagged; a removal that bounces,
// owes through a function literal, or hands the items to a caller that owes them is not, nor
// is package state or a test file.
func TestPendingLossUnsettled(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PendingLossUnsettled,
		"pendingloss/internal/teamchat/member/engine", "pendingloss/internal/teamchat/member/state")
}
