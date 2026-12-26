package sttrules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
// often a measure is repeated, because the machine's load moves a single one: the least time counts,
// so a stall on the smaller file cannot pass a slow rule.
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
			small := rule.leastSeconds(t, rule.small)
			if err := inStep(small, func() (float64, error) {
				large, err := rule.matchSeconds(t, growthFactor*rule.small)
				t.Logf("%d repeats %.4f s, %d repeats %.4f s, %v", rule.small, small, growthFactor*rule.small, large, err)
				return large, err
			}); err != nil {
				t.Fatalf("%s: a file of %s %d times as long %v. See CLAUDE/QA.md \"Changing a Gate\"", rule.rule, rule.of, growthFactor, err)
			}
		})
	}
}

// errNoFigure is semgrep giving up on the file at its time limit, so there is no time to compare.
var errNoFigure = errors.New("ran into semgrep's time limit")

// inStep measures the larger file up to growthTries times and is nil once one measure is within
// growthLimit of small. A measure that ran into semgrep's time limit is tried again like a slow
// one, and when no try gave a figure the error says so. Any other error of measure ends it.
func inStep(small float64, measure func() (float64, error)) error {
	least := math.Inf(1)
	for range growthTries {
		large, err := measure()
		if errors.Is(err, errNoFigure) {
			continue
		}
		if err != nil {
			return err
		}
		if least = min(least, large/small); least <= growthLimit {
			return nil
		}
	}
	if math.IsInf(least, 1) {
		return noFigureInAnyTry()
	}
	return fmt.Errorf("takes %.0f times as long to match, want at most %d", least, growthLimit)
}

// TestLeastOfPassesOverATryWithoutAFigure holds the same for the smaller file: the least of the tries
// that gave a figure counts, and the measure fails only when none did.
func TestLeastOfPassesOverATryWithoutAFigure(t *testing.T) {
	t.Parallel()
	broken := errors.New("broken")
	for name, test := range map[string]struct {
		seconds []float64 // 0 is a try that ran into the time limit, below 0 one that broke
		want    float64
		err     error
	}{
		"the least counts":         {[]float64{3, 1, 2}, 1, nil},
		"no figure once":           {[]float64{0, 3, 2}, 2, nil},
		"a figure only at the end": {[]float64{0, 0, 3}, 3, nil},
		"no figure each time":      {[]float64{0, 0, 0}, 0, errNoFigure},
		"another fault ends it":    {[]float64{1, -1}, 0, broken},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tries := 0
			got, err := leastOf(func() (float64, error) {
				tries++
				switch seconds := test.seconds[tries-1]; {
				case seconds == 0:
					return 0, errNoFigure
				case seconds < 0:
					return 0, broken
				default:
					return seconds, nil
				}
			})
			if !errors.Is(err, test.err) || (err == nil) != (test.err == nil) || tries != len(test.seconds) {
				t.Fatalf("%d tries, error %v, want %d and %v", tries, err, len(test.seconds), test.err)
			}
			if err == nil && (got < test.want || got > test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

// TestRanIntoTheTimeLimitReadsTheReport holds which reports give no figure, on the shapes semgrep
// writes an error's type in.
func TestRanIntoTheTimeLimitReadsTheReport(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		errors string
		want   bool
	}{
		"no error":                {`[]`, false},
		"the time limit":          {`[{"type": "Timeout", "path": "grown.py", "message": "m"}]`, true},
		"the time limit, second":  {`[{"type": "Other", "message": "m"}, {"type": "Timeout", "message": "m"}]`, true},
		"the time limit, as list": {`[{"type": ["Timeout", []], "message": "m"}]`, true},
		"another error":           {`[{"type": "Syntax error", "path": "grown.py", "message": "Timeout"}]`, false},
		"another error, as list":  {`[{"type": ["PartialParsing", []], "message": "m"}]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			report, err := semgrepreport.Decode(`{"results": [], "errors": ` + test.errors + `, "paths": {"scanned": ["grown.py"]}}`)
			if err != nil {
				t.Fatal(err)
			}
			if got := ranIntoTimeLimit(report); got != test.want {
				t.Fatalf("got %t, want %t", got, test.want)
			}
		})
	}
}

// TestInStepTriesASlowMeasureAgain holds the larger file's tries without semgrep.
func TestInStepTriesASlowMeasureAgain(t *testing.T) {
	t.Parallel()
	broken := errors.New("broken")
	type measure struct {
		seconds float64
		err     error
	}
	ranOut, quick, slow := measure{err: errNoFigure}, measure{seconds: growthLimit}, measure{seconds: growthLimit + 1}
	for name, test := range map[string]struct {
		measures []measure
		want     string
	}{
		"quick at once":              {[]measure{quick}, ""},
		"slow, then quick":           {[]measure{slow, slow, quick}, ""},
		"no figure, then quick":      {[]measure{ranOut, ranOut, quick}, ""},
		"slow each time":             {[]measure{slow, slow, slow}, "takes 25 times as long to match, want at most 24"},
		"slow, the rest no figure":   {[]measure{ranOut, slow, ranOut}, "takes 25 times as long to match, want at most 24"},
		"no figure each time":        {[]measure{ranOut, ranOut, ranOut}, "ran into semgrep's time limit each of 3 times (--timeout=120)"},
		"another fault ends the try": {[]measure{{err: broken}}, "broken"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tries := 0
			err := inStep(1, func() (float64, error) {
				tries++
				return test.measures[tries-1].seconds, test.measures[tries-1].err
			})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != test.want || tries != len(test.measures) {
				t.Fatalf("%d tries, error %q, want %d and %q", tries, got, len(test.measures), test.want)
			}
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
	named := rule.leastSeconds(t, repeats)
	rule.tail = "last = 1\n"
	least, err := leastOf(func() (float64, error) {
		report, stdout, err := rule.scan(t, repeats)
		if err != nil {
			return 0, err
		}
		if len(report.Results) != 0 {
			t.Fatalf("%s found %d places in a file that names no rpm", rule.rule, len(report.Results))
		}
		return matchedSeconds(t, stdout, rule.rule), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if least >= named/10 {
		t.Fatalf("%s matched for %.4f s on a file that names no rpm and %.4f s on one that does, want under a tenth. See CLAUDE/QA.md \"Changing a Gate\"",
			rule.rule, least, named)
	}
}

// leastSeconds is the least of growthTries measures on a file of that many repeats.
func (r grownRule) leastSeconds(t *testing.T, repeats int) float64 {
	t.Helper()
	least, err := leastOf(func() (float64, error) { return r.matchSeconds(t, repeats) })
	if err != nil {
		t.Fatalf("%s: %d repeats: %v", r.rule, repeats, err)
	}
	return least
}

// leastOf is the least of growthTries measures. One that ran into semgrep's time limit is passed
// over, and when no try gave a figure the error says so. Any other error of measure ends it.
func leastOf(measure func() (float64, error)) (float64, error) {
	least := math.Inf(1)
	for range growthTries {
		seconds, err := measure()
		if errors.Is(err, errNoFigure) {
			continue
		}
		if err != nil {
			return 0, err
		}
		least = min(least, seconds)
	}
	if math.IsInf(least, 1) {
		return 0, noFigureInAnyTry()
	}
	return least, nil
}

// noFigureInAnyTry is errNoFigure with the number of tries and the limit.
func noFigureInAnyTry() error {
	return fmt.Errorf("%w each of %d times (%s)", errNoFigure, growthTries, semgrepreport.TimeoutFlag)
}

// ranIntoTimeLimit is whether semgrep gave up on a rule at its time limit. It does not ask which rule
// of the file: such a try is measured again, so the answer can cost a try and never pass a slow rule.
func ranIntoTimeLimit(report semgrepreport.Report) bool {
	return slices.ContainsFunc(report.Errors, func(found semgrepreport.Error) bool { return found.Type.Kind() == "Timeout" })
}

// matchSeconds is how long semgrep matched the rule on a file of that many repeats, or
// errNoFigure.
func (r grownRule) matchSeconds(t *testing.T, repeats int) (float64, error) {
	t.Helper()
	report, stdout, err := r.scan(t, repeats)
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(report.Results, func(found semgrepreport.Result) bool { return found.Rule() == r.rule }) {
		t.Fatalf("%d repeats: %s did not find the place at the end", repeats, r.rule)
	}
	seconds := matchedSeconds(t, stdout, r.rule)
	if seconds <= 0 {
		t.Fatalf("semgrep gave no match time for %s", r.rule)
	}
	return seconds, nil
}

// scan runs the rule file on a file of that many repeats and returns the report, read and as text.
// Its one error is errNoFigure; any other fault ends the test.
func (r grownRule) scan(t *testing.T, repeats int) (semgrepreport.Report, string, error) {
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
	if ranIntoTimeLimit(report) {
		return semgrepreport.Report{}, "", errNoFigure
	}
	if err := report.Judge("generated", []string{r.target}); err != nil {
		t.Fatal(err)
	}
	return report, res.Stdout, nil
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
