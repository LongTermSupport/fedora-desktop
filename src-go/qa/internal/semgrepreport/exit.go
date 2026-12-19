package semgrepreport

import (
	"encoding/json"
	"fmt"
	"strings"
)

// maxRawReport is how much of a report that is not one an error shows.
const maxRawReport = 4096

// maxReportErrors is how many of a report's errors an error names; the rest are counted. A run
// that fails on many files writes one error each, and a CI log must stay readable.
const maxReportErrors = 20

// killedExit is the runner's exit status for a command a signal killed.
const killedExit = -1

// ExitError judges a semgrep run in JSON mode by its exit status, and is the one place a gate
// does so (project_semgrep_exit_judged): nil for 0 (clean) and 1 (findings, under --error);
// otherwise an error naming the status, each error the report gives (or the report as written
// when it is not one), and stderr. report is semgrep's stdout, or the --json-output file's
// contents. In JSON mode semgrep writes the cause of an abnormal exit into the report's errors,
// and with --quiet stderr is usually empty, so stderr alone loses it (issue #706).
func ExitError(code int, report, stderr string) error {
	if code == 1 {
		return nil
	}
	return NonzeroExitError(code, report, stderr)
}

// NonzeroExitError is ExitError for a gate that takes every status but 0 as a failure, exit 1
// included (qa-patterns, SPEC-qa-patterns B6).
func NonzeroExitError(code int, report, stderr string) error {
	if code == 0 {
		return nil
	}
	var b strings.Builder
	if code == killedExit {
		b.WriteString("semgrep was killed by a signal\n")
	} else {
		fmt.Fprintf(&b, "semgrep failed (exit %d)\n", code)
	}
	b.WriteString(describeReport(report))
	if text := strings.TrimSpace(stderr); text != "" {
		fmt.Fprintf(&b, "  stderr:\n%s", indentLines(text, "    "))
	} else {
		b.WriteString("  stderr: (empty)")
	}
	return fmt.Errorf("%s", strings.TrimRight(b.String(), "\n"))
}

// describeReport is what an abnormal run's report says, each line indented under the failure.
func describeReport(report string) string {
	text := strings.TrimSpace(report)
	if text == "" {
		return "  semgrep wrote no report\n"
	}
	var rep Report
	if err := json.Unmarshal([]byte(text), &rep); err != nil {
		if len(text) > maxRawReport {
			text = fmt.Sprintf("%s\n... (%d bytes more not shown)", text[:maxRawReport], len(text)-maxRawReport)
		}
		return fmt.Sprintf("  semgrep's output is not a JSON report (%v):\n%s\n", err, indentLines(text, "    "))
	}
	if len(rep.Errors) == 0 {
		return "  semgrep's report gives no error\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  semgrep's report gives %d error(s):\n", len(rep.Errors))
	for _, e := range rep.Errors[:min(len(rep.Errors), maxReportErrors)] {
		level := e.Level
		if level == "" {
			level = "error"
		}
		fmt.Fprintf(&b, "    %s: %s\n", level, e.Describe())
	}
	if rest := len(rep.Errors) - maxReportErrors; rest > 0 {
		fmt.Fprintf(&b, "    ... %d more not shown\n", rest)
	}
	return b.String()
}

// indentLines is text with every line indented by prefix.
func indentLines(text, prefix string) string {
	return prefix + strings.ReplaceAll(text, "\n", "\n"+prefix)
}
