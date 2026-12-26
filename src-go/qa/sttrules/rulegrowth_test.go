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
// its square. growthTries is how often a measure is repeated, because the machine's load moves a
// single one.
const (
	growthFactor = 8
	growthLimit  = 3 * growthFactor
	growthTries  = 3
)

// grownRule is a rule, its rule file and the source it is measured on: head, then body as often as
// the size says, with %[1]d as the number of the repeat, then tail, which holds what the rule finds.
// The finding shows that semgrep judged the file and did not pass it over.
type grownRule struct {
	rule, file       string
	target           string
	head, body, tail string
	small            int
}

var grownRules = []grownRule{
	{
		rule: "walk-opens-non-regular-file", file: "walk-open.yml", target: "grown.py",
		head: "import os\n\n",
		body: "if first < %[1]d:\n    raise ValueError(first)\nif second < %[1]d:\n    print(first, second)\n" +
			"second = first + second\n",
		tail:  "for name in os.listdir(first):\n    open(name)\n",
		small: 8,
	},
	{
		rule: "exit-count-read-as-code", file: "exit-count.yml", target: "grown.py",
		head: "import subprocess\n\n\n",
		body: "def step_%[1]d(first, second):\n    made = make([first, \"a\", *second], check=False)\n" +
			"    note_%[1]d(first, made)\n    return made\n\n\n" +
			"def note_%[1]d(first, done):\n    print(first, done)\n\n\n",
		tail: "def last(paths):\n    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
			"    return done.returncode == 1\n",
		small: 20,
	},
	{
		rule: "path-run-import-unbootstrapped", file: "path-run-import.yml", target: "grown.py",
		head: "import sys\n\n\n",
		body: "def step_%[1]d(first):\n    import json\n    if first:\n        print(json.dumps(first))\n" +
			"    return first\n\n\n",
		tail:  "from helpers import last\n\nif __name__ == \"__main__\":\n    sys.exit(last())\n",
		small: 100,
	},
	{
		rule: "statvfs-block-size", file: "statvfs-size.yml", target: "grown.py",
		head:  "import os\n\n\ndef size(shape, path):\n",
		body:  "    a%[1]d = shape.width\n    b%[1]d = a%[1]d * 2\n",
		tail:  "    held = os.statvfs(path)\n    free = held.f_bavail\n    return free * 1000\n",
		small: 25,
	},
	{
		rule: "completion-published-before-cleanup", file: "speech-to-text.yml", target: "grown.py",
		head:  "class Job:\n    def run(self):\n",
		body:  "        with self.lock:\n            self.part%[1]d = %[1]d\n        self.go(%[1]d)\n",
		tail:  "        with self.lock:\n            self.state = 1\n        MARKER.unlink()\n",
		small: 25,
	},
	{
		rule: "test-deadline-under-ten-steps", file: "speech-to-text.yml", target: "grown.py",
		head:  "import time\n\n\ndef test_steps():\n",
		body:  "    call_%[1]d(timeout=30)\n    for step in range(3):\n        time.sleep(1)\n",
		tail:  "    call(timeout=2)\n    while True:\n        time.sleep(1)\n",
		small: 25,
	},
	{
		rule: "loop-stdin-swallowed-by-ssh", file: "bash-conventions.yml", target: "scripts/grown.bash",
		head:  "#!/usr/bin/env bash\n",
		body:  "far%[1]d() {\n  ssh host%[1]d true\n}\nwhile read -r line; do\n  echo \"$line\"\ndone <list%[1]d\n",
		tail:  "while read -r line; do\n  far0 \"$line\"\ndone <last\n",
		small: 25,
	},
	{
		rule: "ccy-host-checkout-path-by-name", file: "bash-conventions.yml", target: "scripts/grown.bash",
		head:  "#!/usr/bin/env bash\n",
		body:  "read -r first%[1]d <<<word%[1]d\necho \"$first%[1]d\"\n",
		tail:  "rm -rf .claude/ccy/sessions\n",
		small: 200,
	},
}

// TestARuleTakesTimeInStepWithTheFile runs the real semgrep with the rule files the gates use.
func TestARuleTakesTimeInStepWithTheFile(t *testing.T) {
	t.Parallel()
	for _, rule := range grownRules {
		t.Run(rule.rule, func(t *testing.T) {
			t.Parallel()
			var growth float64
			for range growthTries {
				small := rule.matchSeconds(t, rule.small)
				large := rule.matchSeconds(t, growthFactor*rule.small)
				if growth = large / small; growth <= growthLimit {
					return
				}
			}
			t.Fatalf("a file %d times as long takes %.0f times as long to match, want at most %d", growthFactor, growth, growthLimit)
		})
	}
}

// matchSeconds is how long semgrep matched the rule file on a file of that many repeats.
func (r grownRule) matchSeconds(t *testing.T, repeats int) float64 {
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
	if !slices.ContainsFunc(report.Results, func(found semgrepreport.Result) bool { return found.Rule() == r.rule }) {
		t.Fatalf("%d repeats: %s did not find the place at the end", repeats, r.rule)
	}
	return matchedSeconds(t, res.Stdout)
}

// matchedSeconds is the time semgrep's --time report gives to matching, over every rule and file.
func matchedSeconds(t *testing.T, stdout string) float64 {
	t.Helper()
	var report struct {
		Time struct {
			Targets []struct {
				MatchTimes []float64 `json:"match_times"`
			} `json:"targets"`
		} `json:"time"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	var seconds float64
	for _, target := range report.Time.Targets {
		for _, taken := range target.MatchTimes {
			seconds += taken
		}
	}
	if seconds <= 0 {
		t.Fatal("semgrep gave no match time")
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
