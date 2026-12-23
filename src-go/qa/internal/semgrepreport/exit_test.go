package semgrepreport

import (
	"fmt"
	"strings"
	"testing"
)

// abnormalReport is what semgrep 1.x writes on stdout in JSON mode when it cannot run a rule: the
// cause is in errors, and with --quiet nothing reaches stderr (issue #706).
const abnormalReport = `{"version": "1.177.0", "results": [], "errors": [
  {"code": 2, "level": "error", "type": "InvalidRuleSchemaError",
   "message": "Invalid rule schema\n  rule secret-in-argv: missing pattern", "path": ".semgrep/argv-leak.yml",
   "spans": [{"start": {"line": 4, "col": 3}}]}], "paths": {"scanned": []}}`

func TestCleanAndFindingExitsAreNotErrors(t *testing.T) {
	for _, code := range []int{0, 1} {
		if err := ExitError(code, "not even json", ""); err != nil {
			t.Errorf("exit %d: %v", code, err)
		}
	}
}

func TestTheStrictJudgementFailsExitOneWithTheReportsErrors(t *testing.T) {
	if err := NonzeroExitError(0, "", ""); err != nil {
		t.Fatalf("exit 0: %v", err)
	}
	err := NonzeroExitError(1, abnormalReport, "")
	if err == nil || !strings.Contains(err.Error(), "semgrep failed (exit 1)") || !strings.Contains(err.Error(), "InvalidRuleSchemaError") {
		t.Fatalf("%v", err)
	}
}

func TestAnAbnormalExitNamesEachErrorOfTheReport(t *testing.T) {
	err := ExitError(2, abnormalReport, "")
	if err == nil {
		t.Fatal("exit 2 was taken as a pass")
	}
	for _, want := range []string{
		"semgrep failed (exit 2)",
		"semgrep's report gives 1 error(s):",
		"error: .semgrep/argv-leak.yml:4: Invalid rule schema rule secret-in-argv: missing pattern (InvalidRuleSchemaError)",
		"stderr: (empty)",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%s", want, err)
		}
	}
}

func TestAnAbnormalExitShowsStderrAsWell(t *testing.T) {
	err := ExitError(7, abnormalReport, "  Fatal: out of memory\n")
	if err == nil || !strings.Contains(err.Error(), "stderr:\n    Fatal: out of memory") || !strings.Contains(err.Error(), "InvalidRuleSchemaError") {
		t.Fatalf("%v", err)
	}
}

func TestAnAbnormalExitWithAReportThatIsNotOneShowsItAsWritten(t *testing.T) {
	err := ExitError(2, "Traceback (most recent call last):\n  boom\n", "")
	if err == nil || !strings.Contains(err.Error(), "semgrep's output is not a JSON report") || !strings.Contains(err.Error(), "    Traceback (most recent call last):\n      boom") {
		t.Fatalf("%v", err)
	}
}

func TestAnAbnormalExitWithNoReportSaysSo(t *testing.T) {
	err := ExitError(2, " \n", "")
	if err == nil || !strings.Contains(err.Error(), "semgrep wrote no report") {
		t.Fatalf("%v", err)
	}
}

func TestAnAbnormalExitWithAReportOfNoErrorSaysSo(t *testing.T) {
	err := ExitError(2, `{"results": [], "errors": []}`, "")
	if err == nil || !strings.Contains(err.Error(), "semgrep's report gives no error") {
		t.Fatalf("%v", err)
	}
}

// The runner gives -1 for a command killed by a signal: never a pass.
func TestAKilledRunIsAnError(t *testing.T) {
	err := ExitError(-1, "", "")
	if err == nil || !strings.Contains(err.Error(), "semgrep was killed by a signal") {
		t.Fatalf("%v", err)
	}
}

// A run that fails on many files writes one error each: the first maxReportErrors are named and
// the rest counted, so a failure cannot flood a CI log.
func TestAReportOfManyErrorsNamesTheFirstAndCountsTheRest(t *testing.T) {
	var items []string
	for i := range maxReportErrors + 5 {
		items = append(items, fmt.Sprintf(`{"level": "warn", "type": "Timeout", "message": "timed out", "path": "f%d.py"}`, i))
	}
	err := ExitError(2, `{"results": [], "errors": [`+strings.Join(items, ",")+`]}`, "")
	if err == nil {
		t.Fatal("exit 2 was taken as a pass")
	}
	text := err.Error()
	for _, want := range []string{
		fmt.Sprintf("semgrep's report gives %d error(s):", maxReportErrors+5),
		fmt.Sprintf("f%d.py", maxReportErrors-1),
		"... 5 more not shown",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, fmt.Sprintf("f%d.py", maxReportErrors)) {
		t.Errorf("error %d is named past the cap:\n%s", maxReportErrors+1, text)
	}
}

func TestALongReportThatIsNotOneIsCut(t *testing.T) {
	err := ExitError(2, strings.Repeat("x", 3*maxRawReport), "")
	if err == nil || !strings.Contains(err.Error(), "bytes more not shown") || len(err.Error()) > 2*maxRawReport {
		t.Fatalf("%d bytes", len(err.Error()))
	}
}
