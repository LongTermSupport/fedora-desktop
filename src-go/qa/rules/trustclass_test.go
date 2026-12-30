package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// History labelled every unproven reference `external`, a class only the forge check decides
// (Plan 00265 R16). A class named outside proto (assigned, a key, compared) and a class literal
// given to a Trust field are flagged; the proof's own result, the unproven state, another word
// in a Trust field, proto itself, a test file and a package outside teamchat are not.
func TestTrustClassUnproven(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), TrustClassUnproven,
		"trustclass/internal/teamchat/proto", "trustclass/internal/teamchat/member/teamsync",
		"trustclass/internal/unrelated")
}
