package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// curl exits 0 on an HTTP error unless it is told to fail, so the error page is taken for the answer
// (issue #801). The fixtures are the originating request, its near misses (a flag whose value holds an
// f, --fail-early, a named program, words held in a variable, words the rule cannot see) and the clean
// forms: --fail, --fail-with-body, an f in a group of short flags, and a request that asks for the
// HTTP status itself.
func TestCurlNoFail(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), CurlNoFail, "fix/internal/badcurl", "fix/internal/goodcurl")
}
