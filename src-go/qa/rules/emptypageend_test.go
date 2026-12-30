package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A /messages read whose end is decided by an empty page is flagged: the empty chunk tested in
// one condition with the page's end token (the originating heard, fill and builder shapes, a
// pointer page as the v1 migration reads it) and an empty chunk alone breaking a loop. A
// non-empty test that only keeps the page, an empty test whose body is not a lone break, a
// condition on the end token alone, and a struct that is not a page, are not.
func TestEmptyPageEnd(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), EmptyPageEnd, "emptypage")
}
