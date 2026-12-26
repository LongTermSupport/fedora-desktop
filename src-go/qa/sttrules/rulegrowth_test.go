package sttrules

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// growthFactor is how many times larger the second generated file is, and growthLimit how many
// times longer a rule may match on it. A rule whose time follows the file's size takes about
// growthFactor times as long; one that pairs every part of the file with every other takes about
// its square. Growth between the two, up to about the power of 1.5, passes. growthTries is how
// often a measure is repeated, because the machine's load moves a single one: the least time of the
// smaller file counts, so a stall there cannot pass a slow rule.
const (
	growthFactor = 8
	growthLimit  = 3 * growthFactor
	growthTries  = 3
)

// grownRule is a rule, its rule file and the source it is measured on: head, then body as often as
// the size says, with %[1]d as the number of the repeat, then tail, which holds what the rule finds.
// The finding shows that semgrep judged the file and did not pass it over. of says what body is.
type grownRule struct {
	rule, file, of   string
	target           string
	head, body, tail string
	small            int
}

var grownRules = []grownRule{
	{
		rule: "walk-opens-non-regular-file", file: "walk-open.yml", of: "plain ifs", target: "grown.py",
		head: "import os\n\n",
		body: "if first < %[1]d:\n    raise ValueError(first)\nif second < %[1]d:\n    print(first, second)\n" +
			"second = first + second\n",
		tail:  "for name in os.listdir(first):\n    open(name)\n",
		small: 8,
	},
	{
		rule: "path-run-import-unbootstrapped", file: "path-run-import.yml", of: "functions", target: "grown.py",
		head: "import sys\n\n\n",
		body: "def step_%[1]d(first):\n    import json\n    if first:\n        print(json.dumps(first))\n" +
			"    return first\n\n\n",
		tail:  "from helpers import last\n\nif __name__ == \"__main__\":\n    sys.exit(last())\n",
		small: 200,
	},
	{
		rule: "statvfs-block-size", file: "statvfs-size.yml", of: "attributes read", target: "grown.py",
		head:  "import os\n\n\ndef size(shape, path):\n",
		body:  "    a%[1]d = shape.width\n    b%[1]d = a%[1]d * 2\n",
		tail:  "    held = os.statvfs(path)\n    free = held.f_bavail\n    return free * 1000\n",
		small: 25,
	},
	{
		rule: "completion-published-before-cleanup", file: "speech-to-text.yml", of: "locked writes", target: "grown.py",
		head:  "class Job:\n    def run(self):\n",
		body:  "        with self.lock:\n            self.part%[1]d = %[1]d\n        self.go(%[1]d)\n",
		tail:  "        with self.lock:\n            self.state = 1\n        MARKER.unlink()\n",
		small: 25,
	},
	{
		rule: "test-deadline-under-ten-steps", file: "speech-to-text.yml", of: "plain statements", target: "grown.py",
		head:  "import time\n\n\ndef test_steps():\n",
		body:  "    a%[1]d = shape.width\n    print(a%[1]d, %[1]d)\n",
		tail:  "    call(timeout=2)\n    while True:\n        time.sleep(1)\n",
		small: 100,
	},
	{
		rule: "loop-stdin-swallowed-by-ssh", file: "bash-conventions.yml", of: "functions with ssh", target: "scripts/grown.bash",
		head:  "#!/usr/bin/env bash\n",
		body:  "far%[1]d() {\n  ssh host%[1]d true\n}\nlist | while read -r line; do\n  keep \"$line\"\ndone\n",
		tail:  "while read -r line; do\n  far0 \"$line\"\ndone <last\n",
		small: 200,
	},
	{
		rule: "exit-count-read-as-code", file: "exit-count.yml", of: "results handed on", target: "grown.py",
		head: "import subprocess\n\n\n",
		body: "def step_%[1]d(first, second):\n    made = make([first, \"a\", *second], check=False)\n" +
			"    note_%[1]d(first, made)\n    return made\n\n\n" +
			"def note_%[1]d(first, done):\n    print(first, done)\n\n\n",
		tail: "def last(paths):\n    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
			"    return done.returncode == 1\n",
		small: 20,
	},
	{
		rule: "ccy-host-checkout-path-by-name", file: "bash-conventions.yml", of: "here-strings", target: "scripts/grown.bash",
		head:  "#!/usr/bin/env bash\n",
		body:  "read -r first%[1]d <<<word%[1]d\nkeep \"$first%[1]d\"\n",
		tail:  "rm -rf .claude/ccy/sessions\n",
		small: 200,
	},
	{
		rule: "ccy-host-checkout-path-by-name", file: "bash-conventions.yml", of: "shifts", target: "scripts/grown.bash",
		head:  "#!/usr/bin/env bash\n",
		body:  "bit%[1]d=$((1<<place%[1]d))\nkeep \"$bit%[1]d\"\n",
		tail:  "rm -rf .claude/ccy/sessions\n",
		small: 200,
	},
}

// TestARuleTakesTimeInStepWithTheFile runs the real semgrep with the rule files the gates use.
func TestARuleTakesTimeInStepWithTheFile(t *testing.T) {
	t.Parallel()
	for _, rule := range grownRules {
		t.Run(rule.rule+"/"+rule.of, func(t *testing.T) {
			t.Parallel()
			small := rule.matchSeconds(t, rule.small)
			for range growthTries - 1 {
				small = min(small, rule.matchSeconds(t, rule.small))
			}
			var growth float64
			for range growthTries {
				large := rule.matchSeconds(t, growthFactor*rule.small)
				growth = large / small
				t.Logf("%d repeats %.4f s, %d repeats %.4f s, %.1f times", rule.small, small, growthFactor*rule.small, large, growth)
				if growth <= growthLimit {
					return
				}
			}
			t.Fatalf("%s: a file of %s %d times as long takes %.0f times as long to match, want at most %d. See CLAUDE/QA.md \"Changing a Gate\"",
				rule.rule, rule.of, growthFactor, growth, growthLimit)
		})
	}
}

// TestExitCountPassesOverAFileThatNamesNoRPM holds that exit-count-read-as-code costs next to
// nothing on a file that names no rpm. On one that does, functions that read a status and stand
// before their callers are still tried in pairs, so that shape, "statuses read", has no row above.
func TestExitCountPassesOverAFileThatNamesNoRPM(t *testing.T) {
	t.Parallel()
	rule := grownRule{
		rule: "exit-count-read-as-code", file: "exit-count.yml", of: "statuses read", target: "grown.py",
		head: "import subprocess\n\n\n",
		body: "def note_%[1]d(first, done):\n    if done.returncode == 1:\n        print(first)\n\n\n" +
			"def step_%[1]d(first, second):\n    made = make([first, \"a\", *second], check=False)\n" +
			"    note_%[1]d(first, made)\n\n\n",
		tail: "def last(paths):\n    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
			"    return done.returncode == 1\n",
	}
	const repeats = 40
	named := rule.matchSeconds(t, repeats)
	rule.tail = "last = 1\n"
	report, stdout := rule.scan(t, repeats)
	if len(report.Results) != 0 {
		t.Fatalf("%s found %d places in a file that names no rpm", rule.rule, len(report.Results))
	}
	if seconds := matchedSeconds(t, stdout, rule.rule); seconds >= named/10 {
		t.Fatalf("%s matched for %.4f s on a file that names no rpm and %.4f s on one that does, want under a tenth. See CLAUDE/QA.md \"Changing a Gate\"",
			rule.rule, seconds, named)
	}
}

// matchSeconds is how long semgrep matched the rule on a file of that many repeats.
func (r grownRule) matchSeconds(t *testing.T, repeats int) float64 {
	t.Helper()
	report, stdout := r.scan(t, repeats)
	if !slices.ContainsFunc(report.Results, func(found semgrepreport.Result) bool { return found.Rule() == r.rule }) {
		t.Fatalf("%d repeats: %s did not find the place at the end", repeats, r.rule)
	}
	seconds := matchedSeconds(t, stdout, r.rule)
	if seconds <= 0 {
		t.Fatalf("semgrep gave no match time for %s", r.rule)
	}
	return seconds
}

// scan runs the rule file on a file of that many repeats and returns the report, read and as text.
func (r grownRule) scan(t *testing.T, repeats int) (semgrepreport.Report, string) {
	t.Helper()
	config, err := filepath.Abs(filepath.Join("..", "..", "..", ".semgrep", r.file))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	r.write(t, filepath.Join(dir, r.target), repeats)
	argv := []string{
		"semgrep", "scan", "--metrics=off", "--disable-version-check", "--no-git-ignore", "--jobs=1",
		semgrepreport.TimeoutFlag, "--time", "--json", "--quiet", "--config", config, r.target,
	}
	res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: argv, Dir: dir})
	if err != nil || res.TimedOut || res.Leftover {
		t.Fatalf("semgrep: %v, timed out %t, left a process %t\n%s", err, res.TimedOut, res.Leftover, res.Stderr)
	}
	if err := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); err != nil {
		t.Fatal(err)
	}
	report, err := semgrepreport.Decode(res.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	if err := report.Judge("generated", []string{r.target}); err != nil {
		t.Fatal(err)
	}
	return report, res.Stdout
}

// matchedSeconds is the time semgrep's --time report gives to matching one rule of the rule file.
func matchedSeconds(t *testing.T, stdout, rule string) float64 {
	t.Helper()
	var report struct {
		Time struct {
			Rules   []string `json:"rules"`
			Targets []struct {
				MatchTimes []float64 `json:"match_times"`
			} `json:"targets"`
		} `json:"time"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(report.Time.Rules, func(id string) bool { return semgrepreport.Result{CheckID: id}.Rule() == rule })
	if at < 0 {
		t.Fatalf("semgrep timed no rule %s", rule)
	}
	var seconds float64
	for _, target := range report.Time.Targets {
		if len(target.MatchTimes) != len(report.Time.Rules) {
			t.Fatalf("semgrep gave %d match times for %d rules", len(target.MatchTimes), len(report.Time.Rules))
		}
		seconds += target.MatchTimes[at]
	}
	return seconds
}

// write puts the source with that many repeats at path.
func (r grownRule) write(t *testing.T, path string, repeats int) {
	t.Helper()
	var text strings.Builder
	text.WriteString(r.head)
	for n := range repeats {
		fmt.Fprintf(&text, r.body, n)
	}
	text.WriteString(r.tail)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
