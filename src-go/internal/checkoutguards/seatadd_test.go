package checkoutguards

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatadd"
)

// S18 of SPEC-seat-add: the docs give the serving host's IaC exactly the rule the verb quotes in
// its refusal, and the exact command it runs, so a change to either reaches the docs.
func TestDocsGiveTheSudoersRuleAndTheServeArgv(t *testing.T) {
	const docPath = "../../../docs/agent-bus-cross-network.md"
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{seatadd.SudoersRule, strings.Join(seatadd.ServeArgv("<route>"), " ")} {
		if !bytes.Contains(doc, []byte(want)) {
			t.Errorf("%s does not hold\n%s", docPath, want)
		}
	}
}
