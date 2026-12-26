package sttrules

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// grownRule is a rule file and the Python it is measured on: head, then body as often as the size
// says, with %[1]d as the number of the repeat, then tail, which holds the file's one finding. The
// finding shows that semgrep judged the file and did not pass it over.
type grownRule struct {
	file             string
	head, body, tail string
	small            int
}

var grownRules = []grownRule{
	{
		file: "walk-open.yml",
		head: "import os\n\n",
		body: "if first < %[1]d:\n    raise ValueError(first)\nif second < %[1]d:\n    print(first, second)\n" +
			"second = first + second\n",
		tail:  "for name in os.listdir(first):\n    open(name)\n",
		small: 8,
	},
	{
		file: "exit-count.yml",
		head: "import subprocess\n\n\n",
		body: "def step_%[1]d(first, second):\n    made = make([first, \"a\", *second], check=False)\n" +
			"    note_%[1]d(first, made)\n    return made\n\n\n" +
			"def note_%[1]d(first, done):\n    print(first, done)\n\n\n",
		tail: "def last(paths):\n    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
			"    return done.returncode == 1\n",
		small: 20,
	},
	{
		file: "path-run-import.yml",
		head: "import sys\n\n\n",
		body: "def step_%[1]d(first):\n    import json\n    if first:\n        print(json.dumps(first))\n" +
			"    return first\n\n\n",
		tail:  "from helpers import last\n\nif __name__ == \"__main__\":\n    sys.exit(last())\n",
		small: 100,
	},
}

// TestARuleTakesTimeInStepWithTheFile runs the real semgrep with the rule files the gates use.
func TestARuleTakesTimeInStepWithTheFile(t *testing.T) {
	t.Parallel()
	for _, rule := range grownRules {
		t.Run(rule.file, func(t *testing.T) {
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
	var text strings.Builder
	text.WriteString(r.head)
	for n := range repeats {
		fmt.Fprintf(&text, r.body, n)
	}
	text.WriteString(r.tail)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "grown.py"), []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	argv := []string{
		"semgrep", "scan", "--metrics=off", "--disable-version-check", "--no-git-ignore", "--jobs=1",
		"--timeout=120", "--time", "--json", "--quiet", "--config", config, "grown.py",
	}
	res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: argv, Dir: dir})
	if err != nil || res.TimedOut || res.Leftover || res.Code != 0 {
		t.Fatalf("semgrep: %v, exit %d, timed out %t, left a process %t\n%s", err, res.Code, res.TimedOut, res.Leftover, res.Stderr)
	}
	var report struct {
		Results []json.RawMessage `json:"results"`
		Errors  []json.RawMessage `json:"errors"`
		Time    struct {
			Targets []struct {
				MatchTimes []float64 `json:"match_times"`
			} `json:"targets"`
		} `json:"time"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Errors) != 0 || len(report.Results) != 1 {
		t.Fatalf("%d repeats: %d errors and %d findings, want none and the one at the end", repeats, len(report.Errors), len(report.Results))
	}
	var seconds float64
	for _, target := range report.Time.Targets {
		for _, taken := range target.MatchTimes {
			seconds += taken
		}
	}
	if seconds <= 0 {
		t.Fatalf("%d repeats: semgrep gave no match time", repeats)
	}
	return seconds
}
