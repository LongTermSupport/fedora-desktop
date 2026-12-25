package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A teamchat engine send made in a loop with no whole check before the loop (the originating
// digest, a counted loop, a one-level wrapper, a function literal in the loop, the check made
// after the loop) is flagged; a loop the check precedes, directly or through a one-level
// wrapper, a send in no loop and a call two levels above send are not. A send or questions post
// made before a function's whole check (directly or through a wrapper) is flagged too; posts
// made after it are not.
func TestMultipartSendUnchecked(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), MultipartSendUnchecked, "multipart/internal/teamchat/member/engine")
}
