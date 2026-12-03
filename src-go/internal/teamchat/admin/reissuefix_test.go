package admin

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/reissue"
)

// A fix text that tells a person to reissue a seat names a verb this tool really has.
func TestReissueFixNamesARealVerb(t *testing.T) {
	for _, v := range verbTable {
		if v.name == reissue.Verb {
			return
		}
	}
	t.Fatalf("the verb %q the fix texts name is not in the admin verb table", reissue.Verb)
}
