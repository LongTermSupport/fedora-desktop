package semgrepreport

import (
	"encoding/json"
	"testing"
)

func TestAResultDecodesFromSemgrepsJSON(t *testing.T) {
	const doc = `{"check_id": "rule-id", "path": "a/b.py", "start": {"line": 7}, "extra": {"message": "why"}}`
	var r Result
	if err := json.Unmarshal([]byte(doc), &r); err != nil {
		t.Fatal(err)
	}
	if r.Rule() != "rule-id" || r.Path != "a/b.py" || r.Start.Line != 7 || r.Extra.Message != "why" {
		t.Fatalf("%+v", r)
	}
}

// semgrep puts the dotted directory of the --config path before a rule's id unless
// --no-rewrite-rule-ids is passed (issue #646: CI printed the checkout's whole path as the rule).
// Rule is the rule's own id under every form semgrep gives.
func TestRuleIsTheRulesOwnIdWhateverTheConfigPath(t *testing.T) {
	for _, checkID := range []string{
		"pipe-into-grep-q-under-pipefail",
		".semgrep.pipe-into-grep-q-under-pipefail",
		"cfg.sub.pipe-into-grep-q-under-pipefail",
		"home.runner.work.fedora-desktop.fedora-desktop..semgrep.pipe-into-grep-q-under-pipefail",
	} {
		if got := (Result{CheckID: checkID}).Rule(); got != "pipe-into-grep-q-under-pipefail" {
			t.Errorf("Rule of %q = %q", checkID, got)
		}
	}
}
