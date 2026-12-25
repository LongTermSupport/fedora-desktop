package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// An engine setter given a request's context whose failure is only logged is flagged: issue
// 73's tellSession (the context handed down from the hook's handler), a discarded result, the
// error held first, a loss inside a function literal and a context derived from the request's.
// A setter on the link's run context, one whose failure is returned to the request, a read, a
// context of its own, the engine itself and a test file are not.
func TestRequestSetterLogged(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), RequestSetterLogged,
		"requestsetter/internal/teamchat/member/link", "requestsetter/internal/teamchat/member/engine")
}
