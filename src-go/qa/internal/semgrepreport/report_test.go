package semgrepreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// semgrep exits 0 for no findings and 1 for findings; anything else, the runner's -1 for a
// command a signal killed included, is a run that did not reach a judgement (issue #713: an
// ordered read, Code >= 2, took the kill's -1 for a judged run).
func TestOnlySemgrepsOwnZeroOrOneIsAJudgedRun(t *testing.T) {
	for code, want := range map[int]bool{-1: false, 0: true, 1: true, 2: false, 7: false, 137: false} {
		if err := ExitError(code, "", ""); (err == nil) != want {
			t.Errorf("ExitError(%d) = %v, want a judged run: %v", code, err, want)
		}
	}
}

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

// configRuleIDs is every rule id in the semgrep configs of dir (the *.yml files that are not a
// fixture), by file.
func configRuleIDs(t *testing.T, dir string) map[string][]string {
	t.Helper()
	configs, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string][]string{}
	for _, path := range configs {
		if strings.HasSuffix(path, ".fixture.yml") {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file, so no config can be read from it", path)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			Rules []struct {
				ID string `yaml:"id"`
			} `yaml:"rules"`
		}
		if err := yaml.Unmarshal(data, &config); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, rule := range config.Rules {
			ids[filepath.Base(path)] = append(ids[filepath.Base(path)], rule.ID)
		}
	}
	return ids
}

// dotted is the ids, file by file, that Rule would cut short.
func dotted(ids map[string][]string) []string {
	var cut []string
	for file, list := range ids {
		for _, id := range list {
			if strings.Contains(id, ".") {
				cut = append(cut, file+": "+id)
			}
		}
	}
	slices.Sort(cut)
	return cut
}

func TestADottedRuleIDIsFound(t *testing.T) {
	dir := t.TempDir()
	config := "rules:\n  - id: plain-rule\n  - id: team.rule\n"
	if err := os.WriteFile(filepath.Join(dir, "one.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := dotted(configRuleIDs(t, dir)); len(got) != 1 || got[0] != "one.yml: team.rule" {
		t.Fatalf("dotted = %q", got)
	}
}

// Rule keeps what follows check_id's last dot, so a rule id with a dot in it would be named by
// its last part only, silently. Every config in .semgrep must keep its ids dot-free.
func TestNoSemgrepRuleIDInTheRepositoryHasADot(t *testing.T) {
	ids := configRuleIDs(t, filepath.Join("..", "..", "..", "..", ".semgrep"))
	if len(ids) == 0 {
		t.Fatal("no rule ids read from .semgrep: the path to the configs is wrong")
	}
	if cut := dotted(ids); len(cut) > 0 {
		t.Fatalf("Result.Rule would cut these rule ids at their last dot; rename them without a dot:\n%s", strings.Join(cut, "\n"))
	}
}
