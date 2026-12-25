package toolchain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
)

const hygieneWorkflow = ".github/workflows/branch-hygiene.yml"

// judgingMargin is what the job needs beside the wait: the checkout, building the tool, the last
// fetch and the judging.
const judgingMargin = 10 * time.Minute

// hygieneFindings says how the branch hygiene workflow could end with no verdict: a job limit the
// clean-up wait can reach (a job cut off there is neither green nor red), or a concurrency group
// (GitHub drops a waiting run of a group even where nothing cancels one in progress). It also
// holds the two triggers: the push that lands work, and the daily run.
func hygieneFindings(data []byte) []string {
	var wf struct {
		On struct {
			Push struct {
				Branches []string `yaml:"branches"`
			} `yaml:"push"`
			Schedule []struct {
				Cron string `yaml:"cron"`
			} `yaml:"schedule"`
		} `yaml:"on"`
		Concurrency any `yaml:"concurrency"`
		Jobs        map[string]struct {
			TimeoutMinutes int `yaml:"timeout-minutes"`
			Concurrency    any `yaml:"concurrency"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return []string{hygieneWorkflow + ": " + err.Error()}
	}
	var out []string
	if !triggers(wf.On.Push.Branches, "F44") {
		out = append(out, "no run on a push to F44")
	}
	if len(wf.On.Schedule) == 0 {
		out = append(out, "no daily run")
	}
	grouped := wf.Concurrency != nil
	need := branchhygiene.CleanupWait + judgingMargin
	for name, job := range wf.Jobs {
		grouped = grouped || job.Concurrency != nil
		if limit := time.Duration(job.TimeoutMinutes) * time.Minute; limit < need {
			out = append(out, fmt.Sprintf("job %s: timeout-minutes gives %s, the clean-up wait and the judging need %s", name, limit, need))
		}
	}
	if grouped {
		out = append(out, "a concurrency group can drop a landing's run before its verdict")
	}
	if len(wf.Jobs) == 0 {
		out = append(out, "no job")
	}
	slices.Sort(out)
	return out
}

func TestTheJobOutlastsTheWait(t *testing.T) {
	for _, f := range hygieneFindings(readWorkflow(t, hygieneWorkflow)) {
		t.Errorf("%s: %s", hygieneWorkflow, f)
	}
}

func TestTheHygieneWorkflowCheckCanFail(t *testing.T) {
	const good = "on:\n  push:\n    branches: [F44]\n  schedule:\n    - cron: \"17 6 * * *\"\njobs:\n  j:\n    timeout-minutes: 45\n"
	if got := hygieneFindings([]byte(good)); len(got) != 0 {
		t.Fatalf("a good workflow is refused: %q", got)
	}
	for name, c := range map[string]struct{ old, change, want string }{
		"a limit the wait reaches": {"timeout-minutes: 45", "timeout-minutes: 30", "need 40m0s"},
		"no limit":                 {"    timeout-minutes: 45\n", "    runs-on: x\n", "need 40m0s"},
		"a group":                  {"jobs:", "concurrency:\n  group: g\njobs:", "concurrency group"},
		"a group on the job":       {"timeout-minutes: 45", "timeout-minutes: 45\n    concurrency: g", "concurrency group"},
		"no push run":              {"[F44]", "[F43]", "no run on a push"},
		"no daily run":             {"  schedule:\n    - cron: \"17 6 * * *\"\n", "", "no daily run"},
		"not YAML":                 {"jobs:", "\tjobs:", hygieneWorkflow},
	} {
		got := hygieneFindings([]byte(strings.Replace(good, c.old, c.change, 1)))
		if len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: got %q, want one finding with %q", name, got, c.want)
		}
	}
}
